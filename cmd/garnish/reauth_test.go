package main

import (
	"testing"

	"example.com/garnish/pages"
	"github.com/ricochet2200/glimmer/mainwindow"
)

// In the browser the shell shows the sign-in page itself, so a server that no longer takes
// the sign-in brings no other one.
func TestHasGate(t *testing.T) {
	was := inBrowser
	defer func() { inBrowser = was }()
	mw := mainwindow.NewMainWindow(nil)
	t.Cleanup(mw.Close)
	g := &game{mw: mw}
	for _, browser := range []bool{false, true} {
		inBrowser = func() bool { return browser }
		mw.Root = newRootProbe("sign-in")
		if g.hasGate() {
			t.Errorf("browser %v: the sign-in page counts as the shell", browser)
		}
		mw.Root = &pages.MainPage{}
		if g.hasGate() != browser {
			t.Errorf("browser %v: hasGate %v", browser, !browser)
		}
	}
	mw.Root = nil
}
