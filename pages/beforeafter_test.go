package pages

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

func pairHost(id string) *inputs.Container {
	host := inputs.NewContainer(id)
	host.SetLayout(layout.NewVerticalLayout(0))
	return host
}

// A row with no linked fix stages the before side with a note instead of
// an empty pair; a row with no component stages nothing at all.
func TestStageBeforeAfter_NoFixNoComponent(t *testing.T) {
	host := pairHost("pair-nofix")
	host.SetContent(stageBeforeAfter(host.ID(), "x", map[string]any{"id": "x-1", "component": "CreateTicket"}))
	if core.FindByID(host, "pair-nofix-pair") == nil {
		t.Fatal("pair card missing with no fix linked")
	}
	if core.FindByID(host, "pair-nofix-pair-after-note") == nil {
		t.Error("missing no-fix note in the after slot")
	}

	empty := pairHost("pair-nocomponent")
	empty.SetContent(stageBeforeAfter(empty.ID(), "y", map[string]any{"id": "y-1"}))
	if core.FindByID(empty, "pair-nocomponent-pair-note") == nil {
		t.Error("missing no-component note")
	}
}

// A label suggestion stages the same pair shape as a fix: the component
// rebuilt with the guessed label on the named widget. The fixture declares
// one unlabeled combobox; the after side must carry the suggestion.
func TestStageSuggestedLabel_StagesLabeledAfter(t *testing.T) {
	path := filepath.Join(t.TempDir(), "suggest.glimmer.go")
	if err := os.WriteFile(path, []byte("package widgets\n"+
		"import (\"github.com/ricochet2200/glimmer/inputs\"\n"+
		"\"github.com/ricochet2200/glimmer/layout\")\n"+
		"func (s *Suggest) Build() {\n"+
		"s.SetLayout(layout.NewVerticalLayout(8))\n"+
		"W := inputs.NewComboBox(\"who\", nil)\n"+
		"s.AddChild(W)\n"+
		"}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	w := stageSuggestedLabelFromFile("sug", path, "who", "Who")
	if w == nil {
		t.Fatal("suggestion staged nothing")
	}
	got, ok := core.FindByID(w, "after/who").(*inputs.ComboBox)
	if !ok {
		t.Fatal("after side lost the suggested widget")
	}
	if got.Label() != "Who" {
		t.Errorf("after label = %q, want the suggestion", got.Label())
	}
	if core.FindByID(w, "who") != nil {
		t.Error("after side kept an unprefixed id — it would collide with the live tree")
	}
}

// Without the widget, the file, or label support, there is no after to
// stage — the caller falls back to the no-fix note.
func TestStageSuggestedLabel_NothingWithoutTarget(t *testing.T) {
	t.Parallel() // the missing file returns nil before pairRegistry is reached
	if stageSuggestedLabelFromFile("sug", filepath.Join(t.TempDir(), "absent.glimmer.go"), "who", "Who") != nil {
		t.Error("missing file staged something")
	}
	if setWidgetLabel(inputs.NewLabel("l", "x"), "Who") {
		t.Error("a plain label took a suggestion it cannot show")
	}
}

// Every unlabeled-widget kind takes a suggestion; anything else does not.
func TestSetWidgetLabel_AllKinds(t *testing.T) {
	t.Parallel() // builds local widgets only; setWidgetLabel is a pure type switch
	if !setWidgetLabel(inputs.NewComboBox("c", nil), "X") ||
		!setWidgetLabel(inputs.NewTextInput("t"), "X") ||
		!setWidgetLabel(inputs.NewNumberInput("n"), "X") ||
		!setWidgetLabel(inputs.NewColorField("f"), "X") {
		t.Error("a text-like input refused its suggestion")
	}
	sw := inputs.NewSwitchGroup("s", "Off", "On")
	if setWidgetLabel(sw, "X") {
		t.Error("a switch group took a suggestion it cannot show")
	}
	// A slider has no label surface — tick marks are not a label — so the
	// pair falls back to the note instead of staging a lie.
	if setWidgetLabel(inputs.NewSlider("sl"), "X") {
		t.Error("a slider took a suggestion it cannot show")
	}
}
