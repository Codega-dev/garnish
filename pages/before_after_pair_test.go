package pages

import (
	"testing"

	"example.com/garnish/app/fixset"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// The declared pair shape: children in order, the step-3 visibility,
// and honest EmptyState children in the before and after containers.
func TestBeforeAfterPairDeclared(t *testing.T) {
	p := NewBeforeAfterPair("p")
	want := []string{"p-note", "p-before-label", "p-before", "p-after-label", "p-after", "p-after-note", "p-drops-note"}
	if got := len(p.Children()); got != len(want) {
		t.Fatalf("pair declared %d children, want %d", got, len(want))
	}
	for i, id := range want {
		if p.Children()[i].ID() != id {
			t.Errorf("child %d = %q, want %q", i, p.Children()[i].ID(), id)
		}
	}
	if p.Note() == nil || p.Note().IsVisible() {
		t.Error("the no-component note should start hidden")
	}
	if p.BeforeLabel() == nil || !p.BeforeLabel().IsVisible() {
		t.Error("the before label should start visible")
	}
	if p.Before() == nil || !p.Before().IsVisible() {
		t.Error("the before container should start visible")
	}
	if p.AfterLabel() == nil || p.AfterLabel().IsVisible() {
		t.Error("the after label should start hidden")
	}
	if p.After() == nil || p.After().IsVisible() {
		t.Error("the after container should start hidden")
	}
	if p.AfterNote() == nil || p.AfterNote().IsVisible() {
		t.Error("the no-fix note should start hidden")
	}
	if p.DropsNote() == nil || p.DropsNote().IsVisible() {
		t.Error("the drops note should start hidden")
	}
	for _, side := range []*inputs.Container{p.Before(), p.After()} {
		if side == nil {
			t.Fatal("a side container is missing")
		}
		if got := len(side.Children()); got != 1 {
			t.Fatalf("side %s holds %d children, want the declared EmptyState", side.ID(), got)
		}
		if _, ok := side.Children()[0].(*inputs.EmptyState); !ok {
			t.Errorf("side %s child %s is %T, want *inputs.EmptyState", side.ID(), side.Children()[0].ID(), side.Children()[0])
		}
	}
}

// A staged row maps onto the declared parts: which are visible, and the
// side containers hold exactly the staged widget, not the EmptyState.
func TestBeforeAfterPairDeclaredStages(t *testing.T) {
	id := "bp-1"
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
		fixCache.Unlock()
	})

	stage := func(row map[string]any) *BeforeAfterPair {
		host := pairHost("pp")
		host.SetContent(stageBeforeAfter(host.ID(), "row", row))
		pair := core.FindByID(host, "pp-pair")
		if pair == nil {
			t.Fatalf("no pair card for row %v", row)
		}
		return pair.(*BeforeAfterPair)
	}
	assertVisibility := func(p *BeforeAfterPair, note, beforeLabel, before, afterLabel, after, afterNote, dropsNote bool) {
		if got := p.Note().IsVisible(); got != note {
			t.Errorf("note visible = %v, want %v", got, note)
		}
		if got := p.BeforeLabel().IsVisible(); got != beforeLabel {
			t.Errorf("before label visible = %v, want %v", got, beforeLabel)
		}
		if got := p.Before().IsVisible(); got != before {
			t.Errorf("before visible = %v, want %v", got, before)
		}
		if got := p.AfterLabel().IsVisible(); got != afterLabel {
			t.Errorf("after label visible = %v, want %v", got, afterLabel)
		}
		if got := p.After().IsVisible(); got != after {
			t.Errorf("after visible = %v, want %v", got, after)
		}
		if got := p.AfterNote().IsVisible(); got != afterNote {
			t.Errorf("after note visible = %v, want %v", got, afterNote)
		}
		if got := p.DropsNote().IsVisible(); got != dropsNote {
			t.Errorf("drops note visible = %v, want %v", got, dropsNote)
		}
	}

	noComponent := stage(map[string]any{"id": "n1"})
	assertVisibility(noComponent, true, false, false, false, false, false, false)

	noFix := stage(map[string]any{"id": "n2", "component": "CreateTicket"})
	assertVisibility(noFix, false, true, true, false, false, true, false)
	if got := len(noFix.Before().Children()); got != 1 {
		t.Errorf("before side holds %d children, want 1", got)
	} else if _, ok := noFix.Before().Children()[0].(*inputs.EmptyState); ok {
		t.Error("before side still holds the declared EmptyState")
	}

	fix := stage(map[string]any{"id": id, "component": "CreateTicket"})
	assertVisibility(fix, false, true, true, true, true, false, false)
	if got := len(fix.Before().Children()); got != 1 {
		t.Errorf("before side holds %d children, want 1", got)
	}
	if got := len(fix.After().Children()); got != 1 {
		t.Errorf("after side holds %d children, want 1", got)
	}
}
