package sourcetrip

import (
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

func TestSetShapeReadsAsShape(t *testing.T) {
	call := parseCtorCall(t, `inputs.NewContainer("box")`)
	_, props, drops, err := ParseWithDrops("*inputs.Container", call, []SetterCall{setterCall(t, "SetShape", "render.Soft", false)})
	if err != nil {
		t.Fatal(err)
	}
	if len(drops) != 0 {
		t.Fatalf("drops = %+v, want none", drops)
	}
	if props["Shape"] != "Soft" {
		t.Fatalf("Shape = %#v, want Soft", props["Shape"])
	}
}

func TestShapeIsWrittenAsSetShape(t *testing.T) {
	lines, _, _ := Emit("*inputs.Container", "box", "box", map[string]interface{}{"Shape": "Pill"})
	if !strings.Contains(strings.Join(lines, "\n"), "box.SetShape(render.Pill)") {
		t.Errorf("no SetShape line: %v", lines)
	}
	lines, _, _ = Emit("*inputs.Container", "box", "box", map[string]interface{}{"Shape": "ShapeInherit"})
	if strings.Contains(strings.Join(lines, "\n"), "SetShape") {
		t.Errorf("ShapeInherit wrote a line: %v", lines)
	}
}

func TestApplyPropsSetsShape(t *testing.T) {
	w := inputs.NewContainer("box")
	ApplyProps(w, map[string]interface{}{"Shape": "Pill"})
	if w.Shape() != render.Pill {
		t.Errorf("Shape = %v, want Pill", w.Shape())
	}
}
