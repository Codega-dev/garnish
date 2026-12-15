package pagegen

import (
	"regexp"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	glimcat "github.com/ricochet2200/glimmer/catalog"
)

// The sweeps in this file exist because the write→read→write gate in EmitPage
// only proves what it is pointed at. The asymmetry it was built to catch — the
// composites emitting the legacy `w.Variant = theme.ButtonFilled` spelling that
// goread converges onto VariantName, so the second write differed from the
// first — sat in the tree for as long as it did precisely because nothing swept
// the catalog. A gate that is only ever run on the golden page proves the
// golden page.
//
// They are deterministic (no fuzzing) and cost a few seconds, so they can be
// gates rather than an occasional exploration.

// TestEveryCompositeSurvivesEmitPage runs every composite keyword through the
// full emit gate. The composites are the part of pagegen that invents document
// nodes rather than copying a spec, so they are where a node shape that gowrite
// can write but goread cannot read gets introduced.
func TestEveryCompositeSurvivesEmitPage(t *testing.T) {
	prims := CompositePrimitives()
	if len(prims) == 0 {
		t.Fatal("no composites registered — the sweep would pass vacuously")
	}
	for _, prim := range prims {
		t.Run(prim, func(t *testing.T) {
			block := Block{Primitive: prim, Entity: "Customers", Props: compositeProps()}
			if prim == "tabs" {
				// Tabs carries its labels on the parent and its pages as
				// children; an empty one is a degenerate case the sweep should
				// not be measuring.
				block.Children = []Block{
					{Primitive: "Section", Props: map[string]any{"title": "One"}},
					{Primitive: "Section", Props: map[string]any{"title": "Two"}},
				}
			}
			reg := catalog.New()
			page, _ := NewResolver(reg, customerEntities()).ResolvePage(PageLayout{
				Name: "Sweep",
				Root: Block{Primitive: "Page", Children: []Block{block}},
			})
			src, _, err := EmitPage(reg, page, "pages")
			if err != nil {
				t.Fatalf("composite %q does not survive the emit gate: %v\n%s", prim, err, src)
			}
		})
	}
}

// compositeProps carries what each composite reads, so one block literal serves
// the whole sweep. A composite ignores the keys that are not its own.
func compositeProps() map[string]any {
	return map[string]any{
		"title":   "Sweep",
		"actions": []string{"Save", "Cancel"},
		"items":   []string{"Home", "Reports"},
	}
}

// legacyVariantAssign matches the spelling this package must never emit:
// `w.Variant = theme.ButtonFilled`. goread reads it and converges it onto the
// unified VariantName, so a page written this way re-emits as
// catalog.ApplyVariant and no longer matches what was written — the exact
// silent-rewrite class the round-trip gate exists for.
var legacyVariantAssign = regexp.MustCompile(`\.Variant\s*=\s*(theme|inputs)\.`)

// TestCompositesEmitTheUnifiedVariantForm is the narrow regression for that
// bug. The emit gate already fails on the asymmetry, but it fails with a byte
// diff; this names the cause, so the next person to reintroduce
// Props["Variant"] in composites.go reads why rather than diffing two files.
func TestCompositesEmitTheUnifiedVariantForm(t *testing.T) {
	reg := catalog.New()
	page, gaps := NewResolver(reg, customerEntities()).ResolvePage(PageLayout{
		Name: "Variants",
		Root: Block{Primitive: "Page", Children: []Block{
			{Primitive: "Actions", Props: map[string]any{"actions": []string{"Save", "Cancel"}}},
			{Primitive: "Nav", Props: map[string]any{"items": []string{"Home", "Reports"}}},
		}},
	})
	if len(gaps) != 0 {
		t.Fatalf("unexpected gaps: %v", gaps)
	}
	src, _, err := EmitPage(reg, page, "pages")
	if err != nil {
		t.Fatalf("EmitPage: %v", err)
	}
	text := string(src)

	if loc := legacyVariantAssign.FindString(text); loc != "" {
		t.Errorf("a composite emitted the legacy variant assignment %q — set Props[\"VariantName\"] "+
			"(route through applyVariant), or the page re-emits differently than it was written:\n%s", loc, text)
	}
	for _, want := range []string{
		`catalog.ApplyVariant(variants_save_button, "Button", "Filled")`,
		`catalog.ApplyVariant(variants_cancel_button, "Button", "Text")`,
		`catalog.ApplyVariant(variants_home_nav, "Button", "Nav")`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("emitted page missing %q — the variant did not survive as a unified name\n%s", want, text)
		}
	}
}

// TestEveryCatalogWidgetSurvivesEmitPage sweeps the whole designer palette, at
// its default state and once per registered variant. A widget whose setters
// gowrite writes and goread cannot read back is invisible until someone builds
// a page with it and saves twice; this catches it at the point the widget is
// registered instead.
func TestEveryCatalogWidgetSurvivesEmitPage(t *testing.T) {
	all := glimcat.All()
	if len(all) == 0 {
		t.Fatal("the catalog is empty — blank-import the widget packages, or the sweep proves nothing")
	}
	for _, e := range all {
		e := e
		t.Run(e.Name, func(t *testing.T) {
			for _, variant := range append([]string{""}, catalog.Variants(e.Name)...) {
				block := Block{Primitive: e.Name}
				if variant != "" {
					block.Props = map[string]any{"Variant": variant}
				}
				reg := catalog.New()
				page, _ := NewResolver(reg, nil).ResolvePage(PageLayout{
					Name: "Sweep",
					Root: Block{Primitive: "Page", Children: []Block{block}},
				})
				if _, _, err := EmitPage(reg, page, "pages"); err != nil {
					t.Errorf("%s (variant %q) does not survive the emit gate: %v", e.Name, variant, err)
				}
			}
		})
	}
}

// TestEverySettableFieldSurvivesEmitPage is the other half of the palette
// sweep: a widget can round-trip at its default state and still lose a field,
// because a default-valued field is not emitted at all. Setting each field to a
// non-default value is what forces the setter onto disk and back.
func TestEverySettableFieldSurvivesEmitPage(t *testing.T) {
	swept := 0
	for _, e := range glimcat.All() {
		e := e
		t.Run(e.Name, func(t *testing.T) {
			for _, f := range e.Fields {
				value, ok := sampleFieldValue(f)
				if !ok {
					continue
				}
				swept++
				reg := catalog.New()
				page, _ := NewResolver(reg, nil).ResolvePage(PageLayout{
					Name: "Sweep",
					Root: Block{Primitive: "Page", Children: []Block{
						{Primitive: e.Name, Props: map[string]any{f.Name: value}},
					}},
				})
				if _, _, err := EmitPage(reg, page, "pages"); err != nil {
					t.Errorf("%s.%s = %v does not survive the emit gate: %v", e.Name, f.Name, value, err)
				}
			}
		})
	}
	if swept == 0 {
		t.Fatal("no fields were swept — the catalog is empty or FieldSpec.Type stopped being populated")
	}
}

// sampleFieldValue is a non-default value of the right shape for a field, in
// the abstract spelling a PageSpec uses (an enum arrives as its option label,
// not as a Go constant). Colors, dimensions, icons and funcs are skipped: they
// carry token references rather than scalars, and the resolver does not accept
// them from a spec. A field whose Default type differs from its FieldType's
// scalar is skipped too: a PageSpec carries the FieldType's scalar, not the
// field's underlying Go type.
func sampleFieldValue(f glimcat.FieldSpec) (any, bool) {
	switch f.Type {
	case glimcat.FieldString:
		if _, ok := f.Default.(string); !ok {
			return nil, false
		}
		return "Sweep", true
	case glimcat.FieldBool:
		if _, ok := f.Default.(bool); !ok {
			return nil, false
		}
		return true, true
	case glimcat.FieldInt:
		if _, ok := f.Default.(int); !ok {
			return nil, false
		}
		return 3, true
	case glimcat.FieldFloat:
		if _, ok := f.Default.(float64); !ok {
			return nil, false
		}
		return 0.5, true
	case glimcat.FieldEnum:
		if len(f.Options) == 0 {
			return nil, false
		}
		// The last option rather than the first: the first is usually the
		// zero value, which the emitter is entitled to omit.
		return f.Options[len(f.Options)-1].Label, true
	}
	return nil, false
}
