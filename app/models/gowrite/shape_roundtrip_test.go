package gowrite

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/goread"
)

const containerShapeGo = `package pages

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (rt *Rt) Build() {
	box := inputs.NewContainer("box")
	box.SetShape(render.Soft)
	rt.AddChild(box)
}
`

func TestRoundTrip_ContainerShape(t *testing.T) {
	reg := catalog.New()
	doc, drops, err := goread.ParseSourceWithDrops("rt.glimmer.go", []byte(containerShapeGo), reg)
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	if len(drops) != 0 {
		t.Fatalf("drops = %+v, want none", drops)
	}
	out, err := EmitFile(reg, doc, "pages", "Rt")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	s := string(out)
	if !strings.Contains(s, "box.SetShape(render.Soft)") || !strings.Contains(s, `"github.com/ricochet2200/glimmer/render"`) {
		t.Fatalf("missing SetShape line or render import:\n%s", s)
	}
	doc2, drops2, err := goread.ParseSourceWithDrops("rt.glimmer.go", out, reg)
	if err != nil || len(drops2) != 0 {
		t.Fatalf("re-read: %v drops=%+v\n%s", err, drops2, s)
	}
	out2, err := EmitFile(reg, doc2, "pages", "Rt")
	if err != nil {
		t.Fatal(err)
	}
	if s != containerShapeGo {
		t.Errorf("emit differs from source:\n%s", s)
	}
	if string(out2) != s {
		t.Errorf("not byte-identical:\n%s\n---\n%s", s, out2)
	}
}
