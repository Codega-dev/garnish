package gql

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"example.com/garnish/app/ratelimited"
)

// omni answers HTTP 429 when the caller's query-time budget is spent (see
// omni docs/kb/quotas-and-rate-limits.md). The refusal happens before the
// handler runs, so nothing was read or written and the request is safe to
// send again, mutations included. omni computes Retry-After from the real
// deficit; a client that waits it out gets in, one that retries at once
// holds the budget at zero.
const (
	// rateLimitMaxWait bounds the total time one call spends waiting out
	// 429s before it gives up with RateLimitedError.
	rateLimitMaxWait = 60 * time.Second
	// rateLimitFallbackWait is the wait when a 429 carries no usable
	// Retry-After.
	rateLimitFallbackWait = time.Second
)

// RateLimitedError is a 429 that outlasted rateLimitMaxWait. RetryAfter is
// the server's last Retry-After (0 when it sent none).
type RateLimitedError struct {
	RetryAfter time.Duration
	Body       string
}

func (e *RateLimitedError) Error() string {
	if e.RetryAfter > 0 {
		return fmt.Sprintf("rate limited (HTTP 429), retry after %s: %s", e.RetryAfter.Round(time.Second), e.Body)
	}
	return "rate limited (HTTP 429): " + e.Body
}

// sleepFor is the wait between 429 retries; tests replace it.
var sleepFor = func(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// DoRateLimited sends the request build returns and, while omni answers
// 429, waits out Retry-After and sends a freshly built one, for at most
// rateLimitMaxWait in total. build is called once per attempt because a
// request body cannot be replayed. Any other response, or a transport
// error, is returned as is; the caller owns the response body. When the
// wait is exhausted, or would outlast ctx's deadline, the result is a
// *RateLimitedError; a ctx cancelled during the wait gives ctx's error.
func DoRateLimited(ctx context.Context, hc *http.Client, build func() (*http.Request, error)) (*http.Response, error) {
	var waited time.Duration
	for {
		req, err := build()
		if err != nil {
			return nil, err
		}
		resp, err := hc.Do(req)
		if err != nil || resp.StatusCode != http.StatusTooManyRequests {
			return resp, err
		}
		retry := parseRetryAfter(resp.Header)
		ratelimited.Refused(retry)
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		resp.Body.Close()
		wait := retry
		if wait <= 0 {
			wait = rateLimitFallbackWait
		}
		if waited+wait > rateLimitMaxWait {
			return nil, &RateLimitedError{RetryAfter: retry, Body: strings.TrimSpace(string(body))}
		}
		if end, ok := ctx.Deadline(); ok && time.Until(end) < wait {
			return nil, &RateLimitedError{RetryAfter: retry, Body: strings.TrimSpace(string(body))}
		}
		if err := sleepFor(ctx, wait); err != nil {
			return nil, err
		}
		waited += wait
	}
}

// parseRetryAfter reads a Retry-After header: delta-seconds, or an HTTP
// date. Unparseable and past values yield 0.
func parseRetryAfter(h http.Header) time.Duration {
	v := strings.TrimSpace(h.Get("Retry-After"))
	if v == "" {
		return 0
	}
	if secs, err := strconv.Atoi(v); err == nil {
		if secs <= 0 {
			return 0
		}
		return time.Duration(secs) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil {
		if d := time.Until(t); d > 0 {
			return d
		}
	}
	return 0
}
