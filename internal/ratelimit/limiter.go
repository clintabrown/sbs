// Package ratelimit limits requests with a token bucket for each key.
package ratelimit

import (
	"math"
	"sync"
	"time"
)

const (
	// sweepThreshold is the number of buckets that starts a cleanup.
	sweepThreshold = 1024
	// idleTimeout is the time after which an unused bucket is removed.
	idleTimeout = 10 * time.Minute
)

// Limiter is a set of token buckets, one for each key.
type Limiter struct {
	mu      sync.Mutex
	buckets map[string]*bucket
	burst   float64
	idle    time.Duration
	now     func() time.Time
	rate    float64
	sweepAt int
}

// bucket is the token bucket of one key.
type bucket struct {
	last   time.Time
	tokens float64
}

// New creates a limiter that allows perMinute requests with a burst.
func New(perMinute, burst int) *Limiter {
	return NewWithClock(perMinute, burst, time.Now)
}

// NewWithClock creates a limiter with a clock for tests.
func NewWithClock(perMinute, burst int, now func() time.Time) *Limiter {
	if perMinute < 1 {
		perMinute = 1
	}
	if burst < 1 {
		burst = 1
	}

	return &Limiter{
		buckets: make(map[string]*bucket),
		burst:   float64(burst),
		idle:    idleTimeout,
		now:     now,
		rate:    float64(perMinute) / 60,
		sweepAt: sweepThreshold,
	}
}

// Allow takes one token for the key.
// It returns false and the wait for the next token when the bucket is empty.
func (l *Limiter) Allow(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	l.prune(now)

	b, ok := l.buckets[key]
	if !ok {
		b = &bucket{last: now, tokens: l.burst}
		l.buckets[key] = b
	}

	b.refill(now, l.rate, l.burst)

	if b.tokens >= 1 {
		b.tokens--

		return true, 0
	}

	wait := time.Duration(math.Ceil((1-b.tokens)/l.rate)) * time.Second
	if wait < time.Second {
		wait = time.Second
	}

	return false, wait
}

// prune removes buckets that have been idle for a long time.
// It runs only when the number of buckets is high.
func (l *Limiter) prune(now time.Time) {
	if len(l.buckets) < l.sweepAt {
		return
	}

	for key, b := range l.buckets {
		if now.Sub(b.last) > l.idle {
			delete(l.buckets, key)
		}
	}
}

// refill adds the tokens that the elapsed time earns, up to the burst.
func (b *bucket) refill(now time.Time, rate, burst float64) {
	elapsed := now.Sub(b.last).Seconds()
	if elapsed <= 0 {
		return
	}

	b.tokens = math.Min(burst, b.tokens+elapsed*rate)
	b.last = now
}
