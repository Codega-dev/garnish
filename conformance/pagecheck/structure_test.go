package pagecheck

import (
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/cards"
	"example.com/garnish/conformance"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// opaque builds a ColorValue pinned to a concrete opaque colour, so a check
// that reads EffectiveFill sees a real background regardless of whether a
// populated theme is active (theme.Active() lazily returns an EMPTY theme in a
// bare unit test, whose Surface token is transparent).
func opaque(r, g, b uint8) theme.ColorValue {
	return theme.ColorValueForColor(color.RGBA{R: r, G: g, B: b, A: 0xff})
}

func countRule(fs []conformance.Finding, rule string) int {
	n := 0
	for _, f := range fs {
		if f.Rule == rule {
			n++
		}
	}
	return n
}

// TestChipContrast: a filled chip in the default surface tone is flagged; a
// chip given a semantic Color and an Outlined default chip are not.
func TestChipContrast(t *testing.T) {
	root := inputs.NewContainer("root")

	surface := inputs.NewChip("chip_surface", "Text") // ChipFilled + WidgetColorDefault → flag
	root.AddChild(surface)

	primary := inputs.NewChip("chip_primary", "Text")
	primary.Color = inputs.WidgetColorPrimary // semantic tone → no flag
	root.AddChild(primary)

	outlined := inputs.NewChip("chip_outlined", "Text")
	outlined.ChipVariant = inputs.ChipOutlined // border, not a surface fill → no flag
	root.AddChild(outlined)

	fs := CheckChipContrast(root, "test")
	if n := countRule(fs, conformance.RuleChipContrast); n != 1 {
		t.Fatalf("want exactly 1 chip-contrast finding, got %d: %v", n, fs)
	}
	if !strings.Contains(fs[0].Message, "chip_surface") {
		t.Errorf("finding must name the offending chip, got %q", fs[0].Message)
	}
}

// TestChipContrast_ContainerMimic: a pill-shaped container wrapping only a leaf
// is flagged as a hand-built chip; a pill-shaped container that holds a nested
// panel is a shaped panel, not a chip, and is left alone.
func TestChipContrast_ContainerMimic(t *testing.T) {
	mimic := inputs.NewContainer("pill_label")
	mimic.SetShape(render.Pill)
	mimic.AddChild(inputs.NewButton("inner_label", "Draft")) // leaf content
	if n := countRule(CheckChipContrast(mimic, "test"), conformance.RuleChipContrast); n != 1 {
		t.Errorf("pill container wrapping a leaf must flag as a chip mimic, got %d", n)
	}

	panel := inputs.NewContainer("pill_panel")
	panel.SetShape(render.Pill)
	panel.AddChild(inputs.NewContainer("nested")) // holds a panel → not a chip
	if n := countRule(CheckChipContrast(panel, "test"), conformance.RuleChipContrast); n != 0 {
		t.Errorf("pill container holding a nested panel must not flag, got %d", n)
	}
}

// TestRedundantNesting: an opaque container whose sole child is a same-fill
// container is flagged; the escape hatches (outlined inner, scrolling inner,
// differing fill, more than one child) are not.
func TestRedundantNesting(t *testing.T) {
	fill := opaque(0x22, 0x22, 0x22)

	nest := func(configure func(outer, inner *inputs.Container)) []conformance.Finding {
		outer := inputs.NewContainer("outer")
		outer.Fill = fill
		inner := inputs.NewContainer("inner")
		inner.Fill = fill
		outer.AddChild(inner)
		if configure != nil {
			configure(outer, inner)
		}
		return CheckRedundantNesting(outer, "test")
	}

	if n := countRule(nest(nil), conformance.RuleRedundantNesting); n != 1 {
		t.Errorf("same-fill single-child nesting must flag, got %d", n)
	}
	if n := countRule(nest(func(_, inner *inputs.Container) { inner.SetVariant(theme.ContainerOutlined) }), conformance.RuleRedundantNesting); n != 0 {
		t.Errorf("outlined inner earns its layer, must not flag, got %d", n)
	}
	if n := countRule(nest(func(_, inner *inputs.Container) { inner.OverflowY = inputs.OverflowAuto }), conformance.RuleRedundantNesting); n != 0 {
		t.Errorf("scrolling inner is a viewport, must not flag, got %d", n)
	}
	if n := countRule(nest(func(_, inner *inputs.Container) { inner.Fill = opaque(0x99, 0x00, 0x00) }), conformance.RuleRedundantNesting); n != 0 {
		t.Errorf("differing fill is not redundant, must not flag, got %d", n)
	}
	if n := countRule(nest(func(outer, _ *inputs.Container) { outer.AddChild(inputs.NewButton("extra", "x")) }), conformance.RuleRedundantNesting); n != 0 {
		t.Errorf("outer with two children is not a pure wrapper, must not flag, got %d", n)
	}
	// Transparent outer (Plain) shares no visible background — the opacity guard.
	if n := countRule(nest(func(outer, _ *inputs.Container) {
		outer.Fill = theme.ColorValue{}
		outer.SetVariant(theme.ContainerPlain)
	}), conformance.RuleRedundantNesting); n != 0 {
		t.Errorf("transparent outer must not flag, got %d", n)
	}
}

// TestRedundantWrapperUsesEffectiveOverflow: the check reads what the container
// does here, not the raw field. A fresh container holds OverflowDefault on both
// axes, which resolves to Visible on unfixed axes (still redundant) and to
// Auto on an author-fixed axis (a derived scroll viewport — not redundant).
func TestRedundantWrapperUsesEffectiveOverflow(t *testing.T) {
	fill := opaque(0x22, 0x22, 0x22)

	nest := func(configure func(inner *inputs.Container)) []conformance.Finding {
		outer := inputs.NewContainer("outer")
		outer.Fill = fill
		inner := inputs.NewContainer("inner")
		inner.Fill = fill
		outer.AddChild(inner)
		if configure != nil {
			configure(inner)
		}
		return CheckRedundantNesting(outer, "test")
	}

	if n := countRule(nest(nil), conformance.RuleRedundantNesting); n != 1 {
		t.Errorf("a default inner (no explicit Overflow, unfixed) resolves Visible on both axes and must still flag, got %d", n)
	}
	if n := countRule(nest(func(inner *inputs.Container) { inner.SetFixedSize(0, 100) }), conformance.RuleRedundantNesting); n != 0 {
		t.Errorf("a fixed-height inner derives a scroll on its fixed axis and earns its layer, must not flag, got %d", n)
	}
}

// TestRaggedWidth: two unsized sibling panels in a horizontal layout are
// flagged; sizing both (stretch or fixed), or a row of leaf controls, is not.
func TestRaggedWidth(t *testing.T) {
	host := func(configure func(a, b *inputs.Container)) []conformance.Finding {
		h := inputs.NewContainer("row")
		h.SetLayout(layout.NewHorizontalLayout(0))
		a := inputs.NewContainer("panel_a")
		b := inputs.NewContainer("panel_b")
		h.AddChild(a)
		h.AddChild(b)
		if configure != nil {
			configure(a, b)
		}
		return CheckRaggedWidth(h, "test")
	}

	fs := host(nil)
	if n := countRule(fs, conformance.RuleRaggedWidth); n != 1 {
		t.Fatalf("two unsized sibling panels must flag, got %d: %v", n, fs)
	}
	if !strings.Contains(fs[0].Message, "panel_a") || !strings.Contains(fs[0].Message, "panel_b") {
		t.Errorf("finding must name both panels, got %q", fs[0].Message)
	}

	if n := countRule(host(func(a, b *inputs.Container) { a.SetStretch(1, 0); b.SetStretch(1, 0) }), conformance.RuleRaggedWidth); n != 0 {
		t.Errorf("uniformly stretched panels must not flag, got %d", n)
	}
	if n := countRule(host(func(a, b *inputs.Container) { a.SetFixedSize(200, 0); b.SetFixedSize(200, 0) }), conformance.RuleRaggedWidth); n != 0 {
		t.Errorf("fixed-width panels must not flag, got %d", n)
	}

	// A horizontal row of leaf controls (a toolbar) is not the ragged-columns
	// smell — it legitimately hugs content.
	toolbar := inputs.NewContainer("toolbar")
	toolbar.SetLayout(layout.NewHorizontalLayout(0))
	toolbar.AddChild(inputs.NewButton("b1", "One"))
	toolbar.AddChild(inputs.NewButton("b2", "Two"))
	if n := countRule(CheckRaggedWidth(toolbar, "test"), conformance.RuleRaggedWidth); n != 0 {
		t.Errorf("toolbar of leaf controls must not flag, got %d", n)
	}
}

// vcol builds a vertical layout of two children whose bounds are set directly
// (no layout pass), so a geometry check reads controlled Bounds.
func vcol(aB, bB render.Rect) (*inputs.Container, *inputs.Button, *inputs.Button) {
	col := inputs.NewContainer("col")
	col.SetLayout(layout.NewVerticalLayout(0))
	a := inputs.NewButton("a", "A")
	b := inputs.NewButton("b", "B")
	col.AddChild(a)
	col.AddChild(b)
	a.Base().SetBounds(aB)
	b.Base().SetBounds(bB)
	return col, a, b
}

// TestWidgetOverlap: siblings whose bounds intersect in a linear layout flag;
// edge-adjacent siblings do not.
func TestWidgetOverlap(t *testing.T) {
	col, _, b := vcol(render.Rect{X: 0, Y: 0, W: 100, H: 30}, render.Rect{X: 0, Y: 20, W: 100, H: 30})
	if n := countRule(CheckWidgetOverlap(col, "test"), conformance.RuleWidgetOverlap); n != 1 {
		t.Fatalf("overlapping siblings must flag, got %d", n)
	}
	b.Base().SetBounds(render.Rect{X: 0, Y: 30, W: 100, H: 30}) // now edge-adjacent
	if n := countRule(CheckWidgetOverlap(col, "test"), conformance.RuleWidgetOverlap); n != 0 {
		t.Errorf("edge-adjacent siblings must not flag, got %d", n)
	}
}

// TestOffGridSpacing: an off-grid gap flags; an on-grid gap and a large
// distribution gap do not (unit is 4 under the bare-test theme).
func TestOffGridSpacing(t *testing.T) {
	col, _, b := vcol(render.Rect{X: 0, Y: 0, W: 100, H: 20}, render.Rect{X: 0, Y: 25, W: 100, H: 20}) // gap 5
	if n := countRule(CheckOffGridSpacing(col, "test"), conformance.RuleOffGridSpacing); n != 1 {
		t.Fatalf("off-grid gap (5px, unit 4) must flag, got %d", n)
	}
	b.Base().SetBounds(render.Rect{X: 0, Y: 28, W: 100, H: 20}) // gap 8 = 2·4
	if n := countRule(CheckOffGridSpacing(col, "test"), conformance.RuleOffGridSpacing); n != 0 {
		t.Errorf("on-grid gap (8px) must not flag, got %d", n)
	}
	b.Base().SetBounds(render.Rect{X: 0, Y: 70, W: 100, H: 20}) // gap 50 > 8·4, distribution
	if n := countRule(CheckOffGridSpacing(col, "test"), conformance.RuleOffGridSpacing); n != 0 {
		t.Errorf("large distribution gap must not flag, got %d", n)
	}
}

// TestTextTruncation: a label narrower than its single-line text flags; a wide
// box that fits, and a tall box that can wrap, do not.
func TestTextTruncation(t *testing.T) {
	lbl := inputs.NewLabel("lbl", "A very long label that will certainly not fit in a tiny box")
	lbl.Base().SetBounds(render.Rect{X: 0, Y: 0, W: 20, H: 16})
	if n := countRule(CheckTextTruncation(lbl, "test"), conformance.RuleTextTruncation); n != 1 {
		t.Fatalf("text wider than a single-line box must flag, got %d", n)
	}
	lbl.Base().SetBounds(render.Rect{X: 0, Y: 0, W: 4000, H: 16})
	if n := countRule(CheckTextTruncation(lbl, "test"), conformance.RuleTextTruncation); n != 0 {
		t.Errorf("text that fits its box must not flag, got %d", n)
	}
	lbl.Base().SetBounds(render.Rect{X: 0, Y: 0, W: 20, H: 400}) // room to wrap
	if n := countRule(CheckTextTruncation(lbl, "test"), conformance.RuleTextTruncation); n != 0 {
		t.Errorf("a box tall enough to wrap must not flag, got %d", n)
	}
}

// TestTextContrast: a light-grey label on white flags; a near-black label on the
// same white does not.
func TestTextContrast(t *testing.T) {
	bg := inputs.NewContainer("bg")
	bg.Fill = opaque(0xff, 0xff, 0xff) // white surface

	low := inputs.NewLabel("low", "Low")
	low.SetTextColor(color.RGBA{R: 0xdd, G: 0xdd, B: 0xdd, A: 0xff}) // light grey on white
	bg.AddChild(low)

	high := inputs.NewLabel("high", "High")
	high.SetTextColor(color.RGBA{R: 0x11, G: 0x11, B: 0x11, A: 0xff}) // near-black on white
	bg.AddChild(high)

	fs := CheckTextContrast(bg, "test")
	if n := countRule(fs, conformance.RuleTextContrast); n != 1 {
		t.Fatalf("only the low-contrast label must flag, got %d: %v", n, fs)
	}
	if !strings.Contains(fs[0].Message, "low") {
		t.Errorf("finding must name the low-contrast label, got %q", fs[0].Message)
	}
}

// TestUnboundView: an empty tree and an empty combobox flag; a combobox with
// options does not.
func TestUnboundView(t *testing.T) {
	if n := countRule(CheckUnboundView(inputs.NewTree("tree"), "test"), conformance.RuleUnboundView); n != 1 {
		t.Errorf("a tree with no source and no root must flag, got %d", n)
	}
	if n := countRule(CheckUnboundView(inputs.NewComboBox("cb", nil), "test"), conformance.RuleUnboundView); n != 1 {
		t.Errorf("a combobox with no source and no options must flag, got %d", n)
	}
	if n := countRule(CheckUnboundView(inputs.NewComboBox("cb2", []string{"a", "b"}), "test"), conformance.RuleUnboundView); n != 0 {
		t.Errorf("a combobox with static options must not flag, got %d", n)
	}
}

// A widget the page's hand-written half wires is not unbound.
//
// The convention is that a .glimmer.go DECLARES the surface and the sibling .go
// fills it — `NewComboBox("assignee", []string{})` in one, `FindByID(root,
// "assignee")` in the other. Reading only the declaration, this rule flagged 21
// such widgets in a single sweep and each became a ticket nobody could action.
func TestCheckUnboundView_SkipsWidgetsTheSiblingWiresUp(t *testing.T) {
	dir := t.TempDir()
	page := filepath.Join(dir, "thing.glimmer.go")
	if err := os.WriteFile(page, []byte("package widgets\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sibling := filepath.Join(dir, "thing.go")
	if err := os.WriteFile(sibling, []byte(`package widgets

func wire(root core.Widget) {
	assignee, _ := core.FindByID(root, "assignee").(*inputs.ComboBox)
	_ = assignee
}
`), 0o644); err != nil {
		t.Fatal(err)
	}

	wired := inputs.NewComboBox("assignee", nil)
	if n := countRule(CheckUnboundView(wired, page), conformance.RuleUnboundView); n != 0 {
		t.Errorf("flagged a combobox the sibling wires by ID — this is the convention, not a defect")
	}
	// A widget nobody wires is still a real finding: the exemption must be
	// evidence-based, not a blanket amnesty for every .glimmer.go page.
	orphan := inputs.NewComboBox("nobody-touches-this", nil)
	if n := countRule(CheckUnboundView(orphan, page), conformance.RuleUnboundView); n != 1 {
		t.Errorf("an unwired combobox was not flagged — the rule has stopped doing its job")
	}
}

// A section the sibling manages wholesale exempts the scaffolding under it.
//
// ThemePage declares font-picker rows the sibling then REPLACES with live
// FontCards (installFontCards looks the section up by ID and swaps its
// children). The declared combos never render, so one finding per widget is
// fifteen tickets for nothing on screen. A widget outside the managed
// section still flags: management is per-subtree, not per-page.
func TestCheckUnboundView_SkipsWidgetsUnderAManagedSection(t *testing.T) {
	dir := t.TempDir()
	page := filepath.Join(dir, "thing.glimmer.go")
	if err := os.WriteFile(page, []byte("package widgets\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sibling := filepath.Join(dir, "thing.go")
	if err := os.WriteFile(sibling, []byte(`package widgets

func wire(root core.Widget) {
	sec, _ := core.FindByID(root, "sec").(*core.BaseWidget)
	_ = sec
}
`), 0o644); err != nil {
		t.Fatal(err)
	}

	sec := core.NewBaseWidget("sec")
	sec.AddChild(inputs.NewComboBox("inner", nil))
	root := core.NewBaseWidget("root")
	root.AddChild(sec)
	root.AddChild(inputs.NewComboBox("outside", nil))
	got := CheckUnboundView(root, page)
	if len(got) != 1 || !strings.Contains(got[0].Message, "outside") {
		t.Errorf("findings = %v, want only the widget outside the managed section", got)
	}
}

// A template id is an instantiation pattern, not a widget: "{ID}-op" is
// cloned per filter row and filled under its constructed id, so the
// headless check materializes a placeholder no user ever sees.
func TestCheckUnboundView_SkipsTemplateIDs(t *testing.T) {
	if n := countRule(CheckUnboundView(inputs.NewComboBox("{ID}-op", nil), "test"), conformance.RuleUnboundView); n != 0 {
		t.Errorf("flagged a template id — placeholders are filled at instantiation, not at declaration")
	}
}

// TestEmptyContainer: a childless container flags; one holding a child does
// not; one the sibling fills by ID is declared empty on purpose.
func TestEmptyContainer(t *testing.T) {
	empty := inputs.NewContainer("empty")
	if n := countRule(CheckEmptyContainer(empty, "test"), conformance.RuleEmptyContainer); n != 1 {
		t.Fatalf("a container with no visible children must flag, got %d", n)
	}
	full := inputs.NewContainer("full")
	full.AddChild(inputs.NewButton("b", "x"))
	if n := countRule(CheckEmptyContainer(full, "test"), conformance.RuleEmptyContainer); n != 0 {
		t.Errorf("a container holding a child must not flag, got %d", n)
	}
}

// A container that does not render cannot render empty: hidden itself, or
// visible under a hidden ancestor. A visible childless sibling is still
// reported, so the rule has not gone silent.
func TestEmptyContainer_SkipsHiddenContainers(t *testing.T) {
	root := inputs.NewContainer("root")

	hidden := inputs.NewContainer("hidden-empty")
	hidden.Base().SetVisible(false)
	root.AddChild(hidden)

	hiddenParent := inputs.NewContainer("hidden-parent")
	hiddenParent.Base().SetVisible(false)
	hiddenParent.AddChild(inputs.NewContainer("under-hidden"))
	root.AddChild(hiddenParent)

	root.AddChild(inputs.NewContainer("visible-empty"))

	got := CheckEmptyContainer(root, "test")
	if n := countRule(got, conformance.RuleEmptyContainer); n != 1 {
		t.Fatalf("want exactly 1 empty-container finding, got %d: %v", n, got)
	}
	if !strings.Contains(got[0].Message, "visible-empty") {
		t.Errorf("finding must name the visible sibling, got %q", got[0].Message)
	}
}

// A container bound with SetSource is the data-row form: its rows are stamped
// from the source, so no children yet is not empty scaffolding.
func TestEmptyContainer_SkipsSourceBoundContainers(t *testing.T) {
	bound := inputs.NewContainer("bound")
	bound.SetSource(&liveFeedSource{}, liveFeedTemplate)
	if bound.Source() == nil {
		t.Fatal("SetSource left Source() nil")
	}
	if n := countRule(CheckEmptyContainer(bound, "test"), conformance.RuleEmptyContainer); n != 0 {
		t.Errorf("flagged a source-bound container, want none, got %d", n)
	}
	unbound := inputs.NewContainer("unbound")
	if n := countRule(CheckEmptyContainer(unbound, "test"), conformance.RuleEmptyContainer); n != 1 {
		t.Errorf("a source-less empty container must flag, got %d", n)
	}
}

// A widget's own parts ("<owner id>.<part>") are not page structure: a
// NotificationList in Stack layout keeps its List-layout tree and its stack
// container as children, and the designer preview seeds that tree with
// placeholder rows. Neither is something the page author wrote. A page
// container of the author's that happens to sit beside it is still judged.
func TestPageRules_SkipAWidgetsOwnParts(t *testing.T) {
	page := inputs.NewContainer("page")
	list := inputs.NewNotificationList("status")
	page.AddChild(list)
	stray := inputs.NewContainer("status-extra") // a sibling, not a part: still flagged
	page.AddChild(stray)
	core.PreviewTree(page)
	page.Layout(render.Rect{W: 400, H: 300})

	if got := CheckEmptyContainer(page, "test"); countRule(got, conformance.RuleEmptyContainer) != 1 {
		t.Errorf("empty-container findings = %v, want exactly status-extra", got)
	}
	for _, f := range CheckEmptyContainer(page, "test") {
		if strings.HasPrefix(f.Message, "container status.") {
			t.Errorf("flagged the list's own part: %s", f.Message)
		}
	}
	for _, f := range CheckTextTruncation(page, "test") {
		if strings.Contains(f.Message, "label status.") {
			t.Errorf("flagged a label inside the list's own parts: %s", f.Message)
		}
	}
}

func TestEmptyContainer_SkipsWidgetsTheSiblingWiresUp(t *testing.T) {
	dir := t.TempDir()
	page := filepath.Join(dir, "thing.glimmer.go")
	if err := os.WriteFile(page, []byte("package widgets\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sibling := filepath.Join(dir, "thing.go")
	if err := os.WriteFile(sibling, []byte(`package widgets

func wire(root core.Widget) {
	feed, _ := core.FindByID(root, "feed").(*inputs.Container)
	_ = feed
}
`), 0o644); err != nil {
		t.Fatal(err)
	}

	if n := countRule(CheckEmptyContainer(inputs.NewContainer("feed"), page), conformance.RuleEmptyContainer); n != 0 {
		t.Errorf("flagged a container the sibling fills by ID — this is the convention, not a defect")
	}
	if n := countRule(CheckEmptyContainer(inputs.NewContainer("orphan"), page), conformance.RuleEmptyContainer); n != 1 {
		t.Errorf("an unwired empty container was not flagged — the rule has stopped doing its job")
	}
}

// Same managed-section reasoning as unbound views: an empty container
// declared inside a subtree the sibling rebuilds never renders either.
func TestEmptyContainer_SkipsContainersUnderAManagedSection(t *testing.T) {
	dir := t.TempDir()
	page := filepath.Join(dir, "thing.glimmer.go")
	if err := os.WriteFile(page, []byte("package widgets\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sibling := filepath.Join(dir, "thing.go")
	if err := os.WriteFile(sibling, []byte(`package widgets

func wire(root core.Widget) {
	sec, _ := core.FindByID(root, "sec").(*core.BaseWidget)
	_ = sec
}
`), 0o644); err != nil {
		t.Fatal(err)
	}

	sec := core.NewBaseWidget("sec")
	sec.AddChild(inputs.NewContainer("inner-empty"))
	root := core.NewBaseWidget("root")
	root.AddChild(sec)
	root.AddChild(inputs.NewContainer("outside-empty"))
	got := CheckEmptyContainer(root, page)
	if len(got) != 1 || !strings.Contains(got[0].Message, "outside-empty") {
		t.Errorf("findings = %v, want only the container outside the managed section", got)
	}
}

// Without a sibling to read, nothing changes. A hand-built tree in a test, or a
// page whose .go file is missing or unparseable, must behave exactly as before.
func TestWiredIDs_DegradesToTheOldBehaviour(t *testing.T) {
	if got := wiredIDs("test"); got != nil {
		t.Errorf("a non-page name yielded %v, want nil", got)
	}
	if got := wiredIDs(filepath.Join(t.TempDir(), "absent.glimmer.go")); got != nil {
		t.Errorf("a missing sibling yielded %v, want nil", got)
	}
	dir := t.TempDir()
	page := filepath.Join(dir, "broken.glimmer.go")
	if err := os.WriteFile(filepath.Join(dir, "broken.go"), []byte("package x\nfunc ("), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := wiredIDs(page); got != nil {
		t.Errorf("an unparseable sibling yielded %v, want nil", got)
	}
}

// The corner-shape dropdown is looked up by the page's hand-written half
// (seed + wire), so the unlabeled-input check excuses it as wired — but the
// wiring never gives it a label. It must carry its own: the old row caption
// beside it is not a label, and a bare dropdown leaves users guessing what
// it picks. Materialize the real page and read the combo's label.
func TestThemePageShapeComboLabeled(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc, err := goread.ParseLenient("../../pages/theme_page.glimmer.go", reg)
	if err != nil {
		t.Fatalf("ParseLenient(theme_page): %v", err)
	}
	var root core.Widget
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("Materialize(theme_page) panicked: %v", r)
			}
		}()
		root = cards.Materialize(reg, doc)
	}()
	if root == nil {
		t.Fatal("Materialize(theme_page) returned nil")
	}
	combo, ok := core.FindByID(root, "theme-shape-combo").(*inputs.ComboBox)
	if !ok {
		t.Fatal("theme-shape-combo not found on the materialized ThemePage")
	}
	if strings.TrimSpace(combo.Label()) == "" {
		t.Error("theme-shape-combo has no label — the corner-shape dropdown is unlabeled")
	}
}

// liveFeedSource is a synchronous in-memory PagedSource[data.Row] double for
// the live empty-container tests: Page reports no rows, which is enough —
// the rule judges whether a source is bound, not what it carries.
type liveFeedSource struct {
	changes core.Publisher[data.Change[data.Row]]
}

func (s *liveFeedSource) Changes() *core.Publisher[data.Change[data.Row]] {
	return &s.changes
}

func (s *liveFeedSource) Page(_ data.Key, offset, limit int, done func(data.Page[data.Row], error)) {
	done(data.Page[data.Row]{}, nil)
}

func liveFeedTemplate() (core.Widget, func(data.Row)) {
	return inputs.NewLabel("row", "x"), nil
}

// On a built widget the sibling-lookup excuse is retired: an empty visible
// container the sibling looks up by ID still flags in live mode, while the
// document tier keeps honouring the convention.
func TestLiveEmptyContainer_SiblingLookupIsNoExcuse(t *testing.T) {
	dir := t.TempDir()
	page := filepath.Join(dir, "x.glimmer.go")
	if err := os.WriteFile(page, []byte("package widgets\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sibling := filepath.Join(dir, "x.go")
	if err := os.WriteFile(sibling, []byte(`package widgets

func wire(root core.Widget) {
	feed, _ := core.FindByID(root, "feed").(*inputs.Container)
	_ = feed
}
`), 0o644); err != nil {
		t.Fatal(err)
	}

	root := inputs.NewContainer("feed")
	if n := countRule(checkEmptyContainer(root, page, true), conformance.RuleEmptyContainer); n != 1 {
		t.Errorf("live mode flagged %d empty-container finding(s), want 1 — the sibling lookup is no excuse on a built widget", n)
	}
	if n := countRule(CheckEmptyContainer(root, page), conformance.RuleEmptyContainer); n != 0 {
		t.Errorf("document mode flagged %d empty-container finding(s), want 0 — the sibling convention still holds there", n)
	}
}

// A container bound to a data source is not empty scaffolding, even with no
// stamped children yet: the rows arrive through SetSource.
func TestLiveEmptyContainer_SourceBound(t *testing.T) {
	dir := t.TempDir()
	page := filepath.Join(dir, "x.glimmer.go")
	if err := os.WriteFile(page, []byte("package widgets\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	root := inputs.NewContainer("feed")
	root.SetSource(&liveFeedSource{}, liveFeedTemplate)
	if n := countRule(checkEmptyContainer(root, page, true), conformance.RuleEmptyContainer); n != 0 {
		t.Errorf("live mode flagged a source-bound container, want none")
	}
}

// A hidden container renders nothing: hidden itself, or visible under a
// hidden parent, it is not reported in either mode.
func TestLiveEmptyContainer_Hidden(t *testing.T) {
	dir := t.TempDir()
	page := filepath.Join(dir, "x.glimmer.go")
	if err := os.WriteFile(page, []byte("package widgets\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	hidden := inputs.NewContainer("feed")
	hidden.SetVisible(false)
	if n := countRule(checkEmptyContainer(hidden, page, true), conformance.RuleEmptyContainer); n != 0 {
		t.Errorf("live mode flagged a hidden container, want none")
	}
	if n := countRule(CheckEmptyContainer(hidden, page), conformance.RuleEmptyContainer); n != 0 {
		t.Errorf("document mode flagged a hidden container, want none")
	}

	parent := core.NewBaseWidget("parent")
	parent.SetVisible(false)
	parent.AddChild(inputs.NewContainer("feed"))
	if n := countRule(checkEmptyContainer(parent, page, true), conformance.RuleEmptyContainer); n != 0 {
		t.Errorf("live mode flagged a container under a hidden parent, want none")
	}
	if n := countRule(CheckEmptyContainer(parent, page), conformance.RuleEmptyContainer); n != 0 {
		t.Errorf("document mode flagged a container under a hidden parent, want none")
	}
}

// An option-less combo the sibling looks up still flags in live mode (the
// lookup is no excuse on a built widget) while document mode honours it;
// static options clear the live finding too.
func TestLiveUnboundView_ComboNeedsSourceOrOptions(t *testing.T) {
	dir := t.TempDir()
	page := filepath.Join(dir, "x.glimmer.go")
	if err := os.WriteFile(page, []byte("package widgets\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sibling := filepath.Join(dir, "x.go")
	if err := os.WriteFile(sibling, []byte(`package widgets

func wire(root core.Widget) {
	assignee, _ := core.FindByID(root, "assignee").(*inputs.ComboBox)
	_ = assignee
}
`), 0o644); err != nil {
		t.Fatal(err)
	}

	if n := countRule(checkUnboundView(inputs.NewComboBox("assignee", nil), page, true), conformance.RuleUnboundView); n != 1 {
		t.Errorf("live mode flagged %d unbound-view finding(s), want 1 — the sibling lookup is no excuse on a built widget", n)
	}
	if n := countRule(CheckUnboundView(inputs.NewComboBox("assignee", nil), page), conformance.RuleUnboundView); n != 0 {
		t.Errorf("document mode flagged a combo the sibling wires, want 0 — the sibling convention still holds there")
	}
	if n := countRule(checkUnboundView(inputs.NewComboBox("assignee", []string{"a"}), page, true), conformance.RuleUnboundView); n != 0 {
		t.Errorf("live mode flagged a combo with static options, want none")
	}
}

func TestThemePageFontCardColorFieldsLabeled(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc, err := goread.ParseLenient("../../pages/theme_page.glimmer.go", reg)
	if err != nil {
		t.Fatalf("ParseLenient(theme_page): %v", err)
	}
	var root core.Widget
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("Materialize(theme_page) panicked: %v", r)
			}
		}()
		root = cards.Materialize(reg, doc)
	}()
	if root == nil {
		t.Fatal("Materialize(theme_page) returned nil")
	}
	var found []*inputs.ColorField
	walk(root, func(w core.Widget) {
		if cf, ok := w.(*inputs.ColorField); ok && w.ID() == "ColorField12" {
			found = append(found, cf)
		}
	})
	if len(found) == 0 {
		t.Fatal("no *inputs.ColorField with id ColorField12 found on the materialized ThemePage")
	}
	for _, cf := range found {
		if strings.TrimSpace(cf.Label()) == "" {
			t.Errorf("ColorField12 has no label")
		}
	}
}


