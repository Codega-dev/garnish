//go:build js

package pages

import (
	"net/url"
	"syscall/js"
)

const desktopAuthSupported = true

// startLogin implements the browser SSO flow. It redirects the current tab to
// the omni OAuth endpoint for connection with the current page as the redirect
// target. The server bounces back to that URL with ?token=<apikey> after the
// provider auth completes; browser_js.go extracts the token on the next page load.
//
// onToken is never called in the tab that initiates the flow — the page
// navigates away. It is only here to satisfy the shared signature.
func startLogin(origin, connection string, onToken func(key string, err error)) {
	loc := js.Global().Get("location")
	u, err := url.Parse(loc.Get("href").String())
	if err != nil {
		onToken("", err)
		return
	}
	u.RawQuery = ""
	u.Fragment = ""
	loginURL := origin + "/auth/" + url.PathEscape(connection) + "/login?token_type=apikey&redirect=" + url.QueryEscape(u.String())
	loc.Set("href", loginURL)
}
