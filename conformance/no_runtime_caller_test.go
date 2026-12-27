package conformance

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// TestConformanceTestsNeverCallRuntimeCaller pins bug
// 7eaa4c97-72b5-4823-a00a-3d061194953f: mci's gates build with -trimpath,
// where runtime.Caller returns a path that is not on disk, so a conformance
// test resolving files through it scans nothing and passes vacuously. Every
// .go file under conformance/ must resolve files from os.Getwd() and
// GLIMMER_SRC instead. The check parses with go/ast, so comments and string
// literals mentioning runtime.Caller do not trigger it, and it resolves the
// "runtime" import by path so a renamed import (rt "runtime") is caught too.
func TestConformanceTestsNeverCallRuntimeCaller(t *testing.T) {
	t.Parallel()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Dir(cwd)
	files := trackedRepoGoFiles(t, root)
	var conformanceFiles []string
	for _, rel := range files {
		if strings.HasPrefix(rel, "conformance/") && !strings.Contains(strings.TrimPrefix(rel, "conformance/"), "/") {
			conformanceFiles = append(conformanceFiles, rel)
		}
	}
	// trackedRepoGoFiles is git-dependent; fall back to a directory walk so
	// the check still runs when git is unavailable.
	if len(conformanceFiles) == 0 {
		err := filepath.WalkDir(cwd, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.IsDir() && filepath.Ext(path) == ".go" {
				rel, err := filepath.Rel(root, path)
				if err != nil {
					return err
				}
				conformanceFiles = append(conformanceFiles, filepath.ToSlash(rel))
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(conformanceFiles) == 0 {
		t.Fatal("no .go files found under conformance/ — nothing to check")
	}
	sort.Strings(conformanceFiles)

	fset := token.NewFileSet()
	for _, rel := range conformanceFiles {
		path := filepath.Join(root, filepath.FromSlash(rel))
		file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("parse %s: %v", rel, err)
		}
		runtimeNames := map[string]bool{}
		for _, imp := range file.Imports {
			if imp.Path.Value == `"runtime"` {
				name := "runtime"
				if imp.Name != nil {
					name = imp.Name.Name
				}
				runtimeNames[name] = true
			}
		}
		if len(runtimeNames) == 0 {
			continue
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			ident, ok := sel.X.(*ast.Ident)
			if !ok || !runtimeNames[ident.Name] {
				return true
			}
			if sel.Sel.Name == "Caller" || sel.Sel.Name == "Callers" {
				pos := fset.Position(call.Pos())
				t.Errorf("%s:%d: %s.%s call — resolve files from os.Getwd()/GLIMMER_SRC instead (bug 7eaa4c97-72b5-4823-a00a-3d061194953f)", rel, pos.Line, ident.Name, sel.Sel.Name)
			}
			return true
		})
	}
}
