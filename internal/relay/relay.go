// Package relay watches how much goes over the relay on this server. NetBird
// only has totals: which device uses the relay is known to nobody but that device.
package relay

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// DefaultURL is where a deployment publishes the metrics of its relay.
const DefaultURL = "http://127.0.0.1:19090/metrics"

// Names in the metrics of NetBird 0.86.0.
const (
	activeName   = "relay_peers_active"
	sentName     = "relay_transfer_sent_bytes_total"
	receivedName = "relay_transfer_received_bytes_total"
)

// Reading is what the relay says. The bytes count from its start.
type Reading struct {
	Active         int // devices with traffic at the moment
	Sent, Received int64
}

// State is the last look at the relay.
type State struct {
	Time   time.Time `json:"time"`
	Error  string    `json:"error"` // empty if the relay answered
	Active int       `json:"active"`
}

// Month is the traffic of a month in UTC.
type Month struct {
	Month    string `json:"month"` // such as 2026-12
	Sent     int64  `json:"sent"`
	Received int64  `json:"received"`
}

// Keeper adds up the traffic, also over restarts of the relay.
type Keeper interface {
	SaveRelay(ctx context.Context, now time.Time, r Reading) error
}

// Watcher looks at one relay.
type Watcher struct {
	URL    string
	Keeper Keeper
	Log    *slog.Logger

	mu   sync.Mutex
	last *State
}

// Current returns the last state, nil before the first look.
func (w *Watcher) Current() *State {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.last
}

// Run looks at once and then at every interval until ctx ends.
func (w *Watcher) Run(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		w.Look(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Look reads the relay once.
func (w *Watcher) Look(ctx context.Context) {
	state := State{Time: time.Now().UTC()}
	r, err := Fetch(ctx, w.URL)
	if ctx.Err() != nil {
		return
	}
	if err != nil {
		state.Error = err.Error()
	} else {
		state.Active = r.Active
		if err := w.Keeper.SaveRelay(ctx, state.Time, r); err != nil && ctx.Err() == nil {
			w.Log.Error("the traffic of the relay was not saved", "error", err)
		}
	}
	w.mu.Lock()
	w.last = &state
	w.mu.Unlock()
}

// The relay is on the same machine: no proxy, and a short time is enough.
var client = &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}

// Fetch reads the metrics.
func Fetch(ctx context.Context, url string) (Reading, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return Reading{}, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return Reading{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Reading{}, fmt.Errorf("the metrics of the relay: %s", resp.Status)
	}
	return parse(io.LimitReader(resp.Body, 16<<20))
}

// parse reads the text format of Prometheus. A counter without any traffic yet
// is not in it.
func parse(in io.Reader) (Reading, error) {
	values := map[string]float64{}
	isRelay := false
	lines := bufio.NewScanner(in)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		line := lines.Text()
		isRelay = isRelay || strings.Contains(line, "relay_")
		name, _, _ := strings.Cut(line, "{")
		name, _, _ = strings.Cut(name, " ")
		if name != activeName && name != sentName && name != receivedName {
			continue
		}
		// The labels may have spaces, the value is behind them.
		fields := strings.Fields(line[strings.LastIndex(line, "}")+1:])
		if !strings.Contains(line, "}") {
			fields = fields[1:]
		}
		if len(fields) == 0 {
			return Reading{}, fmt.Errorf("%s has no value", name)
		}
		v, err := strconv.ParseFloat(fields[0], 64)
		if err != nil || !(v >= 0 && v < 1<<62) {
			return Reading{}, fmt.Errorf("%s has the value %q", name, fields[0])
		}
		values[name] += v
	}
	if err := lines.Err(); err != nil {
		return Reading{}, err
	}
	if !isRelay {
		return Reading{}, errors.New("these are not the metrics of a relay")
	}
	return Reading{int(values[activeName]), int64(values[sentName]), int64(values[receivedName])}, nil
}
