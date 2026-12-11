//go:build js

package gowrite

// CleanImports is a no-op in the browser build (standard Go for js/wasm).
// goimports rewrites files on disk and there is no `go` command or local
// file system in a browser, and exporting Go source to the local filesystem
// is a native-only designer affordance with no analogue in the browser.
// gowrite.Build/EmitFile already gofmt their output, so emitted code stays
// well-formed; only the import-tidying pass is skipped here.
func CleanImports(path string) error { return nil }
