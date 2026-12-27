// Package authstate tracks a single cross-cutting auth failure signal: when
// any data source receives a 401 from the server, it calls Fail() to clear
// the stale credential and raise the signal. The game loop polls Failed()
// each frame and shows the sign-in page when it fires.
//
// **invariant:** once Fail() runs, APIKey is cleared from disk and
// authFailed stays true until Reset() is called by the re-auth completion
// callback — subsequent Fail() calls before reset are no-ops.
package authstate

import (
	"sync/atomic"

	"example.com/garnish/app/appsettings"
)

var authFailed atomic.Bool

// Fail clears the stored per-user API key and raises the auth-failure signal so
// the game loop can show the sign-in page. Safe to call from any goroutine.
// Idempotent — only the first call clears the key; subsequent calls before
// Reset are no-ops.
//
// A 401 with no per-user key stored is left alone: it means an offline session
// (the user chose "Use offline"), which SSO re-auth would not fix. Raising the
// signal there would shove the sign-in page at a user who deliberately has no
// per-user credential, so we don't.
func Fail() {
	cfg := appsettings.Load()
	if cfg.APIKey == "" {
		return
	}
	if !authFailed.CompareAndSwap(false, true) {
		return
	}
	cfg.APIKey = ""
	_ = appsettings.Save(cfg)
}

// FailKey is Fail for the answer to a request that was made with key: one that comes
// after somebody signed in again says nothing about the new sign-in.
func FailKey(key string) {
	if key != "" && appsettings.Load().APIKey == key {
		Fail()
	}
}

// Failed reports whether an auth failure has been signalled and not yet
// handled. The game loop polls this each frame.
func Failed() bool { return authFailed.Load() }

// Reset clears the signal. Call it from the re-auth completion callback
// (after the user has logged in and the new key is stored) so further
// auth errors can be detected again.
func Reset() { authFailed.Store(false) }
