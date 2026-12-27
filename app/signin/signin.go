package signin

import (
	"errors"
	"net/url"
)

// Request is one sign-in.
type Request struct {
	// App is the application's name in lower case, for the page's storage and the
	// last page of the native flow.
	App string
	// Origin is the server's ("https://omni.example"), Connection one of its
	// sign-in connections.
	Origin, Connection string
	// KeepPage is for the browser: the person has text in this page that is not
	// saved, so they sign in in a window of its own. Without it the tab goes to the
	// server and comes back.
	KeepPage bool
}

// ErrBlocked answers a sign-in whose window the browser did not open.
var ErrBlocked = errors.New("the browser blocked the sign-in window; allow pop-up windows for this page and try again")

// What Start leaves in the tab's sessionStorage for the page's script.
const (
	attemptSuffix = "_sso_attempt" // AttemptPage or AttemptWindow
	returnSuffix  = "_sso_return"  // the address's fragment to come back to
	// AttemptPage and AttemptWindow say what the sign-in was started in: the page
	// itself, or a window that has nothing more to do once it has the key.
	AttemptPage   = "page"
	AttemptWindow = "window"
)

// AttemptKey is the name under which Start notes, in the tab's sessionStorage, that
// the tab began a sign-in.
func AttemptKey(app string) string { return app + attemptSuffix }

// ReturnKey is the name under which Start notes which address inside the
// application the person was at.
func ReturnKey(app string) string { return app + returnSuffix }

// loginURL is where the server starts the sign-in. The key it makes lasts (90 days
// on omni), where a session token lasts minutes.
func (r Request) loginURL(redirect string) string {
	return r.Origin + "/auth/" + url.PathEscape(r.Connection) + "/login?token_type=apikey&redirect=" + url.QueryEscape(redirect)
}
