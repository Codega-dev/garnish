package pages

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"example.com/garnish/app/server/gql"
	"example.com/garnish/internal/testwait"
	"github.com/ricochet2200/glimmer/browser"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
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
	s := newTestShell(t)
	wp := core.FindByID(s, "wiki").(*Wiki)
	if core.FindByID(s.shell.PageAt(s.shell.Active()), "wiki") != core.Widget(wp) {
		t.Fatalf("active page = %d, want the one holding the Wiki", s.shell.Active())
	}
	if wp.curSlug != "setup/install" {
		t.Errorf("wiki page = %q, want setup/install", wp.curSlug)
	}
	if want := []string{"#/wiki/setup/install"}; !slices.Equal(h.entries, want) {
		t.Errorf("history = %v, want %v", h.entries, want)
	}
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

// Every rail page's URL brings a refresh back to that page.
func TestRefreshReturnsToEveryRailPage(t *testing.T) {
	withURL(t, "")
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
}

// A wiki page opened from the URL loads before the page tree. When the tree
// arrives, its sidebar entry is selected, a folder's slug resolves to its
// folder page, and the heading it was opened at is kept.
func TestWikiSelectsURLPageWhenTreeArrives(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/plugin/wiki.tree":
			_, _ = w.Write([]byte(`{"nodes":[{"title":"Setup","slug":"setup/_index"}]}`))
		case "/plugin/wiki.page":
			_, _ = w.Write([]byte(`{"body":"# Setup\n\n## Steps\n"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	w := unmountAtEnd(t, NewWiki())
	w.Wire(gql.New(srv.URL+"/query", "test-token"))
	tree := core.FindByID(w, "wikiTree").(*inputs.Tree)

	w.OpenHref("/setup#steps")
	if w.curSlug != "setup" {
		t.Fatalf("before the tree: page = %q, want setup", w.curSlug)
	}
	tree.OnAppear()
	testwait.UntilDo(t, 10*time.Second, "the tree to arrive", w.Update, func() bool {
		return tree.SelectedNode() != nil
	})
	if got := w.nodeSlug[tree.SelectedNode()]; got != "setup/_index" || w.curSlug != got {
		t.Errorf("selected %q, page %q, want setup/_index for both", got, w.curSlug)
	}
	if w.curAnchor != "steps" {
		t.Errorf("heading = %q, want steps", w.curAnchor)
	}
}
