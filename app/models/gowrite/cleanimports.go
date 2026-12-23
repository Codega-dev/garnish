//go:build !js

package gowrite

import (
	"bytes"
	"os"

	"example.com/garnish/app/atomicfile"

	goimports "golang.org/x/tools/imports"
)

// CleanImports runs goimports on the file at path in-process: unused imports
// are pruned and any missing ones are added. The file must already exist. A
// formatting error or a file that cannot be parsed is returned as an error;
// a file that is already clean results in a no-op write (bytes are compared
// before writing).
//
// goimports rewrites files on disk through golang.org/x/tools/imports. The
// browser build is standard Go for js/wasm (cleanimports_js.go) and
// therefore stubs this out: there is no `go` command or local file system
// in the browser, and code export to a local Go file is a native-only
// affordance.
func CleanImports(path string) error {
	src, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	cleaned, err := goimports.Process(path, src, nil)
	if err != nil {
		return err
	}
	if bytes.Equal(src, cleaned) {
		return nil
	}
	return atomicfile.Write(path, cleaned, 0o644)
}
