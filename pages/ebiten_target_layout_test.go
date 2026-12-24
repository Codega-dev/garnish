package pages

import (
	"testing"

	garnishcards "example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// paintedTextFits reports whether every painted run of w fits its box on one
// line; when one does not, it returns the widget id and the two widths.
func paintedTextFits(w core.Widget) (id string, need, have int, ok bool) {
	tp, isPainter := w.(core.TextPainter)
	if !isPainter {
		return w.ID(), 0, 0, true
	}
	for _, run := range tp.PaintedText() {
		if run.Text != "" && !run.Box.IsEmpty() && run.NaturalW > run.Box.W {
			return w.ID(), run.NaturalW, run.Box.W, false
		}
	}
	return w.ID(), 0, 0, true
}

// Every FontCard's header shows its role name whole. The Placeholder card's
// header (role name, archetype pill and size badge) needs 202 px against the
// 201 the card's 225 px cap leaves, so the card widens by what its header
// needs; a card whose header fits keeps the cap.
func TestThemePage_FontCardHeaderShowsTheRoleName(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })

	page := unmountAtEnd(t, NewThemePage())
	page.Measure(render.Constraints{MaxW: 1000, MaxH: 700})
	page.Layout(render.Rect{W: 1000, H: 700})

	cards, widened := 0, 0
	var visit func(w core.Widget)
	visit = func(w core.Widget) {
		if card, ok := w.(*garnishcards.FontCard); ok {
			cards++
			name := core.FindByID(card, "role-name")
			if id, need, have, fits := paintedTextFits(name); !fits {
				t.Errorf("%s: %s needs %dpx for its text and has %dpx", card.ID(), id, need, have)
			}
			switch {
			case card.Bounds().W > garnishcards.FontCardMaxW:
				widened++
			case card.Bounds().W < garnishcards.FontCardMaxW:
				t.Errorf("%s is %dpx wide, narrower than the %dpx cap its header never needed to lift", card.ID(), card.Bounds().W, garnishcards.FontCardMaxW)
			}
		}
		for _, c := range w.Children() {
			visit(c)
		}
	}
	visit(page)
	if cards == 0 {
		t.Fatal("premise: the theme page declares no FontCard")
	}
	if widened == 0 {
		t.Errorf("no card widened: the Placeholder header (202px) should lift the %dpx cap", garnishcards.FontCardMaxW)
	}
	if widened > 2 {
		t.Errorf("%d of %d cards widened; only a card whose header does not fit may leave the cap", widened, cards)
	}
}

// The tickets tree's cells all sit inside the tree at the default page
// size. Its six columns need 517 px of the 1000 px page and the left pane
// gave 514, so the last header ("Created At") ended 3 px outside. Ratio
// 0.56 is the smallest hundredth that gives the left pane the extra 10 px
// (1000 * 0.01) the last cell needs, without taking more from the detail
// column than necessary.
func TestTickets_TreeCellsStayInsideTheTree(t *testing.T) {
	page := newTicketsForLayout(t)
	page.Measure(render.Constraints{MaxW: 1000, MaxH: 700})
	page.Layout(render.Rect{W: 1000, H: 700})

	tree, _ := core.FindByID(page, "Tree1").(*inputs.Tree)
	if tree == nil {
		t.Fatal("Tree1 is missing")
	}
	tb := tree.Bounds()
	cells := 0
	for _, c := range tree.Children() {
		if _, ok := c.(*inputs.Label); !ok || c.Bounds().IsEmpty() {
			continue
		}
		cells++
		b := c.Bounds()
		if b.X < tb.X || b.Right() > tb.Right() || b.Y < tb.Y || b.Bottom() > tb.Bottom() {
			t.Errorf("%s spans (%d,%d %dx%d), outside the tree's (%d,%d %dx%d)", c.ID(), b.X, b.Y, b.W, b.H, tb.X, tb.Y, tb.W, tb.H)
		}
	}
	if cells < 5 {
		t.Fatalf("premise: %d header cells found, want the five titled columns", cells)
	}
}
