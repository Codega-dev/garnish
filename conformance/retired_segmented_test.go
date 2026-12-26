package conformance

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestNoGarnishReferenceToRetiredSegmentedForms pins the seg-retire contract
// on the garnish side: no non-test garnish source names the retired segmented
// forms — NewToggleButtonGroup, *inputs.ToggleButtonGroup, or a RadioButton
// wearing the Segmented variant. The legacy reader and its tests are the
// only places that may still mention the old type name.
//
// The generated widgetschema and enumcodec trees are out of scope (seg-retire
// regenerates them), so the walk skips them: until then they still carry the
// old entries.
func TestNoGarnishReferenceToRetiredSegmentedForms(t *testing.T) {
	t.Parallel()
	// A test runs in its package directory; the repository root is its parent
	// (runtime.Caller is no use under -trimpath, which mci's gates build with).
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Dir(wd)

	// stringLiteralHolders are the non-test files allowed to carry the
	// "ToggleButtonGroup" string literal: the legacy type alias and the
	// source-reader mapping. Every other non-test file must not mention
	// the name even in a string.
	stringLiteralHolders := map[string]bool{
		"app/models/goread/goread.go": true,
		"app/catalog/catalog.go":      true,
	}

	var violations []string
	report := func(path, what string) {
		rel, err := filepath.Rel(root, path)
		if err != nil {
			rel = path
		}
		violations = append(violations, rel+": "+what)
	}

	err = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			switch info.Name() {
			case ".git", "node_modules":
				return filepath.SkipDir
			}
			rel, _ := filepath.Rel(root, path)
			if rel == "app/widgetschema" || rel == "app/enumcodec" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(info.Name(), ".go") || strings.HasSuffix(info.Name(), "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			rel = path
		}
		rel = filepath.ToSlash(rel)
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			report(path, "does not parse: "+err.Error())
			return nil
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.SelectorExpr:
				// inputs.NewToggleButtonGroup(...) — the retired constructor.
				if x.Sel.Name == "NewToggleButtonGroup" {
					report(path, "names retired constructor NewToggleButtonGroup")
					return false
				}
				// *inputs.ToggleButtonGroup (or any other mention of the
				// retired type).
				if x.Sel.Name == "ToggleButtonGroup" {
					report(path, "names retired type inputs.ToggleButtonGroup")
					return false
				}
			case *ast.CallExpr:
				// catalog.ApplyVariant(w, "RadioButton", "Segmented") —
				// the retired variant application.
				sel, ok := x.Fun.(*ast.SelectorExpr)
				if !ok || sel.Sel.Name != "ApplyVariant" || len(x.Args) < 3 {
					return true
				}
				base, ok1 := stringLiteral(x.Args[1])
				name, ok2 := stringLiteral(x.Args[2])
				if ok1 && ok2 && base == "RadioButton" && name == "Segmented" {
					report(path, `applies retired variant ApplyVariant(_, "RadioButton", "Segmented")`)
					return false
				}
			case *ast.BasicLit:
				if x.Kind == token.STRING && strings.Contains(stringValue(x.Value), "ToggleButtonGroup") {
					if !stringLiteralHolders[rel] {
						report(path, "string literal mentions ToggleButtonGroup outside the legacy reader")
						return false
					}
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatalf("walk: %v", err)
	}
	// The walk above pins the seam to its files; anything outside it is a
	// violation.
	for _, v := range violations {
		t.Errorf("retired segmented form: %s", v)
	}
}

// stringLiteral reports whether e is a double-quoted Go string literal and,
// when it is, its unquoted value.
func stringLiteral(e ast.Expr) (string, bool) {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	return stringValue(lit.Value), true
}

// stringValue unquotes a Go string literal's source spelling; the raw
// spelling is returned unchanged when it does not unquote.
func stringValue(quoted string) string {
	if len(quoted) >= 2 && quoted[0] == '"' {
		if s, err := strconv.Unquote(quoted); err == nil {
			return s
		}
	}
	return quoted
}
