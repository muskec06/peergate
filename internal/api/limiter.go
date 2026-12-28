package api

import (
	"slices"
	"strings"
	"sync"
	"time"
)

// Failed logins that are allowed in a window. The limit that matters is that of
// one name from one address; so nobody can lock out a user who is elsewhere. The
// others stop guesses that are spread over many names or many addresses.
const (
	loginWindow     = 15 * time.Minute
	failsPerPair    = 10
	failsPerName    = 100
	failsPerAddress = 100
	// More keys than this can only come from an attack.
	maxLimiterKeys = 10000
)

// limiter counts failed logins in memory. A restart forgets them.
type limiter struct {
	mu    sync.Mutex
	now   func() time.Time
	fails map[string][]time.Time // newest last
}

func newLimiter() *limiter { return &limiter{now: time.Now, fails: map[string][]time.Time{}} }

func pairKey(name, address string) string { return "pair " + address + " " + name }

func limits(name, address string) map[string]int {
	return map[string]int{pairKey(name, address): failsPerPair, "name " + name: failsPerName, "address " + address: failsPerAddress}
}

// try counts a login as failed before it is tried, so that many at the same time
// cannot get past the limit. If there were too many it counts nothing and
// returns how long to wait.
func (l *limiter) try(name, address string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	var wait time.Duration
	for key, limit := range limits(name, address) {
		if fails := l.fails[key]; len(fails) >= limit {
			wait = max(wait, fails[len(fails)-limit].Add(loginWindow).Sub(now))
		}
	}
	if wait > 0 {
		return wait
	}
	for key, limit := range limits(name, address) {
		fails := append(l.fails[key], now)
		l.fails[key] = fails[max(0, len(fails)-limit):]
	}
	if len(l.fails) > maxLimiterKeys {
		l.shrink()
	}
	return 0
}

// succeeded takes back what try has counted. Earlier failures of the name and of
// the address stay: otherwise one good account would allow endless guesses.
func (l *limiter) succeeded(name, address string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	pair := pairKey(name, address)
	for key := range limits(name, address) {
		if fails := l.fails[key]; key != pair && len(fails) > 1 {
			l.fails[key] = fails[:len(fails)-1]
		} else {
			delete(l.fails, key)
		}
	}
}

// shrink forgets what no longer counts. If that is not enough it drops half of
// the keys, but never one that is blocked: a flood must not lift a block.
func (l *limiter) shrink() {
	begin := l.now().Add(-loginWindow)
	var free []string
	last := func(key string) time.Time { return l.fails[key][len(l.fails[key])-1] }
	for key, fails := range l.fails {
		kind, _, _ := strings.Cut(key, " ")
		limit := map[string]int{"pair": failsPerPair, "name": failsPerName, "address": failsPerAddress}[kind]
		if last(key).Before(begin) {
			delete(l.fails, key)
		} else if len(fails) < limit {
			free = append(free, key)
		}
	}
	if len(l.fails) <= maxLimiterKeys {
		return
	}
	slices.SortFunc(free, func(a, b string) int { return last(a).Compare(last(b)) })
	for _, key := range free[:len(free)/2] {
		delete(l.fails, key)
	}
}
