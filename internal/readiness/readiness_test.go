package readiness

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/muskec06/peergate/internal/backup"
	"github.com/muskec06/peergate/internal/deploy"
)

const (
	domain = "netbird.example.com"
	relay  = "relay-2.example.com"
)

var now = time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)

// world is a healthy pair of servers that a test then breaks.
type world struct {
	*testing.T
	w     *Watcher
	certs map[string]time.Time // name -> end
	relay error
}

func newWorld(t *testing.T) *world {
	t.Helper()
	x := &world{T: t, certs: map[string]time.Time{domain: now.AddDate(0, 2, 0), relay: now.AddDate(0, 2, 0)}}
	x.w = New(t.TempDir(), t.TempDir())
	x.w.Now = func() time.Time { return now }
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	make509 := func(name string, ends time.Time, parent *x509.Certificate) *x509.Certificate {
		c := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: name}, DNSNames: []string{name}, NotBefore: now.AddDate(-1, 0, 0), NotAfter: ends}
		if parent == nil {
			c.IsCA, c.BasicConstraintsValid, parent = true, true, c
		}
		der, err := x509.CreateCertificate(rand.Reader, c, parent, &key.PublicKey, key)
		if err != nil {
			t.Fatal(err)
		}
		c, err = x509.ParseCertificate(der)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	ca := make509("ca", now.AddDate(5, 0, 0), nil)
	x.w.Roots = x509.NewCertPool()
	x.w.Roots.AddCert(ca)
	x.w.Cert = func(_ context.Context, name string) ([]*x509.Certificate, error) {
		ends, ok := x.certs[name]
		if !ok {
			return nil, errors.New("no answer")
		}
		return []*x509.Certificate{make509(name, ends, ca)}, nil
	}
	x.w.Relay = func(_ context.Context, name string) error {
		if name != relay {
			t.Errorf("asked for the relay %s", name)
		}
		return x.relay
	}
	x.info(deploy.Info{Role: deploy.Primary, Domain: domain, TLS: deploy.TLSACME, Relays: []string{"relay-1.example.com", relay}})
	x.backup(8*time.Hour, 1000)
	name := x.backup(2*time.Hour, 1000)
	x.save(x.w.Dir, "backup-state.json", backup.State{Finished: now.Add(-2 * time.Hour)})
	x.save(x.w.Backups, "backup-served.json", backup.Served{Time: now.Add(-time.Hour), Name: name})
	return x
}

func (x *world) save(dir, name string, v any) {
	x.Helper()
	data, err := json.Marshal(v)
	if err == nil {
		err = os.WriteFile(filepath.Join(dir, name), data, 0o600)
	}
	if err != nil {
		x.Fatal(err)
	}
}

func (x *world) info(i deploy.Info) { x.save(x.w.Dir, "peergate.json", i) }

func (x *world) backup(age time.Duration, size int) string {
	x.Helper()
	name := "peergate-backup-" + domain + "-" + now.Add(-age).Format("20060102T150405Z") + ".tar.age"
	if _, ok := backup.Created(name, domain); !ok {
		x.Fatalf("%s is not the name of a backup", name)
	}
	if err := os.WriteFile(filepath.Join(x.w.Backups, name), make([]byte, size), 0o600); err != nil {
		x.Fatal(err)
	}
	return name
}

func (x *world) noBackups() {
	x.Helper()
	x.w.Backups = x.TempDir()
}

func TestHealthy(t *testing.T) {
	r := newWorld(t).w.Look(t.Context())
	if len(r.Problems) != 0 || r.Error != "" || !r.Active || r.Domain != domain || r.Standby.Name != relay ||
		!r.Backup.Newest.Equal(now.Add(-2*time.Hour)) || r.Backup.Count != 2 || !r.Standby.Copied.Equal(*r.Backup.Newest) ||
		!r.CertExpires.Equal(now.AddDate(0, 2, 0)) || !r.Standby.CertExpires.Equal(now.AddDate(0, 2, 0)) {
		t.Errorf("%+v", r)
	}
	if data, err := json.Marshal(r); err != nil || strings.Contains(string(data), "null") {
		t.Errorf("%s %v", data, err)
	}
}

func TestProblems(t *testing.T) {
	served := func(x *world, visit, copied time.Duration) {
		x.save(x.w.Backups, "backup-served.json", backup.Served{Time: now.Add(-visit), Name: x.backup(copied, 1000)})
	}
	for name, tc := range map[string]struct {
		do   func(*world)
		want []Problem
	}{
		"backup failed": {func(x *world) {
			x.save(x.w.Dir, "backup-state.json", backup.State{Finished: now, Error: "disk full"})
		}, []Problem{BackupFailed}},
		"backup old": {func(x *world) {
			x.noBackups()
			served(x, time.Hour, 14*time.Hour)
		}, []Problem{BackupOld}},
		"backup shrunk":       {func(x *world) { x.backup(time.Hour, 499) }, []Problem{BackupShrunk}},
		"no backup, no visit": {func(x *world) { x.noBackups() }, []Problem{BackupNone, StandbyNeverCame}},
		"no directory":        {func(x *world) { x.w.Backups = filepath.Join(x.w.Dir, "none") }, []Problem{BackupNone, StandbyNeverCame}},
		"standby late":        {func(x *world) { served(x, 4*time.Hour, 2*time.Hour) }, []Problem{StandbyLate}},
		"standby cannot copy": {func(x *world) {
			x.noBackups()
			served(x, time.Hour, 11*time.Hour)
			x.backup(5*time.Hour, 1000)
		}, []Problem{StandbyCopyOld}},
		"standby is away":      {func(x *world) { delete(x.certs, relay) }, []Problem{StandbyUnreachable}},
		"relay of the standby": {func(x *world) { x.relay = errors.New("502") }, []Problem{StandbyRelayDown}},
		"all of the standby": {func(x *world) {
			delete(x.certs, relay)
			x.relay = errors.New("no answer")
		}, []Problem{StandbyUnreachable}},
		"standby cert ends":       {func(x *world) { x.certs[relay] = now.AddDate(0, 0, 13) }, []Problem{StandbyCertExpires}},
		"standby cert has ended":  {func(x *world) { x.certs[relay] = now.AddDate(0, 0, -1) }, []Problem{StandbyCertInvalid}},
		"own cert ends":           {func(x *world) { x.certs[domain] = now.AddDate(0, 0, 13) }, []Problem{CertExpiring}},
		"own cert is not trusted": {func(x *world) { x.w.Roots = x509.NewCertPool() }, []Problem{CertInvalid, StandbyCertInvalid}},
		"no answer":               {func(x *world) { delete(x.certs, domain) }, []Problem{CertMissing}},
		"no standby": {func(x *world) {
			x.info(deploy.Info{Role: deploy.Primary, Domain: domain, TLS: deploy.TLSACME})
		}, []Problem{StandbyNone}},
		"this is the standby": {func(x *world) {
			x.info(deploy.Info{Role: deploy.Standby, Domain: domain, TLS: deploy.TLSACME})
		}, []Problem{NotActive}},
		"no deployment": {func(x *world) { x.w.Dir = x.w.Backups }, []Problem{Unreadable}},
		"broken state": {func(x *world) {
			if err := os.WriteFile(filepath.Join(x.w.Dir, "backup-state.json"), []byte("{"), 0o600); err != nil {
				x.Fatal(err)
			}
		}, []Problem{Unreadable}},
	} {
		t.Run(name, func(t *testing.T) {
			x := newWorld(t)
			tc.do(x)
			r := x.w.Look(t.Context())
			if !slices.Equal(r.Problems, tc.want) || (r.Error != "") != slices.Contains(tc.want, Unreadable) {
				t.Errorf("%v %q, want %v", r.Problems, r.Error, tc.want)
			}
		})
	}
}

func TestCertAt(t *testing.T) {
	srv := httptest.NewTLSServer(nil)
	chain, err := certAt(t.Context(), srv.Listener.Addr().String(), "example.com")
	if err != nil || len(chain) != 1 || !chain[0].Equal(srv.Certificate()) {
		t.Errorf("%d certificates, %v", len(chain), err)
	}
	srv.Close()
	if _, err := certAt(t.Context(), srv.Listener.Addr().String(), "example.com"); err == nil {
		t.Error("no error without a server")
	}
}

func TestRunKeepsAReport(t *testing.T) {
	w := newWorld(t).w
	if w.Current() != nil {
		t.Fatal("a report before the first look")
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { w.Run(ctx, time.Hour); close(done) }()
	for i := 0; w.Current() == nil && i < 500; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	<-done
	if r := w.Current(); r == nil || !r.Active {
		t.Errorf("%+v", r)
	}
}

func TestRelayAt(t *testing.T) {
	for status, up := range map[int]bool{http.StatusUpgradeRequired: true, http.StatusNotFound: true, http.StatusBadGateway: false, http.StatusGatewayTimeout: false} {
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }))
		if err := relayAt(t.Context(), srv.URL+"/relay"); (err == nil) != up {
			t.Errorf("%d: %v", status, err)
		}
		srv.Close()
		if err := relayAt(t.Context(), srv.URL+"/relay"); err == nil {
			t.Error("no error without a server")
		}
	}
}
