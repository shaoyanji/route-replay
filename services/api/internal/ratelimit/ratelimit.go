// Package ratelimit is a per-key token bucket limiter for the API.
//
// It is in-process on purpose: it needs no infrastructure and is exact for a
// single replica. With N replicas behind a load balancer the effective limit
// is up to N times the plan's, which is acceptable for abuse protection (the
// run quota, which is what costs money, is enforced in Postgres and is exact).
// A shared limiter (Redis, or Postgres advisory counters) is the upgrade path,
// and this package's Allow signature is the seam for it.
package ratelimit

import (
	"math"
	"sync"
	"time"
)

// Decision is the outcome of one Allow call.
type Decision struct {
	// Allowed reports whether the request may proceed.
	Allowed bool
	// Limit is the bucket size.
	Limit int
	// Remaining is how many whole tokens are left after this request.
	Remaining int
	// RetryAfter is how long until one token is available, when not allowed.
	RetryAfter time.Duration
}

type bucket struct {
	tokens float64
	last   time.Time
}

// Limiter holds one bucket per key.
type Limiter struct {
	mu      sync.Mutex
	buckets map[string]*bucket
	now     func() time.Time
	idleTTL time.Duration
	sweeps  int
}

// New returns a Limiter. now is injectable for tests; nil means time.Now.
func New(now func() time.Time) *Limiter {
	if now == nil {
		now = time.Now
	}
	return &Limiter{buckets: map[string]*bucket{}, now: now, idleTTL: 10 * time.Minute}
}

// Allow takes one token from key's bucket, which refills at rps tokens per
// second up to burst.
func (l *Limiter) Allow(key string, rps, burst int) Decision {
	if rps <= 0 {
		rps = 1
	}
	if burst <= 0 {
		burst = 1
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.maybeSweep(now)

	b, ok := l.buckets[key]
	if !ok {
		b = &bucket{tokens: float64(burst), last: now}
		l.buckets[key] = b
	}
	if elapsed := now.Sub(b.last).Seconds(); elapsed > 0 {
		b.tokens = math.Min(float64(burst), b.tokens+elapsed*float64(rps))
	}
	b.last = now
	d := Decision{Limit: burst}
	if b.tokens >= 1 {
		b.tokens--
		d.Allowed = true
		d.Remaining = int(b.tokens)
		return d
	}
	d.RetryAfter = time.Duration((1 - b.tokens) / float64(rps) * float64(time.Second))
	return d
}

// maybeSweep drops idle buckets every 1024 calls so memory tracks active keys.
func (l *Limiter) maybeSweep(now time.Time) {
	l.sweeps++
	if l.sweeps%1024 != 0 {
		return
	}
	for k, b := range l.buckets {
		if now.Sub(b.last) > l.idleTTL {
			delete(l.buckets, k)
		}
	}
}

// Len returns the number of tracked buckets.
func (l *Limiter) Len() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.buckets)
}
