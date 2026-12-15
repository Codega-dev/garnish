package pages

import (
	"testing"

	"example.com/garnish/app/sourcetrip"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
)

// The Standalone card's options form must be the real OptionsForm both at
// runtime (NewDataSourcePicker) and in the designer preview (the opaque
// builder table) — a placeholder would hide the form from the preview and
// let the clipping checks pass without ever seeing it.
func TestDataSourcePickerBuildsRealOptionsForm(t *testing.T) {
	p := NewDataSourcePicker()
	form, _ := core.FindByID(p, "options-form").(*cards.OptionsForm)
	if form == nil {
		t.Fatal("NewDataSourcePicker built no real *cards.OptionsForm at options-form")
	}
	if p.standaloneForm != form {
		t.Error("picker's standaloneForm is not the built options form")
	}

	w, ok := sourcetrip.BuildOpaque("newEmptyOptionsForm()", p.ID())
	if !ok {
		t.Fatal("no preview builder for opaque call newEmptyOptionsForm()")
	}
	if _, real := w.(*cards.OptionsForm); !real {
		t.Errorf("preview builder built %T, want *cards.OptionsForm", w)
	}
	if _, ok := GlimmerFileBuilders()["newEmptyOptionsForm()"]; !ok {
		t.Error("pages GlimmerFileBuilders table lacks newEmptyOptionsForm()")
	}
}
