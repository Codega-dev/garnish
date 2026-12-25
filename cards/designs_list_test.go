package cards

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/garnish/app/designs"
	"example.com/garnish/app/pagedesign"
	"example.com/garnish/internal/testwait"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/predicate"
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

// Page design A then B: a late A result is dropped.
func TestDesignTicketPanel_LateADropped(t *testing.T) {
	theme.SetTheme(themes.Light())
	panel := NewDesignTicketPanel()
	blocked := make(chan struct{})
	var once sync.Once
	panel.BundleForID = func(_ context.Context, id string) (pagedesign.Bundle, bool) {
		if id == "a-1" {
			once.Do(func() { <-blocked })
			return pagedesign.Bundle{Ticket: "a-1", Alts: []pagedesign.Alternative{{ID: "alt1"}}}, true
		}
		return pagedesign.Bundle{Ticket: "b-1", Alts: []pagedesign.Alternative{{ID: "alt1"}}}, true
	}
	panel.DesignBundleFor = func(context.Context, string) (designs.Bundle, bool) { return designs.Bundle{}, false }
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
