package backup

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/muskec06/peergate/internal/deploy"
)

// The standby pulls backups; the primary has no access to the standby, so that
// whoever takes over the primary cannot delete the copies. The protocol runs
// over the input and output of one SSH session: the client sends a line "list"
// or "get <name>", the server answers with lines of JSON (reply). After the
// first reply to "get" come Size bytes and a second reply with the checksum.

type entry struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

type reply struct {
	Error  string  `json:"error,omitempty"`
	Files  []entry `json:"files,omitempty"`
	Size   int64   `json:"size,omitempty"`
	SHA256 string  `json:"sha256,omitempty"`
}

const maxLine = 1 << 20

// Served is what the other side has fetched. The server learns from it whether
// the standby still copies, without any access to the standby.
type Served struct {
	Time time.Time `json:"time"`           // when the other side was here last
	Name string    `json:"name,omitempty"` // of the newest backup it was sent
}

// It lies beside the backups; retention and list only touch names of backups.
const servedName = "backup-served.json"

// LoadServed returns what was fetched from dir; the error wraps
// fs.ErrNotExist if nobody was here yet.
func LoadServed(dir string) (Served, error) {
	var s Served
	data, err := os.ReadFile(filepath.Join(dir, servedName))
	if err == nil {
		err = json.Unmarshal(data, &s)
	}
	return s, err
}

func saveServed(dir, sent string) error {
	old, err := LoadServed(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		old = Served{} // unreadable: begin again
	}
	// Names of one domain sort by time.
	data, err := json.Marshal(Served{time.Now().UTC(), max(old.Name, sent)})
	if err != nil {
		return err
	}
	return deploy.WriteFile(dir, servedName, data)
}

// Serve lets the other side list and read the backups of domain in dir, and
// nothing else, until in ends.
func Serve(dir, domain string, in io.Reader, out io.Writer) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	enc := json.NewEncoder(out)
	lines := bufio.NewScanner(in)
	visited, sent := false, ""
	defer func() {
		if visited {
			// Not worth failing a copy; the console will say that nobody came.
			_ = saveServed(dir, sent)
		}
	}()
	for lines.Scan() {
		command, name, _ := strings.Cut(lines.Text(), " ")
		switch command {
		case "list":
			files, err := list(dir, domain)
			if err != nil {
				return errors.Join(err, enc.Encode(reply{Error: "cannot read the backup directory"}))
			}
			if err := enc.Encode(reply{Files: files}); err != nil {
				return err
			}
			visited = true
		case "get":
			ok, err := serveFile(root, domain, name, out, enc)
			if err != nil {
				return err
			}
			if ok {
				sent = max(sent, name)
			}
		default:
			if err := enc.Encode(reply{Error: "unknown command"}); err != nil {
				return err
			}
		}
	}
	return lines.Err()
}

func serveFile(root *os.Root, domain, name string, out io.Writer, enc *json.Encoder) (sent bool, err error) {
	refuse := func() (bool, error) { return false, enc.Encode(reply{Error: "no such backup"}) }
	if _, ok := parseName(name, domain); !ok {
		return refuse()
	}
	if st, err := root.Lstat(name); err != nil || !st.Mode().IsRegular() {
		return refuse()
	}
	f, err := root.Open(name)
	if err != nil {
		return refuse()
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return refuse()
	}
	if err := enc.Encode(reply{Size: st.Size()}); err != nil {
		return false, err
	}
	sum := sha256.New()
	if _, err := io.CopyN(io.MultiWriter(out, sum), f, st.Size()); err != nil {
		return false, err
	}
	err = enc.Encode(reply{SHA256: hex.EncodeToString(sum.Sum(nil))})
	return err == nil, err
}

// list returns the backups of domain in dir, oldest first.
func list(dir, domain string) ([]entry, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var files []entry
	for _, e := range entries { // sorted by name, thus by time
		if _, ok := parseName(e.Name(), domain); !ok || !e.Type().IsRegular() {
			continue
		}
		st, err := e.Info()
		if err != nil {
			return nil, err
		}
		files = append(files, entry{e.Name(), st.Size()})
	}
	return files, nil
}

// PullOptions describes one pull on the standby.
type PullOptions struct {
	Dir  string // deployment directory of the standby
	Out  string // directory for the copies
	Keep Retention

	From       string // user@host of the primary
	Port       int
	KeyFile    string // SSH key; can do nothing on the primary but this
	KnownHosts string // file with the host key; empty means the default of ssh

	Connect Connect                         // nil means ssh
	Now     func() time.Time                // nil means time.Now
	Free    func(dir string) (int64, error) // nil means the real free space
}

// Connect starts the other side. Closing the connection waits for its end.
type Connect func(ctx context.Context, o PullOptions) (io.ReadWriteCloser, error)

const (
	// spareBytes stay free on the disk of the standby.
	spareBytes = 2 << 30
	// pullTimeout ends a transfer that hangs, which would block all later ones.
	pullTimeout = 3 * time.Hour
	maxStderr   = 64 << 10
)

// clockTolerance is how far a backup may seem to come from the future.
const clockTolerance = 5 * time.Minute

// Pull copies the backups that are newer than the newest copy here, checks
// them as far as that is possible without the private key, and applies its own
// retention. Older ones are never fetched: the primary cannot rewrite history.
func Pull(ctx context.Context, o PullOptions) (State, []string, error) {
	if o.Connect == nil {
		o.Connect = connectSSH
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Free == nil {
		o.Free = freeBytes
	}
	ctx, cancel := context.WithTimeout(ctx, pullTimeout)
	defer cancel()
	info, err := deploy.Load(o.Dir)
	if err != nil {
		return State{}, nil, err
	}
	if err := o.Keep.validate(); err != nil {
		return State{}, nil, err
	}
	if err := os.MkdirAll(o.Out, 0o700); err != nil {
		return State{}, nil, err
	}
	unlock, err := lock(filepath.Join(o.Out, ".lock"))
	if err != nil {
		return State{}, nil, err
	}
	defer unlock()

	st := State{Started: o.Now().UTC().Truncate(time.Second)}
	copied, err := pull(ctx, o, info.Domain)
	if held, listErr := list(o.Out, info.Domain); listErr != nil {
		err = errors.Join(err, listErr)
	} else if len(held) > 0 {
		newest := held[len(held)-1]
		at, _ := parseName(newest.Name, info.Domain)
		st.LastSuccess = at
		if len(copied) > 0 {
			st.File, st.Size = newest.Name, newest.Size
			removed, pruneErr := prune(o.Out, info.Domain, o.Keep, at)
			st.Removed = removed
			err = errors.Join(err, pruneErr)
		}
	} else if err == nil {
		err = errors.New("the primary has no backups")
	}
	st.Finished = o.Now().UTC().Truncate(time.Second)
	if err != nil {
		st.Error = err.Error()
	}
	return st, copied, errors.Join(err, saveState(o.Dir, st))
}

func pull(ctx context.Context, o PullOptions, domain string) (copied []string, err error) {
	held, err := list(o.Out, domain)
	if err != nil {
		return nil, err
	}
	var newest time.Time
	if len(held) > 0 {
		newest, _ = parseName(held[len(held)-1].Name, domain)
	}
	conn, err := o.Connect(ctx, o)
	if err != nil {
		return nil, err
	}
	// The exit status of ssh explains a broken connection, so it goes first.
	defer func() {
		if closeErr := conn.Close(); closeErr != nil {
			err = errors.Join(closeErr, err)
		}
	}()
	removeLeftovers(o.Out, tempPattern)
	in := bufio.NewReader(conn)
	offered, err := ask(conn, in, "list")
	if err != nil {
		return nil, err
	}
	files := slices.Clone(offered.Files)
	slices.SortFunc(files, func(a, b entry) int { return strings.Compare(a.Name, b.Name) })
	var problems []error
	for _, f := range files {
		at, ok := parseName(f.Name, domain)
		switch {
		case !ok:
			problems = append(problems, fmt.Errorf("the primary offers %q, which is not a backup of %s", f.Name, domain))
			continue
		case at.After(o.Now().Add(clockTolerance)):
			problems = append(problems, fmt.Errorf("%s is from the future; check the clocks of both servers", f.Name))
			continue
		case !at.After(newest):
			continue
		}
		// A full disk would also stop the database that a failover needs.
		if free, err := o.Free(o.Out); err != nil {
			return copied, errors.Join(append(problems, err)...)
		} else if f.Size < 0 || f.Size > free-spareBytes {
			return copied, errors.Join(append(problems, fmt.Errorf("%s has %d bytes, and only %d are free here", f.Name, f.Size, free))...)
		}
		// Oldest first, so that an interrupted run continues where it ended.
		if err := fetch(conn, in, filepath.Join(o.Out, f.Name), f.Size); err != nil {
			var bad badFile
			if !errors.As(err, &bad) {
				return copied, errors.Join(append(problems, fmt.Errorf("%s: %w", f.Name, err))...)
			}
			problems = append(problems, fmt.Errorf("%s: %w", f.Name, err))
			continue
		}
		copied = append(copied, f.Name)
	}
	return copied, errors.Join(problems...)
}

// badFile is a problem of one backup after which the connection still works.
type badFile struct{ error }

const ageHeader = "age-encryption.org/v1\n"

func fetch(conn io.Writer, in *bufio.Reader, path string, size int64) error {
	r, err := ask(conn, in, "get "+filepath.Base(path))
	if err != nil {
		return err
	}
	if r.Size != size {
		return fmt.Errorf("the primary offered %d bytes and sends %d", size, r.Size)
	}
	_, err = writeAtomic(path, func(w io.Writer) error {
		sum := sha256.New()
		start, _ := in.Peek(int(min(int64(len(ageHeader)), max(r.Size, 0))))
		encrypted := string(start) == ageHeader
		if n, err := io.CopyN(io.MultiWriter(w, sum), in, r.Size); err != nil {
			return fmt.Errorf("connection lost after %d of %d bytes: %w", n, r.Size, err)
		}
		end, err := readReply(in)
		if err != nil {
			return err
		}
		if end.SHA256 != hex.EncodeToString(sum.Sum(nil)) {
			return badFile{errors.New("damaged on the way: the checksum does not match")}
		}
		if !encrypted {
			return badFile{errors.New("is not an encrypted backup")}
		}
		return nil
	})
	return err
}

func ask(conn io.Writer, in *bufio.Reader, command string) (reply, error) {
	if _, err := io.WriteString(conn, command+"\n"); err != nil {
		return reply{}, err
	}
	return readReply(in)
}

func readReply(in *bufio.Reader) (reply, error) {
	var r reply
	var line []byte
	for {
		part, err := in.ReadSlice('\n')
		line = append(line, part...)
		if err == nil {
			break
		}
		if !errors.Is(err, bufio.ErrBufferFull) || len(line) > maxLine {
			return r, fmt.Errorf("no answer from the primary: %w", err)
		}
	}
	if err := json.Unmarshal(line, &r); err != nil {
		return r, errors.New("the other side does not run \"peergate backup serve\"")
	}
	if r.Error != "" {
		return r, badFile{fmt.Errorf("the primary says: %s", r.Error)}
	}
	if r.Size < 0 {
		return r, errors.New("the primary sent a wrong size")
	}
	return r, nil
}

var sshTarget = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]*@[A-Za-z0-9][A-Za-z0-9.:-]*$`)

type sshConn struct {
	io.Reader
	io.WriteCloser
	cmd    *exec.Cmd
	stderr *shortText
}

// shortText keeps the beginning of what is written to it.
type shortText struct{ strings.Builder }

func (s *shortText) Write(p []byte) (int, error) {
	s.Builder.Write(p[:min(len(p), max(0, maxStderr-s.Len()))])
	return len(p), nil
}

func (c sshConn) Close() error {
	c.WriteCloser.Close()
	io.Copy(io.Discard, c.Reader)
	if err := c.cmd.Wait(); err != nil {
		return fmt.Errorf("ssh: %w: %s", err, strings.TrimSpace(c.stderr.String()))
	}
	return nil
}

func connectSSH(ctx context.Context, o PullOptions) (io.ReadWriteCloser, error) {
	if !sshTarget.MatchString(o.From) {
		return nil, fmt.Errorf("%q is not user@host", o.From)
	}
	args := []string{"-T", "-i", o.KeyFile, "-p", fmt.Sprint(o.Port),
		"-o", "BatchMode=yes", "-o", "IdentitiesOnly=yes", "-o", "StrictHostKeyChecking=yes",
		"-o", "ClearAllForwardings=yes", "-o", "ConnectTimeout=15", "-o", "ServerAliveInterval=15"}
	if o.KnownHosts != "" {
		args = append(args, "-o", "UserKnownHostsFile="+o.KnownHosts)
	}
	// The command is a label only: the key is bound to the real one.
	cmd := exec.CommandContext(ctx, "ssh", append(args, "--", o.From, "peergate-backup")...)
	c := sshConn{cmd: cmd, stderr: &shortText{}}
	cmd.Stderr = c.stderr
	var err error
	if c.WriteCloser, err = cmd.StdinPipe(); err != nil {
		return nil, err
	}
	if c.Reader, err = cmd.StdoutPipe(); err != nil {
		return nil, err
	}
	return c, cmd.Start()
}

// Health tells how current the backups in a directory are.
type Health struct {
	Count    int
	Newest   string
	Created  time.Time
	Size     int64
	Previous int64 // size of the one before, 0 if there is none
}

// Look inspects the backups of domain in dir without reading them.
func Look(dir, domain string) (Health, error) {
	files, err := list(dir, domain)
	h := Health{Count: len(files)}
	if err != nil || len(files) == 0 {
		return h, err
	}
	last := files[len(files)-1]
	h.Newest, h.Size = last.Name, last.Size
	h.Created, _ = parseName(last.Name, domain)
	if len(files) > 1 {
		h.Previous = files[len(files)-2].Size
	}
	return h, nil
}
