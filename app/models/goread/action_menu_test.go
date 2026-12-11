package goread

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
)

// menuActionGo: a TabView whose trailing rail entry is an action with
// a three-item menu. The goread + gowrite passes should preserve the
// shape: action rail entry, menu Container child, three Button children
// each carrying the right Label.
const menuActionGo = `package main

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/menus"
)

func (rt *Rt) Build() {
	rt.SetLayout(layout.NewVerticalLayout(0))
	tv := inputs.NewTabView("tv")
	rt.AddChild(tv)
	home := core.NewBaseWidget("home")
	tv.AddTab("Home", home)
	tv.AddMenuAction("Settings", []menus.MenuItem{
		{Label: "Profile", OnClick: openProfile},
		{Label: "Preferences"},
		{Label: "Sign out", OnClick: signOut},
	})
}

func openProfile() {}
func signOut()     {}
`

func TestParseSource_MenuAction_ReadsSynthChildrenAsButtons(t *testing.T) {
	doc, err := ParseSource("rt.glimmer.go", []byte(menuActionGo), catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	if len(doc.Root.Children) == 0 {
		t.Fatalf("expected one child on root, got 0")
	}
	tv := doc.Root.Children[0]
	if tv.Type != "TabView" {
		t.Fatalf("expected TabView, got %s", tv.Type)
	}
	// The action's menu Container is the second child (the first is the
	// destination tab's content).
	if len(tv.Children) != 2 {
		t.Fatalf("tv.Children: want 2 (tab content + menu container), got %d", len(tv.Children))
	}
	menu := tv.Children[1]
	if menu.Type != "Container" {
		t.Errorf("menu container type: want Container, got %s", menu.Type)
	}
	if len(menu.Children) != 3 {
		t.Fatalf("menu items: want 3, got %d", len(menu.Children))
	}
	wantLabels := []string{"Profile", "Preferences", "Sign out"}
	wantOnClicks := []string{"openProfile", "", "signOut"}
	for i, btn := range menu.Children {
		if btn.Type != "Button" {
			t.Errorf("menu.Children[%d].Type: want Button, got %s", i, btn.Type)
			continue
		}
		gotLabel, _ := btn.Props["text"].(string)
		if gotLabel != wantLabels[i] {
			t.Errorf("menu.Children[%d].text: want %q, got %q", i, wantLabels[i], gotLabel)
		}
		gotOnClick, _ := btn.Props["onClick"].(string)
		if gotOnClick != wantOnClicks[i] {
			t.Errorf("menu.Children[%d].onClick: want %q, got %q", i, wantOnClicks[i], gotOnClick)
		}
	}
	// Rail must be a [tab, action] sparse rail.
	kinds, _ := tv.Props["tabKinds"].([]interface{})
	if len(kinds) != 2 || kinds[0] != "tab" || kinds[1] != "action" {
		t.Errorf("tabKinds: got %v, want [tab action]", kinds)
	}
}

func TestParseSource_MenuAction_RoundtripsViaGowrite(t *testing.T) {
	doc, err := ParseSource("rt.glimmer.go", []byte(menuActionGo), catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	got := string(writeViaCatalog(t, doc))
	if !strings.Contains(got, `tv.AddMenuAction("Settings"`) {
		t.Errorf("emitted source missing AddMenuAction call:\n%s", got)
	}
	for _, label := range []string{`"Profile"`, `"Preferences"`, `"Sign out"`} {
		if !strings.Contains(got, label) {
			t.Errorf("emitted source missing menu item label %s", label)
		}
	}
	for _, handler := range []string{"OnClick: openProfile", "OnClick: signOut"} {
		if !strings.Contains(got, handler) {
			t.Errorf("emitted source missing %s", handler)
		}
	}
	// The menu Container and its Buttons must NOT be emitted as standalone
	// var declarations — they live inside the AddMenuAction items literal.
	for _, forbidden := range []string{
		`tv_action_menu_Settings :=`,
		`inputs.NewContainer("tv_action_menu_Settings"`,
	} {
		if strings.Contains(got, forbidden) {
			t.Errorf("emitted source unexpectedly contains %q (menu Container should stay inline):\n%s",
				forbidden, got)
		}
	}
}
