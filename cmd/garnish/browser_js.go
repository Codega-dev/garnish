//go:build js

package main

import (
	"syscall/js"

	"example.com/garnish/app/appsettings"
	"github.com/ricochet2200/glimmer/browser"
)

// initBrowser runs at startup in the WASM build. Normally the HTML shell has
// already captured the SSO token into localStorage before the wasm loaded; this
// is the fallback for when the wasm is opened with a token still in the URL. It
// applies the same rule as the page script: a URL token is stored only when
// this tab started a sign-in (the per-tab attempt flag is set). In every case
// the token is stripped from the URL so a refresh doesn't re-apply a stale
// value (and so a stray token can't replace the stored key).
//
// Ordering invariant: the token strip (replaceState to the bare pathname)
// runs here, before the app's MainWidget installs the router and calls
// Restore. Restore reads the hash as a route, so a token left in the hash
// would misroute the first page — and a route must never carry a token.
// #token=<key> carries no route and restores to the first page; a route
// hash carries no token and restores to its page.
func initBrowser() {
	loc := js.Global().Get("location")
	ss := js.Global().Get("sessionStorage")

	attemptVal := ss.Call("getItem", "garnish_sso_attempt")
	attempt := !attemptVal.IsNull() && !attemptVal.IsUndefined() && attemptVal.String() != ""

	if token := TokenFromURL(loc.Get("hash").String(), loc.Get("search").String(), attempt); token != "" {
		cfg := appsettings.Load()
		cfg.APIKey = token
		_ = appsettings.Save(cfg)
		ss.Call("removeItem", "garnish_sso_attempt")
	}

	// Scrub any token from the URL (stored or not).
	hash := loc.Get("hash").String()
	search := loc.Get("search").String()
	if tokenFrom(hash) != "" || tokenFrom(search) != "" {
		js.Global().Get("history").Call("replaceState", nil, "", loc.Get("pathname").String())
	}

	// From here on this page acts with one sign-in, or with none.
	appsettings.PinKey(appsettings.Load().APIKey)

	browser.SetOpener(func(u string) error {
		js.Global().Call("open", u, "_blank", "noopener,noreferrer")
		return nil
	})
}
