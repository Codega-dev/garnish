package cards

import (
	"image"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// longArgDoc is a Button with one handler wire carrying a long string
// constant — the shape a per-button Clicked wire takes once the author picks
// a handler and types the argument.
func longArgDoc() (*models.Document, *SignalConnector) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Button", ID: "btn"})
	doc.Wires = []models.Wire{{
		SenderID: "btn", SenderType: "Button", SignalName: "Clicked",
		ReceiverID: "page", ReceiverType: "Page", Method: "ShowToast",
		Args: []models.Arg{{Type: "string", Value: "Start the Plugin?"}},
	}}
	sc := NewSignalConnector("c", catalog.New(), doc)
	sc.SetPageHandlers([]catalog.MethodEntry{{Name: "ShowToast", ParamTypes: []string{"string"}}})
	sc.SetSource("btn", "Button")
	return doc, sc
}

// argCombo finds the constant-arg editor combo in the connector tree (the
// "-arg-" cell editor, not the Add-row picker).
func argCombo(t *testing.T, sc *SignalConnector) *inputs.ComboBox {
	t.Helper()
	tree := sc.tree()
	if tree == nil {
		t.Fatal("no tree")
	}
	var found *inputs.ComboBox
	var walk func(w core.Widget)
	walk = func(w core.Widget) {
		if cb, ok := w.(*inputs.ComboBox); ok && strings.Contains(cb.ID(), "-arg-") {
			found = cb
		}
		for _, ch := range w.Children() {
			walk(ch)
		}
	}
	for _, n := range tree.VisibleNodes() {
		for _, c := range n.Cells {
			walk(c)
		}
	}
	if found == nil {
		t.Fatal("no arg combo in the handler row")
	}
	return found
}

// The inline constant editor must hug its content, not carry the 180px
// standalone floor: floored, a narrow handler row squeezes the trigger into
// a hard-cut stub that clips the value mid-word.
func TestInlineArgCombo_HugsContentNotFloor(t *testing.T) {
	_, sc := longArgDoc()
	if got := argCombo(t, sc).MinWidth; got != 0 {
		t.Fatalf("arg combo MinWidth = %d, want 0 (hug content)", got)
	}
}

// A narrow single-line trigger paints inside its box only — text below the
// box would read as a wrapped second line. Guards the row against a
// multiline trigger.
func TestInlineTrigger_PaintsSingleLine(t *testing.T) {
	in := inputs.NewTextInput("t")
	in.SetText("Start the Plugin?")
	in.Measure(render.Constraints{})
	in.Layout(render.Rect{X: 0, Y: 0, W: 84, H: 20})
	b := in.Bounds()
	surf := core.NewOffscreenSurface(200, 120)
	in.Draw(surf)
	cpu, ok := surf.(interface{ Image() *image.RGBA })
	if !ok {
		t.Skip("no CPU surface headless")
	}
	img := cpu.Image()
	for y := b.Y + b.H; y < b.Y+b.H+24; y++ {
		for x := b.X; x < b.X+b.W; x++ {
			if _, _, _, a := img.At(x, y).RGBA(); a > 0x8000 {
				t.Fatalf("ink below the trigger box at (%d,%d) — text wrapped out of its row", x, y)
			}
		}
	}
}
