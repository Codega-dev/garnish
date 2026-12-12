package pages

import (
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// standaloneTestCollection builds a manual-options collection the way the
// Source step does for an option target: a ComboBox owner whose literal
// options back the Standalone card's editor.
func standaloneTestCollection(t *testing.T) cards.OptionCollection {
	t.Helper()
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "ComboBox", ID: "owner",
		Props: map[string]interface{}{"Options": []string{"A", "B"}}})
	committed := 0
	ct := NewConfigureBinding()
	ct.Configure("owner", testBindingContext(doc, "owner", bindOptions, &committed))
	coll := ct.standaloneCollection()
	if coll == nil {
		t.Fatal("standalone target has no manual-options collection")
	}
	return coll
}

// TestDataSourcePicker_EmptyStandaloneCardShowsNoStrip: the Standalone card's
// content host starts hidden and stays hidden while no collection is mounted —
// a rows target (nil collection) shows no empty tinted strip — and appears
// only while a manual-options editor is mounted.
func TestDataSourcePicker_EmptyStandaloneCardShowsNoStrip(t *testing.T) {
	p := NewDataSourcePicker()
	host, _ := core.FindByID(p, "Container3").(*inputs.Container)
	if host == nil {
		t.Fatal("Standalone card host (Container3) must resolve")
	}
	if host.IsVisible() {
		t.Error("fresh picker: Container3 must start hidden")
	}

	p.SetStandaloneCollection(nil, nil, nil)
	if host.IsVisible() {
		t.Error("nil collection: Container3 must stay hidden (no empty strip)")
	}

	coll := standaloneTestCollection(t)
	noop := func() {}
	p.SetStandaloneCollection(coll, noop, noop)
	if !host.IsVisible() {
		t.Error("mounted collection: Container3 must be visible to host its editor")
	}
	if !p.HasStandaloneEditor() {
		t.Error("mounted collection: picker should host a standalone editor")
	}

	p.SetStandaloneCollection(nil, nil, nil)
	if host.IsVisible() {
		t.Error("cleared collection: Container3 must hide again")
	}
	if p.HasStandaloneEditor() {
		t.Error("cleared collection: picker should host no standalone editor")
	}
}

// TestDataSourcePicker_FunctionComboHasNoWrapperContainer: the Function Call
// combo is added straight into the radio's option container — like SourceTable
// on the Server-table card — not inside a second tinted container, so the
// Function card shows no extra box.
func TestDataSourcePicker_FunctionComboHasNoWrapperContainer(t *testing.T) {
	p := NewDataSourcePicker()
	fn, _ := core.FindByID(p, "FunctionCallDropdown").(*inputs.ComboBox)
	if fn == nil {
		t.Fatal("FunctionCallDropdown must resolve")
	}
	if core.FindByID(p, "Container4") != nil {
		t.Error("Container4 must be gone: the function combo has no wrapper container")
	}
	parent := fn.Parent()
	if parent == nil {
		t.Fatal("FunctionCallDropdown has no parent")
	}
	if _, ok := parent.(*inputs.Container); ok {
		t.Errorf("FunctionCallDropdown's parent is %T, want the radio's option container", parent)
	}
	kind, _ := core.FindByID(p, "SourceKind").(*inputs.RadioButton)
	if kind == nil {
		t.Fatal("SourceKind must resolve")
	}
	if parent != core.Widget(kind.OptionContainer(2)) {
		t.Error("FunctionCallDropdown must sit directly in the Function card's option container")
	}
}

// TestDataSourcePicker_SourceKindScrollsInsideSourceScroll: the four SourceKind
// cards are taller than the room left under the title at the default page size,
// so the picker hosts them in SourceScroll — a vertically scrolling container
// filling the leftover height of the vertical root layout — instead of letting
// them escape the root. SourceKind sits inside SourceScroll; SourceScroll and
// SourceHint stay direct children of the picker.
func TestDataSourcePicker_SourceKindScrollsInsideSourceScroll(t *testing.T) {
	p := NewDataSourcePicker()
	scroll, _ := core.FindByID(p, "SourceScroll").(*inputs.Container)
	if scroll == nil {
		t.Fatal("SourceScroll must resolve")
	}
	if !scroll.ScrollsY() {
		t.Error("SourceScroll must scroll vertically")
	}
	kind, _ := core.FindByID(p, "SourceKind").(*inputs.RadioButton)
	if kind == nil {
		t.Fatal("SourceKind must resolve")
	}
	if kind.Parent() != core.Widget(scroll) {
		t.Errorf("SourceKind's parent is %v, want SourceScroll", kind.Parent())
	}
	// The picker never calls SetSelf, so the root's children parent to the
	// embedded BaseWidget — the picker's own widget, id "data-source-picker".
	if sp := scroll.Parent(); sp == nil || sp.ID() != "data-source-picker" {
		t.Errorf("SourceScroll's parent must be the picker, got %v", scroll.Parent())
	}
	hint, _ := core.FindByID(p, "SourceHint").(*inputs.Label)
	if hint == nil {
		t.Fatal("SourceHint must resolve")
	}
	if hp := hint.Parent(); hp == nil || hp.ID() != "data-source-picker" {
		t.Errorf("SourceHint's parent must be the picker, got %v", hint.Parent())
	}
}
