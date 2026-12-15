package goread

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/gowrite"
)

// opaqueSettersGo declares a PropertyGrid with SetToggleTitle and a Tree
// with SetDense: neither setter has a backing exported field in
// widgetschema, so goread keeps each call verbatim in opaqueCalls and
// gowrite re-emits it unchanged.
const opaqueSettersGo = `package main

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (rt *Rt) Build() {
	rt.SetLayout(layout.NewVerticalLayout(0))
	grid := inputs.NewPropertyGrid("grid")
	grid.SetToggleTitle("Show")
	rt.AddChild(grid)
	tree := inputs.NewTree("tree")
	tree.SetDense(true)
	rt.AddChild(tree)
}
`

// TestOpaqueSettersNoDropsAndRoundTrip: SetToggleTitle and SetDense are
// modelled as opaque calls (zero drops), and read → write → read → write
// is byte-identical with each call carried exactly once.
func TestOpaqueSettersNoDropsAndRoundTrip(t *testing.T) {
	reg := catalog.New()
	doc, drops, err := ParseSourceWithDrops("rt.glimmer.go", []byte(opaqueSettersGo), reg)
	if err != nil {
		t.Fatalf("ParseSourceWithDrops: %v", err)
	}
	if len(drops) != 0 {
		t.Fatalf("drops = %+v, want zero drops", drops)
	}
	byID := map[string]*models.NodeJSON{}
	for i := range doc.Root.Children {
		byID[doc.Root.Children[i].ID] = &doc.Root.Children[i]
	}
	wantOpaque := map[string]string{
		"grid": `SetToggleTitle("Show")`,
		"tree": `SetDense(true)`,
	}
	for id, want := range wantOpaque {
		node, ok := byID[id]
		if !ok {
			t.Fatalf("no child with id %q in %+v", id, doc.Root.Children)
		}
		calls, _ := node.Props["opaqueCalls"].([]interface{})
		found := false
		for _, c := range calls {
			if c == want {
				found = true
			}
		}
		if !found {
			t.Errorf("node %q opaqueCalls = %v, want %q present", id, calls, want)
		}
	}

	out1, err := gowrite.EmitFile(reg, doc, "main", "Rt")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	s1 := string(out1)
	for _, want := range []string{`grid.SetToggleTitle("Show")`, `tree.SetDense(true)`} {
		if strings.Count(s1, want) != 1 {
			t.Errorf("emitted source carries %q %d times, want once\n--- emitted ---\n%s", want, strings.Count(s1, want), s1)
		}
	}
	doc2, drops2, err := ParseSourceWithDrops("rt.glimmer.go", out1, reg)
	if err != nil {
		t.Fatalf("re-ParseSourceWithDrops: %v\n--- emitted ---\n%s", err, s1)
	}
	if len(drops2) != 0 {
		t.Fatalf("re-parse drops = %+v, want zero drops", drops2)
	}
	out2, err := gowrite.EmitFile(reg, doc2, "main", "Rt")
	if err != nil {
		t.Fatalf("re-EmitFile: %v", err)
	}
	if string(out2) != s1 {
		t.Errorf("second save differs from the first\n--- first ---\n%s\n--- second ---\n%s", s1, out2)
	}
}
