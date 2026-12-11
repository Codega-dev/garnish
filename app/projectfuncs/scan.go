// Package projectfuncs scans a project's Go source for nullary
// top-level functions — `func Name()` with no parameters and no
// results — grouped by the package they're declared in. Garnish offers
// these as the candidate targets a Button's OnClick can subscribe to:
// the only signature that drops cleanly into Button.SubscribeClicked(fn
// func()) is `func()`, and same-package candidates need no import
// management in the generated .glimmer.go.
//
// The scan is a one-shot filesystem walk (test files, vendor/, and
// hidden directories are skipped); the canvas never re-scans at runtime.
package projectfuncs

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Scan walks root for *.go files and returns a map of package name →
// sorted, de-duplicated names of `func Name()` declarations (no params,
// no results, no receiver). Unreadable / unparseable files are skipped.
// A nil/empty root yields an empty map.
func Scan(root string) map[string][]string {
	out := map[string]map[string]bool{}
	if root == "" {
		return map[string][]string{}
	}
	fset := token.NewFileSet()
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			name := d.Name()
			// Skip hidden dirs (.git, .idea, …) and vendor/.
			if path != root && (strings.HasPrefix(name, ".") || name == "vendor") {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		src, rerr := os.ReadFile(path)
		if rerr != nil {
			return nil
		}
		file, perr := parser.ParseFile(fset, path, src, 0)
		if perr != nil || file.Name == nil {
			return nil
		}
		pkg := file.Name.Name
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || fn.Name == nil {
				continue
			}
			if !isNullary(fn.Type) {
				continue
			}
			if out[pkg] == nil {
				out[pkg] = map[string]bool{}
			}
			out[pkg][fn.Name.Name] = true
		}
		return nil
	})

	res := make(map[string][]string, len(out))
	for pkg, names := range out {
		list := make([]string, 0, len(names))
		for n := range names {
			list = append(list, n)
		}
		sort.Strings(list)
		res[pkg] = list
	}
	return res
}

// isNullary reports whether ft describes a function taking no parameters
// and returning nothing.
func isNullary(ft *ast.FuncType) bool {
	if ft == nil {
		return false
	}
	if ft.Params != nil && len(ft.Params.List) > 0 {
		return false
	}
	if ft.Results != nil && len(ft.Results.List) > 0 {
		return false
	}
	return true
}
