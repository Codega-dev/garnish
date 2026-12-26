package conformance_test

import (
	"path"
	"path/filepath"
	"testing"

	"example.com/garnish/conformance"
)

// TestMainPageHasNoBlockingHandWiring keeps MainPage files free of blocking
// hand-wiring: a URL or ticket-selection handler must not be hand-wired into
// a pages/main_page*.go file. It reads the shared real-tree collection, so
// the collection still runs only once per process.
func TestMainPageHasNoBlockingHandWiring(t *testing.T) {
	t.Parallel()
	garnishRoot, findings := realTreeCollection(t)
	for _, f := range findings {
		if f.Rule != "hand-wiring" || f.Severity != conformance.Blocking {
			continue
		}
		rel, err := filepath.Rel(garnishRoot, f.File)
		if err != nil {
			rel = f.File
		}
		rel = filepath.ToSlash(rel)
		matched, _ := path.Match("pages/main_page*.go", rel)
		if !matched {
			continue
		}
		t.Errorf("%s:%d: blocking hand-wiring in MainPage file: %s — move the handler into a MainPage method wired in Build() (as a doc.Wires entry in pages/main_page.glimmer.go)", rel, f.Line, f.Message)
	}
}
