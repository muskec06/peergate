package deploy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestActivation(t *testing.T) {
	routes := func(dir string) string {
		s := read(t, dir, routesName)
		if active := strings.Contains(s, "PathPrefix(`/api`)"); active == strings.Contains(s, "HostSNI(") {
			t.Errorf("routes for both states or none: %s", s)
		} else if active {
			return ""
		}
		return s
	}
	p := primary(t.TempDir())
	mustInit(t, p)
	if a, decided, err := LoadActivation(p.Dir); !a.Active || decided || err != nil || routes(p.Dir) != "" {
		t.Errorf("new primary: %+v, %v, %v, routes %q", a, decided, err, routes(p.Dir))
	}
	s := Options{Role: Standby, Domain: p.Domain, TLS: TLSFiles, Dir: t.TempDir(), SecretsFile: filepath.Join(p.Dir, SecretsName)}
	mustInit(t, s)
	if a, decided, err := LoadActivation(s.Dir); a.Active || decided || err != nil || !strings.Contains(routes(s.Dir), "tls: {}") {
		t.Errorf("new standby: %+v, %v, %v, routes %q", a, decided, err, routes(s.Dir))
	}

	// The two change places; rendering again keeps that.
	now := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, o := range []Options{p, s} {
		active := o.Role == Standby
		if err := SaveActivation(o.Dir, active, now); err != nil {
			t.Fatal(err)
		}
		mustInit(t, o)
		if a, decided, err := LoadActivation(o.Dir); a.Active != active || !decided || err != nil || !a.Since.Equal(now) {
			t.Errorf("%s: %+v, %v, %v", o.Role, a, decided, err)
		}
		if (routes(o.Dir) == "") != active {
			t.Errorf("%s: routes %q", o.Role, routes(o.Dir))
		}
	}
	if !strings.Contains(routes(p.Dir), "HostSNI(`netbird.example.com`)") || !strings.Contains(routes(p.Dir), "certResolver: letsencrypt") {
		t.Errorf("routes of the primary: %s", routes(p.Dir))
	}
	if err := os.WriteFile(filepath.Join(p.Dir, activationName), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := LoadActivation(p.Dir); err == nil {
		t.Error("damaged file: no error")
	}
}
