package goread

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
)

// sparseRailGo: a TabView whose rail interleaves a destination tab, a
// spacer, and an action button. The goread + gowrite passes should
// preserve the rail's structure on round-trip.
const sparseRailGo = `package main

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/layout"
)

func (rt *Rt) Build() {
	rt.SetLayout(layout.NewVerticalLayout(0))
	tv := inputs.NewTabView("tv")
	rt.AddChild(tv)
	home := core.NewBaseWidget("home")
	tv.AddTab("Home", home)
	tv.AddSpacer()
	tv.AddActionTab("Settings", openSettings)
}

func openSettings() {}
`

func TestParseSource_SparseRail_ReadsTabKindsAndActions(t *testing.T) {
	doc, err := ParseSource("rt.glimmer.go", []byte(sparseRailGo), catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	// Find the TabView node (root.Children[0]).
	if len(doc.Root.Children) == 0 {
		t.Fatalf("expected one child on root, got 0")
	}
	tv := doc.Root.Children[0]
	if tv.Type != "TabView" {
		t.Fatalf("expected TabView, got %s", tv.Type)
	}
	kinds, _ := tv.Props["tabKinds"].([]interface{})
	if len(kinds) != 3 || kinds[0] != "tab" || kinds[1] != "spacer" || kinds[2] != "action" {
		t.Errorf("tabKinds: got %v, want [tab spacer action]", kinds)
	}
	labels, _ := tv.Props["tabLabels"].([]interface{})
	if len(labels) != 3 || labels[0] != "Home" || labels[1] != "" || labels[2] != "Settings" {
		t.Errorf("tabLabels: got %v, want [Home \"\" Settings]", labels)
	}
	actions, _ := tv.Props["tabActions"].([]interface{})
	if len(actions) != 3 || actions[2] != "openSettings" {
		t.Errorf("tabActions[2]: got %v, want openSettings", actions)
	}
	if len(tv.Children) != 1 || tv.Children[0].ID != "home" {
		t.Errorf("Children: want [home], got %+v", tv.Children)
	}
}

func TestParseSource_SparseRail_RoundtripsViaGowrite(t *testing.T) {
	doc, err := ParseSource("rt.glimmer.go", []byte(sparseRailGo), catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	got := string(writeViaCatalog(t, doc))
	// gowrite must emit the same rail-order sequence.
	for _, line := range []string{
		`tv.AddTab("Home", home)`,
		`tv.AddSpacer()`,
		`tv.AddActionTab("Settings", openSettings)`,
	} {
		if !strings.Contains(got, line) {
			t.Errorf("emitted source missing line %q\n--- emitted ---\n%s", line, got)
		}
	}
	// And the order must match: AddTab before AddSpacer before AddActionTab.
	iTab := strings.Index(got, `tv.AddTab("Home", home)`)
	iSpacer := strings.Index(got, `tv.AddSpacer()`)
	iAction := strings.Index(got, `tv.AddActionTab("Settings", openSettings)`)
	if !(iTab < iSpacer && iSpacer < iAction) {
		t.Errorf("rail order wrong: AddTab@%d, AddSpacer@%d, AddActionTab@%d", iTab, iSpacer, iAction)
	}
}
