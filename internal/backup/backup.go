// Package backup writes and reads encrypted backups of a NetBird deployment.
package backup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"filippo.io/age"

	"github.com/muskec06/peergate/internal/deploy"
	"github.com/muskec06/peergate/internal/version"
)

// DefaultProject is the Compose project name of a rendered deployment.
const DefaultProject = "peergate"

// databases are dumped in this order. Each dump is consistent in itself; they
// are taken while NetBird runs and can differ by the moment between them. The
// user database (IdP) comes after the main one, so a user the main database
// knows can also log in after a restore. Something changed within these seconds
// can be missing from one of them, which is no worse than losing the changes
// made after the backup.
var databases = []string{"netbird", "netbird_idp", "netbird_activity"}

// Names inside the archive.
const (
	manifestName = "manifest.json"
	volumeName   = "netbird_data.tar"
	deployPrefix = "deployment/"
)

func dumpName(database string) string { return "databases/" + database + ".dump" }

// Options describes one backup run.
type Options struct {
	Dir       string // deployment directory
	Out       string // directory for the backups
	Project   string // Compose project name
	Recipient string // public key (age1...) the backup is encrypted to
	Keep      Retention

	Docker Docker           // nil means the docker command
	Now    func() time.Time // nil means time.Now
}

// Docker runs a docker command with stdin, which may be nil, and writes its
// output to stdout.
type Docker func(ctx context.Context, stdin io.Reader, stdout io.Writer, args ...string) error

// Manifest is the first entry of a backup.
type Manifest struct {
	Format   int               `json:"format"`
	Created  time.Time         `json:"created"`
	Peergate string            `json:"peergate"`
	Role     deploy.Role       `json:"role"`
	Domain   string            `json:"domain"`
	Images   map[string]string `json:"images"` // of the running services
	Parts    []Part            `json:"parts"`  // in archive order
}

// Part is one file in the backup.
type Part struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

const formatVersion = 1

// Run makes a backup, removes the ones no longer needed and records the result
// in the deployment directory. The server keeps running.
func Run(ctx context.Context, o Options) (State, error) {
	if o.Docker == nil {
		o.Docker = dockerCommand
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	// Problems with the call itself are not recorded: no backup was tried.
	recipient, err := age.ParseX25519Recipient(o.Recipient)
	if err != nil {
		return State{}, errors.New("the recipient is not a public key (age1...); create one with: peergate backup keygen")
	}
	info, err := deploy.Load(o.Dir)
	if err != nil {
		return State{}, err
	}
	if err := o.Keep.validate(); err != nil {
		return State{}, err
	}
	if err := os.MkdirAll(o.Out, 0o700); err != nil {
		return State{}, err
	}
	unlock, err := lock(filepath.Join(o.Out, ".lock"))
	if err != nil {
		return State{}, err
	}
	defer unlock()

	st := State{Started: o.Now().UTC().Truncate(time.Second)}
	st.File, st.Size, err = create(ctx, o, info, recipient, st.Started)
	if err == nil {
		// Only after a success: a failing backup must never cost an old one.
		st.LastSuccess = st.Started
		st.Removed, err = prune(o.Out, info.Domain, o.Keep, st.Started)
		if err != nil {
			err = fmt.Errorf("backup written, but removing old ones failed: %w", err)
		}
	}
	st.Finished = o.Now().UTC().Truncate(time.Second)
	if err != nil {
		st.Error = err.Error()
	}
	return st, errors.Join(err, saveState(o.Dir, st))
}

func create(ctx context.Context, o Options, info deploy.Info, recipient age.Recipient, now time.Time) (name string, size int64, err error) {
	// Sizes and checksums go first in the archive, so the parts are collected in
	// a private directory next to the live data, never in the backup directory,
	// which may be copied elsewhere.
	removeLeftovers(o.Dir, workPattern)
	work, err := os.MkdirTemp(o.Dir, workPattern) // mode 0700
	if err != nil {
		return "", 0, err
	}
	defer os.RemoveAll(work)

	m := Manifest{
		Format: formatVersion, Created: now, Peergate: version.String(),
		Role: info.Role, Domain: info.Domain, Images: map[string]string{},
	}
	server, err := o.container(ctx, "netbird-server", m.Images)
	if err != nil {
		return "", 0, err
	}
	postgres, err := o.container(ctx, "postgres", m.Images)
	if err != nil {
		return "", 0, err
	}

	paths := map[string]string{} // part name to file
	add := func(name string, fill func(io.Writer) error) error {
		path := filepath.Join(work, fmt.Sprintf("%03d", len(m.Parts)))
		part, err := writePart(path, name, fill)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		m.Parts = append(m.Parts, part)
		paths[name] = path
		return nil
	}
	for _, db := range databases {
		err := add(dumpName(db), func(w io.Writer) error {
			return o.Docker(ctx, nil, w, "exec", postgres, "pg_dump", "--username=netbird", "--format=custom", db)
		})
		if err != nil {
			return "", 0, err
		}
		if err := checkDump(paths[dumpName(db)]); err != nil {
			return "", 0, fmt.Errorf("%s: %w", dumpName(db), err)
		}
	}
	err = add(volumeName, func(w io.Writer) error {
		return o.Docker(ctx, nil, w, "cp", server+":/var/lib/netbird", "-")
	})
	if err != nil {
		return "", 0, err
	}
	files, err := deploy.Files(o.Dir)
	if err != nil {
		return "", 0, err
	}
	for _, name := range files {
		err := add(deployPrefix+name, func(w io.Writer) error {
			f, err := os.Open(filepath.Join(o.Dir, filepath.FromSlash(name)))
			if err != nil {
				return err
			}
			defer f.Close()
			_, err = io.Copy(w, f)
			return err
		})
		if err != nil {
			return "", 0, err
		}
	}

	name = fileName(info.Domain, now)
	size, err = writeArchive(filepath.Join(o.Out, name), m, paths, recipient)
	return name, size, err
}

const workPattern = ".backup-work-*"

func removeLeftovers(dir, pattern string) {
	old, _ := filepath.Glob(filepath.Join(dir, pattern))
	for _, path := range old {
		os.RemoveAll(path)
	}
}

// container returns the ID of a running service and notes its image.
func (o Options) container(ctx context.Context, service string, images map[string]string) (string, error) {
	var out strings.Builder
	err := o.Docker(ctx, nil, &out, "ps", "--format", "{{.ID}} {{.Image}}",
		"--filter", "label=com.docker.compose.project="+o.Project,
		"--filter", "label=com.docker.compose.service="+service,
		"--filter", "label=com.docker.compose.oneoff=False")
	if err != nil {
		return "", err
	}
	fields := strings.Fields(out.String())
	if len(fields) != 2 {
		return "", fmt.Errorf("expected one running container of service %s in project %s, found %d", service, o.Project, len(fields)/2)
	}
	images[service] = fields[1]
	return fields[0], nil
}

func writePart(path, name string, fill func(io.Writer) error) (Part, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return Part{}, err
	}
	defer f.Close()
	sum := sha256.New()
	if err := fill(io.MultiWriter(f, sum)); err != nil {
		return Part{}, err
	}
	st, err := f.Stat()
	if err != nil {
		return Part{}, err
	}
	return Part{Name: name, Size: st.Size(), SHA256: hex.EncodeToString(sum.Sum(nil))}, f.Close()
}

// checkDump makes sure that pg_dump wrote an archive in its custom format.
func checkDump(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	magic := make([]byte, 5)
	if _, err := io.ReadFull(f, magic); err != nil || string(magic) != "PGDMP" {
		return errors.New("is not a PostgreSQL dump")
	}
	return nil
}

func dockerCommand(ctx context.Context, stdin io.Reader, stdout io.Writer, args ...string) error {
	cmd := exec.CommandContext(ctx, "docker", args...)
	var stderr strings.Builder
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("docker %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

// State is the outcome of the last backup or, on a standby, the last pull. It is kept in the deployment directory
// for the console and for alerts.
type State struct {
	Started  time.Time `json:"started"`
	Finished time.Time `json:"finished"`
	File     string    `json:"file,omitempty"`
	Size     int64     `json:"size,omitempty"`
	Removed  []string  `json:"removed,omitempty"`
	Error    string    `json:"error,omitempty"`
	// LastSuccess is when the newest good backup was made.
	LastSuccess time.Time `json:"last_success,omitzero"`
}

const stateName = "backup-state.json"

// LoadState returns the outcome of the last run; the error wraps
// fs.ErrNotExist if there was none.
func LoadState(dir string) (State, error) {
	var st State
	data, err := os.ReadFile(filepath.Join(dir, stateName))
	if err == nil {
		err = json.Unmarshal(data, &st)
	}
	return st, err
}

func saveState(dir string, st State) error {
	if st.LastSuccess.IsZero() {
		if old, err := LoadState(dir); err == nil {
			st.LastSuccess = old.LastSuccess
		}
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	_, err = writeAtomic(filepath.Join(dir, stateName), func(w io.Writer) error {
		_, err := w.Write(append(data, '\n'))
		return err
	})
	return err
}
