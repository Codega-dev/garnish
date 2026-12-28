package pages

import (
	"slices"
	"testing"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/internal/testwait"
	"example.com/garnish/wikipage/wikifake"
	"github.com/ricochet2200/glimmer/browser"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/nav"
)

// urlHistory stands in for the browser's address bar.
type urlHistory struct{ entries []string }

func (h *urlHistory) Current() string {
	if len(h.entries) == 0 {
		return ""
	}
	return h.entries[len(h.entries)-1]
}
func (h *urlHistory) Push(url string) { h.entries = append(h.entries, url) }
func (h *urlHistory) Replace(url string) {
	if len(h.entries) == 0 {
		h.entries = []string{url}
		return
	}
	h.entries[len(h.entries)-1] = url
}
func (h *urlHistory) OnChange(func(string)) func() { return func() {} }

func withURL(t *testing.T, url string) *urlHistory {
	t.Helper()
	h := &urlHistory{}
	if url != "" {
		h.entries = []string{url}
	}
	browser.SetHistory(h)
	t.Cleanup(func() { browser.SetHistory(nil) })
	return h
}

// A refresh builds the app again with the URL still in the address bar: the
// rail page and the wiki page it names are open, with no new history entry.
func TestRefreshReturnsToWikiPage(t *testing.T) {
	h := withURL(t, "#/wiki/setup/install")
	srv := fakeWiki(t)
	seedTestSettings(t, appsettings.Settings{ServerURL: srv.Endpoint(), APIKey: wikifake.Token})
	s := newTestShell(t)
	if core.FindByID(s.shell.PageAt(s.shell.Active()), "wiki") != core.Widget(s.wikiPage) {
		t.Fatalf("active page = %d, want the one holding the Wiki", s.shell.Active())
	}
	testwait.UntilDo(t, 10*time.Second, "the wiki page", s.wikiPage.page.Update, func() bool {
		return s.wikiPage.page.Docs().EditorAt("/setup/install.md") != nil
	})
	if want := []string{"#/wiki/setup/install"}; !slices.Equal(h.entries, want) {
		t.Errorf("history = %v, want %v", h.entries, want)
	}
	s.wikiPage.page.Docs().CloseAllEditors()
}

// Picking tickets puts each in the URL, a repeated selection does not, and
// leaving the page and returning names the ticket still open there. A shell
// built from the last URL opens that ticket.
func TestRefreshReturnsToTicket(t *testing.T) {
	h := withURL(t, "")
	s, tp, tickets := routedShell(t, "t-1", "t-2")
	other := s.shell.Active()
	s.shell.Select(tickets)
	h.entries = nil

	tp.selectTicket("t-1")
	tp.selectTicket("t-1")
	tp.selectTicket("t-2")
	if want := []string{"#/tickets/t-1", "#/tickets/t-2"}; !slices.Equal(h.entries, want) {
		t.Fatalf("history = %v, want %v", h.entries, want)
	}

	s.shell.Select(other)
	away, _ := nav.Default().URLOf(s.shell.PageAt(other))
	if h.Current() != away {
		t.Errorf("URL on the other page = %q, want %q", h.Current(), away)
	}
	tp.selectTicket("t-1")
	if h.Current() != away {
		t.Errorf("a selection on a hidden page changed the URL to %q", h.Current())
	}
	s.shell.Select(tickets)
	if h.Current() != "#/tickets/t-1" || len(h.entries) != 4 {
		t.Errorf("history after returning = %v, want 4 entries ending in #/tickets/t-1", h.entries)
	}

	again := newTestShell(t)
	if got := core.FindByID(again, "tickets").(*Tickets).currentID; got != "t-1" || again.shell.Active() != tickets {
		t.Errorf("after refresh: page %d ticket %q, want page %d ticket t-1", again.shell.Active(), got, tickets)
	}
}

// Every rail page's URL brings a refresh back to that page, also when the session was
// on another one.
func TestRefreshReturnsToEveryRailPage(t *testing.T) {
	h := withURL(t, "")
	s := newTestShell(t)
	r := nav.Default()
	for i := range s.shell.PageCount() {
		s.shell.Select(i)
		at := r.Current()
		s.shell.Select((i + 1) % s.shell.PageCount())
		if at == "" {
			continue // the first page before any navigation
		}
		if err := r.Go(at); err != nil || s.shell.Active() != i {
			t.Errorf("%s opened page %d (err %v), want %d", at, s.shell.Active(), err, i)
		}
	}

	s.shell.Select(2)
	link := r.Current()
	s.shell.Select(1)
	h.entries = []string{link} // the page is opened anew with the link
	restoreSessionThenURL(r, func() { s.shell.Select(3) })
	if s.shell.Active() != 2 || h.Current() != link {
		t.Errorf("link %s opened page %d at %s, want page 2", link, s.shell.Active(), h.Current())
	}
	h.entries = nil
	restoreSessionThenURL(r, func() { s.shell.Select(3) })
	if s.shell.Active() != 3 {
		t.Errorf("without a link: page %d, want the session's 3", s.shell.Active())
	}
}

// A folder's address opens the folder's page, and the heading it was opened at is
// found once the page is in.
func TestWikiFolderAddressWithHeading(t *testing.T) {
	withURL(t, "")
	host := &wikiHost{}
	router := nav.New(host)
	r := newWikiRig(t, router)
	host.page = r.Wiki
	if err := router.Go("#/wiki/setup#steps"); err != nil {
		t.Fatal(err)
	}
	r.until("the heading", func() bool {
		ed := r.ed("/setup/_index.md")
		return ed != nil && ed.ScrollOffset() > 200
	})
	if router.Current() != "#/wiki/setup%23steps" && router.Current() != "#/wiki/setup#steps" {
		t.Errorf("address = %q", router.Current())
	}
}

// wikiHost is an application of one page.
type wikiHost struct{ page core.Widget }

func (h *wikiHost) PageCount() int {
	if h.page == nil {
		return 0
	}
	return 1
}
func (h *wikiHost) PageAt(int) core.Widget                { return h.page }
func (h *wikiHost) Active() int                           { return 0 }
func (h *wikiHost) Select(int)                            {}
func (h *wikiHost) SubscribePageChanged(func(int)) func() { return func() {} }

// A page link of a chat answer becomes the address that opens the page.
func TestWikiAppURL(t *testing.T) {
	for href, want := range map[string]string{
		"/setup/install/":      "#/wiki/setup/install",
		"/setup/install#steps": "#/wiki/setup/install#steps",
		"install.md":           "#/wiki/install",
		"/":                    "#/wiki/",
		"git://repo/x":         "",
	} {
		if got := wikiAppURL(href); got != want {
			t.Errorf("wikiAppURL(%q) = %q, want %q", href, got, want)
		}
	}
}
