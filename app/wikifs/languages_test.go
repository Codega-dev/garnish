package wikifs

import (
	"slices"
	"testing"
	"time"

	"example.com/garnish/internal/testwait"
	"github.com/ricochet2200/glimmer/files"
)

// speak makes f a wiki in English and German with a folder outside both.
func speak(f *fake) {
	leaf := func(slug, title string) map[string]any { return map[string]any{"slug": slug, "title": title} }
	folder := func(at string, kids ...any) map[string]any {
		return map[string]any{"slug": "", "title": at, "folder": at, "children": kids}
	}
	langs := []any{map[string]any{"code": "en", "name": "English", "folder": "en"}, map[string]any{"code": "de", "name": "Deutsch", "folder": "de"}}
	f.answer = func(op string, req map[string]any) (int, any, bool) {
		if op != "tree" {
			return 0, nil, false
		}
		root := map[string]any{"slug": "en/_index", "title": "Harbour", "page": "en/_index.md"}
		nodes := []any{leaf("en/tides", "Tides"), folder("notes", leaf("notes/crane", "Crane"))}
		lang := "en"
		if req["files"] == true {
			nodes = []any{folder("notes", leaf("notes/crane", "Crane"), leaf("notes/kran-de", "Kran")), folder("en", leaf("en/tides", "Tides"))}
		} else if req["lang"] == "de" {
			nodes, lang = []any{leaf("de/tides-de", "Gezeiten"), folder("de/boats", leaf("de/boats/dory", "Dory")), folder("notes", leaf("notes/kran-de", "Kran"))}, "de"
		}
		return 200, map[string]any{"nodes": nodes, "root": root, "lang": lang, "languages": langs}, true
	}
}

func TestTheTreeOfALanguage(t *testing.T) {
	f := newFake(t, nil)
	speak(f)
	w := New(f.url, "tok")
	rows := func(dir string) (out []string) {
		t.Helper()
		in := false
		w.At("d1").ReadDir(dir, "", func(es []files.FileEntry, err error) {
			for _, e := range es {
				out = append(out, e.Path)
			}
			if in = true; err != nil {
				t.Errorf("%s: %v", dir, err)
			}
		})
		testwait.UntilDo(t, 5*time.Second, "the rows", w.Poll, func() bool { return in })
		return out
	}
	want := func(dir string, paths ...string) {
		t.Helper()
		if got := rows(dir); !slices.Equal(got, paths) {
			t.Errorf("%s has %q, not %q", dir, got, paths)
		}
	}
	if w.HomeFolder() != "/" {
		t.Error("a home folder before anything is known")
	}
	want("/", "/en/tides.md", "/notes")
	want("/en", "/en/tides.md", "/notes")
	w.SetLanguage("de")
	want("/", "/de/tides-de.md", "/de/boats", "/notes")
	want("/de/boats", "/de/boats/dory.md")
	langs, now := w.Languages()
	if len(langs) != 2 || langs[1].Name != "Deutsch" || now != "de" || w.HomeFolder() != "/de" {
		t.Errorf("languages %v, now %q, home %q", langs, now, w.HomeFolder())
	}
	if home, ok := w.FolderPageAt("/", "d1"); !ok || home != "/en/_index.md" {
		t.Errorf("the front page is %q", home)
	}

	// What a delete or a move covers is not only what this language lists.
	w.SetLanguage("en")
	var under []string
	w.PagesUnder("d1", "/notes", func(list []string, err error) { under = list })
	testwait.UntilDo(t, 5*time.Second, "the pages", w.Poll, func() bool { return under != nil })
	if !slices.Equal(under, []string{"/notes/crane.md", "/notes/kran-de.md"}) {
		t.Errorf("under the folder are %q", under)
	}
}

func TestLinkTo(t *testing.T) {
	f := newFake(t, nil)
	speak(f)
	w := New(f.url, "tok")
	in := false
	w.LoadPages("", func([]Page, error) { in = true })
	testwait.UntilDo(t, 5*time.Second, "the pages", w.Poll, func() bool { return in })
	for _, c := range []struct{ from, to, want string }{
		{"/en/ropes.md", "/en/tides.md", "/tides/"},
		{"/de/ropes.md", "/en/tides.md", "/tides/"}, // the default language's needs none
		{"/de/ropes.md", "/de/tides-de.md", "/tides/"},
		{"/de/ropes.md", "/de/boats/_index-de.md", "/boats/"},
		{"/en/ropes.md", "/de/tides-de.md", "/de/tides-de/"},
		{"/en/ropes.md", "/en/_index.md", "/"},
		{"/de/ropes.md", "/notes/crane.md", "/notes/crane/"},
	} {
		if got := w.LinkTo(c.from, c.to); got != c.want {
			t.Errorf("from %s to %s: %q, not %q", c.from, c.to, got, c.want)
		}
	}
	if w.SureLink("/de/ropes.md", "/notes/crane.md") || !w.SureLink("/notes/crane.md", "/en/tides.md") || !w.SureLink("/de/ropes.md", "/de/x.md") {
		t.Error("a link is looked for in the language of its page first")
	}
}
