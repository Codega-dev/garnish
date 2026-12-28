//go:build js

package conformance

// discoverGlimmerWidgets is the browser stub of the native discovery: the
// check type-checks Go source with the `go` toolchain, which a browser does
// not have (see TestBrowserBuildDeps and conformance/handcompose_types_js.go
// for the same pattern). The real-tree test is therefore skipped in the
// browser build; the pure evaluator and its fixture tests run everywhere.
type errString string

func (e errString) Error() string { return string(e) }

var errNoWidgetType = errString("glimmer core.Widget type not found among loaded packages")

func discoverGlimmerWidgets(root string) ([]glimmerWidget, error) { return nil, errNoWidgetType }
