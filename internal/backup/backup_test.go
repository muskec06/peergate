package backup

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"filippo.io/age"

	"github.com/muskec06/peergate/internal/compose"
	"github.com/muskec06/peergate/internal/deploy"
)

const domain = "netbird.example.com"

var start = time.Date(2027, 1, 15, 3, 0, 0, 0, time.UTC)

// fakeDocker answers like a running deployment. fail names a database whose
// dump breaks off in the middle.
func fakeDocker(fail string) compose.Docker {
	return func(_ context.Context, _ io.Reader, w io.Writer, args ...string) error {
		switch line := strings.Join(args, " "); {
		case args[0] == "ps" && strings.Contains(line, "service=postgres"):
			io.WriteString(w, "p1 postgres:17\n")
		case args[0] == "ps":
			io.WriteString(w, "s1 netbirdio/netbird-server:0.86.0\n")
		case args[0] == "exec" && args[1] == "p1":
			db := args[len(args)-1]
			io.WriteString(w, "PGDMP"+db)
			if db == fail {
				return errors.New("connection lost")
			}
		case line == "cp s1:/var/lib/netbird -":
			tw := tar.NewWriter(w)
			tw.WriteHeader(&tar.Header{Name: "netbird/", Typeflag: tar.TypeDir, Mode: 0o755})
			return tw.Close()
		default:
			return errors.New("unexpected call: docker " + line)
		}
		return nil
	}
}

// setup returns options for a rendered deployment and the matching private key.
func setup(t *testing.T) (Options, age.Identity) {
	t.Helper()
	dir := t.TempDir()
	_, err := deploy.Init(deploy.Options{Role: deploy.Primary, Domain: domain, Dir: dir, TLS: deploy.TLSFiles})
	if err != nil {
		t.Fatal(err)
	}
	keyFile := filepath.Join(t.TempDir(), "key")
	public, err := NewKey(keyFile)
	if err != nil {
		t.Fatal(err)
	}
	key, err := LoadKey(keyFile)
	if err != nil {
		t.Fatal(err)
	}
	return Options{
		Dir: dir, Out: filepath.Join(t.TempDir(), "backups"), Project: "test", Recipient: public,
		Keep: DefaultRetention, Docker: fakeDocker(""), Now: func() time.Time { return start },
	}, key
}

func names(t *testing.T, dir string) (out []string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() != ".lock" {
			out = append(out, e.Name())
		}
	}
	return out
}

func TestRunAndRead(t *testing.T) {
	o, key := setup(t)
	if err := os.WriteFile(filepath.Join(o.Dir, deploy.CertDir, deploy.KeyFile), []byte("tls key"), 0o600); err != nil {
		t.Fatal(err)
	}
	st, err := Run(t.Context(), o)
	if err != nil {
		t.Fatal(err)
	}
	if st.File != "peergate-backup-netbird.example.com-20270115T030000Z.tar.age" || !slices.Equal(names(t, o.Out), []string{st.File}) {
		t.Errorf("file %q, directory %v", st.File, names(t, o.Out))
	}
	path := filepath.Join(o.Out, st.File)
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 || info.Size() != st.Size {
		t.Errorf("file info %+v, err %v, reported size %d", info, err, st.Size)
	}
	if saved, err := LoadState(o.Dir); err != nil || !saved.LastSuccess.Equal(start) || saved.Error != "" {
		t.Errorf("state %+v, err %v", saved, err)
	}
	if left, _ := filepath.Glob(filepath.Join(o.Dir, workPattern)); left != nil {
		t.Errorf("work directory left behind: %v", left)
	}

	parts := map[string]string{}
	m, err := Read(path, key, func(_ Manifest, p Part, r io.Reader) error {
		data, err := io.ReadAll(r)
		parts[p.Name] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if m.Domain != domain || m.Role != deploy.Primary || !m.Created.Equal(start) || m.Images["netbird-server"] != "netbirdio/netbird-server:0.86.0" {
		t.Errorf("manifest %+v", m)
	}
	secrets, _ := os.ReadFile(filepath.Join(o.Dir, deploy.SecretsName))
	want := map[string]string{
		"databases/netbird_idp.dump": "PGDMPnetbird_idp", "deployment/certs/privkey.pem": "tls key", "deployment/.env": string(secrets),
	}
	for name, content := range want {
		if parts[name] != content {
			t.Errorf("%s = %q", name, parts[name])
		}
	}
	// 3 databases, 1 volume, .env, 6 rendered files, 1 key.
	if len(parts) != 12 {
		t.Errorf("%d parts: %v", len(parts), m.Parts)
	}
}

func TestFailedRunLeavesNothing(t *testing.T) {
	o, _ := setup(t)
	if _, err := Run(t.Context(), o); err != nil {
		t.Fatal(err)
	}
	before := names(t, o.Out)
	for _, db := range databases {
		o.Docker = fakeDocker(db)
		o.Now = func() time.Time { return start.AddDate(1, 0, 0) }
		st, err := Run(t.Context(), o)
		if err == nil || !strings.Contains(err.Error(), "connection lost") || st.File != "" {
			t.Errorf("%s: state %+v, err %v", db, st, err)
		}
		if after := names(t, o.Out); !slices.Equal(after, before) {
			t.Errorf("%s: backups were %v, are %v", db, before, after)
		}
		if left, _ := filepath.Glob(filepath.Join(o.Dir, workPattern)); left != nil {
			t.Errorf("%s: dumps left behind: %v", db, left)
		}
	}
	if saved, err := LoadState(o.Dir); err != nil || saved.Error == "" || !saved.LastSuccess.Equal(start) {
		t.Errorf("state %+v, err %v", saved, err)
	}
	o.Docker = func(context.Context, io.Reader, io.Writer, ...string) error { return nil } // no container
	if _, err := Run(t.Context(), o); err == nil || !strings.Contains(err.Error(), "container of service") {
		t.Errorf("stopped server: err = %v", err)
	}
}

func TestBadCalls(t *testing.T) {
	good, _ := setup(t)
	for name, change := range map[string]func(*Options){
		"recipient":  func(o *Options) { o.Recipient = "AGE-SECRET-KEY-1" },
		"directory":  func(o *Options) { o.Dir = t.TempDir() },
		"keep daily": func(o *Options) { o.Keep.Daily = 0 },
	} {
		o := good
		change(&o)
		if _, err := Run(t.Context(), o); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if err := os.MkdirAll(good.Out, 0o700); err != nil {
		t.Fatal(err)
	}
	unlock, err := lock(filepath.Join(good.Out, ".lock"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Run(t.Context(), good); err == nil || !strings.Contains(err.Error(), "another backup") {
		t.Errorf("second run at the same time: err = %v", err)
	}
	unlock()
	if _, err := Run(t.Context(), good); err != nil {
		t.Error(err)
	}
}

func TestReadRefusesDamage(t *testing.T) {
	o, key := setup(t)
	st, err := Run(t.Context(), o)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(o.Out, st.File)
	good, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	flipped := bytes.Clone(good)
	flipped[len(good)/2] ^= 1
	for name, data := range map[string][]byte{
		"empty": nil, "cut": good[:len(good)-1], "cut in half": good[:len(good)/2], "flipped bit": flipped, "longer": append(bytes.Clone(good), 0),
	} {
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Read(path, key, nil); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if err := os.WriteFile(path, good, 0o600); err != nil {
		t.Fatal(err)
	}
	other, _ := age.GenerateX25519Identity()
	if _, err := Read(path, other, nil); err == nil || !strings.Contains(err.Error(), "does not belong") {
		t.Errorf("wrong key: err = %v", err)
	}
	if _, err := Read(path, key, nil); err != nil {
		t.Error(err)
	}
}

// An archive that was changed by someone who has the public key must not pass
// with the old checksums.
func TestReadChecksManifest(t *testing.T) {
	key, _ := age.GenerateX25519Identity()
	dir := t.TempDir()
	part := filepath.Join(dir, "part")
	if err := os.WriteFile(part, []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "backup")
	m := Manifest{Format: formatVersion, Parts: []Part{{Name: "x", Size: 4, SHA256: strings.Repeat("0", 64)}}}
	if _, err := writeArchive(path, m, map[string]string{"x": part}, key.Recipient()); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(path, key, nil); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Errorf("err = %v", err)
	}
	m = Manifest{Format: formatVersion + 1}
	if _, err := writeArchive(path, m, nil, key.Recipient()); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(path, key, nil); err == nil || !strings.Contains(err.Error(), "not supported") {
		t.Errorf("newer format: err = %v", err)
	}
}

func TestRetention(t *testing.T) {
	// One backup every 6 hours for a year.
	var times []time.Time
	for i := range 365 * 4 {
		times = append(times, start.Add(-time.Duration(i)*6*time.Hour))
	}
	gone := Retention{Daily: 7, Weekly: 4, Monthly: 6}.expired(times)
	kept := slices.DeleteFunc(slices.Clone(times), func(t time.Time) bool { return slices.Contains(gone, t) })
	var got []string
	for _, k := range kept {
		got = append(got, k.Format("01-02T15"))
	}
	// start is Friday 2027-01-15 03:00.
	want := []string{
		"01-15T03", "01-14T21", "01-14T15", "01-14T09", // last 24 hours
		"01-13T21", "01-12T21", "01-11T21", "01-10T21", "01-09T21", // days; 01-10 is also a week
		"01-03T21", "12-27T21", // weeks
		"12-31T21", "11-30T21", "10-31T21", "09-30T21", "08-31T21", // months
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("kept %v\nwant %v", got, want)
	}

	old := []time.Time{start.AddDate(-3, 0, 0)}
	if gone := (Retention{Daily: 1}).expired(old); len(gone) != 0 {
		t.Error("the only backup expired")
	}
	if gone := (Retention{Daily: 1}).expired(nil); len(gone) != 0 {
		t.Error("nothing expired into something")
	}
}

func TestKeepAll(t *testing.T) {
	o, _ := setup(t)
	old := fileName(domain, start.AddDate(-1, 0, 0))
	if err := errors.Join(os.MkdirAll(o.Out, 0o700), os.WriteFile(filepath.Join(o.Out, old), nil, 0o600)); err != nil {
		t.Fatal(err)
	}
	o.KeepAll = true
	if st, err := Run(t.Context(), o); err != nil || len(st.Removed) > 0 || !slices.Contains(names(t, o.Out), old) {
		t.Errorf("removed %v, left %v, %v", st.Removed, names(t, o.Out), err)
	}
}

func TestPruneTouchesOnlyOwnBackups(t *testing.T) {
	dir := t.TempDir()
	old := start.AddDate(-1, 0, 0)
	keep := []string{
		fileName(domain, start), fileName(domain, start.Add(-time.Hour)),
		fileName("other.example.com", old), "notes.txt", fileName(domain, old) + ".copy",
		filePrefix + domain + "-20260132T030000Z" + fileSuffix, // no such day
	}
	for _, name := range append(keep, fileName(domain, old)) {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	removed, err := prune(dir, domain, Retention{Daily: 1}, start)
	if err != nil || !slices.Equal(removed, []string{fileName(domain, old)}) {
		t.Errorf("removed %v, err %v", removed, err)
	}
	slices.Sort(keep)
	if got := names(t, dir); !slices.Equal(got, keep) {
		t.Errorf("left %v\nwant %v", got, keep)
	}
	// The clock was a year ahead before; the backup just made still stays.
	if err := os.WriteFile(filepath.Join(dir, fileName(domain, old)), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if removed, err := prune(dir, domain, Retention{Daily: 1}, old); err != nil || len(removed) != 0 {
		t.Errorf("removed %v, err %v", removed, err)
	}
}

func TestKeyFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "key")
	public, err := NewKey(path)
	if err != nil || !strings.HasPrefix(public, "age1") {
		t.Fatalf("public key %q, err %v", public, err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("key file %v, err %v", info, err)
	}
	if _, err := NewKey(path); err == nil {
		t.Error("a key was overwritten")
	}
	if err := os.WriteFile(path, []byte("AGE-SECRET-KEY-1BROKEN"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadKey(path); err == nil || strings.Contains(err.Error(), "BROKEN") {
		t.Errorf("err = %v", err)
	}
}
