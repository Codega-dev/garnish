package pages

import (
	"os"
	"path/filepath"
	"sort"
	"testing"
)

func writeTreeFile(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("package x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func listedNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := readGlimmerOnly(dir)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name)
	}
	sort.Strings(names)
	return names
}

func equalNames(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestReadGlimmerOnly_ListsAncestorsOfDesignFiles: a deep .glimmer.go file
// makes every ancestor visible, an unrelated tree is hidden, and a skipped
// heavy directory is neither listed nor entered.
func TestReadGlimmerOnly_ListsAncestorsOfDesignFiles(t *testing.T) {
	root := t.TempDir()
	writeTreeFile(t, filepath.Join(root, "a", "b", "c", "deep.glimmer.go"))
	writeTreeFile(t, filepath.Join(root, "cards", "ticket.glimmer.go"))
	writeTreeFile(t, filepath.Join(root, "top.glimmer.go"))
	writeTreeFile(t, filepath.Join(root, "plain", "x", "main.go"))
	writeTreeFile(t, filepath.Join(root, "plain", "notes.txt"))
	writeTreeFile(t, filepath.Join(root, ".git", "hooks", "h.glimmer.go"))
	writeTreeFile(t, filepath.Join(root, "node_modules", "m", "n.glimmer.go"))

	want := []string{"a", "cards", "top.glimmer.go"}
	if got := listedNames(t, root); !equalNames(got, want) {
		t.Fatalf("root listing = %v, want %v", got, want)
	}
	if got := listedNames(t, filepath.Join(root, "a", "b")); !equalNames(got, []string{"c"}) {
		t.Fatalf("a/b listing = %v, want [c]", got)
	}
	if !dirHasGlimmerFile(filepath.Join(root, "a")) {
		t.Error("a holds a deep .glimmer.go but was reported empty")
	}
	if dirHasGlimmerFile(filepath.Join(root, "plain")) {
		t.Error("plain holds no design file but was reported non-empty")
	}
	// A skipped directory is not walked even when it holds a match.
	heavy := t.TempDir()
	writeTreeFile(t, filepath.Join(heavy, ".git", "hooks", "h.glimmer.go"))
	writeTreeFile(t, filepath.Join(heavy, "sub", "node_modules", "m", "n.glimmer.go"))
	if dirHasGlimmerFile(heavy) {
		t.Error("a match under .git or node_modules was found, so a skipped directory was walked")
	}
}

// TestReadGlimmerOnly_NewFileAppearsOnNextListing: nothing is cached across
// listings, so a file created after the first listing shows on the next one.
func TestReadGlimmerOnly_NewFileAppearsOnNextListing(t *testing.T) {
	root := t.TempDir()
	writeTreeFile(t, filepath.Join(root, "empty", "readme.txt"))
	if got := listedNames(t, root); len(got) != 0 {
		t.Fatalf("first listing = %v, want none", got)
	}
	writeTreeFile(t, filepath.Join(root, "empty", "deeper", "new.glimmer.go"))
	if got := listedNames(t, root); !equalNames(got, []string{"empty"}) {
		t.Fatalf("after adding a file, listing = %v, want [empty]", got)
	}
}
