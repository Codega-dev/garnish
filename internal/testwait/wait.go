package testwait

import (
	"testing"
	"time"
)

// PollInterval is how often Until and UntilDo re-check their condition.
const PollInterval = 2 * time.Millisecond

// Until polls cond until it returns true, failing the test at timeout.
func Until(t testing.TB, timeout time.Duration, what string, cond func() bool) {
	t.Helper()
	UntilDo(t, timeout, what, nil, cond)
}

// UntilDo calls step (when non-nil) before each check of cond until cond
// returns true, failing the test at timeout. Use it for UI pumps and drains
// that must run between checks.
func UntilDo(t testing.TB, timeout time.Duration, what string, step func(), cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		if step != nil {
			step()
		}
		if cond() {
			return
		}
		if !time.Now().Before(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(PollInterval)
	}
}

// Stays checks that cond keeps returning true for the quiet window, failing
// immediately if it turns false. It is the bounded form of "wait a while and
// make sure nothing happened".
func Stays(t testing.TB, quiet time.Duration, what string, cond func() bool) {
	t.Helper()
	StaysDo(t, quiet, what, nil, cond)
}

// StaysDo is Stays with a step run before each check, for conditions that
// require periodic work (GC, draining a queue) during the quiet window.
func StaysDo(t testing.TB, quiet time.Duration, what string, step func(), cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(quiet)
	for {
		if step != nil {
			step()
		}
		if !cond() {
			t.Fatalf("unexpected change while waiting for %s", what)
		}
		if !time.Now().Before(deadline) {
			return
		}
		time.Sleep(PollInterval)
	}
}

// Quiet runs step until changed reports false for the whole quiet window; a
// change restarts the window. Use it for "let in-flight work settle" when no
// single positive condition exists.
func Quiet(t testing.TB, quiet time.Duration, what string, step func(), changed func() bool) {
	t.Helper()
	deadline := time.Now().Add(quiet)
	for {
		if step != nil {
			step()
		}
		if changed() {
			deadline = time.Now().Add(quiet)
		}
		if !time.Now().Before(deadline) {
			return
		}
		time.Sleep(PollInterval)
	}
}
