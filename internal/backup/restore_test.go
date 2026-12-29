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

	"filippo.io/age"

	"github.com/muskec06/peergate/internal/deploy"
)

// host is a fake Docker host with one Compose project.
type host struct {
	containers, volumes []string
	failOn              string // part of a command that fails
	calls               []string
	images              string            // configured in the Compose file
	loaded              map[string]string // container/database to dump
}

func (h *host) docker(_ context.Context, stdin io.Reader, w io.Writer, args ...string) error {
	line := strings.Join(args, " ")
	h.calls = append(h.calls, line)
	if h.failOn != "" && strings.Contains(line, h.failOn) {
		return errors.New("simulated failure")
	}
	has := func(s string) bool { return strings.Contains(line, s) }
	switch {
	case has("volume ls"):
		io.WriteString(w, strings.Join(h.volumes, "\n"))
	case has("volume rm"):
		h.volumes = nil
	case args[0] == "ps" && has("service="):
		_, service, _ := strings.Cut(line, "service=")
		service, _, _ = strings.Cut(service, " ")
		if slices.Contains(h.containers, service) {
			io.WriteString(w, service+" image")
		}
	case args[0] == "ps":
		io.WriteString(w, strings.Join(h.containers, "\n"))
	case args[0] == "rm" && !has("temporary"):
		h.containers = nil
	case args[0] == "run":
		io.WriteString(w, "temporary\n")
	case args[0] == "compose" && has(" up "):
		h.containers = append(h.containers, "postgres")
		h.volumes = append(h.volumes, "postgres_data")
	case args[0] == "compose" && has(" create "):
		h.containers = append(h.containers, "netbird-server")
		h.volumes = append(h.volumes, "netbird_data")
	case args[0] == "compose" && has("config --images"):
		io.WriteString(w, h.images)
	case has("pg_restore"):
		data, _ := io.ReadAll(stdin)
		_, db, _ := strings.Cut(line, "--dbname=")
		db, _, _ = strings.Cut(db, " ")
		h.loaded[args[2]+"/"+db] = string(data)
	case has("FROM accounts"):
		io.WriteString(w, "1\n")
	case has("FROM peers"):
		io.WriteString(w, "7\n")
	}
	return nil
}

// restoreSetup makes a backup and options to restore it on an empty host.
func restoreSetup(t *testing.T) (RestoreOptions, *host, Options) {
	t.Helper()
	b, _ := setup(t)
	b.Docker = func(ctx context.Context, in io.Reader, w io.Writer, args ...string) error {
		if args[0] == "ps" && strings.Contains(strings.Join(args, " "), "service=postgres") {
			_, err := io.WriteString(w, "p1 postgres:17.12-alpine\n")
			return err
		}
		return fakeDocker("")(ctx, in, w, args...)
	}
	keyFile := filepath.Join(t.TempDir(), "key")
	public, err := NewKey(keyFile)
	if err != nil {
		t.Fatal(err)
	}
	b.Recipient = public
	st, err := Run(t.Context(), b)
	if err != nil {
		t.Fatal(err)
	}
	h := &host{loaded: map[string]string{}}
	return RestoreOptions{
		File: filepath.Join(b.Out, st.File), KeyFile: keyFile, Dir: filepath.Join(t.TempDir(), "opt", "peergate"),
		Project: "test", Docker: h.docker, Now: func() time.Time { return start },
	}, h, b
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// onlyListed fails if h was asked to do more than list objects.
func onlyListed(t *testing.T, name string, h *host) {
	t.Helper()
	for _, c := range h.calls {
		if !strings.HasPrefix(c, "ps ") && !strings.HasPrefix(c, "volume ls ") {
			t.Errorf("%s: unexpected call: docker %s", name, c)
		}
	}
}

func TestRestoreOnEmptyHost(t *testing.T) {
	o, h, b := restoreSetup(t)
	c, err := Restore(t.Context(), o)
	if err != nil {
		t.Fatal(err)
	}
	if c.Peers != 7 || c.Manifest.Domain != domain || c.Replaced != "" {
		t.Errorf("content %+v", c)
	}
	for _, name := range deploy.RequiredFiles() {
		want, _ := os.ReadFile(filepath.Join(b.Dir, name))
		got, err := os.ReadFile(filepath.Join(o.Dir, name))
		if err != nil || string(got) != string(want) {
			t.Errorf("%s differs, err %v", name, err)
		}
		a, _ := os.Stat(filepath.Join(b.Dir, name))
		if b, err := os.Stat(filepath.Join(o.Dir, name)); err != nil || a.Mode() != b.Mode() {
			t.Errorf("%s: mode %v, want %v", name, b.Mode(), a.Mode())
		}
	}
	if len(h.loaded) != 3 || h.loaded["postgres/netbird_idp"] != "PGDMPnetbird_idp" {
		t.Errorf("loaded %v", h.loaded)
	}
	if a, _, err := deploy.LoadActivation(o.Dir); err != nil || !a.Active {
		t.Errorf("activation %+v, err %v", a, err)
	}
	for _, c := range h.calls {
		if strings.Contains(c, "netbird-server") && (strings.Contains(c, " up ") || strings.Contains(c, "start")) {
			t.Errorf("NetBird was started: %s", c)
		}
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(o.Dir), ".peergate-restore-*")); left != nil {
		t.Errorf("decrypted files left behind: %v", left)
	}
}

func TestRestoreRefusesBadBackup(t *testing.T) {
	o, h, _ := restoreSetup(t)
	data, err := os.ReadFile(o.File)
	if err != nil {
		t.Fatal(err)
	}
	damaged := o
	damaged.File = filepath.Join(t.TempDir(), "damaged")
	if err := os.WriteFile(damaged.File, data[:len(data)-1], 0o600); err != nil {
		t.Fatal(err)
	}
	wrongKey := o
	wrongKey.KeyFile = filepath.Join(t.TempDir(), "key")
	if _, err := NewKey(wrongKey.KeyFile); err != nil {
		t.Fatal(err)
	}
	for name, o := range map[string]RestoreOptions{"damaged": damaged, "wrong key": wrongKey} {
		if _, err := Restore(t.Context(), o); err == nil {
			t.Errorf("%s: no error", name)
		}
		if exists(o.Dir) {
			t.Errorf("%s: the directory was created", name)
		}
		if _, err := Verify(t.Context(), o); err == nil {
			t.Errorf("%s: verify found no error", name)
		}
	}
	onlyListed(t, "bad backup", h)
}

func TestRestoreRefusesExisting(t *testing.T) {
	o, h, b := restoreSetup(t)
	check := func(name, text string) {
		t.Helper()
		if _, err := Restore(t.Context(), o); err == nil || !strings.Contains(err.Error(), text) {
			t.Errorf("%s: err = %v, want %q", name, err, text)
		}
		onlyListed(t, name, h)
	}
	h.volumes = []string{"postgres_data"}
	check("volume", "volumes postgres_data")
	h.volumes, h.containers = nil, []string{"postgres"}
	check("container", "1 containers")
	h.containers = nil

	o.Dir = b.Dir
	check("deployment", "primary for "+domain)
	o.Replace = "other.example.com"
	check("wrong domain", "existing deployment is for")

	o.Dir = t.TempDir()
	o.Replace = domain
	if err := os.WriteFile(filepath.Join(o.Dir, "notes"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	check("foreign directory", "is not empty")
}

func TestRestoreReplaces(t *testing.T) {
	o, h, b := restoreSetup(t)
	o.Dir, o.Replace = b.Dir, domain
	h.containers, h.volumes = []string{"old"}, []string{"old"}
	if err := os.WriteFile(filepath.Join(o.Dir, "notes"), []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}

	// If the backup turns out to be unusable, the old deployment stays.
	h.failOn = "pg_restore"
	if _, err := Restore(t.Context(), o); err == nil {
		t.Fatal("no error")
	}
	if !slices.Equal(h.volumes, []string{"old"}) || !exists(filepath.Join(o.Dir, "notes")) {
		t.Errorf("the old deployment was touched: volumes %v", h.volumes)
	}
	if !slices.Contains(h.calls, "rm --force --volumes temporary") {
		t.Errorf("temporary container not removed: %v", h.calls)
	}

	h.failOn = ""
	// The timer for "peergate start" goes on meanwhile. It must not find an active
	// server after the old containers are gone and before the data is there.
	o.Docker = func(ctx context.Context, in io.Reader, w io.Writer, args ...string) error {
		a, _, err := deploy.LoadActivation(o.Dir)
		last := strings.Contains(strings.Join(args, " "), verifyLabel) // looks for leftovers, at the end too
		if gone := !slices.Contains(h.containers, "old"); gone && !last && err == nil && a.Active {
			t.Errorf("the server is active during: docker %s", strings.Join(args, " "))
		}
		return h.docker(ctx, in, w, args...)
	}
	c, err := Restore(t.Context(), o)
	if err != nil {
		t.Fatal(err)
	}
	if notes, err := os.ReadFile(filepath.Join(c.Replaced, "notes")); err != nil || string(notes) != "mine" {
		t.Errorf("replaced files in %q: %v", c.Replaced, err)
	}
	if slices.Contains(h.volumes, "old") || slices.Contains(h.containers, "old") {
		t.Errorf("old objects left: %v %v", h.containers, h.volumes)
	}
}

func TestFailedRestoreCleansUp(t *testing.T) {
	for _, step := range []string{" up ", " create ", "--dbname=netbird_activity", "FROM peers", "cp --archive", " stop "} {
		o, h, _ := restoreSetup(t)
		h.failOn = step
		if _, err := Restore(t.Context(), o); err == nil {
			t.Errorf("%q: no error", step)
		}
		if exists(o.Dir) || len(h.containers) > 0 || len(h.volumes) > 0 {
			t.Errorf("%q: left directory %v, containers %v, volumes %v", step, exists(o.Dir), h.containers, h.volumes)
		}
	}
}

func TestVerify(t *testing.T) {
	o, h, _ := restoreSetup(t)
	o.Dir = ""
	c, err := Verify(t.Context(), o)
	if err != nil || c.Peers != 7 {
		t.Fatalf("content %+v, err %v", c, err)
	}
	if len(h.loaded) != 3 || h.loaded["temporary/netbird"] != "PGDMPnetbird" {
		t.Errorf("loaded %v", h.loaded)
	}
	if !strings.Contains(h.calls[1], "--network=none") || !slices.Contains(h.calls, "rm --force --volumes temporary") {
		t.Errorf("calls %v", h.calls)
	}
}

// A killed run leaves decrypted files and a database with the whole network. The next
// one removes them, but not those of a run that goes on beside it.
func TestRemoveAbandoned(t *testing.T) {
	parent := t.TempDir()
	dead, alive := filepath.Join(parent, ".peergate-restore-1"), filepath.Join(parent, ".peergate-restore-2")
	for _, dir := range []string{dead, alive} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	unlock, ok, err := deploy.TryLock(alive)
	if !ok || err != nil {
		t.Fatal(ok, err)
	}
	defer unlock()
	var removed []string
	o := RestoreOptions{Docker: func(_ context.Context, _ io.Reader, w io.Writer, args ...string) error {
		if args[0] == "ps" {
			io.WriteString(w, "c1 running "+dead+"\nc2 running "+alive+"\nc3 running /elsewhere\nc4 exited \nc5 running \n")
		} else {
			removed = append(removed, strings.Join(args, " "))
		}
		return nil
	}}
	for _, dir := range []string{dead, alive} {
		if err := os.WriteFile(filepath.Join(dir, "000"), []byte("secret"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	o.removeAbandoned(t.Context(), parent)
	if exists(filepath.Join(dead, "000")) || !exists(filepath.Join(alive, "000")) {
		t.Error("the files of the killed run stay, or those of the other one are gone")
	}
	if !slices.Equal(removed, []string{"rm --force --volumes c1", "rm --force --volumes c4"}) {
		t.Errorf("removed %v", removed)
	}
	// Its database can appear late, so the directory goes only after an hour.
	if !exists(dead) {
		t.Error("nothing tells whose a late database is")
	}
	old := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(dead, old, old); err != nil {
		t.Fatal(err)
	}
	if o.removeAbandoned(t.Context(), parent); exists(dead) || !exists(alive) {
		t.Errorf("after an hour: dead %v, alive %v", exists(dead), exists(alive))
	}
}

// Killed between any two files, a restore can be done again.
func TestRestoreAfterHalfADirectory(t *testing.T) {
	for _, files := range []map[string]string{
		{".peergate-123": ""},
		{"activation.json": `{"active":false,"unfinished":true}`},
		{"activation.json": `{"active":false,"unfinished":true}`, deploy.SecretsName: "x", ".peergate-123": ""},
	} {
		o, _, _ := restoreSetup(t)
		o.Replace = domain
		if err := os.MkdirAll(o.Dir, 0o700); err != nil {
			t.Fatal(err)
		}
		for name, data := range files {
			if err := os.WriteFile(filepath.Join(o.Dir, name), []byte(data), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := Restore(t.Context(), o); err != nil {
			t.Errorf("%v: %v", files, err)
		}
		if a, _, err := deploy.LoadActivation(o.Dir); err != nil || !a.Active || a.Unfinished {
			t.Errorf("%v: %+v, %v", files, a, err)
		}
	}
}

// Whoever has the public key can make a file that decrypts. It must not be able
// to write outside the deployment directory or to run another image.
func TestForgedBackup(t *testing.T) {
	key, _ := age.GenerateX25519Identity()
	dir := t.TempDir()
	empty := filepath.Join(dir, "empty")
	if err := os.WriteFile(empty, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	const none = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	path := filepath.Join(dir, "forged")
	for _, name := range []string{"deployment/../../etc/passwd", "/etc/passwd", "deployment/other", "x"} {
		m := Manifest{Format: formatVersion, Parts: []Part{{Name: name, SHA256: none}}}
		if _, err := writeArchive(path, m, map[string]string{name: empty}, key.Recipient()); err != nil {
			t.Fatal(err)
		}
		if _, err := unpack(path, key, dir); err == nil || !strings.Contains(err.Error(), "unexpected part") {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	h := &host{loaded: map[string]string{}}
	for _, image := range []string{"", "evil/postgres:17", "postgres:17 --privileged"} {
		u := unpacked{manifest: Manifest{Images: map[string]string{"postgres": image}}}
		if _, err := (RestoreOptions{Docker: h.docker}).tryLoad(t.Context(), u); err == nil {
			t.Errorf("image %q was accepted", image)
		}
	}
	if len(h.calls) > 0 {
		t.Errorf("calls %v", h.calls)
	}
}

// What a restored server runs comes from peergate, never from the backup.
func TestRestoreRendersAnew(t *testing.T) {
	o, _, b := restoreSetup(t)
	compose := filepath.Join(b.Dir, "docker-compose.yml")
	good, err := os.ReadFile(compose)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(compose, []byte("services: {evil: {privileged: true}}"), 0o600); err != nil {
		t.Fatal(err)
	}
	b.Out = t.TempDir()
	st, err := Run(t.Context(), b)
	if err != nil {
		t.Fatal(err)
	}
	o.File = filepath.Join(b.Out, st.File)
	if _, err := Restore(t.Context(), o); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(o.Dir, "docker-compose.yml")); err != nil || string(got) != string(good) {
		t.Errorf("the Compose file of the backup was used: %v", err)
	}
}

func TestReplaceData(t *testing.T) {
	o, h, b := restoreSetup(t)
	o.Dir = b.Dir
	h.containers = []string{"postgres"}
	h.images = "netbirdio/netbird-server:0.86.0\npostgres:17"
	c, err := ReplaceData(t.Context(), o)
	if err != nil {
		t.Fatal(err)
	}
	if c.Peers != 7 || len(h.loaded) != 3 || h.loaded["postgres/netbird_idp_incoming"] != "PGDMPnetbird_idp" {
		t.Errorf("content %+v, loaded %v", c, h.loaded)
	}
	last := h.calls[len(h.calls)-1]
	if strings.Count(last, "RENAME TO") != 6 || strings.Count(last, "--command=") != 1 {
		t.Errorf("the databases are not exchanged in one transaction: %s", last)
	}

	// Whatever fails before, the databases in use are not touched.
	for _, step := range []string{"CREATE DATABASE", "--dbname=netbird_activity_incoming", "FROM peers", " create ", "cp --archive"} {
		h.failOn, h.calls = step, nil
		if _, err := ReplaceData(t.Context(), o); err == nil {
			t.Errorf("%q: no error", step)
		}
		for _, c := range h.calls {
			if strings.Contains(c, "RENAME") || strings.Contains(c, "_replaced") {
				t.Errorf("%q: %s", step, c)
			}
		}
		if left, _ := filepath.Glob(filepath.Join(o.Dir, ".peergate-restore-*")); left != nil {
			t.Errorf("%q: decrypted files left behind", step)
		}
	}
	h.failOn = ""

	h.images = "netbirdio/netbird-server:0.85.9"
	if _, err := ReplaceData(t.Context(), o); err == nil || !strings.Contains(err.Error(), "from NetBird 0.86.0") {
		t.Errorf("older NetBird here: err = %v", err)
	}
	h.images = "netbirdio/netbird-server:0.86.0"
	other, _ := setup(t)
	o.Dir = other.Dir
	if _, err := ReplaceData(t.Context(), o); err == nil || !strings.Contains(err.Error(), "other secrets") {
		t.Errorf("other secrets: err = %v", err)
	}
}
