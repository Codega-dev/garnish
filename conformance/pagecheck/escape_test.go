package pagecheck

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// narrowStrip builds a TabView with four wide tabs laid out in a strip far
// narrower than their natural width, so the tail tabs sit past the strip
// edge. Overflow pans automatically on every variant.
func narrowStrip(t *testing.T) *inputs.TabView {
	t.Helper()
	tv := inputs.NewTabView("tv")
	for _, label := range []string{"Widgets", "Inspector", "Connect", "Variants"} {
		tv.AddTab(label, core.NewBaseWidget("page-"+label))
	}
	tv.Measure(render.Constraints{MaxW: 200, MaxH: 700})
	tv.Layout(render.Rect{X: 0, Y: 0, W: 200, H: 700})
	return tv
}

// An overflowing strip pans its tabs (wheel + edge arrows): a tail tab past
// the edge is reachable, not clipped, so it must not flag — on any variant.
func TestEscapes_OverflowingStripPannedTabExempt(t *testing.T) {
	for _, variant := range []inputs.TabVariant{inputs.TabVariantStandard, inputs.TabVariantFullWidth} {
		tv := narrowStrip(t)
		tv.SetVariant(variant)
		tv.Layout(render.Rect{X: 0, Y: 0, W: 200, H: 700})
		for _, e := range Escapes(tv) {
			if e.ParentID == "tv" {
				t.Fatalf("a panned tab must not flag (variant %v), got %v", variant, e.Describe())
			}
		}
	}
}

// The training-console shape: a vertical stepper rail with more rows than
// its grant. Tail steps past the rail viewport pan into reach via wheel /
// chevrons, so they must not flag either.
func TestEscapes_OverflowingRailPannedStepExempt(t *testing.T) {
	tv := inputs.NewTabView("tv")
	tv.Vertical = true
	tv.SetStepper(true)
	for i := 0; i < 12; i++ {
		tv.AddTab("Step", core.NewBaseWidget("c"))
	}
	tv.Layout(render.Rect{X: 0, Y: 0, W: 400, H: 250})
	if !tv.StripOverflows() {
		t.Fatal("12-step rail in a 250px grant should overflow")
	}
	for _, e := range Escapes(tv) {
		for i := 0; i < tv.RailLen(); i++ {
			if b := tv.HeaderButton(i); b != nil && e.ChildID == b.ID() {
				t.Fatalf("a panned step must not flag, got %v", e.Describe())
			}
		}
	}
}

// tallChild builds a fixed-size parent holding one child laid past its
// bottom edge, so the escape is purely vertical.
func tallChild(parentID string, setOverflow func(c *inputs.Container)) *inputs.Container {
	parent := inputs.NewContainer(parentID)
	setOverflow(parent)
	parent.SetBounds(render.Rect{X: 0, Y: 0, W: 200, H: 100})
	child := core.NewBaseWidget(parentID + "-child")
	child.SetBounds(render.Rect{X: 0, Y: 80, W: 200, H: 60}) // bottom 140 > 100
	parent.AddChild(child)
	return parent
}

// Content past a scrollable axis is reachable by scrolling, not clipped
// away: a container with OverflowY=Auto holding taller content is the
// design, not a defect. This is how the "Bug page is clipped"
// false positive was filed — a review panel (OverflowY=Auto) holding its
// taller evidence column.
func TestEscapes_ScrollableContainerVerticalExempt(t *testing.T) {
	parent := tallChild("scroll", func(c *inputs.Container) { c.OverflowY = inputs.OverflowAuto })
	if esc := Escapes(parent); len(esc) != 0 {
		t.Fatalf("content past a scrollable axis must not flag, got %v", esc)
	}
}

// The same geometry in a non-scrollable container is content the user can
// never reach, so it stays a violation.
func TestEscapes_PlainContainerVerticalFlags(t *testing.T) {
	parent := tallChild("plain", func(c *inputs.Container) {})
	if esc := Escapes(parent); len(esc) == 0 {
		t.Fatal("content past a non-scrollable edge must flag")
	}
}

// A hidden axis clips without offering scroll, so it stays a violation too.
func TestEscapes_HiddenContainerVerticalFlags(t *testing.T) {
	parent := tallChild("hidden", func(c *inputs.Container) { c.OverflowY = inputs.OverflowHidden })
	if esc := Escapes(parent); len(esc) == 0 {
		t.Fatal("content past an OverflowHidden edge must flag")
	}
}

// The exemption is per axis: a parent that scrolls vertically still flags
// content escaping horizontally.
func TestEscapes_ScrollableYStillFlagsHorizontal(t *testing.T) {
	parent := inputs.NewContainer("scrolly")
	parent.OverflowY = inputs.OverflowAuto
	parent.SetBounds(render.Rect{X: 0, Y: 0, W: 200, H: 100})
	child := core.NewBaseWidget("scrolly-child")
	child.SetBounds(render.Rect{X: 180, Y: 0, W: 60, H: 20}) // right 240 > 200
	parent.AddChild(child)
	found := false
	for _, e := range Escapes(parent) {
		if e.ChildID == "scrolly-child" {
			found = true
		}
	}
	if !found {
		t.Fatal("a horizontal escape past a vertically-scrolling parent must still flag")
	}
}

// wideChild builds a fixed-size parent holding one child laid past its
// right edge, so the escape is purely horizontal — the Wiki shape: a
// fixed-wide viewer inside a horizontally-scrolling container.
func wideChild(parentID string, setOverflow func(c *inputs.Container)) *inputs.Container {
	parent := inputs.NewContainer(parentID)
	setOverflow(parent)
	parent.SetBounds(render.Rect{X: 0, Y: 0, W: 300, H: 200})
	child := core.NewBaseWidget(parentID + "-child")
	child.SetBounds(render.Rect{X: 0, Y: 0, W: 760, H: 200}) // right 760 > 300
	parent.AddChild(child)
	return parent
}

// Content past a horizontally-scrollable axis is reachable by scrolling, not
// clipped away: a container with OverflowX=Auto holding wider content is the
// design, not a defect. This is the "Wiki page is clipped" false positive —
// the fixed-wide wiki viewer inside its horizontally-scrolling container,
// flagged although the container's scrollbar reaches every pixel.
func TestEscapes_ScrollableContainerHorizontalExempt(t *testing.T) {
	parent := wideChild("scrollx", func(c *inputs.Container) { c.OverflowX = inputs.OverflowAuto })
	if esc := Escapes(parent); len(esc) != 0 {
		t.Fatalf("content past a scrollable axis must not flag, got %v", esc)
	}
}

// The same geometry in a non-scrollable container is content the user can
// never reach, so it stays a violation.
func TestEscapes_PlainContainerHorizontalFlags(t *testing.T) {
	parent := wideChild("plainx", func(c *inputs.Container) {})
	if esc := Escapes(parent); len(esc) == 0 {
		t.Fatal("content past a non-scrollable edge must flag")
	}
}

// tallEditor builds an Editor holding one child laid past its bottom edge,
// so the escape is purely vertical.
func tallEditor() *editors.Editor {
	ed := editors.NewEditor("ed", nil)
	ed.SetBounds(render.Rect{X: 0, Y: 0, W: 300, H: 100})
	child := core.NewBaseWidget("ed-child")
	child.SetBounds(render.Rect{X: 0, Y: 80, W: 300, H: 60}) // bottom 140 > 100
	ed.AddChild(child)
	return ed
}

// An Editor always scrolls vertically: a taller document is reachable via
// its scrollbar, not clipped away — the same class as the scrollable
// container above, for the wiki viewer holding a long page.
func TestEscapes_EditorVerticalExempt(t *testing.T) {
	if esc := Escapes(tallEditor()); len(esc) != 0 {
		t.Fatalf("content past the editor's scrollable axis must not flag, got %v", esc)
	}
}

// The exemption is per axis: an Editor has no horizontal scroll, so a wide
// embed past its edge is clipped and stays a violation.
func TestEscapes_EditorStillFlagsHorizontal(t *testing.T) {
	ed := editors.NewEditor("edh", nil)
	ed.SetBounds(render.Rect{X: 0, Y: 0, W: 300, H: 100})
	child := core.NewBaseWidget("edh-child")
	child.SetBounds(render.Rect{X: 280, Y: 0, W: 60, H: 20}) // right 340 > 300
	ed.AddChild(child)
	found := false
	for _, e := range Escapes(ed) {
		if e.ChildID == "edh-child" {
			found = true
		}
	}
	if !found {
		t.Fatal("a horizontal escape past an editor must still flag — it has no horizontal scroll")
	}
}
