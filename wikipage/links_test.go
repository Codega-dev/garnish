package wikipage

import (
	"strings"
	"testing"
	"time"

	"example.com/garnish/wikipage/wikifake"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/overlay"
)

// harbour is a wiki in two languages. The links on its German pages leave the
// language out.
func harbour() map[string]string {
	return map[string]string{
		"en/_index.md":     doc("Harbour", "See the [tides](/tides/)."),
		"en/tides.md":      doc("Tides", "Twice a day.\n\n## High water\n\nAt noon."),
		"en/ropes.md":      doc("Ropes", "Coil them."),
		"de/_index.md":     doc("Hafen", "Siehe die [Gezeiten](/tides/)."),
		"de/tides-de.md":   doc("Gezeiten", "Zweimal am Tag. [Seile](/ropes/), [nichts](/gone/).\n\n## Hochwasser\n\nMittags."),
		"de/boats/dory.md": doc("Dory", "Ein Boot."),
	}
}

func bilingual(s *wikifake.Server) { s.Languages = []string{"en", "de"} }

func linkQuestions(r *rig) int {
	n := 0
	for _, q := range r.srv.Requests("page") {
		if q.Body["link"] != nil {
			n++
		}
	}
	return n
}

// What the list of pages does not say, the server does: a link without its
// language, to a file that ends in it.
func TestAFollowedLinkIsAskedOfTheServer(t *testing.T) {
	r := open(t, setup{pages: harbour(), srv: bilingual})
	r.page("/de/_index.md")
	r.quiet(100 * time.Millisecond)
	if n := linkQuestions(r); n != 0 {
		t.Errorf("%d links were asked about before one was followed", n)
	}
	r.p.followLink("/de/_index.md", core.ClassifyLink("/tides/#hochwasser"))
	r.showing("/de/tides-de.md")
	r.p.followLink("/de/tides-de.md", core.ClassifyLink("/ropes/")) // nobody translated it
	r.showing("/en/ropes.md")
	r.p.followLink("/de/tides-de.md", core.ClassifyLink("/gone/"))
	r.until("the notice", func() bool { return strings.Contains(r.notice(), "no page at /gone/") })
	n := linkQuestions(r)
	r.p.followLink("/de/tides-de.md", core.ClassifyLink("/ropes/"))
	r.until("the page again", func() bool { return r.notice() == "" })
	if got := linkQuestions(r); got != n {
		t.Errorf("a link was asked about again: %d questions, then %d", n, got)
	}
}

// An address without a language opens the default one's page.
func TestAnAddressIsAskedOfTheServer(t *testing.T) {
	history(t, "#/tides/")
	r := open(t, setup{pages: harbour(), srv: bilingual, opts: solo()})
	r.showing("/en/tides.md")
}

// A plugin from before links are followed: the page is missing, as it was.
func TestAnOlderPluginFollowsNoLinks(t *testing.T) {
	r := open(t, setup{pages: harbour(), srv: func(s *wikifake.Server) { bilingual(s); s.NoLinks = true }})
	r.page("/de/_index.md")
	r.p.followLink("/de/_index.md", core.ClassifyLink("/tides/"))
	r.until("the notice", func() bool { return strings.Contains(r.notice(), "no page at /tides/") })
}

// The link dialog asks the server once the target stays as it is, and says what
// came of it without another key.
func TestTheLinkDialogAsksTheServer(t *testing.T) {
	r := open(t, setup{pages: harbour(), srv: bilingual})
	r.until("the drafts", func() bool { return r.p.accessIn && r.p.draftsIn })
	r.p.OpenDraft("d1")
	r.page("/de/tides-de.md")
	r.until("a page to edit", func() bool { return r.ed().Editable() })
	ed := r.ed()
	link := func(text string) *dialogs.Dialog {
		t.Helper()
		for _, l := range editors.LeavesInOrder(ed.Doc) {
			if l.Text() == text {
				at := editors.Position{NodeID: l.NodeID(), Offset: 1}
				ed.Selection = editors.Range{Anchor: at, Focus: at}
			}
		}
		if !ed.OpenLinkDialog() {
			t.Fatal("no link dialog")
		}
		for _, w := range overlay.Widgets() {
			if d, ok := w.(*dialogs.Dialog); ok && d.ID() == "link-dialog" {
				return d
			}
		}
		t.Fatal("the link dialog is not open")
		return nil
	}
	said := func(d *dialogs.Dialog) string {
		n := core.FindByID(d, "link-dialog.notice").(*inputs.Notice)
		if !n.IsVisible() {
			return ""
		}
		return n.BodyText()
	}
	d := link("nichts")
	r.until("the warning", func() bool { return said(d) == "No page at /gone/." })
	d.Close()
	d = link("Seile")
	n := linkQuestions(r)
	r.until("the question", func() bool { return linkQuestions(r) > n })
	r.quiet(200 * time.Millisecond)
	if got := said(d); got != "" || linkQuestions(r) != n+1 {
		t.Errorf("a good link: %q after %d questions", got, linkQuestions(r)-n)
	}
	d.Close()
	d = link("Seile")
	core.FindByID(d, "link-dialog.target").(*inputs.ComboBox).Trigger().SetText("/lost/")
	r.until("the warning while typing", func() bool { return said(d) == "No page at /lost/." })
	d.Close()
	l := linker{r.p, "/de/tides-de.md"}
	if got := l.CheckLink("/gone/#x"); got != "No page at /gone/." {
		t.Errorf("a link that is known to be dead: %q", got)
	}
}
