package cards

import (
	"fmt"
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// timelineEnv resolves ds over the tickets schema with an enum state column —
// the mark field's vocabulary.
func timelineEnv(ds **models.Dataset) BindEnv {
	env := panelEnv(ds)
	env.Schema = func(table string) []BindColumn {
		if table != "tickets" {
			return nil
		}
		return []BindColumn{
			{Name: "title", Base: "text", Chip: "text"},
			{Name: "priority", Base: "text", Chip: "text"},
			{Name: "state", Base: "enum", EnumValues: []string{"todo", "doing", "done"}, Chip: "enum"},
		}
	}
	return env
}

// timelinePanel builds a seeded timeline panel over a tickets-bound dataset.
func timelinePanel(t *testing.T) (*TimelineBindPanel, **models.Dataset, *changes) {
	t.Helper()
	ds := panelDataset("tickets")
	dsp := &ds
	p := NewTimelineBindPanel(timelineEnv(dsp))
	var got changes
	p.SubscribeChanged(got.record)
	p.Snap(ds)
	p.Seed(ds)
	p.SetDataset(ds)
	return p, dsp, &got
}

// Seeding guesses the title-ish headline and never guesses the mark; a slot
// pick writes the spec and publishes a structural change; the slot combos
// offer the source's fields, optional slots leading with "none".
func TestTimelineBindPanel_MapsFields(t *testing.T) {
	p, dsp, got := timelinePanel(t)
	ds := *dsp
	if ds.Timeline == nil || ds.Timeline.TitleField != "title" {
		t.Fatalf("seeded spec = %+v, want title", ds.Timeline)
	}
	if ds.Timeline.MarkField != "" {
		t.Errorf("seeded MarkField = %q, want no mark guess", ds.Timeline.MarkField)
	}
	if got.structural+got.dataOnly != 0 {
		t.Errorf("seeding published %+v — seeding is not an edit", *got)
	}
	action, _ := p.actionSlot.(*ComboSlot)
	if action == nil {
		t.Fatalf("action slot = %T, want the plain ComboSlot with no host factory", p.actionSlot)
	}
	if opts := action.Options(); len(opts) != 4 || opts[0] != "" {
		t.Errorf("action options = %v, want none + the 3 source fields", opts)
	}
	p.applySlot("action", "priority")
	if ds.Timeline.ActionField != "priority" {
		t.Errorf("ActionField = %q, want priority", ds.Timeline.ActionField)
	}
	if got.structural != 1 {
		t.Errorf("structural changes = %d, want 1", got.structural)
	}
	ds.Timeline.TitleField = "priority"
	p.Seed(ds)
	if ds.Timeline.TitleField != "priority" {
		t.Error("Seed rewrote an authored spec")
	}
}

// Done waits on the feed's line: a spec with neither Action nor Title blocks
// it; either field unblocks it.
func TestTimelineBindPanel_DoneNeedsLine(t *testing.T) {
	ds := panelDataset("tickets")
	dsp := &ds
	p := NewTimelineBindPanel(timelineEnv(dsp))
	p.SetDataset(ds)
	if reason := p.DoneReason(); reason == "" {
		t.Fatal("unbound panel reports Done ready — the feed needs a line first")
	}
	ds.Timeline = &models.TimelineSpec{TitleField: "title"}
	if reason := p.DoneReason(); reason != "" {
		t.Errorf("DoneReason with a title = %q, want ready", reason)
	}
	ds.Timeline = &models.TimelineSpec{ActionField: "state"}
	if reason := p.DoneReason(); reason != "" {
		t.Errorf("DoneReason with an action = %q, want ready", reason)
	}
	ds.Timeline = &models.TimelineSpec{BodyField: "title"}
	if reason := p.DoneReason(); reason == "" {
		t.Error("DoneReason with only a body reports ready — the feed needs action or title")
	}
}

// The mark rows stamp from the mark field's enum values; an icon or tone pick
// writes the value's mark entry data-only, and the rows never carry a colour.
func TestTimelineBindPanel_MarksTonesOnly(t *testing.T) {
	p, dsp, got := timelinePanel(t)
	ds := *dsp
	p.applySlot("mark", "state")
	p.SetDataset(ds)
	if values := p.markValues(); len(values) != 3 || values[0] != "todo" {
		t.Fatalf("mark values = %v, want the state column's enum list", values)
	}
	rows := p.marks.Children()
	if len(rows) != 3 {
		t.Fatalf("three values stamped %d rows, want 3", len(rows))
	}
	for i, ch := range rows {
		row, ok := ch.(*TimelineMarkRow)
		if !ok {
			t.Fatalf("row %d is %T, want *TimelineMarkRow", i, ch)
		}
		if id := row.ID(); id != fmt.Sprintf("TimelineMarkRow%d", i) {
			t.Errorf("row %d id = %q, want TimelineMarkRow%d", i, id, i)
		}
		if core.FindByID(row, fmt.Sprintf("TimelineMarkRow%d-colorField", i)) != nil {
			t.Errorf("row %d offers a colour field — a mark's colour is its tone", i)
		}
	}

	row, _ := rows[0].(*TimelineMarkRow)
	row.onIconPicked(inputs.ComboChangeEvent{Value: "check_circle"})
	row.onTonePicked(inputs.ComboChangeEvent{Index: int(inputs.ToneSuccess)})
	if len(ds.Timeline.Marks) != 1 {
		t.Fatalf("marks = %+v, want one entry", ds.Timeline.Marks)
	}
	m := ds.Timeline.Marks[0]
	if m.Value != "todo" || m.Icon != "check_circle" || m.Tone != inputs.ToneSuccess {
		t.Errorf("mark = %+v, want todo with the icon and the success tone", m)
	}
	if !m.Color.IsZero() {
		t.Error("a tone pick authored a colour — a mark's colour is its tone")
	}
	if got.structural != 1 || got.dataOnly != 2 {
		t.Errorf("changes = %+v, want 1 structural (the mark slot) + 2 data-only (the row picks)", *got)
	}

	// A second pick on the same value updates the entry in place.
	row.onIconPicked(inputs.ComboChangeEvent{Value: iconNone})
	if len(ds.Timeline.Marks) != 1 || ds.Timeline.Marks[0].Icon != "" {
		t.Errorf("marks after clearing = %+v, want the entry's icon cleared in place", ds.Timeline.Marks)
	}
}

// The mark list offers the schema's enum values plus any further values the
// author confirmed from a data scan (the entries authored in the node's
// column props), each value once and in enum-then-confirmed order.
func TestTimelineBindPanel_MarksOfferConfirmedValues(t *testing.T) {
	ds := panelDataset("tickets")
	ds.Columns = []models.ColumnBinding{
		{Field: "title"},
		{Field: "priority"},
		{Field: "state"},
	}
	ds.Timeline = &models.TimelineSpec{TitleField: "title", MarkField: "state"}
	dsp := &ds
	env := timelineEnv(dsp)
	// The author confirmed a data scan on the state column: "backlog" is a
	// real value the enum does not declare.
	env.Node = func() *models.NodeJSON {
		return &models.NodeJSON{
			Type: "Timeline",
			ID:   "feed",
			Props: map[string]interface{}{
				"Columns": []interface{}{
					map[string]interface{}{"Title": "Title"},
					map[string]interface{}{"Title": "Priority"},
					map[string]interface{}{
						"Title": "State",
						"ValueIcons": []interface{}{
							map[string]interface{}{"Value": "backlog"},
							map[string]interface{}{"Value": "done", "Icon": "check"},
						},
					},
				},
			},
		}
	}
	p := NewTimelineBindPanel(env)
	p.SetDataset(ds)

	values := p.markValues()
	want := []string{"todo", "doing", "done", "backlog"}
	if len(values) != len(want) {
		t.Fatalf("markValues = %v, want %v", values, want)
	}
	for i, v := range want {
		if values[i] != v {
			t.Errorf("markValues[%d] = %q, want %q", i, values[i], v)
		}
	}
}
