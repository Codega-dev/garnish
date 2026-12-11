package sourcetrip

import (
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/inputs"
)

// TestCardSelectableReads: a Card's Selectable = true is its own bool field
// (an option toggle: hover chrome, click reporting), not the Label's
// read-only text selection — it reads into props with no drop, and a
// non-literal value stays a drop.
func TestCardSelectableReads(t *testing.T) {
	call := parseCtorCall(t, `inputs.NewCard("card")`)
	_, props, drops, err := ParseWithDrops("*inputs.Card", call, []SetterCall{setterCall(t, "Selectable", "true", true)})
	if err != nil {
		t.Fatalf("ParseWithDrops: %v", err)
	}
	if len(drops) != 0 {
		t.Fatalf("drops = %+v, want none", drops)
	}
	if props["Selectable"] != true {
		t.Fatalf("Selectable = %#v, want true", props["Selectable"])
	}
	_, _, drops, err = ParseWithDrops("*inputs.Card", call, []SetterCall{setterCall(t, "Selectable", "someVar", true)})
	if err != nil {
		t.Fatalf("ParseWithDrops: %v", err)
	}
	if len(drops) != 1 {
		t.Fatalf("non-literal Selectable: drops = %+v, want one", drops)
	}
}

// TestCardSelectableIsWritten: a Card with props{"Selectable": true} emits
// the bare field line, and without the prop emits no Selectable line.
func TestCardSelectableIsWritten(t *testing.T) {
	lines, _, _ := Emit("*inputs.Card", "card", "card", map[string]interface{}{"Selectable": true})
	if !strings.Contains(strings.Join(lines, "\n"), "card.Selectable = true") {
		t.Fatalf("Emit lacks the Selectable line:\n%s", lines)
	}
	lines, _, _ = Emit("*inputs.Card", "card", "card", map[string]interface{}{})
	if strings.Contains(strings.Join(lines, "\n"), "Selectable") {
		t.Errorf("a Card without the prop emitted a Selectable line:\n%s", lines)
	}
}

// TestApplyPropsSetsCardSelectable: the canvas re-applies props through
// ApplyProps, so the card's option flag must reach the live widget there.
func TestApplyPropsSetsCardSelectable(t *testing.T) {
	w := inputs.NewCard("card")
	ApplyProps(w, map[string]interface{}{"Selectable": true})
	if !w.Selectable {
		t.Error("Selectable = false after ApplyProps, want true")
	}
}

// TestLabelSelectableUnchanged: the Label's Selectable still rides
// SetSelectable (read-only text selection), independent of the Card field.
func TestLabelSelectableUnchanged(t *testing.T) {
	call := parseCtorCall(t, `inputs.NewLabel("l", "Hi")`)
	_, props, drops, err := ParseWithDrops("*inputs.Label", call, []SetterCall{setterCall(t, "SetSelectable", "false", false)})
	if err != nil {
		t.Fatalf("ParseWithDrops: %v", err)
	}
	if len(drops) != 0 {
		t.Fatalf("drops = %+v, want none", drops)
	}
	if props["Selectable"] != false {
		t.Fatalf("Selectable = %#v, want false", props["Selectable"])
	}
	lines, _, _ := Emit("*inputs.Label", "l", "l", props)
	if !strings.Contains(strings.Join(lines, "\n"), "l.SetSelectable(false)") {
		t.Fatalf("Emit lost the SetSelectable line:\n%s", lines)
	}
}
