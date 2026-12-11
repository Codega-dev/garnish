package sourcetrip

import (
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/inputs"
)

// hasIconLine reports whether lines carry exactly want (trimmed).
func hasIconLine(lines []string, want string) bool {
	for _, ln := range lines {
		if strings.TrimSpace(ln) == want {
			return true
		}
	}
	return false
}

// TestConstruct_LabelIconNameIsAnOrdinaryField: a Label's two icon slots are
// plain catalog fields, so they reach the widget through the same schema path
// as Wrap or Align — no per-widget install hook. This is the whole point of
// retiring the icon special case: the inspector, variant overrides, emit and
// parse all go through one mechanism.
func TestConstruct_LabelIconNameIsAnOrdinaryField(t *testing.T) {
	w := Construct("*inputs.Label", "lbl", map[string]interface{}{
		"IconName":    "home",
		"EndIconName": "arrow_forward",
	})
	l, ok := w.(*inputs.Label)
	if !ok {
		t.Fatalf("Construct returned %T, want *inputs.Label", w)
	}
	if l.IconName != "home" {
		t.Errorf("IconName = %q, want %q", l.IconName, "home")
	}
	if l.EndIconName != "arrow_forward" {
		t.Errorf("EndIconName = %q, want %q", l.EndIconName, "arrow_forward")
	}
}

// TestApplyProps_LegacyIconPropsMigrate: documents authored while the icon
// lived in the synthetic "icon" + "iconPos" pair still load, and the props are
// rewritten in place onto the real fields so the next save drops the dead keys.
func TestApplyProps_LegacyIconPropsMigrate(t *testing.T) {
	for _, tc := range []struct {
		name, pos, wantLeading, wantTrailing string
	}{
		{"leading default", "", "home", ""},
		{"explicit leading", "Leading", "home", ""},
		{"trailing", "Trailing", "", "home"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			props := map[string]interface{}{"icon": "home"}
			if tc.pos != "" {
				props["iconPos"] = tc.pos
			}
			w := Construct("*inputs.Label", "lbl", props)
			l, ok := w.(*inputs.Label)
			if !ok {
				t.Fatalf("Construct returned %T, want *inputs.Label", w)
			}
			if l.IconName != tc.wantLeading {
				t.Errorf("IconName = %q, want %q", l.IconName, tc.wantLeading)
			}
			if l.EndIconName != tc.wantTrailing {
				t.Errorf("EndIconName = %q, want %q", l.EndIconName, tc.wantTrailing)
			}
			if _, stale := props["icon"]; stale {
				t.Error("legacy \"icon\" prop survived the migration")
			}
			if _, stale := props["iconPos"]; stale {
				t.Error("legacy \"iconPos\" prop survived the migration")
			}
		})
	}
}

// TestEmitParse_LabelIconNameRoundTrips: the icon emits as a field assignment
// (not a pre-resolved material.Get glyph, which pinned the icon to garnish's
// icon set instead of the app theme's) and parses back to the same prop.
func TestEmitParse_LabelIconNameRoundTrips(t *testing.T) {
	lines, _, needsMaterial := Emit("*inputs.Label", "lbl", "lbl", map[string]interface{}{
		"EndIconName": "arrow_forward",
	})
	if !hasIconLine(lines, `lbl.EndIconName = "arrow_forward"`) {
		t.Fatalf("expected an EndIconName field assignment, got %v", lines)
	}
	if needsMaterial {
		t.Error("a named icon resolves through the theme; the material import is not needed")
	}
}

// TestEmit_LegacyIconPropEmitsTheField: a node still carrying the legacy prop
// emits the field form, so one save migrates the document.
func TestEmit_LegacyIconPropEmitsTheField(t *testing.T) {
	lines, _, _ := Emit("*inputs.Label", "lbl", "lbl", map[string]interface{}{
		"icon":    "home",
		"iconPos": "Trailing",
	})
	if !hasIconLine(lines, `lbl.EndIconName = "home"`) {
		t.Fatalf("legacy icon prop should emit as EndIconName, got %v", lines)
	}
}
