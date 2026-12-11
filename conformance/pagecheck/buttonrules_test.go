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

// btn builds a labelled button of variant v.
func btn(id, text string, v theme.ButtonVariant) *inputs.Button {
	b := inputs.NewButton(id, text)
	b.SetVariant(v)
	return b
}

// iconBtn builds an icon-only button showing icon, with tooltip (may be "").
func iconBtn(id, icon, tooltip string) *inputs.Button {
	b := inputs.NewButton(id, "")
	b.SetVariant(theme.ButtonIcon)
	b.SetStartIcon(icon)
	if tooltip != "" {
		b.SetTooltip(tooltip)
	}
	return b
}

// brow builds a horizontal row of kids, each laid side by side at 100×40 with
// an 8px gap (bounds set by hand, no layout pass).
func brow(id string, kids ...core.Widget) *inputs.Container {
	row := inputs.NewContainer(id)
	row.SetLayout(layout.NewHorizontalLayout(8))
	for i, k := range kids {
		row.AddChild(k)
		k.Base().SetBounds(render.Rect{X: i * 108, Y: 0, W: 100, H: 40})
	}
	return row
}

// bcol builds a vertical column of kids.
func bcol(id string, kids ...core.Widget) *inputs.Container {
	col := inputs.NewContainer(id)
	col.SetLayout(layout.NewVerticalLayout(8))
	for _, k := range kids {
		col.AddChild(k)
	}
	return col
}

func mustNameAll(t *testing.T, fs []conformance.Finding, ids ...string) {
	t.Helper()
	mustNameSeverity(t, fs, conformance.Advisory, ids...)
}

func mustNameBlocking(t *testing.T, fs []conformance.Finding, ids ...string) {
	t.Helper()
	mustNameSeverity(t, fs, conformance.Blocking, ids...)
}

func mustNameSeverity(t *testing.T, fs []conformance.Finding, want conformance.Severity, ids ...string) {
	t.Helper()
	if len(fs) == 0 {
		t.Fatal("no finding to check")
	}
	for _, id := range ids {
		if !strings.Contains(fs[0].Message, id) {
			t.Errorf("finding must name %q, got %q", id, fs[0].Message)
		}
	}
	if fs[0].Severity != want {
		t.Errorf("finding must be %v, got %v", want, fs[0].Severity)
	}
}

// --- single-primary ---

func TestSinglePrimary_FlagsTwoFilled(t *testing.T) {
	row := brow("hdr", btn("approve", "Approve", theme.ButtonFilled), btn("reject", "Reject", theme.ButtonFilled), btn("unreg", "Unregister", theme.ButtonFilled))
	fs := CheckSinglePrimary(row, "test")
	if n := countRule(fs, conformance.RuleSinglePrimary); n != 1 {
		t.Fatalf("three Filled siblings must flag once per parent, got %d: %v", n, fs)
	}
	mustNameBlocking(t, fs, "approve", "reject", "unreg")
}

func TestSinglePrimary_IsBlocking(t *testing.T) {
	row := brow("hdr", btn("approve", "Approve", theme.ButtonFilled), btn("reject", "Reject", theme.ButtonFilled))
	for _, f := range CheckSinglePrimary(row, "test") {
		if f.Severity != conformance.Blocking {
			t.Errorf("single-primary finding must be Blocking, got %v: %+v", f.Severity, f)
		}
	}
}

func TestSinglePrimary_CleanOnePrimary(t *testing.T) {
	row := brow("ftr", btn("ok", "Approve", theme.ButtonFilled), btn("alt", "Reject", theme.ButtonOutlined), btn("x", "Cancel", theme.ButtonText))
	if n := countRule(CheckSinglePrimary(row, "test"), conformance.RuleSinglePrimary); n != 0 {
		t.Errorf("one Filled, one Outlined, one Text must not flag, got %d", n)
	}
}

func TestSinglePrimary_InvisibleFilledDoesNotCount(t *testing.T) {
	hidden := btn("hidden", "Retry", theme.ButtonFilled)
	hidden.SetVisible(false)
	row := brow("ftr", btn("ok", "Save", theme.ButtonFilled), hidden)
	if n := countRule(CheckSinglePrimary(row, "test"), conformance.RuleSinglePrimary); n != 0 {
		t.Errorf("an invisible Filled sibling must not count, got %d", n)
	}
}

func TestSinglePrimary_ButtonGroupExempt(t *testing.T) {
	g := inputs.NewButtonGroup("g", theme.ButtonFilled)
	g.AddButton("g1", "Day")
	g.AddButton("g2", "Week")
	root := bcol("page", g)
	if n := countRule(CheckSinglePrimary(root, "test"), conformance.RuleSinglePrimary); n != 0 {
		t.Errorf("two Filled buttons inside a ButtonGroup must not flag, got %d", n)
	}
}

func TestSinglePrimary_ChipIsNotAButton(t *testing.T) {
	c := inputs.NewChip("chip", "Tag")
	c.SetVariant(theme.ButtonFilled)
	row := brow("row", btn("ok", "Save", theme.ButtonFilled), c)
	if n := countRule(CheckSinglePrimary(row, "test"), conformance.RuleSinglePrimary); n != 0 {
		t.Errorf("a Chip is not a button and must not count as a Filled sibling, got %d", n)
	}
}

// --- action-run ---

func TestActionRun_FlagsThreeContained(t *testing.T) {
	row := brow("hdr", btn("revise", "Revise", theme.ButtonFilled), btn("approve", "Approve", theme.ButtonOutlined), btn("regen", "Regenerate", theme.ButtonElevated))
	fs := CheckActionRun(row, "test")
	if n := countRule(fs, conformance.RuleActionRun); n != 1 {
		t.Fatalf("three contained labelled buttons in a row must flag, got %d: %v", n, fs)
	}
	mustNameAll(t, fs, "revise", "approve", "regen")
}

func TestActionRun_CleanWhenBrokenByAnotherWidget(t *testing.T) {
	row := brow("hdr", btn("a", "Revise", theme.ButtonFilled), btn("b", "Approve", theme.ButtonOutlined), inputs.NewLabel("sep", "or"), btn("c", "Regenerate", theme.ButtonOutlined))
	if n := countRule(CheckActionRun(row, "test"), conformance.RuleActionRun); n != 0 {
		t.Errorf("a non-button widget breaks the run, got %d", n)
	}
	col := bcol("col", btn("d", "Revise", theme.ButtonFilled), btn("e", "Approve", theme.ButtonOutlined), btn("f", "Regenerate", theme.ButtonOutlined))
	if n := countRule(CheckActionRun(col, "test"), conformance.RuleActionRun); n != 0 {
		t.Errorf("a vertical column is not a row, got %d", n)
	}
}

func TestActionRun_TextButtonBreaksNoRunButIsNotCounted(t *testing.T) {
	three := brow("r3", btn("a", "Revise", theme.ButtonFilled), btn("t", "Later", theme.ButtonText), btn("b", "Approve", theme.ButtonOutlined))
	if n := countRule(CheckActionRun(three, "test"), conformance.RuleActionRun); n != 0 {
		t.Errorf("a Text button must not be counted in a run, got %d", n)
	}
	four := brow("r4", btn("a", "Revise", theme.ButtonFilled), btn("t", "Later", theme.ButtonText), btn("b", "Approve", theme.ButtonOutlined), btn("c", "Regenerate", theme.ButtonOutlined))
	fs := CheckActionRun(four, "test")
	if n := countRule(fs, conformance.RuleActionRun); n != 1 {
		t.Fatalf("a Text button must not break the run, got %d: %v", n, fs)
	}
	mustNameAll(t, fs, "a, b, c")
}

func TestActionRun_GroupedExempt(t *testing.T) {
	g := inputs.NewButtonGroup("g", theme.ButtonOutlined)
	g.SetLayout(layout.NewHorizontalLayout(0))
	g.AddButton("g1", "Day")
	g.AddButton("g2", "Week")
	g.AddButton("g3", "Month")
	if n := countRule(CheckActionRun(bcol("page", g), "test"), conformance.RuleActionRun); n != 0 {
		t.Errorf("buttons inside a ButtonGroup are exempt, got %d", n)
	}
}

// --- icon-first-action ---

func TestIconFirstAction_AnywhereVerbAloneFlags(t *testing.T) {
	root := bcol("page", inputs.NewLabel("title", "Runs"), btn("reload", "Reload…", theme.ButtonOutlined))
	fs := CheckIconFirstAction(root, "test")
	if n := countRule(fs, conformance.RuleIconFirstAction); n != 1 {
		t.Fatalf("an Anywhere verb alone must flag, got %d: %v", n, fs)
	}
	mustNameAll(t, fs, "reload", "refresh", "Tooltip")
}

func TestIconFirstAction_DenseVerbInTwoButtonFooterClean(t *testing.T) {
	row := brow("ftr", btn("cancel", "Cancel", theme.ButtonText), btn("del", "Delete", theme.ButtonOutlined))
	if n := countRule(CheckIconFirstAction(row, "test"), conformance.RuleIconFirstAction); n != 0 {
		t.Errorf("a Dense verb alone in a two-button footer must not flag, got %d", n)
	}
}

func TestIconFirstAction_DenseVerbInCommandRowFlags(t *testing.T) {
	row := brow("cmds", btn("edit", "Edit", theme.ButtonText), btn("dup", "Duplicate", theme.ButtonText), btn("open", "Open", theme.ButtonText))
	fs := CheckIconFirstAction(row, "test")
	if n := countRule(fs, conformance.RuleIconFirstAction); n != 2 {
		t.Fatalf("Edit and Duplicate in a three-button command row must flag (Open is no verb), got %d: %v", n, fs)
	}
}

func TestIconFirstAction_SoleFilledSaveExempt(t *testing.T) {
	row := brow("cmds", btn("save", "Save", theme.ButtonFilled), btn("edit", "Edit", theme.ButtonText), btn("cancel", "Cancel", theme.ButtonText))
	fs := CheckIconFirstAction(row, "test")
	for _, f := range fs {
		if strings.Contains(f.Message, "button save ") {
			t.Errorf("the sole Filled Save is the region's primary and keeps its label: %q", f.Message)
		}
	}
	if n := countRule(fs, conformance.RuleIconFirstAction); n != 1 {
		t.Errorf("Edit in the command row still flags, got %d: %v", n, fs)
	}
	// Two Filled Saves: neither is the sole primary, so both flag.
	two := brow("cmds2", btn("s1", "Save", theme.ButtonFilled), btn("s2", "Save", theme.ButtonFilled), btn("c", "Cancel", theme.ButtonText))
	if n := countRule(CheckIconFirstAction(two, "test"), conformance.RuleIconFirstAction); n != 2 {
		t.Errorf("a Filled Save that is not the sole Filled sibling is not exempt, got %d", n)
	}
}

func TestIconFirstAction_RepeatedAcrossThreeStampedRows(t *testing.T) {
	stamped := func(n int) *inputs.Container {
		var rows []core.Widget
		for i := 0; i < n; i++ {
			id := string(rune('a' + i))
			rows = append(rows, brow("row-"+id, inputs.NewLabel("name-"+id, "Item"), btn("edit-"+id, "Edit", theme.ButtonText)))
		}
		return bcol("list", rows...)
	}
	if n := countRule(CheckIconFirstAction(stamped(3), "test"), conformance.RuleIconFirstAction); n != 3 {
		t.Errorf("an Edit stamped into three rows is Repeated and must flag in each, got %d", n)
	}
	if n := countRule(CheckIconFirstAction(stamped(2), "test"), conformance.RuleIconFirstAction); n != 0 {
		t.Errorf("two rows are not Repeated (needs two others), got %d", n)
	}
}

func TestIconFirstAction_TabAndNavIgnored(t *testing.T) {
	tab := btn("tab", "Search", theme.ButtonTab)
	nav := btn("nav", "Settings", theme.ButtonNav)
	if n := countRule(CheckIconFirstAction(bcol("page", tab, nav), "test"), conformance.RuleIconFirstAction); n != 0 {
		t.Errorf("Tab- and Nav-variant buttons are not buttons here, got %d", n)
	}
}

func TestIconFirstAction_GroupedExempt(t *testing.T) {
	g := inputs.NewButtonGroup("g", theme.ButtonText)
	g.AddButton("g1", "Search")
	tb := inputs.NewToolbar("tb")
	tb.AddChild(btn("tsearch", "Search", theme.ButtonText))
	if n := countRule(CheckIconFirstAction(bcol("page", g, tb), "test"), conformance.RuleIconFirstAction); n != 0 {
		t.Errorf("grouped buttons are exempt, got %d", n)
	}
}

// --- icon-needs-label ---

func TestIconNeedsLabel_UnknownGlyphFlags(t *testing.T) {
	fs := CheckIconNeedsLabel(bcol("page", iconBtn("launch", "rocket_launch", "Launch")), "test")
	if n := countRule(fs, conformance.RuleIconNeedsLabel); n != 1 {
		t.Fatalf("an unknown glyph on an icon-only button must flag, got %d", n)
	}
	mustNameAll(t, fs, "launch", "rocket_launch")
}

func TestIconNeedsLabel_KnownGlyphClean(t *testing.T) {
	root := bcol("page", iconBtn("more", "more_vert", "More"), iconBtn("del", "delete", "Delete"))
	if n := countRule(CheckIconNeedsLabel(root, "test"), conformance.RuleIconNeedsLabel); n != 0 {
		t.Errorf("known glyphs must not flag, got %d", n)
	}
}

func TestIconNeedsLabel_Exemptions(t *testing.T) {
	g := inputs.NewButtonGroup("fmt", theme.ButtonIcon)
	gb := iconBtn("bold", "format_bold", "Bold")
	g.AddChild(gb)
	check := iconBtn("pin", "push_pin", "Pin")
	check.Checkable = true
	bare := inputs.NewButton("bare", "")
	bare.SetVariant(theme.ButtonIcon)
	labelled := btn("lab", "Launch", theme.ButtonIcon)
	labelled.SetStartIcon("rocket_launch")
	root := bcol("page", g, check, bare, labelled)
	if n := countRule(CheckIconNeedsLabel(root, "test"), conformance.RuleIconNeedsLabel); n != 0 {
		t.Errorf("grouped, Checkable, icon-less and labelled buttons are exempt, got %d: %v", n, CheckIconNeedsLabel(root, "test"))
	}
}

// --- icon-button-tooltip ---

func TestIconButtonTooltip_MissingFlags(t *testing.T) {
	fs := CheckIconButtonTooltip(bcol("page", iconBtn("del", "delete", "")), "test")
	if n := countRule(fs, conformance.RuleIconButtonTooltip); n != 1 {
		t.Fatalf("an icon-only button without Tooltip must flag, got %d", n)
	}
	mustNameBlocking(t, fs, "del", "Tooltip")
}

func TestIconButtonTooltip_IsBlocking(t *testing.T) {
	fs := CheckIconButtonTooltip(bcol("page", iconBtn("del", "delete", "")), "test")
	for _, f := range fs {
		if f.Severity != conformance.Blocking {
			t.Errorf("icon-button-tooltip finding must be Blocking, got %v: %+v", f.Severity, f)
		}
	}
}

func TestIconButtonTooltip_SetClean(t *testing.T) {
	root := bcol("page", iconBtn("del", "delete", "Delete"), btn("save", "Save", theme.ButtonFilled))
	if n := countRule(CheckIconButtonTooltip(root, "test"), conformance.RuleIconButtonTooltip); n != 0 {
		t.Errorf("a tooltipped icon button and a labelled button must not flag, got %d", n)
	}
}

func TestIconButtonTooltip_GroupedNotExempt(t *testing.T) {
	g := inputs.NewButtonGroup("fmt", theme.ButtonIcon)
	g.AddChild(iconBtn("bold", "format_bold", ""))
	if n := countRule(CheckIconButtonTooltip(bcol("page", g), "test"), conformance.RuleIconButtonTooltip); n != 1 {
		t.Errorf("a grouped icon-only button without Tooltip still flags, got %d", n)
	}
}

// --- button-area-budget ---

// pageOf builds a 1000×700 page holding kids.
func pageOf(kids ...core.Widget) *inputs.Container {
	page := bcol("page", kids...)
	page.Base().SetBounds(render.Rect{X: 0, Y: 0, W: DefaultPageW, H: DefaultPageH})
	return page
}

func TestButtonAreaBudget_FlagsOverBudget(t *testing.T) {
	var kids []core.Widget
	for _, id := range []string{"a", "b", "c", "d", "e"} {
		kids = append(kids, btn(id, "Act "+id, theme.ButtonFilled))
	}
	fs := CheckButtonAreaBudget(pageOf(brow("hdr", kids...)), "test")
	if n := countRule(fs, conformance.RuleButtonAreaBudget); n != 1 {
		t.Fatalf("five 100×40 Filled buttons (2.9%%) must flag once, got %d", n)
	}
	mustNameAll(t, fs, "a, b, c, d, e", "2.9%")
}

func TestButtonAreaBudget_CleanUnderBudget(t *testing.T) {
	row := brow("hdr", btn("a", "One", theme.ButtonFilled), btn("b", "Two", theme.ButtonFilled), btn("c", "Three", theme.ButtonFilled), btn("d", "Four", theme.ButtonOutlined))
	if n := countRule(CheckButtonAreaBudget(pageOf(row), "test"), conformance.RuleButtonAreaBudget); n != 0 {
		t.Errorf("three Filled buttons (1.7%%) must not flag, got %d", n)
	}
}

func TestButtonAreaBudget_ZeroPageSkipped(t *testing.T) {
	var kids []core.Widget
	for _, id := range []string{"a", "b", "c", "d", "e"} {
		kids = append(kids, btn(id, "Act "+id, theme.ButtonFilled))
	}
	if fs := CheckButtonAreaBudget(bcol("page", brow("hdr", kids...)), "test"); len(fs) != 0 {
		t.Errorf("a page with zero area must be skipped, got %v", fs)
	}
}

func TestButtonAreaBudget_GroupedExempt(t *testing.T) {
	g := inputs.NewButtonGroup("g", theme.ButtonFilled)
	for _, id := range []string{"a", "b", "c", "d", "e"} {
		g.AddButton(id, "Act "+id).Base().SetBounds(render.Rect{W: 100, H: 40})
	}
	if n := countRule(CheckButtonAreaBudget(pageOf(g), "test"), conformance.RuleButtonAreaBudget); n != 0 {
		t.Errorf("grouped Filled buttons are exempt from the budget, got %d", n)
	}
}
