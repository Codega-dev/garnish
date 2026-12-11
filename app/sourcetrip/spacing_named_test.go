package sourcetrip_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/app/sourcetrip"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// TestNamedSpacingRoundTrip is the named-spacing fixed point: the fixture
// uses named gaps in every layout constructor, named Box sides mixed with
// numeric ones, a named argument in an opaque SetMinSize, and a numeric-only
// container. The named forms must parse to space:<Name> props, re-emit as the
// same named calls (a numeric Space(4) is never rewritten to a name, a name
// never to a number), and the save must be byte-identical.
func TestNamedSpacingRoundTrip(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light()) // SpacingBase 4: Space(1)=4, Space(2)=8
	t.Cleanup(func() { theme.SetTheme(prev) })

	path := filepath.Join("testdata", "named_spacing.glimmer.go")
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc, drops, err := goread.ParseSourceWithDrops(path, src, reg)
	if err != nil {
		t.Fatalf("ParseSourceWithDrops: %v", err)
	}
	if len(drops) != 0 {
		t.Fatalf("drops = %+v, want none: every named form is modelled or opaquely carried", drops)
	}
	if got := doc.Root.Props["spacing"]; got != "space:GapUnitTight" {
		t.Errorf("root spacing = %v, want space:GapUnitTight", got)
	}
	kids := doc.Root.Children
	if len(kids) != 6 {
		t.Fatalf("expected 6 children, got %d", len(kids))
	}
	if got := kids[0].Props["spacing"]; got != "space:GapUnitDefault" {
		t.Errorf("hbox spacing = %v, want space:GapUnitDefault", got)
	}
	if got := kids[1].Props["spacing"]; got != "space:GapUnitLoose" {
		t.Errorf("grid spacing = %v, want space:GapUnitLoose", got)
	}
	if got := kids[1].Props["cols"]; got != 2 {
		t.Errorf("grid cols = %v, want 2", got)
	}
	if got := kids[2].Props["spacing"]; got != "space:ScreenMarginUnits" {
		t.Errorf("wrap spacing = %v, want space:ScreenMarginUnits", got)
	}
	sm, _ := kids[3].Props["style"].(map[string]interface{})
	for k, want := range map[string]interface{}{
		"padLeft": "space:InsetUnitSm", "padTop": 8, "padRight": 3, "padBottom": 0,
		"marLeft": "space:InsetUnitMd", "marTop": 6,
	} {
		if sm[k] != want {
			t.Errorf("pad style %s = %v (%T), want %v", k, sm[k], sm[k], want)
		}
	}
	sizedCalls, _ := kids[4].Props["opaqueCalls"].([]interface{})
	wantCall := "SetMinSize(theme.Active().Tokens.Space(theme.RowUnitDefault), 480)"
	found := false
	for _, c := range sizedCalls {
		if c == wantCall {
			found = true
		}
	}
	if !found {
		t.Errorf("sized opaqueCalls = %v, want it to hold %q", sizedCalls, wantCall)
	}
	if got := kids[5].Props["spacing"]; got != "space:4" {
		t.Errorf("plain spacing = %v, want space:4 (a bare multiple is never rewritten to a name)", got)
	}
	out, err := gowrite.Build(path, doc, reg, gowrite.PackageNameFor(path))
	if err != nil {
		t.Fatalf("gowrite.Build: %v", err)
	}
	if string(out) != string(src) {
		t.Errorf("a no-op save changed the fixture.\ngot:\n%s\nwant:\n%s", out, src)
	}
}

// unknownNameBoxGo puts a name that is not in theme.SpaceUnitNames in a Box
// side: the file must fail to parse with a message naming the table.
const unknownNameBoxGo = `package main

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (rt *Rt) Build() {
	rt.SetLayout(layout.NewVerticalLayout(0))
	bad := inputs.NewContainer("bad")
	bad.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(theme.NoSuchUnit)}})
	rt.AddChild(bad)
}
`

// unknownNameLayoutGo puts the same unknown name in a layout gap: the
// SetLayout call stays an opaque carried statement and re-emits unchanged.
const unknownNameLayoutGo = `package main

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (rt *Rt) Build() {
	mystery := inputs.NewContainer("mystery")
	mystery.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.NoSuchUnit)))
	rt.AddChild(mystery)
}
`

// TestNamedSpacingUnknownName pins the two unknown-name behaviours: a Box
// side fails the parse with a message naming theme.SpaceUnitNames, while a
// layout gap is carried opaquely and re-emitted byte-identically.
func TestNamedSpacingUnknownName(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })

	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	if _, _, err := goread.ParseSourceWithDrops("unknown_box.glimmer.go", []byte(unknownNameBoxGo), reg); err == nil {
		t.Fatal("Box side with unknown spacing name parsed, want a parse error")
	} else if !strings.Contains(err.Error(), "theme.SpaceUnitNames") {
		t.Errorf("Box error = %q, want it to name theme.SpaceUnitNames", err)
	}

	doc, drops, err := goread.ParseSourceWithDrops("unknown_layout.glimmer.go", []byte(unknownNameLayoutGo), reg)
	if err != nil {
		t.Fatalf("layout gap with unknown spacing name must parse opaquely, got: %v", err)
	}
	if len(drops) != 1 || drops[0].Reason != sourcetrip.DropUnknownCall || drops[0].Stmt != "SetLayout(…)" {
		t.Fatalf("drops = %+v, want the one carried SetLayout unknown-call", drops)
	}
	if _, ok := doc.Root.Children[0].Props["spacing"]; ok {
		t.Errorf("unknown gap must not model a spacing prop, got %v", doc.Root.Children[0].Props)
	}
	out, err := gowrite.EmitFile(reg, doc, "main", "Rt")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	if string(out) != unknownNameLayoutGo {
		t.Errorf("opaque gap was not re-emitted unchanged.\ngot:\n%s\nwant:\n%s", out, unknownNameLayoutGo)
	}
}
