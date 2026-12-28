package api

import (
	"net"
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
	// An open session has a limit of its own: failed logins of others with the
	// same name must not keep an operator from acting.
	failsPerConfirm = 10
	// Each login leaves rows in the database, some of them for ever.
	loginsPerName = 60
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

func confirmLimit(name string) map[string]int {
	return map[string]int{"confirm " + name: failsPerConfirm}
}
func goodLimit(name string) map[string]int { return map[string]int{"good " + name: loginsPerName} }

// limits are those of a login. Everybody who comes through an SSH tunnel has the
// address of this machine, so there it says nothing about who it is.
func limits(name, address string) map[string]int {
	if ip := net.ParseIP(address); ip != nil && ip.IsLoopback() {
		return map[string]int{"name " + name: failsPerName}
	}
	return map[string]int{pairKey(name, address): failsPerPair, "name " + name: failsPerName, "address " + address: failsPerAddress}
}

// try counts a login as failed before it is tried, so that many at the same time
// cannot get past the limit. If there were too many it counts nothing and
// returns how long to wait.
func (l *limiter) try(limits map[string]int) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	var wait time.Duration
	for key, limit := range limits {
		if fails := l.fails[key]; len(fails) >= limit {
			wait = max(wait, fails[len(fails)-limit].Add(loginWindow).Sub(now))
		}
	}
	if wait > 0 {
		return wait
	}
	for key, limit := range limits {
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
func (l *limiter) succeeded(limits map[string]int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for key := range limits {
		if fails := l.fails[key]; !strings.HasPrefix(key, "pair ") && !strings.HasPrefix(key, "confirm ") && len(fails) > 1 {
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
		limit := map[string]int{"pair": failsPerPair, "name": failsPerName, "address": failsPerAddress, "confirm": failsPerConfirm, "good": loginsPerName}[kind]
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
