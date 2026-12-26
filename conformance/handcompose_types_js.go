//go:build js

package conformance

import "path/filepath"

// handComposeNonWidget is the browser stub of the receiver-type check: the
// check type-checks Go source with the `go` toolchain, which a browser does
// not have (see TestBrowserBuildDeps, and app/models/variantio/check_js.go
// for the same pattern). With no type information nothing is recorded
// non-widget, so every call stays flagged — the rule's safe direction.
func handComposeNonWidget(dirs []string, calls map[string]bool) map[string]map[int]bool { return nil }

// normalizeComposePath is the js stub of the native form: there is no
// filesystem to resolve, so a path is just cleaned.
func normalizeComposePath(p string) string { return filepath.Clean(p) }
