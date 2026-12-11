// An external test package, so it can link garnish's own widget packages:
// cards and pages register widgets in glimmer's catalog too (TicketChatPanel
// and its profile variants among them), and both import this package.
package catalog_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	_ "example.com/garnish/app/catalog"
	_ "example.com/garnish/cards"
	_ "example.com/garnish/pages"
	gcat "github.com/ricochet2200/glimmer/catalog"
)

// ApplyVariant returns an error for an unregistered base or variant, and the
// generated .glimmer.go files drop it, so a typo ("Tonal" on Button) renders
// as the default with nothing failing. This walks every .glimmer.go in garnish
// and in the glimmer module and checks each literal ApplyVariant call against
// the live registry — glimmer's widgets plus the ones garnish's cards and
// pages register, as the designer binary has it; the names come from the
// registry, never from a list here.
func TestGlimmerFilesApplyOnlyRegisteredVariants(t *testing.T) {
	out, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "github.com/ricochet2200/glimmer").Output()
	if err != nil {
		t.Fatalf("locating glimmer module: %v", err)
	}
	glimmerDir := strings.TrimSpace(string(out))
	garnishDir, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}

	checked := 0
	for _, root := range []string{garnishDir, glimmerDir} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if n := d.Name(); n == ".git" || n == "node_modules" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".glimmer.go") {
				return nil
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, path, src, 0)
			if err != nil {
				t.Errorf("%s: %v", path, err)
				return nil
			}
			ast.Inspect(f, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok || len(call.Args) != 3 {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || sel.Sel.Name != "ApplyVariant" {
					return true
				}
				if x, ok := sel.X.(*ast.Ident); !ok || x.Name != "catalog" {
					return true
				}
				base, ok1 := stringLit(call.Args[1])
				name, ok2 := stringLit(call.Args[2])
				if !ok1 || !ok2 {
					return true
				}
				checked++
				pos := fset.Position(call.Pos())
				if _, ok := gcat.Get(base); !ok {
					t.Errorf("%s:%d: ApplyVariant base %q is not a registered widget", path, pos.Line, base)
					return true
				}
				names := gcat.Variants(base)
				for _, v := range names {
					if v == name {
						return true
					}
				}
				t.Errorf("%s:%d: no variant %q on %q; registered variants: %s",
					path, pos.Line, name, base, strings.Join(names, ", "))
				return true
			})
			return nil
		})
		if err != nil {
			t.Fatalf("walking %s: %v", root, err)
		}
	}
	if checked == 0 {
		t.Fatal("no literal ApplyVariant calls found; the walk is not reaching the .glimmer.go files")
	}
}

func stringLit(e ast.Expr) (string, bool) {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	s, err := strconv.Unquote(lit.Value)
	return s, err == nil
}
