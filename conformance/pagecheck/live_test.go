package pagecheck

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/cards"
	"example.com/garnish/conformance"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
)

// liveFindings returns the findings in fs with the given rule whose message
// names id.
func liveFindings(fs []conformance.Finding, rule, id string) []conformance.Finding {
	var out []conformance.Finding
	for _, f := range fs {
		if f.Rule == rule && strings.Contains(f.Message, id) {
			out = append(out, f)
		}
	}
	return out
}

// labelIDByText finds the first *inputs.Label under root with the given
// text, or "".
func labelIDByText(root core.Widget, text string) string {
	id := ""
	walkAll(root, func(w core.Widget) {
		if id != "" {
			return
		}
		if l, ok := w.(*inputs.Label); ok && l.Text == text {
			id = l.ID()
		}
	})
	return id
}

// TestCheckWidgetJudgesKanbanTileTitles pins the live-mode own-part rule: a
// Kanban built by its own constructor with real rows has its own labels
// judged. A lane title wider than its lane is a single-line own part, so
// CheckWidget reports it, while the same tree through the document-mode
// CheckTextTruncation reports nothing for it (the exemption for designer
// placeholder rows it bypasses). Tile titles are judged too and are clean:
// since Plan 672 a title wraps in the tile's head row, so the long card's
// title takes a second line instead of clipping, and the short one fits.
func TestCheckWidgetJudgesKanbanTileTitles(t *testing.T) {
	longTitle := strings.Repeat("0123456789", 6) // 60 characters
	const shortTitle = "Fix typo"
	longLane := "To Do " + longTitle
	kb := inputs.NewKanban("kb")
	kb.SetColumns([]inputs.KanbanColumn{{Key: "todo", Title: longLane}})
	kb.SetSource(inputs.NewKanbanSliceSource(
		inputs.KanbanCard{Column: "todo", Title: shortTitle},
		inputs.KanbanCard{Column: "todo", Title: longTitle},
	))

	got := CheckWidget(kb, "kb.glimmer.go", 360, 600)

	laneID := labelIDByText(kb, longLane)
	if laneID == "" {
		t.Fatal("long lane title label not found under the kanban")
	}
	longID := labelIDByText(kb, longTitle)
	if longID == "" {
		t.Fatal("long card title label not found under the kanban")
	}
	shortID := labelIDByText(kb, shortTitle)
	if shortID == "" {
		t.Fatal("short card title label not found under the kanban")
	}
	if fs := liveFindings(got, conformance.RuleTextTruncation, laneID); len(fs) == 0 {
		t.Errorf("CheckWidget reported no text-truncation finding for the long lane title %q (findings: %v)", laneID, got)
	}
	for _, f := range CheckTextTruncation(kb, "kb.glimmer.go") {
		if strings.Contains(f.Message, laneID) {
			t.Errorf("document-mode CheckTextTruncation judged own part %q — the placeholder exemption must stay: %q", laneID, f.Message)
		}
	}
	for _, id := range []string{longID, shortID} {
		if fs := liveFindings(got, conformance.RuleTextTruncation, id); len(fs) != 0 {
			t.Errorf("CheckWidget flagged the card title %q, want none (tile titles wrap): %v", id, fs)
		}
	}
}

// TestOwnPartsStayExemptInDocumentMode guards the refactor: CheckDocument on
// a minimal document holding a Kanban still reports no tile label — preview
// rows remain exempt. The materialize sanity check below keeps the test
// honest: a document that fails to build yields nil findings either way.
func TestOwnPartsStayExemptInDocumentMode(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc := &models.Document{Root: models.NodeJSON{Type: "Kanban", ID: "kb"}}

	root := cards.Materialize(reg, doc)
	if root == nil {
		t.Fatal("Materialize(minimal kanban document) returned nil — the document does not build")
	}
	defer unmount(root)

	for _, f := range CheckDocument(reg, doc, "kb.glimmer.go", 360, 600) {
		if f.Rule == conformance.RuleTextTruncation && strings.Contains(f.Message, "label kb.") {
			t.Errorf("document mode judged a kanban own part: %q", f.Message)
		}
	}
}

// twoTabTree builds a TabView whose second tab holds an 80-character label
// inside a 120px-wide fixed container, plus an always-visible label with the
// same truncation shape. The second tab's finding only exists while that
// tab is selected; the always-visible one exists in every state.
func twoTabTree() (*inputs.Container, *inputs.TabView) {
	root := inputs.NewContainer("root")
	root.SetLayout(layout.NewVerticalLayout(0))
	tv := inputs.NewTabView("tv")
	root.AddChild(tv)
	tv.AddTab("First", inputs.NewLabel("first-label", "First tab content is short"))
	second := inputs.NewContainer("second")
	second.SetFixedSize(120, 0)
	second.SetLayout(layout.NewVerticalLayout(0))
	second.AddChild(inputs.NewLabel("second-label", strings.Repeat("S", 80)))
	tv.AddTab("Second", second)
	always := inputs.NewContainer("always")
	always.SetFixedSize(120, 0)
	always.SetLayout(layout.NewVerticalLayout(0))
	always.AddChild(inputs.NewLabel("always-label", strings.Repeat("A", 80)))
	root.AddChild(always)
	return root, tv
}

// TestCheckHiddenTabsAreChecked pins state coverage: the hidden second tab's
// truncated label is reported with a (tab "Second") suffix, the original
// selection is restored, and a finding present on every state is reported
// once.
func TestCheckHiddenTabsAreChecked(t *testing.T) {
	root, tv := twoTabTree()
	orig := tv.Active()

	got := CheckWidget(root, "tabs.glimmer.go", 600, 400)

	tagged := false
	for _, f := range liveFindings(got, conformance.RuleTextTruncation, "second-label") {
		tagged = true
		if !strings.Contains(f.Message, `(tab "Second")`) {
			t.Errorf("hidden-tab finding carries no state tag: %q", f.Message)
		}
	}
	if !tagged {
		t.Errorf("no text-truncation finding for the hidden second tab (findings: %v)", got)
	}
	if tv.Active() != orig {
		t.Errorf("CheckWidget left tab %d active, want original selection %d", tv.Active(), orig)
	}
	if fs := liveFindings(got, conformance.RuleTextTruncation, "always-label"); len(fs) != 1 {
		t.Errorf("always-visible label reported %d times, want exactly once (dedup): %v", len(fs), fs)
	}
}

// TestCheckGlimmerFileVisitsEveryTab writes the same two-tab structure as a
// .glimmer.go file and runs the document pipeline: the hidden tab's finding
// appears there too.
func TestCheckGlimmerFileVisitsEveryTab(t *testing.T) {
	dir := t.TempDir()
	src := `package widgets

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

func (p *P) Build() {
	p.SetLayout(layout.NewVerticalLayout(0))
	tv := inputs.NewTabView("tv")
	p.AddChild(tv)
	first := inputs.NewLabel("first-label", "First")
	tv.AddTab("First", first)
	second := inputs.NewContainer("second")
	second.SetFixedSize(120, 0)
	second.SetLayout(layout.NewVerticalLayout(0))
	second_label := inputs.NewLabel("second-label", "` + strings.Repeat("S", 80) + `")
	second.AddChild(second_label)
	tv.AddTab("Second", second)
}
`
	path := filepath.Join(dir, "tabs.glimmer.go")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	findings, err := CheckGlimmerFile(path, 600, 400)
	if err != nil {
		t.Fatalf("CheckGlimmerFile: %v", err)
	}
	tagged := false
	for _, f := range liveFindings(findings, conformance.RuleTextTruncation, "second-label") {
		tagged = true
		if !strings.Contains(f.Message, `(tab "Second")`) {
			t.Errorf("hidden-tab finding carries no state tag: %q", f.Message)
		}
	}
	if !tagged {
		t.Errorf("no text-truncation finding for the hidden second tab (findings: %v)", findings)
	}
}

// snapshotBounds records every visible widget's bounds by id, following
// Children only — the default state's tree. Hidden pages are deliberately
// excluded: Select zeroes the outgoing page's own bounds but not its
// subtree's (StackedWidget semantics), so a hidden page's children keep
// stale bounds until their page is shown again. What must not change is the
// default state's visible tree.
func snapshotBounds(root core.Widget) map[string]render.Rect {
	m := map[string]render.Rect{}
	var walk func(w core.Widget)
	walk = func(w core.Widget) {
		if w == nil {
			return
		}
		m[w.ID()] = w.Bounds()
		for _, c := range w.Children() {
			walk(c)
		}
	}
	walk(root)
	return m
}

// TestLiveCheckDoesNotMutateTheTree pins the eachState restore contract: the
// tree's bounds before and after CheckWidget are identical for the default
// state.
func TestLiveCheckDoesNotMutateTheTree(t *testing.T) {
	root, _ := twoTabTree()
	root.Measure(render.Constraints{MaxW: 600, MaxH: 400})
	root.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})
	before := snapshotBounds(root)
	_ = CheckWidget(root, "tabs.glimmer.go", 600, 400)
	after := snapshotBounds(root)
	if !reflect.DeepEqual(before, after) {
		t.Errorf("bounds changed by CheckWidget")
		for id, b := range before {
			if a, ok := after[id]; !ok || a != b {
				t.Errorf("widget %q: before %v, after %v", id, b, a)
			}
		}
	}
}
