//go:build !js

package variantio

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/tools/go/packages"
)

// typeCheck type-checks the file as an ad-hoc package: undefined names
// surface as errors. Bare same-package names (the emitter's stripped
// qualifiers) are undefined in the ad-hoc package by construction, so each
// one is re-resolved against the target package's own scope below. The load
// runs in dir's module when dir is inside one that provides the file's
// imports, else in the current module (see loadDir).
//
// The source is staged in a private directory (not the shared temp root):
// go list loads a file query alongside its directory, so any other .go
// file sitting in the shared temp dir would join the package and break the
// gate.
func typeCheck(dir, targetPackage, targetImportPath, filename string, src []byte) error {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filename, src, 0)
	if err != nil {
		return fmt.Errorf("%s: does not parse: %v", filename, err)
	}
	if !inModule(dir) {
		dir = ""
	}
	scope := targetScope{dir: dir, importPath: targetImportPath}
	dir = loadDir(dir, file)
	tmpDir, terr := os.MkdirTemp("", "variants-check-*")
	if terr != nil {
		return fmt.Errorf("%s: cannot stage type-check: %v", filename, terr)
	}
	defer os.RemoveAll(tmpDir)
	staged := filepath.Join(tmpDir, filepath.Base(filename))
	if werr := os.WriteFile(staged, src, 0o600); werr != nil {
		return fmt.Errorf("%s: cannot stage type-check: %v", filename, werr)
	}
	cfg := &packages.Config{
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedTypes | packages.NeedTypesInfo,
		Dir:  dir,
	}
	pkgs, lerr := packages.Load(cfg, "file="+staged)
	if lerr != nil {
		return fmt.Errorf("%s: cannot type-check: %v", filename, lerr)
	}
	var reasons []string
	for _, p := range pkgs {
		for _, e := range p.Errors {
			if name, bare := undefinedName(e.Msg); bare && scope.has(name) {
				continue // own-package bare name — resolves in place
			}
			reasons = append(reasons, strings.ReplaceAll(e.Msg, staged, filename))
		}
	}
	if len(reasons) > 0 {
		return fmt.Errorf("%s: does not type-check: %s", filename, strings.Join(reasons, "; "))
	}
	return nil
}

// inModule reports whether dir is inside a Go module (a go.mod is found by
// walking up). Empty dir means the current working directory, which the
// caller runs inside a module.
func inModule(dir string) bool {
	if dir == "" {
		return true
	}
	for d := dir; ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, "go.mod")); err == nil {
			return true
		}
		parent := filepath.Dir(d)
		if parent == d {
			return false
		}
	}
}

// loadDir reports the directory the type-check load runs in: dir when its
// module provides every package the file imports, else "" (the current
// module). A go.mod above dir that does not provide them is not the
// target's module context but an unrelated one — e.g. a stray go.mod in the
// user's home directory above the system temp folder — and loading there
// leaves every import unresolved ("invalid package name"). The fallback
// still type-checks every name; only the module that resolves imports
// changes, exactly as for a dir outside any module.
func loadDir(dir string, file *ast.File) string {
	if dir == "" {
		return ""
	}
	var paths []string
	for _, imp := range file.Imports {
		if path, err := strconv.Unquote(imp.Path.Value); err == nil {
			paths = append(paths, path)
		}
	}
	if len(paths) == 0 {
		return dir
	}
	pkgs, err := packages.Load(&packages.Config{Mode: packages.NeedName, Dir: dir}, paths...)
	if err != nil {
		return ""
	}
	for _, p := range pkgs {
		if len(p.Errors) > 0 {
			return ""
		}
	}
	return dir
}

// undefinedName reports whether msg is a "undefined: X" (or "undeclared
// name: X") diagnostic naming a bare identifier and, if so, the name.
//
// A qualified name ("undefined: inputs.NoSuchVariant") is not bare: it
// names a missing member of an imported package, which no target package's
// own scope can supply, so it is refused without loading that scope. The
// load type-checks the whole target package and was the slow half of
// every refusal.
func undefinedName(msg string) (string, bool) {
	for _, prefix := range []string{"undefined: ", "undeclared name: "} {
		if i := strings.Index(msg, prefix); i >= 0 {
			name := strings.TrimSpace(msg[i+len(prefix):])
			if f, _, _ := strings.Cut(name, " "); f != "" {
				name = strings.Trim(f, "\"")
			}
			if strings.Contains(name, ".") {
				return "", false
			}
			return name, true
		}
	}
	return "", false
}

// targetScope is the target package's scope for one Check, loaded on first
// use and only when a bare name needs resolving. It is never kept across
// checks: a long-running designer may have edited the target package (added
// the constant a new variant names) since the last save.
type targetScope struct {
	dir, importPath string
	loaded          bool
	pkg             *packages.Package
}

// has reports whether name is declared in the target package's scope (a
// type, const, var or func the bare reference resolves to once the file
// lives in that package). An unloadable target never resolves.
func (s *targetScope) has(name string) bool {
	if name == "" || s.importPath == "" {
		return false
	}
	if !s.loaded {
		s.loaded = true
		cfg := &packages.Config{Mode: packages.NeedName | packages.NeedTypes, Dir: s.dir}
		if pkgs, err := packages.Load(cfg, s.importPath); err == nil && len(pkgs) > 0 {
			s.pkg = pkgs[0]
		}
	}
	if s.pkg == nil || s.pkg.Types == nil {
		return false
	}
	return s.pkg.Types.Scope().Lookup(name) != nil
}
