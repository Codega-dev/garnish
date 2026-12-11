package goread

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
)

// tabPropsGo exercises the TabView scalar props the inspector edits: the
// strip/rail sizing, the rail-shape flags, and the add-button toggle. They
// must survive a designer save (parse→emit) like any other field.
const tabPropsGo = `package main

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

func (rt *Rt) Build() {
	rt.SetLayout(layout.NewVerticalLayout(0))
	tv := inputs.NewTabView("tv")
	tv.StripHeight = 48
	tv.Closable = true
	tv.ShowAddButton = true
	rt.AddChild(tv)
	home := core.NewBaseWidget("home")
	tv.AddTab("Home", home)
}
`

func TestParseSource_TabViewProps_Roundtrip(t *testing.T) {
	doc, err := ParseSource("rt.glimmer.go", []byte(tabPropsGo), catalog.New())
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
	if got := tv.Props["StripHeight"]; got != 48 {
		t.Errorf("StripHeight = %v (%T), want 48", got, got)
	}
	if got := tv.Props["Closable"]; got != true {
		t.Errorf("Closable = %v, want true", got)
	}
	if got := tv.Props["ShowAddButton"]; got != true {
		t.Errorf("ShowAddButton = %v, want true", got)
	}
	got := string(writeViaCatalog(t, doc))
	for _, want := range []string{
		`tv.StripHeight = 48`,
		`tv.Closable = true`,
		`tv.ShowAddButton = true`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("emit should preserve %q, got:\n%s", want, got)
		}
	}
}
