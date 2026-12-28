package variantio

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/catalog"
	_ "github.com/ricochet2200/glimmer/inputs" // Timeline/Button registrations
)

// The 2026-11-13 06:44 case: a designer save of glimmer's inputs package
// wrote garnish cards' FontCard variants into glimmer/inputs/variants_gen.go
// (see testdata/kept_glimmer_inputs_variants_gen.go, the kept bad file).
// Saving glimmer's inputs package must write no FontCard variants; what it
// writes compiles and its init registers without panicking.
func TestFixtureStaysInOwningPackage(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "kept_glimmer_inputs_variants_gen.go"))
	if err != nil {
		t.Fatalf("fixture: %v", err)
	}
	parsed, err := Parse("variants_gen.go", raw)
	if err != nil {
		t.Fatalf("Parse fixture: %v", err)
	}
	if len(parsed) != 7 {
		t.Fatalf("fixture holds %d variants, want 7 (6 FontCard + 1 Timeline)", len(parsed))
	}
	// The designer's session knows FontCard is a garnish cards widget even
	// though this binary never imports it: a known-foreign base must drop
	// exactly like an unknown one.
	RegisterOwnerPackage("FontCard", "cards")
	defer UnregisterOwnerPackage("FontCard")

	kept := FilterForPackage(Package{Name: "inputs", ImportPath: glimmerModule + "/inputs"}, parsed)
	if len(kept) != 1 || kept[0].Base != "Timeline" {
		t.Fatalf("FilterForPackage(inputs) = %+v, want only the Timeline variant", kept)
	}

	src := string(Emit(Package{Name: "inputs", ImportPath: glimmerModule + "/inputs"}, parsed))
	if strings.Contains(src, "FontCard") {
		t.Errorf("inputs file carries FontCard variants:\n%s", src)
	}
	if strings.Contains(src, "glimmer/inputs") {
		t.Errorf("inputs file imports its own package:\n%s", src)
	}
	if !strings.Contains(src, "Value: TimelineCompact") {
		t.Errorf("Timeline enum lost its bare form:\n%s", src)
	}

	// What was written must compile in glimmer's inputs package: the save
	// gate type-checks it there, bare TimelineCompact resolving in place.
	if err := Check("inputs", "github.com/ricochet2200/glimmer/inputs", FileName, []byte(src)); err != nil {
		t.Fatalf("the file written for inputs does not compile there: %v\n--- written ---\n%s", err, src)
	}

	// What was written must load: parse it back and run the same
	// RegisterVariant calls its init() would run — a panic here is the
	// startup crash the bad file caused.
	reparsed, err := Parse("variants_gen.go", []byte(src))
	if err != nil {
		t.Fatalf("Parse written file: %v\n--- written ---\n%s", err, src)
	}
	for _, v := range reparsed {
		v := v
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("RegisterVariant(%s/%s) panics: %v", v.Base, v.Name, r)
				}
			}()
			catalog.RegisterVariant(v)
		}()
	}
}

// Project (non-glimmer) targets keep the overlay model: a pages file may
// hold variants of dependency widgets it can see, so today's project-wide
// file keeps working.
func TestFilterForPackageKeepsProjectOverlays(t *testing.T) {
	RegisterOwnerPackage("FontCard", "cards")
	defer UnregisterOwnerPackage("FontCard")
	in := []catalog.Variant{
		{Base: "Timeline", Name: "CompactDots"},
		{Base: "FontCard", Name: "Button"},
		{Base: "Mystery", Name: "Custom"},
	}
	if got := FilterForPackage(Package{Name: "pages"}, in); len(got) != 3 {
		t.Errorf("FilterForPackage(pages) dropped overlays: %+v", got)
	}
	if got := FilterForPackage(Package{Name: "inputs", ImportPath: glimmerModule + "/inputs"}, in); len(got) != 1 || got[0].Base != "Timeline" {
		t.Errorf("FilterForPackage(inputs) = %+v, want only Timeline", got)
	}
}
