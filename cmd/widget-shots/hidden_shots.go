//go:build shots

// hidden_shots.go builds a static (no-drag) Canvas scene showing the
// designer affordance for a widget the user has closed via Open=false: the
// canvas force-reveals it so it stays selectable and overlays a dimmed,
// dashed, eye-off-badged "hidden" marker. The doc keeps Open=false.
package main

import (
	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// canvasScene lays out and paints a populated Canvas at the scene size, with
// no drag priming — used for affordances that are visible at rest.
type canvasScene struct {
	*core.BaseWidget
	canvas *widgets.Canvas
}

func (s *canvasScene) Measure(c render.Constraints) render.Size {
	return render.Size{W: c.MaxW, H: c.MaxH}
}

func (s *canvasScene) Layout(r render.Rect) {
	s.SetBounds(r)
	s.canvas.Layout(r)
}

func (s *canvasScene) Draw(screen canvas.Surface) { s.canvas.Draw(screen) }

// buildHiddenAlertScene stages a Vertical root with a visible TextInput, a
// CLOSED Alert (Open=false) between two visible widgets, and a Button. The
// Alert is force-revealed and stamped with the hidden affordance.
func buildHiddenAlertScene() core.Widget {
	reg := catalog.New()
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{
		Type: "TextInput", ID: "email",
		Props: map[string]interface{}{"label": "Email"},
	})
	doc.AddChild("root", models.NodeJSON{
		Type: "NotificationList", ID: "saved",
		Props: map[string]interface{}{
			"Open":        false,
			"VariantName": "Stack Filled",
			"MaxVisible":  1,
		},
	})
	doc.AddChild("saved", models.NodeJSON{
		Type: "Notice", ID: "saved-notice",
		Props: map[string]interface{}{
			"Body":     "Saved!",
			"Severity": "NoticeSuccess",
		},
	})
	doc.AddChild("root", models.NodeJSON{
		Type: "Button", ID: "submit",
		Props: map[string]interface{}{"Text": "Submit"},
	})
	canvas := widgets.NewCanvas(reg, doc, func(string) {}, func() {})
	canvas.Base().SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	canvas.Reset(doc)
	return &canvasScene{BaseWidget: core.NewBaseWidget("hidden_scene"), canvas: canvas}
}

// buildHSpacerInRowScene stages a Horizontal row of two TextInputs and a
// materialized HSpacer. The spacer is cross-stretched to the row height by
// the layout, so this verifies its placeholder draws as a thin centred spring
// rather than a tall box that looks like it's growing the row.
func buildHSpacerInRowScene() core.Widget {
	reg := catalog.New()
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{
		Type:  "Container",
		ID:    "row",
		Props: map[string]interface{}{"layout": "Horizontal", "spacing": 8},
	})
	doc.AddChild("row", models.NodeJSON{Type: "Button", ID: "save", Props: map[string]interface{}{"Text": "Save"}})
	doc.AddChild("row", models.NodeJSON{Type: "HSpacer", ID: "sp"})
	doc.AddChild("row", models.NodeJSON{Type: "Button", ID: "cancel", Props: map[string]interface{}{"Text": "Cancel"}})
	canvas := widgets.NewCanvas(reg, doc, func(string) {}, func() {})
	canvas.Base().SetLayout(layout.NewVerticalLayout(0))
	canvas.Reset(doc)
	return &canvasScene{BaseWidget: core.NewBaseWidget("hspacer_scene"), canvas: canvas}
}
