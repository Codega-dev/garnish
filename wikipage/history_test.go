package wikipage

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"example.com/garnish/app/notify"
	"example.com/garnish/app/servedpage"
	"example.com/garnish/wikipage/wikifake"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
)

var oldSetup = doc("Setup guide", "Do this.\n\nSee [the shed](/shed/).")

// longPast gives the setup guide two versions, the older with a PDF and a link that
// leads nowhere now, and PDFs of its own from before.
func longPast(s *wikifake.Server) {
	now := s.Keep(s.Pages[""]["guides/setup.md"])
	s.PDFBytes = []byte("%PDF kept")
	s.History = []map[string]any{
		{"sha": "abc", "date": "2026-12-21T10:00:00Z", "author": "Ada Lovelace", "authors": []string{"Grace Hopper", "Ada Lovelace"}, "message": "Say when to start",
			"diff": "diff --git a/guides/setup.md b/guides/setup.md\nindex 1..2\n@@ -5 +5 @@\n-Do this.\n+Do this first.", "version": now, "before": s.Keep(oldSetup), "doc_version": "2"},
		{"sha": "def", "date": "2026-12-18T16:30:00Z", "author": "Grace Hopper", "authors": []string{"Grace Hopper"}, "message": "Add the setup guide",
			"diff": "+Do this.", "version": s.Keep(oldSetup), "doc_version": "1", "pdf": "2026-12-18_v1_abc.pdf"},
	}
	s.Archived = []map[string]any{
		{"name": "2020-11-02_v0.1_imported.pdf", "date": "2020-11-02", "version": "0.1", "source": "imported"},
		{"name": "2026-12-18_v1_abc.pdf", "date": "2026-12-18", "version": "1", "source": "published"},
		{"name": "2026-12-18_v0.9_regen.pdf", "date": "2026-12-18", "version": "0.9", "source": "regen"},
	}
}

// toldOf waits for a message about a restore.
func (r *rig) toldOf(want string) {
	r.Helper()
	r.until("the message "+want, func() bool {
		return slices.ContainsFunc(r.notes, func(n notify.Note) bool { return n.Topic == restoreTopic && strings.Contains(n.Text, want) })
	})
}

// does runs a command as a page of the plugin does, about the page in front.
func (r *rig) does(command string, a servedpage.Args) {
	r.p.servedCommands()[command](a)
	r.frame()
}

// oldVersion is the older of longPast's versions, as the plugin's page names it.
func (r *rig) oldVersion() servedpage.Args {
	var version string
	r.srv.With(func() { version = r.srv.Keep(oldSetup) })
	return servedpage.Args{"version": version, "date": "2026-12-18 16:30", "summary": "Add the setup guide", "name": "2026-12-18_v1_abc.pdf"}
}

func TestAnEarlierVersion(t *testing.T) {
	r := open(t, setup{srv: longPast})
	r.page("/guides/setup.md")
	r.p.openHistory()
	r.until("the history", r.servedOpen)
	r.does("open_version", r.oldVersion())
	r.until("the old page", func() bool { return r.p.lookup("wiki-version-page") != nil })
	r.frame()
	ed := r.widget("wiki-version-page").(*editors.Editor)
	contains(t, "the old page", ed.Source(), "See [the shed]")
	contains(t, "banner", r.widget("wiki-version-note").(*inputs.Notice).BodyText(), "as it was on 2026-12-18 16:30 — Add the setup guide")
	if b := ed.Bounds(); ed.Editable() || b.H < 300 || b.W < 600 {
		t.Errorf("the old page can be edited: %v, at %v", ed.Editable(), b)
	}
	contains(t, "the page itself", r.ed().Source(), "Do this first.")
	r.press("wiki-version-now")
	if r.servedOpen() || r.isOpen("wiki-version-dialog") {
		t.Error("View current leaves a dialog open")
	}
}

// pictureHeld has the server keep pictures back until free is closed.
func pictureHeld(s *wikifake.Server, free <-chan struct{}) {
	s.Hold = func(op string, _ map[string]any) {
		if op == "image.read" {
			<-free
		}
	}
}

// drawsPicture waits until the editor id shows its page without the picture, which
// pictureHeld keeps back, and then until it drew the page anew with it.
func (r *rig) drawsPicture(id, src string, free chan struct{}) {
	r.Helper()
	var first editors.Node
	r.until("the page", func() bool {
		ed, _ := r.p.lookup(id).(*editors.Editor)
		if ed != nil && len(images(ed)) == 1 {
			first = ed.Doc
		}
		return first != nil
	})
	close(free)
	r.until("the picture", func() bool { return r.p.lookup(id).(*editors.Editor).Doc != first })
	if r.widget(id).(*editors.Editor).Flavor.(editors.MarkdownFlavor).OnLoadImage(src) == nil {
		r.Error("the page has no picture")
	}
}

// The pictures of an earlier version show with it.
func TestAnEarlierVersionWithAPicture(t *testing.T) {
	var version string
	free := make(chan struct{})
	r := open(t, setup{srv: func(s *wikifake.Server) {
		longPast(s)
		pictureHeld(s, free)
		s.Images["images/quay.png"] = pngOf(t, 1)
		version = s.Keep(doc("Setup guide", "Along the ![quay](../images/quay.png)."))
	}})
	r.page("/guides/setup.md")
	past := r.oldVersion()
	past["version"] = version
	r.does("open_version", past)
	r.drawsPicture("wiki-version-page", "../images/quay.png", free)
}

func TestRestoreAVersion(t *testing.T) {
	r := open(t, setup{srv: longPast})
	r.page("/guides/setup.md")
	stop := r.refuse("history.restore", http.StatusBadGateway, "", "git is away")
	r.does("restore", r.oldVersion())
	r.toldOf("git is away")
	stop()

	r.does("restore", r.oldVersion())
	r.until("the new draft", func() bool { return r.p.ref == "restored" })
	r.showing("/guides/setup.md")
	r.until("the old text", func() bool { return r.ed() != nil && strings.Contains(r.ed().Source(), "the shed") })
	r.toldOf("1 problem to fix")
	contains(t, "published", r.srv.Pages[""]["guides/setup.md"], "Do this first.")
	if n := r.p.docs.OpenPaths(); len(n) != 1 {
		t.Errorf("open: %v", n)
	}
}

// In a draft the version goes into it, and the open page shows it.
func TestRestoreIntoTheDraft(t *testing.T) {
	r := open(t, setup{srv: longPast})
	r.draft("d1")
	r.page("/guides/setup.md")
	r.does("restore", r.oldVersion())
	r.until("the old text", func() bool { return strings.Contains(r.ed().Source(), "the shed") })
	if r.p.ref != "d1" {
		t.Errorf("in %q", r.p.ref)
	}
	r.does("restore", r.oldVersion())
	r.toldOf("like that already")
}
