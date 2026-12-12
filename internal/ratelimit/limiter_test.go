package ratelimit

import (
	"testing"
	"time"
)

// clock is a controllable clock for the tests.
type clock struct {
	now time.Time
}

// Now returns the current time of the clock.
func (c *clock) Now() time.Time {
	return c.now
}

// Add moves the clock forward.
func (c *clock) Add(d time.Duration) {
	c.now = c.now.Add(d)
}

func TestLimiter_Allow(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args struct {
			advance  time.Duration
			attempts int
			key      string
		}
		fields struct {
			burst     int
			perMinute int
		}
		name string
		want struct {
			allowed []bool
			retry   time.Duration
		}
	}{
		{
			name: "Allows the burst.",
			args: struct {
				advance  time.Duration
				attempts int
				key      string
			}{attempts: 3, key: "company"},
			fields: struct {
				burst     int
				perMinute int
			}{burst: 3, perMinute: 60},
			want: struct {
				allowed []bool
				retry   time.Duration
			}{allowed: []bool{true, true, true}},
		},
		{
			name: "Rejects above the burst and reports the wait.",
			args: struct {
				advance  time.Duration
				attempts int
				key      string
			}{attempts: 3, key: "company"},
			fields: struct {
				burst     int
				perMinute int
			}{burst: 2, perMinute: 60},
			want: struct {
				allowed []bool
				retry   time.Duration
			}{allowed: []bool{true, true, false}, retry: time.Second},
		},
		{
			name: "Allows again after the refill.",
			args: struct {
				advance  time.Duration
				attempts int
				key      string
			}{advance: time.Second, attempts: 3, key: "company"},
			fields: struct {
				burst     int
				perMinute int
			}{burst: 1, perMinute: 60},
			want: struct {
				allowed []bool
				retry   time.Duration
			}{allowed: []bool{true, true, true}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := &clock{now: time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)}
			limiter := NewWithClock(tt.fields.perMinute, tt.fields.burst, c.Now)

			allowed := make([]bool, 0, tt.args.attempts)
			var retry time.Duration

			for range tt.args.attempts {
				ok, wait := limiter.Allow(tt.args.key)
				allowed = append(allowed, ok)
				if !ok {
					retry = wait
				}

				c.Add(tt.args.advance)
			}

			for index, want := range tt.want.allowed {
				if allowed[index] != want {
					t.Errorf("Allow() attempt %d = %t, want %t", index+1, allowed[index], want)
				}
			}

			if tt.want.retry != 0 && retry != tt.want.retry {
				t.Errorf("Allow() retry = %v, want %v", retry, tt.want.retry)
			}
		})
	}
}

func TestLimiter_New_ClampsInvalidLimits(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args struct {
			burst     int
			perMinute int
		}
	}{
		{
			name: "Accepts the smallest limits.",
			args: struct {
				burst     int
				perMinute int
			}{burst: 0, perMinute: 0},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			limiter := New(tt.args.perMinute, tt.args.burst)
			ok, _ := limiter.Allow("key")
			if !ok {
				t.Error("Allow() = false, want true")
			}
		})
	}
}

func TestLimiter_Allow_KeepsASeparateBucketForEachKey(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		want []bool
	}{
		{
			name: "Allows each key its own burst.",
			want: []bool{true, true},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := &clock{now: time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)}
			limiter := NewWithClock(60, 1, c.Now)

			res := []bool{}
			for _, key := range []string{"first", "second"} {
				ok, _ := limiter.Allow(key)
				res = append(res, ok)
			}

			for index, want := range tt.want {
				if res[index] != want {
					t.Errorf("Allow() attempt %d = %t, want %t", index+1, res[index], want)
				}
			}
		})
	}
}

func TestLimiter_Allow_PrunesIdleBuckets(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		want int
	}{
		{
			name: "Removes a bucket after the idle timeout.",
			want: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := &clock{now: time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)}
			limiter := NewWithClock(60, 1, c.Now)
			limiter.sweepAt = 1
			limiter.idle = time.Minute

			limiter.Allow("old")
			c.Add(2 * time.Minute)
			limiter.Allow("new")

			if res := len(limiter.buckets); res != tt.want {
				t.Errorf("buckets = %d, want %d", res, tt.want)
			}
		})
	}
}
