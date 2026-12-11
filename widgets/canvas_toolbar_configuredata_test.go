package widgets

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/render"
)

// TestContextMenu_ConfigureDataForToolbar: right-clicking a Toolbar offers
// "Configure data…", opening the section wizard — the bar routes by key
// (it binds no query itself), exactly like the stepper precedent.
func TestContextMenu_ConfigureDataForToolbar(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Toolbar", ID: "bar"})

	c := NewCanvas(catalog.New(), doc, func(string) {}, func() {})
	opened := ""
	c.OpenBindingWizard = func(id string) { opened = id }

	c.handleContextMenu("bar", render.Point{X: 10, Y: 10})
	click := configureDataItem(t, c)
	if click == nil {
		t.Fatal("right-clicking a Toolbar should offer 'Configure data…'")
	}
	click()
	if opened != "bar" {
		t.Fatalf("Configure data… opened %q, want bar", opened)
	}
}
