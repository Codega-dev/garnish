package conformance

import (
	"encoding/json"
	"os/exec"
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
	root := browserModuleRoot(t)
	args := append([]string{"list"}, browserModfileFlag(t, root)...)
	args = append(args, browserTagFlags(t, root)...)
	args = append(args, "-json", "-deps", "./cmd/garnish")
	cmd := exec.Command("go", args...)
	cmd.Dir = root
	cmd.Env = browserEnv()
	out, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			t.Fatalf("go list: %v\n%s", err, ee.Stderr)
		}
		t.Fatalf("go list: %v", err)
	}
	dec := json.NewDecoder(strings.NewReader(string(out)))
	var offending []string
	for dec.More() {
		var p browserPackage
		if err := dec.Decode(&p); err != nil {
			t.Fatalf("decode go list output: %v", err)
		}
		if !strings.HasSuffix(p.ImportPath, "app/fonts") && !strings.Contains(filepath.ToSlash(p.Dir), "/app/fonts") {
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
	if !strings.Contains(string(out), "app/fonts") {
		t.Fatal("app/fonts not found in the browser package graph; the scan checked nothing")
	}
}
