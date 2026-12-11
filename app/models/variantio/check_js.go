//go:build js

package variantio

// typeCheck is skipped in the browser build: the type check runs the `go`
// command through golang.org/x/tools/go/packages, and a browser has no `go`
// command. Saving a variants file still runs the parse, package-name and
// self-import checks in check.go.
func typeCheck(dir, targetPackage, targetImportPath, filename string, src []byte) error {
	return nil
}
