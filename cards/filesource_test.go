package cards

import (
	"testing"

	"example.com/garnish/app/omnifs"
	"github.com/ricochet2200/glimmer/files"
)

func contains(ss []string, want string) bool {
	for _, s := range ss {
		if s == want {
			return true
		}
	}
	return false
}

func explorerHasLabel(fe *files.FileExplorer, label string) bool {
	for _, n := range fe.VisibleNodes() {
		if n.Label == label {
			return true
		}
	}
	return false
}

func TestFileSources_BuiltInsRegistered(t *testing.T) {
	names := FileSourceNames()
	for _, want := range []string{SourceOmniFiles, SourceGit, SourceLocal, SourceDemo} {
		if !contains(names, want) {
			t.Errorf("FileSourceNames missing %q; got %v", want, names)
		}
	}
}

func TestNewFileSource_DemoAndUnknown(t *testing.T) {
	fs, root, ok := NewFileSource(SourceDemo)
	if !ok || fs == nil || root != "/" {
		t.Fatalf("NewFileSource(Demo) = (%v, %q, %v), want non-nil / \"/\" / true", fs, root, ok)
	}
	if _, _, ok := NewFileSource("nope"); ok {
		t.Fatal("NewFileSource(unknown) should report ok=false")
	}
}

func TestFileBrowser_SetSourceSwapsBackend(t *testing.T) {
	fb := newFileBrowser()
	fb.SetSource(SourceDemo)
	if fb.CurrentSource() != SourceDemo {
		t.Fatalf("CurrentSource = %q, want %q", fb.CurrentSource(), SourceDemo)
	}
	// The demo MemFS is synchronous, so its root listing is loaded already.
	if !explorerHasLabel(fb.explorer, "README.md") {
		t.Fatal("after SetSource(Demo) the explorer should show the demo project")
	}
}

func TestFileBrowser_SetRefDrivesGitWorktree(t *testing.T) {
	fb := newFileBrowser()
	g := omnifs.NewGitPluginFS("http://127.0.0.1:1/query", "tok")
	fb.SetFS(g)
	fb.SetRef("draft-2")
	if g.Worktree() != "draft-2" {
		t.Fatalf("git worktree = %q, want draft-2", g.Worktree())
	}
	if fb.explorer.Ref() != "draft-2" {
		t.Fatalf("explorer ref = %q, want draft-2", fb.explorer.Ref())
	}
}

func TestFileBrowser_RefsNonVersionedReturnsDefault(t *testing.T) {
	fb := newFileBrowser()
	fb.SetFS(files.NewMemFS())
	var refs []files.Ref
	fb.Refs(func(r []files.Ref, _ error) { refs = r })
	if len(refs) != 1 || refs[0] != "" {
		t.Fatalf("Refs(non-versioned) = %v, want [\"\"]", refs)
	}
}
