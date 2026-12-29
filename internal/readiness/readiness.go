// Package readiness tells whether the next failover would work: is there a
// recent backup, does the standby copy it, do both servers answer with a valid
// certificate. It only looks; see docs/deploy/failover.md for what to do.
package readiness

import (
	"cmp"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io/fs"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/muskec06/peergate/internal/backup"
	"github.com/muskec06/peergate/internal/deploy"
)

const (
	// BackupAge lets one of the runs every six hours fail without an alarm.
	BackupAge = 13 * time.Hour
	// standbyAge is the same for the standby, which comes every hour.
	standbyAge = 3 * time.Hour
	certLeft   = 14 * 24 * time.Hour
)

// Problem is something that a human has to repair. The console has a text for each.
type Problem string

const (
	Unreadable         Problem = "unreadable"  // the deployment cannot be read, see Report.Error
	NotActive          Problem = "not_active"  // this server is the standby
	BackupNone         Problem = "backup_none" // there is no backup at all
	BackupOld          Problem = "backup_old"
	BackupFailed       Problem = "backup_failed" // the last run, see Backup.Error
	BackupShrunk       Problem = "backup_shrunk" // half the size of the one before
	StandbyNone        Problem = "standby_none"  // no standby is set up
	StandbyNeverCame   Problem = "standby_never_came"
	StandbyLate        Problem = "standby_late"     // it has not looked for backups lately
	StandbyCopyOld     Problem = "standby_copy_old" // it comes, but does not have the newest backup
	StandbyUnreachable Problem = "standby_unreachable"
	StandbyRelayDown   Problem = "standby_relay_down" // it answers, but its relay does not run
	CertMissing        Problem = "cert_missing"       // this server does not answer with one
	CertInvalid        Problem = "cert_invalid"
	CertExpiring       Problem = "cert_expiring"
	StandbyCertInvalid Problem = "standby_cert_invalid"
	StandbyCertExpires Problem = "standby_cert_expiring"
)

// Report is the state at one time. Times that are not known are nil.
type Report struct {
	Time     time.Time `json:"time"`
	Problems []Problem `json:"problems"`
	Error    string    `json:"error"`
	Domain   string    `json:"domain"`
	Active   bool      `json:"active"`
	Backup   Backup    `json:"backup"`
	Standby  Standby   `json:"standby"`
	// CertExpires is about the certificate of the domain on this server.
	CertExpires *time.Time `json:"cert_expires"`
}

// Backup describes the backups on this server.
type Backup struct {
	Newest  *time.Time `json:"newest"`
	Size    int64      `json:"size"`
	Count   int        `json:"count"`
	LastRun *time.Time `json:"last_run"`
	Error   string     `json:"error"` // of the last run
}

// Standby describes the other server, as far as it is known here.
type Standby struct {
	Name     string     `json:"name"`      // of its relay; empty if there is no standby
	LastSeen *time.Time `json:"last_seen"` // when it last asked for backups
	Copied   *time.Time `json:"copied"`    // when the newest backup it was sent was made
	// CertExpires is about the certificate of its relay.
	CertExpires *time.Time `json:"cert_expires"`
}

// Watcher looks at one deployment.
type Watcher struct {
	Dir     string // the deployment
	Backups string
	Now     func() time.Time
	// Cert returns the certificates with which the host answers for name. Tests replace it.
	Cert func(ctx context.Context, name string) ([]*x509.Certificate, error)
	// Relay fails if no relay runs behind name. Tests replace it.
	Relay func(ctx context.Context, name string) error
	// Roots are nil for those of the system.
	Roots *x509.CertPool

	mu   sync.Mutex
	last *Report
}

// New returns a watcher for the deployment in dir and its backups.
func New(dir, backups string) *Watcher {
	return &Watcher{Dir: dir, Backups: backups, Now: time.Now, Cert: servedCert, Relay: askRelay}
}

// Current returns the last report, nil before the first one.
func (w *Watcher) Current() *Report {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.last
}

// Run looks at once and then at every interval until ctx ends.
func (w *Watcher) Run(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		w.Update(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Update makes a new report the current one.
func (w *Watcher) Update(ctx context.Context) {
	if r := w.Look(ctx); ctx.Err() == nil {
		w.mu.Lock()
		w.last = &r
		w.mu.Unlock()
	}
}

// Look makes a report.
func (w *Watcher) Look(ctx context.Context) Report {
	r := Report{Time: w.Now().UTC(), Problems: []Problem{}}
	info, err := deploy.Load(w.Dir)
	var activation deploy.Activation
	if err == nil {
		activation, _, err = deploy.LoadActivation(w.Dir)
	}
	if err != nil {
		r.Problems, r.Error = append(r.Problems, Unreadable), err.Error()
		return r
	}
	r.Domain, r.Active, r.Standby.Name = info.Domain, activation.Active, info.OtherRelay()
	if !r.Active {
		// The rest is about the server in service.
		r.Problems = append(r.Problems, NotActive)
		return r
	}
	add := func(p ...Problem) { r.Problems = append(r.Problems, p...) }
	backups, err := w.backup(&r, info.Domain)
	if err != nil {
		r.Error = err.Error()
		add(Unreadable)
	}
	add(backups...)
	if r.Standby.Name == "" {
		add(StandbyNone)
	} else {
		if err := w.copies(&r, info.Domain); err != nil {
			r.Error = cmp.Or(r.Error, err.Error())
			add(Unreadable)
		}
		switch {
		case r.Standby.LastSeen == nil:
			add(StandbyNeverCame)
		case r.Time.Sub(*r.Standby.LastSeen) > standbyAge:
			add(StandbyLate)
		case r.Backup.Newest != nil && r.Time.Sub(*r.Backup.Newest) > standbyAge && (r.Standby.Copied == nil || r.Standby.Copied.Before(*r.Backup.Newest)):
			add(StandbyCopyOld)
		}
	}
	// Both can wait for an answer that never comes.
	var own, other, relay Problem
	var both sync.WaitGroup
	both.Go(func() {
		r.CertExpires, own = w.cert(ctx, info.Domain, CertMissing, CertInvalid, CertExpiring)
	})
	if r.Standby.Name != "" {
		both.Go(func() {
			r.Standby.CertExpires, other = w.cert(ctx, r.Standby.Name, StandbyUnreachable, StandbyCertInvalid, StandbyCertExpires)
		})
		both.Go(func() {
			// The certificate comes from Traefik, also when the relay is gone.
			if w.Relay(ctx, r.Standby.Name) != nil {
				relay = StandbyRelayDown
			}
		})
	}
	both.Wait()
	if other == StandbyUnreachable {
		relay = ""
	}
	for _, p := range []Problem{own, other, relay} {
		if p != "" {
			add(p)
		}
	}
	return r
}

func (w *Watcher) backup(r *Report, domain string) (problems []Problem, err error) {
	h, err := backup.Look(w.Backups, domain)
	switch {
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		return nil, err
	case h.Count == 0:
		problems = append(problems, BackupNone)
	default:
		r.Backup.Newest, r.Backup.Size, r.Backup.Count = &h.Created, h.Size, h.Count
		if r.Time.Sub(h.Created) > BackupAge {
			problems = append(problems, BackupOld)
		}
		if h.Size < h.Previous/2 {
			problems = append(problems, BackupShrunk)
		}
	}
	state, err := backup.LoadState(w.Dir)
	if errors.Is(err, fs.ErrNotExist) {
		return problems, nil
	} else if err != nil {
		return problems, err
	}
	r.Backup.LastRun, r.Backup.Error = &state.Finished, state.Error
	if state.Error != "" {
		problems = append(problems, BackupFailed)
	}
	return problems, nil
}

func (w *Watcher) copies(r *Report, domain string) error {
	served, err := backup.LoadServed(w.Backups)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	r.Standby.LastSeen = &served.Time
	if created, ok := backup.Created(served.Name, domain); ok {
		r.Standby.Copied = &created
	}
	return nil
}

// cert returns when the certificate for name ends, and what is wrong with it.
func (w *Watcher) cert(ctx context.Context, name string, missing, invalid, expiring Problem) (*time.Time, Problem) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	chain, err := w.Cert(ctx, name)
	if err != nil || len(chain) == 0 {
		return nil, missing
	}
	ends := chain[0].NotAfter.UTC()
	intermediates := x509.NewCertPool()
	for _, c := range chain[1:] {
		intermediates.AddCert(c)
	}
	_, err = chain[0].Verify(x509.VerifyOptions{DNSName: name, Roots: w.Roots, Intermediates: intermediates, CurrentTime: w.Now()})
	switch {
	case err != nil:
		return &ends, invalid
	case ends.Sub(w.Now()) < certLeft:
		return &ends, expiring
	}
	return &ends, ""
}

func servedCert(ctx context.Context, name string) ([]*x509.Certificate, error) {
	return certAt(ctx, net.JoinHostPort(name, "443"), name)
}

func certAt(ctx context.Context, addr, name string) ([]*x509.Certificate, error) {
	// The caller verifies it, so that the end of an invalid one is known too.
	dialer := tls.Dialer{NetDialer: &net.Dialer{Timeout: 5 * time.Second}, Config: &tls.Config{ServerName: name, InsecureSkipVerify: true}}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	return conn.(*tls.Conn).ConnectionState().PeerCertificates, nil
}

func askRelay(ctx context.Context, name string) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return relayAt(ctx, "https://"+name+"/relay")
}

// relayAt asks as a browser would. The relay refuses that (426), which is enough;
// without it Traefik answers that there is a bad gateway (502).
func relayAt(ctx context.Context, url string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	// The certificate is judged on its own, and nothing is sent.
	transport := &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, DisableKeepAlives: true}
	resp, err := transport.RoundTrip(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= http.StatusInternalServerError {
		return errors.New(resp.Status)
	}
	return nil
}
