package variantio

import (
	"reflect"
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// Emitting a Timeline variant into its own package (inputs, the enum's own
// package) must spell the enum bare and import nothing from glimmer/inputs:
// a Go package may not import itself. Regression: the 2026-11-13
// glimmer/inputs/variants_gen.go declared `package inputs` while importing
// github.com/ricochet2200/glimmer/inputs, an import cycle that broke every
// build of glimmer, garnish and mci.
func TestEmitOwnPackageStripsQualifier(t *testing.T) {
	in := []catalog.Variant{{
		Base:    "Timeline",
		Name:    "CompactDots",
		Summary: "Compact density with smaller event dots.",
		FieldOverrides: []catalog.FieldOverride{
			{Field: "Variant", Value: inputs.TimelineCompact},
			{Field: "DotSize", Value: theme.DimValue{Literal: 20}},
		},
	}}
	src := string(Emit(Package{Name: "inputs", ImportPath: glimmerModule + "/inputs"}, in))
	if strings.Contains(src, "inputs.TimelineCompact") {
		t.Errorf("own-package enum kept its qualifier:\n%s", src)
	}
	if !strings.Contains(src, "Value: TimelineCompact") {
		t.Errorf("bare own-package enum missing:\n%s", src)
	}
	if strings.Contains(src, "glimmer/inputs") {
		t.Errorf("own package imported itself:\n%s", src)
	}
	got, err := Parse("variants_gen.go", []byte(src))
	if err != nil {
		t.Fatalf("Parse: %v\n--- emitted ---\n%s", err, src)
	}
	if !reflect.DeepEqual(got, in) {
		t.Fatalf("round-trip mismatch:\n got: %#v\nwant: %#v\n--- emitted ---\n%s", got, in, src)
	}
}

// The same variant emitted into a foreign package keeps the qualifier and
// the import: only the file's own package goes bare.
func TestEmitForeignPackageKeepsQualifier(t *testing.T) {
	in := []catalog.Variant{{
		Base: "Timeline",
		Name: "CompactDots",
		FieldOverrides: []catalog.FieldOverride{
			{Field: "Variant", Value: inputs.TimelineCompact},
		},
	}}
	src := string(Emit(Package{Name: "pages"}, in))
	if !strings.Contains(src, "Value: inputs.TimelineCompact") {
		t.Errorf("foreign-package enum lost its qualifier:\n%s", src)
	}
	if !strings.Contains(src, `"github.com/ricochet2200/glimmer/inputs"`) {
		t.Errorf("foreign-package import missing:\n%s", src)
	}
}
