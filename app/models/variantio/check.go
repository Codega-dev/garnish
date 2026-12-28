package variantio

import (
	"bytes"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"

	"github.com/ricochet2200/glimmer/catalog"
)

// This file is the save gate: before a variants file is written, Check
// verifies it would actually compile in its target package — parsing it,
// refusing a self-import (the file's package importing its own import path,
// which no Go build survives), and type-checking every referenced name via
// typeCheck (check_native.go; skipped in the browser build, see
// check_js.go). A failure names the file and the reason, and the save
// writes nothing.

// Check verifies that src — a variants file to be written as filename into
// the package targetPackage (import path targetImportPath) — compiles there.
// Same-package (bare) names, which the emitter strips of their qualifier,
// resolve against the target package's own scope; every other name must
// resolve through the file's imports. dir, when non-empty, is the module
// context the check runs in (the target package's directory); empty means
// the current working directory.
func Check(targetPackage, targetImportPath, filename string, src []byte) error {
	return checkInDir("", targetPackage, targetImportPath, filename, src)
}

func checkInDir(dir, targetPackage, targetImportPath, filename string, src []byte) error {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filename, src, 0)
	if err != nil {
		return fmt.Errorf("%s: does not parse: %v", filename, err)
	}
	if file.Name.Name != targetPackage {
		return fmt.Errorf("%s: package %s, want %s", filename, file.Name.Name, targetPackage)
	}
	for _, imp := range file.Imports {
		path, uerr := strconv.Unquote(imp.Path.Value)
		if uerr != nil {
			continue
		}
		if path == targetImportPath {
			return fmt.Errorf("%s: imports its own package %q: a package may not import itself", filename, path)
		}
	}
	// The type check needs the `go` command; in the browser build it is
	// skipped (see check_js.go), as pages/doc_io.go already skips the whole
	// check when a project has no go.mod.
	return typeCheck(dir, targetPackage, targetImportPath, filename, src)
}

// WriteFile makes the variants file filename of pkg under dir hold now, where
// it held was (see Update) — or refuses, leaving any prior file untouched, when
// the result would not compile in that package. A folder without a go.mod has
// no package to compile it in, so there it is written unchecked. A file that
// nothing is left in goes. The returned error names the file and the reason.
func WriteFile(dir, filename string, pkg Package, was, now []catalog.Variant) error {
	path := filepath.Join(dir, filename)
	prior, rerr := os.ReadFile(path)
	if rerr != nil && !os.IsNotExist(rerr) {
		return fmt.Errorf("%s: cannot read: %v", filename, rerr)
	}
	src, err := Update(pkg, prior, was, now)
	switch {
	case err != nil:
		return fmt.Errorf("%s: %w", filename, err)
	case src == nil && prior == nil, src != nil && bytes.Equal(src, prior):
		return nil
	case src == nil:
		if err := os.Remove(path); err != nil {
			return fmt.Errorf("%s: cannot remove stale file: %v", filename, err)
		}
		return nil
	}
	if pkg.ImportPath != "" {
		if err := checkInDir(dir, pkg.Name, pkg.ImportPath, filename, src); err != nil {
			return err
		}
	}
	if err := os.WriteFile(path, src, 0o644); err != nil {
		return fmt.Errorf("%s: cannot write: %v", filename, err)
	}
	return nil
}
