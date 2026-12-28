package api

import (
	"maps"
	"slices"
	"sync"
	"time"
)

// Failed logins that are allowed in a window, per name and per address. An
// address may have more, because an office can share one.
const (
	loginWindow     = 15 * time.Minute
	failsPerName    = 10
	failsPerAddress = 30
	// More keys than this can only come from an attack; the older ones are dropped.
	maxLimiterKeys = 10000
)

// limiter counts failed logins in memory. A restart forgets them.
type limiter struct {
	mu    sync.Mutex
	now   func() time.Time
	fails map[string][]time.Time // newest last
}

func newLimiter() *limiter { return &limiter{now: time.Now, fails: map[string][]time.Time{}} }

func limits(name, address string) map[string]int {
	return map[string]int{"name " + name: failsPerName, "address " + address: failsPerAddress}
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

// succeeded takes back what try has counted. Earlier failures of the address
// stay: otherwise one good account would allow endless guesses at the others.
func (l *limiter) succeeded(name, address string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.fails, "name "+name)
	key := "address " + address
	if fails := l.fails[key]; len(fails) > 1 {
		l.fails[key] = fails[:len(fails)-1]
	} else {
		delete(l.fails, key)
	}
}

// shrink drops the older half at once, so that it is rarely needed. What is
// still counted by then is what an attack goes on with.
func (l *limiter) shrink() {
	last := func(key string) time.Time { return l.fails[key][len(l.fails[key])-1] }
	keys := slices.SortedFunc(maps.Keys(l.fails), func(a, b string) int { return last(a).Compare(last(b)) })
	for _, key := range keys[:len(keys)/2] {
		delete(l.fails, key)
	}
}
