package glimmervariantsrc

import (
	"go/parser"
	"go/token"
	"os"
	"regexp"
	"strings"
	"testing"
)

// These tests run the rewriter against the ACTUAL current glimmer source (found
// via `go list`), asserting the output still parses. They catch drift between the
// fixtures and the real registration shapes without ever writing to disk. They
// skip when glimmer can't be located (e.g. no toolchain), so they don't fail CI
// environments that lack it.

// They fail when glimmer is there but the file is not: glimmer moved it.
func readGlimmer(t *testing.T, rel string) (string, bool) {
	t.Helper()
	root, err := glimmerRoot()
	if err != nil {
		t.Skipf("glimmer source not locatable (%v); skipping real round-trip", err)
		return "", false
	}
	b, err := os.ReadFile(root + "/" + rel)
	if err != nil {
		t.Fatal(err)
	}
	return string(b), true
}

func parses(t *testing.T, src string) {
	t.Helper()
	if _, err := parser.ParseFile(token.NewFileSet(), "x.go", src, parser.ParseComments); err != nil {
		t.Fatalf("rewritten real source does not parse: %v", err)
	}
}

// TestReal_BasesAreWhereTheMapSays finds each base's registration in the file that
// variantSrcRel names, so that a move in glimmer is noticed here and not by an edit.
func TestReal_BasesAreWhereTheMapSays(t *testing.T) {
	for base, rel := range variantSrcRel {
		src, ok := readGlimmer(t, rel)
		if !ok {
			return
		}
		literal := regexp.MustCompile(`Base:\s+"` + base + `"`).MatchString(src)
		if !literal && !strings.Contains(src, `RegisterEnumVariants("`+base+`"`) {
			t.Errorf("%s registers no variant of %s", rel, base)
		}
	}
}

func TestReal_LiftEnumPair_Chip(t *testing.T) {
	src, ok := readGlimmer(t, "inputs/chip_catalog.go")
	if !ok {
		return
	}
	out, err := RewriteStructural(src, StructuralEdit{
		Base: "Chip", Name: "Filled", Summary: "Solid filled pill (MUI filled chip).",
		Overrides: []Override{{Field: "Variant", ValueExpr: "ChipFilled"}, {Field: "FullWidth", ValueExpr: "true"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	parses(t, out)
}

func TestReal_LiftEnumPair_Container(t *testing.T) {
	src, ok := readGlimmer(t, "inputs/container_catalog.go")
	if !ok {
		return
	}
	out, err := RewriteStructural(src, StructuralEdit{
		Base: "Container", Name: "Plain",
		Overrides: []Override{{Field: "Variant", ValueExpr: "theme.ContainerPlain"}, {Field: "OverflowY", ValueExpr: "inputs.OverflowScroll"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	parses(t, out)
}

// TestReal_EditRuleEditorFullDescendants rewrites the real
// ruleeditor_catalog.go's Full literal — a catalog.Variant nested inside
// the densities slice, not a top-level call — adding a Descendants
// section. It proves the mapping and the in-place regeneration path on
// the actual file, without writing to disk.
func TestReal_EditRuleEditorFullDescendants(t *testing.T) {
	src, ok := readGlimmer(t, "inputs/ruleeditor_catalog.go")
	if !ok {
		return
	}
	out, err := RewriteStructural(src, StructuralEdit{
		Base: "RuleEditor", Name: "Full", Summary: "Grips, messages, group adders.",
		Descendants: []DescendantEdit{
			{Role: "rule-combinator", Base: "ButtonGroup", Overrides: []Override{
				{Field: "Size", ValueExpr: "theme.ButtonSizeSmall"},
			}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	parses(t, out)
	if got := strings.Count(out, `"Full"`); got != 1 {
		t.Errorf("expected exactly one Full literal after rewrite, got %d", got)
	}
	if !strings.Contains(norm(out), `Descendants: []catalog.DescendantRule{{Role: "rule-combinator", Base: "ButtonGroup"`) {
		t.Errorf("expected the Descendants section in the regenerated Full literal")
	}
}
