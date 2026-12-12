package auth

import (
	"testing"
	"time"
)

func TestRateLimiterRetrySeconds(t *testing.T) {
	start := time.Unix(1_000, 0)
	now := start
	rl := NewRateLimiter(RateLimitConfig{Window: 10 * time.Second, MaxRequests: 1})
	rl.now = func() time.Time { return now }

	if ok, retry := rl.Allow("ip"); !ok || retry != 0 {
		t.Fatalf("first Allow = (%v, %d), want (true, 0)", ok, retry)
	}
	steps := []struct {
		elapsed time.Duration
		want    int
	}{
		{0, 10},
		{500 * time.Millisecond, 10},
		{time.Second, 9},
		{9500 * time.Millisecond, 1},
		{10*time.Second - time.Nanosecond, 1},
		{10 * time.Second, 0},
	}
	for _, step := range steps {
		now = start.Add(step.elapsed)
		if got := rl.RetryAfter("ip"); got != step.want {
			t.Errorf("RetryAfter after %v = %d, want %d", step.elapsed, got, step.want)
		}
	}
}
