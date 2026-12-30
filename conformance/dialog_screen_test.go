package conformance

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestDialogsAreSizedToTheScreen fails on x.Show(b.W, b.H). A dialog's scrim
// covers exactly the size Show is given, and a page's or panel's own bounds
// are smaller than the window, so the scrim stops short and the dialog sits
// off centre. Use Dialog.OpenIn(host), or pickerBounds(host) in pages.
func TestDialogsAreSizedToTheScreen(t *testing.T) {
	t.Parallel()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Dir(wd)
	for _, dir := range []string{"app", "cards", "chatpanel", "cmd", "docpage", "pages", "servedhost", "wikipage"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, e fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if e.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, path, nil, 0)
			if err != nil {
				return err
			}
			ast.Inspect(f, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok || len(call.Args) != 2 {
					return true
				}
				if selectorName(call.Fun) == "Show" && selectorName(call.Args[0]) == "W" && selectorName(call.Args[1]) == "H" {
					rel, _ := filepath.Rel(root, path)
					t.Errorf("%s:%d: dialog sized from a widget's own bounds; use OpenIn(host) or pickerBounds(host)",
						filepath.ToSlash(rel), fset.Position(call.Pos()).Line)
				}
				return true
			})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

// selectorName is the Sel name of a selector expression, "" for anything else.
func selectorName(e ast.Expr) string {
	if s, ok := e.(*ast.SelectorExpr); ok {
		return s.Sel.Name
	}
	return ""
}
