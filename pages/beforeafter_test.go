package pages

import (
	"os"
	"path/filepath"
	"testing"

	"example.com/garnish/app/fixset"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

func pairHost(id string) *inputs.Container {
	host := inputs.NewContainer(id)
	host.SetLayout(layout.NewVerticalLayout(0))
	return host
}

// The pair stages both sides from a row with a linked fix: the before
// side off disk, the after side off the fix overlay. The overlay here is
// a complete replacement file declaring the real type, so the parse gate
// sees exactly what a producer's fix would carry.
func TestStageBeforeAfter_StagesPair(t *testing.T) {
	id := "pair-b-1"
	fixCache.Lock()
	fixCache.fixes[id] = fixset.Fix{BugID: id, Component: "CreateTicket", Files: []fixset.File{{
		Path: "garnish/cards/create_ticket.glimmer.go",
		Content: "package widgets\n" +
			"import (\"github.com/ricochet2200/glimmer/inputs\"\n" +
			"\"github.com/ricochet2200/glimmer/layout\")\n" +
			"func (createTicket *CreateTicket) Build() {\n" +
			"createTicket.SetLayout(layout.NewVerticalLayout(8))\n" +
			"M := inputs.NewLabel(\"after-marker\")\n" +
			"createTicket.AddChild(M)\n" +
			"}\n",
	}}}
	fixCache.Unlock()
	t.Cleanup(func() {
		fixCache.Lock()
		delete(fixCache.fixes, id)
		delete(fixCache.requested, id)
		fixCache.Unlock()
	})

	host := pairHost("pair")
	row := map[string]any{"id": id, "component": "CreateTicket", "title": "T"}
	host.SetContent(stageBeforeAfter(host.ID(), id, row))

	pair := core.FindByID(host, "pair-pair")
	if pair == nil {
		t.Fatal("pair card missing")
	}
	if got := len(core.VisibleChildren(pair.Children())); got < 4 {
		t.Fatalf("pair staged %d visible children, want before label + widget and after label + widget",
			got)
	}
	if core.FindByID(host, "after/after-marker") == nil {
		t.Error("after side shows no staged overlay content")
	}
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

// sends back, an already-requested or already-sent-back ticket does not,
// and neither does an empty id.
func TestShouldRequestChanges_GatesOnStateAndRepeat(t *testing.T) {
	row := map[string]any{"id": "d-1", "state": map[string]any{"name": "fix_proposed"}}
	if !shouldRequestChanges(row, "d-1") {
		t.Error("fresh fix_proposed ticket should send back")
	}
	fixCache.Lock()
	fixCache.requested["d-1"] = true
	fixCache.Unlock()
	t.Cleanup(func() {
		fixCache.Lock()
		delete(fixCache.requested, "d-1")
		fixCache.Unlock()
	})
	if shouldRequestChanges(row, "d-1") {
		t.Error("already-requested ticket should not send back again")
	}
	sent := map[string]any{"id": "d-2", "state": map[string]any{"name": "changes_requested"}}
	if shouldRequestChanges(sent, "d-2") {
		t.Error("ticket already in changes_requested should not send back")
	}
	if shouldRequestChanges(row, "") {
		t.Error("empty ticket id should not send back")
	}
}
