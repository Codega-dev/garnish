package widgets

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
)

// TestSelectedWidgetURL: the canvas's page host serves app URLs — the
// document root reads as its page URL, a nested widget as page/widget —
// through nav.URLOf. The inspector header copies this string.
func TestSelectedWidgetURL(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "home-page", Children: []models.NodeJSON{
		{Type: "Label", ID: "greeting"},
	}})
	c := NewCanvas(catalog.New(), doc, func(string) {}, func() {})
	c.Reset(doc)

	c.SelectNode("root")
	url, ok := c.SelectedWidgetURL()
	if !ok {
		t.Fatal("a selected root node must have a URL")
	}
	if want := "#/canvas_root"; url != want {
		t.Errorf("page URL = %q, want %q", url, want)
	}
	c.SelectNode("greeting")
	url, ok = c.SelectedWidgetURL()
	if !ok {
		t.Fatal("a selected widget must have a URL")
	}
	if want := "#/canvas_root/greeting"; url != want {
		t.Errorf("widget URL = %q, want %q", url, want)
	}
	c.SelectNode("missing")
	if _, ok := c.SelectedWidgetURL(); ok {
		t.Error("a selection with no live widget must have no URL")
	}
}

// TestBindingWizardTargetable_ComboBox: the wizard-eligible set is the Tree
// family, stamping containers, the ComboBox (options binding), the Stepper
// (steps sync to a ticket workflow, scope binds the ticket), and any widget
// with a bindable Input (Label/Badge/Button — scalar value sinks). Widgets
// with none of those surfaces (Separator) are not. This drives the
// right-click "Configure data…" item — there is no longer a floating gear.
func TestBindingWizardTargetable_ComboBox(t *testing.T) {
	c := NewCanvas(catalog.New(), models.New(), nil, nil)
	cases := map[string]bool{
		"ComboBox":    true,
		"Tree":        true,
		"Container":   true,
		"Stepper":     true, // steps sync to a ticket workflow; scope binds the ticket
		"Button":      true, // declares a bindable Input (label text) → value sink
		"Label":       true, // the canonical value sink
		"Badge":       true,
		"Chart":       true, // declares a series shape → the dialog's chart target
		"Toolbar":     true, // binds no query: sections route by key to the shell
		"ButtonGroup": true, // rail members + actions
		"Condition":   true, // declares a schema shape → the field-list target
		"Separator":   false,
	}
	for typ, want := range cases {
		got := c.bindingWizardTargetable(&models.NodeJSON{Type: typ, ID: "x"})
		if got != want {
			t.Errorf("bindingWizardTargetable(%s) = %v, want %v", typ, got, want)
		}
	}
}
