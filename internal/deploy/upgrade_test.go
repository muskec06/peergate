package deploy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestUpgrade(t *testing.T) {
	now := time.Date(2027, 1, 15, 3, 0, 0, 0, time.UTC)
	o := Options{Role: Primary, Domain: "netbird.example.com", Dir: t.TempDir(), TLS: TLSACME, ACMEEmail: "a@example.com", Relays: []string{"r1.example.com", "r2.example.com"}}
	if _, err := Init(o); err != nil {
		t.Fatal(err)
	}
	// A stopped server stays stopped.
	if err := SaveActivation(o.Dir, false, now); err != nil {
		t.Fatal(err)
	}
	if images, files, err := PlanUpgrade(o.Dir); err != nil || len(images)+len(files) != 0 {
		t.Fatalf("an up to date deployment: %v %v %v", images, files, err)
	}
	if kept, err := Upgrade(o.Dir, now); err != nil || kept != "" {
		t.Fatalf("nothing to do, but kept %q, %v", kept, err)
	}

	compose := filepath.Join(o.Dir, "docker-compose.yml")
	current, err := os.ReadFile(compose)
	if err != nil {
		t.Fatal(err)
	}
	change := func(from, to string) string {
		text := strings.Replace(string(current), from, to, 1)
		if text == string(current) {
			t.Fatalf("%q is not in the Compose file", from)
		}
		if err := os.WriteFile(compose, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return text
	}
	server := "netbirdio/netbird-server:" + NetBirdVersion()

	change(server, "netbirdio/netbird-server:99.0.0")
	if _, _, err := PlanUpgrade(o.Dir); err == nil || !strings.Contains(err.Error(), "cannot go back") {
		t.Errorf("a newer NetBird: %v", err)
	}
	change("image: postgres:", "image: postgres:9.")
	if _, _, err := PlanUpgrade(o.Dir); err == nil || !strings.Contains(err.Error(), "PostgreSQL") {
		t.Errorf("another PostgreSQL: %v", err)
	}

	old := change(server, "netbirdio/netbird-server:0.1.0")
	images, files, err := PlanUpgrade(o.Dir)
	if err != nil || len(images) != 1 || images[0] != (ImageChange{"netbirdio/netbird-server", "0.1.0", NetBirdVersion()}) || len(files) != 1 {
		t.Fatalf("plan: %v %v %v", images, files, err)
	}
	secrets, _ := os.ReadFile(filepath.Join(o.Dir, SecretsName))
	kept, err := Upgrade(o.Dir, now)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(kept, "docker-compose.yml")); string(got) != old {
		t.Error("the old file was not kept")
	}
	if got, _ := os.ReadFile(compose); string(got) != string(current) {
		t.Error("the Compose file is not the one of this version")
	}
	if got, _ := os.ReadFile(filepath.Join(o.Dir, SecretsName)); string(got) != string(secrets) {
		t.Error("the secrets changed")
	}
	if a, _, err := LoadActivation(o.Dir); err != nil || a.Active {
		t.Errorf("the server became active: %+v, %v", a, err)
	}
}

func TestOlder(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want bool
	}{{"0.86.0", "0.86.0", false}, {"0.86.0", "0.100.0", true}, {"0.87.0", "0.86.9", false}, {"latest", "0.86.0", false}, {"0.86.0", "", false}} {
		if OlderVersion(tc.a, tc.b) != tc.want {
			t.Errorf("OlderVersion(%q, %q) = %v", tc.a, tc.b, !tc.want)
		}
	}
}
