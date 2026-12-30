package wikipage

import (
	"encoding/base64"
	"slices"
	"strings"
	"testing"

	"example.com/garnish/app/notify"
	"example.com/garnish/wikipage/wikifake"
	"github.com/ricochet2200/glimmer/clipboard"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/files"
)

// pasteHTML pastes what another program copied.
func pasteHTML(t *testing.T, r *rig, html string) {
	t.Helper()
	clipboard.SetClipboardAPI(clipboard.NewStubClipboard())
	t.Cleanup(func() { clipboard.SetClipboardAPI(nil) })
	_ = clipboard.SetClipboardHTML("plain", html)
	ed := r.ed()
	leaves := editors.LeavesInOrder(ed.Doc)
	last := leaves[len(leaves)-1]
	at := editors.Position{NodeID: last.NodeID(), Offset: last.RuneCount()}
	ed.Selection = editors.Range{Anchor: at, Focus: at}
	ed.OnKeyDown(&core.KeyEvent{Key: core.KeyV, Modifiers: core.PrimaryModifier()})
}

// A page copied from another site brings its pictures: the server gets those it can,
// each stays at its place, and one that it cannot get is left out and told.
func TestPastingAPageWithPictures(t *testing.T) {
	one, two, inline := pngOf(t, 1), pngOf(t, 2), pngOf(t, 3)
	r := about(t, func(s *wikifake.Server) {
		s.Sites = map[string][]byte{"https://example.com/1": one, "https://example.com/2": two}
	})
	ed := r.ed()
	pasteHTML(t, r, `<h2>Copied</h2><p>First</p><p><img src="https://example.com/1"></p><p>Then</p><p><img src="https://example.com/private"></p>`+
		`<p><img src="data:image/png;base64,`+base64.StdEncoding.EncodeToString(inline)+`"></p><p>Last <img src="https://example.com/2"></p>`)
	r.until("the pictures", func() bool {
		return !slices.ContainsFunc(ed.ImageAddresses(), func(u string) bool { return !strings.HasPrefix(u, "images/") })
	})
	if got := images(ed); len(got) != 3 {
		t.Errorf("images %q", got)
	}
	src := ed.Source()
	order := []string{"## Copied", "First", "](images/about", "Then", "](images/about", "Last", "](images/about"}
	at := 0
	for _, want := range order {
		i := strings.Index(src[at:], want)
		if i < 0 {
			t.Fatalf("no %q in its place:\n%s", want, src)
		}
		at += i + len(want)
	}
	if n := r.note("image:/about.md"); n.Kind == notify.Error && !strings.Contains(n.Text, "example.com") {
		t.Errorf("note %+v", n)
	}
	r.srv.With(func() {
		if len(r.srv.Images) < 3 {
			t.Errorf("stored %d pictures", len(r.srv.Images))
		}
	})
}

func TestPastingAPictureThatCannotBeHad(t *testing.T) {
	r := about(t, nil)
	before := r.ed().Source()
	pasteHTML(t, r, `<p>Text <b>and</b> <img src="https://example.com/private"></p>`)
	r.until("the answer", func() bool { return r.note("image:/about.md").Kind == notify.Error })
	if n := r.note("image:/about.md"); !strings.Contains(n.Text, "example.com") || !strings.Contains(n.Text, "403") {
		t.Errorf("said %q", n.Text)
	}
	if src := r.ed().Source(); src == before || strings.Contains(src, "example.com") {
		t.Errorf("source %q", src)
	}
}

// A row of the menu that is dropped into the text becomes a link to its page.
func TestDroppingARowOfTheMenu(t *testing.T) {
	r := about(t, nil)
	row := func(at string, dir bool) files.FileEntry { return files.FileEntry{Path: at, IsDir: dir} }
	pages := r.p.pages()
	if len(pages) < 2 {
		t.Fatal("no pages")
	}
	pg := pages[0]
	for _, x := range pages {
		if x.Path != "/about.md" && !isFolderPage(x.Path) {
			pg = x
		}
	}
	one := r.ed().Drop.Source([]files.FileEntry{row(pg.Path, false)})
	if want := "[" + pg.Title + "](" + r.p.wiki.LinkTo("/about.md", pg.Path) + ")"; one != want {
		t.Errorf("dropped %q, want %q", one, want)
	}
	for what, got := range map[string][2]string{
		"a picture":               {r.ed().Drop.Source([]files.FileEntry{row("/images/a b.png", false)}), "![a b](/images/a%20b.png)"},
		"a data file":             {r.ed().Drop.Source([]files.FileEntry{row("/x/data.json", false)}), "[data.json](/x/data.json)"},
		"a folder without a page": {r.ed().Drop.Source([]files.FileEntry{row("/nowhere", true)}), ""},
		"two pages":               {r.ed().Drop.Source([]files.FileEntry{row(pg.Path, false), row(pg.Path, false)}), "- " + one + "\n- " + one},
	} {
		if got[0] != got[1] {
			t.Errorf("%s: %q, want %q", what, got[0], got[1])
		}
	}
}

// The comment key shows the comments and has the person write one.
func TestTheCommentKey(t *testing.T) {
	r := about(t, nil)
	r.ed().OnKeyDown(&core.KeyEvent{Key: core.KeyM, Modifiers: core.PrimaryModifier() | core.ModAlt})
	r.frame()
	if f := dispatch.Focused(); f == nil || !strings.HasSuffix(f.ID(), ".composer-text") {
		t.Errorf("the cursor is in %v, want where a comment is written", f)
	}
}
