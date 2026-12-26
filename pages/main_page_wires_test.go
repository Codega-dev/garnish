package pages

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/projectwidgets"
)

// TestMainPage_GlimmerWiresShellPageChanged pins the page-change save as a
// designer-visible wire: the main-shell PageChanged signal connects to
// MainPage.shellPageChanged, passing the signal's int payload.
func TestMainPage_GlimmerWiresShellPageChanged(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc, err := goread.Parse("main_page.glimmer.go", reg)
	if err != nil {
		t.Fatalf("goread main_page.glimmer.go: %v", err)
	}
	for _, w := range doc.Wires {
		if w.SenderID == "main-shell" && w.SignalName == "PageChanged" {
			if w.Method != "shellPageChanged" {
				t.Errorf("main-shell PageChanged wire method = %q, want %q", w.Method, "shellPageChanged")
			}
			if !w.PassSignalParam {
				t.Errorf("main-shell PageChanged wire PassSignalParam = false, want true")
			}
			return
		}
	}
	t.Fatalf("no doc.Wires entry for main-shell PageChanged; wires = %+v", doc.Wires)
}
