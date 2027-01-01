package cards

import (
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// schemaForm seeds a ColumnSchemaForm in column mode without emitting.
func schemaForm(t *testing.T, v ColumnSchemaValues) (*ColumnSchemaForm, []ColumnSchemaChange) {
	t.Helper()
	f := NewColumnSchemaForm()
	var got []ColumnSchemaChange
	f.SubscribeChanged(func(c ColumnSchemaChange) { got = append(got, c) })
	f.SetValues(v)
	if len(got) != 0 {
		t.Fatalf("seeding emitted %d changes, want none: %+v", len(got), got)
	}
	return f, got
}

// Seeding selects the type and shows the identifier preview: the DSL name
// beside the GraphQL field it will become.
func TestColumnSchemaForm_SeedingShowsPreview(t *testing.T) {
	f, _ := schemaForm(t, ColumnSchemaValues{Name: "Order date", Type: "text"})
	if f.typeCombo == nil {
		t.Fatal("type combo absent from the form")
	}
	if idx := f.typeCombo.Selected; idx < 0 || f.typeCombo.Options()[idx] != "text" {
		t.Errorf("type combo selects %v, want text", f.typeCombo.Options())
	}
	if f.identLabel == nil {
		t.Fatal("identifier label absent from the form")
	}
	if got := f.identLabel.Text; !strings.Contains(got, "order_date") || !strings.Contains(got, "orderDate") {
		t.Errorf("preview = %q, want order_date → orderDate", got)
	}
}

// The enum values list and the reference picker hide unless their type is
// chosen — a control that can't mean anything yet stays out of the way.
func TestColumnSchemaForm_TypeControlsHideUnlessChosen(t *testing.T) {
	f, _ := schemaForm(t, ColumnSchemaValues{Name: "x", Type: "text"})
	if f.enumCard == nil || f.referenceCard == nil {
		t.Fatal("enum card or reference card absent from the form")
	}
	if f.enumCard.Base().IsVisible() {
		t.Error("enum card visible for a text column")
	}
	if f.referenceCard.Base().IsVisible() {
		t.Error("reference card visible for a text column")
	}
	f.applyType("enum")
	if !f.enumCard.Base().IsVisible() {
		t.Error("enum card hidden for an enum column")
	}
	if f.referenceCard.Base().IsVisible() {
		t.Error("reference card visible for an enum column")
	}
	f.applyType("reference")
	if f.enumCard.Base().IsVisible() {
		t.Error("enum card visible for a reference column")
	}
	if !f.referenceCard.Base().IsVisible() {
		t.Error("reference card hidden for a reference column")
	}
}

// Rename mode shows the name only: the type, values, reference, required
// and default controls are dead weight on a rename.
func TestColumnSchemaForm_RenameModeShowsNameOnly(t *testing.T) {
	f, _ := schemaForm(t, ColumnSchemaValues{Mode: SchemaModeRename, Name: "title"})
	if f.nameInput == nil || f.identLabel == nil {
		t.Fatal("name controls absent from the form")
	}
	for name, h := range map[string]hideableWidget{"type": f.typeRow, "enum": f.enumCard, "reference": f.referenceCard, "required": f.requiredRow} {
		if h != nil && h.Base().IsVisible() {
			t.Errorf("%s control visible in rename mode", name)
		}
	}
	if f.defaultInput != nil && f.defaultInput.Base().IsVisible() {
		t.Error("default input visible in rename mode")
	}
}

// Adding an enum value stamps a row for it and emits the whole list, so the
// host persists what the rows show.
func TestColumnSchemaForm_AddingEnumValueStampsRow(t *testing.T) {
	f, _ := schemaForm(t, ColumnSchemaValues{Name: "kind", Type: "enum"})
	var got []ColumnSchemaChange
	f.SubscribeChanged(func(c ColumnSchemaChange) { got = append(got, c) })

	f.enumValueInput.SetText("Draft")
	f.addEnumValue()
	rows := f.enumBox.Children()
	if len(rows) != 1 {
		t.Fatalf("enum rows = %d, want 1", len(rows))
	}
	lbl, _ := core.FindByID(f, "EnumValueName").(*inputs.Label)
	if lbl == nil {
		t.Fatal("enum value label absent")
	}
	if lbl.Text != "draft" {
		t.Errorf("enum value = %q, want draft (normalised)", lbl.Text)
	}
	if len(got) != 1 || got[0].Field != "EnumValues" {
		t.Fatalf("add emitted %+v, want one EnumValues change", got)
	}
}

// Stamped enum rows follow the seeded values: several rows, then fewer,
// then none — asserting the child ids each time.
func TestColumnSchemaForm_EnumRowsFollowSeededValues(t *testing.T) {
	f, _ := schemaForm(t, ColumnSchemaValues{Name: "kind", Type: "enum", EnumValues: []string{"draft", "final", "archived"}})

	assertRows := func(want []string) {
		t.Helper()
		rows := f.enumBox.Children()
		if len(rows) != len(want) {
			t.Fatalf("enum rows = %d, want %d (%q)", len(rows), len(want), want)
		}
		for i, v := range want {
			lbl, _ := core.FindByID(rows[i], "EnumValueName").(*inputs.Label)
			if lbl == nil {
				t.Fatalf("EnumValueName%d absent for %q", i, want)
			}
			if lbl.Text != v {
				t.Errorf("EnumValueName%d = %q, want %q", i, lbl.Text, v)
			}
			if btn, _ := core.FindByID(rows[i], "EnumValueRemove").(*inputs.Button); btn == nil {
				t.Errorf("EnumValueRemove%d absent for %q", i, v)
			}
		}
	}

	assertRows([]string{"draft", "final", "archived"})

	f.SetValues(ColumnSchemaValues{Name: "kind", Type: "enum", EnumValues: []string{"final"}})
	assertRows([]string{"final"})
	if len(f.enumBox.Children()) != 1 {
		t.Error("EnumValueName1 still present after shrinking to one row")
	}

	f.SetValues(ColumnSchemaValues{Name: "kind", Type: "enum"})
	assertRows(nil)
	if len(f.enumBox.Children()) != 0 {
		t.Error("EnumValueName0 still present after clearing all rows")
	}
}

// Required without a default is invalid: the existing rows would need a
// value the migration cannot invent.
func TestColumnSchemaForm_RequiredNeedsDefault(t *testing.T) {
	f, _ := schemaForm(t, ColumnSchemaValues{Name: "priority", Type: "int", Required: true})
	if err := f.Valid(); err == nil {
		t.Fatal("Valid passed a required column with no default")
	}
	f.defaultInput.SetText("3")
	// A keystroke-level edit refreshes the note through the subscription.
	if err := f.Valid(); err != nil {
		t.Fatalf("Valid = %v, want nil after a default", err)
	}
	line, err := f.FieldLine()
	if err != nil {
		t.Fatalf("FieldLine: %v", err)
	}
	if !strings.Contains(line, "priority") || !strings.Contains(line, "default(3)") || strings.Contains(line, "?") {
		t.Errorf("FieldLine = %q, want a required int with default(3)", line)
	}
}

// A nullable text column emits the `?` marker; an enum emits its values; a
// reference emits the uuid foreign key.
func TestColumnSchemaForm_FieldLineShapes(t *testing.T) {
	f, _ := schemaForm(t, ColumnSchemaValues{Name: "nick", Type: "text"})
	line, err := f.FieldLine()
	if err != nil {
		t.Fatalf("FieldLine: %v", err)
	}
	if strings.TrimSpace(line) != "nick  text  ?" {
		t.Errorf("text line = %q, want `nick  text  ?`", line)
	}

	f.SetValues(ColumnSchemaValues{Name: "kind", Type: "enum", EnumValues: []string{"draft", "final"}})
	line, err = f.FieldLine()
	if err != nil {
		t.Fatalf("FieldLine: %v", err)
	}
	if strings.TrimSpace(line) != "kind  enum(draft,final)  ?" {
		t.Errorf("enum line = %q, want `kind  enum(draft,final)  ?`", line)
	}

	f.SetValues(ColumnSchemaValues{Name: "group", Type: "reference", ReferenceTable: "Groups", ReferenceTables: []string{"Groups", "Users"}})
	line, err = f.FieldLine()
	if err != nil {
		t.Fatalf("FieldLine: %v", err)
	}
	if strings.TrimSpace(line) != "group  uuid  ?  ->Groups.id" {
		t.Errorf("reference line = %q, want `group  uuid  ?  ->Groups.id`", line)
	}
}

// A reference needs a table from the offered list — free text would name a
// table the schema can't join to.
func TestColumnSchemaForm_ReferenceNeedsListedTable(t *testing.T) {
	f, _ := schemaForm(t, ColumnSchemaValues{Name: "group", Type: "reference", ReferenceTables: []string{"Groups"}})
	if err := f.Valid(); err == nil {
		t.Fatal("Valid passed a reference with no table")
	}
}

// The form shows another column, whose tables to refer to are others.
func TestColumnSchemaForm_AnotherColumnKeepsItsReference(t *testing.T) {
	f := NewColumnSchemaForm()
	f.SetValues(ColumnSchemaValues{Type: "reference", ReferenceTable: "boats", ReferenceTables: []string{"boats", "crews"}})
	f.SetValues(ColumnSchemaValues{Type: "reference", ReferenceTable: "crews", ReferenceTables: []string{"crews", "ports"}})
	if f.referenceTable != "crews" || f.referenceCombo.Value() != "crews" {
		t.Errorf("refers to %q, the picker says %q", f.referenceTable, f.referenceCombo.Value())
	}
}
