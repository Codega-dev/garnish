package goread

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
)

// orphanBadgeSource is the plan's ibadge recipe: a Badge constructed in
// Build() and named by a carried SetTabBadge call, but never added to the
// tree. It compiles, it renders, and a designer save would delete the badge's
// constructor and setter lines while keeping the call that names it — a file
// that no longer compiles. goread refuses it instead.
const orphanBadgeSource = `package probe

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

func (probe *Probe) Build() {
	probe.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	tv := inputs.NewTabView("tv")
	t1 := inputs.NewContainer("t1")
	tv.AddTab("Inbox", t1)
	ibadge := inputs.NewBadge("ibadge")
	ibadge.SetCount(3)
	tv.SetTabBadge(0, ibadge)
	probe.AddChild(tv)
}
`

// TestOrphanLocalIsRefused pins the loud refusal: the error names the local,
// its line, and why the file cannot be saved.
func TestOrphanLocalIsRefused(t *testing.T) {
	_, err := ParseSource("probe.glimmer.go", []byte(orphanBadgeSource), catalog.New())
	if err == nil {
		t.Fatal("a Build() local never added to the tree must be refused, got nil error")
	}
	msg := err.Error()
	if !strings.Contains(msg, `"ibadge"`) {
		t.Errorf("the error must name the orphaned local, got: %v", err)
	}
	if !strings.Contains(msg, "never added to the tree") {
		t.Errorf("the error must say the widget was never added to the tree, got: %v", err)
	}
	// The badge's constructor is line 14 of the source above.
	if !strings.Contains(msg, "probe.glimmer.go:14:") {
		t.Errorf("the error must point at the badge's line, got: %v", err)
	}
}

// TestWidgetAttachedByAddTabIsNotAnOrphan pins the other side: the same tab
// view without the badge parses, because every constructed local is attached.
func TestWidgetAttachedByAddTabIsNotAnOrphan(t *testing.T) {
	src := `package probe

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

func (probe *Probe) Build() {
	probe.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	tv := inputs.NewTabView("tv")
	t1 := inputs.NewContainer("t1")
	tv.AddTab("Inbox", t1)
	probe.AddChild(tv)
}
`
	doc, err := ParseSource("probe.glimmer.go", []byte(src), catalog.New())
	if err != nil {
		t.Fatalf("a fully attached tree must parse, got: %v", err)
	}
	if len(doc.Root.Children) != 1 {
		t.Fatalf("expected 1 child, got %+v", doc.Root)
	}
}

// TestLocalAddedToTheTreeAndNamedInAWireClosureIsNotAnOrphan pins that wire
// references don't matter either way: a local added to the tree and also
// named by a Subscribe closure parses (the closure is wiring, not an edge,
// and the edge is what keeps the local).
func TestLocalAddedToTheTreeAndNamedInAWireClosureIsNotAnOrphan(t *testing.T) {
	src := `package probe

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

func (probe *Probe) Build() {
	probe.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	btn := inputs.NewButton("b", "B")
	probe.AddChild(btn)
	btn.SubscribeClicked(func() { btn.SetText("x") })
}
`
	doc, err := ParseSource("probe.glimmer.go", []byte(src), catalog.New())
	if err != nil {
		t.Fatalf("an attached local named in a wire closure must parse, got: %v", err)
	}
	if len(doc.Root.Children) != 1 {
		t.Fatalf("expected 1 child, got %+v", doc.Root)
	}
	if len(doc.Wires) != 1 {
		t.Fatalf("expected the subscribe to decode as a wire, got %+v", doc.Wires)
	}
}
