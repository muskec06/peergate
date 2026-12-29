package hostcheck

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"maps"
	"math/big"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/muskec06/peergate/internal/deploy"
)

const domain = "netbird.example.com"

var now = time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)

// goodHost is a host that passes everything.
func goodHost() System {
	return System{
		OS: "linux", Arch: "amd64", CPUs: 2,
		Now:          func() time.Time { return now },
		Memory:       func() (uint64, error) { return 1950 << 20, nil },
		FreeDisk:     func(string) (uint64, error) { return 40 << 30, nil },
		ClockSynced:  func() (bool, error) { return true, nil },
		HasIPv6:      func() bool { return true },
		Listening:    func(string) (map[int]string, error) { return map[int]string{22: "0.0.0.0"}, nil },
		Docker:       fakeDocker("29.1.0", "5.0.1", ""),
		Lookup:       func(context.Context, string) ([]netip.Addr, error) { return addrs("203.0.113.7"), nil },
		Addresses:    func() ([]netip.Addr, error) { return addrs("127.0.0.1", "203.0.113.7"), nil },
		ServedCert:   func(context.Context, string) ([]*x509.Certificate, error) { return nil, errors.New("refused") },
		TrustedRoots: x509.NewCertPool(),
	}
}

func addrs(list ...string) (out []netip.Addr) {
	for _, a := range list {
		out = append(out, netip.MustParseAddr(a))
	}
	return out
}

func fakeDocker(server, compose, ports string) func(context.Context, ...string) (string, error) {
	return func(_ context.Context, args ...string) (string, error) {
		out := map[string]string{"version": server, "compose": compose, "ps": ports}[args[0]]
		if out == "" && args[0] != "ps" {
			return "", errors.New("not found")
		}
		return out, nil
	}
}

func find(t *testing.T, results []Result, name string) Result {
	t.Helper()
	for _, r := range results {
		if r.Name == name {
			return r
		}
	}
	t.Fatalf("no result %q in %+v", name, results)
	return Result{}
}

func TestGoodHost(t *testing.T) {
	for _, r := range Run(t.Context(), goodHost(), "") {
		if r.Level != Pass || r.Detail == "" {
			t.Errorf("%+v", r)
		}
	}
}

func TestHostProblems(t *testing.T) {
	broken := errors.New("broken")
	busy := func(network string) (map[int]string, error) {
		if network == "tcp" {
			return map[int]string{443: "127.0.0.1"}, nil
		}
		return nil, nil
	}
	cases := map[string]struct {
		change func(*System)
		name   string
		want   Level
	}{
		"macOS":          {func(s *System) { s.OS = "darwin" }, "platform", Fail},
		"32 bit":         {func(s *System) { s.Arch = "arm" }, "platform", Fail},
		"1 GB":           {func(s *System) { s.Memory = func() (uint64, error) { return 1 << 30, nil } }, "memory", Fail},
		"memory unknown": {func(s *System) { s.Memory = func() (uint64, error) { return 0, broken } }, "memory", Warn},
		"disk full":      {func(s *System) { s.FreeDisk = func(string) (uint64, error) { return 1 << 30, nil } }, "disk", Fail},
		"disk small":     {func(s *System) { s.FreeDisk = func(string) (uint64, error) { return 10 << 30, nil } }, "disk", Warn},
		"clock":          {func(s *System) { s.ClockSynced = func() (bool, error) { return false, nil } }, "clock", Warn},
		"no IPv6":        {func(s *System) { s.HasIPv6 = func() bool { return false } }, "ipv6", Fail},
		"no docker":      {func(s *System) { s.Docker = fakeDocker("", "", "") }, "docker", Fail},
		"no compose":     {func(s *System) { s.Docker = fakeDocker("29.1.0", "", "") }, "compose", Fail},
		"old compose":    {func(s *System) { s.Docker = fakeDocker("29.1.0", "v1.29.2", "") }, "compose", Fail},
		"port used":      {func(s *System) { s.Listening = busy }, "port 443/tcp", Fail},
		"port used by us": {func(s *System) {
			s.Listening = busy
			s.Docker = fakeDocker("29.1.0", "5.0.1", "0.0.0.0:80->80/tcp, 0.0.0.0:443->443/tcp")
		}, "port 443/tcp", Pass},
	}
	for name, tc := range cases {
		s := goodHost()
		tc.change(&s)
		results := Run(t.Context(), s, "")
		if r := find(t, results, tc.name); r.Level != tc.want {
			t.Errorf("%s: %+v, want %s", name, r, tc.want)
		}
		if Failed(results) != (tc.want == Fail) {
			t.Errorf("%s: Failed = %v", name, Failed(results))
		}
	}
}

// selfSigned returns a certificate that is its own root, and its files in PEM.
func selfSigned(t *testing.T, name string, notAfter time.Time) (cert *x509.Certificate, certPEM, keyPEM []byte) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: name}, DNSNames: []string{name},
		NotBefore: now.Add(-48 * time.Hour), NotAfter: notAfter, IsCA: true, BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err = x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return cert, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})
}

func deployment(t *testing.T, mode deploy.TLSMode) string {
	t.Helper()
	o := deploy.Options{Role: deploy.Primary, Domain: domain, Dir: t.TempDir(), TLS: mode}
	if mode == deploy.TLSACME {
		o.ACMEEmail = "admin@example.com"
	}
	if _, err := deploy.Init(o); err != nil {
		t.Fatal(err)
	}
	return o.Dir
}

func write(t *testing.T, data []byte, path ...string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(path...), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestCertificateFiles(t *testing.T) {
	year := now.AddDate(1, 0, 0)
	cases := map[string]struct {
		name     string
		notAfter time.Time
		trusted  bool
		want     Level
		detail   string
	}{
		"good":       {domain, year, true, Pass, "expires 2028-01-01"},
		"private CA": {domain, year, false, Warn, "not trusted"},
		"ends soon":  {domain, now.Add(48 * time.Hour), true, Warn, "renew"},
		"expired":    {domain, now.Add(-time.Hour), true, Fail, "expired"},
		"wrong name": {"other.example.com", year, true, Fail, "is not for"},
	}
	for name, tc := range cases {
		dir := deployment(t, deploy.TLSFiles)
		cert, certPEM, keyPEM := selfSigned(t, tc.name, tc.notAfter)
		write(t, certPEM, dir, deploy.CertDir, deploy.CertFile)
		write(t, keyPEM, dir, deploy.CertDir, deploy.KeyFile)
		s := goodHost()
		if tc.trusted {
			s.TrustedRoots.AddCert(cert)
		}
		if r := find(t, Run(t.Context(), s, dir), "certificate"); r.Level != tc.want || !strings.Contains(r.Detail, tc.detail) {
			t.Errorf("%s: %+v", name, r)
		}
	}

	dir := deployment(t, deploy.TLSFiles)
	if r := find(t, Run(t.Context(), goodHost(), dir), "certificate"); r.Level != Fail {
		t.Errorf("no files: %+v", r)
	}
	_, certPEM, _ := selfSigned(t, domain, year)
	_, _, otherKey := selfSigned(t, domain, year)
	write(t, certPEM, dir, deploy.CertDir, deploy.CertFile)
	write(t, otherKey, dir, deploy.CertDir, deploy.KeyFile)
	if r := find(t, Run(t.Context(), goodHost(), dir), "certificate"); r.Level != Fail {
		t.Errorf("key of another certificate: %+v", r)
	}
}

func TestServedCertificate(t *testing.T) {
	dir := deployment(t, deploy.TLSACME)
	s := goodHost()
	if r := find(t, Run(t.Context(), s, dir), "certificate"); r.Level != Warn {
		t.Errorf("not running: %+v", r)
	}
	serve := func(name string) {
		cert, _, _ := selfSigned(t, name, now.AddDate(0, 3, 0))
		s.TrustedRoots.AddCert(cert)
		s.ServedCert = func(context.Context, string) ([]*x509.Certificate, error) { return []*x509.Certificate{cert}, nil }
	}
	serve(domain)
	if r := find(t, Run(t.Context(), s, dir), "certificate"); r.Level != Pass {
		t.Errorf("served: %+v", r)
	}
	serve("traefik.default")
	if r := find(t, Run(t.Context(), s, dir), "certificate"); r.Level != Fail || !strings.Contains(r.Detail, "Let's Encrypt") {
		t.Errorf("default certificate: %+v", r)
	}
}

func TestSecrets(t *testing.T) {
	check := func(dir string) Result { return find(t, Run(t.Context(), goodHost(), dir), "secrets") }
	dir := deployment(t, deploy.TLSFiles)
	if r := check(dir); r.Level != Pass {
		t.Errorf("%+v", r)
	}
	if err := os.Chmod(filepath.Join(dir, deploy.SecretsName), 0o640); err != nil {
		t.Fatal(err)
	}
	if r := check(dir); r.Level != Fail || !strings.Contains(r.Detail, "0640") {
		t.Errorf("mode 0640: %+v", r)
	}
	if r := check(deployment(t, deploy.TLSACME)); r.Level != Fail || !strings.Contains(r.Detail, deploy.DNSTokenKey) {
		t.Errorf("no DNS token: %+v", r)
	}
}

func TestDomain(t *testing.T) {
	cases := map[string]struct {
		role  deploy.Role
		found []netip.Addr
		want  Level
	}{
		"primary here":      {deploy.Primary, addrs("203.0.113.7"), Pass},
		"primary elsewhere": {deploy.Primary, addrs("198.51.100.1"), Warn},
		"standby elsewhere": {deploy.Standby, addrs("198.51.100.1"), Pass},
		"standby here":      {deploy.Standby, addrs("203.0.113.7"), Warn},
		"no record":         {deploy.Primary, nil, Warn},
	}
	for name, tc := range cases {
		s := goodHost()
		s.Lookup = func(context.Context, string) ([]netip.Addr, error) { return tc.found, nil }
		if r := s.domain(t.Context(), deploy.Info{Role: tc.role, Domain: domain}); r.Level != tc.want {
			t.Errorf("%s: %+v", name, r)
		}
	}
}

func TestNotADeployment(t *testing.T) {
	if !Failed(Run(t.Context(), goodHost(), t.TempDir())) {
		t.Error("an empty directory was accepted")
	}
}

func TestParsers(t *testing.T) {
	mem, err := parseMeminfo(strings.NewReader("MemTotal:        2014172 kB\nMemFree: 1 kB\n"))
	if err != nil || mem != 2014172<<10 {
		t.Errorf("memory %d, err %v", mem, err)
	}
	const table = `  sl  local_address rem_address   st tx_queue
   0: 00000000:0050 00000000:0000 0A 00000000:00000000
   1: 0100007F:01BB 0100007F:9C40 01 00000000:00000000
   2: 0100007F:1F90 00000000:0000 0A 00000000:00000000
   3: B80D0120000000000000000001000000:0051 00000000000000000000000000000000:0000 0A 00000000:00000000
   2: 00000000000000000000000000000000:0D96 00000000000000000000000000000000:0000 07 00000000:00000000
`
	tcp, udp := map[int]string{}, map[int]string{}
	if err := errors.Join(parseSockets(strings.NewReader(table), true, tcp), parseSockets(strings.NewReader(table), false, udp)); err != nil {
		t.Fatal(err)
	}
	wantTCP := map[int]string{80: "0.0.0.0", 8080: "127.0.0.1", 81: "2001:db8::1"}
	if !maps.Equal(tcp, wantTCP) || udp[3478] != "::" {
		t.Errorf("tcp %v, udp %v", tcp, udp)
	}
}

func TestRelayName(t *testing.T) {
	const relay = "relay2.example.com"
	dir := t.TempDir()
	_, err := deploy.Init(deploy.Options{
		Role: deploy.Standby, Domain: domain, Dir: dir, TLS: deploy.TLSFiles,
		Relays: []string{"relay1.example.com", relay}, SecretsFile: filepath.Join(deployment(t, deploy.TLSFiles), deploy.SecretsName),
	})
	if err != nil {
		t.Fatal(err)
	}
	_, certPEM, keyPEM := selfSigned(t, domain, now.AddDate(1, 0, 0))
	write(t, certPEM, dir, deploy.CertDir, deploy.CertFile)
	write(t, keyPEM, dir, deploy.CertDir, deploy.KeyFile)
	s := goodHost()
	results := Run(t.Context(), s, dir)
	if r := find(t, results, "relay cert"); r.Level != Fail || !strings.Contains(r.Detail, relay) {
		t.Errorf("certificate without the relay name: %+v", r)
	}
	if r := find(t, results, "relay domain"); r.Level != Pass {
		t.Errorf("%+v", r)
	}
	s.Lookup = func(context.Context, string) ([]netip.Addr, error) { return addrs("203.0.113.99"), nil }
	if r := find(t, Run(t.Context(), s, dir), "relay domain"); r.Level != Warn {
		t.Errorf("another host: %+v", r)
	}
	s.Lookup = func(context.Context, string) ([]netip.Addr, error) { return nil, errors.New("no such host") }
	if r := find(t, Run(t.Context(), s, dir), "relay domain"); r.Level != Warn || !strings.Contains(r.Detail, "does not resolve") {
		t.Errorf("no record: %+v", r)
	}
}

// The server that is not active shows no certificate for the domain; it is read
// from the store of Traefik, or a failover would be the first to miss it.
func TestStoredCertificate(t *testing.T) {
	dir := deployment(t, deploy.TLSACME)
	if err := deploy.SaveActivation(dir, false, now); err != nil {
		t.Fatal(err)
	}
	old, oldPEM, _ := selfSigned(t, domain, now.Add(-time.Hour))
	good, goodPEM, _ := selfSigned(t, domain, now.AddDate(0, 3, 0))
	other, otherPEM, _ := selfSigned(t, "relay2.example.com", now.AddDate(0, 3, 0))
	store := func(certs ...[]byte) string {
		list := []map[string]any{}
		for _, c := range certs {
			list = append(list, map[string]any{"certificate": c, "key": []byte("secret")})
		}
		data, err := json.Marshal(map[string]any{"letsencrypt": map[string]any{"Certificates": list}})
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	for name, tc := range map[string]struct {
		store string
		err   error
		want  Level
		text  string
	}{
		"newest":      {store(oldPEM, goodPEM, otherPEM), nil, Pass, "expires"},
		"expired":     {store(oldPEM), nil, Fail, "expired"},
		"none yet":    {store(otherPEM), nil, Fail, "Let's Encrypt"},
		"empty":       {"", nil, Fail, "Let's Encrypt"},
		"not running": {"", errors.New("no container"), Warn, "not checked"},
		"unreadable":  {"{", nil, Warn, "not checked"},
	} {
		s := goodHost()
		for _, c := range []*x509.Certificate{old, good, other} {
			s.TrustedRoots.AddCert(c)
		}
		docker := s.Docker
		s.Docker = func(ctx context.Context, args ...string) (string, error) {
			if args[len(args)-1] == "/acme/acme.json" {
				return tc.store, tc.err
			}
			return docker(ctx, args...)
		}
		if r := find(t, Run(t.Context(), s, dir), "certificate"); r.Level != tc.want || !strings.Contains(r.Detail, tc.text) || strings.Contains(r.Detail, "secret") {
			t.Errorf("%s: %+v", name, r)
		}
	}
}
