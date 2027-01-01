package wikipage

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/garnish/app/notify"
	"example.com/garnish/app/servedpage"
	"example.com/garnish/app/wikifs"
	"example.com/garnish/wikipage/wikifake"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
)

const goneText = "This draft is gone: somebody published or discarded it."

// loses has somebody else discard a draft.
func (r *rig) loses(ref files.Ref) {
	r.Helper()
	r.until("the subscription", func() bool { return r.srv.Subs.Open() == 1 })
	r.srv.With(func() { delete(r.srv.Pages, string(ref)); delete(r.srv.Drafts, string(ref)) })
	r.srv.Subs.Event("wiki.changed", map[string]any{"draft": string(ref)})
	r.until("the draft to be gone", func() bool { return r.p.gone(ref) })
	r.frame()
}

// openDialogs are the dialogs that are open.
func (r *rig) openDialogs() (ids []string) {
	for _, d := range r.p.modals {
		if d.IsOpen() {
			ids = append(ids, d.ID())
		}
	}
	return ids
}

// What is open about a draft, and can do something to it, closes when somebody else
// publishes or discards the draft. The bar says why.
func TestWhatIsOpenAboutADraftThatIsGone(t *testing.T) {
	signing := &prover{}
	ask := func(r *rig, do func()) {
		do()
		r.until("the question", func() bool { return r.isOpen("wiki-ask-dialog") })
	}
	for name, show := range map[string]func(*rig){
		"Publish": func(r *rig) {
			r.press("wiki-publish")
			r.until("the page", r.servedOpen)
		},
		"Publish, on its way": func(r *rig) {
			r.p.openServedWith("draft_publish", map[string]any{"draft": "d1"})
			if r.servedOpen() {
				t.Error("it is there at once")
			}
		},
		"its changes": func(r *rig) {
			r.menu("Changes in this draft…")
			r.until("the page", r.servedOpen)
		},
		"its name": func(r *rig) {
			r.menu("Rename this draft…")
			r.until("the page", r.servedOpen)
		},
		"a question of the page's": func(r *rig) {
			r.menu("Rename this draft…")
			r.until("the page", r.servedOpen)
			ask(r, func() { r.p.servedQuestion("d1")(servedpage.Question{Title: "Sure?", OK: "Yes"}, func() {}) })
		},
		"the changes on a page": func(r *rig) {
			r.menu("Changes on this page…")
			r.until("the dialog", func() bool { return r.isOpen("wiki-compare-dialog") })
		},
		"an earlier version": func(r *rig) {
			r.menu("Page history…")
			r.until("the page", r.servedOpen)
			r.does("open_version", r.oldVersion())
			r.until("the dialog", func() bool { return r.isOpen("wiki-version-dialog") })
		},
		"the signatures": func(r *rig) { r.signatures() },
		"signing": func(r *rig) {
			r.signatures()
			r.press("wiki-signatures-sign")
		},
		"discarding": func(r *rig) { ask(r, func() { r.menu("Discard this draft…") }) },
		"undoing": func(r *rig) {
			ask(r, func() { r.p.undoChange("d1", wikifs.DraftChange{Path: "/about.md", Status: "M"}, "it") })
		},
		"a new page":   func(r *rig) { r.menu("New page…") },
		"a moved page": func(r *rig) { ask(r, func() { _ = r.p.renameEntry(r.rowsOf("About us")[0], "us") }) },
		"saving before publishing": func(r *rig) {
			r.typeText("mine ")
			ask(r, func() { r.press("wiki-publish") })
		},
		"saving before a sync": func(r *rig) {
			r.typeText("mine ")
			ask(r, func() { r.menu(syncItem) })
		},
		"the menu": func(r *rig) {
			r.press("wiki-more")
			if !r.p.bar.menu.IsOpen() {
				t.Error("the menu is not open")
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := open(t, setup{opts: signing.options(), srv: func(s *wikifake.Server) { s.Signs = signState(true) }})
			r.draft("d1")
			show(r)
			r.loses("d1")
			r.until("the notice", func() bool { return strings.HasPrefix(r.notice(), goneText) })
			r.quiet(50 * time.Millisecond)
			if ids := r.openDialogs(); len(ids) > 0 || r.p.bar.menu.IsOpen() {
				t.Errorf("still open: %q, the menu: %v", ids, r.p.bar.menu.IsOpen())
			}
			if n := r.note(draftTopic + "d1"); n.Text != "" {
				t.Errorf("told twice, also %q", n.Text)
			}
		})
	}
}

// So does what puts pages into a guide of the draft, or takes some out.
func TestAQuestionAboutAGuideOfADraftThatIsGone(t *testing.T) {
	for _, press := range []string{"Add pages…", "Take out"} {
		r, g := onGuide(t, "# Deck\ndeck/tides.md\n")
		g.pick(t, "Deck")
		if press == "Take out" {
			g.remove()
		} else {
			r.p.askForPages(g)
		}
		if len(r.openDialogs()) != 1 {
			t.Fatalf("%s: open %q", press, r.openDialogs())
		}
		r.loses("d1")
		if ids := r.openDialogs(); len(ids) > 0 || r.notice() != goneText {
			t.Errorf("%s: open %q, the bar says %q", press, ids, r.notice())
		}
	}
}

// Who is signing in again for a signature does not do so for nothing.
func TestSigningADraftThatIsGone(t *testing.T) {
	host := &prover{}
	r := open(t, setup{opts: host.options(), srv: func(s *wikifake.Server) { s.Signs = signState(true) }})
	r.signatures()
	r.signs()
	r.loses("d1")
	if r.isOpen("wiki-sign-dialog") || host.stopped != 1 || r.note("wiki-sign").Text != "Nothing was signed." {
		t.Errorf("open %v, stopped %d times, told %q", r.isOpen("wiki-sign-dialog"), host.stopped, r.note("wiki-sign").Text)
	}
}

// The question before leaving is about the person's text. It stays, and they can leave.
func TestLeavingADraftThatIsGone(t *testing.T) {
	r := open(t, setup{srv: twoDrafts})
	r.draft("d1")
	r.typeText("mine ")
	r.p.OpenDraft("d2")
	r.loses("d1")
	if !r.isOpen("wiki-ask-dialog") {
		t.Fatal("the question is gone")
	}
	r.press("wiki-ask-other")
	r.until("the other draft", func() bool { return r.p.ref == "d2" && r.p.active != "" })
}

// That the draft is gone comes before what was wrong with a page of it.
func TestAProblemInADraftThatIsGone(t *testing.T) {
	r := open(t, setup{})
	r.draft("d1")
	r.typeText("mine ")
	r.p.problems[r.p.active] = r.p.changedNotice(r.p.active, "", false, false)
	r.p.sync()
	r.action("Drop my text and show theirs")
	r.loses("d1")
	if r.isOpen("wiki-ask-dialog") || !strings.HasPrefix(r.notice(), goneText) {
		t.Errorf("open %q, the bar says %q", r.openDialogs(), r.notice())
	}
	contains(t, "text", r.ed().Source(), "mine ")
}

// In the list of drafts only what is about the draft that is gone closes, and a message says
// so: the bar does not show there, and is about the draft in front.
func TestADraftOfTheListIsGone(t *testing.T) {
	r := open(t, setup{srv: twoDrafts})
	r.draft("d1")
	r.p.OpenDrafts()
	r.onDraft("d1", "rename")
	r.until("the page", r.servedOpen)
	r.loses("d2")
	if n := r.note(draftTopic + "d2"); !r.servedOpen() || n.Text != "" {
		t.Errorf("open %v, told %q: another draft is gone", r.servedOpen(), n.Text)
	}
	r.loses("d1")
	if n := r.note(draftTopic + "d1"); r.servedOpen() || n.Kind != notify.Warning || !strings.HasSuffix(n.Text, "is gone: somebody published or discarded it.") {
		t.Errorf("open %v, told %+v", r.servedOpen(), n)
	}
}

// A comment that is being written in the list goes with the row of its draft. The person gets
// its text back.
func TestACommentOnADraftThatIsGone(t *testing.T) {
	r := open(t, setup{srv: func(s *wikifake.Server) {
		twoDrafts(s)
		s.Views = []map[string]string{{"kind": "draft_list", "source": draftsPage}}
		s.Answer = func(op string, req map[string]any) (int, any, bool) {
			rows := []any{}
			for _, ref := range []string{"d1", "d2"} {
				if s.Drafts[ref] != nil {
					rows = append(rows, map[string]any{"key": ref, "label": ref, "record": map[string]any{"path": "about.md"}})
				}
			}
			return http.StatusOK, map[string]any{"rows": rows}, op == "drafts.list" && req["rows"] == true
		}
	}})
	r.showing("/_index.md")
	r.p.OpenDrafts()
	talks := func() []*DraftTalk { return r.p.servedList.talks }
	r.until("the discussions", func() bool { return len(talks()) == 2 })
	at := slices.IndexFunc(talks(), func(d *DraftTalk) bool { return d.ref == "d2" })
	core.FindByID(talks()[at], "wiki-draft-talk-thread.composer-text").(*inputs.TextInput).SetText("Which rope?")
	r.loses("d1")
	r.until("the row to go", func() bool { return len(talks()) == 1 })
	if n := r.note(unsentTopic + "d1"); n.Text != "" {
		t.Errorf("nobody wrote about it, told %q", n.Text)
	}
	r.loses("d2")
	r.until("the row to go", func() bool { return len(talks()) == 0 })
	r.quiet(50 * time.Millisecond)
	if n := r.note(unsentTopic + "d2"); n.Kind != notify.Warning || n.Text != "“Second” is gone, and your comment on it was not sent: Which rope?" {
		t.Errorf("told %+v", n)
	}
	for _, ref := range []string{"d1", "d2"} {
		if n := r.note(draftTopic + ref); n.Text != "" {
			t.Errorf("the server's error shows: %q", n.Text)
		}
	}
}
