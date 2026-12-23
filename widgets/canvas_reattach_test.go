package widgets

import (
	"image/color"
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// TestReattachedWidgetsStayMounted guards the non-terminal child moves: a
// canvas move preview detaches the moved node and a list rebuild keeps the
// existing children; neither may unmount them or cancel their theme bindings.
func TestReattachedWidgetsStayMounted(t *testing.T) {
	prev := theme.Active()
	t.Cleanup(func() { theme.SetTheme(prev) })
	theme.SetTheme(themes.Light())

	bind := func(w core.Widget) {
		w.Base().BindColor(func(color.RGBA) {}, theme.RefForToken(theme.ColorPrimary))
	}

	t.Run("design canvas move", func(t *testing.T) {
		c := newTestCanvas(t)
		c.Base().SetLayout(layout.NewVerticalLayout(0))
		c.doc.Root.Children = []models.NodeJSON{
			{Type: "Container", ID: "left", Props: map[string]interface{}{"layout": "Vertical", "spacing": 8},
				Children: []models.NodeJSON{{Type: "Button", ID: "mover", Props: map[string]interface{}{"Text": "Move"}}}},
			{Type: "Container", ID: "right", Props: map[string]interface{}{"layout": "Vertical", "spacing": 8},
				Children: []models.NodeJSON{{Type: "Button", ID: "target", Props: map[string]interface{}{"Text": "Target"}}}},
		}
		c.Reset(c.doc)
		c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 300})

		cn := c.FindCanvasNode("mover")
		if cn == nil {
			t.Fatal("mover node did not materialize")
		}
		unmounted := 0
		cn.Widget.Base().OnUnmount = func() { unmounted++ }
		hooksBeforeBind := theme.LiveThemeChangeHooks()
		bind(cn.Widget)
		beforeHooks := theme.LiveThemeChangeHooks()
		if beforeHooks <= hooksBeforeBind {
			t.Fatal("color bind did not register a live theme hook")
		}

		rb := c.FindCanvasNode("right").Bounds()
		c.DriveMovePreview("mover", render.Point{X: rb.X + rb.W/2, Y: rb.Y + rb.H/2})
		if cn.Parent() != nil {
			t.Error("move preview left the moved node attached to its old parent")
		}
		if c.dropMoveID == "" {
			t.Error("move preview did not resolve a drop target")
		}
		if unmounted != 0 {
			t.Errorf("move preview unmounted the moved widget %d time(s)", unmounted)
		}
		if got := theme.LiveThemeChangeHooks(); got != beforeHooks {
			t.Errorf("move preview changed live theme hooks %d -> %d", beforeHooks, got)
		}

		// Leaving the canvas cancels the drag and reattaches the same node.
		c.OnDragLeave(&core.DragEvent{})
		if unmounted != 0 {
			t.Errorf("move cancel unmounted the reattached widget %d time(s)", unmounted)
		}
		if got := theme.LiveThemeChangeHooks(); got != beforeHooks {
			t.Errorf("move cancel changed live theme hooks %d -> %d", beforeHooks, got)
		}
		if cn.Parent() == nil {
			t.Error("move cancel did not reattach the same node")
		}
		if cn.Widget.Parent() != cn {
			t.Error("moved widget is not attached to its CanvasNode after cancel")
		}
	})

	t.Run("list rebuild", func(t *testing.T) {
		panel := cards.NewReviewPanel()
		kids := panel.Children()
		if len(kids) == 0 {
			t.Fatal("ReviewPanel has no children to keep")
		}
		kept := kids[0]
		unmounted := 0
		kept.Base().OnUnmount = func() { unmounted++ }
		hooksBeforeBind := theme.LiveThemeChangeHooks()
		bind(kept)
		beforeHooks := theme.LiveThemeChangeHooks()
		if beforeHooks <= hooksBeforeBind {
			t.Fatal("color bind did not register a live theme hook")
		}

		panel.SetPremise("Evidence")

		if unmounted != 0 {
			t.Errorf("list rebuild unmounted a kept child %d time(s)", unmounted)
		}
		if got := theme.LiveThemeChangeHooks(); got != beforeHooks {
			t.Errorf("list rebuild changed live theme hooks %d -> %d", beforeHooks, got)
		}
		if kept.Parent() == nil {
			t.Error("kept child lost its parent after list rebuild")
		}
		if _, ok := core.FindByID(panel, "review-premise").(*inputs.Label); !ok {
			t.Error("list rebuild did not install the premise label")
		}
	})
}
