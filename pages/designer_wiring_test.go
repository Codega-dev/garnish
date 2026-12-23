package pages

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"example.com/garnish/app/notify"
	"example.com/garnish/app/projectwidgets"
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

// TestNotifySkippedProjectWidgets: one Note per load names every skipped file
// with the first line of its error; a clean load posts nothing.
func TestNotifySkippedProjectWidgets(t *testing.T) {
	var got []notify.Note
	sink := notify.Func(func(n notify.Note) { got = append(got, n) })

	notifySkippedProjectWidgets(sink, nil)
	if len(got) != 0 {
		t.Fatalf("clean load posted %+v", got)
	}
	notifySkippedProjectWidgets(sink, []projectwidgets.LoadError{
		{Path: "/p/widgets/Bad.glimmer.go", Err: errors.New("line one\nline two")},
		{Path: "/p/cards/x/Worse.glimmer.go", Err: errors.New("boom")},
	})
	if len(got) != 1 || got[0].Kind != notify.Error {
		t.Fatalf("want one Error note, got %+v", got)
	}
	for _, want := range []string{"/p/widgets/Bad.glimmer.go: line one", "/p/cards/x/Worse.glimmer.go: boom"} {
		if !strings.Contains(got[0].Text, want) {
			t.Errorf("note %q lacks %q", got[0].Text, want)
		}
	}
	if strings.Contains(got[0].Text, "line two") {
		t.Errorf("note %q carries more than the first error line", got[0].Text)
	}
}

// TestDesignerHoldsNotesUntilSubscribed: Wire raises the load report before
// the shell subscribes, so the first SubscribeNotified listener must receive
// it, once, and later notes go straight through.
func TestDesignerHoldsNotesUntilSubscribed(t *testing.T) {
	d := &Designer{}
	notifySkippedProjectWidgets(notify.Func(d.emitNote), []projectwidgets.LoadError{
		{Path: "/p/widgets/Bad.glimmer.go", Err: errors.New("boom")},
	})
	var got []notify.Note
	d.SubscribeNotified(func(n notify.Note) { got = append(got, n) })
	if len(got) != 1 || !strings.Contains(got[0].Text, "/p/widgets/Bad.glimmer.go: boom") {
		t.Fatalf("subscriber got %+v, want the held load report", got)
	}
	var second int
	d.SubscribeNotified(func(notify.Note) { second++ })
	if second != 0 {
		t.Fatalf("held note replayed to a second listener")
	}
	d.emitNote(notify.Note{Topic: "x"})
	if len(got) != 2 {
		t.Fatalf("live note not delivered: %+v", got)
	}
}
