package goread

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/app/sourcetrip"
)

// TestIDPrefixRoundTrip covers the id-prefix convention for per-use composites
// (NewColorPair(id, …) instantiated many times with a caller-chosen id): their
// children can't have literal ids, so the .glimmer.go declares them as
// <recv>.ID()+"-suffix". goread must store that as "{ID}-suffix" (an opaque id
// to every layer in between), gowrite must re-emit the concatenation against
// the receiver, and the result must be stable across a second round-trip.
func TestIDPrefixRoundTrip(t *testing.T) {
	const src = `package widgets

import (
	"github.com/ricochet2200/glimmer/inputs"
)

func (colorPair *ColorPair) Build() {
	label := inputs.NewLabel(colorPair.ID()+"-label", "")
	colorPair.AddChild(label)
	swatch := inputs.NewButton(colorPair.ID()+"-swatch", "")
	colorPair.AddChild(swatch)
}
`
	reg := catalog.New()
	doc, err := ParseSource("color_pair.glimmer.go", []byte(src), reg)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if n := doc.FindByID(sourcetrip.IDPrefix + "-label"); n == nil {
		t.Fatalf("child with id-prefix not stored as %q-label; root children: %+v", sourcetrip.IDPrefix, doc.Root.Children)
	}

	out, err := gowrite.Build("color_pair.glimmer.go", doc, reg, "widgets")
	if err != nil {
		t.Fatalf("gowrite: %v", err)
	}
	if !strings.Contains(string(out), `inputs.NewLabel(colorPair.ID()+"-label"`) {
		t.Errorf("emitted source must use recv.ID()+\"-label\", got:\n%s", out)
	}
	if strings.Contains(string(out), sourcetrip.IDPrefix) {
		t.Errorf("the {ID} placeholder leaked into emitted Go:\n%s", out)
	}

	doc2, err := ParseSource("color_pair.glimmer.go", out, reg)
	if err != nil {
		t.Fatalf("re-parse of emitted source failed: %v\n%s", err, out)
	}
	if doc2.FindByID(sourcetrip.IDPrefix+"-label") == nil || doc2.FindByID(sourcetrip.IDPrefix+"-swatch") == nil {
		t.Errorf("id-prefix children not stable across round-trip")
	}
}
