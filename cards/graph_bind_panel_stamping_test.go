package cards

import (
	"strings"
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestGraphBindPanel_EdgeClausesStampedChildIDs pins the stamped
// edge-clauses host: one row per authored clause field (sorted), each row
// carrying its field picker, value editor and remove button. Reseeds
// replace the rows wholesale — fewer clauses, then none.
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
	seen := map[string]bool{}
	for i, row := range rows {
		id := row.ID()
		if !strings.HasPrefix(id, "edge-clause-row-") {
			t.Errorf("row %d id = %q, want prefix edge-clause-row-", i, id)
		}
		if seen[id] {
			t.Errorf("duplicate row id %q", id)
		}
		seen[id] = true
		kids := row.Children()
		if len(kids) != 3 {
			t.Fatalf("row %q children = %d, want 3 (field, value, remove)", id, len(kids))
		}
		pick, ok := core.FindByID(row, id+"-field").(*inputs.ComboBox)
		if !ok || pick == nil {
			t.Fatalf("row %q missing field picker %q", id, id+"-field")
		}
		opts := pick.Options()
		sel := ""
		if pick.Selected >= 0 && pick.Selected < len(opts) {
			sel = opts[pick.Selected]
		}
		if sel != wantFields[i] {
			t.Errorf("row %d field = %q, want %q (options %v)", i, sel, wantFields[i], opts)
		}
		val, ok := core.FindByID(row, id+"-value").(*inputs.TextInput)
		if !ok || val == nil {
			t.Fatalf("row %q missing value editor %q", id, id+"-value")
		}
		if val.Text() != wantValues[i] {
			t.Errorf("row %d value = %q, want %q", i, val.Text(), wantValues[i])
		}
		if rm, ok := core.FindByID(row, id+"-remove").(*inputs.Button); !ok || rm == nil {
			t.Errorf("row %q missing remove button %q", id, id+"-remove")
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
	pick, ok := core.FindByID(only, only.ID()+"-field").(*inputs.ComboBox)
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
	val, ok := core.FindByID(only, only.ID()+"-value").(*inputs.TextInput)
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
