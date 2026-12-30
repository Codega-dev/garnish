package wikipage

import (
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"example.com/garnish/wikipage/wikifake"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// choose clicks the language in the menu of the language button.
func (r *rig) choose(name string) {
	r.Helper()
	r.until("the languages", func() bool { return r.visible("wiki-language") })
	r.press("wiki-language")
	r.pickLanguage(name)
}

// pickLanguage clicks a row of the menu of languages, which is open or about to be.
func (r *rig) pickLanguage(name string) {
	r.Helper()
	m := r.p.bar.langs
	r.until("the menu", m.IsOpen)
	m.DrawOverlay(canvas.NewCPUSurface(r.w, r.h)) // it finds its place as it is drawn
	for i, it := range r.p.languageItems() {
		if it.Label == name {
			b := m.RowBounds(i)
			if b.X < 0 || b.X+b.W > r.w {
				r.Fatalf("the menu is out of the window: %+v", b)
			}
			r.clickAt(b.X+b.W/2, b.Y+b.H/2)
			return
		}
	}
	r.Fatalf("no language %q", name)
}

// listed are the rows of the page list, folders with a "/".
func (r *rig) listed() string {
	var out []string
	fe := r.p.docs.Explorer()
	for _, n := range fe.VisibleNodes() {
		if e, ok := fe.EntryForNode(n); ok {
			label := n.Label
			if e.IsDir {
				label += "/"
			}
			out = append(out, label)
		}
	}
	return strings.Join(out, " ")
}

func TestOneLanguageShowsNoSwitch(t *testing.T) {
	r := open(t, setup{})
	r.showing("/_index.md")
	r.until("the pages", func() bool { return r.p.pages() != nil })
	if r.visible("wiki-language") || len(r.srv.Requests("languages")) > 0 {
		t.Error("a wiki with one language has a language switch, or asks about languages")
	}
}

// The page in front follows the person to the language they choose, the list is that
// language's, and both are what they find the next time.
func TestSwitchingTheLanguage(t *testing.T) {
	r := open(t, setup{pages: harbour(), srv: bilingual})
	r.showing("/en/_index.md")
	r.until("the English list", func() bool { return strings.HasSuffix(r.listed(), "Ropes Tides") })
	r.page("/en/tides.md")
	r.choose("Deutsch")
	r.showing("/de/tides-de.md")
	r.until("the German list", func() bool { return strings.HasSuffix(r.listed(), "Gezeiten boats/") })
	if n := r.notice(); n != "" {
		t.Errorf("a translated page says %q", n)
	}
	if got := r.widget("wiki-language").(*inputs.Button).Label.Text; got != "Deutsch" {
		t.Errorf("the button says %q", got)
	}

	// The next visit, on this computer.
	next := &rig{T: t, srv: r.srv, w: 1280, h: 820}
	next.start(setup{})
	next.showing("/de/_index.md")
}

// What the browser prefers counts until the person chooses.
func TestTheBrowsersLanguage(t *testing.T) {
	was := systemLanguages
	systemLanguages = func() string { return "fr,de" }
	t.Cleanup(func() { systemLanguages = was })
	r := open(t, setup{pages: harbour(), srv: bilingual})
	r.showing("/de/_index.md")
}

// A page nobody translated is shown in the default language, and the page says so. It
// offers the way there when the page is in the language chosen.
func TestAPageThatIsNotTranslated(t *testing.T) {
	r := open(t, setup{pages: harbour(), srv: bilingual})
	r.page("/en/ropes.md")
	r.choose("Deutsch")
	r.until("the notice", func() bool { return strings.Contains(r.notice(), "not translated") })
	contains(t, "the notice", r.notice(), "Deutsch", "English")
	if r.p.active != "/en/ropes.md" || r.p.PageTitle("/en/ropes.md") != "Ropes" {
		t.Errorf("%s is in front, called %q", r.p.active, r.p.PageTitle("/en/ropes.md"))
	}
	r.p.openPath("/en/tides.md", "")
	r.until("the offer", func() bool { return strings.Contains(r.notice(), "reading this page in English") })
	r.action("Open it in Deutsch")
	r.showing("/de/tides-de.md")
	r.until("no notice", func() bool { return r.notice() == "" })

	// Only in German: English readers stay on it.
	r.page("/de/boats/dory.md")
	r.choose("English")
	r.until("the notice", func() bool { return strings.Contains(r.notice(), "not translated") })
	if r.p.active != "/de/boats/dory.md" {
		t.Errorf("%s is in front", r.p.active)
	}
}

// A language without a front page shows the default one's.
func TestALanguageWithoutAFrontPage(t *testing.T) {
	pages := harbour()
	delete(pages, "de/_index.md")
	r := open(t, setup{pages: pages, srv: bilingual})
	r.showing("/en/_index.md")
	r.choose("Deutsch")
	r.until("the notice", func() bool { return strings.Contains(r.notice(), "not translated") })
	r.p.OpenHref("/")
	r.showing("/en/_index.md")
}

func TestAnOlderTranslationSaysSo(t *testing.T) {
	r := open(t, setup{pages: harbour(), srv: func(s *wikifake.Server) { bilingual(s); s.Older = []string{"de/tides-de.md"} }})
	r.page("/en/tides.md")
	r.until("the languages", func() bool { l := r.p.langs["/en/tides.md"]; return l != nil && l.in })
	if it := r.p.languageItems()[1]; it.Detail != "Older than the English page" {
		t.Errorf("the menu says %q", it.Detail)
	}
	if s := r.text("wiki-status"); strings.Contains(s, "older") {
		t.Errorf("the source says %q", s)
	}
	r.choose("Deutsch")
	r.until("the status", func() bool { return strings.Contains(r.text("wiki-status"), "older than the English page") })
}

// In a draft the switch keeps the draft and its unsaved text, and what is made at the
// top goes into the language's folder.
func TestTheLanguageInADraft(t *testing.T) {
	r := open(t, setup{pages: harbour(), srv: bilingual})
	r.draft("d1")
	r.page("/en/tides.md")
	r.until("a page to edit", func() bool { return r.ed().Editable() })
	r.typeText("x")
	r.choose("Deutsch")
	r.showing("/de/tides-de.md")
	if ed := r.p.docs.EditorAt("/en/tides.md"); r.p.ref != "d1" || ed == nil || !ed.IsDirty() {
		t.Error("the switch lost the draft or its text")
	}
	r.p.openNew("/", "", false)
	contains(t, "the dialog", r.text("wiki-new-where"), "top level")
	r.widget("wiki-new-title").(*inputs.TextInput).SetText("Anker")
	r.press("wiki-new-ok")
	r.showing("/de/anker.md")
	r.until("its row", func() bool { return strings.Contains(r.listed(), "Anker") })

	r.p.moveEntries(r.rowsOf("Dory"), "/")
	r.until("the move", func() bool { return r.has("d1", "de/dory.md") })
}

// A link is offered without its language where it leads there without, so that a
// translation can keep it.
func TestLinksAreOfferedWithoutTheLanguage(t *testing.T) {
	r := open(t, setup{pages: harbour(), srv: bilingual})
	r.showing("/en/_index.md")
	offered := func(from string) []string {
		var out []string
		for _, s := range (linker{r.p, from}).SuggestLinks("", -1) {
			out = append(out, s.Target)
		}
		return out
	}
	if got := offered("/en/ropes.md"); !slices.Equal(got, []string{"/", "/ropes/", "/tides/"}) {
		t.Errorf("offered %v", got)
	}
	r.choose("Deutsch")
	r.until("the German pages", func() bool { return slices.Contains(offered("/de/_index.md"), "/boats/dory/") })
	if got := offered("/en/ropes.md"); !slices.Contains(got, "/de/boats/dory/") {
		t.Errorf("a link to another language is offered as %v", got)
	}
	// The English list does not stand in for the German page of the same link.
	r.choose("English")
	r.until("the English pages", func() bool { return slices.Contains(offered("/en/ropes.md"), "/ropes/") })
	r.p.followLink("/de/_index.md", core.ClassifyLink("/en/tides/"))
	r.showing("/en/tides.md")
	r.p.followLink("/de/_index.md", core.ClassifyLink("/tides/"))
	r.showing("/de/tides-de.md")
}

// Who opens a page before the one in front is there in the new language gets the page they opened.
func TestAPageRightAfterTheLanguage(t *testing.T) {
	free, opening := make(chan struct{}), make(chan struct{})
	var held atomic.Bool
	r := open(t, setup{pages: harbour(), srv: func(s *wikifake.Server) {
		bilingual(s)
		s.Hold = func(op string, _ map[string]any) {
			switch {
			case op == "languages" && held.Load():
				<-free
			case op == "page" && held.Load():
				<-opening
			}
		}
	}})
	r.page("/en/_index.md")
	r.quiet(100 * time.Millisecond)
	held.Store(true)
	r.p.switchLanguage("de")
	r.p.openPath("/en/tides.md", "")
	close(free)
	r.quiet(100 * time.Millisecond)
	close(opening)
	r.showing("/en/tides.md")
	r.quiet(100 * time.Millisecond)
	if r.p.active != "/en/tides.md" {
		t.Errorf("shows %s", r.p.active)
	}
}

// Who changes the language twice gets the page in the second, though the first is answered too.
func TestAnotherLanguageRightAfter(t *testing.T) {
	free := []chan struct{}{make(chan struct{}), make(chan struct{})}
	var held atomic.Bool
	var asked atomic.Int32
	pages := harbour()
	pages["fr/tides-fr.md"] = doc("Marées", "Deux fois par jour.")
	r := open(t, setup{pages: pages, srv: func(s *wikifake.Server) {
		s.Languages = []string{"en", "de", "fr"}
		s.Hold = func(op string, _ map[string]any) {
			if op == "languages" && held.Load() {
				if n := int(asked.Add(1)); n <= len(free) {
					<-free[n-1]
				}
			}
		}
	}})
	r.page("/en/tides.md")
	r.quiet(100 * time.Millisecond)
	held.Store(true)
	r.p.switchLanguage("de")
	r.until("the first question", func() bool { return asked.Load() == 1 })
	r.p.switchLanguage("fr")
	r.until("the second question", func() bool { return asked.Load() == 2 })
	close(free[0])
	r.quiet(100 * time.Millisecond)
	close(free[1])
	r.showing("/fr/tides-fr.md")
}

// On a phone the switch is a picture in the bar, and works the same.
func TestTheLanguageOnAPhone(t *testing.T) {
	r := open(t, setup{pages: harbour(), srv: bilingual})
	r.w, r.h = 390, 844
	r.page("/en/tides.md")
	r.until("the narrow bar", func() bool { return r.visible("wiki-show-pages") && r.visible("wiki-language") })
	for _, id := range []string{"wiki-show-pages", "wiki-draft-pick", "wiki-language", "wiki-edit", "wiki-more"} {
		if b := r.widget(id).Bounds(); b.X < 0 || b.X+b.W > r.w || b.W < 24 {
			t.Errorf("%s is at %+v", id, b)
		}
	}
	r.choose("Deutsch")
	r.showing("/de/tides-de.md")

	// Beside Publish there is no room: it is in the menu.
	r.draft("d1")
	r.until("the draft's bar", func() bool { return r.visible("wiki-publish") && !r.visible("wiki-language") })
	r.press("wiki-more")
	for i, it := range r.p.menuItems() {
		if it.Label == "Language: Deutsch…" {
			b := r.p.bar.menu.RowBounds(i)
			r.clickAt(b.X+b.W/2, b.Y+b.H/2)
		}
	}
	r.pickLanguage("English")
	r.showing("/en/tides.md")
}

// A role from before wiki.languages: the switch still leads somewhere.
func TestTheSwitchWithoutTheLanguagesOfAPage(t *testing.T) {
	r := open(t, setup{pages: harbour(), srv: func(s *wikifake.Server) {
		bilingual(s)
		s.Answer = func(op string, _ map[string]any) (int, any, bool) {
			return 403, "not authorized to invoke wiki.languages", op == "languages"
		}
	}})
	r.page("/en/tides.md")
	r.choose("Deutsch")
	r.showing("/de/_index.md")
}
