// Package hostcheck tells whether a host is fit for a NetBird deployment. It
// only reads: nothing on the host is changed.
package hostcheck

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/muskec06/peergate/internal/deploy"
)

// Level is the outcome of a check.
type Level string

const (
	Pass Level = "pass"
	Warn Level = "warn" // works, but needs attention
	Fail Level = "fail" // the deployment will not work
)

// Result is one line of the report.
type Result struct {
	Name   string
	Level  Level
	Detail string
}

// Limits. NetBird documents a minimum of 1 CPU and 2 GB; a "2 GB" server shows
// a little less because the kernel keeps some.
const (
	minMemory  = 1800 << 20
	minDisk    = 5 << 30
	goodDisk   = 20 << 30
	certWarn   = 14 * 24 * time.Hour
	composeMin = 2
)

type port struct {
	number  int
	network string // tcp or udp
}

func (p port) String() string { return fmt.Sprintf("%d/%s", p.number, p.network) }

var neededPorts = []port{{80, "tcp"}, {443, "tcp"}, {3478, "udp"}}

// System is what the checks need to know about the host.
type System struct {
	OS, Arch     string
	CPUs         int
	Now          func() time.Time
	Memory       func() (uint64, error)
	FreeDisk     func(path string) (uint64, error)
	ClockSynced  func() (bool, error)
	HasIPv6      func() bool
	Listening    func(network string) (map[int]string, error) // port to address
	Docker       func(ctx context.Context, args ...string) (string, error)
	Lookup       func(ctx context.Context, host string) ([]netip.Addr, error)
	Addresses    func() ([]netip.Addr, error)
	ServedCert   func(ctx context.Context, domain string) ([]*x509.Certificate, error)
	TrustedRoots *x509.CertPool // nil means the roots of the host
}

// Run does all checks. dir is a deployment directory; without one ("") the
// checks that need it are left out.
func Run(ctx context.Context, sys System, dir string) []Result {
	r := []Result{
		sys.platform(),
		sys.cpu(),
		sys.memory(),
		sys.disk(dir),
		sys.clock(),
		sys.ipv6(),
	}
	docker := sys.docker(ctx)
	r = append(r, docker, sys.compose(ctx))
	r = append(r, sys.ports(ctx, docker.Level == Pass)...)
	if dir == "" {
		return r
	}
	info, err := deploy.Load(dir)
	if err != nil {
		return append(r, Result{"deployment", Fail, err.Error()})
	}
	r = append(r, Result{"deployment", Pass, fmt.Sprintf("%s for %s, TLS mode %s", info.Role, info.Domain, info.TLS)})
	r = append(r, sys.secrets(dir, info), sys.certificate(ctx, dir, info, info.Domain), sys.domain(ctx, info))
	if relay := info.OwnRelay(); relay != "" {
		cert := sys.certificate(ctx, dir, info, relay)
		cert.Name = "relay cert"
		r = append(r, cert, sys.relayDomain(ctx, relay))
	}
	return r
}

func (s System) platform() Result {
	r := Result{"platform", Pass, s.OS + "/" + s.Arch}
	if s.OS != "linux" || (s.Arch != "amd64" && s.Arch != "arm64") {
		r.Level = Fail
		r.Detail += "; needs linux on amd64 or arm64"
	}
	return r
}

func (s System) cpu() Result {
	r := Result{"cpu", Pass, fmt.Sprintf("%d available", s.CPUs)}
	if s.CPUs < 1 {
		r.Level = Fail
	}
	return r
}

func (s System) memory() Result {
	total, err := s.Memory()
	if err != nil {
		return Result{"memory", Warn, "unknown: " + err.Error()}
	}
	if total < minMemory {
		return Result{"memory", Fail, gib(total) + "; needs 2 GB"}
	}
	return Result{"memory", Pass, gib(total)}
}

func (s System) disk(dir string) Result {
	path := dir
	if path == "" {
		path = "/"
	}
	free, err := s.FreeDisk(path)
	switch {
	case err != nil:
		return Result{"disk", Warn, "unknown: " + err.Error()}
	case free < minDisk:
		return Result{"disk", Fail, gib(free) + " free; needs " + gib(minDisk)}
	case free < goodDisk:
		return Result{"disk", Warn, gib(free) + " free; " + gib(goodDisk) + " leaves room for backups"}
	}
	return Result{"disk", Pass, gib(free) + " free"}
}

func gib(n uint64) string { return fmt.Sprintf("%.1f GiB", float64(n)/(1<<30)) }

func (s System) clock() Result {
	synced, err := s.ClockSynced()
	switch {
	case err != nil:
		return Result{"clock", Warn, "unknown: " + err.Error()}
	case !synced:
		return Result{"clock", Warn, "not synchronized; turn on NTP (timedatectl set-ntp true)"}
	}
	return Result{"clock", Pass, "synchronized"}
}

func (s System) ipv6() Result {
	if !s.HasIPv6() {
		return Result{"ipv6", Fail, "the kernel has no IPv6 support, without which the NetBird dashboard does not start (a public IPv6 address is not needed)"}
	}
	return Result{"ipv6", Pass, "supported by the kernel"}
}

func (s System) docker(ctx context.Context) Result {
	version, err := s.Docker(ctx, "version", "--format", "{{.Server.Version}}")
	if err != nil {
		return Result{"docker", Fail, "not usable: " + err.Error()}
	}
	return Result{"docker", Pass, version}
}

func (s System) compose(ctx context.Context) Result {
	version, err := s.Docker(ctx, "compose", "version", "--short")
	if err != nil {
		return Result{"compose", Fail, "not usable: " + err.Error()}
	}
	major, _, _ := strings.Cut(strings.TrimPrefix(version, "v"), ".")
	if n, err := strconv.Atoi(major); err != nil || n < composeMin {
		return Result{"compose", Fail, version + "; needs version 2 or later"}
	}
	return Result{"compose", Pass, version}
}

func (s System) ports(ctx context.Context, docker bool) []Result {
	// Ports held by this deployment are fine: the check may run at any time.
	var own string
	if docker {
		own, _ = s.Docker(ctx, "ps", "--filter", "label=com.docker.compose.project=peergate", "--format", "{{.Ports}}")
	}
	var results []Result
	for _, p := range neededPorts {
		r := Result{"port " + p.String(), Pass, "free"}
		used, err := s.Listening(p.network)
		addr, taken := used[p.number]
		switch {
		case err != nil:
			r.Level, r.Detail = Warn, "unknown: "+err.Error()
		case taken && strings.Contains(own, fmt.Sprintf(":%d->%s", p.number, p)):
			r.Detail = "used by this deployment"
		case taken:
			r.Level, r.Detail = Fail, "used by another program on "+addr+"; find it with: ss -lntup"
		}
		results = append(results, r)
	}
	return results
}

func (s System) secrets(dir string, info deploy.Info) Result {
	st, err := os.Stat(filepath.Join(dir, deploy.SecretsName))
	if err != nil {
		return Result{"secrets", Fail, err.Error()}
	}
	if mode := st.Mode().Perm(); mode&0o077 != 0 {
		return Result{"secrets", Fail, fmt.Sprintf("%s has mode %04o; run chmod 600 on it", deploy.SecretsName, mode)}
	}
	if err := deploy.CheckSecretsFile(dir, info.TLS); err != nil {
		return Result{"secrets", Fail, fmt.Sprintf("%s: %v", deploy.SecretsName, err)}
	}
	return Result{"secrets", Pass, "complete and private"}
}

func (s System) certificate(ctx context.Context, dir string, info deploy.Info, domain string) Result {
	const name = "certificate"
	var chain []*x509.Certificate
	if info.TLS == deploy.TLSFiles {
		certFile := filepath.Join(dir, deploy.CertDir, deploy.CertFile)
		keyFile := filepath.Join(dir, deploy.CertDir, deploy.KeyFile)
		pair, err := tls.LoadX509KeyPair(certFile, keyFile)
		if err != nil {
			return Result{name, Fail, err.Error()}
		}
		if st, err := os.Stat(keyFile); err == nil && st.Mode().Perm()&0o077 != 0 {
			return Result{name, Fail, fmt.Sprintf("%s has mode %04o; run chmod 600 on it", keyFile, st.Mode().Perm())}
		}
		for _, der := range pair.Certificate {
			c, err := x509.ParseCertificate(der)
			if err != nil {
				return Result{name, Fail, err.Error()}
			}
			chain = append(chain, c)
		}
	} else {
		var err error
		chain, err = s.ServedCert(ctx, domain)
		// A server that is not active closes connections for the domain before it
		// shows the certificate; it is needed the moment this server takes over.
		if a, _, aerr := deploy.LoadActivation(dir); domain == info.Domain && aerr == nil && !a.Active {
			chain, err = s.storedCert(ctx, dir, domain)
			if err == nil && len(chain) == 0 {
				return Result{name, Fail, "none for " + domain + noCertificate}
			}
		}
		if err != nil || len(chain) == 0 {
			return Result{name, Warn, "not checked: the deployment does not answer on port 443 yet"}
		}
	}

	leaf := chain[0]
	left := leaf.NotAfter.Sub(s.Now())
	expiry := "expires " + leaf.NotAfter.UTC().Format("2006-01-02 15:04 UTC")
	if err := leaf.VerifyHostname(domain); err != nil {
		hint := ""
		if info.TLS == deploy.TLSACME {
			hint = noCertificate
		}
		return Result{name, Fail, "is not for " + domain + hint}
	}
	switch {
	case left <= 0:
		return Result{name, Fail, strings.Replace(expiry, "expires", "expired", 1)}
	case s.Now().Before(leaf.NotBefore):
		return Result{name, Fail, "is not valid before " + leaf.NotBefore.UTC().Format("2006-01-02 15:04 UTC")}
	}
	intermediates := x509.NewCertPool()
	for _, c := range chain[1:] {
		intermediates.AddCert(c)
	}
	_, err := leaf.Verify(x509.VerifyOptions{Roots: s.TrustedRoots, Intermediates: intermediates, CurrentTime: s.Now()})
	switch {
	case err != nil:
		return Result{name, Warn, expiry + "; not trusted by this host: a private CA must be installed on every device, otherwise the chain is incomplete"}
	case left < certWarn:
		return Result{name, Warn, expiry + "; renew it now"}
	}
	return Result{name, Pass, expiry}
}

const noCertificate = " (no certificate from Let's Encrypt yet; see: docker compose logs traefik)"

// storedCert reads the newest certificate for domain from the store of Traefik,
// nil if there is none. The store has the private keys too; they are not looked at.
func (s System) storedCert(ctx context.Context, dir, domain string) ([]*x509.Certificate, error) {
	data, err := s.Docker(ctx, "compose", "--file", filepath.Join(dir, "docker-compose.yml"), "exec", "-T", "traefik", "cat", "/acme/acme.json")
	if err != nil {
		return nil, err
	}
	var store map[string]struct {
		Certificates []struct {
			Certificate []byte `json:"certificate"`
		}
	}
	if data != "" { // empty until Traefik has registered
		if err := json.Unmarshal([]byte(data), &store); err != nil {
			return nil, err
		}
	}
	var newest []*x509.Certificate
	for _, resolver := range store {
		for _, c := range resolver.Certificates {
			var chain []*x509.Certificate
			for block, rest := pem.Decode(c.Certificate); block != nil; block, rest = pem.Decode(rest) {
				cert, err := x509.ParseCertificate(block.Bytes)
				if err != nil {
					return nil, err
				}
				chain = append(chain, cert)
			}
			if len(chain) > 0 && chain[0].VerifyHostname(domain) == nil && (newest == nil || chain[0].NotAfter.After(newest[0].NotAfter)) {
				newest = chain
			}
		}
	}
	return newest, nil
}

const wrongAddress = ", not an address of this host: fine behind provider NAT, otherwise fix the record (at Cloudflare it must be \"DNS only\", not proxied)"

// resolve tells where a name leads; detail is empty if nowhere.
func (s System) resolve(ctx context.Context, host string) (detail string, here bool, err error) {
	found, lookupErr := s.Lookup(ctx, host)
	if lookupErr != nil || len(found) == 0 {
		return "", false, nil
	}
	var list []string
	own, err := s.Addresses()
	for _, a := range found {
		list = append(list, a.String())
		here = here || slices.Contains(own, a)
	}
	return "resolves to " + strings.Join(list, ", "), here, err
}

// relayDomain checks the name of this server's own relay, which leads here on
// the standby as well.
func (s System) relayDomain(ctx context.Context, relay string) Result {
	const name = "relay domain"
	detail, here, err := s.resolve(ctx, relay)
	switch {
	case detail == "":
		return Result{name, Warn, relay + " does not resolve"}
	case here:
		return Result{name, Pass, detail + ", this host"}
	case err != nil:
		return Result{name, Warn, detail + "; own addresses unknown: " + err.Error()}
	}
	return Result{name, Warn, detail + wrongAddress}
}

func (s System) domain(ctx context.Context, info deploy.Info) Result {
	const name = "domain"
	detail, here, ownErr := s.resolve(ctx, info.Domain)
	switch {
	case detail == "":
		return Result{name, Warn, info.Domain + " does not resolve"}
	case here:
		if info.Role == deploy.Standby {
			return Result{name, Warn, detail + ", this host: clients use the standby"}
		}
		return Result{name, Pass, detail + ", this host"}
	case info.Role == deploy.Standby:
		return Result{name, Pass, detail + ", not this host, as expected for a standby"}
	case ownErr != nil:
		return Result{name, Warn, detail + "; own addresses unknown: " + ownErr.Error()}
	}
	return Result{name, Warn, detail + wrongAddress}
}

// Failed reports whether any check failed.
func Failed(results []Result) bool {
	return slices.ContainsFunc(results, func(r Result) bool { return r.Level == Fail })
}
