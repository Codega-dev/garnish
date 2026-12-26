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
// on the next call.
func TestHandComposeNonWidget_reresolvesChangedTree(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	garnishRoot := filepath.Dir(cwd) // .../garnish/conformance -> .../garnish
	glimmerRoot := os.Getenv("GLIMMER_SRC")
	if glimmerRoot == "" {
		glimmerRoot = filepath.Join(garnishRoot, "..", "glimmer")
	}
	calls := map[string]bool{"Add": true}

	tree1 := writeComposeModule(t, garnishRoot, glimmerRoot)
	file1 := filepath.Join(tree1, "images.go")
	writeComposeSource(t, file1, composeTreeSource)
	line1 := composeCallLine(t, file1, "time.Now().Add(linkLife)")
	if nw := handComposeNonWidget([]string{tree1}, calls); !nw[file1][line1] {
		t.Fatalf("first tree: time.Time.Add at %s:%d not recorded non-widget", file1, line1)
	}

	tree2 := writeComposeModule(t, garnishRoot, glimmerRoot)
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

// writeComposeModule builds a temp Go module that replaces glimmer and
// garnish with the absolute checkouts and reuses garnish's go.sum. It
// writes only under t.TempDir().
func writeComposeModule(t *testing.T, garnishRoot, glimmerRoot string) string {
	t.Helper()
	dir := t.TempDir()
	raw, err := os.ReadFile(filepath.Join(garnishRoot, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, line := range strings.Split(string(raw), "\n") {
		switch {
		case strings.HasPrefix(line, "module "):
			b.WriteString("module example.com/handcomposefixture\n")
		case strings.Contains(line, "=> ../"):
			idx := strings.Index(line, "=>")
			target := strings.TrimSpace(line[idx+2:])
			abs := filepath.Join(garnishRoot, filepath.FromSlash(target))
			if target == "../glimmer" {
				abs = glimmerRoot
			}
			b.WriteString(line[:idx])
			b.WriteString("=> ")
			b.WriteString(filepath.ToSlash(abs))
			b.WriteByte('\n')
		default:
			b.WriteString(line)
			b.WriteByte('\n')
		}
	}
	b.WriteString("\nrequire example.com/garnish v0.0.0\n")
	b.WriteString("replace example.com/garnish => " + filepath.ToSlash(garnishRoot) + "\n")
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	sum, err := os.ReadFile(filepath.Join(garnishRoot, "go.sum"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.sum"), sum, 0o644); err != nil {
		t.Fatal(err)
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
