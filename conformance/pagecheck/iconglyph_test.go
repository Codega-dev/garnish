package pagecheck

import (
	"strings"
	"testing"

	"example.com/garnish/conformance"
	glimcat "github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// withLightTheme runs the test under the default light theme (restoring the
// previous theme after), so theme.Active().KnownIcon answers against the
// shipped icon set rather than a bare unit-test theme.
func withLightTheme(t *testing.T) {
	t.Helper()
	prev := theme.Active()
	t.Cleanup(func() { theme.SetTheme(prev) })
	theme.SetTheme(themes.Light())
}

// iconFixture builds one container holding every icon-carrying widget kind the
// live check handles: a Label, a Button (start icon), a Chip, an Avatar, a
// Badge, a Notice, a TextInput (leading icon), an Accordion and a Tree whose row Icon is
// rowIcon and whose value icon is valueIcon. The tree's root row carries the
// value "bad" so the column's value icon materializes onto its cell.
func iconFixture(icon, rowIcon, valueIcon string) *inputs.Container {
	root := inputs.NewContainer("root")
	root.SetLayout(layout.NewVerticalLayout(0))

	lbl := inputs.NewLabel("lbl", "Name")
	lbl.IconName = icon
	root.AddChild(lbl)

	btn := inputs.NewButton("btn", "Go")
	btn.SetStartIcon(icon)
	root.AddChild(btn)

	chip := inputs.NewChip("chip", "Tag")
	chip.Icon = icon
	root.AddChild(chip)

	av := inputs.NewAvatar("av", "")
	av.Icon = icon
	root.AddChild(av)

	badge := inputs.NewBadge("badge")
	badge.Icon = icon
	root.AddChild(badge)

	nt := inputs.NewNotice("notice", "Title")
	nt.Icon = icon
	root.AddChild(nt)

	ti := inputs.NewTextInput("ti")
	ti.SetLeadingIcon(icon)
	root.AddChild(ti)

	// Column 0 shows the node's Label (and its row Icon); column 1 reads
	// Texts[1], so the value icon lives there.
	tr := inputs.NewTree("tree")
	tr.SetColumns([]inputs.TreeColumn{{Title: "Name"}, {Title: "Status", ValueIcons: []inputs.ValueIcon{
		{Value: "bad", Icon: valueIcon, Color: theme.ColorValue{Token: "Primary"}},
	}}})
	tr.SetRoot(&inputs.TreeNode{Label: "root", Expanded: true, Icon: rowIcon, Texts: []string{"", "bad"}})
	root.AddChild(tr)

	// The Accordion copies IconName onto its header Label when it draws; set
	// the header's copy too, as a drawn page has it, so the test proves the
	// header part does not double-report.
	acc := inputs.NewAccordion("acc", "Section")
	acc.IconName = icon
	acc.Header().IconName = icon
	root.AddChild(acc)

	root.Measure(render.Constraints{MaxW: 800, MaxH: 600})
	root.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
	return root
}

// TestIconUnresolvedFlagsUnknownNames pins the live icon check: a tree with an
// unknown icon on every handled kind yields one finding per widget naming its
// ID — including the Tree, whose row Icon and value icon arrive as Labels
// among its children — while the same tree with "inbox" everywhere yields
// none.
func TestIconUnresolvedFlagsUnknownNames(t *testing.T) {
	withLightTheme(t)

	const unknown = "no_such_icon_xyz"
	const rowUnknown = "no_such_row_icon_xyz"
	const valueUnknown = "no_such_value_icon_xyz"
	got := CheckIconUnresolved(iconFixture(unknown, rowUnknown, valueUnknown), "test")

	for _, w := range []struct{ kind, id string }{
		{"label", "lbl"}, {"button", "btn"}, {"chip", "chip"}, {"avatar", "av"},
		{"badge", "badge"}, {"notice", "notice"}, {"textinput", "ti"}, {"accordion", "acc"},
	} {
		id := w.id
		fs := iconFindingsFor(got, w.kind, id)
		if len(fs) != 1 {
			t.Errorf("want exactly 1 icon-unresolved finding naming %s %q, got %d: %v", w.kind, id, len(fs), got)
			continue
		}
		if fs[0].Rule != conformance.RuleIconUnresolved {
			t.Errorf("finding for %q carries rule %q, want %q", id, fs[0].Rule, conformance.RuleIconUnresolved)
		}
		if fs[0].Severity != conformance.Blocking {
			t.Errorf("icon-unresolved must be Blocking, got %v", fs[0].Severity)
		}
		if !strings.Contains(fs[0].Message, unknown) {
			t.Errorf("finding for %q does not name the unknown icon: %q", id, fs[0].Message)
		}
	}
	// The Tree contributes its row Icon and its value icon. Both unknowns
	// must appear — that is the Label case covering rows and value icons.
	if fs := liveFindings(got, conformance.RuleIconUnresolved, rowUnknown); len(fs) == 0 {
		t.Errorf("no finding for the tree row icon %q (findings: %v)", rowUnknown, got)
	}
	if fs := liveFindings(got, conformance.RuleIconUnresolved, valueUnknown); len(fs) == 0 {
		t.Errorf("no finding for the tree value icon %q (findings: %v)", valueUnknown, got)
	}
	// One finding per use: eight widgets with the shared unknown, plus the
	// tree's row icon and value icon. An owner's icon part (the TextInput
	// adornment, the Accordion header) must not add a second one.
	if n := countRule(got, conformance.RuleIconUnresolved); n != 10 {
		t.Errorf("want 10 icon-unresolved findings (one per use), got %d: %v", n, got)
	}

	clean := CheckIconUnresolved(iconFixture("inbox", "inbox", "inbox"), "test")
	if len(clean) != 0 {
		t.Errorf("the same tree with inbox everywhere must yield no findings, got %v", clean)
	}
}

// laidOut wraps w in a vertical container measured and laid out at 800x600,
// as a built page is when the checks run.
func laidOut(w core.Widget) *inputs.Container {
	root := inputs.NewContainer("root")
	root.SetLayout(layout.NewVerticalLayout(0))
	root.AddChild(w)
	root.Measure(render.Constraints{MaxW: 800, MaxH: 600})
	root.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
	return root
}

// TestIconUnresolvedEmptyState pins the EmptyState case: an unknown Icon, and
// an unknown ActionIcon on a shown action button, each yield exactly one
// finding naming the EmptyState. The EmptyState copies Icon onto its
// "<id>-icon" Label and ActionIcon onto its "<id>-action" Button; the test
// checks the copies are there, so it proves those parts do not report a
// second time.
func TestIconUnresolvedEmptyState(t *testing.T) {
	withLightTheme(t)
	const unknown = "no_such_icon_xyz"

	for _, tc := range []struct {
		name  string
		setup func(e *inputs.EmptyState)
		part  func(e *inputs.EmptyState) string
	}{
		{
			name:  "Icon",
			setup: func(e *inputs.EmptyState) { e.SetIcon(unknown) },
			part: func(e *inputs.EmptyState) string {
				l, _ := core.FindByID(e, e.ID()+"-icon").(*inputs.Label)
				if l == nil {
					return ""
				}
				return l.IconName
			},
		},
		{
			name:  "ActionIcon",
			setup: func(e *inputs.EmptyState) { e.SetAction("Add item", unknown) },
			part: func(e *inputs.EmptyState) string {
				b, _ := core.FindByID(e, e.ID()+"-action").(*inputs.Button)
				if b == nil || !b.IsVisible() {
					return ""
				}
				return b.IconName
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			es := inputs.NewEmptyState("es")
			tc.setup(es)
			root := laidOut(es)
			if got := tc.part(es); got != unknown {
				t.Fatalf("the EmptyState's own part carries %q, want the copied %q — the fixture no longer proves the part is skipped", got, unknown)
			}
			got := CheckIconUnresolved(root, "test")
			if n := countRule(got, conformance.RuleIconUnresolved); n != 1 {
				t.Errorf("want exactly 1 icon-unresolved finding (one per use), got %d: %v", n, got)
			}
			if fs := iconFindingsFor(got, "emptystate", "es"); len(fs) != 1 || !strings.Contains(fs[0].Message, unknown) {
				t.Errorf("want the one finding to name emptystate es and %q, got %v", unknown, got)
			}
		})
	}
}

// TestIconUnresolvedTreeEmptyIcon pins the Tree case: a Tree with EmptyTitle
// set and no rows shows its owned EmptyState, which copies EmptyIcon onto
// its icon Label; an unknown EmptyIcon yields exactly one finding, naming
// the Tree, not a second one from the owned EmptyState or its parts.
func TestIconUnresolvedTreeEmptyIcon(t *testing.T) {
	withLightTheme(t)
	const unknown = "no_such_icon_xyz"

	tr := inputs.NewTree("tr")
	tr.EmptyTitle = "No rows yet"
	tr.EmptyAction = "Add row"
	tr.EmptyIcon = unknown
	root := laidOut(tr)

	es, _ := core.FindByID(tr, "tr-empty").(*inputs.EmptyState)
	if es == nil {
		t.Fatal("the Tree built no owned EmptyState — the fixture no longer shows the empty state")
	}
	shown := false
	for _, c := range tr.Children() {
		if c == core.Widget(es) {
			shown = true
		}
	}
	if !shown {
		t.Fatal("the owned EmptyState is not among the Tree's children — the empty state is not showing")
	}
	if l, _ := core.FindByID(es, "tr-empty-icon").(*inputs.Label); l == nil || l.IconName != unknown {
		t.Fatalf("the owned EmptyState's icon Label does not carry the copied %q — the fixture no longer proves it is skipped", unknown)
	}

	got := CheckIconUnresolved(root, "test")
	if n := countRule(got, conformance.RuleIconUnresolved); n != 1 {
		t.Errorf("want exactly 1 icon-unresolved finding (one per use), got %d: %v", n, got)
	}
	if fs := iconFindingsFor(got, "tree", "tr"); len(fs) != 1 || !strings.Contains(fs[0].Message, unknown) {
		t.Errorf("want the one finding to name tree tr and %q, got %v", unknown, got)
	}
}

// TestIconUnresolvedDefaultEmptyStateAndTree pins the defaults: a
// default-constructed EmptyState (inbox icon, theme.IconAdd action icon) and
// a default-constructed Tree (inbox EmptyIcon) yield no finding.
func TestIconUnresolvedDefaultEmptyStateAndTree(t *testing.T) {
	withLightTheme(t)
	for _, w := range []core.Widget{inputs.NewEmptyState("es"), inputs.NewTree("tr")} {
		if got := CheckIconUnresolved(laidOut(w), "test"); len(got) != 0 {
			t.Errorf("a default %T must yield no icon-unresolved finding, got %v", w, got)
		}
	}
}

// TestIconUnresolvedBareThemeUsesShippedSet pins the headless case: with the
// bare zero Theme (no icon provider, as cmd/redesign-gate and the page sweeps
// run) names are judged against the shipped set, so a real name ("add",
// "refresh") passes and an unknown one is still flagged.
func TestIconUnresolvedBareThemeUsesShippedSet(t *testing.T) {
	prev := theme.Active()
	t.Cleanup(func() { theme.SetTheme(prev) })
	theme.SetTheme(&theme.Theme{})

	root := inputs.NewContainer("root")
	root.SetLayout(layout.NewVerticalLayout(0))
	for _, b := range []struct{ id, icon string }{{"b-add", "add"}, {"b-refresh", "refresh"}, {"b-bad", "no_such_icon_xyz"}} {
		btn := inputs.NewButton(b.id, "Go")
		btn.SetStartIcon(b.icon)
		root.AddChild(btn)
	}
	got := CheckIconUnresolved(root, "test")
	if len(got) != 1 || len(iconFindingsFor(got, "button", "b-bad")) != 1 {
		t.Errorf("want exactly the b-bad finding under a bare theme, got %v", got)
	}
}

// iconFindingsFor returns the icon-unresolved findings whose message opens
// with "<kind> <id> names icon" — an exact owner match, where a substring
// match on a short ID ("av", "ti") would also hit the message's own words.
func iconFindingsFor(fs []conformance.Finding, kind, id string) []conformance.Finding {
	var out []conformance.Finding
	prefix := kind + " " + id + " names icon "
	for _, f := range fs {
		if f.Rule == conformance.RuleIconUnresolved && strings.HasPrefix(f.Message, prefix) {
			out = append(out, f)
		}
	}
	return out
}

// TestUndrawableTextFlagsTofu pins the live text check: a Label, a Button, an
// Avatar and a Tree column carrying a rune neither the UI font nor its
// fallback can draw (U+2709, U+25BE and two Private Use code points) are
// flagged with the right rune, while covered text ("→ ok", "×") is not.
// Runes the fallback font covers are drawable too: "⊖" flags nothing.
func TestUndrawableTextFlagsTofu(t *testing.T) {
	withLightTheme(t)

	root := inputs.NewContainer("root")
	root.SetLayout(layout.NewVerticalLayout(0))
	root.AddChild(inputs.NewLabel("lbl", "✉ hi"))
	root.AddChild(inputs.NewButton("btn", "▾"))
	root.AddChild(inputs.NewAvatar("av", "\uE000"))
	root.AddChild(inputs.NewLabel("ok1", "→ ok"))
	root.AddChild(inputs.NewButton("ok2", "×"))
	root.AddChild(inputs.NewLabel("ok3", "⊖"))
	tr := inputs.NewTree("tree")
	tr.SetColumns([]inputs.TreeColumn{{Title: "\uE001"}})
	root.AddChild(tr)
	root.Measure(render.Constraints{MaxW: 800, MaxH: 600})
	root.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})

	got := CheckUndrawableText(root, "test")
	for _, tc := range []struct {
		id   string
		r    rune
		kind string
	}{
		{"lbl", '✉', "label"},
		{"btn", '▾', "button"},
		{"av", '\uE000', "avatar"},
		{"tree", '\uE001', "tree column"},
	} {
		fs := liveFindings(got, conformance.RuleUndrawableText, tc.id)
		if len(fs) != 1 {
			t.Errorf("want exactly 1 undrawable-text finding naming %q, got %d: %v", tc.id, len(fs), got)
			continue
		}
		if fs[0].Rule != conformance.RuleUndrawableText {
			t.Errorf("finding for %q carries rule %q, want %q", tc.id, fs[0].Rule, conformance.RuleUndrawableText)
		}
		if fs[0].Severity != conformance.Blocking {
			t.Errorf("undrawable-text must be Blocking, got %v", fs[0].Severity)
		}
		if !strings.Contains(fs[0].Message, string(tc.r)) || !strings.Contains(fs[0].Message, "U+") {
			t.Errorf("finding for %q does not name the rune %c: %q", tc.id, tc.r, fs[0].Message)
		}
		if !strings.Contains(fs[0].Message, tc.kind) {
			t.Errorf("finding for %q does not name its kind %q: %q", tc.id, tc.kind, fs[0].Message)
		}
	}
	for _, id := range []string{"ok1", "ok2", "ok3"} {
		if fs := liveFindings(got, conformance.RuleUndrawableText, id); len(fs) != 0 {
			t.Errorf("covered text %q must not flag, got %v", id, fs)
		}
	}
}

// TestIconRuleCoversCatalogIconWidgets pins the icon switch to the catalog:
// the set of glimmer catalog widgets with a FieldIcon field (from glimmer's
// catalog.All()) must equal the directly handled set (iconCheckedCatalogNames,
// next to the switch) plus the empty-state owners handled by the single
// generic empty-owner rule (every entry with an EmptyIcon FieldIcon field),
// so a widget that gains or loses an icon field fails here, not in a render.
func TestIconRuleCoversCatalogIconWidgets(t *testing.T) {
	haveDirect := map[string]bool{}
	haveEmpty := map[string]bool{}
	for _, w := range glimcat.All() {
		isEmptyOwner := false
		if spec, ok := w.LookupField("EmptyIcon"); ok && spec.Type == glimcat.FieldIcon {
			isEmptyOwner = true
		}
		for _, specs := range [][]glimcat.FieldSpec{w.Fields, w.Features, w.Style} {
			for _, fs := range specs {
				if fs.Type == glimcat.FieldIcon {
					if isEmptyOwner {
						haveEmpty[w.Name] = true
					} else {
						haveDirect[w.Name] = true
					}
				}
			}
		}
	}
	want := map[string]bool{}
	for _, n := range iconCheckedCatalogNames {
		want[n] = true
		if !haveDirect[n] {
			t.Errorf("icon check handles %q, but the catalog has no direct FieldIcon field on it — remove it from iconCheckedCatalogNames", n)
		}
	}
	for n := range haveDirect {
		if !want[n] {
			t.Errorf("catalog widget %q has a FieldIcon field the icon check does not handle — extend CheckIconUnresolved and iconCheckedCatalogNames", n)
		}
	}
	// Every EmptyIcon owner must be covered by the generic empty-owner rule:
	// collectEmptyOwnerEntries must name exactly those catalog entries.
	gotEmpty := map[string]bool{}
	for _, en := range collectEmptyOwnerEntries() {
		gotEmpty[en.name] = true
	}
	for n := range haveEmpty {
		if !gotEmpty[n] {
			t.Errorf("catalog widget %q carries EmptyIcon but the generic empty-owner rule does not cover it", n)
		}
	}
	for n := range gotEmpty {
		if !haveEmpty[n] {
			t.Errorf("generic empty-owner rule covers %q, but the catalog has no EmptyIcon field on it", n)
		}
	}
	if len(haveEmpty) == 0 {
		t.Error("expected catalog widgets with an EmptyIcon field (the empty-state owners)")
	}
}

// TestOwnPartsNotDoubleCounted pins the no-double-report contract: a Button
// with an undrawable label yields exactly one finding — the Button's own
// Label part is already marked own chrome by visitManaged.
func TestOwnPartsNotDoubleCounted(t *testing.T) {
	withLightTheme(t)

	root := inputs.NewContainer("root")
	root.SetLayout(layout.NewVerticalLayout(0))
	root.AddChild(inputs.NewButton("btn", "✉ hi"))
	root.Measure(render.Constraints{MaxW: 800, MaxH: 600})
	root.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})

	got := CheckUndrawableText(root, "test")
	if len(got) != 1 {
		t.Fatalf("want exactly 1 finding for a button with an undrawable label, got %d: %v", len(got), got)
	}
	if !strings.Contains(got[0].Message, "btn") {
		t.Errorf("the single finding must name the button, got %q", got[0].Message)
	}
}

// TestLiveIconChecksRunInCheckTree pins the wiring: both checks run as part
// of the page pipeline, in document mode and in live mode.
func TestLiveIconChecksRunInCheckTree(t *testing.T) {
	withLightTheme(t)

	bad := iconFixture("no_such_icon_xyz", "no_such_row_icon_xyz", "no_such_value_icon_xyz")
	for _, live := range []bool{false, true} {
		got := checkTree(bad, "test", 800, 600, live)
		if n := countRule(got, conformance.RuleIconUnresolved); n == 0 {
			t.Errorf("live=%v: checkTree reports no icon-unresolved finding — the check is not wired in", live)
		}
	}

	tofu := inputs.NewContainer("tofu")
	tofu.SetLayout(layout.NewVerticalLayout(0))
	tofu.AddChild(inputs.NewLabel("tofulbl", "✉ hi"))
	for _, live := range []bool{false, true} {
		got := checkTree(tofu, "test", 800, 600, live)
		if n := countRule(got, conformance.RuleUndrawableText); n == 0 {
			t.Errorf("live=%v: checkTree reports no undrawable-text finding — the check is not wired in", live)
		}
	}
}

// TestIconUnresolvedFAB pins the FAB case: an unknown IconName yields exactly
// one finding naming the FAB, and a known name yields none.
func TestIconUnresolvedFAB(t *testing.T) {
	withLightTheme(t)
	const unknown = "no_such_icon_xyz"

	fab := inputs.NewFAB("fab", unknown)
	got := CheckIconUnresolved(laidOut(fab), "test")
	if n := countRule(got, conformance.RuleIconUnresolved); n != 1 {
		t.Errorf("want exactly 1 icon-unresolved finding for FAB, got %d: %v", n, got)
	}
	if fs := iconFindingsFor(got, "fab", "fab"); len(fs) != 1 || !strings.Contains(fs[0].Message, unknown) {
		t.Errorf("want the one finding to name fab fab and %q, got %v", unknown, got)
	}

	clean := inputs.NewFAB("fabclean", "inbox")
	if got := CheckIconUnresolved(laidOut(clean), "test"); len(got) != 0 {
		t.Errorf("a FAB with a known icon must yield no finding, got %v", got)
	}
}

// TestIconUnresolvedLink pins the Link case: an unknown IconName yields exactly
// one finding naming the Link, and a known name yields none.
func TestIconUnresolvedLink(t *testing.T) {
	withLightTheme(t)
	const unknown = "no_such_icon_xyz"

	link := inputs.NewLink("link", "Go")
	link.IconName = unknown
	got := CheckIconUnresolved(laidOut(link), "test")
	if n := countRule(got, conformance.RuleIconUnresolved); n != 1 {
		t.Errorf("want exactly 1 icon-unresolved finding for Link, got %d: %v", n, got)
	}
	if fs := iconFindingsFor(got, "link", "link"); len(fs) != 1 || !strings.Contains(fs[0].Message, unknown) {
		t.Errorf("want the one finding to name link link and %q, got %v", unknown, got)
	}

	clean := inputs.NewLink("linkclean", "Go")
	clean.IconName = "inbox"
	if got := CheckIconUnresolved(laidOut(clean), "test"); len(got) != 0 {
		t.Errorf("a Link with a known icon must yield no finding, got %v", got)
	}
}

// TestIconUnresolvedRecordButton pins the RecordButton case: an unknown
// IconName yields exactly one finding naming the RecordButton, and a known
// name yields none.
func TestIconUnresolvedRecordButton(t *testing.T) {
	withLightTheme(t)
	const unknown = "no_such_icon_xyz"

	rb := inputs.NewRecordButton("rb")
	rb.IconName = unknown
	got := CheckIconUnresolved(laidOut(rb), "test")
	if n := countRule(got, conformance.RuleIconUnresolved); n != 1 {
		t.Errorf("want exactly 1 icon-unresolved finding for RecordButton, got %d: %v", n, got)
	}
	if fs := iconFindingsFor(got, "recordbutton", "rb"); len(fs) != 1 || !strings.Contains(fs[0].Message, unknown) {
		t.Errorf("want the one finding to name recordbutton rb and %q, got %v", unknown, got)
	}

	clean := inputs.NewRecordButton("rbclean")
	clean.IconName = "inbox"
	if got := CheckIconUnresolved(laidOut(clean), "test"); len(got) != 0 {
		t.Errorf("a RecordButton with a known icon must yield no finding, got %v", got)
	}
}
