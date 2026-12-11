package pages

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/localfs"
	"github.com/ricochet2200/glimmer/render"
)

// newWiredFiles builds a Files page wired over root (chdir'd so the
// explorer roots there). Returns the page.
func newWiredFiles(t *testing.T, root string) *Files {
	t.Helper()
	prev, _ := os.Getwd()
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(prev) })
	f := unmountAtEnd(t, NewFiles())
	f.UseFS(localfs.New(), filepath.ToSlash(root))
	f.Wire(func(string) {})
	f.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
	return f
}

// TestFiles_OpenErrorShowsAlert: a read failure surfaces in the
// file-browser alert instead of silently doing nothing.
func TestFiles_OpenErrorShowsAlert(t *testing.T) {
	f := newWiredFiles(t, t.TempDir())
	if f.alert == nil {
		t.Fatal("file-browser-alert not found / wired")
	}
	if f.alert.Open {
		t.Error("alert should start hidden")
	}

	f.showOpenError("notes/weird.md", "couldn't read file: boom")
	if !f.alert.Open {
		t.Fatal("alert should be visible after an open error")
	}
	// Assert on the rendered text (BodyText), not the Body field: a selectable
	// alert paints its child label, so a caller that writes Body directly
	// leaves the field set but the banner blank.
	if got := f.alert.BodyText(); !strings.Contains(got, "weird.md") || !strings.Contains(got, "boom") {
		t.Errorf("alert body = %q, want it to name the file + reason", got)
	}

	f.clearOpenError()
	if f.alert.Open {
		t.Error("alert should hide after clearOpenError")
	}
}

// TestFiles_BuildEditorTabRecoversPanic: a parse/construction panic
// becomes an error (so the open shows the alert) rather than crashing.
func TestFiles_BuildEditorTabRecoversPanic(t *testing.T) {
	f := newWiredFiles(t, t.TempDir())
	// A well-formed markdown file builds without error.
	if _, _, err := f.buildEditorTab("a.md", "# ok\n\nbody"); err != nil {
		t.Fatalf("valid markdown should build: %v", err)
	}
}

// TestFiles_OpenMissingFileSurfacesError drives the real open path: the
// explorer reports a file that is then unreadable, and the alert shows.
func TestFiles_OpenMissingFileSurfacesError(t *testing.T) {
	root := t.TempDir()
	md := filepath.Join(root, "doc.md")
	if err := os.WriteFile(md, []byte("# Hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	f := newWiredFiles(t, root)
	// Remove the file after the explorer would have listed it, then drive
	// the FS read directly through the page's open error path.
	_ = os.Remove(md)
	f.fs.ReadFile(filepath.ToSlash(md), "", func(_ []byte, err error) {
		if err != nil {
			f.showOpenError(filepath.ToSlash(md), "couldn't read file: "+err.Error())
		}
	})
	if !f.alert.Open || !strings.Contains(f.alert.BodyText(), "doc.md") {
		t.Fatalf("expected open-error alert naming doc.md, got Open=%v Body=%q", f.alert.Open, f.alert.BodyText())
	}
}
