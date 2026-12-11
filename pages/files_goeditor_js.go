//go:build js

package pages

import "github.com/ricochet2200/glimmer/editors/golang"

// goFlavor returns the browser Go editor flavor: scanner highlighting and
// go/parser diagnostics, with no go/analysis vet passes and no Build button.
// The browser build is standard Go for js/wasm; there is no `go` command or
// local file system in the browser. The native build
// (files_goeditor_native.go) adds analyzers and a `go build` command,
// neither of which has a browser analogue.
func (f *Files) goFlavor() golang.GoFlavor {
	return golang.GoFlavor{}
}
