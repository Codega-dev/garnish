package imagestore

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestLocal_StoresBesideDocAndReturnsRelativePath: for a saved doc, the
// image lands in "<doc>.assets/" beside it and the returned reference is a
// doc-relative, forward-slashed path that the filesystem loader resolves.
func TestLocal_StoresBesideDocAndReturnsRelativePath(t *testing.T) {
	dir := t.TempDir()
	docPath := filepath.Join(dir, "notes.md")
	store := Local(func() string { return docPath })

	rel, err := store([]byte("PNGDATA"), "png")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(rel, "notes.md.assets/") || !strings.HasSuffix(rel, ".png") {
		t.Fatalf("relative ref = %q, want notes.md.assets/<name>.png", rel)
	}
	if strings.Contains(rel, "\\") {
		t.Errorf("ref should be forward-slashed for markdown, got %q", rel)
	}
	// The file resolves against the doc's directory and holds the bytes.
	got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("stored file not found: %v", err)
	}
	if string(got) != "PNGDATA" {
		t.Errorf("stored bytes = %q", got)
	}
}

// TestLocal_UntitledUsesTempAbsolutePath: an unsaved buffer (no doc path)
// stores in a temp dir and returns an absolute path the loader can still
// resolve.
func TestLocal_UntitledUsesTempAbsolutePath(t *testing.T) {
	store := Local(func() string { return "" })
	ref, err := store([]byte("X"), "")
	if err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(filepath.FromSlash(ref)) {
		t.Fatalf("untitled ref should be absolute, got %q", ref)
	}
	if !strings.HasSuffix(ref, ".png") { // empty ext defaults to png
		t.Errorf("empty ext should default to .png, got %q", ref)
	}
	if _, err := os.Stat(filepath.FromSlash(ref)); err != nil {
		t.Fatalf("temp file not written: %v", err)
	}
}
