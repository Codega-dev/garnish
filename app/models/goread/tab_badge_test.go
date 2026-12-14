package goread

import (
	"reflect"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/nodeops"
)

const tabBadgesGo = `package main

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/layout"
)

func (rt *Rt) Build() {
	rt.SetLayout(layout.NewVerticalLayout(0))
	tv := inputs.NewTabView("tv")
	rt.AddChild(tv)
	home := core.NewBaseWidget("home")
	settings := core.NewBaseWidget("settings")
	tv.AddTab("Home", home)
	tv.SetTabBadgeCount(0, 12)
	tv.AddTab("Settings", settings)
	tv.SetTabBadgeCount(1, 3)
}
`

// TestGoread_TabBadgeCounts: SetTabBadgeCount lines read back into the
// same tabBadges prop the designer authored.
func TestGoread_TabBadgeCounts(t *testing.T) {
	doc, err := ParseSource("rt.glimmer.go", []byte(tabBadgesGo), catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	if len(doc.Root.Children) == 0 {
		t.Fatal("expected a TabView child on root")
	}
	tv := doc.Root.Children[0]
	if tv.Type != "TabView" {
		t.Fatalf("expected TabView, got %s", tv.Type)
	}
	if got, want := nodeops.GetTabBadges(&tv), []int{12, 3}; !reflect.DeepEqual(got, want) {
		t.Errorf("tabBadges = %v, want %v (props=%v)", got, want, tv.Props)
	}
}

const stepperCompletedGo = `package main

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/layout"
)

func (rt *Rt) Build() {
	rt.SetLayout(layout.NewVerticalLayout(0))
	st := inputs.NewStepper("st")
	rt.AddChild(st)
	s0 := core.NewBaseWidget("s0")
	st.AddStep("Account", s0)
	st.SetCompletedThrough(2)
}
`

// TestGoread_StepperCompletedThrough: SetCompletedThrough(n) reads back
// into Props["CompletedThrough"].
func TestGoread_StepperCompletedThrough(t *testing.T) {
	doc, err := ParseSource("rt.glimmer.go", []byte(stepperCompletedGo), catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	if len(doc.Root.Children) == 0 {
		t.Fatal("expected a Stepper child on root")
	}
	st := doc.Root.Children[0]
	if st.Type != "Stepper" {
		t.Fatalf("expected Stepper, got %s", st.Type)
	}
	if got := st.Props["CompletedThrough"]; got != 2 {
		t.Errorf("CompletedThrough = %v (%T), want int 2 (props=%v)", got, got, st.Props)
	}
}
