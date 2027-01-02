package ratelimited

import (
	"sync/atomic"
	"time"
)

// shortest is the least time one refusal counts for, so a notice about a
// refusal of a second can still be read.
const shortest = 5 * time.Second

var until atomic.Int64 // Unix nanoseconds; 0 when never refused

// Refused records a 429 whose answer asked to wait for wait (0 when it named
// no time). Of several refusals the latest end counts. Safe to call from any
// goroutine.
func Refused(wait time.Duration) {
	end := time.Now().Add(max(wait, shortest)).UnixNano()
	for {
		cur := until.Load()
		if end <= cur || until.CompareAndSwap(cur, end) {
			return
		}
	}
}

// Until returns when the server takes requests again, as far as its answers
// said, and whether that is still to come.
func Until() (time.Time, bool) {
	end := time.Unix(0, until.Load())
	return end, time.Now().Before(end)
}

// Reset forgets every refusal: at sign-out, as the budget is the person's, and
// in tests.
func Reset() { until.Store(0) }
