package conformance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestHandComposeNonWidget_nonModuleDirsReturnNil pins the race-free path
// for an unresolvable directory set: a temp dir is outside any Go module,
// so load drops it and handComposeNonWidget must return nil without
// reading the process-wide cache — which a real-tree load (primed at
// process start, see main_test.go) may be writing concurrently. Serial on
// purpose: it must not race the parallel real-tree tests' resolver load.
func TestHandComposeNonWidget_nonModuleDirsReturnNil(t *testing.T) {
	if got := handComposeNonWidget([]string{t.TempDir()}, map[string]bool{"AddChild": true}); got != nil {
		t.Fatalf("handComposeNonWidget(non-module dir) = %v, want nil", got)
	}
}

// TestHandComposeNonWidget_reresolvesChangedTree pins that the receiver-type
// cache is keyed by the tree and its source files, not once per process: a
// second module-rooted tree at a different absolute path resolves after the
// first, and a time.Time.Add line added to an already-resolved file resolves
// on the next call. Each tree is a self-contained module that replaces
// glimmer with a tiny temp copy, so the test touches neither the repository's
// tracked tree nor its sibling checkouts.
func TestHandComposeNonWidget_reresolvesChangedTree(t *testing.T) {
	calls := map[string]bool{"Add": true}
	widget := writeComposeWidgetModule(t)

	tree1 := writeComposeModule(t, widget, "example.com/handcomposefixture/one")
	file1 := filepath.Join(tree1, "images.go")
	writeComposeSource(t, file1, composeTreeSource)
	line1 := composeCallLine(t, file1, "time.Now().Add(linkLife)")
	if nw := handComposeNonWidget([]string{tree1}, calls); !nw[file1][line1] {
		t.Fatalf("first tree: time.Time.Add at %s:%d not recorded non-widget", file1, line1)
	}

	tree2 := writeComposeModule(t, widget, "example.com/handcomposefixture/two")
	file2 := filepath.Join(tree2, "images.go")
	writeComposeSource(t, file2, composeTreeSource)
	line2 := composeCallLine(t, file2, "time.Now().Add(linkLife)")
	if nw := handComposeNonWidget([]string{tree2}, calls); !nw[file2][line2] {
		t.Fatalf("second tree at different path: time.Time.Add at %s:%d not recorded non-widget", file2, line2)
	}

	// Add a new time.Time.Add line to the already-resolved tree2 file. Its
	// size (and modtime) changes, so the next call must re-resolve.
	updated := composeTreeSource + `
func linkEndLater() time.Time {
	return time.Now().Add(linkLife)
}
`
	writeComposeSource(t, file2, updated)
	newLine := composeCallLastLine(t, file2, "time.Now().Add(linkLife)")
	if newLine == line2 {
		t.Fatalf("test setup: new time.Time.Add line = %d, want a later line", newLine)
	}
	if nw := handComposeNonWidget([]string{tree2}, calls); !nw[file2][newLine] {
		t.Fatalf("changed tree: new time.Time.Add at %s:%d not recorded non-widget", file2, newLine)
	}
}

const composeTreeSource = `package fixture

import (
	"time"

	"github.com/ricochet2200/glimmer/core"
)

var _ core.Widget

const linkLife = time.Minute

func linkEnd() time.Time {
	return time.Now().Add(linkLife)
}
`

const composeWidgetSource = `package core

type Widget interface {
	Draw()
}
`

// writeComposeWidgetModule writes a minimal module at
// github.com/ricochet2200/glimmer whose core package defines Widget, so
// packages.Load resolves the receiver fixture without any sibling checkout.
func writeComposeWidgetModule(t *testing.T) string {
	t.Helper()
	dir := canonicalTempDir(t)
	writeComposeSource(t, filepath.Join(dir, "go.mod"), "module github.com/ricochet2200/glimmer\n\ngo 1.21\n")
	core := filepath.Join(dir, "core")
	if err := os.MkdirAll(core, 0o755); err != nil {
		t.Fatal(err)
	}
	writeComposeSource(t, filepath.Join(core, "widget.go"), composeWidgetSource)
	return dir
}

// writeComposeModule builds a temp module with the given path that replaces
// glimmer with widget and contains no other dependencies. It writes only
// under t.TempDir().
func writeComposeModule(t *testing.T, widget, modulePath string) string {
	t.Helper()
	dir := canonicalTempDir(t)
	mod := "module " + modulePath + "\n\ngo 1.21\n\n" +
		"require github.com/ricochet2200/glimmer v0.0.0\n\n" +
		"replace github.com/ricochet2200/glimmer => " + filepath.ToSlash(widget) + "\n"
	writeComposeSource(t, filepath.Join(dir, "go.mod"), mod)
	return dir
}

// canonicalTempDir returns a fresh temp directory with symlinks resolved so
// Go's reported source paths match the paths the test looks up.
func canonicalTempDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		return real
	}
	return dir
}

func writeComposeSource(t *testing.T, path, src string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
}

// composeCallLastLine returns the 1-based line of the last line of path
// containing want.
func composeCallLastLine(t *testing.T, path, want string) int {
	t.Helper()
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	line := 0
	for i, text := range strings.Split(string(src), "\n") {
		if strings.Contains(text, want) {
			line = i + 1
		}
	}
	if line == 0 {
		t.Fatalf("%s: no line contains %q", path, want)
	}
	return line
}
