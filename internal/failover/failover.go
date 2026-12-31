// Package failover decides which of the two servers runs NetBird. Two at the
// same time would hand out different network states, so every way to start it
// looks at the other server first. Nothing here is ever called without a human
// or a unit file that a human installed, and a server never becomes active by
// itself (D-006).
package failover

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/muskec06/peergate/internal/backup"
	"github.com/muskec06/peergate/internal/compose"
	"github.com/muskec06/peergate/internal/deploy"
)

// Server is the deployment on this host.
type Server struct {
	compose.Project
	Info  deploy.Info
	Probe Probe
	Now   func() time.Time
	// StartTimeout is how long NetBird may take until its API answers.
	StartTimeout time.Duration
}

// Open loads the deployment in dir.
func Open(dir, project string) (*Server, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	info, err := deploy.Load(dir)
	if err != nil {
		return nil, err
	}
	return &Server{
		Project: compose.Project{Name: project, Dir: dir, Docker: compose.Command},
		Info:    info, Probe: probeHTTPS, Now: time.Now, StartTimeout: 2 * time.Minute,
	}, nil
}

// ErrOtherActive means that NetBird answers on the other server.
var ErrOtherActive = errors.New("the other server is active")

// errOtherUnproven means that something answers like NetBird, but does not prove
// that it is the other server. That is enough to stay off, because two active
// servers ruin the network, but not enough to hand over the service for good.
var errOtherUnproven = errors.New("the other server seems to be active")

// checkOther fails if the other server runs NetBird. It asks at the address of
// the other relay, which does not change at a failover, and at the domain,
// unless NetBird runs here and the domain may lead to this server.
func (s *Server) checkOther(ctx context.Context, runningHere bool) error {
	ask := func(name string) error {
		err := s.Probe(ctx, name+":443", s.Info.Domain)
		var cert certError
		switch {
		case err == nil:
			return fmt.Errorf("%w: NetBird for %s answers at %s", ErrOtherActive, s.Info.Domain, name)
		case errors.As(err, &cert):
			return fmt.Errorf("%w: NetBird for %s answers at %s with a certificate that is not valid: %w", errOtherUnproven, s.Info.Domain, name, cert.error)
		}
		return nil
	}
	if other := s.Info.OtherRelay(); other != "" {
		if err := ask(other); err != nil {
			return err
		}
	}
	if runningHere {
		return nil
	}
	err := ask(s.Info.Domain)
	if err == nil {
		return nil
	}
	// The other one may take seconds not to answer. If a failover, a restore or a
	// person has started NetBird here meanwhile, the answer may be our own.
	if now, runErr := s.running(ctx); now || runErr != nil {
		return runErr
	}
	return err
}

func (s *Server) running(ctx context.Context) (bool, error) {
	list, err := s.Containers(ctx, "netbird-server", false)
	return len(list) > 0, err
}

// StartOptions describes a start.
type StartOptions struct {
	// IfDown does nothing if NetBird runs or this server is not the active one.
	// For the timer that brings the server back after a reboot.
	IfDown bool
	// Activate makes this server the active one with the data it has. It is for
	// taking back a stop, not for a failover.
	Activate bool
}

// Start brings up the deployment, with NetBird if this server is active. It
// reports whether it did anything.
func (s *Server) Start(ctx context.Context, o StartOptions) (started bool, err error) {
	if o.IfDown {
		unlock, ok, err := deploy.TryLock(s.Dir)
		if !ok || err != nil {
			return false, err // a person is at work here; the timer comes again
		}
		defer unlock()
	} else {
		unlock, err := deploy.Lock(ctx, s.Dir)
		if err != nil {
			return false, err
		}
		defer unlock()
	}
	a, decided, err := deploy.LoadActivation(s.Dir)
	if err != nil {
		return false, err
	}
	if a.Unfinished && !o.IfDown {
		return false, errUnfinished
	}
	running, err := s.running(ctx)
	if err != nil {
		return false, err
	}
	if !a.Active && !o.Activate {
		if o.IfDown && !running {
			return false, nil
		}
		if running {
			return false, errors.New("NetBird runs here, but this server is not the active one; stop it with: peergate stop")
		}
		return false, errors.New("this server is not the active one; to change that see docs/deploy/failover.md")
	}
	if o.Activate && !a.Active && !decided {
		return false, errors.New("this server was never active and has no data; use: peergate failover")
	}
	if err := s.checkOther(ctx, running); err != nil {
		if running {
			return false, fmt.Errorf("TWO ACTIVE SERVERS: %w; decide which one stays and run \"peergate stop\" on the other", err)
		}
		if errors.Is(err, errOtherUnproven) {
			return false, fmt.Errorf("NetBird was not started: %w; renew that certificate, or stop NetBird there", err)
		}
		// The other one took over while this server was off. Stepping back is
		// safe without a human; only becoming active is not.
		return false, errors.Join(fmt.Errorf("NetBird was not started, and this server is passive from now on: %w", err), s.stop(ctx))
	}
	if o.IfDown {
		// Again, because the look at the other server can take seconds.
		if running, err = s.running(ctx); running || err != nil {
			return false, err
		}
	}
	if !a.Active {
		if err := deploy.SaveActivation(s.Dir, true, s.Now()); err != nil {
			return false, err
		}
	} else if a, _, err := deploy.LoadActivation(s.Dir); err != nil || !a.Active {
		return false, err // "peergate stop" has come meanwhile and waits for us
	}
	_, err = s.Compose(ctx, "up", "--detach")
	return err == nil, err
}

// Stop ends NetBird on this server and makes sure that it stays stopped. The
// relay and the database go on, the relay after a short interruption.
func (s *Server) Stop(ctx context.Context) error {
	// The decision first: if stopping fails, at least nothing starts it again. A
	// start or failover that is under way ends before, and may have changed it.
	if err := deploy.SaveActivation(s.Dir, false, s.Now()); err != nil {
		return err
	}
	unlock, err := deploy.Lock(ctx, s.Dir)
	if err != nil {
		return err
	}
	defer unlock()
	return s.stop(ctx)
}

// stop is Stop for a caller that has the lock.
func (s *Server) stop(ctx context.Context) error {
	if err := deploy.SaveActivation(s.Dir, false, s.Now()); err != nil {
		return err
	}
	var running []string
	for _, service := range []string{"netbird-server", "dashboard"} {
		list, err := s.Containers(ctx, service, false)
		if err != nil {
			return err
		}
		for _, c := range list {
			running = append(running, c.ID)
		}
	}
	if len(running) > 0 {
		if _, err := s.Output(ctx, append([]string{"stop"}, running...)...); err != nil {
			return err
		}
	}
	// Traefik refuses new connections for the domain by now, but ends the ones
	// it has only with a restart. The devices then look up the domain again.
	proxy, err := s.Containers(ctx, "traefik", false)
	if err != nil {
		return err
	}
	for _, c := range proxy {
		if _, err := s.Output(ctx, "restart", c.ID); err != nil {
			return err
		}
	}
	return nil
}

// Plan is what a failover would do.
type Plan struct {
	Backup  string // path
	Created time.Time
	Age     time.Duration
	Count   int
}

// Plan finds the newest backup in dir, or looks at the given file.
func (s *Server) Plan(dir, file string) (Plan, error) {
	if file != "" {
		created, ok := backup.Created(filepath.Base(file), s.Info.Domain)
		if !ok {
			return Plan{}, fmt.Errorf("%s is not named like a backup of %s", file, s.Info.Domain)
		}
		if _, err := os.Stat(file); err != nil {
			return Plan{}, err
		}
		return Plan{file, created, s.Now().Sub(created), 1}, nil
	}
	h, err := backup.Look(dir, s.Info.Domain)
	if err != nil {
		return Plan{}, err
	}
	if h.Count == 0 {
		return Plan{}, fmt.Errorf("no backup of %s in %s", s.Info.Domain, dir)
	}
	return Plan{filepath.Join(dir, h.Newest), h.Created, s.Now().Sub(h.Created), h.Count}, nil
}

var errUnfinished = errors.New("a restore on this server was interrupted, and its data is not complete; run the same \"peergate restore\" again, with --replace")

// CheckReady fails if this server cannot take over now.
func (s *Server) CheckReady(ctx context.Context, otherIsOff bool) error {
	if a, _, err := deploy.LoadActivation(s.Dir); err != nil {
		return err
	} else if a.Unfinished {
		return errUnfinished
	}
	running, err := s.running(ctx)
	if err != nil {
		return err
	}
	if running {
		return errors.New("NetBird runs on this server already")
	}
	if otherIsOff {
		return nil
	}
	return s.checkOther(ctx, false)
}

// Result describes a finished failover.
type Result struct {
	Content backup.Content
	Restore time.Duration // until the data was loaded
	API     time.Duration // until the API answered, from the beginning
	Again   int           // how often NetBird ended by itself and was started again
	// CertErr is a problem that devices will have with the certificate.
	CertErr error
}

// Failover makes this server the active one with the data of a backup. If it
// fails before the data is replaced, nothing has changed.
func (s *Server) Failover(ctx context.Context, p Plan, keyFile string, otherIsOff bool) (Result, error) {
	began := time.Now()
	r, err := s.takeOver(ctx, p, keyFile, otherIsOff, began)
	if err != nil {
		return r, err
	}
	r.CertErr, r.Again, err = s.waitForAPI(ctx)
	r.API = time.Since(began)
	return r, err
}

func (s *Server) takeOver(ctx context.Context, p Plan, keyFile string, otherIsOff bool, began time.Time) (Result, error) {
	var r Result
	unlock, err := deploy.Lock(ctx, s.Dir)
	if err != nil {
		return r, err
	}
	defer unlock()
	if err := s.CheckReady(ctx, otherIsOff); err != nil {
		return r, err
	}
	if _, err := s.Compose(ctx, "up", "--detach", "--wait", "postgres"); err != nil {
		return r, err
	}
	r.Content, err = backup.ReplaceData(ctx, backup.RestoreOptions{
		File: p.Backup, KeyFile: keyFile, Dir: s.Dir, Project: s.Name, Docker: s.Docker,
	})
	if err != nil {
		return r, fmt.Errorf("the backup was not restored, nothing has changed: %w", err)
	}
	r.Restore = time.Since(began)
	if err := deploy.SaveActivation(s.Dir, true, s.Now()); err != nil {
		return r, err
	}
	_, err = s.Compose(ctx, "up", "--detach")
	return r, err
}

// waitForAPI asks this server through its own published port. Docker never starts
// NetBird by itself, so if it ends while it starts, nobody else would do it
// before the timer comes, or at all where there is none.
func (s *Server) waitForAPI(parent context.Context) (certErr error, again int, err error) {
	ctx, cancel := context.WithTimeout(parent, s.StartTimeout)
	defer cancel()
	last := errors.New("no answer yet")
	for {
		addr, err := s.ownAddress(ctx)
		if err == nil {
			err = s.Probe(ctx, addr, s.Info.Domain)
			var cert certError
			if err == nil || errors.As(err, &cert) {
				return err, again, nil
			}
		}
		if s.startAgain(ctx) {
			again++
		}
		if ctx.Err() == nil {
			last = err // later ones only say that the time is over
		}
		select {
		case <-ctx.Done():
			return nil, again, fmt.Errorf("NetBird was started, but its API does not answer: %w%s", last, s.ended(parent))
		case <-time.After(time.Second):
		}
	}
}

// startAgain starts NetBird if it has ended by itself, and reports whether it did.
// The other server was looked at just before, so this does not do it again.
func (s *Server) startAgain(ctx context.Context) bool {
	unlock, ok, err := deploy.TryLock(s.Dir)
	if !ok || err != nil {
		return false // a person or the timer is at work here
	}
	defer unlock()
	a, _, err := deploy.LoadActivation(s.Dir)
	if err != nil || !a.Active {
		return false // "peergate stop" has come meanwhile
	}
	if running, err := s.running(ctx); running || err != nil {
		return false
	}
	_, err = s.Compose(ctx, "up", "--detach")
	return err == nil
}

// ended says for an error message whether NetBird runs at all.
func (s *Server) ended(ctx context.Context) string {
	if running, err := s.running(ctx); running || err != nil {
		return ""
	}
	return "; it has ended by itself, see: docker compose logs netbird-server"
}
