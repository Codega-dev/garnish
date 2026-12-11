package cards

import (
	"testing"

	"example.com/garnish/app/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// A resolvable component whose constructor fails stages a note naming
// the widget, not a half-built tree and not a panic escaping the panel.
func TestStageLive_ConstructFailureNotes(t *testing.T) {
	oldConstruct := constructLiveWidget
	constructLiveWidget = func(*catalog.Registry, string, string) (core.Widget, bool) {
		return nil, false
	}
	t.Cleanup(func() { constructLiveWidget = oldConstruct })

	host := inputs.NewContainer("preview")
	bound := &boundLive{scope: "scope", host: host, column: "component"}
	v := &GlimmerView{}
	v.stageLive(bound, map[string]any{"component": "glimmer/inputs/button"})
	note, _ := core.FindByID(host, "preview-note").(*inputs.Label)
	if note == nil || !note.Base().IsVisible() {
		t.Fatal("failed construction shows no note")
	}
	if core.FindByID(host, "preview-live") != nil {
		t.Error("failed construction left a widget in the host")
	}
}
