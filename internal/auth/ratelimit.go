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

// allow reports whether ip may attempt a login now and, if so, counts the
// attempt globally. Otherwise retry says when to try again.
func (l *limiter) allow(ip netip.Addr) (ok bool, retry time.Duration) {
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()
	if fs := recent(l.ips[ip], now, ipWindow); len(fs) >= ipMaxFailures {
		l.ips[ip] = fs
		return false, fs[len(fs)-ipMaxFailures].Add(ipWindow).Sub(now)
	} else if len(fs) == 0 {
		delete(l.ips, ip)
	}
	l.global = recent(l.global, now, globalWindow)
	if len(l.global) >= globalMax {
		return false, l.global[len(l.global)-globalMax].Add(globalWindow).Sub(now)
	}
	l.global = append(l.global, now)
	return true, 0
}

// fail records a failed attempt from ip.
func (l *limiter) fail(ip netip.Addr) {
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()
	fs, tracked := l.ips[ip]
	if !tracked && len(l.ips) >= l.maxEntries {
		l.makeRoom(now)
	}
	fs = append(recent(fs, now, ipWindow), now)
	if len(fs) > ipMaxFailures {
		fs = fs[len(fs)-ipMaxFailures:]
	}
	l.ips[ip] = fs
}

// succeed forgets the failures of ip.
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
