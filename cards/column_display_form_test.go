package cards

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// widgetForm seeds a ColumnDisplayForm with a Widget cell type: a ProgressBar
// template binding Value to the pct field, over this column's row fields.
func widgetForm(t *testing.T) *ColumnDisplayForm {
	t.Helper()
	f := NewColumnDisplayForm()
	var got []ColumnDisplayChange
	f.SubscribeChanged(func(c ColumnDisplayChange) { got = append(got, c) })
	f.SetValues(ColumnDisplayValues{
		Header: "Progress", CellType: "Widget", CellTypes: []string{"Label", "Widget"},
		CellWidget: "ProgressBar", CellWidgets: []string{"Badge", "ProgressBar"},
		CellPropNames: []string{"Value"},
		CellFields:    []string{"pct", "title"},
		CellProps:     map[string]string{"Value": "pct"},
	})
	if len(got) != 0 {
		t.Fatalf("seeding emitted %d changes, want none: %+v", len(got), got)
	}
	return f
}

// The widget picker and its mapping list show only for the Widget cell type —
// any other cell type has no widget whose props could be mapped.
func TestColumnDisplayForm_WidgetCardHidesForPlainCells(t *testing.T) {
	f := widgetForm(t)
	if f.cellWidgetCard == nil {
		t.Fatal("widget card absent from the form")
	}
	if !f.cellWidgetCard.Base().IsVisible() {
		t.Error("widget card hidden for a Widget cell")
	}

	f.SetValues(ColumnDisplayValues{CellType: "Label", CellTypes: []string{"Label", "Widget"}})
	if f.cellWidgetCard.Base().IsVisible() {
		t.Error("widget card visible for a plain Label cell")
	}
}

// Reseeding the template re-stamps one row per mapping with stable,
// position-based child ids: several rows, then fewer, then none.
func TestColumnDisplayForm_ReseedingRestampsMappingRowIDs(t *testing.T) {
	f := NewColumnDisplayForm()
	seed := func(props map[string]string) {
		f.SetValues(ColumnDisplayValues{
			CellType: "Widget", CellTypes: []string{"Widget"},
			CellWidget: "ProgressBar", CellWidgets: []string{"ProgressBar"},
			CellPropNames: []string{"Max", "Min", "Value"},
			CellFields:    []string{"pct", "title"},
			CellProps:     props,
		})
	}
	childIDs := func() []string {
		var ids []string
		for _, ch := range f.cellPropsBox.Children() {
			ids = append(ids, ch.ID())
		}
		return ids
	}
	propAt := func(i int) string {
		c, _ := core.FindByID(f, fmt.Sprintf("CellPropRow%d-name", i)).(*inputs.ComboBox)
		if c == nil {
			t.Fatalf("CellPropRow%d-name absent", i)
		}
		return c.Options()[c.Selected]
	}

	seed(map[string]string{"Value": "pct", "Max": "title", "Min": "pct"})
	if got, want := childIDs(), []string{"CellPropRow0", "CellPropRow1", "CellPropRow2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("several rows stamp children %v, want %v", got, want)
	}
	// Rows follow the sorted prop order: Max, Min, Value.
	if got, want := []string{propAt(0), propAt(1), propAt(2)}, []string{"Max", "Min", "Value"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("row props = %v, want %v", got, want)
	}

	seed(map[string]string{"Value": "pct"})
	if got, want := childIDs(), []string{"CellPropRow0"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("fewer rows stamp children %v, want %v", got, want)
	}
	if got := propAt(0); got != "Value" {
		t.Fatalf("remaining row prop = %q, want Value", got)
	}

	seed(nil)
	if got := childIDs(); len(got) != 0 {
		t.Fatalf("no mappings stamp children %v, want none", got)
	}
}

// Seeding a template selects the widget and stamps one row per mapping, with
// the prop and field combos showing the mapped pair.
func TestColumnDisplayForm_SeedingTemplateStampsMappingRows(t *testing.T) {
	f := widgetForm(t)
	if f.cellWidget == nil {
		t.Fatal("widget combo absent from the form")
	}
	if idx := f.cellWidget.Selected; idx < 0 || f.cellWidget.Options()[idx] != "ProgressBar" {
		t.Errorf("widget combo selects %v, want ProgressBar", f.cellWidget.Options())
	}
	rows := f.cellPropsBox.Children()
	if len(rows) != 1 {
		t.Fatalf("mapping rows = %d, want 1", len(rows))
	}
	propCombo, _ := core.FindByID(f, "CellPropRow0-name").(*inputs.ComboBox)
	fieldCombo, _ := core.FindByID(f, "CellPropRow0-field").(*inputs.ComboBox)
	if propCombo == nil || fieldCombo == nil {
		t.Fatal("mapping row combos absent")
	}
	if got := propCombo.Options()[propCombo.Selected]; got != "Value" {
		t.Errorf("prop combo = %q, want Value", got)
	}
	if got := fieldCombo.Options()[fieldCombo.Selected]; got != "pct" {
		t.Errorf("field combo = %q, want pct", got)
	}
}

// Picking a widget emits the pick and re-vocabularies the rows: mappings the
// new widget still declares keep their row field, the rest are pruned.
func TestColumnDisplayForm_PickingWidgetPrunesStaleMappings(t *testing.T) {
	f := widgetForm(t)
	var got []ColumnDisplayChange
	f.SubscribeChanged(func(c ColumnDisplayChange) { got = append(got, c) })

	f.onCellWidgetPicked("Badge")
	if len(got) != 2 || got[0].Field != "CellWidget" || got[0].Value != "Badge" {
		t.Fatalf("pick emitted %+v, want a CellWidget=Badge change first", got)
	}
	props, ok := got[1].Value.(map[string]string)
	if !ok || got[1].Field != "CellProps" {
		t.Fatalf("pick emitted %+v, want a CellProps map second", got)
	}
	// Only mappings the new widget still declares survive — a prop the
	// widget doesn't register would be skipped at runtime.
	badgeProps := cellTemplateProps("Badge")
	for p := range props {
		if indexOfString(badgeProps, p) < 0 {
			t.Errorf("surviving prop %q is not a Badge field (%v)", p, badgeProps)
		}
	}
	if _, survives := props["Value"]; survives == (indexOfString(badgeProps, "Value") < 0) {
		t.Errorf("props after pick = %v, Badge declares %v", props, badgeProps)
	}
	if len(f.cellPropsBox.Children()) != len(props) {
		t.Errorf("mapping rows = %d, want one per surviving mapping (%v)",
			len(f.cellPropsBox.Children()), props)
	}
}

// Re-pointing a row's field emits the whole map, so the host persists what
// the rows show.
func TestColumnDisplayForm_RemappingFieldEmitsFullMap(t *testing.T) {
	f := widgetForm(t)
	var got []ColumnDisplayChange
	f.SubscribeChanged(func(c ColumnDisplayChange) { got = append(got, c) })

	f.remapCellProp(&cellPropRow{prop: "Value"}, "title")
	if len(got) != 1 || got[0].Field != "CellProps" {
		t.Fatalf("remap emitted %+v, want one CellProps change", got)
	}
	want := map[string]string{"Value": "title"}
	if !reflect.DeepEqual(got[0].Value, want) {
		t.Errorf("remap emitted %v, want %v", got[0].Value, want)
	}
}

// Re-pointing a row's prop moves its field to the new name rather than
// unbinding the row.
func TestColumnDisplayForm_RetargetingPropKeepsField(t *testing.T) {
	f := NewColumnDisplayForm()
	f.SetValues(ColumnDisplayValues{
		CellType: "Widget", CellTypes: []string{"Widget"},
		CellWidget: "ProgressBar", CellWidgets: []string{"ProgressBar"},
		CellPropNames: []string{"Value", "Max"},
		CellFields:    []string{"pct"},
		CellProps:     map[string]string{"Value": "pct"},
	})
	var got []ColumnDisplayChange
	f.SubscribeChanged(func(c ColumnDisplayChange) { got = append(got, c) })

	f.retargetCellProp(&cellPropRow{prop: "Value"}, "Max")
	want := map[string]string{"Max": "pct"}
	if len(got) != 1 || !reflect.DeepEqual(got[0].Value, want) {
		t.Errorf("retarget emitted %+v, want CellProps %v", got, want)
	}
}

// Removing a row drops its mapping and emits the map that remains.
func TestColumnDisplayForm_RemovingRowDropsMapping(t *testing.T) {
	f := widgetForm(t)
	var got []ColumnDisplayChange
	f.SubscribeChanged(func(c ColumnDisplayChange) { got = append(got, c) })

	f.removeCellProp(&cellPropRow{prop: "Value"})
	if len(got) != 1 {
		t.Fatalf("remove emitted %+v, want one CellProps change", got)
	}
	if props := got[0].Value.(map[string]string); len(props) != 0 {
		t.Errorf("remove emitted %v, want empty", props)
	}
	if len(f.cellPropsBox.Children()) != 0 {
		t.Errorf("mapping rows = %d, want 0 after removal", len(f.cellPropsBox.Children()))
	}
}

// Adding a row maps the first still-unmapped prop to the first row field, so
// the row is immediately meaningful; with nothing left to map it is a no-op.
func TestColumnDisplayForm_AddingRowMapsFirstUnmappedProp(t *testing.T) {
	f := NewColumnDisplayForm()
	f.SetValues(ColumnDisplayValues{
		CellType: "Widget", CellTypes: []string{"Widget"},
		CellWidget: "ProgressBar", CellWidgets: []string{"ProgressBar"},
		CellPropNames: []string{"Max", "Value"},
		CellFields:    []string{"pct"},
	})
	var got []ColumnDisplayChange
	f.SubscribeChanged(func(c ColumnDisplayChange) { got = append(got, c) })

	f.addCellPropRow()
	want := map[string]string{"Max": "pct"}
	if len(got) != 1 || !reflect.DeepEqual(got[0].Value, want) {
		t.Fatalf("add emitted %+v, want CellProps %v", got, want)
	}
	f.addCellPropRow()
	if len(f.cellProps) != 2 {
		t.Fatalf("props = %v, want both Max and Value mapped", f.cellProps)
	}
	got = nil
	f.addCellPropRow()
	if len(got) != 0 {
		t.Errorf("add with nothing left emitted %+v, want silence", got)
	}
}

// The catalog offer behind the picker: widgets with at least one settable
// field qualify, and the props are the settable fields.
func TestCellTemplateWidgets_CatalogOffer(t *testing.T) {
	widgets := cellTemplateWidgets()
	if len(widgets) == 0 {
		t.Fatal("catalog offers no template widgets")
	}
	if indexOfString(widgets, "ProgressBar") < 0 {
		t.Errorf("offer %v names no ProgressBar", widgets)
	}
	props := cellTemplateProps("ProgressBar")
	if indexOfString(props, "Value") < 0 {
		t.Errorf("ProgressBar bindable props = %v, want Value among them", props)
	}
	if len(cellTemplateProps("NoSuchWidget")) != 0 {
		t.Error("unknown widget reports bindable props")
	}
}

// The tier-1 display widgets carry settable fields, so the cell-template
// picker offers them alongside the older display parts.
func TestCellTemplateWidgets_OffersAvatarGroup(t *testing.T) {
	widgets := cellTemplateWidgets()
	if indexOfString(widgets, "AvatarGroup") < 0 {
		t.Errorf("offer %v names no AvatarGroup", widgets)
	}
	props := cellTemplateProps("AvatarGroup")
	if indexOfString(props, "Names") < 0 {
		t.Errorf("AvatarGroup bindable props = %v, want Names among them", props)
	}
}

// SetValues seeds the scope through SetOptionScope, which raises the same
// loading guard. Restoring the guard rather than clearing it is what keeps the
// setters that follow it in SetValues quiet — the form's stated invariant is
// that seeding is never mistaken for a user edit, and a nested clear would
// break it for every control below the scope pair.
func TestColumnDisplayForm_SeedingTheScopeNeverEmits(t *testing.T) {
	f := NewColumnDisplayForm()
	var got []ColumnDisplayChange
	f.SubscribeChanged(func(c ColumnDisplayChange) { got = append(got, c) })

	f.SetValues(ColumnDisplayValues{
		Header: "Assignee", CellType: "Dropdown", CellTypes: []string{"Label", "Dropdown"},
		Sizing: "Fixed", Width: 120, Sortable: true, Resizable: true,
		OptionScopeFields: []string{"kind"}, OptionScopeField: "kind",
		OptionScopeValues: []string{"human", "plugin"}, OptionScopeValue: "human",
	})
	if len(got) != 0 {
		t.Errorf("seeding emitted %d changes, want none: %+v", len(got), got)
	}
}

// iconForm seeds a ColumnDisplayForm with an Icon cell type over two known
// values.
func iconForm(t *testing.T) (*ColumnDisplayForm, []ColumnDisplayChange) {
	t.Helper()
	f := NewColumnDisplayForm()
	var got []ColumnDisplayChange
	f.SubscribeChanged(func(c ColumnDisplayChange) { got = append(got, c) })
	f.SetValues(ColumnDisplayValues{
		Header: "Connected", CellType: "Icon", CellTypes: []string{"Label", "Icon"},
		IconValues: []string{"true", "false"},
		ValueIcons: []ColumnValueIcon{{Value: "true", Icon: "check_circle"}, {Value: "false", Icon: ""}},
	})
	if len(got) != 0 {
		t.Fatalf("seeding emitted %d changes, want none: %+v", len(got), got)
	}
	return f, got
}

// The per-value icon list shows only for the Icon cell type — any other cell
// type draws text or a widget, so the rows would be controls that can't mean
// anything yet.
func TestColumnDisplayForm_ValueIconCardHidesForPlainCells(t *testing.T) {
	f, _ := iconForm(t)
	if f.valueIconCard == nil {
		t.Fatal("value-icon card absent from the form")
	}
	if !f.valueIconCard.Base().IsVisible() {
		t.Error("value-icon card hidden for an Icon cell")
	}

	f.SetValues(ColumnDisplayValues{CellType: "Label", CellTypes: []string{"Label", "Icon"}})
	if f.valueIconCard.Base().IsVisible() {
		t.Error("value-icon card visible for a plain Label cell")
	}
}

// Seeding stamps one row per known value, in order, and emits nothing.
func TestColumnDisplayForm_SeedingValueIconsStampsOneRowPerValue(t *testing.T) {
	f, _ := iconForm(t)
	rows := f.valueIconsBox.Children()
	if len(rows) != 2 {
		t.Fatalf("value-icon rows = %d, want 2", len(rows))
	}
	for i, want := range []string{"true", "false"} {
		lbl, _ := core.FindByID(f, fmt.Sprintf("ValueIconRow%d-value", i)).(*inputs.Label)
		if lbl == nil {
			t.Fatalf("ValueIconRow%d-value absent", i)
		}
		if lbl.Text != want {
			t.Errorf("row %d value = %q, want %q", i, lbl.Text, want)
		}
		if _, ok := core.FindByID(f, fmt.Sprintf("ValueIconRow%d-picker", i)).(*inputs.ComboBox); !ok {
			t.Errorf("ValueIconRow%d-picker absent", i)
		}
	}
}

// Picking an icon emits the full list with that row changed.
func TestColumnDisplayForm_PickingValueIconEmitsFullList(t *testing.T) {
	f, _ := iconForm(t)
	var got []ColumnDisplayChange
	f.SubscribeChanged(func(c ColumnDisplayChange) { got = append(got, c) })

	f.onValueIconPicked("false", "remove")
	if len(got) != 1 || got[0].Field != "ValueIcons" {
		t.Fatalf("pick emitted %+v, want one ValueIcons change", got)
	}
	list, ok := got[0].Value.([]ColumnValueIcon)
	if !ok {
		t.Fatalf("pick emitted %T, want []ColumnValueIcon", got[0].Value)
	}
	want := []ColumnValueIcon{{Value: "true", Icon: "check_circle"}, {Value: "false", Icon: "remove"}}
	if !reflect.DeepEqual(list, want) {
		t.Errorf("pick emitted %v, want %v", list, want)
	}
}

// A stored entry whose value is no longer known keeps its row, after the
// known values, so it is never silently dropped.
func TestColumnDisplayForm_UnknownStoredValueKeepsRow(t *testing.T) {
	f := NewColumnDisplayForm()
	var got []ColumnDisplayChange
	f.SubscribeChanged(func(c ColumnDisplayChange) { got = append(got, c) })
	f.SetValues(ColumnDisplayValues{
		CellType: "Icon", CellTypes: []string{"Label", "Icon"},
		IconValues: []string{"true"},
		ValueIcons: []ColumnValueIcon{{Value: "true", Icon: "check_circle"}, {Value: "zzz", Icon: "label"}},
	})
	if len(got) != 0 {
		t.Fatalf("seeding emitted %d changes, want none: %+v", len(got), got)
	}
	rows := f.valueIconsBox.Children()
	if len(rows) != 2 {
		t.Fatalf("value-icon rows = %d, want 2 (known + stored-unknown)", len(rows))
	}
	lbl, _ := core.FindByID(f, "ValueIconRow1-value").(*inputs.Label)
	if lbl == nil || lbl.Text != "zzz" {
		t.Errorf("second row value = %+v, want zzz", lbl)
	}
}

// Picking "(none)" clears that row's icon and keeps the row.
func TestColumnDisplayForm_ClearingValueIconKeepsRow(t *testing.T) {
	f, _ := iconForm(t)
	var got []ColumnDisplayChange
	f.SubscribeChanged(func(c ColumnDisplayChange) { got = append(got, c) })

	f.onValueIconPicked("true", "")
	if len(got) != 1 || got[0].Field != "ValueIcons" {
		t.Fatalf("clear emitted %+v, want one ValueIcons change", got)
	}
	list := got[0].Value.([]ColumnValueIcon)
	want := []ColumnValueIcon{{Value: "true", Icon: ""}, {Value: "false", Icon: ""}}
	if !reflect.DeepEqual(list, want) {
		t.Errorf("clear emitted %v, want %v", list, want)
	}
	if len(f.valueIconsBox.Children()) != 2 {
		t.Errorf("rows = %d after clear, want 2 (the row is kept)", len(f.valueIconsBox.Children()))
	}
}

// A column whose options can't be narrowed hides the control instead of showing
// a picker with nothing in it, and the value picker stays hidden until a field
// is chosen — "is <value>" with nothing on its left can't mean anything.
func TestColumnDisplayForm_ScopeControlHidesWhenInapplicable(t *testing.T) {
	f := NewColumnDisplayForm()
	f.SetValues(ColumnDisplayValues{CellTypes: []string{"Label"}})
	if f.scopeCard == nil {
		t.Fatal("option-scope card absent from the form")
	}
	if f.scopeCard.Base().IsVisible() {
		t.Error("scope card visible for a column with nothing to narrow by")
	}

	f.SetValues(ColumnDisplayValues{CellTypes: []string{"Label"}, OptionScopeFields: []string{"kind"}})
	if !f.scopeCard.Base().IsVisible() {
		t.Error("scope card hidden for a column that can be narrowed")
	}
	if f.scopeValue.IsVisible() {
		t.Error("value picker visible before a field is chosen")
	}

	f.SetValues(ColumnDisplayValues{
		CellTypes: []string{"Label"}, OptionScopeFields: []string{"kind"},
		OptionScopeField: "kind", OptionScopeValues: []string{"human", "plugin"},
	})
	if !f.scopeValue.IsVisible() {
		t.Error("value picker hidden after a field was chosen")
	}
}

// showHeaderSwitch finds the Show header switch.
func showHeaderSwitch(t *testing.T, f *ColumnDisplayForm) *inputs.ButtonGroup {
	t.Helper()
	g, _ := core.FindByID(f, "ShowHeaderSwitch").(*inputs.ButtonGroup)
	if g == nil {
		t.Fatal("ShowHeaderSwitch absent")
	}
	return g
}

// The Show header switch is On for a plain column and Off for a HideTitle
// one, and the Header input says what it still does while the header is hidden.
func TestColumnDisplayForm_ShowHeaderSeedsFromValues(t *testing.T) {
	f := NewColumnDisplayForm()
	f.SetValues(ColumnDisplayValues{Header: "Kind", ShowHeader: true})
	if showHeaderSwitch(t, f).Active() != 1 {
		t.Error("plain column: Show header not On")
	}
	if h := f.header.HelperText(); h != "" {
		t.Errorf("shown header carries helper text %q", h)
	}
	f.SetValues(ColumnDisplayValues{Header: "Kind", ShowHeader: false})
	if showHeaderSwitch(t, f).Active() != 0 {
		t.Error("HideTitle column: Show header not Off")
	}
	if h := f.header.HelperText(); h != hiddenHeaderHelper {
		t.Errorf("hidden header helper = %q, want %q", h, hiddenHeaderHelper)
	}
}

// Flipping the switch emits ShowHeader with the new state.
func TestColumnDisplayForm_FlippingShowHeaderEmits(t *testing.T) {
	f := NewColumnDisplayForm()
	f.SetValues(ColumnDisplayValues{Header: "Kind", ShowHeader: true})
	var got []ColumnDisplayChange
	f.SubscribeChanged(func(c ColumnDisplayChange) { got = append(got, c) })
	showHeaderSwitch(t, f).SetSwitchOn(false)
	if len(got) != 1 || got[0] != (ColumnDisplayChange{Field: "ShowHeader", Value: false}) {
		t.Fatalf("flip emitted %+v, want ShowHeader=false", got)
	}
	if h := f.header.HelperText(); h != hiddenHeaderHelper {
		t.Errorf("helper after hiding = %q", h)
	}
}

// rowIconCheckbox finds the Row icon checkbox.
func rowIconCheckbox(t *testing.T, f *ColumnDisplayForm) *inputs.Checkbox {
	t.Helper()
	c, _ := core.FindByID(f, "RowIconCheck").(*inputs.Checkbox)
	if c == nil {
		t.Fatal("RowIconCheck absent")
	}
	return c
}

// A column with known values shows the Row icon checkbox, seeded from the
// column's stored flag; checking emits RowIcon=true and hides each row's
// Colour swatch (the entry's Tone paints the row icon instead), unchecking
// emits RowIcon=false and the swatch returns. A plain column hides the whole
// Values card — checkbox included.
func TestColumnDisplayForm_RowIconToggle(t *testing.T) {
	f, _ := iconForm(t)
	var got []ColumnDisplayChange
	f.SubscribeChanged(func(c ColumnDisplayChange) { got = append(got, c) })
	if f.rowIconCard == nil {
		t.Fatal("row-icon card absent from the form")
	}
	if !f.rowIconCard.Base().IsVisible() {
		t.Error("row-icon card hidden for an Icon cell with values")
	}
	if h, _ := core.FindByID(f, "RowIconHelp").(*inputs.Label); h == nil || h.Text != "Show this column's value icon at the start of each row" {
		t.Errorf("row-icon help = %+v", h)
	}
	if rowIconCheckbox(t, f).Checked() {
		t.Error("Row icon seeded On for a column without RowIcon")
	}

	f.onRowIcon(true)
	if len(got) != 1 || got[0] != (ColumnDisplayChange{Field: "RowIcon", Value: true}) {
		t.Fatalf("checking emitted %+v, want one RowIcon=true change", got)
	}
	for i := 0; i < 2; i++ {
		if w := core.FindByID(f, fmt.Sprintf("ValueIconRow%d-colorField", i)); w == nil || w.Base().IsVisible() {
			t.Errorf("Colour swatch shown for row %d while Row icon is on", i)
		}
	}

	f.onRowIcon(false)
	if len(got) != 2 || got[1] != (ColumnDisplayChange{Field: "RowIcon", Value: false}) {
		t.Fatalf("unchecking emitted %+v, want RowIcon=false", got)
	}
	if w := core.FindByID(f, "ValueIconRow0-colorField"); w == nil || !w.Base().IsVisible() {
		t.Error("Colour swatch hidden after Row icon went off")
	}

	f2 := NewColumnDisplayForm()
	f2.SetValues(ColumnDisplayValues{
		Header: "Connected", CellType: "Icon", CellTypes: []string{"Label", "Icon"},
		IconValues: []string{"true", "false"}, RowIcon: true,
	})
	if !rowIconCheckbox(t, f2).Checked() {
		t.Error("RowIcon=true did not seed the checkbox On")
	}

	f3 := NewColumnDisplayForm()
	f3.SetValues(ColumnDisplayValues{Header: "Name", CellType: "Label", CellTypes: []string{"Label", "Icon"}})
	if f3.rowIconCard.Base().IsVisible() {
		t.Error("row-icon card visible for a plain Label cell")
	}
}

// Each value row has a ColorField after the icon picker.
func TestColumnDisplayForm_EachValueRowHasColorField(t *testing.T) {
	f, _ := iconForm(t)
	for i := 0; i < 2; i++ {
		if _, ok := core.FindByID(f, fmt.Sprintf("ValueIconRow%d-colorField", i)).(*inputs.ColorField); !ok {
			t.Errorf("ValueIconRow%d-colorField absent", i)
		}
	}
}

// An uncoloured entry's field shows the text tone but the entry stays
// colourless; picking a colour emits the full list with that entry's Color.
func TestColumnDisplayForm_PickingValueColorEmitsEntryColor(t *testing.T) {
	f, _ := iconForm(t)
	field := core.FindByID(f, "ValueIconRow0-colorField").(*inputs.ColorField)
	if got := field.ColorValue(); got != theme.TokenColor(theme.ColorOnSurface) {
		t.Errorf("uncoloured field shows %v, want the OnSurface token", got)
	}
	var got []ColumnDisplayChange
	f.SubscribeChanged(func(c ColumnDisplayChange) { got = append(got, c) })
	primary := theme.TokenColor(theme.ColorPrimary)
	field.SetColorValue(primary)
	if len(got) != 1 || got[0].Field != "ValueIcons" {
		t.Fatalf("pick emitted %+v, want one ValueIcons change", got)
	}
	list := got[0].Value.([]ColumnValueIcon)
	want := []ColumnValueIcon{{Value: "true", Icon: "check_circle", Color: primary}, {Value: "false", Icon: ""}}
	if !reflect.DeepEqual(list, want) {
		t.Errorf("emitted %+v, want %+v", list, want)
	}
	// An icon pick elsewhere keeps the colour and still emits none for the rest.
	f.onValueIconPicked("false", "remove")
	list = got[1].Value.([]ColumnValueIcon)
	if list[0].Color != primary || !list[1].Color.IsZero() {
		t.Errorf("after icon pick colours = %+v", list)
	}
}

// Reseeding rebuilds the rows from the working copy, so a stored colour shows.
func TestColumnDisplayForm_ReseedShowsStoredColor(t *testing.T) {
	f := NewColumnDisplayForm()
	success := theme.TokenColor(theme.ColorSuccess)
	f.SetValues(ColumnDisplayValues{
		CellType: "Icon", CellTypes: []string{"Label", "Icon"}, IconValues: []string{"true"},
		ValueIcons: []ColumnValueIcon{{Value: "true", Icon: "check_circle", Color: success}},
	})
	field := core.FindByID(f, "ValueIconRow0-colorField").(*inputs.ColorField)
	if field.ColorValue() != success {
		t.Errorf("rebuilt row shows %v, want %v", field.ColorValue(), success)
	}
}

// TestColumnDisplayForm_HasInnerPadding pins the popover inset: the form root
// carries Space(2) padding on every side (a Popover supplies none), so after
// layout the Header text input's left edge sits at least Space(2) from the
// form's left edge instead of reading as the popover edge.
func TestColumnDisplayForm_HasInnerPadding(t *testing.T) {
	f := NewColumnDisplayForm()
	pad := theme.Active().Tokens.Space(2)
	st := f.Style()
	if st == nil {
		t.Fatal("form has no style")
	}
	if want := (render.Box{Left: pad, Top: pad, Right: pad, Bottom: pad}); st.Padding != want {
		t.Errorf("form padding = %+v, want %+v (Space(2) on every side)", st.Padding, want)
	}
	nat := f.Measure(render.Constraints{MaxW: 2000, MaxH: 4000})
	f.Layout(render.Rect{W: nat.W, H: nat.H})
	header, ok := core.FindByID(f, "HeaderInput").(*inputs.TextInput)
	if !ok {
		t.Fatal("HeaderInput absent from the form")
	}
	if got := header.Bounds().X - f.Bounds().X; got < pad {
		t.Errorf("Header input left inset = %d, want at least Space(2) = %d", got, pad)
	}
}

// TestAlignmentIsSegmentedButtonGroup pins the alignment picker: FindByID
// reports a Segmented ButtonGroup with the four labels Auto / Left / Center /
// Right, clicking member 3 emits ("AlignmentRadio", 3) once, and SetValues
// restores member 1 (Left) silently.
func TestAlignmentIsSegmentedButtonGroup(t *testing.T) {
	f := NewColumnDisplayForm()
	g, ok := core.FindByID(f, "AlignmentRadio").(*inputs.ButtonGroup)
	if !ok {
		t.Fatal("FindByID(AlignmentRadio) is not a *inputs.ButtonGroup")
	}
	if g.Look != inputs.ButtonGroupSegmented {
		t.Errorf("alignment picker Look = %v, want Segmented", g.Look)
	}
	wantLabels := []string{"Auto", "Left", "Center", "Right"}
	if g.Len() != len(wantLabels) {
		t.Fatalf("alignment members = %d, want %d", g.Len(), len(wantLabels))
	}
	for i, want := range wantLabels {
		if b := g.Button(i); b == nil || b.Text != want {
			t.Errorf("member %d = %+v, want Text=%q", i, b, want)
		}
	}

	var got []ColumnDisplayChange
	f.SubscribeChanged(func(c ColumnDisplayChange) { got = append(got, c) })
	// Select is the user-click path (it notifies); SetActive is the silent
	// programmatic restore SetValues uses below.
	g.Select(3)
	if len(got) != 1 || got[0].Field != "AlignmentRadio" || got[0].Value != 3 {
		t.Fatalf("clicking member 3 emitted %+v, want one (AlignmentRadio 3)", got)
	}

	got = nil
	f.SetValues(ColumnDisplayValues{AlignmentRadio: 1})
	if g.Active() != 1 {
		t.Errorf("Active() = %d after SetValues(1), want 1", g.Active())
	}
	if b := g.Button(1); b == nil || b.Text != "Left" {
		t.Errorf("member 1 = %+v, want Text=%q", b, "Left")
	}
	if len(got) != 0 {
		t.Errorf("SetValues emitted %+v, want nothing", got)
	}
}

// partsForm seeds a form with a Rich text column of two parts.
func partsForm(t *testing.T, sample map[string]string) (*ColumnDisplayForm, *[]ColumnDisplayChange) {
	t.Helper()
	f := NewColumnDisplayForm()
	got := &[]ColumnDisplayChange{}
	f.SubscribeChanged(func(c ColumnDisplayChange) { *got = append(*got, c) })
	f.SetValues(ColumnDisplayValues{
		Binding: "subject", CellType: richTextCellType, CellTypes: []string{"Label", richTextCellType},
		TextParts:  []ColumnTextPart{{Field: "subject", Style: "Strong"}, {Field: "snippet", Style: "Muted"}},
		PartFields: []string{"subject", "snippet", "sender"},
		PartSample: sample,
	})
	if len(*got) != 0 {
		t.Fatalf("seeding emitted %+v", *got)
	}
	return f, got
}

func partWidget[T any](t *testing.T, f *ColumnDisplayForm, id string) T {
	t.Helper()
	w, ok := core.FindByID(f, id).(T)
	if !ok {
		t.Fatalf("%s missing", id)
	}
	return w
}

func TestColumnDisplayForm_PartsCardShowsOnlyForRichText(t *testing.T) {
	f, _ := partsForm(t, nil)
	if !f.textPartsCard.Base().IsVisible() {
		t.Error("parts card hidden for Rich text")
	}
	f.SetValues(ColumnDisplayValues{CellType: "Label", CellTypes: []string{"Label", richTextCellType}})
	if f.textPartsCard.Base().IsVisible() {
		t.Error("parts card visible for Label")
	}
}

func TestColumnDisplayForm_SeedingPartsStampsRows(t *testing.T) {
	f, _ := partsForm(t, nil)
	for _, id := range []string{"TextPartRow0", "TextPartRow1"} {
		partWidget[*ColumnTextPartRow](t, f, id)
	}
	if core.FindByID(f, "TextPartRow2") != nil {
		t.Error("third row stamped")
	}
	if partWidget[*inputs.TextInput](t, f, "TextPartRow0-separator").Base().IsVisible() {
		t.Error("first separator visible")
	}
	if partWidget[*inputs.Button](t, f, "TextPartRow0-up").Base().IsVisible() {
		t.Error("first Move up visible")
	}
	if !partWidget[*inputs.Button](t, f, "TextPartRow0-down").Base().IsVisible() {
		t.Error("first Move down hidden")
	}
	if partWidget[*inputs.Button](t, f, "TextPartRow1-down").Base().IsVisible() {
		t.Error("last Move down visible")
	}
	if !partWidget[*inputs.Button](t, f, "TextPartRow1-up").Base().IsVisible() {
		t.Error("last Move up hidden")
	}
}

func TestColumnDisplayForm_AddPartEmitsFullList(t *testing.T) {
	f, got := partsForm(t, nil)
	f.textPartsAdd.OnClick(&core.MouseEvent{})
	want := []ColumnTextPart{{Field: "subject", Style: "Strong"}, {Field: "snippet", Style: "Muted"}, {Field: "sender", Style: "Muted"}}
	if len(*got) != 1 || (*got)[0].Field != "TextParts" || !reflect.DeepEqual((*got)[0].Value, want) {
		t.Fatalf("got %+v", *got)
	}
	partWidget[*ColumnTextPartRow](t, f, "TextPartRow2")
}

func TestColumnDisplayForm_MovePartReorders(t *testing.T) {
	f, got := partsForm(t, nil)
	partWidget[*inputs.Button](t, f, "TextPartRow0-down").OnClick(&core.MouseEvent{})
	want := []ColumnTextPart{{Field: "snippet", Style: "Muted"}, {Field: "subject", Style: "Strong"}}
	if len(*got) != 1 || !reflect.DeepEqual((*got)[0].Value, want) {
		t.Fatalf("got %+v", *got)
	}
}

func TestColumnDisplayForm_RemoveHiddenOnLastPart(t *testing.T) {
	f, got := partsForm(t, nil)
	partWidget[*inputs.Button](t, f, "TextPartRow1-remove").OnClick(&core.MouseEvent{})
	if len(*got) != 1 {
		t.Fatalf("got %+v", *got)
	}
	if partWidget[*inputs.Button](t, f, "TextPartRow0-remove").Base().IsVisible() {
		t.Error("Remove visible on the only part")
	}
}

func TestColumnDisplayForm_StyleAndSeparatorEmit(t *testing.T) {
	f, got := partsForm(t, nil)
	f.setTextPartStyle(1, "Caption")
	f.setTextPartSeparator(1, " | ")
	if len(*got) != 2 {
		t.Fatalf("got %+v", *got)
	}
	want := []ColumnTextPart{{Field: "subject", Style: "Strong"}, {Field: "snippet", Style: "Caption", Separator: " | "}}
	if !reflect.DeepEqual((*got)[1].Value, want) {
		t.Fatalf("got %+v", (*got)[1].Value)
	}
}

func TestColumnDisplayForm_SeedingPartsNeverEmits(t *testing.T) {
	f, got := partsForm(t, map[string]string{"subject": "Hi"})
	f.SetValues(ColumnDisplayValues{CellType: richTextCellType, CellTypes: []string{richTextCellType},
		TextParts: []ColumnTextPart{{Field: "a"}}, PartFields: []string{"a"}})
	if len(*got) != 0 {
		t.Fatalf("emitted %+v", *got)
	}
}

// The Total picker seeds from the column's aggregate ("" reads as None),
// offers the six aggregate options, and emits Aggregate on a pick.
func TestColumnDisplayForm_TotalSeedsAndEmits(t *testing.T) {
	f := NewColumnDisplayForm()
	var got []ColumnDisplayChange
	f.SubscribeChanged(func(c ColumnDisplayChange) { got = append(got, c) })

	f.SetValues(ColumnDisplayValues{CellTypes: []string{"Label"}, Aggregate: "Sum"})
	if f.total == nil {
		t.Fatal("TotalCombo absent from the form")
	}
	if f.total.Selected != 1 || f.total.Options()[f.total.Selected] != "Sum" {
		t.Fatalf("total combo selects %d (%v), want Sum", f.total.Selected, f.total.Options())
	}
	want := []string{"None", "Sum", "Count", "Average", "Min", "Max"}
	if len(f.total.Options()) != len(want) {
		t.Fatalf("total options = %v, want %v", f.total.Options(), want)
	}
	for i, w := range want {
		if f.total.Options()[i] != w {
			t.Fatalf("total options = %v, want %v", f.total.Options(), want)
		}
	}

	f.SetValues(ColumnDisplayValues{CellTypes: []string{"Label"}})
	if f.total.Selected != 0 {
		t.Errorf("unset aggregate lands on %d, want 0 (None)", f.total.Selected)
	}
	if len(got) != 0 {
		t.Fatalf("seeding emitted %+v, want none", got)
	}

	got = nil
	f.onTotalPicked("Max")
	if len(got) != 1 || got[0] != (ColumnDisplayChange{Field: "Aggregate", Value: "Max"}) {
		t.Fatalf("pick emitted %+v, want one (Aggregate Max)", got)
	}
}

func TestColumnDisplayForm_PartsPreviewRendersSample(t *testing.T) {
	f, _ := partsForm(t, map[string]string{"subject": "Hi", "snippet": "there"})
	cols := f.partsPreview.Columns()
	if len(cols) != 1 || len(cols[0].TextParts) != 2 || cols[0].TextParts[0].Style != inputs.TextPartStrong {
		t.Fatalf("cols %+v", cols)
	}
	src := f.partsPreview.Source().(*inputs.SliceSource[inputs.Row])
	if len(src.Items) != 1 || src.Items[0].Record["snippet"] != "there" {
		t.Fatalf("items %+v", src.Items)
	}
	f2, _ := partsForm(t, nil)
	src = f2.partsPreview.Source().(*inputs.SliceSource[inputs.Row])
	if src.Items[0].Record["subject"] != "\u2039subject\u203a" {
		t.Fatalf("placeholder %+v", src.Items[0].Record)
	}
}

// chipForm seeds a Status chip form over two enum values, one of them mapped
// and one Unmapped.
func chipForm(t *testing.T, cellType string) (*ColumnDisplayForm, *[]ColumnDisplayChange) {
	t.Helper()
	f := NewColumnDisplayForm()
	got := &[]ColumnDisplayChange{}
	f.SubscribeChanged(func(c ColumnDisplayChange) { *got = append(*got, c) })
	f.SetValues(ColumnDisplayValues{
		CellType: cellType, CellTypes: []string{"Label", "Icon", "Status chip"},
		IconValues: []string{"open", "blocked"},
		ValueIcons: []ColumnValueIcon{
			{Value: "open", Icon: "circle", Label: "Open", Tone: inputs.ToneInfo, From: "schema"},
			{Value: "blocked", Unmapped: true, From: "schema, new"},
		},
		Readout: &ColumnValuesReadout{Visible: true, Line: "Schema enum"},
	})
	if len(*got) != 0 {
		t.Fatalf("seeding emitted %+v", *got)
	}
	return f, got
}

// TestValuesRowFields: a mapped row edits Label, Icon and Tone and shows its
// From marker and a preview; Color shows for the Icon type and not for Status
// chip; an Unmapped row has no editors, only Map.
func TestValuesRowFields(t *testing.T) {
	f, _ := chipForm(t, "Status chip")
	for _, id := range []string{"ValueIconRow0-label", "ValueIconRow0-picker", "ValueIconRow0-tone", "ValueIconRow0-from", "ValueIconRow0-preview"} {
		if w := core.FindByID(f, id); w == nil || !w.Base().IsVisible() {
			t.Errorf("row 0 lacks %s", id)
		}
	}
	if tb, _ := core.FindByID(f, "ValueIconRow0-label").(*inputs.TextInput); tb == nil || tb.Text() != "Open" || tb.Placeholder() != "open" {
		t.Errorf("Label box = %+v", tb)
	}
	if got := core.FindByID(f, "ValueIconRow0-from").(*inputs.Label).Text; got != "schema" {
		t.Errorf("From = %q", got)
	}
	if w := core.FindByID(f, "ValueIconRow0-colorField"); w == nil || w.Base().IsVisible() {
		t.Error("Color shown for Status chip")
	}
	for _, id := range []string{"ValueIconRow1-label", "ValueIconRow1-picker", "ValueIconRow1-tone"} {
		if w := core.FindByID(f, id); w != nil && w.Base().IsVisible() {
			t.Errorf("Unmapped row has %s", id)
		}
	}
	if b, _ := core.FindByID(f, "ValueIconRow1-map").(*inputs.Button); b == nil || !b.Base().IsVisible() || b.Text != "Map" {
		t.Errorf("Unmapped row button = %+v", b)
	}

	g, _ := chipForm(t, "Icon")
	if w := core.FindByID(g, "ValueIconRow0-colorField"); w == nil || !w.Base().IsVisible() {
		t.Error("Color hidden for the Icon type")
	}
}

// TestToneComboShowsChips: the Tone combo lists every tone, each as a chip
// option of its own colour.
func TestToneComboShowsChips(t *testing.T) {
	opts := toneOptions()
	if len(opts) != len(inputs.Tones()) {
		t.Fatalf("%d tone options, want %d", len(opts), len(inputs.Tones()))
	}
	for i, o := range opts {
		if !o.Chip || o.Tone != inputs.Tones()[i] || o.Label == "" {
			t.Errorf("option %d = %+v, want a labelled chip of tone %v", i, o, inputs.Tones()[i])
		}
	}
	f, _ := chipForm(t, "Status chip")
	combo, _ := core.FindByID(f, "ValueIconRow0-tone").(*inputs.ComboBox)
	if combo == nil || len(combo.Options()) != len(opts) || combo.Selected != int(inputs.ToneInfo) {
		t.Fatalf("Tone combo = %+v", combo)
	}
}

// TestPreviewChipFollowsRow: the preview chip shows the row's label and icon,
// and a Tone pick re-colours it and emits the full list.
func TestPreviewChipFollowsRow(t *testing.T) {
	f, got := chipForm(t, "Status chip")
	pv, _ := core.FindByID(f, "ValueIconRow0-preview").(*inputs.Chip)
	if pv == nil || pv.Text != "Open" || pv.Icon != "circle" || pv.Color != inputs.WidgetColorInfo {
		t.Fatalf("preview = %+v", pv)
	}
	f.onValueTonePicked("open", inputs.ToneWarning)
	if pv.Color != inputs.WidgetColorWarning {
		t.Errorf("preview colour = %v, want Warning", pv.Color)
	}
	f.onValueLabelTyped("open", "Opened")
	if pv.Text != "Opened" {
		t.Errorf("preview text = %q", pv.Text)
	}
	f.onValueLabelTyped("open", "")
	if pv.Text != "open" {
		t.Errorf("empty Label previews %q, want the value", pv.Text)
	}
	last := (*got)[len(*got)-1]
	list, _ := last.Value.([]ColumnValueIcon)
	if last.Field != "ValueIcons" || len(list) != 2 || list[0].Tone != inputs.ToneWarning || list[0].Label != "" {
		t.Errorf("last change = %+v", last)
	}
}

// The form shows another column: what the first one picked is no option of it, and its own
// mapping stays.
func TestColumnDisplayForm_AnotherColumnKeepsItsCellProps(t *testing.T) {
	f := NewColumnDisplayForm()
	f.SetValues(ColumnDisplayValues{CellWidget: "Withdrawn", CellFields: []string{"name"}, CellProps: map[string]string{"Text": "name"}})
	widget := cellTemplateWidgets()[0]
	prop := cellTemplateProps(widget)[0]
	f.SetValues(ColumnDisplayValues{CellWidget: widget, CellFields: []string{"name"}, CellProps: map[string]string{prop: "name"}})
	if f.cellWidget.Value() != widget || f.cellProps[prop] != "name" {
		t.Errorf("shows %q with %v, want %q with %s from name", f.cellWidget.Value(), f.cellProps, widget, prop)
	}
}
