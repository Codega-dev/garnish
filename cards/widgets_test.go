// Package cards_test exercises every card chrome's .glimmer.go source
// as a round-trippable garnish document — proving each one is dogfood-
// openable and that no-op saves don't dirty version control.
package cards_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
)

// newTestRegistry returns a registry with garnish's project + built-in cards
// (ColorPair, ColorRamp, …) registered, mirroring app startup — so goread can
// resolve garnish-side constructors like NewColorPair in the .glimmer.go
// sources under test.
func newTestRegistry() *catalog.Registry {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	return reg
}

type widgetCase struct {
	name string
	path string
	new  func() core.Widget
}

var allWidgets = []widgetCase{
	{name: "palette", path: "palette.glimmer.go", new: func() core.Widget { return cards.NewPalette() }},
	{name: "inspector", path: "inspector.glimmer.go", new: func() core.Widget { return cards.NewInspector() }},
	{name: "signal_connector", path: "signal_connector.glimmer.go", new: func() core.Widget {
		return cards.NewSignalConnector("signal-connector", catalog.New(), &models.Document{})
	}},
}

func TestWidgets_NewReturnsRoot(t *testing.T) {
	for _, w := range allWidgets {
		t.Run(w.name, func(t *testing.T) {
			if w.new() == nil {
				t.Fatalf("%s New returned nil", w.path)
			}
		})
	}
}

func TestWidgets_GoreadParses(t *testing.T) {
	reg := newTestRegistry()
	for _, w := range allWidgets {
		t.Run(w.name, func(t *testing.T) {
			doc, err := goread.Parse(w.path, reg)
			if err != nil {
				t.Fatalf("goread.Parse(%s): %v", w.path, err)
			}
			if doc == nil || doc.Root.Type == "" {
				t.Fatalf("%s: empty document", w.path)
			}
		})
	}
}

func TestWidgets_GowriteNoOpStable(t *testing.T) {
	reg := newTestRegistry()
	for _, w := range allWidgets {
		t.Run(w.name, func(t *testing.T) {
			doc, err := goread.Parse(w.path, reg)
			if err != nil {
				t.Fatalf("goread.Parse: %v", err)
			}
			out, err := gowrite.Build(w.path, doc, reg, "cards")
			if err != nil {
				t.Fatalf("gowrite.Build: %v", err)
			}
			original, err := os.ReadFile(w.path)
			if err != nil {
				t.Fatalf("read original: %v", err)
			}
			norm := func(b []byte) []byte { return bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n")) }
			if string(norm(out)) == string(norm(original)) {
				return
			}
			// See the note on the pages counterpart: GARNISH_UPDATE_PAGES=1
			// rewrites these the way saving in the app would.
			if os.Getenv("GARNISH_UPDATE_PAGES") != "" {
				if err := os.WriteFile(w.path, out, 0o644); err != nil {
					t.Fatalf("update %s: %v", w.path, err)
				}
				t.Logf("updated %s", w.path)
				return
			}
			t.Errorf("%s: no-op save produced a diff (GARNISH_UPDATE_PAGES=1 to accept):\n--- want ---\n%s\n--- got ---\n%s",
				w.path, original, out)
		})
	}
}

func TestWidgets_ParseRoundTripsToTemp(t *testing.T) {
	reg := newTestRegistry()
	for _, w := range allWidgets {
		t.Run(w.name, func(t *testing.T) {
			doc, err := goread.Parse(w.path, reg)
			if err != nil {
				t.Fatalf("initial parse: %v", err)
			}
			tmp := filepath.Join(t.TempDir(), filepath.Base(w.path))
			if data, err := os.ReadFile(w.path); err == nil {
				_ = os.WriteFile(tmp, data, 0o644)
			}
			out, err := gowrite.Build(tmp, doc, reg, "cards")
			if err != nil {
				t.Fatalf("gowrite.Build: %v", err)
			}
			if err := os.WriteFile(tmp, out, 0o644); err != nil {
				t.Fatalf("write tmp: %v", err)
			}
			doc2, err := goread.Parse(tmp, reg)
			if err != nil {
				t.Fatalf("re-parse: %v", err)
			}
			if got := nodeCount(&doc2.Root); got != nodeCount(&doc.Root) {
				t.Errorf("%s: node count diverged after round-trip: got %d, want %d",
					w.path, got, nodeCount(&doc.Root))
			}
		})
	}
}

func nodeCount(n *models.NodeJSON) int {
	c := 1
	for i := range n.Children {
		c += nodeCount(&n.Children[i])
	}
	return c
}
