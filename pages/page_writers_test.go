package pages

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// A page is saved by Designer.writeCanvas alone: in the browser it merges what others wrote,
// asks, and refuses a place outside the project. Whoever calls what is below it writes over
// their work without a word.
func TestOnlyWriteCanvasSavesPages(t *testing.T) {
	may := map[string][]string{
		"saveDoc":  {"writeCanvas"},
		"writeDoc": {"saveDoc", "save", "previewPath"},
		// These make a file that is not there yet, after mayWrite.
		"gowrite.Save":         {"writeDoc", "createPage", "populateExplorer"},
		"garnishemit.SaveFile": {"writeDoc"},
	}
	names, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]int{}
	for _, name := range names {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				callee := ""
				switch f := call.Fun.(type) {
				case *ast.Ident:
					callee = f.Name
				case *ast.SelectorExpr:
					if x, ok := f.X.(*ast.Ident); ok {
						callee = x.Name + "." + f.Sel.Name
					}
				}
				if callers, ok := may[callee]; ok {
					found[callee]++
					if !slices.Contains(callers, fn.Name.Name) {
						t.Errorf("%s: %s calls %s; save a page with writeCanvas", name, fn.Name.Name, callee)
					}
				}
				return true
			})
		}
	}
	for callee := range may {
		if found[callee] == 0 {
			t.Errorf("nobody calls %s any more: take it off the list", callee)
		}
	}
}
