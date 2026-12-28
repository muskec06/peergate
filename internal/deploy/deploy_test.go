package deploy

import (
	"bytes"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite the golden files in testdata")

func primary(dir string) Options {
	return Options{Role: Primary, Domain: "netbird.example.com", Dir: dir, TLS: TLSACME, ACMEEmail: "admin@example.com"}
}

func mustInit(t *testing.T, o Options) map[string]FileState {
	t.Helper()
	results, err := Init(o)
	if err != nil {
		t.Fatal(err)
	}
	states := map[string]FileState{}
	for _, r := range results {
		states[r.Name] = r.State
	}
	return states
}

func wantError(t *testing.T, o Options, text string) {
	t.Helper()
	if _, err := Init(o); err == nil || !strings.Contains(err.Error(), text) {
		t.Errorf("err = %v, want one with %q", err, text)
	}
}

func read(t *testing.T, path ...string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(path...))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestGolden(t *testing.T) {
	// Between them the two cover both roles and both TLS modes.
	standby := Options{Role: Standby, Domain: "netbird.example.com", TLS: TLSFiles}
	relays := []string{"relay1.example.com", "relay2.example.com"}
	primaryRelays, standbyRelays := primary(""), standby
	primaryRelays.Relays, standbyRelays.Relays = relays, relays
	for golden, o := range map[string]Options{
		"primary": primary(""), "standby": standby, "primary-relays": primaryRelays, "standby-relays": standbyRelays,
	} {
		dir := golden
		files, err := render(o, o.Role == Primary)
		if err != nil {
			t.Fatal(err)
		}
		if len(files) != len(fileOrder) {
			t.Errorf("%d files rendered, %d in fileOrder", len(files), len(fileOrder))
		}
		for _, name := range fileOrder {
			golden := filepath.Join("testdata", dir, name)
			if *update {
				if err := os.MkdirAll(filepath.Dir(golden), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(golden, files[name], 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if read(t, golden) != string(files[name]) {
				t.Errorf("%s differs; check it and run: go test ./internal/deploy -update", golden)
			}
		}
	}
}

func TestInitAndRepeat(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "new", "dir")
	for name, state := range mustInit(t, primary(dir)) {
		if state != Created {
			t.Errorf("first run: %s %s", name, state)
		}
	}
	if info, err := Load(dir); err != nil || info.Role != Primary || info.Domain != "netbird.example.com" || info.TLS != TLSACME || info.OwnRelay() != "" {
		t.Errorf("info %+v, err %v", info, err)
	}
	secrets := read(t, dir, SecretsName)
	if err := checkSecrets([]byte(secrets)); err != nil {
		t.Error(err)
	}
	if info, err := os.Stat(filepath.Join(dir, SecretsName)); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("secrets file: %v, err %v", info.Mode(), err)
	}
	if info, err := os.Stat(filepath.Join(dir, "config.yaml")); err != nil || info.Mode().Perm() != 0o644 {
		t.Errorf("config.yaml: %v, err %v", info.Mode(), err)
	}

	// No secret may appear in any other file.
	env, _ := parseEnv([]byte(secrets))
	for _, name := range fileOrder {
		content := read(t, dir, name)
		for _, k := range secretKeys {
			if strings.Contains(content, env[k.name]) {
				t.Errorf("%s holds the value of %s", name, k.name)
			}
		}
	}

	if err := os.Chmod(filepath.Join(dir, SecretsName), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, state := range mustInit(t, primary(dir)) {
		if state != Unchanged {
			t.Errorf("second run: %s %s", name, state)
		}
	}
	if info, _ := os.Stat(filepath.Join(dir, SecretsName)); info.Mode().Perm() != 0o600 {
		t.Errorf("second run left the secrets file at %v", info.Mode())
	}

	other := t.TempDir()
	mustInit(t, primary(other))
	if read(t, other, SecretsName) == secrets {
		t.Error("two deployments got the same secrets")
	}
}

func TestChangedFileNeedsForce(t *testing.T) {
	dir := t.TempDir()
	mustInit(t, primary(dir))
	secrets := read(t, dir, SecretsName)
	edited := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(edited, []byte("edited"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, routesName)); err != nil {
		t.Fatal(err)
	}

	wantError(t, primary(dir), "config.yaml")
	if read(t, edited) != "edited" {
		t.Error("the edited file was overwritten")
	}
	if _, err := os.Stat(filepath.Join(dir, routesName)); err == nil {
		t.Error("a refused run wrote a file")
	}

	o := primary(dir)
	o.Force = true
	states := mustInit(t, o)
	if states["config.yaml"] != Updated || states[routesName] != Created || states[SecretsName] != Unchanged {
		t.Errorf("states: %v", states)
	}
	if read(t, edited) == "edited" || read(t, dir, SecretsName) != secrets {
		t.Error("--force must overwrite the file and keep the secrets")
	}
}

func TestStandbySecrets(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	mustInit(t, primary(first))
	o := Options{Role: Standby, Domain: "netbird.example.com", Dir: second, TLS: TLSFiles, Force: true}
	wantError(t, o, "--secrets")

	o.SecretsFile = filepath.Join(first, SecretsName)
	mustInit(t, o)
	if read(t, second, SecretsName) != read(t, first, SecretsName) {
		t.Error("the standby has other secrets than the primary")
	}
	if info, err := os.Stat(filepath.Join(second, CertDir)); err != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("certificate directory: %v, err %v", info, err)
	}
	mustInit(t, o) // repeating with the same file is fine

	third := t.TempDir()
	mustInit(t, primary(third))
	o.SecretsFile = filepath.Join(third, SecretsName)
	wantError(t, o, "never replaces secrets")
}

func TestLostSecretsAreNotRegenerated(t *testing.T) {
	dir := t.TempDir()
	mustInit(t, primary(dir))
	if err := os.Remove(filepath.Join(dir, SecretsName)); err != nil {
		t.Fatal(err)
	}
	o := primary(dir)
	o.Force = true
	wantError(t, o, "is missing; restore it")
}

func TestBadSecretsFile(t *testing.T) {
	good := string(newSecrets())
	cases := map[string]string{
		"missing key": strings.Replace(good, "NB_AUTH_SECRET=", "OTHER=", 1),
		"short key":   strings.Replace(good, "NB_STORE_ENCRYPTION_KEY=", "NB_STORE_ENCRYPTION_KEY=c2hvcnQ=\n#", 1),
		"dollar sign": strings.Replace(good, "POSTGRES_PASSWORD=", "POSTGRES_PASSWORD=hunter2$", 1),
		"no key":      good + "hunter2\n",
		"duplicate":   good + "POSTGRES_PASSWORD=hunter2\n",
	}
	for name, content := range cases {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, SecretsName), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Init(primary(dir)); err == nil || strings.Contains(err.Error(), "hunter2") {
			t.Errorf("%s: err = %v", name, err)
		}
		if read(t, dir, SecretsName) != content {
			t.Errorf("%s: the secrets file was changed", name)
		}
	}
}

func TestValidate(t *testing.T) {
	for _, d := range []string{"", "localhost", "192.0.2.1", "https://netbird.example.com", "netbird.example.com:443",
		"Netbird.example.com", "a`b.example.com", "-a.example.com", "netbird.example.com.", "x.com\ny.com"} {
		o := primary(t.TempDir())
		o.Domain = d
		wantError(t, o, "domain")
	}
	o := primary(t.TempDir())
	o.Role = "backup"
	wantError(t, o, "role")
	wantError(t, primary(""), "directory")
	for _, mail := range []string{"", "admin", "a$b@example.com", "a\"b@example.com"} {
		o = primary(t.TempDir())
		o.ACMEEmail = mail
		wantError(t, o, "e-mail")
	}
	o.TLS = "none"
	wantError(t, o, "TLS mode")
	for _, relays := range [][]string{{"r1.example.com"}, {"r1.example.com", ""}, {"r.example.com", "r.example.com"},
		{"r1.example.com", "netbird.example.com"}, {"r1.example.com", "192.0.2.1"}, {"a.example.com", "b.example.com", "c.example.com"}} {
		o = primary(t.TempDir())
		o.Relays = relays
		wantError(t, o, "relay")
	}
}

// Compose itself must accept the files. The daemon is not needed for this.
func TestComposeConfig(t *testing.T) {
	if exec.Command("docker", "compose", "version").Run() != nil {
		t.Skip("docker compose is not installed")
	}
	// An empty DNS token must stop Compose, not end in a self-signed certificate.
	unset := primary(t.TempDir())
	mustInit(t, unset)
	if CheckSecretsFile(unset.Dir, TLSACME) == nil || CheckSecretsFile(unset.Dir, TLSFiles) != nil {
		t.Error("the empty DNS token matters in TLS mode acme only")
	}
	out, err := exec.Command("docker", "compose", "-f", filepath.Join(unset.Dir, "docker-compose.yml"), "config", "-q").CombinedOutput()
	if err == nil || !strings.Contains(string(out), DNSTokenKey) {
		t.Errorf("empty DNS token: err %v, output %s", err, out)
	}

	services := func(o Options, args ...string) string {
		mustInit(t, o)
		args = append([]string{"compose", "-f", filepath.Join(o.Dir, "docker-compose.yml")}, args...)
		cmd := exec.Command("docker", append(args, "config", "--services")...)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil || stderr.Len() > 0 {
			t.Fatalf("docker compose config: %v\n%s", err, stderr.String())
		}
		return string(out)
	}
	p := primary(t.TempDir())
	token := strings.Replace(string(newSecrets()), DNSTokenKey+"=", DNSTokenKey+"=test", 1)
	p.SecretsFile = filepath.Join(t.TempDir(), "secrets")
	if err := os.WriteFile(p.SecretsFile, []byte(token), 0o600); err != nil {
		t.Fatal(err)
	}
	if s := services(p); !strings.Contains(s, "netbird-server") {
		t.Errorf("primary services: %s", s)
	}
	s := Options{Role: Standby, Domain: p.Domain, TLS: TLSFiles, Dir: t.TempDir(), SecretsFile: filepath.Join(p.Dir, SecretsName)}
	if out := services(s); strings.Contains(out, "netbird-server") || !strings.Contains(out, "traefik") {
		t.Errorf("a standby starts by itself: %s", out)
	}
	if out := services(s, "--profile", "active"); !strings.Contains(out, "netbird-server") {
		t.Errorf("an activated standby starts: %s", out)
	}
}

// Docker opens published ports past the firewall of the host.
func TestPublishedPorts(t *testing.T) {
	open := []string{"80:80", "443:443", "3478:3478/udp"}
	for _, relays := range [][]string{nil, {"relay1.example.com", "relay2.example.com"}} {
		o := primary("")
		o.Relays = relays
		files, err := render(o, true)
		if err != nil {
			t.Fatal(err)
		}
		found := 0
		for _, m := range regexp.MustCompile(`(?m)^ +- "([0-9.:]+:[0-9]+(?:/udp)?)"`).FindAllStringSubmatch(string(files["docker-compose.yml"]), -1) {
			found++
			if !slices.Contains(open, m[1]) && !strings.HasPrefix(m[1], "127.0.0.1:") {
				t.Errorf("the port %s is open to everybody", m[1])
			}
		}
		if found != 4 {
			t.Errorf("found %d ports, want 4", found)
		}
	}
}
