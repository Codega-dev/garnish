//go:build !js

package main

import (
	"example.com/garnish/app/openurl"
	"github.com/ricochet2200/glimmer/browser"
)

// initBrowser wires glimmer's URL-opener seam to the host OS so external links
// (http(s), mailto) open in the user's default browser / mail client. Without
// this adapter glimmer's browser.OpenURL reports "no opener installed" and the
// editor / Link widget leave external links inert.
func initBrowser() {
	browser.SetOpener(openurl.Open)
}
