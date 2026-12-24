package pages

import (
	"context"
	"encoding/json"
	"errors"
	"example.com/garnish/internal/testwait"
	"fmt"
	"strings"
	"testing"
	"time"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// valuesRig is a one-column Table binding with the column display popover's
// Values card under test: a fake distinct fetch and a fixed clock stand in for
// the server and the date.
type valuesRig struct {
	t         *testing.T
	ct        *ConfigureBinding
	doc       *models.Document
	committed int
	fetch     func() ([]string, error)
	fetches   int
}

// newValuesRig binds column 0 to field over meta; col is the column's authored
// map ("Title" is added), note the dataset's Values note (nil = none).
func newValuesRig(t *testing.T, meta []schemaColumn, field string, col map[string]interface{}, note *models.ColumnValues) *valuesRig {
	t.Helper()
	doc := tableBindingDoc()
	doc.Datasets[0].Columns = []models.ColumnBinding{{Field: field, Values: note}}
	r := &valuesRig{t: t, doc: doc}
	cx := testBindingContext(doc, "grid", bindRows, &r.committed)
	cx.columnsMeta = func(string) []schemaColumn { return meta }
	cx.fetchDistinct = func(_ context.Context, table, f string, limit int) ([]string, error) {
		r.fetches++
		if limit != valuesCap+1 {
			t.Errorf("fetch limit = %d, want %d", limit, valuesCap+1)
		}
		if table != "tickets" || f != field {
			t.Errorf("fetch %s.%s, want tickets.%s", table, f, field)
		}
		if r.fetch == nil {
			return nil, errors.New("no fake")
		}
		return r.fetch()
	}
	cx.now = func() time.Time { return time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC) }
	r.ct = NewConfigureBinding()
	r.ct.Configure("grid", cx)
	if col == nil {
		col = map[string]interface{}{}
	}
	col["Title"] = "Col"
	doc.FindByID("grid").Props["Columns"] = []interface{}{col}
	return r
}

// open opens the column's popover and waits for the on-open check.
func (r *valuesRig) open() *inputs.Popover {
	r.t.Helper()
	r.ct.openColumnDisplay(0, "", core.NewBaseWidget("values-anchor"))
	if r.ct.displayPopover == nil {
		r.t.Fatal("popover did not open")
	}
	r.wait()
	return r.ct.displayPopover
}

// wait pumps Poll until the panel's scan has been delivered.
func (r *valuesRig) wait() {
	r.t.Helper()
	testwait.UntilDo(r.t, 2*time.Second, "scan to be delivered", r.ct.pollValues, func() bool {
		p := valuesPanels[r.ct]
		return p == nil || (p.scanning == scanNone && p.results == nil)
	})
}

func (r *valuesRig) panel() *valuesPanel { return valuesPanels[r.ct] }

// snap is the document state a read-only action must not change: the Columns
// prop and the dataset's columns.
func (r *valuesRig) snap() string {
	a, _ := json.Marshal(r.doc.FindByID("grid").Props["Columns"])
	b, _ := json.Marshal(r.doc.Datasets[0].Columns)
	return string(a) + string(b)
}

func (r *valuesRig) colMap() map[string]interface{} {
	m, _ := colMaps(r.doc.FindByID("grid"))[0].(map[string]interface{})
	return m
}

func rowPartID(part string, i int) string { return fmt.Sprintf("ValueIconRow%d-%s", i, part) }

func (r *valuesRig) button(id string) *inputs.Button {
	b, _ := core.FindByID(r.ct.displayPopover, id).(*inputs.Button)
	if b != nil && strings.HasPrefix(id, "ValueIconRow") && !b.Base().IsVisible() {
		return nil
	}
	return b
}

// shown reports whether the control exists and is visible.
func (r *valuesRig) shown(id string) bool {
	w := core.FindByID(r.ct.displayPopover, id)
	return w != nil && w.Base().IsVisible()
}

func (r *valuesRig) readout() string {
	l, _ := core.FindByID(r.ct.displayPopover, "ValuesFromLine").(*inputs.Label)
	if l == nil {
		r.t.Fatal("no read-out line")
	}
	return l.Text
}

func (r *valuesRig) label(id string) string {
	l, _ := core.FindByID(r.ct.displayPopover, id).(*inputs.Label)
	if l == nil {
		return ""
	}
	if strings.HasPrefix(id, "ValueIconRow") && !l.Base().IsVisible() {
		return ""
	}
	return l.Text
}

func (r *valuesRig) values() []map[string]interface{} {
	var out []map[string]interface{}
	for _, e := range nodeEntries(r.colMap()["ValueIcons"]) {
		out = append(out, e)
	}
	return out
}

func nodeEntries(v interface{}) []map[string]interface{} {
	var out []map[string]interface{}
	switch l := v.(type) {
	case []interface{}:
		for _, e := range l {
			if m, ok := e.(map[string]interface{}); ok {
				out = append(out, m)
			}
		}
	case []map[string]interface{}:
		out = l
	}
	return out
}

var statusMeta = []schemaColumn{{Name: "status", Base: "enum", EnumValues: []string{"open", "in_review", "blocked", "done"}}}
var priorityMeta = []schemaColumn{{Name: "priority", Base: "text"}}

// TestValuesFromEnumPrefillsLocked: picking Status chip on an enum column
// writes the schema's values in order with readable Labels, the schema note and
// ValueStyle Chip; the read-out names the schema and no control can add,
// scan or remove.
func TestValuesFromEnumPrefillsLocked(t *testing.T) {
	r := newValuesRig(t, statusMeta, "status", nil, nil)
	r.open()
	r.panel().pickCellType(statusChipCellType)

	m := r.colMap()
	if m["ValueStyle"] != "Chip" {
		t.Errorf("ValueStyle = %v, want Chip", m["ValueStyle"])
	}
	want := []string{"Open", "In review", "Blocked", "Done"}
	got := r.values()
	if len(got) != 4 {
		t.Fatalf("ValueIcons = %v, want four", got)
	}
	for i, e := range got {
		if e["Label"] != want[i] {
			t.Errorf("entry %d Label = %v, want %q", i, e["Label"], want[i])
		}
		if _, has := e["Tone"]; has {
			t.Errorf("entry %d wrote a neutral Tone: %v", i, e)
		}
	}
	if n := r.doc.Datasets[0].Columns[0].Values; n == nil || n.Source != "schema" || n.At != "" || n.Rows != 0 {
		t.Errorf("Values note = %+v, want {Source: schema}", n)
	}
	if line := r.readout(); !strings.HasPrefix(line, "Schema enum") {
		t.Errorf("read-out = %q, want it to start with Schema enum", line)
	}
	for _, id := range []string{"ValuesSuggest", "ValuesConfirm", "ValuesDiscard", "ValuesRescan"} {
		if r.shown(id) {
			t.Errorf("%s shown for an enum column", id)
		}
	}
	for i := 0; i < 4; i++ {
		for _, id := range []string{"ValueMap", "ValueAdd", "ValueRemove"} {
			if core.FindByID(r.ct.displayPopover, fmt.Sprintf("%s%d", id, i)) != nil {
				t.Errorf("%s%d exists on a locked schema row", id, i)
			}
		}
	}
}

// suggest opens a text column's popover on the Status chip type, scans with
// values and waits.
func suggest(t *testing.T, vals []string) *valuesRig {
	t.Helper()
	r := newValuesRig(t, priorityMeta, "priority", nil, nil)
	r.fetch = func() ([]string, error) { return vals, nil }
	r.open()
	r.panel().pickCellType(statusChipCellType)
	return r
}

// TestSuggestWritesNothingUntilConfirm: a scan lists "suggested" rows and the
// document stays byte-identical, through an edit made while pending; Confirm
// then writes the list and the data note in one commit (one undo step).
func TestSuggestWritesNothingUntilConfirm(t *testing.T) {
	r := suggest(t, nil)
	r.fetch = func() ([]string, error) { return []string{"low", "normal", "high"}, nil }
	before, commits := r.snap(), r.committed
	if !r.shown("ValuesSuggest") || r.readout() != "Data · not scanned yet" {
		t.Fatalf("want Suggest and 'not scanned yet', got %q", r.readout())
	}
	r.button("ValuesSuggest").TriggerClick()
	r.wait()

	for i := 0; i < 3; i++ {
		if got := r.label(rowPartID("from", i)); got != "suggested" {
			t.Errorf("row %d From = %q, want suggested", i, got)
		}
	}
	if r.snap() != before || r.committed != commits {
		t.Fatal("suggestions reached the document")
	}
	list := r.panel().rows()
	list[2].Tone = inputs.ToneError
	r.panel().onChange(cards.ColumnDisplayChange{Field: "ValueIcons", Value: list})
	if r.snap() != before || r.committed != commits {
		t.Fatal("an edit made while pending reached the document")
	}
	confirm := r.button("ValuesConfirm")
	if confirm == nil || !confirm.Base().IsVisible() || confirm.Text != "Confirm 3 values" {
		t.Fatalf("Confirm button = %+v", confirm)
	}
	confirm.TriggerClick()

	if r.committed != commits+1 {
		t.Errorf("confirm made %d commits, want exactly 1 (one undo step)", r.committed-commits)
	}
	got := r.values()
	if len(got) != 3 || got[2]["Value"] != "high" || got[2]["Tone"] != "error" || got[0]["Value"] != "low" {
		t.Errorf("ValueIcons = %v", got)
	}
	want := models.ColumnValues{Source: "data", At: "2026-11-27", Rows: 3}
	if n := r.doc.Datasets[0].Columns[0].Values; n == nil || *n != want {
		t.Errorf("Values note = %+v, want %+v", n, want)
	}
	if !strings.Contains(r.readout(), "confirmed on 2026-11-27 (3 values found)") || !r.shown("ValuesRescan") {
		t.Errorf("after confirm: %q", r.readout())
	}
}

// TestSuggestOverCapOffersNoConfirm: more than the cap says so, offers only
// Discard, and writes nothing.
func TestSuggestOverCapOffersNoConfirm(t *testing.T) {
	r := suggest(t, nil)
	var many []string
	for i := 0; i < valuesCap+1; i++ {
		many = append(many, fmt.Sprintf("v%d", i))
	}
	r.fetch = func() ([]string, error) { return many, nil }
	before := r.snap()
	r.button("ValuesSuggest").TriggerClick()
	r.wait()
	if !strings.Contains(r.readout(), "more than 50 distinct values") {
		t.Errorf("read-out = %q", r.readout())
	}
	if r.shown("ValuesConfirm") || !r.shown("ValuesDiscard") {
		t.Error("over the cap: want Discard and no Confirm")
	}
	if r.snap() != before {
		t.Error("the document changed")
	}
}

// TestDiscardDropsSuggestions: Discard leaves the document alone and the
// read-out back at "not scanned yet".
func TestDiscardDropsSuggestions(t *testing.T) {
	r := suggest(t, []string{"a", "b"})
	before := r.snap()
	r.button("ValuesSuggest").TriggerClick()
	r.wait()
	if !r.shown("ValuesDiscard") {
		t.Fatal("no Discard while pending")
	}
	r.button("ValuesDiscard").TriggerClick()
	if r.readout() != "Data · not scanned yet" || !r.shown("ValuesSuggest") {
		t.Errorf("after Discard: %q", r.readout())
	}
	if r.snap() != before {
		t.Error("the document changed")
	}
	if r.shown(rowPartID("from", 0)) {
		t.Error("suggested rows survived Discard")
	}
}

func confirmedPriority() map[string]interface{} {
	return map[string]interface{}{
		"ValueStyle": "Chip",
		"ValueIcons": []interface{}{
			map[string]interface{}{"Value": "low", "Icon": "", "Label": "Low"},
			map[string]interface{}{"Value": "normal", "Icon": "", "Label": "Normal"},
			map[string]interface{}{"Value": "high", "Icon": "", "Label": "High", "Tone": "error"},
		},
	}
}

var dataNote = &models.ColumnValues{Source: "data", At: "2026-11-01", Rows: 3}

// TestRescanAddsUnmappedSeenInData: Re-scan lists a new value as an Unmapped
// row with Add to list, writes nothing, and Add to list appends it.
func TestRescanAddsUnmappedSeenInData(t *testing.T) {
	r := newValuesRig(t, priorityMeta, "priority", confirmedPriority(), dataNote)
	r.fetch = func() ([]string, error) { return []string{"low", "normal", "high"}, nil }
	r.open()
	if !r.shown("ValuesRescan") {
		t.Fatal("no Re-scan on a confirmed list")
	}
	if core.FindByID(r.ct.displayPopover, "ValueIconRow3") != nil {
		t.Fatal("an unmapped row before the new value exists")
	}
	r.fetch = func() ([]string, error) { return []string{"low", "normal", "high", "urgent"}, nil }
	before, commits := r.snap(), r.committed
	r.button("ValuesRescan").TriggerClick()
	r.wait()
	add := r.button(rowPartID("map", 3))
	if add == nil || add.Text != "Add to list" {
		t.Fatalf("row 3 button = %+v, want Add to list", add)
	}
	if got := r.label(rowPartID("from", 3)); got != "seen in data" {
		t.Errorf("From = %q", got)
	}
	if r.snap() != before || r.committed != commits {
		t.Fatal("Re-scan wrote the document")
	}
	add.TriggerClick()
	got := r.values()
	if len(got) != 4 || got[3]["Value"] != "urgent" {
		t.Errorf("ValueIcons = %v, want urgent appended", got)
	}
	if r.committed != commits+1 {
		t.Errorf("Add made %d commits", r.committed-commits)
	}
}

// TestUnmappedRowsOnOpen: a schema value the file lacks opens as an Unmapped
// row with Map; a stale file entry is marked and kept; opening writes nothing.
func TestUnmappedRowsOnOpen(t *testing.T) {
	meta := []schemaColumn{{Name: "status", Base: "enum", EnumValues: []string{"open", "in_review", "blocked", "done", "escalated"}}}
	col := map[string]interface{}{"ValueStyle": "Chip", "ValueIcons": []interface{}{
		map[string]interface{}{"Value": "open", "Icon": "", "Label": "Open"},
		map[string]interface{}{"Value": "in_review", "Icon": ""},
		map[string]interface{}{"Value": "blocked", "Icon": ""},
		map[string]interface{}{"Value": "done", "Icon": ""},
		map[string]interface{}{"Value": "archived", "Icon": ""},
	}}
	r := newValuesRig(t, meta, "status", col, &models.ColumnValues{Source: "schema"})
	before, commits := r.snap(), r.committed
	r.open()
	if r.snap() != before || r.committed != commits {
		t.Fatal("opening wrote the document")
	}
	if got := r.label(rowPartID("value", 4)); got != "escalated" {
		t.Fatalf("row 4 = %q, want escalated", got)
	}
	if b := r.button(rowPartID("map", 4)); b == nil || b.Text != "Map" {
		t.Errorf("escalated button = %+v, want Map", b)
	}
	if got := r.label(rowPartID("from", 4)); got != "schema, new" {
		t.Errorf("escalated From = %q", got)
	}
	if got := r.label(rowPartID("value", 5)); got != "archived" || r.label(rowPartID("from", 5)) != "not in schema" {
		t.Errorf("row 5 = %q / %q, want archived / not in schema", got, r.label(rowPartID("from", 5)))
	}
	if r.button(rowPartID("remove", 5)) == nil {
		t.Error("the stale entry has no Remove from list")
	}
	pv, _ := core.FindByID(r.ct.displayPopover, rowPartID("preview", 4)).(*inputs.Chip)
	if pv == nil || pv.Color != inputs.ToneNeutral.WidgetColor() {
		t.Errorf("unmapped preview = %+v, want a neutral chip", pv)
	}
	// An edit saves the stale entry and not the unmapped value.
	list := r.panel().rows()
	list[0].Label = "Opened"
	r.panel().onChange(cards.ColumnDisplayChange{Field: "ValueIcons", Value: list})
	got := r.values()
	if len(got) != 5 || got[4]["Value"] != "archived" {
		t.Errorf("saved ValueIcons = %v, want the five file entries", got)
	}
}

// TestOpenScansTextListForNewValues: a data-noted column checks the data on
// open; a new value is an Unmapped row, a failed check adds none and says so.
func TestOpenScansTextListForNewValues(t *testing.T) {
	r := newValuesRig(t, priorityMeta, "priority", confirmedPriority(), dataNote)
	r.fetch = func() ([]string, error) { return []string{"low", "normal", "high", "urgent"}, nil }
	before := r.snap()
	r.open()
	if r.fetches != 1 {
		t.Errorf("open ran %d fetches, want 1", r.fetches)
	}
	if b := r.button(rowPartID("map", 3)); b == nil || b.Text != "Add to list" {
		t.Errorf("no Unmapped urgent row: %+v", b)
	}
	if r.snap() != before {
		t.Error("open wrote the document")
	}
	r.ct.displayPopover.Dismiss()

	r = newValuesRig(t, priorityMeta, "priority", confirmedPriority(), dataNote)
	r.fetch = func() ([]string, error) { return nil, errors.New("boom") }
	r.open()
	if got := r.label("ValuesNotice"); got != "Couldn't check the data for new values" || !r.shown("ValuesNotice") {
		t.Errorf("notice = %q", got)
	}
	if core.FindByID(r.ct.displayPopover, "ValueIconRow3") != nil {
		t.Error("a failed check added rows")
	}
}

// TestLabelSurvivesDialog: an authored Label and Tone survive opening the
// popover and changing one icon (the form used to drop every Label).
func TestLabelSurvivesDialog(t *testing.T) {
	meta := []schemaColumn{{Name: "status", Base: "enum", EnumValues: []string{"open", "done"}}}
	col := map[string]interface{}{"ValueIcons": []interface{}{
		map[string]interface{}{"Value": "open", "Icon": "circle", "Label": "Still open", "Tone": "info"},
		map[string]interface{}{"Value": "done", "Icon": "check", "Label": "Finished", "Tone": "success"},
	}}
	r := newValuesRig(t, meta, "status", col, nil)
	r.open()
	if tb, _ := core.FindByID(r.ct.displayPopover, rowPartID("label", 1)).(*inputs.TextInput); tb == nil || tb.Text() != "Finished" {
		t.Errorf("Label box = %+v, want Finished", tb)
	}
	list := r.panel().rows()
	list[0].Icon = "star"
	r.panel().onChange(cards.ColumnDisplayChange{Field: "ValueIcons", Value: list})
	got := r.values()
	if len(got) != 2 || got[0]["Icon"] != "star" || got[0]["Label"] != "Still open" || got[1]["Label"] != "Finished" ||
		got[0]["Tone"] != "info" || got[1]["Tone"] != "success" {
		t.Errorf("ValueIcons = %v, want Labels and Tones kept", got)
	}
}

// TestValuesPanel_RowIconHidesColor: with Row icon on, the value rows keep
// their Icon picker and Tone combo and lose the Colour swatch; the column map
// gains RowIcon while it is on and loses it again when the toggle goes off.
func TestValuesPanel_RowIconHidesColor(t *testing.T) {
	meta := []schemaColumn{{Name: "status", Base: "enum", EnumValues: []string{"open", "done"}}}
	col := map[string]interface{}{"ValueIcons": []interface{}{
		map[string]interface{}{"Value": "open", "Icon": "circle", "Tone": "info"},
		map[string]interface{}{"Value": "done", "Icon": "check", "Tone": "success"},
	}}
	r := newValuesRig(t, meta, "status", col, nil)
	r.open()
	cb, _ := core.FindByID(r.ct.displayPopover, "RowIconCheck").(*inputs.Checkbox)
	if cb == nil {
		t.Fatal("no Row icon checkbox for a column with a value list")
	}
	for _, part := range []string{"picker", "tone", "colorField"} {
		if !r.shown(rowPartID(part, 0)) {
			t.Errorf("row 0 %s hidden before Row icon", part)
		}
	}
	clickRowIcon(t, cb)
	if r.colMap()["RowIcon"] != true {
		t.Errorf("RowIcon = %v after checking, want true", r.colMap()["RowIcon"])
	}
	if !r.shown(rowPartID("picker", 0)) || !r.shown(rowPartID("tone", 0)) {
		t.Error("Row icon on removed the Icon picker or the Tone combo")
	}
	if r.shown(rowPartID("colorField", 0)) {
		t.Error("Colour swatch offered while Row icon is on")
	}
	clickRowIcon(t, cb)
	if _, has := r.colMap()["RowIcon"]; has {
		t.Errorf("RowIcon key still present after unchecking: %v", r.colMap())
	}
	if !r.shown(rowPartID("colorField", 0)) {
		t.Error("Colour swatch not restored after Row icon went off")
	}
}

func options(m map[string]interface{}) []string {
	em, _ := m["Editor"].(map[string]interface{})
	var out []string
	if em == nil {
		return nil
	}
	for _, o := range em["Options"].([]interface{}) {
		out = append(out, o.(string))
	}
	return out
}

// TestChoiceEditorFollowsValues: a Choice editor's Options are the list's
// values after confirm, Map and Remove, and the Editing card shows them
// read-only.
func TestChoiceEditorFollowsValues(t *testing.T) {
	r := suggest(t, nil)
	r.colMap()["Editor"] = map[string]interface{}{"Kind": "Choice", "Options": []interface{}{"stale"}}
	r.fetch = func() ([]string, error) { return []string{"low", "normal", "high"}, nil }
	r.button("ValuesSuggest").TriggerClick()
	r.wait()
	r.button("ValuesConfirm").TriggerClick()
	if got := options(r.colMap()); strings.Join(got, ",") != "low,normal,high" {
		t.Fatalf("Options after confirm = %v", got)
	}
	card, _ := core.FindByID(r.ct.displayPopover, "column-editor-form").(*cards.ColumnEditorForm)
	if box := core.FindByID(card, "OptionsFromBox"); box == nil || len(box.Children()) != 3 {
		t.Error("the Editing card does not show the options as chips")
	}
	if chips := core.FindByID(card, "OptionsChips"); chips != nil && chips.Base().IsVisible() {
		t.Error("the static ChipInput is editable beside a value list")
	}
	r.button(rowPartID("remove", 0)).TriggerClick()
	if got := options(r.colMap()); strings.Join(got, ",") != "normal,high" {
		t.Errorf("Options after Remove = %v", got)
	}

	meta := []schemaColumn{{Name: "status", Base: "enum", EnumValues: []string{"open", "done", "escalated"}}}
	col := map[string]interface{}{
		"ValueStyle": "Chip",
		"ValueIcons": []interface{}{map[string]interface{}{"Value": "open", "Icon": ""}, map[string]interface{}{"Value": "done", "Icon": ""}},
		"Editor":     map[string]interface{}{"Kind": "Choice", "Options": []interface{}{"open", "done"}},
	}
	e := newValuesRig(t, meta, "status", col, &models.ColumnValues{Source: "schema"})
	e.open()
	e.button(rowPartID("map", 2)).TriggerClick()
	if got := options(e.colMap()); strings.Join(got, ",") != "open,done,escalated" {
		t.Errorf("Options after Map = %v", got)
	}
}

// TestRelationShowsLaterStage: a relation path names the related table and the
// later stage, offers neither value cell type and lists no rows.
func TestRelationShowsLaterStage(t *testing.T) {
	meta := []schemaColumn{{Name: "stateId", Base: "uuid", IsFK: true, FKTable: "workflowStates"}}
	r := newValuesRig(t, meta, "state.name", nil, nil)
	r.open()
	line := r.readout()
	if !strings.Contains(line, "Related table") || !strings.Contains(line, "workflowStates") || !strings.Contains(line, "later stage") {
		t.Errorf("read-out = %q", line)
	}
	types := r.ct.cellTypesForColumn(r.ct.dataset(), 0)
	if contains(types, iconCellType) || contains(types, statusChipCellType) {
		t.Errorf("relation offers value cell types: %v", types)
	}
	for _, id := range []string{"ValuesSuggest", "ValuesConfirm", "ValuesDiscard", "ValuesRescan", "ValueIconBox"} {
		if r.shown(id) {
			t.Errorf("%s shown for a relation", id)
		}
	}
}

// TestStatusChipColumnSavesAndReloads: a confirmed chip column saves, loads
// and saves byte-identically, with the ValueStyle and the Tones in the file.
func TestStatusChipColumnSavesAndReloads(t *testing.T) {
	r := suggest(t, []string{"low", "normal", "high"})
	r.button("ValuesSuggest").TriggerClick()
	r.wait()
	list := r.panel().rows()
	list[2].Tone = inputs.ToneError
	r.panel().onChange(cards.ColumnDisplayChange{Field: "ValueIcons", Value: list})
	r.button("ValuesConfirm").TriggerClick()

	reg := catalog.New()
	first, err := gowrite.Build("issues.glimmer.go", r.doc, reg, "pages")
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	src := string(first)
	for _, want := range []string{"ValueStyle: inputs.ValueStyleChip", "Tone: inputs.ToneError", `Label: "High"`} {
		if !strings.Contains(src, want) {
			t.Errorf("saved file lacks %q:\n%s", want, src)
		}
	}
	doc2, err := goread.ParseSource("issues.glimmer.go", first, reg)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	second, err := gowrite.Build("issues.glimmer.go", doc2, reg, "pages")
	if err != nil {
		t.Fatalf("rebuild: %v", err)
	}
	if string(first) != string(second) {
		t.Errorf("save, load, save is not byte-identical:\n--- first\n%s\n--- second\n%s", first, second)
	}
}
