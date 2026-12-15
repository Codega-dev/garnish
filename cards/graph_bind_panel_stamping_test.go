package cards

import (
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestGraphBindPanel_EdgeClausesStampedChildIDs pins the stamped
// edge-clauses host: one row per authored clause field (sorted), each row
// a stamp of the template declared in Build, carrying its field picker,
// value editor and remove button. Reseeds replace the rows wholesale —
// fewer clauses, then none.
func TestGraphBindPanel_EdgeClausesStampedChildIDs(t *testing.T) {
	p, dsp, _ := graphPanel(t)
	ds := *dsp
	ds.Edge = &models.EdgeSource{
		Table:     "transitions",
		FromField: "from",
		ToField:   "to",
		Filter: map[string]models.Ref{
			"verb": {Kind: models.RefKindConstant, Source: "x"},
			"from": {Kind: models.RefKindConstant, Source: "s1"},
			"to":   {Kind: models.RefKindConstant, Source: "s2"},
		},
	}
	p.SetDataset(ds)

	host := p.EdgeClausesHost()
	if host == nil {
		t.Fatal("EdgeClausesHost missing")
	}
	rows := host.Children()
	if len(rows) != 3 {
		t.Fatalf("clause rows = %d, want 3", len(rows))
	}
	// Sorted order: from, to, verb.
	wantFields := []string{"from", "to", "verb"}
	wantValues := []string{"s1", "s2", "x"}
	for i, row := range rows {
		id := row.ID()
		if id != "EdgeClauseRow" {
			t.Errorf("row %d id = %q, want EdgeClauseRow", i, id)
		}
		kids := row.Children()
		if len(kids) != 3 {
			t.Fatalf("row %d children = %d, want 3 (field, value, remove)", i, len(kids))
		}
		pick, ok := core.FindByID(row, "EdgeClauseField").(*inputs.ComboBox)
		if !ok || pick == nil {
			t.Fatalf("row %d missing field picker EdgeClauseField", i)
		}
		opts := pick.Options()
		sel := ""
		if pick.Selected >= 0 && pick.Selected < len(opts) {
			sel = opts[pick.Selected]
		}
		if sel != wantFields[i] {
			t.Errorf("row %d field = %q, want %q (options %v)", i, sel, wantFields[i], opts)
		}
		val, ok := core.FindByID(row, "EdgeClauseValue").(*inputs.TextInput)
		if !ok || val == nil {
			t.Fatalf("row %d missing value editor EdgeClauseValue", i)
		}
		if val.Text() != wantValues[i] {
			t.Errorf("row %d value = %q, want %q", i, val.Text(), wantValues[i])
		}
		if rm, ok := core.FindByID(row, "EdgeClauseRemove").(*inputs.Button); !ok || rm == nil {
			t.Errorf("row %d missing remove button EdgeClauseRemove", i)
		}
	}

	// Fewer: one clause reseeds to one row.
	ds.Edge.Filter = map[string]models.Ref{
		"to": {Kind: models.RefKindConstant, Source: "s9"},
	}
	p.SetDataset(ds)
	rows = host.Children()
	if len(rows) != 1 {
		t.Fatalf("after shrink clause rows = %d, want 1", len(rows))
	}
	only := rows[0]
	pick, ok := core.FindByID(only, "EdgeClauseField").(*inputs.ComboBox)
	if !ok || pick == nil {
		t.Fatalf("shrunk row %q missing field picker", only.ID())
	}
	opts := pick.Options()
	sel := ""
	if pick.Selected >= 0 && pick.Selected < len(opts) {
		sel = opts[pick.Selected]
	}
	if sel != "to" {
		t.Errorf("shrunk row field = %q, want to", sel)
	}
	val, ok := core.FindByID(only, "EdgeClauseValue").(*inputs.TextInput)
	if !ok || val == nil || val.Text() != "s9" {
		t.Errorf("shrunk row value = %q, want s9", val.Text())
	}

	// None: an empty filter stamps no rows.
	ds.Edge.Filter = nil
	p.SetDataset(ds)
	if n := len(host.Children()); n != 0 {
		t.Errorf("empty filter rows = %d, want 0", n)
	}
}

// TestGraphBindPanel_EdgeClauseRowWires drives the stamped row's generated
// wires: stamping echoes each row's value once without publishing, typing
// in a row's value editor writes that row's clause as a data-only change,
// and its remove button drops that row's clause structurally.
func TestGraphBindPanel_EdgeClauseRowWires(t *testing.T) {
	p, dsp, got := graphPanel(t)
	ds := *dsp
	ds.Edge = &models.EdgeSource{
		Table:     "transitions",
		FromField: "from",
		ToField:   "to",
		Filter: map[string]models.Ref{
			"from": {Kind: models.RefKindConstant, Source: "s1"},
			"verb": {Kind: models.RefKindConstant, Source: ""},
		},
	}
	before := got.dataOnly
	p.SetDataset(ds)
	if got.dataOnly != before {
		t.Fatalf("stamping published %d data-only changes, want 0", got.dataOnly-before)
	}

	rowFor := func(field string) core.Widget {
		t.Helper()
		for _, row := range p.EdgeClausesHost().Children() {
			pick, ok := core.FindByID(row, "EdgeClauseField").(*inputs.ComboBox)
			if !ok {
				continue
			}
			opts := pick.Options()
			if pick.Selected >= 0 && pick.Selected < len(opts) && opts[pick.Selected] == field {
				return row
			}
		}
		t.Fatalf("no stamped row for clause %q", field)
		return nil
	}

	val, ok := core.FindByID(rowFor("verb"), "EdgeClauseValue").(*inputs.TextInput)
	if !ok {
		t.Fatal("verb row missing EdgeClauseValue")
	}
	before = got.dataOnly
	val.SetText("x")
	if src := ds.Edge.Filter["verb"].Source; src != "x" {
		t.Errorf("verb clause value = %q, want x", src)
	}
	if got.dataOnly != before+1 {
		t.Errorf("typing published %d data-only changes, want 1", got.dataOnly-before)
	}

	rm, ok := core.FindByID(rowFor("from"), "EdgeClauseRemove").(*inputs.Button)
	if !ok {
		t.Fatal("from row missing EdgeClauseRemove")
	}
	structural := got.structural
	rm.TriggerClick()
	if _, still := ds.Edge.Filter["from"]; still {
		t.Errorf("remove should drop the from clause, got %+v", ds.Edge.Filter)
	}
	if got.structural <= structural {
		t.Errorf("remove published no structural change")
	}
}
