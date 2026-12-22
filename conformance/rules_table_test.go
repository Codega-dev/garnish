package conformance

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestRuleTableOrder pins Rules() to the order the rules had when each
// registered itself from an init (file-name order).
func TestRuleTableOrder(t *testing.T) {
	want := []string{
		"composed-cell",
		"child-host-contract",
		"raw-color",
		"compose-not-repaint",
		"dnd-contract",
		"dnd-dead-target",
		"doc-invariant",
		"hand-drawing",
		"magic-geometry",
		"go-built-cells",
		"gofmt",
		"hand-compose",
		"icon-button-content",
		"leaky-import",
		"make-constructor",
		"named-spacing",
		"no-reflect-method-lookup",
		"no-runtime-reflect",
		"children-draw-pairing",
		"raw-type",
		"redundant-chrome",
		"literal-shape-role",
		"single-active-signal",
		"custom-spacing",
		"state-layer-opacity",
		"tab-reinvent",
		"unknown-icon",
		"unknown-color-token",
		"unknown-variant",
		"variant-style-field",
		"wire-config",
		"suppression-has-a-reason",
		"ignore-directive-budget",
		"hand-wiring",
		"dead-record-scope",
		"dual-wiring",
	}
	var got []string
	for _, r := range Rules() {
		got = append(got, r.Name)
	}
	if !slices.Equal(got, want) {
		t.Errorf("Rules() names =\n%v\nwant\n%v", got, want)
	}
}

// TestNoInitRegistersRules fails on an init in this package that builds a
// Rule or names a Check function: an init always runs, so the browser build
// (which links this package through conformance/pagecheck) would keep every
// such check linked. Rules belong in ruleTable (rules_table.go).
func TestNoInitRegistersRules(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		f, err := parser.ParseFile(fset, name, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || fn.Name.Name != "init" || fn.Body == nil {
				continue
			}
			body := string(src[fset.Position(fn.Body.Pos()).Offset:fset.Position(fn.Body.End()).Offset])
			if strings.Contains(body, "Rule{") || strings.Contains(body, "Check") {
				t.Errorf("%s: func init registers a rule — add it to ruleTable in rules_table.go instead", name)
			}
		}
	}
}
