package wikipage

import (
	"strings"
	"testing"
	"time"

	"example.com/garnish/app/servedpage"
	"example.com/garnish/wikipage/wikifake"
	"github.com/ricochet2200/glimmer/files"
)

func init() { jobPause = 20 * time.Millisecond }

// threeLanguages is a wiki in three languages: German lacks a page and has an old one, French
// has one page.
func threeLanguages(s *wikifake.Server) {
	s.Languages, s.Model = []string{"en", "de", "fr"}, true
	s.Older = []string{"de/tides.md"}
	for _, branch := range s.Pages {
		clear(branch)
		for p, src := range map[string]string{
			"en/_index.md": doc("Harbour", "Welcome."), "de/_index.md": doc("Hafen", "Willkommen."), "fr/_index.md": doc("Port", "Bienvenue."),
			"en/tides.md": doc("Tides", "High water."), "de/tides.md": doc("Gezeiten", "Hochwasser."), "fr/tides.md": doc("Marées", "Pleine mer."),
			"en/deck/ropes.md": doc("Ropes", "Coil them."), "en/deck/paint.md": doc("Paint", "Two coats."), "de/deck/paint.md": doc("Farbe", "Zwei Schichten."),
			"en/crew/watch.md": doc("The watch", "At night."), "de/crew/watch.md": doc("Die Wache", "Nachts."), "fr/crew/watch.md": doc("Le quart", "La nuit."),
			"de/glossary_de.md": doc("Guidance", "Be formal."),
		} {
			branch[p] = src
		}
	}
}

func (r *rig) languages(ref files.Ref) {
	r.Helper()
	r.until("the languages to be known", r.p.HasLanguages)
	r.p.openLanguages(ref)
	r.until("the translations", r.languagesIn)
	r.frame()
}

// languagesIn reports whether the plugin's page shows, or that it is missing.
func (r *rig) languagesIn() bool { return r.p.LanguagesShown() && r.visible("wiki-languages-served") }

// The page has the wiki translate, which follows the job in the bar above the pages, also
// when the page is closed.
func TestLanguages_TranslatesAndFollowsIt(t *testing.T) {
	r := open(t, setup{srv: func(s *wikifake.Server) {
		threeLanguages(s)
		s.StuckJobs = true
		s.Unlucky = map[string]string{"fr/deck/ropes.md": "the page is too long"}
	}})
	r.showing("/en/_index.md")
	r.menu("Languages…")
	r.until("the languages", r.languagesIn)
	if r.p.docs.IsVisible() || r.p.DraftsShown() {
		t.Error("it is not in the place of the pages")
	}
	r.does("translate", servedpage.Args{"draft": "", "folder": "en/deck", "languages": []any{"fr"}, "only": "stale"})
	r.until("the draft it goes to", func() bool { return r.p.tongues.ref == "translations" })
	r.press("wiki-languages-back")
	if r.p.LanguagesShown() || !r.p.docs.IsVisible() || r.p.active != "/en/_index.md" || r.p.ref != "" {
		t.Error("back does not lead back")
	}
	r.until("how far it is", func() bool { return strings.Contains(r.notice(), "Translating in “Translations”: 0 of 2 pages") })
	r.srv.With(func() { r.srv.StuckJobs = false })
	r.until("the end", func() bool { return strings.Contains(r.notice(), "Translated in “Translations”") })
	if req := r.last("translate"); req["folder"] != "en/deck" || req["only"] != "stale" {
		t.Errorf("asked %v", req)
	}
	if rows := r.p.jobNotice().rows; len(rows) != 1 || rows[0].text != "fr/deck/ropes.md: the page is too long" {
		t.Errorf("what failed: %+v", rows)
	}
	r.action("Close")
	if r.notice() != "" {
		t.Errorf("still %q", r.notice())
	}
}

func TestLanguages_Cancel(t *testing.T) {
	r := open(t, setup{srv: func(s *wikifake.Server) { threeLanguages(s); s.StuckJobs = true }})
	r.languages("d1")
	r.does("translate", servedpage.Args{"draft": "d1", "only": "stale"})
	r.until("the job", func() bool { return r.p.jobNotice() != nil })
	r.press("wiki-languages-back")
	r.until("how far it is", func() bool { return strings.Contains(r.notice(), "Translating in “My draft”: 0 of 4 pages") })
	r.action("Cancel")
	r.until("the end", func() bool { return strings.Contains(r.notice(), "The translation was cancelled") })
	r.action("Close")
	if r.notice() != "" {
		t.Errorf("still %q", r.notice())
	}
}

// A translation, and guidance that was just started in another draft, open from the page.
func TestLanguages_OpensPages(t *testing.T) {
	r := open(t, setup{srv: threeLanguages})
	r.languages("")
	r.does("open_page", servedpage.Args{"path": "de/tides.md"})
	r.showing("/de/tides.md")
	if r.p.LanguagesShown() || r.p.ref != "" {
		t.Errorf("the languages are open still, or a draft: %q", r.p.ref)
	}
	r.languages("")
	r.does("open_page", servedpage.Args{"draft": "d1", "path": "de/glossary_de.md"})
	r.showing("/de/glossary_de.md")
	if r.p.ref != "d1" {
		t.Errorf("in draft %q", r.p.ref)
	}
}

func TestLanguages_Address(t *testing.T) {
	h := history(t, "")
	r := open(t, setup{opts: solo(), srv: threeLanguages})
	r.showing("/en/_index.md")
	r.languages("d1")
	if !strings.HasSuffix(h.url, "?view=languages&draft=d1") {
		t.Errorf("the address is %q", h.url)
	}
	at := h.url
	r.p.OpenDrafts()
	if r.p.LanguagesShown() || !r.p.DraftsShown() || r.visible("wiki-languages") {
		t.Error("two lists at once")
	}
	h.arrive(at)
	r.until("the languages again", func() bool {
		return r.p.LanguagesShown() && r.p.tongues.ref == "d1" && r.languagesIn()
	})
	r.p.Forward()
	if !r.p.DraftsShown() {
		t.Error("Forward does not lead to the drafts")
	}
}

func TestLanguages_OnAPhoneAndForReaders(t *testing.T) {
	r := open(t, setup{srv: threeLanguages})
	r.w, r.h = 390, 844
	r.languages("")
	for _, id := range []string{"wiki-languages-title", "wiki-languages-draft"} {
		if b := r.widget(id).Bounds(); b.W <= 0 || b.X+b.W > 390 {
			t.Errorf("%s at %+v", id, b)
		}
	}
	s := open(t, setup{srv: func(s *wikifake.Server) {
		threeLanguages(s)
		s.Access = map[string]any{"read": true, "edit": false, "publish": false}
	}})
	s.showing("/en/_index.md")
	for _, it := range s.p.menuItems() {
		if it.Label == "Languages…" {
			t.Error("a reader is offered the languages")
		}
	}
	if len(s.srv.Requests("translate.status")) > 0 {
		t.Error("a reader's wiki asks for jobs")
	}
}

// The page about a draft has the translations made first of what the draft changes.
func TestPublish_TranslateFirst(t *testing.T) {
	r := open(t, setup{srv: func(s *wikifake.Server) {
		threeLanguages(s)
		s.Pages["d1"]["en/tides.md"] = doc("Tides", "High water at noon.")
	}})
	r.until("the languages", r.p.HasLanguages)
	r.draft("d1")
	r.does("translate", servedpage.Args{"draft": "d1", "changed": true, "only": "stale"})
	r.until("the job", func() bool { return strings.Contains(r.notice(), "Translated in") })
	if req := r.srv.Requests("translate")[0].Body; req["changed"] != true || req["draft"] != "d1" {
		t.Errorf("asked %v", req)
	}
}
