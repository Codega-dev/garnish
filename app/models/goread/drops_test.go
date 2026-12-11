package goread

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/sourcetrip"
)

// TestParseSourceWithDrops_ReportsSkippedStatements pins the --explain
// contract: an unknown field assign, a bare-ident Subscribe with no wire
// model, and a closure wire into a ButtonGroup member alias (not a
// materialised node) each report exactly one drop with its reason — while
// the document itself parses exactly as the silent Parse produces.
func TestParseSourceWithDrops_ReportsSkippedStatements(t *testing.T) {
	src := []byte(`package main

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

func (p *P) Build() {
	p.SetLayout(layout.NewVerticalLayout(0))
	back := inputs.NewButton("back", "Back")
	back.Bogus = true
	p.AddChild(back)
	tree := inputs.NewTree("tree")
	tree.SubscribeRowClicked(onPick)
	p.AddChild(tree)
	bg := inputs.NewButtonGroup("bg", []string{"A"})
	m0 := bg.AddButton("m0", "A")
	bg.SubscribeClicked(func() { m0.SetText("x") })
	p.AddChild(bg)
}
`)
	doc, drops, err := ParseSourceWithDrops("p.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSourceWithDrops: %v", err)
	}
	if doc == nil || len(doc.Root.Children) != 3 {
		t.Fatalf("expected 3 children, got %+v", doc)
	}
	want := []sourcetrip.DropReason{
		sourcetrip.DropUnknownField,
		sourcetrip.DropUnmodelledWire,
		sourcetrip.DropUnresolvedWire,
	}
	if len(drops) != len(want) {
		t.Fatalf("drops = %+v, want %d drops %v", drops, len(want), want)
	}
	for i := range want {
		if drops[i].Reason != want[i] {
			t.Errorf("drop %d = %+v, want reason %q", i, drops[i], want[i])
		}
		if drops[i].Pos.Line <= 0 {
			t.Errorf("drop %d carries no source line: %+v", i, drops[i])
		}
		if drops[i].Stmt == "" {
			t.Errorf("drop %d carries no statement shape: %+v", i, drops[i])
		}
	}
}

// TestAfterBuildCallIsNotADrop: a zero-argument call the
// root makes on itself after its first child (`p.wire()`) is modelled as a
// trailing call, not a report drop — it is carried, resolved through the
// tree, and --explain and the drop budget stay quiet about it.
func TestAfterBuildCallIsNotADrop(t *testing.T) {
	src := []byte(`package main

import (
	"github.com/ricochet2200/glimmer/inputs"
)

func (p *P) Build() {
	back := inputs.NewButton("back", "Back")
	p.AddChild(back)
	p.wire()
}
`)
	doc, drops, err := ParseSourceWithDrops("p.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSourceWithDrops: %v", err)
	}
	if len(drops) != 0 {
		t.Fatalf("after-build call reported as a drop: %+v", drops)
	}
	trail, _ := doc.Root.Props[sourcetrip.TrailingCallsKey].([]interface{})
	if len(trail) != 1 || trail[0] != "wire()" {
		t.Errorf("trailing calls = %v, want the wire() call modelled", trail)
	}
}

// TestAfterBuildCallWithArgumentsStaysADrop: the
// after-build exemption is for a call that carries no state of its own; the
// same call with an argument is a report drop exactly as before (it is still
// carried, so a save keeps it).
func TestAfterBuildCallWithArgumentsStaysADrop(t *testing.T) {
	src := []byte(`package main

import (
	"github.com/ricochet2200/glimmer/inputs"
)

func (p *P) Build() {
	back := inputs.NewButton("back", "Back")
	p.AddChild(back)
	p.setup(3)
}
`)
	_, drops, err := ParseSourceWithDrops("p.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSourceWithDrops: %v", err)
	}
	if len(drops) != 1 {
		t.Fatalf("drops = %+v, want one for the argument-carrying call", drops)
	}
	if drops[0].Reason != sourcetrip.DropUnknownCall {
		t.Errorf("drop reason = %q, want %q", drops[0].Reason, sourcetrip.DropUnknownCall)
	}
}

// TestReceiverCallBeforeChildrenStaysADrop: the
// exemption is after the first AddChild; the same call before any child is a
// report drop as before (carried as an opaque call, not trailing).
func TestReceiverCallBeforeChildrenStaysADrop(t *testing.T) {
	src := []byte(`package main

import (
	"github.com/ricochet2200/glimmer/inputs"
)

func (p *P) Build() {
	p.wire()
	back := inputs.NewButton("back", "Back")
	p.AddChild(back)
}
`)
	doc, drops, err := ParseSourceWithDrops("p.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSourceWithDrops: %v", err)
	}
	if len(drops) != 1 {
		t.Fatalf("drops = %+v, want one for the before-children call", drops)
	}
	if drops[0].Reason != sourcetrip.DropUnknownCall {
		t.Errorf("drop reason = %q, want %q", drops[0].Reason, sourcetrip.DropUnknownCall)
	}
	opaque, _ := doc.Root.Props["opaqueCalls"].([]interface{})
	if len(opaque) != 1 || !strings.Contains(opaque[0].(string), "wire()") {
		t.Errorf("opaque calls = %v, want the wire() call carried", opaque)
	}
}

// TestParseSourceWithDrops_CleanFileDropsNothing: a canonical file reports
// no drops — the steady state --explain must stay quiet about.
func TestParseSourceWithDrops_CleanFileDropsNothing(t *testing.T) {
	src := []byte(`package main

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

func (p *P) Build() {
	p.SetLayout(layout.NewVerticalLayout(0))
	back := inputs.NewButton("back", "Back")
	p.AddChild(back)
}
`)
	_, drops, err := ParseSourceWithDrops("p.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSourceWithDrops: %v", err)
	}
	if len(drops) != 0 {
		t.Fatalf("clean file reported drops: %+v", drops)
	}
}
