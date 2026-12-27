package runtime

import (
	"strings"
	"testing"

	"example.com/garnish/conformance"
	glimcat "github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
)

// --- fixture widgets -------------------------------------------------------

// pureLeaf does nothing surprising in Measure/Draw.
type pureLeaf struct{ *core.BaseWidget }

// impureMeasure mutates an observable field during Measure (the bug).
type impureMeasure struct {
	*core.BaseWidget
	N int
}

func (w *impureMeasure) Measure(c render.Constraints) render.Size {
	w.N++ // BUG: Measure must be pure
	return w.BaseWidget.Measure(c)
}

// fuzzPanic panics in Measure when N is negative — a missing clamp.
type fuzzPanic struct {
	*core.BaseWidget
	N int
}

func (w *fuzzPanic) Measure(c render.Constraints) render.Size {
	if w.N < 0 {
		panic("index out of range [-1]")
	}
	return w.BaseWidget.Measure(c)
}

// fuzzClamped clamps N, so no input panics.
type fuzzClamped struct {
	*core.BaseWidget
	N int
}

func (w *fuzzClamped) Measure(c render.Constraints) render.Size {
	if w.N < 0 {
		w.N = 0
	}
	return w.BaseWidget.Measure(c)
}

func intField(get func(core.Widget) int, set func(core.Widget, int)) glimcat.FieldSpec {
	return glimcat.FieldSpec{
		Name: "N", Type: glimcat.FieldInt, Default: 0,
		Get: func(w core.Widget) any { return get(w) },
		Set: func(w core.Widget, v any) { set(w, v.(int)) },
	}
}

// --- purity ----------------------------------------------------------------

func TestCheckPurity_pure(t *testing.T) {
	w := &pureLeaf{BaseWidget: core.NewBaseWidget("pure")}
	if got := CheckPurity(w, nil); len(got) != 0 {
		t.Errorf("pure widget should produce no findings, got %+v", got)
	}
}

func TestCheckPurity_impureMeasure(t *testing.T) {
	w := &impureMeasure{BaseWidget: core.NewBaseWidget("impure")}
	fields := []glimcat.FieldSpec{intField(
		func(x core.Widget) int { return x.(*impureMeasure).N },
		func(x core.Widget, v int) { x.(*impureMeasure).N = v },
	)}
	got := CheckPurity(w, fields)
	if len(got) == 0 || !strings.Contains(got[0].Message, "Measure mutated") {
		t.Errorf("impure Measure should be flagged, got %+v", got)
	}
}

// --- field fuzz ------------------------------------------------------------

func TestCheckFieldFuzz_missingClamp(t *testing.T) {
	w := &fuzzPanic{BaseWidget: core.NewBaseWidget("fuzz")}
	fields := []glimcat.FieldSpec{intField(
		func(x core.Widget) int { return x.(*fuzzPanic).N },
		func(x core.Widget, v int) { x.(*fuzzPanic).N = v },
	)}
	got := CheckFieldFuzz(w, fields)
	if len(got) == 0 || !strings.Contains(got[0].Message, "N = -1") {
		t.Errorf("missing clamp should flag the negative input, got %+v", got)
	}
}

func TestCheckFieldFuzz_clamped(t *testing.T) {
	w := &fuzzClamped{BaseWidget: core.NewBaseWidget("clamped")}
	fields := []glimcat.FieldSpec{intField(
		func(x core.Widget) int { return x.(*fuzzClamped).N },
		func(x core.Widget, v int) { x.(*fuzzClamped).N = v },
	)}
	if got := CheckFieldFuzz(w, fields); len(got) != 0 {
		t.Errorf("clamping widget should not panic under fuzz, got %+v", got)
	}
}

// --- min-size floor --------------------------------------------------------

func TestCheckMinSizeFloor(t *testing.T) {
	widgets := []glimcat.Widget{
		{Name: "NoMin", Constructor: "NewNoMin", New: func(id string) core.Widget { return core.NewBaseWidget(id) }},
		{Name: "HasMin", Constructor: "NewHasMin", New: func(id string) core.Widget {
			b := core.NewBaseWidget(id)
			b.SetMinSize(40, 40)
			return b
		}},
		{Name: "Popup", Overlay: true, Constructor: "NewPopup", New: func(id string) core.Widget { return core.NewBaseWidget(id) }},
	}
	got := checkMinSizeFloor(conformance.Config{}, widgets, nil)
	if n := len(got); n != 1 {
		t.Fatalf("want 1 finding (NoMin), got %d: %+v", n, got)
	}
	if !strings.Contains(got[0].Message, "NoMin") {
		t.Errorf("finding should name NoMin, got %q", got[0].Message)
	}

	exempt := conformance.Config{Exemptions: map[string][]string{conformance.RuleMinSize: {"NoMin"}}}
	if n := len(checkMinSizeFloor(exempt, widgets, nil)); n != 0 {
		t.Errorf("exempted widget must not flag, got %d", n)
	}
}

func TestStaleNameEntry_MinSizeOverlay(t *testing.T) {
	w := glimcat.Widget{Name: "Popup", Overlay: true, Constructor: "NewPopup", New: func(id string) core.Widget { return core.NewBaseWidget(id) }}
	byName := map[string]glimcat.Widget{"Popup": w}
	got := staleNameEntry(conformance.Config{}, byName, conformance.RuleMinSize, "Popup")
	if len(got) != 1 || !strings.Contains(got[0], "already skips overlay widgets") {
		t.Fatalf("want stale overlay message, got %v", got)
	}
}

func TestMinSizeFloorSeedsSampleContent(t *testing.T) {
	w := glimcat.Widget{Name: "AvatarGroup", Constructor: "NewAvatarGroup", New: func(id string) core.Widget { return inputs.NewAvatarGroup(id) }}
	sz, ok, starterErr := measureTiny(w)
	if starterErr != nil {
		t.Fatalf("measureTiny Starter error on AvatarGroup: %v", starterErr)
	}
	if !ok {
		t.Fatal("measureTiny panicked on AvatarGroup with sample content")
	}
	if sz.W < minSizeFloor {
		t.Errorf("AvatarGroup with sample content should measure at least %d wide, got %d", minSizeFloor, sz.W)
	}
}

// TestMinSizeFloorAppliesCatalogStarter pins that min-size-floor measures
// the widget a host builds — New plus its catalog Starter — not the bare
// New. BadgeOverlay's bell host comes only from its Starter, so without it
// the overlay measures 0x0 by design.
func TestMinSizeFloorAppliesCatalogStarter(t *testing.T) {
	entry, ok := glimcat.Get("BadgeOverlay")
	if !ok {
		t.Fatal("BadgeOverlay not registered in the catalog")
	}
	if got := checkMinSizeFloor(conformance.Config{}, []glimcat.Widget{entry}, nil); len(got) != 0 {
		t.Fatalf("BadgeOverlay with Starter applied should not flag min-size-floor, got %+v", got)
	}
	w, err := constructWithStarter(entry, "starter-test")
	if err != nil {
		t.Fatalf("constructWithStarter(BadgeOverlay): %v", err)
	}
	ov, ok := w.(*inputs.BadgeOverlay)
	if !ok {
		t.Fatalf("constructed %T, want *inputs.BadgeOverlay", w)
	}
	if ov.Host() == nil {
		t.Fatal("BadgeOverlay has no host: Starter was not applied")
	}
}

// claimsHeight reports whatever height it is offered (the bug).
type claimsHeight struct{ *core.BaseWidget }

func (w *claimsHeight) Measure(c render.Constraints) render.Size {
	return render.Size{W: 10, H: c.MaxH}
}

// fixedHeight states its own height regardless of what it is offered.
type fixedHeight struct{ *core.BaseWidget }

func (w *fixedHeight) Measure(c render.Constraints) render.Size {
	return render.Size{W: 10, H: 100}
}

func TestCheckClaimsOfferedHeight(t *testing.T) {
	claimy := &claimsHeight{BaseWidget: core.NewBaseWidget("claimy")}
	if got := CheckClaimsHeight(claimy, "Claimy"); len(got) != 1 {
		t.Fatalf("want 1 finding (Claimy claims the offered height), got %+v", got)
	} else {
		if got[0].Rule != conformance.RuleClaimsHeight {
			t.Errorf("finding should name %q, got %q", conformance.RuleClaimsHeight, got[0].Rule)
		}
		if got[0].Severity != conformance.Blocking {
			t.Errorf("claims-offered-height finding must be Blocking, got %v", got[0].Severity)
		}
	}

	fixed := &fixedHeight{BaseWidget: core.NewBaseWidget("fixed")}
	if got := CheckClaimsHeight(fixed, "Fixed"); len(got) != 0 {
		t.Errorf("a widget with a fixed height must not flag, got %+v", got)
	}
}

// --- clipping --------------------------------------------------------------

// wideViewport builds a container holding a fixed-wide child. Laid out at a
// hostile rect narrower than the child, the child escapes horizontally — the
// Wiki shape: a fixed-wide viewer inside a horizontally-scrolling container.
func wideViewport(id string, setOverflow func(c *inputs.Container)) *inputs.Container {
	parent := inputs.NewContainer(id)
	setOverflow(parent)
	child := core.NewBaseWidget(id + "-child")
	child.SetFixedSize(760, 10)
	parent.AddChild(child)
	return parent
}

// Content past a horizontally-scrollable axis is reachable by scrolling, not
// clipped away: a container with OverflowX=Auto holding wider content is the
// design, not a defect. This is the "Wiki page is clipped" false positive.
func TestCheckClipping_ScrollableContainerHorizontalExempt(t *testing.T) {
	w := wideViewport("clip-scrollx", func(c *inputs.Container) { c.OverflowX = inputs.OverflowAuto })
	if got := CheckClipping(w, "ScrollX"); len(got) != 0 {
		t.Errorf("content past a scrollable axis must not flag, got %+v", got)
	}
}

// The same geometry in a non-scrollable container is content the user can
// never reach, so it stays a violation.
func TestCheckClipping_PlainContainerHorizontalFlags(t *testing.T) {
	w := wideViewport("clip-plainx", func(c *inputs.Container) {})
	if got := CheckClipping(w, "PlainX"); len(got) == 0 {
		t.Error("content past a non-scrollable edge must flag")
	}
}

// tallViewport builds a container holding a fixed-tall child, so the escape
// is purely vertical.
func tallViewport(id string, setOverflow func(c *inputs.Container)) *inputs.Container {
	parent := inputs.NewContainer(id)
	setOverflow(parent)
	child := core.NewBaseWidget(id + "-child")
	child.SetFixedSize(10, 600)
	parent.AddChild(child)
	return parent
}

// A container with OverflowY=Auto holding taller content is the design, not
// a defect — the "Bug page is clipped" shape.
func TestCheckClipping_ScrollableContainerVerticalExempt(t *testing.T) {
	w := tallViewport("clip-scrolly", func(c *inputs.Container) { c.OverflowY = inputs.OverflowAuto })
	if got := CheckClipping(w, "ScrollY"); len(got) != 0 {
		t.Errorf("content past a scrollable axis must not flag, got %+v", got)
	}
}

// An Editor always scrolls vertically: a taller document is reachable via
// its scrollbar, not clipped away — the wiki viewer holding a long page.
func TestFirstEscape_EditorVerticalExempt(t *testing.T) {
	ed := editors.NewEditor("clip-ed", nil)
	ed.SetBounds(render.Rect{X: 0, Y: 0, W: 300, H: 100})
	child := core.NewBaseWidget("clip-ed-child")
	child.SetBounds(render.Rect{X: 0, Y: 80, W: 300, H: 60}) // bottom 140 > 100
	ed.AddChild(child)
	if msg := firstEscape(ed); msg != "" {
		t.Errorf("content past the editor's scrollable axis must not flag, got %q", msg)
	}
}

// The exemption is per axis: an Editor has no horizontal scroll, so a wide
// embed past its edge is clipped and stays a violation.
func TestFirstEscape_EditorStillFlagsHorizontal(t *testing.T) {
	ed := editors.NewEditor("clip-edh", nil)
	ed.SetBounds(render.Rect{X: 0, Y: 0, W: 300, H: 100})
	child := core.NewBaseWidget("clip-edh-child")
	child.SetBounds(render.Rect{X: 280, Y: 0, W: 60, H: 20}) // right 340 > 300
	ed.AddChild(child)
	if msg := firstEscape(ed); msg == "" {
		t.Error("a horizontal escape past an editor must still flag — it has no horizontal scroll")
	}
}

// A container that declares its minimum is laid out at or above it, so its
// content fits and there is no finding.
func TestCheckClipping_DeclaredMinimumIsRespected(t *testing.T) {
	parent := inputs.NewContainer("clip-min-declared")
	parent.SetLayout(layout.NewHorizontalLayout(0))
	for _, id := range []string{"clip-min-declared-a", "clip-min-declared-b"} {
		child := core.NewBaseWidget(id)
		child.SetFixedSize(60, 20)
		parent.AddChild(child)
	}
	parent.SetMinSize(120, 20)
	if got := CheckClipping(parent, "DeclaredMin"); len(got) != 0 {
		t.Errorf("declared minimum must be respected, got %+v", got)
	}
}

// A widget with no minimum is laid out below what its content needs, so the
// child escapes and the check names the missing minimum. A plain Container
// publishes its children's minimum by itself, so this uses a BaseWidget with
// the same layout and children.
func TestCheckClipping_MissingMinimumIsReported(t *testing.T) {
	parent := core.NewBaseWidget("clip-min-missing")
	parent.SetLayout(layout.NewHorizontalLayout(0))
	for _, id := range []string{"clip-min-missing-a", "clip-min-missing-b"} {
		child := core.NewBaseWidget(id)
		child.SetFixedSize(60, 20)
		parent.AddChild(child)
	}
	if got := CheckClipping(parent, "MissingMin"); len(got) != 1 {
		t.Errorf("missing minimum must be reported once, got %+v", got)
	}
}
