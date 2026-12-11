package localfs

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/files"
)

// satisfies the interface the FileExplorer binds to.
var _ files.FS = (*LocalFS)(nil)

func slashDir(t *testing.T) string {
	t.Helper()
	return filepath.ToSlash(t.TempDir())
}

func TestLocalFS_WriteReadRoundTrip(t *testing.T) {
	fs := New()
	dir := slashDir(t)
	p := dir + "/notes.md"

	var changed files.FSChange
	fs.Changes().Subscribe(func(c files.FSChange) { changed = c })

	var werr error
	fs.WriteFile(p, []byte("hello"), func(e error) { werr = e })
	if werr != nil {
		t.Fatal(werr)
	}
	if changed.Kind != files.FSChangeWrite || changed.Path != p {
		t.Errorf("Changes after write = %+v, want write %q", changed, p)
	}

	var got []byte
	fs.ReadFile(p, "", func(b []byte, e error) { got, werr = b, e })
	if werr != nil || string(got) != "hello" {
		t.Fatalf("ReadFile = %q, %v", got, werr)
	}
}

func TestLocalFS_ReadDirSlashPathsDirsFirst(t *testing.T) {
	fs := New()
	dir := slashDir(t)
	fs.WriteFile(dir+"/b.txt", nil, func(error) {})
	fs.Mkdir(dir+"/sub", func(error) {})

	var ents []files.FileEntry
	fs.ReadDir(dir, "", func(e []files.FileEntry, err error) {
		if err != nil {
			t.Fatal(err)
		}
		ents = e
	})
	if len(ents) != 2 {
		t.Fatalf("want 2 entries, got %d", len(ents))
	}
	// Dirs first.
	if !ents[0].IsDir || ents[0].Name != "sub" {
		t.Errorf("first entry should be the dir 'sub', got %+v", ents[0])
	}
	// Paths are forward-slashed (the explorer's FS-mode path helpers
	// require this; os accepts it on Windows).
	for _, e := range ents {
		if strings.Contains(e.Path, "\\") {
			t.Errorf("entry path not slash-normalised: %q", e.Path)
		}
		if !strings.HasPrefix(e.Path, dir+"/") {
			t.Errorf("entry path %q not under dir %q", e.Path, dir)
		}
	}
}

func TestLocalFS_RenameAndRemove(t *testing.T) {
	fs := New()
	dir := slashDir(t)
	fs.WriteFile(dir+"/a.txt", []byte("x"), func(error) {})

	var err error
	fs.Rename(dir+"/a.txt", dir+"/b.txt", func(e error) { err = e })
	if err != nil {
		t.Fatal(err)
	}
	fs.ReadFile(dir+"/b.txt", "", func(b []byte, e error) { err = e })
	if err != nil {
		t.Fatalf("renamed file not readable: %v", err)
	}

	fs.Remove(dir+"/b.txt", func(e error) { err = e })
	if err != nil {
		t.Fatal(err)
	}
	fs.ReadFile(dir+"/b.txt", "", func(b []byte, e error) { err = e })
	if err == nil {
		t.Errorf("removed file should not be readable")
	}
}
