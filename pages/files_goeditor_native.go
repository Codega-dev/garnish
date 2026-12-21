//go:build !js

package pages

import (
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/editors/golang"
)

// goFlavor builds the Go editor flavor for a .go file: full go/analysis vet
// passes plus a Build command wired to runGoBuild. The browser build is
// standard Go for js/wasm (files_goeditor_js.go) and returns a
// scanner+parser-only flavor with no analyzers and no Build button: there
// is no `go` command or local file system in the browser.
func (f *Files) goFlavor() golang.GoFlavor {
	return golang.GoFlavor{
		Analyzers:   golang.DefaultGoAnalyzers(),
		AnalyzerCfg: golang.DefaultGoAnalyzerCfg(),
		OnBuild:     func(e *editors.Editor) { f.runGoBuild(e) },
	}
}

// runGoBuild is the GoFlavor.OnBuild handler: runs `go build` in the
// directory of the editor's file and surfaces the result through a shell
// toast. The editor's own Doc is left alone — parse-level errors
// already render via Validate; this is just a smoke build.
func (f *Files) runGoBuild(ed *editors.Editor) {
	if f.notify == nil || ed == nil || ed.Path == "" {
		return
	}
	dir := filepath.Dir(ed.Path)
	cmd := exec.Command("go", "build", "./...")
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		f.notify.Error("build:"+dir, "Build failed: "+msg)
		return
	}
	f.notify.Success("build:"+dir, "Build OK: "+dir)
}
