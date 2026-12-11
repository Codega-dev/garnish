package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestNewPageChoiceCardDeclaresMeta checks the card declares its binding
// line: one meta label in the body, the outlined selectable look, and the
// shared fixed width — all without laying anything out.
func TestNewPageChoiceCardDeclaresMeta(t *testing.T) {
	c := NewNewPageChoiceCard("x")
	kids := c.Body().Children()
	if len(kids) != 1 {
		t.Fatalf("body holds %d children, want exactly [x-meta]", len(kids))
	}
	if got := kids[0].ID(); got != "x-meta" {
		t.Errorf("body child id = %q, want %q", got, "x-meta")
	}
	if c.CardVariant != inputs.CardOutlined {
		t.Errorf("CardVariant = %v, want CardOutlined", c.CardVariant)
	}
	if !c.Selectable {
		t.Error("card is not selectable")
	}
	if got := c.Base().Hints.Min.W; got != newPageCardW {
		t.Errorf("fixed min width = %d, want newPageCardW %d", got, newPageCardW)
	}
	if got := c.Base().Hints.Max.W; got != newPageCardW {
		t.Errorf("fixed max width = %d, want newPageCardW %d", got, newPageCardW)
	}
}

// pickerEntrySuffix is the id suffix buildCard derives from the entry.
func pickerEntrySuffix(e newPageEntry) string {
	switch e.kind {
	case NewPageBlank:
		return "blank"
	case NewPageBlankDialog:
		return "blank-dialog"
	default:
		return e.tmpl.ID
	}
}

// gridChildIDs collects the ids of the new-page-grid's children in order.
func gridChildIDs(t *testing.T, d *NewPageDialog) []string {
	t.Helper()
	grid, ok := core.FindByID(d, "new-page-grid").(*inputs.Container)
	if !ok || grid == nil {
		t.Fatal("new-page-grid not found")
	}
	var out []string
	for _, w := range grid.Children() {
		out = append(out, w.ID())
	}
	return out
}

// checkPickerGridMatchesEntries asserts the grid's children are exactly one
// card per entry in order, each carrying exactly its own meta label, visible
// exactly when it has text.
func checkPickerGridMatchesEntries(t *testing.T, d *NewPageDialog) {
	t.Helper()
	var want []string
	for _, e := range d.entries {
		want = append(want, "new-page-card-"+pickerEntrySuffix(e))
	}
	got := gridChildIDs(t, d)
	if len(got) != len(want) {
		t.Fatalf("grid holds %d children %q, want %d %q", len(got), got, len(want), want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("grid children = %q, want %q", got, want)
		}
	}
	for _, e := range d.entries {
		if e.card == nil {
			t.Fatalf("entry %q has no card", want)
		}
		kids := e.card.Body().Children()
		if len(kids) != 1 {
			t.Errorf("card %q body holds %d children, want exactly [%s-meta]",
				e.card.ID(), len(kids), e.card.ID())
			continue
		}
		if got := kids[0].ID(); got != e.card.ID()+"-meta" {
			t.Errorf("card %q body child id = %q, want %q",
				e.card.ID(), got, e.card.ID()+"-meta")
		}
		lbl, ok := core.FindByID(e.card, e.card.ID()+"-meta").(*inputs.Label)
		if !ok || lbl == nil {
			t.Errorf("card %q meta label not found", e.card.ID())
			continue
		}
		if lbl.IsVisible() != (lbl.Text != "") {
			t.Errorf("card %q meta visible = %v with text %q, want visible exactly when non-empty",
				e.card.ID(), lbl.IsVisible(), lbl.Text)
		}
	}
}

// TestPickerCardsFollowEntries checks the grid tracks populate: every entry
// in order with its own meta label, a narrowed query shows fewer cards, and
// a query with no matches empties the grid and shows the empty state.
func TestPickerCardsFollowEntries(t *testing.T) {
	d := newPicker(t)
	full := len(d.entries)
	if full == 0 {
		t.Fatal("picker opened with no entries")
	}
	checkPickerGridMatchesEntries(t, d)
	empty, ok := core.FindByID(d, "new-page-empty").(*inputs.Label)
	if !ok || empty == nil {
		t.Fatal("new-page-empty not found")
	}
	if empty.IsVisible() {
		t.Error("empty-state label is visible with results on screen")
	}

	d.search.SetText("dashboard")
	d.populate(false)
	if len(d.entries) == 0 {
		t.Fatal("searching \"dashboard\" found nothing")
	}
	if len(d.entries) >= full {
		t.Errorf("searching \"dashboard\" left %d cards, want fewer than %d", len(d.entries), full)
	}
	checkPickerGridMatchesEntries(t, d)
	if empty.IsVisible() {
		t.Error("empty-state label is visible with results on screen")
	}

	d.search.SetText("xylophone quarry mineral extraction")
	d.populate(false)
	if len(d.entries) != 0 {
		t.Errorf("a nonsense query returned %d cards", len(d.entries))
	}
	if got := gridChildIDs(t, d); len(got) != 0 {
		t.Errorf("grid holds %q after a query with no matches, want none", got)
	}
	if !empty.IsVisible() {
		t.Error("no results, but the empty-state label is hidden")
	}
}
