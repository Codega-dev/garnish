package cards

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/sourcetrip"
	"github.com/ricochet2200/glimmer/core"
)

// TestMaterialize_OpaqueDeclaredHiddenStaysHidden: the button-group bind
// panel declares its BindRow (an opaque, same-package constructor) hidden
// with SetVisible(false). The reader keeps that call verbatim, and the
// headless preview must still show the row hidden, as Build() leaves it.
func TestMaterialize_OpaqueDeclaredHiddenStaysHidden(t *testing.T) {
	sourcetrip.RegisterGlimmerFileBuilders("example.com/garnish/cards", GlimmerFileBuilders)
	reg := catalog.New()
	doc, err := goread.Parse("buttongroup_bind_panel.glimmer.go", reg)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	w := Materialize(reg, doc)
	if w == nil {
		t.Fatal("Materialize returned nil")
	}
	row := core.FindByID(w, "ButtonLabelRow")
	if row == nil {
		t.Fatal("ButtonLabelRow not in the preview")
	}
	if _, ok := row.(*BindRow); !ok {
		t.Errorf("ButtonLabelRow = %T, want *cards.BindRow", row)
	}
	if row.Base().IsVisible() {
		t.Error("ButtonLabelRow is declared hidden in Build but the preview shows it")
	}
}

// TestApplyOpaqueDeclaredVisible_LastCallWins: a later SetVisible(true)
// undoes an earlier SetVisible(false), as it does when Build runs.
func TestApplyOpaqueDeclaredVisible_LastCallWins(t *testing.T) {
	for _, tc := range []struct {
		calls []interface{}
		want  bool
	}{
		{nil, true},
		{[]interface{}{"SetVisible(false)"}, false},
		{[]interface{}{"SetVisible(false)", "SetVisible(true)"}, true},
		{[]interface{}{"SetVisible(true)", `SetRole("x")`, "SetVisible(false)"}, false},
	} {
		w := core.NewBaseWidget("w")
		node := &models.NodeJSON{ID: "w", Props: map[string]interface{}{"opaqueCalls": tc.calls}}
		applyOpaqueDeclaredVisible(node, w)
		if got := w.IsVisible(); got != tc.want {
			t.Errorf("calls %v: visible = %v, want %v", tc.calls, got, tc.want)
		}
	}
}
