package pagecheck

import (
	"strings"
	"testing"

	"example.com/garnish/conformance"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
)

// rowAlignmentRow builds a horizontal row of a field and a button with
// bounds set directly (no layout pass), so CheckRowAlignment reads
// controlled geometry.
// rowAlignmentRow lays a labelled field and a button out in a horizontal
// row with bounds set directly (no layout pass), so CheckRowAlignment
// reads controlled geometry. The field's alignment box is its bounds less
// its AlignBoxer insets, so the button is placed relative to that box's
// centre: offset 0 lines up, offset 4 puts it 4px off.
func rowAlignmentRow(offset int) core.Widget {
	row := core.NewBaseWidget("row")
	row.SetLayout(layout.NewHorizontalLayout(8))
	field := inputs.NewTextInput("field")
	field.SetLabel("Email")
	field.Base().SetBounds(render.Rect{X: 0, Y: 0, W: 200, H: 60})
	top, bottom := field.AlignInsets(200)
	centre := top + (60-top-bottom)/2
	btn := inputs.NewButton("save", "Save")
	btn.Base().SetBounds(render.Rect{X: 208, Y: centre + offset - 15, W: 100, H: 30})
	row.AddChild(field)
	row.AddChild(btn)
	return row
}

func TestCheckRowAlignment_ButtonOffField(t *testing.T) {
	// Button 4px below the field's centre: reported, naming both
	// widgets, the row, and the distance.
	fs := CheckRowAlignment(rowAlignmentRow(4), "test")
	if n := countRule(fs, conformance.RuleRowAlignment); n != 1 {
		t.Fatalf("button 4px off the field must flag, got %d: %v", n, fs)
	}
	if fs[0].Severity != conformance.Blocking {
		t.Errorf("row-alignment must be Blocking, got %v", fs[0].Severity)
	}
	for _, want := range []string{"field", "save", "row", "4px"} {
		if !strings.Contains(fs[0].Message, want) {
			t.Errorf("finding must name %q, got %q", want, fs[0].Message)
		}
	}

	// Same row lined up: no finding.
	if n := countRule(CheckRowAlignment(rowAlignmentRow(0), "test"), conformance.RuleRowAlignment); n != 0 {
		t.Errorf("aligned row must not flag, got %d", n)
	}
	// Within tolerance (2px): no finding.
	if n := countRule(CheckRowAlignment(rowAlignmentRow(2), "test"), conformance.RuleRowAlignment); n != 0 {
		t.Errorf("row within tolerance must not flag, got %d", n)
	}
}
