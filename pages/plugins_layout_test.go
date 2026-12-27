package pages

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

func newPluginsForLayout(t *testing.T) *Plugins {
	t.Helper()
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })
	return unmountAtEnd(t, NewPlugins())
}

// A 30-field cached schema builds a complete form: with 26+ fields the form
// footer (Save) used to sit below the viewport, unreachable, and settings
// would read as broken. The roster list itself is designer-owned now.
func TestDetailFormBuildsThirtyFields(t *testing.T) {
	p := newPluginsForLayout(t)

	// A row carrying a 30-field cached schema, as a post-restart describe
	// delivers after a schema-growing plugin update.
	fields := make([]map[string]any, 0, 30)
	values := map[string]any{}
	for i := 0; i < 30; i++ {
		name := fmt.Sprintf("MCI_FIELD_%02d", i)
		fields = append(fields, map[string]any{"name": name, "label": name, "type": "string"})
		values[name] = "v"
	}
	schema, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	deliverRow(p, map[string]any{
		"name": "mci", "version": "0.1.0", "connected": true,
		"configSchema": string(schema), "config": values,
	})

	if p.selected != "mci" {
		t.Fatalf("selected = %q, want the delivery auto-selected", p.selected)
	}
	// The form pages one row per field from the property grid's source:
	// the roster list itself is designer-owned now, and the grid owns the rows.
	grid, _ := core.FindByID(p.detForm, p.detForm.ID()+"-grid").(*inputs.PropertyGrid)
	if grid == nil {
		t.Fatal("property grid missing")
	}
	var n int
	grid.Source().Page("", 0, 0, func(page data.Page[inputs.PropertyRow], err error) {
		if err == nil {
			n = len(page.Items)
		}
	})
	if n != 30 {
		t.Errorf("form paged %d rows for 30 fields, want one row per field", n)
	}
}

// The roster and the detail column fill the page, one inset in from its
// edges. Opened in the shell — not hand-built — because both halves of the
// reported defect lived in how the shell hosts the page:
//
//   - the rail's wrapper and the page's own split were both padded
//     containers, so the roster sat two insets (32px) in from the rail and
//     the top, which read as wasted space;
//   - the page root never asked to stretch, so the wrapper gave it its
//     natural height and the roster's frame stopped partway down the window
//     while the detail beside it looked full height.
//
// pluginsRailIndex returns the rail entry hosting the Plugins page.
func pluginsRailIndex(t *testing.T, rail *inputs.AppShell) int {
	t.Helper()
	for i := 0; i < rail.PageCount(); i++ {
		if p := rail.PageAt(i); p != nil && core.FindByID(p, "plugins") != nil {
			return i
		}
	}
	t.Fatal("no rail page hosts the Plugins page")
	return -1
}

// checkPluginsRosterFills asserts the roster and detail columns fill the page.
func checkPluginsRosterFills(t *testing.T, rail *inputs.AppShell, idx int, inset int) {
	t.Helper()
	slot := rail.PageAt(idx).Bounds()
	tree, _ := core.FindByID(rail.PageAt(idx), "Tree1").(*inputs.Tree)
	detail, _ := core.FindByID(rail.PageAt(idx), "PluginDetail").(*inputs.Container)
	if tree == nil || detail == nil {
		t.Fatalf("Tree1 = %v, PluginDetail = %v; want both in the page", tree, detail)
	}
	tb, db := tree.Bounds(), detail.Bounds()

	if got, want := tb.X-slot.X, inset; got != want {
		t.Errorf("roster sits %dpx in from the page's left edge, want one inset (%d)", got, want)
	}
	head := core.FindByID(rail.PageAt(idx), "pluginsHead").Base().Bounds()
	requests := core.FindByID(rail.PageAt(idx), "accessRequestsBtn").Base().Bounds()
	if got, want := requests.Y-slot.Y, inset; got != want {
		t.Errorf("the page's head row sits %dpx below its top edge, want one inset (%d)", got, want)
	}
	if got, want := tb.Y-head.Bottom(), theme.Active().Tokens.Space(theme.GapUnitDefault); got != want {
		t.Errorf("roster sits %dpx below the head row, want one gap (%d)", got, want)
	}
	if got, want := slot.Bottom()-tb.Bottom(), inset; got != want {
		t.Errorf("roster stops %dpx short of the page's bottom edge, want one inset (%d): it must fill the height", got, want)
	}
	// One paper under the whole page: a head row outside it shows as a darker
	// band against the shell.
	paper := core.FindByID(rail.PageAt(idx), "pluginsBody").Base().Bounds()
	if paper != slot {
		t.Errorf("the page's surface covers %+v, want the whole page %+v", paper, slot)
	}
	if tb.Y != db.Y || tb.Bottom() != db.Bottom() {
		t.Errorf("roster spans y=%d..%d, detail y=%d..%d; want both columns the same height", tb.Y, tb.Bottom(), db.Y, db.Bottom())
	}
	if got, want := slot.Right()-db.Right(), inset; got != want {
		t.Errorf("detail stops %dpx short of the page's right edge, want one inset (%d)", got, want)
	}
}

// TestPluginsPage_RosterFillsThePage opens a fresh shell per size, catching
// pages that lay out differently when first opened at a size than after a
// resize. Under -short it is skipped and
// TestPluginsPage_RosterFillsThePageSharedShell is the stand-in.
func TestPluginsPage_RosterFillsThePage(t *testing.T) {
	if testing.Short() {
		t.Skip("TestPluginsPage_RosterFillsThePage opens a fresh shell per size and is full-tier only; " +
			"under -short TestPluginsPage_RosterFillsThePageSharedShell keeps the promise: the same three " +
			"sizes, the same subtests and the same roster-fills assertions on one shared shell")
	}
	theme.SetTheme(themes.Light())
	inset := theme.Active().Tokens.Space(4)
	sizes := []render.Rect{{W: 1000, H: 700}, {W: 1400, H: 1010}, {W: 1920, H: 1080}}
	for _, size := range sizes {
		t.Run(fmt.Sprintf("%dx%d", size.W, size.H), func(t *testing.T) {
			f := newFakeOmni(t, smokeDSL)
			useFakeOmni(t, f)

			shell := newTestShell(t)
			mw := newTestWindow(t, shell)
			mw.MeasureAndLayout(size.W, size.H)
			rail := mainShellOf(t, shell)
			idx := pluginsRailIndex(t, rail)
			rail.Select(idx)
			pump(mw, size, 20)

			checkPluginsRosterFills(t, rail, idx, inset)
		})
	}
}

// TestPluginsPage_RosterFillsThePageSharedShell is the -short stand-in of
// TestPluginsPage_RosterFillsThePage: one shared shell across all sizes, with
// the same subtests and assertions as the full tier.
func TestPluginsPage_RosterFillsThePageSharedShell(t *testing.T) {
	theme.SetTheme(themes.Light())
	inset := theme.Active().Tokens.Space(4)
	sizes := []render.Rect{{W: 1000, H: 700}, {W: 1400, H: 1010}, {W: 1920, H: 1080}}
	f := newFakeOmni(t, smokeDSL)
	useFakeOmni(t, f)

	shell := newTestShell(t)
	mw := newTestWindow(t, shell)
	rail := mainShellOf(t, shell)
	idx := pluginsRailIndex(t, rail)
	for _, size := range sizes {
		t.Run(fmt.Sprintf("%dx%d", size.W, size.H), func(t *testing.T) {
			mw.MeasureAndLayout(size.W, size.H)
			rail.Select(idx)
			pump(mw, size, 20)

			checkPluginsRosterFills(t, rail, idx, inset)
		})
	}
}
