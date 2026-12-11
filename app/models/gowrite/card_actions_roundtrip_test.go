package gowrite

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/goread"
)

// cardActionsGo is a page with two cards: one whose children were
// declared as the actions row (SetActions) and one whose children are
// plain body content (AddChild). The writer must keep them apart —
// only actions-row children ride SetActions.
const cardActionsGo = `package pages

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (rt *Rt) Build() {
	rt.SetLayout(layout.NewVerticalLayout(0))
	actions_card := inputs.NewCard("actions-card")
	ok := inputs.NewButton("ok", "OK")
	cancel := inputs.NewButton("cancel", "Cancel")
	actions_card.SetActions(ok, cancel)
	rt.AddChild(actions_card)
	content_card := inputs.NewCard("content-card")
	title := inputs.NewLabel("title", "Title")
	note := inputs.NewLabel("note", "Body text")
	content_card.AddChild(title)
	content_card.AddChild(note)
	rt.AddChild(content_card)
	mixed_card := inputs.NewCard("mixed-card")
	blurb := inputs.NewLabel("blurb", "Blurb")
	mixed_card.AddChild(blurb)
	apply := inputs.NewButton("apply", "Apply")
	mixed_card.SetActions(apply)
	rt.AddChild(mixed_card)
}
`

func TestRoundTrip_CardActionsVsContent(t *testing.T) {
	reg := catalog.New()
	doc, err := goread.ParseSource("rt.glimmer.go", []byte(cardActionsGo), reg)
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	out1, err := EmitFile(reg, doc, "pages", "Rt")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	s1 := string(out1)
	for _, want := range []string{
		`actions_card.SetActions(ok, cancel)`,
		`content_card.AddChild(title)`,
		`content_card.AddChild(note)`,
		`mixed_card.AddChild(blurb)`,
		`mixed_card.SetActions(apply)`,
	} {
		if !strings.Contains(s1, want) {
			t.Errorf("emitted source missing %q\n--- emitted ---\n%s", want, s1)
		}
	}
	if strings.Contains(s1, "content_card.SetActions") {
		t.Errorf("body content was folded into the actions row:\n%s", s1)
	}

	// The re-parse must see the same contract: SetActions children
	// marked as actions, AddChild children unmarked — so the second
	// save is a no-op.
	doc2, err := goread.ParseSource("rt.glimmer.go", out1, reg)
	if err != nil {
		t.Fatalf("re-ParseSource: %v\n--- emitted ---\n%s", err, s1)
	}
	byID := map[string]bool{}
	for _, child := range doc2.Root.Children {
		for _, grand := range child.Children {
			byID[grand.ID] = grand.Props["cardAction"] == true
		}
	}
	for id, wantAction := range map[string]bool{"ok": true, "cancel": true, "title": false, "note": false, "blurb": false, "apply": true} {
		if byID[id] != wantAction {
			t.Errorf("re-parsed child %q cardAction = %v, want %v", id, byID[id], wantAction)
		}
	}
	out2, err := EmitFile(reg, doc2, "pages", "Rt")
	if err != nil {
		t.Fatalf("second EmitFile: %v", err)
	}
	if string(out2) != s1 {
		t.Errorf("second emit differs — the round-trip is not stable:\n--- first ---\n%s\n--- second ---\n%s", s1, out2)
	}
}
