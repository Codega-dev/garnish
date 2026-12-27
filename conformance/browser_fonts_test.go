package conformance

import (
	"path/filepath"
	"strings"
	"testing"
)

// browserPackage is the subset of `go list -json` output we need.
type browserPackage struct {
	ImportPath string   `json:"ImportPath"`
	Dir        string   `json:"Dir"`
	EmbedFiles []string `json:"EmbedFiles"`
}

// TestBrowserBuildNoEmbeddedFonts fails when the js/wasm package graph
// embeds any .ttf from app/fonts. The browser build fetches those on first
// use instead of bundling them.
func TestBrowserBuildNoEmbeddedFonts(t *testing.T) {
	t.Parallel()
	pkgs := browserPackages(t)
	var offending []string
	seenFonts := false
	for _, p := range pkgs {
		if strings.HasSuffix(p.ImportPath, "app/fonts") || strings.Contains(filepath.ToSlash(p.Dir), "/app/fonts") {
			seenFonts = true
		} else {
			continue
		}
		for _, f := range p.EmbedFiles {
			if strings.HasSuffix(strings.ToLower(f), ".ttf") {
				offending = append(offending, p.ImportPath+": "+f)
			}
		}
	}
	if len(offending) > 0 {
		t.Fatalf("js build embeds %d .ttf from app/fonts:\n%s", len(offending), strings.Join(offending, "\n"))
	}
	// Guard against a no-op scan: the app/fonts package must actually be in
	// the graph.
	if !seenFonts {
		t.Fatal("app/fonts not found in the browser package graph; the scan checked nothing")
	}
}
