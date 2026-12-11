package pages

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"example.com/garnish/app/models"
	garnishcards "example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// TestProbe_TableCardFitsItsMeasuredWidth renders one UML table card at the
// size it asks for and checks that every part of it lands inside that size.
//
// The page-open clipping sweep reported the card's trailing columns sitting
// outside the card's own rect, which means they are cropped away wherever the
// card is drawn. Run with -v to get the PNG path.
func TestProbe_TableCardFitsItsMeasuredWidth(t *testing.T) {
	theme.SetTheme(themes.Light())

	// Bare fields: no Default, no Description. This is the shape a table
	// imported from /schema/describe has when the columns carry no defaults,
	// and it is where the sweep saw the trailing columns spill.
	tbl := models.Table{
		NodeID: "Users", Name: "Users",
		Fields: []models.TableField{
			{Name: "email", Type: "string"},
			{Name: "kind", Type: "string"},
			{Name: "plan_id", Type: "uuid.UUID"},
		},
	}
	card := garnishcards.BuildTableCard(tbl, nil, garnishcards.CardCallbacks{})

	sz := card.Measure(render.Constraints{MaxW: 4000, MaxH: 4000})
	t.Logf("card measures %dx%d", sz.W, sz.H)
	card.Layout(render.Rect{X: 0, Y: 0, W: sz.W, H: sz.H})

	// Every descendant must fit inside the card's own measured rect. Anything
	// outside is painted into nothing.
	var worst string
	var overflow int
	var walk func(w core.Widget)
	walk = func(w core.Widget) {
		for _, c := range w.Children() {
			if !c.Base().IsVisible() {
				continue
			}
			b := c.Bounds()
			if b.W <= 0 || b.H <= 0 {
				continue
			}
			if right := b.X + b.W; right > sz.W && right-sz.W > overflow {
				overflow = right - sz.W
				worst = c.ID()
			}
			walk(c)
		}
	}
	walk(card)

	surf := canvas.NewCPUSurface(sz.W, sz.H)
	surf.FillRect(image.Rect(0, 0, sz.W, sz.H), theme.Active().Tokens.Surface)
	card.Draw(surf)
	out := filepath.Join(os.TempDir(), "tablecard-probe.png")
	if f, err := os.Create(out); err == nil {
		_ = png.Encode(f, surf.Image())
		_ = f.Close()
	}
	t.Logf("wrote %s", out)

	if overflow > 0 {
		t.Errorf("%q extends %dpx past the card's own measured width (%d) — it is cropped away wherever the card is drawn",
			worst, overflow, sz.W)
	}
}
