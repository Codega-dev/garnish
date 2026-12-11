package pagecheck

import (
	"strings"
	"testing"

	"example.com/garnish/conformance"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// hrow builds a horizontal layout of two buttons whose bounds are set
// directly (no layout pass), so the check reads controlled Bounds.
func hrow(aB, bB render.Rect) (*inputs.Container, *inputs.Button, *inputs.Button) {
	row := inputs.NewContainer("row")
	row.SetLayout(layout.NewHorizontalLayout(0))
	a := inputs.NewButton("a", "A")
	b := inputs.NewButton("b", "B")
	row.AddChild(a)
	row.AddChild(b)
	a.Base().SetBounds(aB)
	b.Base().SetBounds(bB)
	return row, a, b
}

// TestCheckTouchingButtons_Horizontal: edge-adjacent siblings flag; a real
// gap does not.
func TestCheckTouchingButtons_Horizontal(t *testing.T) {
	row, _, _ := hrow(
		render.Rect{X: 0, Y: 0, W: 100, H: 30},
		render.Rect{X: 100, Y: 0, W: 100, H: 30}, // gap 0: touching
	)
	fs := CheckTouchingButtons(row, "test")
	if n := countRule(fs, conformance.RuleTouchingButtons); n != 1 {
		t.Fatalf("touching siblings must flag, got %d: %v", n, fs)
	}
	if !strings.Contains(fs[0].Message, "a") || !strings.Contains(fs[0].Message, "b") {
		t.Errorf("finding must name both buttons, got %q", fs[0].Message)
	}

	row2, _, b2 := hrow(
		render.Rect{X: 0, Y: 0, W: 100, H: 30},
		render.Rect{X: 108, Y: 0, W: 100, H: 30}, // gap 8: spaced
	)
	_ = b2
	if n := countRule(CheckTouchingButtons(row2, "test"), conformance.RuleTouchingButtons); n != 0 {
		t.Errorf("spaced siblings must not flag, got %d", n)
	}
}

// TestCheckTouchingButtons_Vertical: same contract on the vertical axis.
func TestCheckTouchingButtons_Vertical(t *testing.T) {
	col, _, _ := vcol(
		render.Rect{X: 0, Y: 0, W: 100, H: 30},
		render.Rect{X: 0, Y: 30, W: 100, H: 30}, // gap 0: touching
	)
	if n := countRule(CheckTouchingButtons(col, "test"), conformance.RuleTouchingButtons); n != 1 {
		t.Fatalf("touching vertical siblings must flag, got %d", n)
	}
}

// TestCheckTouchingButtons_Negatives: a lone button, never-laid-out bounds,
// a non-button separator, and buttons already grouped never flag.
func TestCheckTouchingButtons_Negatives(t *testing.T) {
	// Lone button.
	solo := inputs.NewContainer("solo")
	solo.SetLayout(layout.NewHorizontalLayout(0))
	lonely := inputs.NewButton("lonely", "Only")
	lonely.Base().SetBounds(render.Rect{X: 0, Y: 0, W: 100, H: 30})
	solo.AddChild(lonely)
	if n := countRule(CheckTouchingButtons(solo, "test"), conformance.RuleTouchingButtons); n != 0 {
		t.Errorf("a lone button must not flag, got %d", n)
	}

	// Never laid out: zero bounds are absence of layout, not touching.
	raw := inputs.NewContainer("raw")
	raw.SetLayout(layout.NewHorizontalLayout(0))
	raw.AddChild(inputs.NewButton("r1", "R1"))
	raw.AddChild(inputs.NewButton("r2", "R2"))
	if n := countRule(CheckTouchingButtons(raw, "test"), conformance.RuleTouchingButtons); n != 0 {
		t.Errorf("unlaid-out zero bounds must not flag, got %d", n)
	}

	// A label between the buttons breaks the run.
	mixed := inputs.NewContainer("mixed")
	mixed.SetLayout(layout.NewHorizontalLayout(0))
	m1 := inputs.NewButton("m1", "M1")
	mid := inputs.NewLabel("mid", "or")
	m2 := inputs.NewButton("m2", "M2")
	mixed.AddChild(m1)
	mixed.AddChild(mid)
	mixed.AddChild(m2)
	m1.Base().SetBounds(render.Rect{X: 0, Y: 0, W: 100, H: 30})
	mid.Base().SetBounds(render.Rect{X: 100, Y: 0, W: 40, H: 30})
	m2.Base().SetBounds(render.Rect{X: 140, Y: 0, W: 100, H: 30})
	if n := countRule(CheckTouchingButtons(mixed, "test"), conformance.RuleTouchingButtons); n != 0 {
		t.Errorf("buttons split by another widget must not flag, got %d", n)
	}

	// Already grouped: the ButtonGroup owns its buttons.
	group := inputs.NewButtonGroup("g", theme.ButtonFilled)
	group.AddButton("g1", "G1")
	group.AddButton("g2", "G2")
	if n := countRule(CheckTouchingButtons(group, "test"), conformance.RuleTouchingButtons); n != 0 {
		t.Errorf("buttons inside a ButtonGroup must not flag, got %d", n)
	}
}

// TestGroupTouchingButtons: the autofix clears the finding, preserves button
// identity and order, builds a Gap-0 group, and restores per-button props.
func TestGroupTouchingButtons(t *testing.T) {
	row, a, b := hrow(
		render.Rect{X: 0, Y: 0, W: 100, H: 30},
		render.Rect{X: 100, Y: 0, W: 100, H: 30},
	)
	b.SetVariant(theme.ButtonOutlined)
	b.SetEnabled(false)

	if n := GroupTouchingButtons(row); n != 1 {
		t.Fatalf("want 1 group created, got %d", n)
	}

	// The finding is gone: the buttons are no longer direct touching siblings.
	if n := countRule(CheckTouchingButtons(row, "test"), conformance.RuleTouchingButtons); n != 0 {
		t.Fatalf("autofix must clear the finding, got %d", n)
	}

	// The group sits where the run was, holding both buttons in order.
	kids := row.Children()
	if len(kids) != 1 {
		t.Fatalf("row must hold exactly the group after fix, got %d children", len(kids))
	}
	g, ok := kids[0].(*inputs.ButtonGroup)
	if !ok {
		t.Fatalf("child must be a *ButtonGroup, got %T", kids[0])
	}
	if g.Gap != 0 {
		t.Errorf("group Gap must be 0 (connected), got %d", g.Gap)
	}
	var ids []string
	for _, c := range g.Children() {
		ids = append(ids, c.ID())
	}
	// Children() on a group exposes only real buttons; order must hold.
	if len(ids) != 2 || ids[0] != "a" || ids[1] != "b" {
		t.Errorf("group must hold [a b] in order, got %v", ids)
	}
	if a.Parent() != core.Widget(g) || b.Parent() != core.Widget(g) {
		t.Error("moved buttons must parent to the group")
	}
	// Props survive inherit-on-insert.
	if b.Variant != theme.ButtonOutlined {
		t.Errorf("button variant must be restored, got %v", b.Variant)
	}
	if b.Enabled {
		t.Error("disabled button must stay disabled after the move")
	}
}
