//go:build js

package main

import (
	"net/url"
	"strings"
	"syscall/js"

	"example.com/garnish/app/appsettings"
	"github.com/ricochet2200/glimmer/browser"
)

// initBrowser runs at startup in the WASM build. Normally the HTML shell has
// already captured the SSO token into localStorage before the wasm loaded; this
// is the fallback for when the wasm is opened with a token still in the URL. It
// extracts the API key (the omni OAuth callback delivers it in the URL fragment
// — #token=<key> — for browsers, or the query string for the legacy/loopback
// flow), saves it, then strips it from the URL so a refresh doesn't re-apply a
// stale value.
//
// Ordering invariant: the token strip (replaceState to the bare pathname)
// runs here, before the app's MainWidget installs the router and calls
// Restore. Restore reads the hash as a route, so a token left in the hash
// would misroute the first page — and a route must never carry a token.
// #token=<key> carries no route and restores to the first page; a route
// hash carries no token and restores to its page.
func initBrowser() {
	if token := urlToken(); token != "" {
		cfg := appsettings.Load()
		cfg.APIKey = token
		_ = appsettings.Save(cfg)
		loc := js.Global().Get("location")
		// replaceState with just the pathname drops both the query and fragment.
		loc.Call("replaceState", nil, "", loc.Get("pathname").String())
	}

	browser.SetOpener(func(u string) error {
		js.Global().Call("open", u, "_blank")
		return nil
	})
}

// urlToken parses token= from the current page URL — the fragment first (the
// browser SSO delivery, kept out of server logs), then the query string (the
// legacy/loopback delivery).
func urlToken() string {
	loc := js.Global().Get("location")
	if t := tokenFrom(loc.Get("hash").String()); t != "" {
		return t
	}
	return tokenFrom(loc.Get("search").String())
}

// tokenFrom pulls the "token" parameter out of a URL query or fragment string
// (with its leading "?" or "#").
func tokenFrom(s string) string {
	s = strings.TrimPrefix(strings.TrimPrefix(s, "?"), "#")
	if s == "" {
		return ""
	}
	params, err := url.ParseQuery(s)
	if err != nil {
		return ""
	}
	return params.Get("token")
}
