package backup

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// pipe connects Pull to serve without SSH.
type pipe struct {
	io.Reader
	io.WriteCloser
	done chan error
}

func (p pipe) Close() error {
	p.WriteCloser.Close()
	io.Copy(io.Discard, p.Reader) // like sshConn
	return <-p.done
}

func connectTo(serve func(io.Reader, io.Writer) error) Connect {
	return func(context.Context, PullOptions) (io.ReadWriteCloser, error) {
		inR, inW := io.Pipe()
		outR, outW := io.Pipe()
		done := make(chan error, 1)
		go func() {
			err := serve(inR, outW)
			outW.Close()
			inR.Close()
			done <- err
		}()
		return pipe{outR, inW, done}, nil
	}
}

func putBackup(t *testing.T, dir string, at time.Time, content string) string {
	t.Helper()
	name := fileName(domain, at)
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return name
}

// pullSetup returns options for a standby and the backup directory of the primary.
func pullSetup(t *testing.T) (PullOptions, string) {
	t.Helper()
	b, _ := setup(t)
	remote := t.TempDir()
	return PullOptions{
		Dir: b.Dir, Out: b.Out, Keep: DefaultRetention, Now: func() time.Time { return start },
		Connect: connectTo(func(in io.Reader, out io.Writer) error { return Serve(remote, domain, in, out) }),
	}, remote
}

func TestPull(t *testing.T) {
	o, remote := pullSetup(t)
	big := ageHeader + strings.Repeat("x\n", 100_000)
	first := putBackup(t, remote, start.Add(-12*time.Hour), big)
	second := putBackup(t, remote, start.Add(-6*time.Hour), ageHeader)
	putBackup(t, remote, start.Add(-3*time.Hour), ageHeader)
	os.Rename(filepath.Join(remote, fileName(domain, start.Add(-3*time.Hour))), filepath.Join(remote, "unrelated"))

	st, copied, err := Pull(t.Context(), o)
	if err != nil || !slices.Equal(copied, []string{first, second}) || !st.LastSuccess.Equal(start.Add(-6*time.Hour)) {
		t.Fatalf("state %+v, copied %v, err %v", st, copied, err)
	}
	served, err := LoadServed(remote)
	if err != nil || served.Name != second || time.Since(served.Time) > time.Minute {
		t.Errorf("served %+v, %v", served, err)
	}
	if got, err := os.ReadFile(filepath.Join(o.Out, first)); err != nil || string(got) != big {
		t.Errorf("copy has %d bytes, err %v", len(got), err)
	}
	if info, err := os.Stat(filepath.Join(o.Out, first)); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("mode %v, err %v", info, err)
	}

	// Nothing new is fine; an older file that turns up later is not fetched, and
	// what disappears on the primary stays here.
	os.Remove(filepath.Join(remote, first))
	putBackup(t, remote, start.Add(-9*time.Hour), ageHeader)
	st, copied, err = Pull(t.Context(), o)
	if err != nil || len(copied) != 0 || !slices.Equal(names(t, o.Out), []string{first, second}) || !st.LastSuccess.Equal(start.Add(-6*time.Hour)) {
		t.Errorf("state %+v, copied %v, err %v, files %v", st, copied, err, names(t, o.Out))
	}

	if again, err := LoadServed(remote); err != nil || again.Name != second || !again.Time.After(served.Time) {
		t.Errorf("served %+v after a visit without anything new, %v", again, err)
	}

	// Retention is the standby's own.
	o.Keep = Retention{Daily: 1}
	o.Now = func() time.Time { return start.AddDate(0, 0, 3) }
	third := putBackup(t, remote, start.AddDate(0, 0, 3), ageHeader)
	if _, _, err = Pull(t.Context(), o); err != nil || !slices.Equal(names(t, o.Out), []string{third}) {
		t.Errorf("err %v, files %v", err, names(t, o.Out))
	}
}

func TestPullRefusesBadFiles(t *testing.T) {
	o, remote := pullSetup(t)
	putBackup(t, remote, start.Add(-3*time.Hour), "not encrypted")
	putBackup(t, remote, start.Add(-4*time.Hour), "")
	putBackup(t, remote, start.AddDate(0, 0, 1), ageHeader)
	good := putBackup(t, remote, start.Add(-2*time.Hour), ageHeader)
	st, copied, err := Pull(t.Context(), o)
	if err == nil || !strings.Contains(err.Error(), "not an encrypted") || !strings.Contains(err.Error(), "from the future") {
		t.Errorf("err = %v", err)
	}
	// The good one is copied all the same.
	if !slices.Equal(copied, []string{good}) || !slices.Equal(names(t, o.Out), []string{good}) || st.Error == "" {
		t.Errorf("state %+v, copied %v, files %v", st, copied, names(t, o.Out))
	}
}

func TestPullBrokenPrimary(t *testing.T) {
	const listed = `{"files":[{"name":"peergate-backup-netbird.example.com-20270115T010000Z.tar.age","size":30}]}` + "\n"
	cases := map[string]struct {
		answers []string // one for each line the client sends
		end     error
		want    string
	}{
		"no answer":        {nil, errors.New("exit status 255: Permission denied"), "Permission denied"},
		"something else":   {[]string{"Welcome!\n"}, nil, "backup serve"},
		"no backups":       {[]string{"{}\n"}, nil, "has no backups"},
		"foreign name":     {[]string{`{"files":[{"name":"../../x","size":1}]}` + "\n"}, nil, "not a backup of"},
		"breaks off":       {[]string{listed, `{"size":30}` + "\n" + ageHeader}, nil, "connection lost"},
		"no checksum":      {[]string{strings.Replace(listed, "30}", "22}", 1), `{"size":22}` + "\n" + ageHeader}, nil, "no answer"},
		"wrong checksum":   {[]string{strings.Replace(listed, "30}", "22}", 1), `{"size":22}` + "\n" + ageHeader + `{"sha256":"00"}` + "\n"}, nil, "checksum"},
		"negative size":    {[]string{listed, `{"size":-1}` + "\n"}, nil, "wrong size"},
		"cannot be opened": {[]string{listed, `{"error":"no such backup"}` + "\n"}, nil, "no such backup"},
	}
	for name, tc := range cases {
		o, _ := pullSetup(t)
		o.Connect = connectTo(func(in io.Reader, out io.Writer) error {
			buf := make([]byte, 200)
			for _, a := range tc.answers {
				if _, err := in.Read(buf); err != nil {
					return nil
				}
				io.WriteString(out, a)
			}
			if tc.answers == nil {
				in.Read(buf)
			}
			return tc.end
		})
		st, copied, err := Pull(t.Context(), o)
		if err == nil || !strings.Contains(err.Error(), tc.want) || st.Error == "" {
			t.Errorf("%s: state %+v, err %v", name, st, err)
		}
		if len(copied) != 0 || len(names(t, o.Out)) != 0 {
			t.Errorf("%s: copied %v, files %v", name, copied, names(t, o.Out))
		}
	}
}

func TestServeGivesOnlyBackups(t *testing.T) {
	dir := t.TempDir()
	secret := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(secret, []byte("SECRET"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := fileName(domain, start)
	if err := os.Symlink(secret, filepath.Join(dir, link)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes"), []byte("SECRET"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	in := "list\nget notes\nget " + secret + "\nget ../secret/secret\nget " + link + "\nrm x\n"
	if err := Serve(dir, domain, strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	want := "{}\n" + strings.Repeat(`{"error":"no such backup"}`+"\n", 4) + `{"error":"unknown command"}` + "\n"
	if out.String() != want {
		t.Errorf("answers:\n%s", out.String())
	}
}

func TestSSHTarget(t *testing.T) {
	for _, from := range []string{"", "host", "-oProxyCommand=x@y", "root@-x", "root@a b", "a@b@c"} {
		if _, err := connectSSH(t.Context(), PullOptions{From: from}); err == nil || !strings.Contains(err.Error(), "user@host") {
			t.Errorf("%q: err = %v", from, err)
		}
	}
}

func TestLook(t *testing.T) {
	dir := t.TempDir()
	if h, err := Look(dir, domain); err != nil || h.Count != 0 {
		t.Errorf("empty: %+v, %v", h, err)
	}
	putBackup(t, dir, start.Add(-time.Hour), "12345")
	newest := putBackup(t, dir, start, "123")
	h, err := Look(dir, domain)
	if err != nil || h != (Health{Count: 2, Newest: newest, Created: start, Size: 3, Previous: 5}) {
		t.Errorf("%+v, %v", h, err)
	}
	if _, err := Look(filepath.Join(dir, "none"), domain); err == nil {
		t.Error("missing directory: no error")
	}
}

// A primary that was taken over cannot fill the disk of the standby.
func TestPullLimits(t *testing.T) {
	o, remote := pullSetup(t)
	putBackup(t, remote, start.Add(-time.Hour), ageHeader+"data")
	o.Free = func(string) (int64, error) { return spareBytes + 5, nil }
	if _, copied, err := Pull(t.Context(), o); err == nil || !strings.Contains(err.Error(), "free here") || len(copied) > 0 {
		t.Errorf("full disk: copied %v, %v", copied, err)
	}

	o, remote = pullSetup(t)
	name := putBackup(t, remote, start.Add(-time.Hour), ageHeader+strings.Repeat("x", 1100))
	serve := o.Connect
	o.Connect = func(ctx context.Context, o PullOptions) (io.ReadWriteCloser, error) {
		c, err := serve(ctx, o)
		return &smallList{c}, err
	}
	if _, copied, err := Pull(t.Context(), o); err == nil || !strings.Contains(err.Error(), "offered") || len(copied) > 0 {
		t.Errorf("more than offered: copied %v, %v", copied, err)
	}
	if exists(filepath.Join(o.Out, name)) {
		t.Error("the file was kept")
	}
}

// smallList claims a smaller size in the list than when the file is sent.
type smallList struct{ io.ReadWriteCloser }

func (s *smallList) Read(p []byte) (int, error) {
	n, err := s.ReadWriteCloser.Read(p)
	if line := string(p[:n]); strings.Contains(line, `"files"`) {
		copy(p, strings.Replace(line, `"size":1`, `"size": `, 1))
	}
	return n, err
}
