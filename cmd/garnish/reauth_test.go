package main

import (
	"testing"

	"example.com/garnish/pages"
	"github.com/ricochet2200/glimmer/mainwindow"
)

// In the browser the shell keeps the edits of whoever was signed in, so a server that no
// longer takes the sign-in must not end it.
func TestKeepsShell(t *testing.T) {
	was := inBrowser
	defer func() { inBrowser = was }()
	mw := mainwindow.NewMainWindow(nil)
	t.Cleanup(mw.Close)
	g := &game{mw: mw}
	for _, browser := range []bool{false, true} {
		inBrowser = func() bool { return browser }
		mw.Root = newRootProbe("sign-in")
		if g.keepsShell() {
			t.Errorf("browser %v: the sign-in page counts as the shell", browser)
		}
		mw.Root = &pages.MainPage{}
		if g.keepsShell() != browser {
			t.Errorf("browser %v: keepsShell %v", browser, !browser)
		}
	}
	mw.Root = nil
}
