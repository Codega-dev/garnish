package main

import "testing"

// emptyStatesPage carries the new empty-state fields on each of the five
// widgets that gained them (NotificationList, Discussion, Timeline, Kanban
// and Chart): EmptyTitle, EmptyHint and EmptyAction on every one. Every
// field is schema-modelled, so --explain lists no drop and the page re-emits
// byte-identically.
const emptyStatesPage = `package pages

import (
	"github.com/ricochet2200/glimmer/charts"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

func (emptyStates *EmptyStates) Build() {
	emptyStates.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	nl := inputs.NewNotificationList("nl")
	nl.EmptyTitle = "No notifications yet"
	nl.EmptyHint = "You are all caught up."
	nl.EmptyAction = "Refresh"
	emptyStates.AddChild(nl)
	d := inputs.NewDiscussion("d")
	d.EmptyTitle = "No comments yet"
	d.EmptyHint = "Start the thread below."
	d.EmptyAction = "Add note"
	emptyStates.AddChild(d)
	tl := inputs.NewTimeline("tl")
	tl.EmptyTitle = "No events yet"
	tl.EmptyHint = "Events show up here."
	tl.EmptyAction = "Reload"
	emptyStates.AddChild(tl)
	kb := inputs.NewKanban("kb")
	kb.EmptyTitle = "No cards yet"
	kb.EmptyHint = "Cards you add show up here."
	kb.EmptyAction = "Add card"
	emptyStates.AddChild(kb)
	ch := charts.NewChart("ch")
	ch.EmptyTitle = "No data yet"
	ch.EmptyHint = "Data you query shows up here."
	ch.EmptyAction = "Run query"
	emptyStates.AddChild(ch)
}
`

// TestEmptyStatesRoundTrip pins the regenerated schema: the EmptyTitle,
// EmptyHint and EmptyAction fields on each of the five widgets parse with no
// drops and re-emit byte-identically, and a designer save loses nothing.
func TestEmptyStatesRoundTrip(t *testing.T) {
	glimmerDir = glimmerModuleDir(t)
	dir := pagesDir(t)
	reg := newRegistry()
	path := writeFixture(t, dir, "empty_states.glimmer.go", emptyStatesPage)

	if err := check(path, reg, false, true); err != nil {
		t.Fatalf("not byte-identical to its re-emission: %v", err)
	}
	if problems, skipped := gateCheck(path, reg); skipped != "" {
		t.Fatalf("goread refuses the fixture: %s", skipped)
	} else {
		for _, p := range problems {
			t.Errorf("a designer save loses content: %s", p)
		}
	}
}
