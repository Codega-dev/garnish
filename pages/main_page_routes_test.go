package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/nav"
)

// A built main page installs its router, so nav.Open of an app URL (a
// notification's button, a document's app link) reaches it.
func TestMainPageInstallsRouter(t *testing.T) {
	s := newTestShell(t)
	if nav.Default() == nil {
		t.Fatal("nav.Default() is nil after building the main page")
	}
	if err := nav.Default().Go("#/wiki/"); err != nil {
		t.Fatalf("Go(#/wiki/) = %v, want nil", err)
	}
	page := s.shell.PageAt(s.shell.Active())
	if core.FindByID(page, "wiki") == nil {
		t.Fatal("active page after Go(#/wiki/) does not hold the wiki widget")
	}
}
