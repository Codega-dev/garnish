package cards

import (
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// userTableFields is the bare field set both subtests render: no Default,
// no Description, one string column pair and a uuid. This is the shape a
// table imported from /schema/describe has when the columns carry no
// defaults, and it is where the page-open clipping sweep saw the card's
// trailing columns spill past its own rect.
func userTableFields() []models.TableField {
	return []models.TableField{
		{Name: "email", Type: "string"},
		{Name: "kind", Type: "string"},
		{Name: "plan_id", Type: "uuid.UUID"},
	}
}

// TestTableCard_FitsItsMeasuredWidth measures one UML table card at the size
// it asks for and checks that every visible part of it lands inside that
// size: a descendant with a positive extent whose right edge passes the
// card's measured width is painted into nothing, so it is cropped away
// wherever the card is drawn.
//
// Two shapes are covered: the read-only framework table Users (the host
// manages it, so the card renders its badge form) and an authored, editable
// table with the same fields (the mutating form with the delete affordances).
func TestTableCard_FitsItsMeasuredWidth(t *testing.T) {
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(themes.Light()) })

	for _, tc := range []struct {
		name string
		tbl  models.Table
	}{
		{
			name: "framework_users",
			tbl: models.Table{
				NodeID: "Users", Name: "Users",
				Fields: userTableFields(),
			},
		},
		{
			name: "authored_editable",
			tbl: models.Table{
				NodeID: "Accounts", Name: "Accounts", Kind: "table",
				Fields: userTableFields(),
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			card := BuildTableCard(tc.tbl, nil, CardCallbacks{})

			sz := card.Measure(render.Constraints{MaxW: 4000, MaxH: 4000})
			if sz.W <= 0 || sz.H <= 0 {
				t.Fatalf("card measures %dx%d, want a positive size", sz.W, sz.H)
			}
			card.Layout(render.Rect{X: 0, Y: 0, W: sz.W, H: sz.H})

			// Every visible descendant must fit inside the card's own
			// measured rect. No tolerance and no excluded widget: a
			// zero-extent widget paints nothing, so it is the only skip.
			var walk func(w core.Widget)
			walk = func(w core.Widget) {
				for _, c := range w.Children() {
					if !c.Base().IsVisible() {
						continue
					}
					b := c.Bounds()
					if b.W > 0 && b.H > 0 {
						if right := b.X + b.W; right > sz.W {
							t.Errorf("%q extends %dpx past the card's measured width %d (rect x=%d w=%d) — it is cropped away wherever the card is drawn",
								c.ID(), right-sz.W, sz.W, b.X, b.W)
						}
					}
					walk(c)
				}
			}
			walk(card)
		})
	}
}
