package cards

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/designs"
	"example.com/garnish/app/pagedesign"
	"example.com/garnish/internal/testwait"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/predicate"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/selection"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

func listRecord(id, name, designKind, state string) map[string]any {
	return map[string]any{"id": id, "kind": "designs", "designKind": designKind, "name": name,
		"stateId": "s-" + state, "state": map[string]any{"name": state}, "updatedAt": "2026-11-07"}
}

func TestDesignsList_ColumnsAndQuery(t *testing.T) {
	theme.SetTheme(themes.Light())
	list := NewDesignsList()
	tree, _ := core.FindByID(list, "designs-tree").(*inputs.Tree)
	if tree == nil {
		t.Fatal("no designs-tree")
	}
	var titles []string
	for _, c := range tree.Columns() {
		titles = append(titles, c.Title)
	}
	if strings.Join(titles, ",") != "Kind,Name,State" {
		t.Fatalf("columns = %v, want Kind,Name,State", titles)
	}
	if !tree.Columns()[0].HideTitle || tree.Columns()[0].Sizing != inputs.ColumnContent {
		t.Fatal("Kind column must hide its title and be content-sized")
	}
	if tree.Columns()[2].Sizing != inputs.ColumnContent || !tree.Columns()[2].Sortable {
		t.Fatal("State must be content-sized and sortable")
	}
	if tree.Columns()[1].Sizing == inputs.ColumnContent {
		t.Fatal("Name must be the growing column")
	}
	if len(DesignsListDataset.OrderBy) != 1 || DesignsListDataset.OrderBy[0].Field != "updatedAt" || DesignsListDataset.OrderBy[0].Dir != "DESC" {
		t.Fatalf("OrderBy = %+v, want updatedAt DESC", DesignsListDataset.OrderBy)
	}
	for _, f := range DesignsListDataset.Fields() {
		if strings.Contains(strings.ToLower(f), "round") {
			t.Fatalf("dataset field %q names round", f)
		}
	}
	for _, c := range DesignsListDataset.Columns {
		if c.Field == "updatedAt" {
			t.Fatal("there is no Updated column")
		}
	}
	if tree.Selection != selection.Single {
		t.Fatalf("tree selection = %v, want single", tree.Selection)
	}
}

func TestDesignsList_KindFilterOptions(t *testing.T) {
	theme.SetTheme(themes.Light())
	list := NewDesignsList()
	tree, _ := core.FindByID(list, "designs-tree").(*inputs.Tree)
	if !tree.FilterEnabled() {
		t.Fatal("the tree does not report filtering enabled")
	}
	opts := tree.ColumnFilterOptions(0)
	if len(opts) != 3 {
		t.Fatalf("Kind filter options = %v, want exactly page, widget, card", opts)
	}
	for i, want := range []string{"page", "widget", "card"} {
		if opts[i].Value != want || opts[i].Label != want {
			t.Fatalf("Kind filter options = %v, want exactly page, widget, card", opts)
		}
	}
	// The dataset's enum filter source carries the same values.
	for _, c := range DesignsListDataset.Columns {
		if c.Field == "designKind" {
			if c.FilterSource == nil || len(c.FilterSource.EnumValues) != 3 {
				t.Fatalf("designKind filter source = %+v", c.FilterSource)
			}
			for i, want := range []string{"page", "widget", "card"} {
				if c.FilterSource.EnumValues[i] != want {
					t.Fatalf("enum values = %v", c.FilterSource.EnumValues)
				}
			}
		}
	}
}

func TestDesignsList_SavedFilterDropsUpdated(t *testing.T) {
	theme.SetTheme(themes.Light())
	list := NewDesignsList()
	tree, _ := core.FindByID(list, "designs-tree").(*inputs.Tree)
	store := inputs.NewMemorySavedFilterStore()
	store.Save(inputs.SavedFilter{Name: "Old", Query: inputs.TreeQuery{
		Where: predicate.Node{Op: predicate.OpAnd, Args: []predicate.Node{
			{Op: predicate.OpEq, Ref: "Kind", Val: "widget"},
			{Op: predicate.OpGt, Ref: "Updated", Val: "2026-01-01"},
		}},
		Sort: inputs.QuerySort{Field: "Updated", Dir: inputs.SortDesc},
	}}, func(inputs.SavedFilter, error) {})
	tree.SetSavedFilters(withoutRemovedColumns(store))
	saved := tree.SavedFilters()
	if len(saved) != 1 {
		t.Fatalf("saved filters = %d, want 1", len(saved))
	}
	if err := tree.ApplySavedFilter(saved[0].ID); err != nil {
		t.Fatalf("applying the filter failed: %v", err)
	}
	if msg := tree.SavedFilterError(); msg != "" {
		t.Fatalf("saved-filter error: %s", msg)
	}
	q := tree.Query()
	if enc := inputs.EncodeTreeQuery(q); strings.Contains(strings.ToLower(enc), "updated") {
		t.Fatalf("query still names Updated: %s", enc)
	}
	if got := tree.ColumnRule(0); got.Ref != "Kind" || got.Val != "widget" {
		t.Fatalf("the Kind rule did not survive: %+v", got)
	}
	if q.Sort.Dir != inputs.SortNone {
		t.Fatalf("sort on Updated survived: %+v", q.Sort)
	}
	if withoutRemovedColumns(nil) != nil {
		t.Fatal("a nil store must stay nil")
	}
	// Round is still dropped too.
	only := pruneRemovedColumns(inputs.TreeQuery{Where: predicate.Node{Op: predicate.OpEq, Ref: "Round", Val: 1}})
	if !only.Equal(inputs.TreeQuery{}) {
		t.Fatalf("Round-only filter left %+v", only)
	}
}

func TestDesignsList_Publishes(t *testing.T) {
	theme.SetTheme(themes.Light())
	list := NewDesignsList()
	var gotRow map[string]any
	list.SubscribeDesignActivated(func(row map[string]any) { gotRow = row })
	tree, _ := core.FindByID(list, "designs-tree").(*inputs.Tree)
	tree.SetSource(nil)
	tree.SetRoot(&inputs.TreeNode{Expanded: true, Children: []*inputs.TreeNode{
		{Label: "widget", Texts: []string{"widget", "stat-tile", "review"}, Record: listRecord("w-1", "stat-tile", "widget", "review")},
	}})
	// Drive the row handler directly (the tree's click dispatch needs layout).
	list.rowActivated(inputs.RowActivated{Key: "w-1", Node: &inputs.TreeNode{Record: listRecord("w-1", "stat-tile", "widget", "review")}})
	if gotRow == nil || gotRow["id"] != "w-1" {
		t.Fatalf("published row = %v", gotRow)
	}
	newReq := false
	list.SubscribeNewDesignRequested(func() { newReq = true })
	btn, _ := core.FindByID(list, "designs-open-chat").(*inputs.Button)
	btn.TriggerClick()
	if !newReq {
		t.Fatal("New design request not published")
	}
	if btn.IconName != "comment" {
		t.Fatalf("button icon = %q, want comment", btn.IconName)
	}
}

// The saved-filter store is installed under the stable key
// pages.Designs/designs-tree, so filters saved before the list moved into
// the Designer keep working.
func TestDesignsList_SavedFilterStoreInstalled(t *testing.T) {
	var seenScope string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query string         `json:"query"`
			Vars  map[string]any `json:"variables"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if s, ok := req.Vars["scope"].(string); ok {
			seenScope = s
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{
			"viewer":                  map[string]any{"id": "u-viewer"},
			"savedTreeFilterAccess":   map[string]any{"groups": []any{}},
			"savedTreeFilters":        []any{},
			"savedTreeFilterDefaults": []any{},
		}})
	}))
	t.Cleanup(srv.Close)
	if err := appsettings.Save(appsettings.Settings{ServerURL: srv.URL + "/query", APIKey: "test-token"}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = appsettings.Save(appsettings.Settings{}) })
	theme.SetTheme(themes.Light())
	list := NewDesignsList()
	tree, _ := core.FindByID(list, "designs-tree").(*inputs.Tree)
	if tree == nil {
		t.Fatal("no designs-tree")
	}
	if !tree.HasSavedFilterStore() {
		t.Fatal("the designs-tree lost its saved-filter store")
	}
	testwait.Until(t, 5*time.Second, "saved-filter list requested under pages.Designs/designs-tree", func() bool {
		tree.Update()
		return seenScope == "pages.Designs/designs-tree"
	})
	if seenScope != "pages.Designs/designs-tree" {
		t.Fatalf("saved-filter scope = %q, want pages.Designs/designs-tree", seenScope)
	}
}

// The Kind column carries the three value icons, and a laid-out row of each
// kind gets its icon cell.
func TestDesignsList_KindColumnValueIcons(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })
	list := NewDesignsList()
	tree, _ := core.FindByID(list, "designs-tree").(*inputs.Tree)
	if tree == nil {
		t.Fatal("no designs-tree")
	}
	want := []inputs.ValueIcon{
		{Value: "page", Icon: "description"},
		{Value: "widget", Icon: "widgets"},
		{Value: "card", Icon: "label"},
	}
	if tree.Columns()[0].Title != "Kind" {
		t.Fatalf("column 0 = %q, want Kind", tree.Columns()[0].Title)
	}
	got := tree.Columns()[0].ValueIcons
	if len(got) != len(want) {
		t.Fatalf("Kind value icons = %+v, want page/widget/card", got)
	}
	for i := range want {
		if got[i].Value != want[i].Value || got[i].Icon != want[i].Icon {
			t.Fatalf("Kind value icons = %+v, want %+v", got, want)
		}
	}
	tree.SetSource(nil)
	row := func(id, designKind string) *inputs.TreeNode {
		return &inputs.TreeNode{Label: designKind,
			Texts:  []string{designKind, id, "review"},
			Record: listRecord(id, id, designKind, "review")}
	}
	tree.SetRoot(&inputs.TreeNode{Expanded: true, Children: []*inputs.TreeNode{
		row("p-1", "page"), row("w-1", "widget"), row("c-1", "card")}})
	const w, h = 1400, 900
	tree.Measure(render.Constraints{MaxW: w, MaxH: h})
	tree.Layout(render.Rect{W: w, H: h})
	icons := map[string]bool{}
	var walk func(cw core.Widget)
	walk = func(cw core.Widget) {
		if lbl, ok := cw.(*inputs.Label); ok && lbl.IconName != "" {
			icons[lbl.IconName] = true
		}
		for _, ch := range cw.Children() {
			walk(ch)
		}
	}
	walk(tree)
	for _, e := range want {
		if !icons[e.Icon] {
			t.Fatalf("no %q icon cell under the tree, have %v", e.Icon, icons)
		}
		if theme.Active().Icons.Get(e.Icon, theme.Active().Tokens.Space(theme.IconUnitSm)) == nil {
			t.Fatalf("icon %q does not resolve in the active theme", e.Icon)
		}
	}
}

// Page design A then B: a late A result is dropped.
func TestDesignTicketPanel_LateADropped(t *testing.T) {
	theme.SetTheme(themes.Light())
	panel := NewDesignTicketPanel()
	blocked := make(chan struct{})
	var once sync.Once
	panel.SetBundleForID(func(_ context.Context, id string) (pagedesign.Bundle, bool) {
		if id == "a-1" {
			once.Do(func() { <-blocked })
			return pagedesign.Bundle{Ticket: "a-1", Alts: []pagedesign.Alternative{{ID: "alt1"}}}, true
		}
		return pagedesign.Bundle{Ticket: "b-1", Alts: []pagedesign.Alternative{{ID: "alt1"}}}, true
	})
	panel.SetDesignBundleFor(func(context.Context, string) (designs.Bundle, bool) { return designs.Bundle{}, false })
	panel.SetRecordID("a-1")
	panel.SetRecordID("b-1")
	testwait.Until(t, 2*time.Second, "B lands", func() bool {
		panel.Update()
		return panel.Page().TicketID() == "b-1"
	})
	close(blocked)
	testwait.Until(t, 2*time.Second, "A dropped", func() bool {
		panel.Update()
		return panel.Page().TicketID() == "b-1"
	})
	if panel.Page().TicketID() != "b-1" {
		t.Fatalf("late A replaced B: ticket = %q", panel.Page().TicketID())
	}
}
