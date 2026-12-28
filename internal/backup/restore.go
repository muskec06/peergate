package backup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"filippo.io/age"

	"github.com/muskec06/peergate/internal/deploy"
)

// RestoreOptions describes a restore, or a check of a backup without one.
type RestoreOptions struct {
	File    string
	KeyFile string
	Dir     string // deployment directory to create
	Project string // Compose project name
	// Replace allows Restore to replace an existing deployment. It must be the
	// domain of that deployment.
	Replace string

	Docker Docker           // nil means the docker command
	Now    func() time.Time // nil means time.Now
}

// Content is what a backup holds, as counted in a real database.
type Content struct {
	Manifest Manifest
	Peers    int
	// Replaced is where the files of a replaced deployment were moved to.
	Replaced string
}

// unpacked is a verified backup, decrypted into a private directory.
type unpacked struct {
	manifest Manifest
	dir      string
	files    map[string]string // part name to path
}

func (u unpacked) remove() { os.RemoveAll(u.dir) }

// unpack decrypts the backup below parent. It returns only if everything in it
// is intact and has an expected name.
func unpack(file string, key age.Identity, parent string) (u unpacked, err error) {
	u.files = map[string]string{}
	if u.dir, err = os.MkdirTemp(parent, ".peergate-restore-*"); err != nil { // mode 0700
		return u, err
	}
	defer func() {
		if err != nil {
			u.remove()
		}
	}()
	u.manifest, err = Read(file, key, func(_ Manifest, p Part, r io.Reader) error {
		if !knownPart(p.Name) || u.files[p.Name] != "" {
			return errors.New("unexpected part")
		}
		path := filepath.Join(u.dir, fmt.Sprintf("%03d", len(u.files)))
		u.files[p.Name] = path
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		_, err = io.Copy(f, r)
		return errors.Join(err, f.Close())
	})
	if err != nil {
		return u, err
	}
	required := []string{volumeName}
	for _, db := range databases {
		required = append(required, dumpName(db))
	}
	for _, name := range deploy.RequiredFiles() {
		required = append(required, deployPrefix+name)
	}
	for _, name := range required {
		if u.files[name] == "" {
			return u, fmt.Errorf("the backup has no %s", name)
		}
	}
	return u, nil
}

func knownPart(name string) bool {
	if file, ok := strings.CutPrefix(name, deployPrefix); ok {
		return slices.Contains(deploy.RequiredFiles(), file) ||
			file == path.Join(deploy.CertDir, deploy.CertFile) || file == path.Join(deploy.CertDir, deploy.KeyFile)
	}
	return name == volumeName || slices.ContainsFunc(databases, func(db string) bool { return name == dumpName(db) })
}

func (o *RestoreOptions) defaults() {
	if o.Docker == nil {
		o.Docker = dockerCommand
	}
	if o.Now == nil {
		o.Now = time.Now
	}
}

var postgresImage = regexp.MustCompile(`^postgres:[A-Za-z0-9._-]+$`)

// Verify proves that a backup can be restored: it loads the databases into a
// temporary PostgreSQL container without network and removes it again. Nothing
// else on the host is touched.
func Verify(ctx context.Context, o RestoreOptions) (Content, error) {
	o.defaults()
	key, err := LoadKey(o.KeyFile)
	if err != nil {
		return Content{}, err
	}
	u, err := unpack(o.File, key, "")
	if err != nil {
		return Content{}, err
	}
	defer u.remove()
	return o.tryLoad(ctx, u)
}

// tryLoad loads a backup into a temporary container.
func (o RestoreOptions) tryLoad(ctx context.Context, u unpacked) (c Content, err error) {
	image := u.manifest.Images["postgres"]
	if !postgresImage.MatchString(image) {
		return c, fmt.Errorf("the backup names an unexpected PostgreSQL image %q", image)
	}
	var out strings.Builder
	err = o.Docker(ctx, nil, &out, "run", "--detach", "--network=none", "--label=peergate.verify",
		"--env=POSTGRES_USER=netbird", "--env=POSTGRES_HOST_AUTH_METHOD=trust", image)
	if err != nil {
		return c, err
	}
	id := strings.TrimSpace(out.String())
	defer func() {
		// Also after an interrupt.
		rmErr := o.Docker(context.WithoutCancel(ctx), nil, io.Discard, "rm", "--force", "--volumes", id)
		err = errors.Join(err, rmErr)
	}()
	if err := o.waitForPostgres(ctx, id); err != nil {
		return c, err
	}
	for _, db := range databases[1:] { // the first one is made by the image
		if err := o.Docker(ctx, nil, io.Discard, "exec", id, "createdb", "--username=netbird", db); err != nil {
			return c, err
		}
	}
	return o.load(ctx, id, u)
}

func (o RestoreOptions) waitForPostgres(ctx context.Context, id string) error {
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	for {
		// Over TCP: the temporary server that runs the init scripts has no TCP listener.
		err := o.Docker(ctx, nil, io.Discard, "exec", id, "pg_isready", "--quiet", "--host=127.0.0.1", "--username=netbird")
		if err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("PostgreSQL did not start: %w", err)
		case <-time.After(500 * time.Millisecond):
		}
	}
}

// load fills the three empty databases in container id and looks at the result.
func (o RestoreOptions) load(ctx context.Context, id string, u unpacked) (Content, error) {
	c := Content{Manifest: u.manifest}
	for _, db := range databases {
		f, err := os.Open(u.files[dumpName(db)])
		if err != nil {
			return c, err
		}
		err = o.Docker(ctx, f, io.Discard, "exec", "--interactive", id,
			"pg_restore", "--username=netbird", "--dbname="+db, "--exit-on-error", "--single-transaction", "--no-owner")
		f.Close()
		if err != nil {
			return c, fmt.Errorf("load database %s: %w", db, err)
		}
	}
	accounts, err := o.count(ctx, id, "accounts")
	if err != nil {
		return c, err
	}
	if accounts > 1 {
		return c, fmt.Errorf("the backup holds %d NetBird accounts, expected one", accounts)
	}
	if accounts == 0 {
		return c, errors.New("the backup holds no NetBird account: it was made before the first admin was created")
	}
	c.Peers, err = o.count(ctx, id, "peers")
	return c, err
}

func (o RestoreOptions) count(ctx context.Context, id, table string) (int, error) {
	var out strings.Builder
	err := o.Docker(ctx, nil, &out, "exec", id,
		"psql", "--username=netbird", "--dbname=netbird", "--no-align", "--tuples-only", "--command=SELECT count(*) FROM "+table)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(out.String()))
}

// Restore rebuilds a deployment from a backup. NetBird itself is not started.
// If it fails after it began to write, it removes what it made.
func Restore(ctx context.Context, o RestoreOptions) (c Content, err error) {
	o.defaults()
	key, err := LoadKey(o.KeyFile)
	if err != nil {
		return c, err
	}
	o.Dir, err = filepath.Abs(o.Dir)
	if err != nil {
		return c, err
	}
	existing, err := o.existing(ctx)
	if err != nil {
		return c, err
	}
	if existing != "" && o.Replace == "" {
		return c, fmt.Errorf("there is a deployment already: %s. Restoring deletes its databases; to do that, add --replace with its domain", existing)
	}
	if err := os.MkdirAll(filepath.Dir(o.Dir), 0o755); err != nil {
		return c, err
	}
	u, err := unpack(o.File, key, filepath.Dir(o.Dir))
	if err != nil {
		return c, err
	}
	defer u.remove()

	if existing != "" {
		domain := u.manifest.Domain // if only volumes are left
		if info, err := deploy.Load(o.Dir); err == nil {
			domain = info.Domain
		}
		if o.Replace != domain {
			return c, fmt.Errorf("--replace says %q, but the existing deployment is for %q", o.Replace, domain)
		}
		// Nothing is deleted before the backup has proven to work.
		if _, err = o.tryLoad(ctx, u); err != nil {
			return c, err
		}
		if c.Replaced, err = o.removeExisting(ctx); err != nil {
			return c, err
		}
	}
	replaced := c.Replaced

	// From here on everything in o.Dir and in the project is made by this run.
	defer func() {
		if err != nil {
			clean := context.WithoutCancel(ctx)
			rmErr := o.removeProject(clean)
			err = errors.Join(err, rmErr, os.RemoveAll(o.Dir))
		}
	}()
	if err := writeDeployment(o.Dir, u); err != nil {
		return c, err
	}
	if err := o.compose(ctx, "up", "--detach", "--wait", "postgres"); err != nil {
		return c, err
	}
	// Created, not started: the volume can be filled, and NetBird waits for the user.
	if err := o.compose(ctx, "create", "netbird-server"); err != nil {
		return c, err
	}
	postgres, err := o.containerOf(ctx, "postgres")
	if err != nil {
		return c, err
	}
	server, err := o.containerOf(ctx, "netbird-server")
	if err != nil {
		return c, err
	}
	if c, err = o.load(ctx, postgres, u); err != nil {
		return c, err
	}
	c.Replaced = replaced
	volume, err := os.Open(u.files[volumeName])
	if err != nil {
		return c, err
	}
	defer volume.Close()
	if err := o.Docker(ctx, volume, io.Discard, "cp", "--archive", "-", server+":/var/lib"); err != nil {
		return c, err
	}
	return c, o.compose(ctx, "stop", "postgres")
}

// existing describes what a restore would replace, or returns "". A directory
// with anything but a deployment is an error, whatever the user allows.
func (o RestoreOptions) existing(ctx context.Context) (string, error) {
	var found []string
	entries, err := os.ReadDir(o.Dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	if len(entries) > 0 {
		info, err := deploy.Load(o.Dir)
		if err != nil {
			return "", fmt.Errorf("%s is not empty and %w", o.Dir, err)
		}
		found = append(found, fmt.Sprintf("%s for %s in %s", info.Role, info.Domain, o.Dir))
	}
	containers, volumes, err := o.projectObjects(ctx)
	if err != nil {
		return "", err
	}
	if len(containers) > 0 {
		found = append(found, fmt.Sprintf("%d containers of project %s", len(containers), o.Project))
	}
	if len(volumes) > 0 {
		found = append(found, "volumes "+strings.Join(volumes, ", "))
	}
	return strings.Join(found, "; "), nil
}

func (o RestoreOptions) projectObjects(ctx context.Context) (containers, volumes []string, err error) {
	filter := "--filter=label=com.docker.compose.project=" + o.Project
	var c, v strings.Builder
	err = errors.Join(
		o.Docker(ctx, nil, &c, "ps", "--all", "--quiet", filter),
		o.Docker(ctx, nil, &v, "volume", "ls", "--quiet", filter))
	return strings.Fields(c.String()), strings.Fields(v.String()), err
}

// removeExisting deletes the containers and volumes of the project and moves
// the deployment directory aside, because it may hold files of the user.
func (o RestoreOptions) removeExisting(ctx context.Context) (movedTo string, err error) {
	if err := o.removeProject(ctx); err != nil {
		return "", err
	}
	if _, err := os.Stat(o.Dir); errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	movedTo = o.Dir + ".replaced-" + o.Now().UTC().Format(timeLayout)
	return movedTo, os.Rename(o.Dir, movedTo)
}

// removeProject works by label, so it needs no Compose file. Networks stay;
// Compose uses them again.
func (o RestoreOptions) removeProject(ctx context.Context) error {
	containers, volumes, err := o.projectObjects(ctx)
	if err != nil {
		return err
	}
	if len(containers) > 0 {
		if err := o.Docker(ctx, nil, io.Discard, append([]string{"rm", "--force"}, containers...)...); err != nil {
			return err
		}
	}
	if len(volumes) > 0 {
		if err := o.Docker(ctx, nil, io.Discard, append([]string{"volume", "rm"}, volumes...)...); err != nil {
			return err
		}
	}
	return nil
}

func (o RestoreOptions) compose(ctx context.Context, args ...string) error {
	// The profile holds NetBird on a standby and is unknown, thus harmless, on a primary.
	base := []string{"compose", "--project-name", o.Project, "--project-directory", o.Dir,
		"--file", filepath.Join(o.Dir, "docker-compose.yml"), "--profile", "active", "--progress", "quiet"}
	return o.Docker(ctx, nil, io.Discard, append(base, args...)...)
}

func (o RestoreOptions) containerOf(ctx context.Context, service string) (string, error) {
	var out strings.Builder
	err := o.Docker(ctx, nil, &out, "ps", "--all", "--quiet",
		"--filter=label=com.docker.compose.project="+o.Project, "--filter=label=com.docker.compose.service="+service)
	if err != nil {
		return "", err
	}
	ids := strings.Fields(out.String())
	if len(ids) != 1 {
		return "", fmt.Errorf("expected one container of service %s, found %d", service, len(ids))
	}
	return ids[0], nil
}

// writeDeployment writes the files of the deployment into dir, which is empty
// or does not exist.
func writeDeployment(dir string, u unpacked) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	for part, src := range u.files {
		name, ok := strings.CutPrefix(part, deployPrefix)
		if !ok {
			continue
		}
		data, err := os.ReadFile(src)
		if err != nil {
			return err
		}
		if err := deploy.WriteFile(dir, name, data); err != nil {
			return err
		}
	}
	info, err := deploy.Load(dir)
	if err != nil {
		return err
	}
	if info.TLS == deploy.TLSFiles {
		return os.MkdirAll(filepath.Join(dir, deploy.CertDir), 0o700)
	}
	return nil
}
