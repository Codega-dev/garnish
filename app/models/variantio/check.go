package variantio

import (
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

// WriteFile renders variants for targetPackage (import path
// targetImportPath) and writes filename under dir — or refuses, leaving any
// prior file untouched, when the result would not compile in that package.
// An empty variant set removes a stale file instead of leaving a dead init.
// The returned error names the file and the reason.
func WriteFile(dir, filename, targetPackage, targetImportPath string, variants []catalog.Variant) error {
	kept := FilterForPackage(targetPackage, variants)
	if len(kept) == 0 {
		if rerr := os.Remove(filepath.Join(dir, filename)); rerr != nil && !os.IsNotExist(rerr) {
			return fmt.Errorf("%s: cannot remove stale file: %v", filename, rerr)
		}
		return nil
	}
	src, eerr := EmitChecked(targetPackage, kept)
	if eerr != nil {
		return eerr
	}
	if cerr := checkInDir(dir, targetPackage, targetImportPath, filename, src); cerr != nil {
		return cerr
	}
	if werr := os.WriteFile(filepath.Join(dir, filename), src, 0o644); werr != nil {
		return fmt.Errorf("%s: cannot write: %v", filename, werr)
	}
	return nil
}
