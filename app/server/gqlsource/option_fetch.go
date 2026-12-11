package gqlsource

import (
	"context"
	"errors"
	"time"
)

// Filter-option fetches (ColumnOptions, DistinctOptionSource) are background
// warm-ups: nobody waits on one, but a page can start dozens at once, one per
// filterable column. omni charges each request's duration to the caller's
// query-time budget, so an unbounded burst drains it and the requests after it,
// including the ones a person is waiting on, come back 429. optionFetch bounds
// that burst and turns a 429 into a wait instead of an empty picker.
const (
	// maxOptionFetches is how many option fetches may be in flight at once,
	// across every table in the process.
	maxOptionFetches = 3
	// optionFetchAttempts is how many times one fetch is tried while omni
	// answers 429; the last refusal is returned to the caller.
	optionFetchAttempts = 5
	// optionFetchMaxWait caps one wait between attempts, so a huge
	// Retry-After cannot park a warm-up for minutes.
	optionFetchMaxWait = 30 * time.Second
)

// optionFetchSlots is the process-wide gate behind maxOptionFetches.
var optionFetchSlots = make(chan struct{}, maxOptionFetches)

// optionFetchWait sleeps for d or until ctx ends, reporting whether the full
// wait elapsed. A package variable so tests skip real Retry-After waits.
var optionFetchWait = func(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-ctx.Done():
		return false
	}
}

// optionFetch runs fetch under the process-wide option-fetch gate and retries
// it while omni answers 429, waiting the server's Retry-After (else 1s, 2s,
// 4s, ...) between attempts. Any other error, success, or ctx ending returns
// at once.
//
// **invariant:** at most maxOptionFetches option fetches run at once; a fetch
// waiting out a 429 does not hold a slot, so it never blocks the others.
func optionFetch[T any](ctx context.Context, fetch func(context.Context) (T, error)) (T, error) {
	var zero T
	backoff := time.Second
	for attempt := 1; ; attempt++ {
		select {
		case optionFetchSlots <- struct{}{}:
		case <-ctx.Done():
			return zero, ctx.Err()
		}
		v, err := fetch(ctx)
		<-optionFetchSlots

		var rl RateLimitedError
		if err == nil || !errors.As(err, &rl) || attempt == optionFetchAttempts {
			return v, err
		}
		wait := rl.RetryAfter
		if wait <= 0 {
			wait = backoff
			backoff *= 2
		}
		if wait > optionFetchMaxWait {
			wait = optionFetchMaxWait
		}
		if !optionFetchWait(ctx, wait) {
			return zero, err
		}
	}
}
