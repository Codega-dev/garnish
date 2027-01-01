package wikipage

import (
	"net/http"
	"strings"
	"testing"

	"example.com/garnish/app/servedpage"
	"example.com/garnish/app/wikifs"
	"example.com/garnish/wikipage/wikifake"
	"github.com/ricochet2200/glimmer/clipboard"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
)

func (f *ChangedFile) what() string { return core.FindByID(f, "wiki-change-what").(*inputs.Label).Text }

func (f *ChangedFile) text() string {
	return core.FindByID(f, "wiki-change-text").(*editors.Editor).Source()
}

func bigDraft(s *wikifake.Server) {
	d := s.Pages["d1"]
	d["guides/tools.md"] = doc("Tools", "See the [setup guide](/guides/setup/#next-steps) and once more [here](/guides/setup/).")
	d["guides/new.md"] = doc("Brand new", "Said for the first time.")
	delete(d, "about.md")
	d["guides/setup.md"] = doc("Setup guide", "Do this first.\n\n## Next steps\n\nRead on.")
	s.People = []map[string]string{{"id": "u2", "name": "Ann Lee", "email": "ann@example.com"}, {"id": "u3", "name": "Ben Moss", "email": "ben@example.com"},
		{"id": "u4", "name": "Nobody's", "email": ""}}
	s.Names = map[string]string{"u1": "Ada"}
}

// The page in front shows what the draft changed in it, unsaved text included.
func TestChangesOnThePage(t *testing.T) {
	r := open(t, setup{srv: bigDraft})
	r.draft("d1")
	r.page("/guides/tools.md")
	r.menu("Changes on this page…")
	note := func() string { return r.text("wiki-compare-note") }
	r.until("the changes", func() bool { return strings.HasPrefix(note(), "1 change since") })
	contains(t, "both versions", r.widget("wiki-compare-text").(*editors.Editor).Source(), "again", "once more")
	r.press("wiki-compare-close")
	r.typeText("mine ")
	r.menu("Changes on this page…")
	r.until("the unsaved change too", func() bool { return note() == "2 changes since the draft was begun, with the text you have not saved." })
	r.press("wiki-compare-close")
	if got := r.ed().Source(); strings.Contains(got, "once more") == false || strings.Contains(got, "and again [here]") {
		t.Errorf("the page itself changed: %q", got)
	}
	r.page("/_index.md")
	r.menu("Changes on this page…")
	r.until("no change", func() bool { return note() == "This draft changes nothing on this page." })
	r.press("wiki-compare-close")
	r.page("/guides/new.md")
	r.menu("Changes on this page…")
	r.until("a new page", func() bool { return note() == "This page is new in this draft." })
}

// A file that a draft changes shows with the changes marked in its text, and leads to the
// page.
func TestWhatADraftChanges(t *testing.T) {
	r := open(t, setup{srv: bigDraft})
	r.draft("d1")
	var list []wikifs.DraftChange
	r.p.wiki.DraftDetail("d1", func(d wikifs.DraftDetail, _ error) { list = d.Changes })
	r.until("the changes", func() bool { return len(list) == 4 })
	for i, want := range []string{"Deleted · /about.md", "New · /guides/new.md", "Changed · /guides/setup.md · 1 change", "Changed · /guides/tools.md · 1 change"} {
		f := r.p.servedSlots()["changed_file"](servedpage.Args{"draft": "d1", "path": list[i].Path, "status": list[i].Status, "version": list[i].Version, "before": list[i].OldVersion}).(*ChangedFile)
		r.until(want, func() bool { return f.what() == want })
		switch i {
		case 0:
			contains(t, "the deleted page", f.text(), "Who we are.")
			f.open()
			r.until("the published page", func() bool { return r.p.ref == "" && r.p.active == "/about.md" })
		case 2:
			if strings.Contains(f.text(), "Do this first") {
				t.Errorf("text far from a change shows: %q", f.text())
			}
		case 3:
			contains(t, "both versions", f.text(), "again", "once more")
			f.open()
			r.until("the page", func() bool { return r.p.ref == "d1" && r.p.active == "/guides/tools.md" })
		}
	}
}

// A comment on a draft is written with the people it mentions, and what could not be sent
// is not lost.
func TestCommentOnADraft(t *testing.T) {
	r := open(t, setup{srv: func(s *wikifake.Server) {
		bigDraft(s)
		s.Drafts["d1"].Thread = []map[string]any{{"at": "2026-12-21T10:00:00Z", "author": "ann@example.com", "author_name": "Ann Lee", "text": "Please look."}}
	}})
	r.draft("d1")
	talk := r.p.servedSlots()["discussion"](servedpage.Args{"draft": "d1"}).(*DraftTalk)
	r.until("the comments", func() bool { return len(talk.source.Items) == 1 })
	if got := talk.source.Items[0]; got.Author.Name != "Ann Lee" || got.Body != "Please look." || got.At.IsZero() {
		t.Fatalf("comment %+v", got)
	}
	var offered []inputs.MentionCandidate
	r.p.mentions("an", func(c []inputs.MentionCandidate) { offered = c })
	r.until("people", func() bool { return len(offered) == 1 && offered[0].Name == "Ann Lee" })

	stop := r.refuse("draft.comment", http.StatusBadGateway, "DOWN", "the store is down")
	sub := inputs.DiscussionSubmission{Text: "@Ann Lee done", Mentions: []inputs.Mention{{ID: "u2", Name: "Ann Lee"}}}
	talk.send(sub)
	r.until("the failure", func() bool { return strings.Contains(r.note(draftTopic+"d1").Text, "the store is down") })
	if !talk.thread().Unsent() {
		t.Error("the text is lost")
	}
	stop()
	talk.send(sub)
	r.until("the comment", func() bool { return len(talk.source.Items) == 2 })
	if got := talk.source.Items[1]; got.Body != "[@Ann Lee](user:u2) done" || got.Author.Name != "Ada" {
		t.Errorf("came back as %+v", got)
	}
}

// Who may not ask who there is, as somebody who only reads and comments, is offered nobody,
// and the server refuses that once and not with every letter.
func TestMentionsWithoutTheRight(t *testing.T) {
	r := open(t, setup{})
	r.draft("d1")
	r.refuse("people", http.StatusForbidden, "", "not authorized")
	answers := 0
	ask := func(query string) {
		r.p.mentions(query, func(c []inputs.MentionCandidate) {
			if answers++; len(c) > 0 {
				t.Errorf("offers %v", c)
			}
		})
	}
	ask("")
	r.until("the answer", func() bool { return answers == 1 })
	ask("a")
	ask("an")
	if n := len(r.srv.Requests("people")); answers != 3 || n != 1 {
		t.Errorf("%d answers from %d questions", answers, n)
	}
	// Once their rights are read again they may have it.
	r.srv.With(func() { r.srv.Answer = nil })
	r.p.refresh()
	r.until("the rights", func() bool { return r.p.aside.nobody == nil })
	ask("ann")
	r.until("the answer", func() bool { return answers == 4 })
	if n := len(r.srv.Requests("people")); n != 2 {
		t.Errorf("with the right the server is asked %d times", n)
	}
}

// The list leads to a draft's signatures without opening the draft.
func TestTheSignaturesOfAListedDraft(t *testing.T) {
	r := open(t, setup{srv: func(s *wikifake.Server) { s.Signs = signState(true) }})
	r.p.OpenDrafts()
	r.onDraft("d1", "signatures")
	r.until("the signatures", func() bool { return r.isOpen("wiki-sign-dialog") && r.p.review.signRef == "d1" })
}

// A copied link opens the list with that draft's details.
func TestTheLinkToADraft(t *testing.T) {
	clipboard.SetClipboardAPI(nil) // one in memory
	kept := func() string { s, _ := clipboard.GetClipboard(); return s }
	was := webAddress
	webAddress = func() string { return "https://wiki.example.com/app/" }
	t.Cleanup(func() { webAddress = was })
	h := history(t, "")
	r := open(t, setup{opts: solo(), srv: twoDrafts})
	r.showing("/_index.md")
	r.p.copyDraftLink("d2")
	if want := "https://wiki.example.com/app/#/?view=drafts&draft=d2"; kept() != want {
		t.Fatalf("copied %q, want %q", kept(), want)
	}
	h.arrive("#/?view=drafts&draft=d2")
	r.until("the drafts, with that one asked for", func() bool { return r.p.DraftsShown() && r.p.servedList.state == listServed && r.p.aside.wanted == "" })
	if r.p.ref != "" {
		t.Errorf("the draft itself is open: %q", r.p.ref)
	}
	h.arrive("#/?view=drafts&draft=gone")
	r.until("a word that it is gone", func() bool { return strings.Contains(r.note(draftTopic+"gone").Text, "gone") })
	webAddress = func() string { return "" }
	r.p.copyDraftLink("d1")
	if contains(t, "said", r.note(draftTopic+"d1").Text, "no address"); !strings.HasSuffix(kept(), "draft=d2") {
		t.Errorf("a link nobody can open is copied: %q", kept())
	}
}

// The pictures of a comparison are read beside the page while it is drawn.
func TestChangesWithAPicture(t *testing.T) {
	free := make(chan struct{})
	r := open(t, setup{srv: func(s *wikifake.Server) {
		pictureHeld(s, free)
		s.Images["images/quay.png"] = pngOf(t, 1)
		s.Pages["d1"]["about.md"] = doc("About us", "Along the ![quay](images/quay.png).")
	}})
	r.draft("d1")
	r.page("/about.md")
	r.p.openChanges()
	r.drawsPicture("wiki-compare-text", "images/quay.png", free)
}
