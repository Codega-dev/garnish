package goread

import (
	"os"
	"path/filepath"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/gowrite"
)

// mixedRailRoundTrip reads src as a .glimmer.go and saves it back with
// gowrite.Build, the designer's no-op save, and fails unless the bytes are
// unchanged.
func mixedRailRoundTrip(t *testing.T, src string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "rt.glimmer.go")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	reg := catalog.New()
	doc, err := Parse(path, reg)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	out, err := gowrite.Build(path, doc, reg, "main")
	if err != nil {
		t.Fatalf("gowrite.Build: %v", err)
	}
	if string(out) != src {
		t.Errorf("a no-op save changed the rail.\ngot:\n%s\nwant:\n%s", out, src)
	}
}

// A plain action entry ahead of a menu action owns no child: the menu's
// Container belongs to the menu slot, so the save writes AddActionTab and
// then AddMenuAction, each with its icon, exactly as read.
func TestRoundTrip_PlainActionBeforeMenuAction(t *testing.T) {
	mixedRailRoundTrip(t, `package main

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

type Rt struct {
	*core.BaseWidget
}

// Build lays out this widget's initial child tree.
func (rt *Rt) Build() {
	tv := inputs.NewTabView("tv")
	home := core.NewBaseWidget("home")
	tv.AddTab("Home", home)
	tv.AddSpacer()
	tv.AddActionTab("Voice", nil)
	tv.SetTabIconByName(2, "mic")
	tv.AddMenuAction("", nil)
	tv.SetTabIconByName(3, "menu")
	rt.AddChild(tv)
}
`)
}

// The reverse order: the menu action comes first and takes its Container,
// the plain action after it writes the plain form.
func TestRoundTrip_MenuActionBeforePlainAction(t *testing.T) {
	mixedRailRoundTrip(t, `package main

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

type Rt struct {
	*core.BaseWidget
}

// Build lays out this widget's initial child tree.
func (rt *Rt) Build() {
	tv := inputs.NewTabView("tv")
	home := core.NewBaseWidget("home")
	tv.AddTab("Home", home)
	tv.AddSpacer()
	tv.AddMenuAction("", nil)
	tv.SetTabIconByName(2, "menu")
	tv.AddActionTab("Voice", nil)
	tv.SetTabIconByName(3, "mic")
	rt.AddChild(tv)
}
`)
}

// A menu action with items after a plain action keeps its items.
func TestRoundTrip_PlainActionBeforeMenuActionWithItems(t *testing.T) {
	mixedRailRoundTrip(t, `package main

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/menus"
)

type Rt struct {
	*core.BaseWidget
}

// Build lays out this widget's initial child tree.
func (rt *Rt) Build() {
	tv := inputs.NewTabView("tv")
	home := core.NewBaseWidget("home")
	tv.AddTab("Home", home)
	tv.AddSpacer()
	tv.AddActionTab("Voice", nil)
	tv.SetTabIconByName(2, "mic")
	tv.AddMenuAction("Settings", []menus.MenuItem{
		{Label: "Profile", OnClick: openProfile},
		{Label: "Preferences"},
	})
	tv.SetTabIconByName(3, "menu")
	rt.AddChild(tv)
}

func openProfile() {}
`)
}
