package cards

import (
	"testing"

	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/files"
)

func TestFileBrowser_BuildLocatesChildren(t *testing.T) {
	fb := newFileBrowser()
	if fb.explorer == nil {
		t.Fatal("NewFileBrowser should locate the FileExplorer built by Build()")
	}
	if fb.tabs == nil {
		t.Fatal("NewFileBrowser should locate the TabView built by Build()")
	}
}

func TestFileBrowser_OpenFileAddsTabAndDedups(t *testing.T) {
	fb := newFileBrowser()
	m := files.NewMemFS()
	m.Seed(map[string]string{"/a.txt": "hello"})
	fb.SetFS(m)

	fb.openFile(files.FileEntry{Path: "/a.txt", Name: "a.txt"}, "")
	if len(fb.tabPaths) != 1 || fb.tabPaths[0] != "/a.txt" {
		t.Fatalf("open should add one tab for /a.txt; tabPaths = %v", fb.tabPaths)
	}
	// Re-opening the same file focuses the existing tab, not a duplicate.
	fb.openFile(files.FileEntry{Path: "/a.txt", Name: "a.txt"}, "")
	if len(fb.tabPaths) != 1 {
		t.Fatalf("re-open should not duplicate the tab; tabPaths = %v", fb.tabPaths)
	}
	// Directories never open as editors.
	fb.openFile(files.FileEntry{Path: "/sub", Name: "sub", IsDir: true}, "")
	if len(fb.tabPaths) != 1 {
		t.Fatalf("opening a dir should be a no-op; tabPaths = %v", fb.tabPaths)
	}
}

func TestFileBrowser_SaveWritesThroughFS(t *testing.T) {
	fb := newFileBrowser()
	m := files.NewMemFS()
	m.Seed(map[string]string{"/a.txt": "hello"})
	fb.SetFS(m)
	fb.openFile(files.FileEntry{Path: "/a.txt", Name: "a.txt"}, "")

	ed, ok := firstDescendant[*editors.Editor](fb.tabs)
	if !ok {
		t.Fatal("opened file should produce an Editor tab")
	}
	if ed.Path != "/a.txt" {
		t.Fatalf("editor Path = %q, want /a.txt", ed.Path)
	}
	// The editor's wired OnSave must persist through the FS.
	ed.OnSave(ed.Path, "rewritten")
	var got string
	m.ReadFile("/a.txt", "", func(b []byte, err error) {
		if err != nil {
			t.Fatalf("ReadFile after save: %v", err)
		}
		got = string(b)
	})
	if got != "rewritten" {
		t.Fatalf("FS content after save = %q, want %q", got, "rewritten")
	}
}

// A save keeps the end of the file as it was.
func TestFileBrowser_SaveKeepsTheEndOfTheFile(t *testing.T) {
	fb := newFileBrowser()
	m := files.NewMemFS()
	m.Seed(map[string]string{"/a.md": "text\n", "/b.md": "text", "/c.txt": "text\n"})
	fb.SetFS(m)
	for i, path := range []string{"/a.md", "/b.md", "/c.txt"} {
		fb.openFile(files.FileEntry{Path: path, Name: path[1:]}, "")
		ed := fb.tabs.Stack().PageAt(i).(*editors.Editor)
		ed.InsertText(editors.FirstPosition(ed.Doc), "new ")
		ed.OnSave(path, ed.Source())
		want := map[string]string{"/a.md": "new text\n", "/b.md": "new text", "/c.txt": "new text\n"}[path]
		m.ReadFile(path, "", func(data []byte, err error) {
			if err != nil || string(data) != want || ed.IsDirty() {
				t.Errorf("%s: saved %q (%v), want %q; unsaved %v", path, data, err, want, ed.IsDirty())
			}
		})
	}
}
