package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/nav"
)

// A built main page installs its router, so nav.Open of an app URL (a
// notification's button, a document's app link) reaches it.
func TestMainPageInstallsRouter(t *testing.T) {
	newTestShell(t)
	if nav.Default() == nil {
		t.Fatal("nav.Default() is nil after building the main page")
	}
}
