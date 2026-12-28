// Package alert tells people about problems by e-mail and webhook. It only
// tells: nothing here changes anything, least of all starts a failover (D-006).
package alert

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/muskec06/peergate/internal/health"
)

const (
	// remindAfter is the time after which a critical problem is told again.
	remindAfter = 24 * time.Hour
	// gap collects problems that begin shortly after each other in one message.
	gap         = time.Minute
	longestWait = time.Hour
	sendTimeout = time.Minute
)

// Message is what a channel sends at once.
type Message struct {
	Time     time.Time
	Opened   []health.Problem
	Closed   []health.Problem
	Reminded []health.Problem // still open
	Test     bool
}

func (m Message) empty() bool { return len(m.Opened)+len(m.Closed)+len(m.Reminded) == 0 && !m.Test }

// Channel is a way to reach people.
type Channel interface {
	Name() string
	Send(ctx context.Context, m Message) error
}

// RefusedError tells that a message was sent, but not to everybody.
type RefusedError struct{ Err error }

func (e *RefusedError) Error() string { return "sent, but not to everybody: " + e.Err.Error() }
func (e *RefusedError) Unwrap() error { return e.Err }

// Keeper remembers for each channel what it was told, also over a restart.
type Keeper interface {
	// PendingAlerts returns what the channel does not know yet, and the critical
	// problems it was last told about before remind or as a warning. The end of a problem is
	// only told if its begin was.
	PendingAlerts(ctx context.Context, channel string, remind time.Time) (opened, closed, reminded []health.Problem, err error)
	AlertsSent(ctx context.Context, channel string, m Message) error
}

// Sender sends new problems over all channels.
type Sender struct {
	Keeper    Keeper
	Channels  []Channel
	Heartbeat string // address that is called at every round, or empty
	// Alive tells whether problems are still being found. Nil means yes.
	Alive func() bool
	Log   *slog.Logger

	gap time.Duration // tests make it shorter

	mu     sync.Mutex
	failed map[string]string // channel -> error of the last try
	dead   map[string]bool   // channels over which nobody is reached
}

// Failing returns the channels whose last try has failed, with the error.
func (s *Sender) Failing() map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]string{}
	for name, err := range s.failed {
		out[name] = err
	}
	return out
}

func (s *Sender) note(channel string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	before, was := s.failed[channel]
	if err == nil {
		delete(s.failed, channel)
		if was {
			s.Log.Info("alerts can be sent again", "channel", channel)
		}
		return
	}
	if s.failed == nil {
		s.failed = map[string]string{}
	}
	s.failed[channel] = err.Error()
	if before != err.Error() {
		s.Log.Warn("an alert was not sent", "channel", channel, "error", err)
	}
}

func (s *Sender) setDead(channel string, dead bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dead == nil {
		s.dead = map[string]bool{}
	}
	s.dead[channel] = dead
}

// alive tells whether a new problem would reach somebody.
func (s *Sender) alive() bool {
	if s.Alive != nil && !s.Alive() {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.Channels {
		if !s.dead[c.Name()] {
			return true
		}
	}
	return false
}

// Run sends until ctx ends. The channels do not wait for each other.
func (s *Sender) Run(ctx context.Context, interval time.Duration) {
	var all sync.WaitGroup
	for _, c := range s.Channels {
		all.Go(func() { s.serve(ctx, c, interval) })
	}
	if s.Heartbeat != "" {
		all.Go(func() {
			every(ctx, max(interval, 30*time.Second), func() time.Duration { s.beat(ctx); return 0 })
		})
	}
	all.Wait()
}

// every calls f at every interval, or later if f asks for it.
func every(ctx context.Context, interval time.Duration, f func() time.Duration) {
	for {
		timer := time.NewTimer(max(interval, f()))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func (s *Sender) serve(ctx context.Context, c Channel, interval time.Duration) {
	pause := s.gap
	if pause == 0 {
		pause = gap
	}
	failures := 0
	every(ctx, interval, func() time.Duration {
		sent, err := s.round(ctx, c)
		if ctx.Err() != nil {
			return 0
		}
		if err != nil {
			failures++
			return min(pause<<min(failures-1, 10), longestWait)
		}
		failures = 0
		if sent {
			return pause
		}
		return 0
	})
}

// round sends what the channel does not know yet.
func (s *Sender) round(ctx context.Context, c Channel) (bool, error) {
	now := time.Now().UTC()
	m := Message{Time: now}
	var err error
	m.Opened, m.Closed, m.Reminded, err = s.Keeper.PendingAlerts(ctx, c.Name(), now.Add(-remindAfter))
	if err != nil {
		if ctx.Err() == nil {
			s.Log.Error("the problems cannot be read", "error", err)
			s.setDead(c.Name(), true)
		}
		return false, err
	}
	if m.empty() {
		s.setDead(c.Name(), false)
		return false, nil
	}
	sending, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	err = c.Send(sending, m)
	if ctx.Err() != nil && err != nil {
		return false, err // interrupted; the next start tries again
	}
	s.note(c.Name(), err)
	var refused *RefusedError
	if errors.As(err, &refused) {
		err = nil // again would only double it for the others
	}
	s.setDead(c.Name(), err != nil)
	if err != nil {
		return false, err
	}
	// A message that was sent is noted even if peergate is ending now.
	if err := s.Keeper.AlertsSent(context.WithoutCancel(ctx), c.Name(), m); err != nil {
		s.Log.Error("a sent alert was not noted and may come again", "channel", c.Name(), "error", err)
		return true, err
	}
	return true, nil
}

// beat calls the heartbeat address, unless alerts do not work anyway. An outside
// service notices when it stops.
func (s *Sender) beat(ctx context.Context) {
	if !s.alive() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.Heartbeat, nil)
	if err != nil {
		s.note("heartbeat", hideURL(err))
		return
	}
	if err := do(req); ctx.Err() == nil || err == nil {
		s.note("heartbeat", err)
	}
}
