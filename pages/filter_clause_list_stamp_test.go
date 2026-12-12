package pages

import (
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestFilterClauseHostStampsRows pins the Filter step's clause host: one row
// per editable clause in sorted order, the derived widgets and the trailing
// labels after the rows, the caption hidden while fields are present, and the
// none/empty captions carrying the host back to zero children (the trailing
// label excepted under no fields).
func TestFilterClauseHostStampsRows(t *testing.T) {
	env := cards.BindEnv{
		Dataset: func() *models.Dataset { return nil },
		Columns: func(string) []string { return nil },
	}
	p := cards.NewBindFilterPanel(env)
	host := p.ClausesHost()
	caption := p.ClausesCaption()
	addBtn := p.AddButton()
	if host == nil || caption == nil || addBtn == nil {
		t.Fatal("the filter panel must declare its clauses host, caption and add button")
	}

	const noneCap = "Pick a data source first."
	const emptyCap = "This source declares no filterable fields."
	fields := []string{"title", "priority", "state"}
	sync := func(ds *models.Dataset) []*filterClauseRow {
		rows, _ := syncFilterClauseRows(ds, fields, nil, textMeta, func() {}, func(*filterClauseRow) {}, "fl")
		return rows
	}
	var count int
	stamp := func(rows []*filterClauseRow, derived []core.Widget, dsNil, noFields bool, trailing ...*inputs.Label) {
		rebuildFilterClauseHost(host, caption, addBtn, rows, derived, dsNil, noFields,
			func(n int) { count = n }, noneCap, emptyCap, trailing...)
	}

	ds := &models.Dataset{Filter: map[string]models.Ref{
		"title":    {Kind: models.RefKindConstant, Source: "abc", Op: models.OpEq},
		"priority": {Kind: models.RefKindConstant, Source: "high", Op: models.OpEq},
		"state":    {Kind: models.RefKindConstant, Source: "open", Op: models.OpEq},
	}}
	rows := sync(ds)
	if len(rows) != 3 {
		t.Fatalf("rows = %d, want 3", len(rows))
	}
	stamp(rows, nil, false, false)
	kids := host.Children()
	if len(kids) != 3 {
		t.Fatalf("host children = %d, want 3", len(kids))
	}
	// Sorted clause order: priority, state, title.
	for i := range rows {
		if kids[i] != core.Widget(rows[i]) {
			t.Errorf("child %d = %q, want clause row %q", i, kids[i].ID(), rows[i].ID())
		}
	}
	if caption.IsVisible() {
		t.Error("the caption must hide while fields are present")
	}
	if !addBtn.IsVisible() {
		t.Error("the add button must show while fields are present")
	}

	derived := inputs.NewLabel("fl-derived", "derived")
	trail := inputs.NewLabel("fl-trail", "trailing")
	stamp(rows, []core.Widget{derived}, false, false, trail)
	kids = host.Children()
	if len(kids) != 5 {
		t.Fatalf("host children = %d, want 5 (rows, derived, trailing)", len(kids))
	}
	for i := range rows {
		if kids[i] != core.Widget(rows[i]) {
			t.Errorf("child %d = %q, want clause row %q", i, kids[i].ID(), rows[i].ID())
		}
	}
	if kids[3] != core.Widget(derived) || kids[4] != core.Widget(trail) {
		t.Error("the derived widget and the trailing label must follow the rows in order")
	}

	one := sync(&models.Dataset{Filter: map[string]models.Ref{
		"title": {Kind: models.RefKindConstant, Source: "abc", Op: models.OpEq},
	}})
	if len(one) != 1 {
		t.Fatalf("rows = %d, want 1", len(one))
	}
	stamp(one, nil, false, false)
	if kids := host.Children(); len(kids) != 1 || kids[0] != core.Widget(one[0]) {
		t.Errorf("one clause must stamp one row, got %d children", len(kids))
	}

	stamp(nil, nil, true, false)
	if kids := host.Children(); len(kids) != 0 {
		t.Errorf("a nil dataset must leave the host childless, got %d", len(kids))
	}
	if !caption.IsVisible() || caption.Text != noneCap {
		t.Errorf("the none caption must show: visible=%v text=%q", caption.IsVisible(), caption.Text)
	}
	if count != -1 {
		t.Errorf("count = %d, want -1 with no dataset", count)
	}

	stamp(rows, nil, false, true, trail)
	kids = host.Children()
	if len(kids) != 1 || kids[0] != core.Widget(trail) {
		t.Fatalf("no fields must stamp only the trailing label, got %d children", len(kids))
	}
	if !caption.IsVisible() || caption.Text != emptyCap {
		t.Errorf("the empty caption must show: visible=%v text=%q", caption.IsVisible(), caption.Text)
	}
	if count != -1 {
		t.Errorf("count = %d, want -1 with no fields", count)
	}
}
