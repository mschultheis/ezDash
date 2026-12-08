package auth

import (
	"net/netip"
	"sync"
	"time"
)

const (
	ipMaxFailures  = 5
	ipWindow       = 15 * time.Minute
	globalMax      = 30
	globalWindow   = time.Minute
	limiterEntries = 10000
)

// limiter throttles login attempts: ipMaxFailures failed attempts per client
// address within ipWindow, and globalMax attempts of any kind within
// globalWindow. Memory is bounded by maxEntries tracked addresses.
type limiter struct {
	now        func() time.Time
	maxEntries int

	mu     sync.Mutex
	ips    map[netip.Addr][]time.Time // recent failures, oldest first
	global []time.Time                // recent attempts, oldest first
}

func newLimiter(now func() time.Time) *limiter {
	return &limiter{now: now, maxEntries: limiterEntries, ips: map[netip.Addr][]time.Time{}}
}

// recent drops the times older than window (ts is sorted).
func recent(ts []time.Time, now time.Time, window time.Duration) []time.Time {
	i := 0
	for i < len(ts) && now.Sub(ts[i]) >= window {
		i++
	}
	return ts[i:]
}

// allow reports whether ip may attempt a login now. If so, the attempt is
// recorded atomically, both globally and as a failure of ip, before the
// (slow) password check runs, so parallel requests cannot exceed the limits;
// succeed clears it. Otherwise retry says when to try again.
func (l *limiter) allow(ip netip.Addr) (ok bool, retry time.Duration) {
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()
	fs, tracked := l.ips[ip]
	fs = recent(fs, now, ipWindow)
	if len(fs) >= ipMaxFailures {
		l.ips[ip] = fs
		return false, fs[len(fs)-ipMaxFailures].Add(ipWindow).Sub(now)
	}
	l.global = recent(l.global, now, globalWindow)
	if len(l.global) >= globalMax {
		if len(fs) == 0 {
			delete(l.ips, ip)
		}
		return false, l.global[len(l.global)-globalMax].Add(globalWindow).Sub(now)
	}
	l.global = append(l.global, now)
	if !tracked && len(l.ips) >= l.maxEntries {
		l.makeRoom(now)
	}
	l.ips[ip] = append(fs, now)
	return true, 0
}

// succeed forgets the failures of ip (including the attempt that succeeded).
func (l *limiter) succeed(ip netip.Addr) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.ips, ip)
}

// makeRoom drops expired entries and, if the map is still full, the entry
// whose last failure is oldest. Called with l.mu held.
func (l *limiter) makeRoom(now time.Time) {
	for ip, fs := range l.ips {
		if len(recent(fs, now, ipWindow)) == 0 {
			delete(l.ips, ip)
		}
	}
	if len(l.ips) < l.maxEntries {
		return
	}
	var oldest netip.Addr
	var oldestT time.Time
	found := false
	for ip, fs := range l.ips {
		if t := fs[len(fs)-1]; !found || t.Before(oldestT) {
			oldest, oldestT, found = ip, t, true
		}
	}
	delete(l.ips, oldest)
}

// release drops one failure recorded for ip by allow, for an attempt that
// succeeded without proving the right to reset the address (a kiosk token
// sign-in). The other failures of ip stay, so a kiosk token cannot be used
// to clear the password-guessing budget. The newest entry is dropped; with
// concurrent attempts that may be another request's, which leaves the count
// the same.
func (l *limiter) release(ip netip.Addr) {
	l.mu.Lock()
	defer l.mu.Unlock()
	fs := l.ips[ip]
	switch {
	case len(fs) <= 1:
		delete(l.ips, ip)
	default:
		l.ips[ip] = fs[:len(fs)-1]
	}
}
