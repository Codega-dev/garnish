package pagecheck

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
)

// TestMaterialize_RegisteredRootIsBuiltFromTheFile pins the root-shell rule
// in cards.Materialize: a document whose root is a registered project widget
// is built as a shell and filled from the document's children (same as the
// canvas), not by running the card's Go constructor.
func TestMaterialize_RegisteredRootIsBuiltFromTheFile(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc, err := goread.ParseLenient("../../cards/workflow_state_card.glimmer.go", reg)
	if err != nil {
		t.Fatalf("ParseLenient(workflow_state_card): %v", err)
	}
	w := cards.Materialize(reg, doc)
	if w == nil {
		t.Fatal("Materialize returned nil")
	}
	if _, ok := w.(*cards.WorkflowStateCard); ok {
		t.Fatalf("Materialize returned *cards.WorkflowStateCard, want a *core.BaseWidget shell filled from the file")
	}
	if _, ok := w.(*core.BaseWidget); !ok {
		t.Fatalf("Materialize returned %T, want *core.BaseWidget", w)
	}
	if got := core.FindByID(w, "state-card"); got == nil {
		t.Error(`no widget with id "state-card" (shell was not filled from the document's children)`)
	}
}

// TestMaterialize_DeclaredHiddenIsHidden pins the declared-hidden rule in
// cards.Materialize: a node the file declares hidden (SetVisible(false)) is
// hidden in the headless preview, unlike the canvas which keeps it
// selectable.
func TestMaterialize_DeclaredHiddenIsHidden(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc, err := goread.ParseLenient("../../cards/font_card.glimmer.go", reg)
	if err != nil {
		t.Fatalf("ParseLenient(font_card): %v", err)
	}
	w := cards.Materialize(reg, doc)
	if w == nil {
		t.Fatal("Materialize returned nil")
	}
	got := core.FindByID(w, "fc-preview-btn")
	if got == nil {
		t.Fatal(`no widget with id "fc-preview-btn"`)
	}
	if got.Base() == nil {
		t.Fatal(`widget "fc-preview-btn" has nil Base()`)
	}
	if got.Base().IsVisible() {
		t.Error(`widget "fc-preview-btn" is visible, want hidden (file declares SetVisible(false))`)
	}
}
