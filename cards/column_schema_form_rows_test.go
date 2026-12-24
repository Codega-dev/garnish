package cards

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// The enum values list is stamped from the row prototype declared in
// Build(): one EnumValueRow container per value — the value label plus its
// remove button — and a row's remove click emits the values without it.
func TestColumnSchemaFormEnumRowsAreStampedFromTheDeclaredRow(t *testing.T) {
	f, _ := schemaForm(t, ColumnSchemaValues{Name: "kind", Type: "enum", EnumValues: []string{"draft", "final", "archived"}})

	assertRows := func(want []string) {
		t.Helper()
		rows := f.enumBox.Children()
		if len(rows) != len(want) {
			t.Fatalf("enum rows = %d, want %d (%q)", len(rows), len(want), want)
		}
		for i, v := range want {
			row, ok := rows[i].(*inputs.Container)
			if !ok {
				t.Fatalf("row %d = %T, want *inputs.Container", i, rows[i])
			}
			if row.ID() != "EnumValueRow" {
				t.Errorf("row %d id = %q, want EnumValueRow", i, row.ID())
			}
			kids := row.Children()
			if len(kids) != 2 {
				t.Fatalf("row %d children = %d, want 2", i, len(kids))
			}
			lbl, ok := kids[0].(*inputs.Label)
			if !ok {
				t.Fatalf("row %d child 0 = %T, want *inputs.Label", i, kids[0])
			}
			if lbl.ID() != "EnumValueName" {
				t.Errorf("row %d label id = %q, want EnumValueName", i, lbl.ID())
			}
			if lbl.Text != v {
				t.Errorf("row %d label = %q, want %q", i, lbl.Text, v)
			}
			btn, ok := kids[1].(*inputs.Button)
			if !ok {
				t.Fatalf("row %d child 1 = %T, want *inputs.Button", i, kids[1])
			}
			if btn.ID() != "EnumValueRemove" {
				t.Errorf("row %d button id = %q, want EnumValueRemove", i, btn.ID())
			}
			if btn.Tooltip != "Remove" {
				t.Errorf("row %d button tooltip = %q, want Remove", i, btn.Tooltip)
			}
		}
	}

	assertRows([]string{"draft", "final", "archived"})

	f.SetValues(ColumnSchemaValues{Name: "kind", Type: "enum", EnumValues: []string{"final"}})
	assertRows([]string{"final"})

	f.SetValues(ColumnSchemaValues{Name: "kind", Type: "enum"})
	assertRows(nil)

	f.SetValues(ColumnSchemaValues{Name: "kind", Type: "enum", EnumValues: []string{"draft", "final", "archived"}})
	var got []ColumnSchemaChange
	f.SubscribeChanged(func(c ColumnSchemaChange) { got = append(got, c) })
	rows := f.enumBox.Children()
	rows[1].Children()[1].(*inputs.Button).OnClick(&core.MouseEvent{})
	if len(got) != 1 || got[0].Field != "EnumValues" {
		t.Fatalf("remove emitted %+v, want one EnumValues change", got)
	}
	vals, _ := got[0].Value.([]string)
	if len(vals) != 2 || vals[0] != "draft" || vals[1] != "archived" {
		t.Errorf("EnumValues = %v, want [draft archived]", got[0].Value)
	}
	assertRows([]string{"draft", "archived"})
}
