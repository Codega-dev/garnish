package pages

import (
	"strings"
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// TestFilterClauseRow_FieldsShareOneColumn: the clause card is one fields
// column (field host, operator+operand row, kind combo) beside the remove
// button, so the field combo, the operand host and the kind combo share one
// left edge and one right edge. A Constant clause hides the row's own
// operator picker, so the operand host spans the body's full width. No
// "value from" caption label remains — the kind combo carries that text as
// its own label.
func TestFilterClauseRow_FieldsShareOneColumn(t *testing.T) {
	ref := models.Ref{Kind: models.RefKindConstant, Source: "", Op: models.OpEq}
	row := newFilterClauseRow("t", "title", ref, []string{"title", "state"}, nil, textMeta,
		func() {}, func(*filterClauseRow) {})
	row.Layout(render.Rect{X: 0, Y: 0, W: 520, H: 600})

	field, _ := core.FindByID(row, "t-field").(*inputs.ComboBox)
	operand, _ := core.FindByID(row, "t-operand").(*core.BaseWidget)
	kind, _ := core.FindByID(row, "t-kind").(*inputs.ComboBox)
	remove, _ := core.FindByID(row, "t-remove").(*inputs.Button)
	card, _ := core.FindByID(row, "t-card").(*inputs.Container)
	if field == nil || operand == nil || kind == nil || remove == nil || card == nil {
		t.Fatalf("clause ids must resolve: field=%v operand=%v kind=%v remove=%v card=%v",
			field != nil, operand != nil, kind != nil, remove != nil, card != nil)
	}
	for _, id := range []string{"t-fieldhost", "t-op"} {
		if core.FindByID(row, id) == nil {
			t.Errorf("clause id %q must still resolve", id)
		}
	}

	fb, ob, kb := field.Bounds(), operand.Bounds(), kind.Bounds()
	if fb.X != ob.X || fb.X != kb.X {
		t.Errorf("left edges differ: field=%d operand=%d kind=%d, want one shared X",
			fb.X, ob.X, kb.X)
	}
	if fr, or, kr := fb.Right(), ob.Right(), kb.Right(); fr != or || fr != kr {
		t.Errorf("right edges differ: field=%d operand=%d kind=%d, want one shared edge",
			fr, or, kr)
	}

	rb, cb := remove.Bounds(), card.Bounds()
	if rb.X < fb.Right() {
		t.Errorf("remove button starts at x=%d, want it right of the shared right edge %d",
			rb.X, fb.Right())
	}
	if rb.X < cb.X || rb.Right() > cb.Right() || rb.Y < cb.Y || rb.Bottom() > cb.Bottom() {
		t.Errorf("remove button %+v must sit inside the card %+v", rb, cb)
	}

	var captions []string
	var walk func(w core.Widget)
	walk = func(w core.Widget) {
		if l, ok := w.(*inputs.Label); ok {
			captions = append(captions, l.Text)
		}
		for _, ch := range w.Children() {
			walk(ch)
		}
	}
	walk(row)
	for _, c := range captions {
		if strings.EqualFold(c, "value from") {
			t.Errorf("no \"value from\" caption Label should remain, found %q", c)
		}
	}
	if got := kind.Label(); got != "Value from" {
		t.Errorf("kind combo label = %q, want \"Value from\"", got)
	}
}
