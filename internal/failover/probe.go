package failover

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"
)

// Probe asks the server at addr (host:port) whether NetBird runs there for
// domain. It returns nil if so, and a certError if it runs but devices would
// not accept its certificate.
type Probe func(ctx context.Context, addr, domain string) error

type certError struct{ error }

func probeHTTPS(ctx context.Context, addr, domain string) error {
	err := ask(ctx, addr, domain, false)
	var cert *tls.CertificateVerificationError
	if errors.As(err, &cert) {
		// Whether NetBird runs does not depend on the certificate.
		if ask(ctx, addr, domain, true) == nil {
			return certError{cert}
		}
	}
	return err
}

func ask(ctx context.Context, addr, domain string, anyCert bool) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	client := http.Client{
		Transport: &http.Transport{
			// The certificate and the routes are for the domain, wherever it leads.
			DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
				return dialer.DialContext(ctx, network, addr)
			},
			TLSClientConfig:   &tls.Config{ServerName: domain, InsecureSkipVerify: anyCert},
			DisableKeepAlives: true,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	// Public, and answered by the management server itself.
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+domain+"/api/instance", nil)
	if err != nil {
		return err
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	var body struct {
		SetupRequired *bool `json:"setup_required"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&body); err != nil || body.SetupRequired == nil {
		return fmt.Errorf("answers with status %d, not as NetBird", res.StatusCode)
	}
	return nil
}

// ownAddress is where this host publishes HTTPS.
func (s *Server) ownAddress(ctx context.Context) (string, error) {
	out, err := s.Compose(ctx, "port", "traefik", "443")
	if err != nil {
		return "", err
	}
	first, _, _ := strings.Cut(out, "\n")
	addr, err := netip.ParseAddrPort(strings.TrimSpace(first))
	if err != nil {
		return "", err
	}
	if addr.Addr().IsUnspecified() {
		return fmt.Sprintf("127.0.0.1:%d", addr.Port()), nil
	}
	return addr.String(), nil
}
