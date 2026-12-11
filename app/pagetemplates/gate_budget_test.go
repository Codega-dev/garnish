package pagetemplates

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The -short tier's budget of full-gate runs, as gatePerTemplate*templates +
// gateFixed. A full -short run measured 82 runs for 10 templates (about 230
// before the fixture was shared); 5*10+45 = 95 leaves about 15% headroom.
const (
	gatePerTemplate = 5
	gateFixed       = 45
)

// gateBudgetVerdict reports why runs full-gate runs break the -short budget for
// a corpus of the given size, or "" when they do not. The full tier has no
// budget.
func gateBudgetVerdict(runs int64, templates int, short bool) string {
	budget := int64(gatePerTemplate*templates + gateFixed)
	if !short || runs <= budget {
		return ""
	}
	return fmt.Sprintf("%d full-gate runs (emit and render), budget %d for %d templates: "+
		"share gateFixture, or move the repeat behind testing.Short()", runs, budget, templates)
}

func TestGateBudgetVerdict(t *testing.T) {
	const templates = 10
	budget := int64(gatePerTemplate*templates + gateFixed)
	cases := []struct {
		name  string
		runs  int64
		short bool
		over  bool
	}{
		{"under budget", budget - 1, true, false},
		{"at budget", budget, true, false},
		{"over budget", budget + 1, true, true},
		{"full tier is not budgeted", budget * 10, false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := gateBudgetVerdict(c.runs, templates, c.short)
			if !c.over {
				if got != "" {
					t.Errorf("verdict = %q, want none", got)
				}
				return
			}
			for _, want := range []string{
				fmt.Sprint(c.runs), fmt.Sprint(budget), "gateFixture", "testing.Short()",
			} {
				if !strings.Contains(got, want) {
					t.Errorf("verdict %q does not mention %q", got, want)
				}
			}
		})
	}
}

// A gate call that skips the wrappers is invisible to the budget, so every one
// outside gate_fixture_test.go fails here. It rejects any reference, not only a
// call, since a function value would get around the counter just as well.
func TestGateCallsGoThroughTheCounter(t *testing.T) {
	files, err := filepath.Glob("*_test.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("no test files found (err=%v); the check would prove nothing", err)
	}
	gated := map[string]bool{"EmitPage": true, "RenderPage": true, "Generate": true}
	fset := token.NewFileSet()
	for _, name := range files {
		if name == "gate_fixture_test.go" {
			continue
		}
		file, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		local := ""
		for _, imp := range file.Imports {
			if p, _ := strconv.Unquote(imp.Path.Value); p == "example.com/garnish/app/pagegen" {
				local = "pagegen"
				if imp.Name != nil {
					local = imp.Name.Name
				}
			}
		}
		if local == "" {
			continue
		}
		if local == "." {
			t.Errorf("%s dot-imports pagegen, which hides its gate calls from this check", name)
			continue
		}
		ast.Inspect(file, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok || !gated[sel.Sel.Name] {
				return true
			}
			if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == local {
				t.Errorf("%s:%d calls pagegen.%s directly; use the counting wrapper in gate_fixture_test.go",
					name, fset.Position(sel.Pos()).Line, sel.Sel.Name)
			}
			return true
		})
	}
}
