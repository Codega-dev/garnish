package cards

import (
	"fmt"
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// The three row kinds are declared cards stamped through their item
// templates: each test feeds its box several rows, then fewer, then none, and
// checks the cards' ids, their children and what Bind hides.

func TestColumnDisplayFormCellPropRowsAreDeclaredCards(t *testing.T) {
	f := widgetForm(t)
	seed := func(props map[string]string) {
		f.SetValues(ColumnDisplayValues{
			CellType: "Widget", CellTypes: []string{"Widget"},
			CellWidget: "ProgressBar", CellWidgets: []string{"ProgressBar"},
			CellPropNames: []string{"Max", "Min", "Value"},
			CellFields:    []string{"pct", "title"},
			CellProps:     props,
		})
	}

	seed(map[string]string{"Value": "pct", "Max": "title", "Min": "pct"})
	rows := f.cellPropsBox.Children()
	if len(rows) != 3 {
		t.Fatalf("three mappings stamped %d rows, want 3", len(rows))
	}
	for i, ch := range rows {
		row, ok := ch.(*ColumnCellPropRow)
		if !ok {
			t.Fatalf("row %d is %T, want *ColumnCellPropRow", i, ch)
		}
		if got := row.ID(); got != fmt.Sprintf("CellPropRow%d", i) {
			t.Errorf("row %d id = %q, want CellPropRow%d", i, got, i)
		}
		for _, part := range []string{"name", "field", "remove"} {
			if core.FindByID(f, fmt.Sprintf("CellPropRow%d-%s", i, part)) == nil {
				t.Errorf("row %d lacks -%s", i, part)
			}
		}
	}

	seed(map[string]string{"Value": "pct"})
	rows = f.cellPropsBox.Children()
	if len(rows) != 1 {
		t.Fatalf("one mapping stamped %d rows, want 1", len(rows))
	}
	if row, ok := rows[0].(*ColumnCellPropRow); !ok {
		t.Fatalf("row is %T, want *ColumnCellPropRow", rows[0])
	} else if got := row.ID(); got != "CellPropRow0" {
		t.Errorf("row id = %q, want CellPropRow0", got)
	}

	seed(nil)
	if n := len(f.cellPropsBox.Children()); n != 0 {
		t.Fatalf("no mappings stamped %d rows, want none", n)
	}

	seed(map[string]string{"Value": "pct"})
	var got []ColumnDisplayChange
	f.SubscribeChanged(func(c ColumnDisplayChange) { got = append(got, c) })
	partWidget[*inputs.Button](t, f, "CellPropRow0-remove").OnClick(&core.MouseEvent{})
	if len(got) != 1 || got[0].Field != "CellProps" {
		t.Fatalf("remove emitted %+v, want one CellProps change", got)
	}
	if m, ok := got[0].Value.(map[string]string); !ok || len(m) != 0 {
		t.Errorf("CellProps = %+v, want an empty map", got[0].Value)
	}
	if n := len(f.cellPropsBox.Children()); n != 0 {
		t.Errorf("box holds %d rows after the remove, want none", n)
	}
}

func TestColumnDisplayFormTextPartRowsAreDeclaredCards(t *testing.T) {
	f, _ := partsForm(t, nil)
	rows := f.textPartsBox.Children()
	if len(rows) != 2 {
		t.Fatalf("two parts stamped %d rows, want 2", len(rows))
	}
	for i, ch := range rows {
		row, ok := ch.(*ColumnTextPartRow)
		if !ok {
			t.Fatalf("row %d is %T, want *ColumnTextPartRow", i, ch)
		}
		if got := row.ID(); got != fmt.Sprintf("TextPartRow%d", i) {
			t.Errorf("row %d id = %q, want TextPartRow%d", i, got, i)
		}
		for _, part := range []string{"field", "style", "separator", "up", "down", "remove"} {
			if core.FindByID(f, fmt.Sprintf("TextPartRow%d-%s", i, part)) == nil {
				t.Errorf("row %d lacks -%s", i, part)
			}
		}
	}
	// Row 0 hides its separator and Move up, row 1 hides Move down, and both
	// show Remove with two parts.
	if w := core.FindByID(f, "TextPartRow0-separator"); w == nil || w.Base().IsVisible() {
		t.Error("first row shows its separator")
	}
	if w := core.FindByID(f, "TextPartRow0-up"); w == nil || w.Base().IsVisible() {
		t.Error("first row shows Move up")
	}
	if w := core.FindByID(f, "TextPartRow1-down"); w == nil || w.Base().IsVisible() {
		t.Error("last row shows Move down")
	}
	for _, id := range []string{"TextPartRow0-remove", "TextPartRow1-remove"} {
		if w := core.FindByID(f, id); w == nil || !w.Base().IsVisible() {
			t.Errorf("%s hidden with two parts", id)
		}
	}

	f.addTextPart()
	if n := len(f.textPartsBox.Children()); n != 3 {
		t.Fatalf("three parts stamped %d rows, want 3", n)
	}
	if w := core.FindByID(f, "TextPartRow2-down"); w == nil || w.Base().IsVisible() {
		t.Error("new last row shows Move down")
	}

	f.removeTextPart(2)
	f.removeTextPart(1)
	rows = f.textPartsBox.Children()
	if len(rows) != 1 {
		t.Fatalf("one part stamped %d rows, want 1", len(rows))
	}
	if w := core.FindByID(f, "TextPartRow0-remove"); w == nil || w.Base().IsVisible() {
		t.Error("the only part shows Remove")
	}
}

func TestColumnDisplayFormValueRowsAreDeclaredCards(t *testing.T) {
	f, _ := chipForm(t, "Status chip")
	rows := f.valueIconsBox.Children()
	if len(rows) != 2 {
		t.Fatalf("two values stamped %d rows, want 2", len(rows))
	}
	for i, want := range []string{"ValueIconRow0", "ValueIconRow1"} {
		row, ok := rows[i].(*ColumnValueRow)
		if !ok {
			t.Fatalf("row %d is %T, want *ColumnValueRow", i, rows[i])
		}
		if got := row.ID(); got != want {
			t.Errorf("row %d id = %q, want %q", i, got, want)
		}
	}
	// The mapped row shows its editors, preview and From marker; the colour
	// swatch, Map and Remove stay hidden for a Status chip.
	for _, part := range []string{"value", "label", "picker", "tone", "preview", "from"} {
		if w := core.FindByID(f, "ValueIconRow0-"+part); w == nil || !w.Base().IsVisible() {
			t.Errorf("mapped row lacks visible -%s", part)
		}
	}
	for _, part := range []string{"colorField", "map", "remove"} {
		if w := core.FindByID(f, "ValueIconRow0-"+part); w == nil || w.Base().IsVisible() {
			t.Errorf("mapped row shows -%s", part)
		}
	}
	// The Unmapped row has no editors, only its Map button, reading Map for a
	// schema-sourced value.
	for _, part := range []string{"label", "picker", "tone", "colorField", "remove"} {
		if w := core.FindByID(f, "ValueIconRow1-"+part); w == nil || w.Base().IsVisible() {
			t.Errorf("Unmapped row shows -%s", part)
		}
	}
	if b, _ := core.FindByID(f, "ValueIconRow1-map").(*inputs.Button); b == nil || !b.Base().IsVisible() || b.Text != "Map" {
		t.Errorf("Unmapped row's map button = %+v, want a visible Map", b)
	}

	// The Icon type shows the colour swatch on its mapped row.
	g, _ := chipForm(t, "Icon")
	if w := core.FindByID(g, "ValueIconRow0-colorField"); w == nil || !w.Base().IsVisible() {
		t.Error("Icon type hides the colour swatch")
	}

	f.SetValues(ColumnDisplayValues{
		CellType: "Status chip", CellTypes: []string{"Label", "Icon", "Status chip"},
		IconValues: []string{"open"},
		ValueIcons: []ColumnValueIcon{{Value: "open", Icon: "circle", Label: "Open", Tone: inputs.ToneInfo, From: "schema"}},
	})
	rows = f.valueIconsBox.Children()
	if len(rows) != 1 {
		t.Fatalf("one value stamped %d rows, want 1", len(rows))
	}
	if row, ok := rows[0].(*ColumnValueRow); !ok {
		t.Fatalf("row is %T, want *ColumnValueRow", rows[0])
	} else if got := row.ID(); got != "ValueIconRow0" {
		t.Errorf("row id = %q, want ValueIconRow0", got)
	}

	f.SetValues(ColumnDisplayValues{
		CellType: "Status chip", CellTypes: []string{"Label", "Icon", "Status chip"},
	})
	if n := len(f.valueIconsBox.Children()); n != 0 {
		t.Fatalf("no values stamped %d rows, want none", n)
	}
}
