package meshery

import (
	"math/rand"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// DefaultBaseBackoff is the initial delay used when Cloud does not send
// Retry-After. It doubles on every retry, jittered and capped.
const DefaultBaseBackoff = 200 * time.Millisecond

// DefaultCapBackoff is the maximum backoff delay.
const DefaultCapBackoff = 8 * time.Second

// Clock is the source of time for parsing Retry-After HTTP dates.
var Clock = time.Now

const maxRetryAfterDuration = time.Duration(1<<63 - 1)

// parseRetryAfter parses an HTTP Retry-After header value: either a
// delta-seconds integer or an HTTP-date. It returns ok=false when the value
// is absent or cannot be parsed. Oversized delta seconds saturate instead of
// overflowing into a negative or short duration.
func parseRetryAfter(value string) (time.Duration, bool) {
	if value == "" {
		return 0, false
	}
	if n, err := strconv.ParseInt(value, 10, 64); err == nil && n >= 0 {
		if n > int64(maxRetryAfterDuration/time.Second) {
			return maxRetryAfterDuration, true
		}
		return time.Duration(n) * time.Second, true
	}
	// ParseInt can report overflow before reaching an invalid suffix.
	if strings.Trim(value, "0123456789") == "" {
		return maxRetryAfterDuration, true
	}
	if t, err := http.ParseTime(value); err == nil {
		d := t.Sub(Clock())
		if d < 0 {
			return 0, true
		}
		return d, true
	}
	return 0, false
}

// Backoff computes the delay before attempt number `attempt` (0-based) of a
// retry: exponential (base * 2^attempt), plus jitter in [0, base], capped.
type Backoff struct {
	Base time.Duration
	Cap  time.Duration
}

// Delay returns the delay before the given retry attempt: exponential
// (base * 2^attempt) plus jitter in [0, base), capped at Cap when Cap is
// positive. A zero or negative Cap means no cap.
func (b Backoff) Delay(attempt int) time.Duration {
	if b.Base <= 0 {
		return 0
	}
	if attempt < 0 {
		attempt = 0
	}
	delay := b.Base
	for i := 0; i < attempt; i++ {
		if b.Cap > 0 && delay >= b.Cap {
			delay = b.Cap
			break
		}
		if delay >= 1<<62 {
			delay = 1 << 62
			break
		}
		delay *= 2
	}
	//nolint:gosec // G404: jitter for backoff does not require cryptographic randomness
	jitter := time.Duration(rand.Float64() * float64(b.Base))
	total := delay + jitter
	if total < delay {
		total = delay
	}
	if b.Cap > 0 && total > b.Cap {
		total = b.Cap
	}
	return total
}
