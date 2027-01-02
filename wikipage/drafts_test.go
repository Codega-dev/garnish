package wikipage

import (
	"bytes"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/garnish/app/wikifs"
	"example.com/garnish/docpage"
	"example.com/garnish/wikipage/wikifake"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/menus"
)

// Edit on the published pages offers the drafts there are, or a new one.
func TestEditOnPublishedPagesAsksForADraft(t *testing.T) {
	r := open(t, setup{})
	r.page("/about.md")
	r.until("Edit", func() bool { return r.visible("wiki-edit") && r.p.draftsIn })
	r.press("wiki-edit")
	if !r.isOpen("wiki-edit-dialog") {
		t.Fatal("no dialog")
	}
	r.press("wiki-edit-ok")
	contains(t, "error", r.text("wiki-edit-error"), "name")
	r.p.input("wiki-edit-name").SetText("Spring cleaning")
	r.press("wiki-edit-ok")
	r.until("the new draft, at the same page", func() bool { return r.p.ref == "spring-cleaning" && r.p.active == "/about.md" })
	r.until("its status", func() bool { return strings.Contains(r.text("wiki-status"), "No errors") })
	if !r.ed().Editable() || r.p.bar.pick.Value() != "spring-cleaning" || r.notice() != "" {
		t.Errorf("editable %v, picker %q, notice %q", r.ed().Editable(), r.p.bar.pick.Value(), r.notice())
	}
	// An existing one.
	r.p.OpenDraft("")
	r.until("the published pages", func() bool { return r.p.ref == "" && r.p.active == "/about.md" })
	r.press("wiki-edit")
	pick := r.widget("wiki-edit-pick").(*inputs.ComboBox)
	pick.SetValue("d1")
	r.p.editPickChanged()
	r.press("wiki-edit-ok")
	r.until("the draft", func() bool { return r.p.ref == "d1" && r.p.active == "/about.md" })
}

// Text that was not saved when its person had to go comes back in its draft, in a page that
// nobody has shown yet. What cannot come back is said, so that whoever has it keeps it.
func TestUnsavedTextComesBackInItsDraft(t *testing.T) {
	r := open(t, setup{})
	r.draft("d1")
	r.page("/about.md")
	r.ed().InsertText(editors.FirstPosition(r.ed().Doc), "Mine. ")
	held := r.p.docs.UnsavedTexts()
	if len(held) != 1 {
		t.Fatalf("held %+v", held)
	}
	r.p.docs.CloseAllEditors()

	var errs []error
	answer := func(err error) { errs = append(errs, err) }
	r.start(setup{early: func(p *Page) {
		p.BringBack("d1", held[0], answer)
		p.BringBack("d2", held[0], answer)
		p.BringBack("d1", docpage.UnsavedText{Path: "/gone.md", Mine: "x"}, answer)
	}})
	r.until("three answers", func() bool { return len(errs) == 3 })
	if r.p.ref != "d1" || !strings.Contains(r.p.docs.EditorAt("/about.md").Source(), "Mine. Who we are.") || !r.p.HasUnsavedChanges() {
		t.Errorf("draft %q, unsaved %v", r.p.ref, r.p.HasUnsavedChanges())
	}
	var ok int
	for _, err := range errs {
		if err == nil {
			ok++
		}
	}
	if ok != 1 {
		t.Errorf("answers %v", errs)
	}
	r.p.docs.CloseAllEditors()
}

func TestADraftThatCannotBeCreated(t *testing.T) {
	r := open(t, setup{})
	r.until("Edit", func() bool { return r.visible("wiki-edit") && r.p.draftsIn })
	r.press("wiki-edit")
	r.p.input("wiki-edit-name").SetText("X")
	stop := r.refuse("draft.create", http.StatusBadGateway, "", "git: no space")
	r.press("wiki-edit-ok")
	r.until("the reason", func() bool { return strings.Contains(r.text("wiki-edit-error"), "no space") })
	if r.p.ref != "" || !r.isOpen("wiki-edit-dialog") {
		t.Error("the dialog closed on a failure")
	}
	stop()
	r.press("wiki-edit-ok")
	r.until("the draft", func() bool { return r.p.ref == "x" })
}

func TestTheBarCountsWhatIsLeft(t *testing.T) {
	r := open(t, setup{srv: func(s *wikifake.Server) {
		d := s.Drafts["d1"]
		d.Errors = 2
		d.Signatures = map[string]any{"needed": true, "waiting": true, "people": 1}
		d.Review = map[string]any{"comments_open": 4, "suggestions": 3}
	}})
	r.draft("d1")
	if got := r.text("wiki-status"); got != "2 errors · 1 signature missing · Suggestions to settle" {
		t.Errorf("status = %q", got)
	}
	if got := strings.Join(New(Options{}).draftStatus(wikifs.Draft{Error: "x"}), ""); got != "Not checked" {
		t.Errorf("an unread draft says %q", got)
	}
	n := 0
	got := strings.Join(New(Options{}).draftStatus(wikifs.Draft{Errors: &n, Signatures: &wikifs.SignatureCounts{Needed: true}, Review: &wikifs.ReviewCounts{Unreadable: 1}}), ", ")
	if got != "No errors, Signed, 1 unreadable review" {
		t.Errorf("status = %q", got)
	}
}

func TestPublish(t *testing.T) {
	r := open(t, setup{})
	r.draft("d1")
	r.page("/about.md")
	r.typeText("New: ")
	r.press("wiki-publish")
	contains(t, "question", r.text("wiki-ask-body"), "unsaved text", "About us")
	r.press("wiki-ask-ok")
	r.sends("d1")
	r.until("the published pages", func() bool { return r.p.ref == "" && r.p.active == "/about.md" })
	src, _ := r.srv.Page("", "about.md")
	contains(t, "published", src, "New: Who we are.")
	contains(t, "shown", r.ed().Source(), "New: Who we are.")
	if got := r.p.docs.OpenPaths(); len(got) != 1 {
		t.Errorf("tabs = %q, want the draft's gone", got)
	}
	r.until("the list without it", func() bool { return len(r.p.drafts) == 0 })
	if len(r.srv.Requests("draft.publish")) != 1 {
		t.Error("published more than once")
	}
}

// Each refusal keeps the draft, says why, and leads to the pages at fault.
func TestRefusedPublishes(t *testing.T) {
	r := open(t, setup{})
	r.draft("d1")
	for _, c := range []struct {
		name string
		body map[string]any
		want string
		rows []string
	}{
		{"invalid", map[string]any{"status": "invalid", "new_errors": []any{map[string]any{"path": "about.md", "message": "This links nowhere."}}}, "1 problem to fix", []string{"About us: This links nowhere."}},
		{"unsigned", map[string]any{"status": "unsigned", "unsigned": []any{map[string]any{"path": "about.md", "missing": []any{"qa@x"}}}}, "1 page still to be signed", []string{"About us: waiting for qa@x"}},
		{"unresolved", map[string]any{"status": "unresolved", "suggestions": []any{map[string]any{"path": "about.md", "count": 2}, map[string]any{"path": "guides/setup.md", "count": 0, "unreadable": true}}},
			"suggested edits", []string{"About us: suggested edits", "Setup guide: its comments and suggestions could not be read, so there may be some"}},
		{"conflict", map[string]any{"status": "conflict", "files": []any{map[string]any{"path": "about.md"}}}, "also changed since", []string{"About us: changed on both sides"}},
		{"change log", map[string]any{"status": "change_log", "change_logs": []any{map[string]any{"title": "Crew book", "page": "guides/_index.md", "pages": []any{"about.md"}}}}, "do not say what changed", []string{"Crew book: About us"}},
		{"moved", map[string]any{"status": "moved"}, "somebody saved to it", nil},
		{"trunk_moved", map[string]any{"status": "trunk_moved"}, "Try again", nil},
	} {
		r.srv.With(func() {
			r.srv.Answer = func(op string, _ map[string]any) (int, any, bool) { return 200, c.body, op == "draft.publish" }
		})
		r.press("wiki-publish")
		r.sends("d1")
		r.until(c.name, func() bool { return strings.Contains(r.notice(), c.want) })
		if got := r.rows("wiki-notice-list"); strings.Join(got, "|") != strings.Join(c.rows, "|") {
			t.Errorf("%s: rows = %q, want %q", c.name, got, c.rows)
		}
		if r.p.ref != "d1" {
			t.Fatalf("%s: the draft was left", c.name)
		}
	}
	// A row opens its page.
	r.srv.With(func() {
		r.srv.Answer = func(op string, _ map[string]any) (int, any, bool) {
			return 200, map[string]any{"status": "unresolved", "suggestions": []any{map[string]any{"path": "about.md", "count": 2}}}, op == "draft.publish"
		}
	})
	r.press("wiki-publish")
	r.sends("d1")
	r.until("the row", func() bool { return len(r.rows("wiki-notice-list")) == 1 })
	r.row(r.widget("wiki-notice-list").(*inputs.Tree), "About us: suggested edits")
	r.showing("/about.md")
	stop := r.refuse("draft.publish", http.StatusBadGateway, "NOT_ALLOWED", "publishers only")
	r.press("wiki-publish")
	r.sends("d1")
	r.until("the refusal", func() bool { return strings.Contains(r.notice(), "publishers only") })
	stop()
	r.action("Close")
	if r.notice() != "" {
		t.Error("Close left the notice")
	}
}

func TestDiscard(t *testing.T) {
	r := open(t, setup{srv: func(s *wikifake.Server) { s.Drafts["d1"].CreatorName = "Ada Moss" }})
	r.draft("d1")
	r.typeText("mine ")
	r.menu("Discard this draft…")
	contains(t, "question", r.text("wiki-ask-body"), "not saved", "cannot be undone")
	r.press("wiki-ask-cancel")
	if len(r.srv.Requests("draft.discard")) != 0 || !r.ed().IsDirty() {
		t.Fatal("Cancel discarded")
	}
	// Somebody else's draft: a publisher is asked again, by name.
	stop := r.refuse("draft.discard", http.StatusBadGateway, "NOT_ALLOWED", "not yours")
	r.menu("Discard this draft…")
	r.press("wiki-ask-ok")
	r.until("the second question", func() bool {
		return r.isOpen("wiki-ask-dialog") && strings.Contains(r.text("wiki-ask-body"), "was made by Ada Moss.")
	})
	stop()
	r.press("wiki-ask-ok")
	r.until("the published pages", func() bool { return r.p.ref == "" && r.p.active != "" })
	if len(r.srv.Requests("draft.discard_any")) != 1 {
		t.Error("the publisher's discard was not used")
	}
}

// Somebody else published the draft that is open here: nothing typed is lost.
func TestADraftThatIsGone(t *testing.T) {
	r := open(t, setup{})
	r.draft("d1")
	r.typeText("mine ")
	r.until("the subscription", func() bool { return r.srv.Subs.Open() == 1 })
	r.srv.With(func() { delete(r.srv.Pages, "d1"); delete(r.srv.Drafts, "d1") })
	r.srv.Subs.Event("wiki.changed", map[string]any{"draft": "d1"})
	r.until("the notice", func() bool { return strings.Contains(r.notice(), "This draft is gone") })
	contains(t, "notice", r.notice(), "unsaved text is still in its tabs")
	contains(t, "text", r.ed().Source(), "mine ")
}

// The server cannot list the pages of a draft that is gone. That it is gone is all the
// person is told.
func TestADraftThatIsGoneIsNoServerError(t *testing.T) {
	r := open(t, setup{})
	r.draft("d1")
	r.until("the subscription", func() bool { return r.srv.Subs.Open() == 1 })
	alert := r.widget("file-browser-alert").(*inputs.NotificationList)
	lists := len(r.srv.Requests("tree"))
	r.srv.With(func() { delete(r.srv.Pages, "d1"); delete(r.srv.Drafts, "d1") })
	r.srv.Subs.Event("wiki.changed", map[string]any{"draft": "d1"})
	gone := "This draft is gone: somebody published or discarded it."
	r.until("the notice", func() bool {
		if n := r.notice(); n != "" && n != gone || alert.Open {
			t.Fatalf("the bar says %q, the alert %q", n, alert.BodyText())
		}
		return r.notice() != ""
	})
	r.quiet(100 * time.Millisecond)
	if r.notice() != gone || alert.Open || len(r.srv.Requests("tree")) == lists {
		t.Errorf("the bar says %q, the alert %q", r.notice(), alert.BodyText())
	}
}

// Another draft can get the id of one that is gone. It has its own name then, and is not
// called gone.
func TestADraftWithTheIDOfOneThatIsGone(t *testing.T) {
	r := open(t, setup{})
	r.draft("d1")
	r.until("the subscription", func() bool { return r.srv.Subs.Open() == 1 })
	pages := maps.Clone(r.srv.Pages["d1"])
	r.srv.With(func() { delete(r.srv.Pages, "d1"); delete(r.srv.Drafts, "d1") })
	r.srv.Subs.Event("wiki.changed", map[string]any{"draft": "d1"})
	r.until("the notice", func() bool { return strings.Contains(r.notice(), "This draft is gone") })
	r.srv.With(func() { r.srv.Pages["d1"] = pages; r.srv.Drafts["d1"] = &wikifake.Draft{Name: "New season"} })
	r.srv.Subs.Event("wiki.changed", map[string]any{"draft": "d1"})
	r.until("the other draft", func() bool { return r.notice() == "" && r.visible("wiki-publish") })
	if pick := r.p.bar.pick; pick.Options()[pick.Selected] != "New season" {
		t.Errorf("the bar calls it %q", pick.Options()[pick.Selected])
	}
}

// A list of pages that cannot be read for another reason is told of once, in the bar, in a
// draft and among the published pages, until it can be read.
func TestTheListOfPagesCannotBeRead(t *testing.T) {
	r := open(t, setup{})
	r.until("the subscription", func() bool { return r.srv.Subs.Open() == 1 })
	alert := r.widget("file-browser-alert").(*inputs.NotificationList)
	for _, draft := range []string{"", "d1"} {
		if draft != "" {
			r.draft(files.Ref(draft))
		}
		stop := r.refuse("tree", http.StatusBadGateway, "", "the disk is full")
		r.srv.Subs.Event("wiki.changed", map[string]any{"draft": draft})
		r.until("the failure", func() bool { return r.notice() == "The list of pages could not be loaded: the disk is full" })
		if alert.Open {
			t.Errorf("the alert says %q too", alert.BodyText())
		}
		stop()
		r.srv.Subs.Event("wiki.changed", map[string]any{"draft": draft})
		r.until("the list", func() bool { return r.notice() == "" })
	}
}

// Somebody else discarded the draft that is open here. It stays in front, under its name,
// with a notice, and the next one that is picked in the bar opens at the first try.
func TestAnotherDraftAfterOneThatIsGone(t *testing.T) {
	r := open(t, setup{srv: func(s *wikifake.Server) {
		s.Pages["d2"] = maps.Clone(s.Pages[""])
		s.Drafts["d2"] = &wikifake.Draft{Name: "New season"}
	}})
	r.draft("d1")
	gone, pick := r.p.draftName("d1"), r.p.bar.pick
	of := []string{"Signatures…", "Changes on this page…", "Changes in this draft…", "Bring in published changes", "Rename this draft…", "Assign this draft…", "Discard this draft…"}
	offers := func(want bool) { // what can be done with the draft
		t.Helper()
		if got := r.visible("wiki-publish"); got != want {
			t.Errorf("Publish is there: %v", got)
		}
		items := r.p.menuItems()
		for _, label := range of {
			if got := slices.ContainsFunc(items, func(it menus.MenuItem) bool { return it.Label == label }); got != want {
				t.Errorf("%q is there: %v", label, got)
			}
		}
	}
	offers(true)
	r.until("the subscription", func() bool { return r.srv.Subs.Open() == 1 })
	r.srv.With(func() { delete(r.srv.Pages, "d1"); delete(r.srv.Drafts, "d1") })
	r.srv.Subs.Event("wiki.changed", map[string]any{"draft": "d1"})
	r.until("the notice", func() bool { return strings.Contains(r.notice(), "This draft is gone") })
	if got := pick.Options()[pick.Selected]; r.p.ref != "d1" || got != gone {
		t.Errorf("in %q, which the bar calls %q, want %q", r.p.ref, got, gone)
	}
	offers(false)
	r.pickOption(pick, "New season")
	r.until("a page", func() bool { return r.p.ref != "d1" && r.p.active != "" })
	if r.p.ref != "d2" || pick.Value() != "d2" || r.notice() != "" {
		t.Errorf("in %q, the box says %q, notice %q", r.p.ref, pick.Value(), r.notice())
	}
	if slices.Contains(pick.Options(), gone) {
		t.Errorf("the draft that is gone is still offered: %q", pick.Options())
	}
	offers(true)
}

// What others do does not close the list a person is choosing a draft from, and a new draft
// gets into it.
func TestTheListOfDraftsStaysOpen(t *testing.T) {
	r := open(t, setup{srv: func(s *wikifake.Server) {
		s.Pages["d2"] = maps.Clone(s.Pages[""])
		s.Drafts["d2"] = &wikifake.Draft{Name: "New season"}
	}})
	r.draft("d1")
	r.until("the subscription", func() bool { return r.srv.Subs.Open() == 1 })
	pick := r.p.bar.pick
	r.still(pick)
	b := pick.Bounds()
	r.clickAt(b.X+b.W/2, b.Y+b.H/2)
	r.key(core.KeyHome)
	r.key(core.KeyArrowDown)
	got := r.p.draftsGot
	r.srv.Subs.Event("wiki.changed", map[string]any{"draft": "d2"})
	r.until("the drafts again", func() bool { return r.p.draftsGot > got })
	r.quiet(100 * time.Millisecond)
	if !pick.Expanded() {
		t.Fatal("the list closed")
	}
	r.key(core.KeyEnter)
	r.until("the draft where the keys were", func() bool { return r.p.ref == "d2" && r.p.active != "" })

	r.srv.With(func() {
		r.srv.Pages["d3"] = maps.Clone(r.srv.Pages[""])
		r.srv.Drafts["d3"] = &wikifake.Draft{Name: "Later"}
	})
	r.srv.Subs.Event("wiki.changed", map[string]any{"draft": "d3"})
	r.until("the new draft", func() bool { return slices.Contains(pick.Options(), "Later") })
}

func signState(canSign bool) map[string]any {
	return map[string]any{"available": true, "draft": "d1", "requested": true, "satisfied": false, "can_sign": canSign, "last_title": "QA lead",
		"status_text": "Waiting for signatures.", "signers_text": "About us: ada@example.com, bob@example.com",
		"signed_text": "Ada, QA lead, 2026-12-21", "waiting_text": "bob@example.com",
		"pages": []any{
			map[string]any{"path": "about.md", "change": "M", "fingerprint": "v1:aa", "can_sign": canSign, "signed": []any{map[string]any{"name": "Ada", "email": "ada@example.com"}}},
			map[string]any{"path": "guides/setup.md", "change": "M", "fingerprint": "v1:bb", "can_sign": false, "signed": []any{}}}}
}

// Without a way to sign in again the state shows, withdrawing and asking work,
// and Sign is off with the reason.
func TestSignaturesWithoutAProof(t *testing.T) {
	r := open(t, setup{srv: func(s *wikifake.Server) { s.Signs = signState(true) }})
	r.draft("d1")
	r.menu("Signatures…")
	r.until("the state", func() bool { return r.visible("wiki-sign-view") })
	contains(t, "waiting", r.text("wiki-signatures-waiting"), "bob@example.com")
	contains(t, "note", r.text("wiki-sign-note"), "sign in again")
	if b := r.widget("wiki-signatures-sign").(*inputs.Button); b.Enabled {
		t.Error("Sign is on")
	}
	r.p.sign() // the command alone does nothing either
	r.press("wiki-signatures-request")
	r.press("wiki-ask-ok")
	r.until("the answer", func() bool { return strings.Contains(r.text("wiki-sign-note"), "Asked for signatures.") })
	r.press("wiki-signatures-withdraw")
	r.press("wiki-ask-ok")
	r.until("the withdrawal", func() bool { return len(r.srv.Requests("sign.withdraw")) == 1 })
	if got := r.srv.Requests("sign.withdraw")[0].Body["page"]; got != "about.md" {
		t.Errorf("withdrew %v", got)
	}
	if len(r.srv.Requests("sign")) != 0 {
		t.Error("something was signed")
	}
}

// Somebody a page names whose account has no name learns that they cannot sign,
// and is never asked to sign in again for it.
func TestAnAccountWithoutANameCannotSign(t *testing.T) {
	proofs := 0
	r := open(t, setup{opts: Options{SigningProof: func(func(string, error)) func() { proofs++; return nil }}, srv: func(s *wikifake.Server) {
		s.Signs = signState(false)
		s.Signs["cannot_sign"] = map[string]any{"reason": "no_name", "message": "your account has no name", "pages": []any{"about.md"}}
	}})
	r.draft("d1")
	r.menu("Signatures…")
	r.until("the state", func() bool { return r.visible("wiki-sign-view") })
	contains(t, "note", r.text("wiki-sign-note"), "You cannot sign “About us”", "no name", "administrator")
	sign := r.widget("wiki-signatures-sign").(*inputs.Button)
	if sign.Enabled || r.visible("wiki-signatures-title") {
		t.Error("the dialog offers to sign")
	}
	r.tap("wiki-signatures-sign")
	r.p.sign()
	if proofs != 0 || r.isOpen("wiki-ask-dialog") || len(r.srv.Requests("sign")) != 0 {
		t.Error("the person was asked to sign in again")
	}
	// Another reason is told in the server's words; nobody waits for them: nothing is.
	c := &wikifs.CannotSign{Reason: "other", Message: "the moon is full", Pages: []string{"/about.md"}}
	contains(t, "another reason", r.p.cannotSign(wikifs.SignatureState{CannotSign: c}), "the moon is full")
	c.Pages = nil
	if got := r.p.cannotSign(wikifs.SignatureState{CannotSign: c}); got != "" {
		t.Errorf("with nothing to sign: %q", got)
	}
}

// prover is a host whose person signs in again when the test says so.
type prover struct {
	done    []func(string, error) // one for each time it was asked
	stopped int
}

func (h *prover) options() Options {
	return Options{SigningProof: func(done func(string, error)) func() {
		h.done = append(h.done, done)
		return func() { h.stopped++ }
	}}
}

// signatures opens the dialog about a draft that waits for the person.
func (r *rig) signatures() {
	r.Helper()
	r.draft("d1")
	r.menu("Signatures…")
	r.until("the state", func() bool { return r.visible("wiki-sign-view") })
}

// signs presses Sign and answers the question.
func (r *rig) signs() {
	r.Helper()
	r.press("wiki-signatures-sign")
	r.press("wiki-ask-ok")
}

func (r *rig) said(want string) {
	r.Helper()
	r.until("the words "+want, func() bool { return strings.Contains(r.text("wiki-sign-note"), want) })
}

// With one, pressing Sign asks, fetches a proof for that call, sends exactly
// the caller's pages, and keeps nothing.
func TestSigningTakesAFreshProofEachTime(t *testing.T) {
	host := &prover{}
	r := open(t, setup{srv: func(s *wikifake.Server) { s.Signs = signState(true) }, opts: host.options()})
	r.signatures()
	r.press("wiki-signatures-sign")
	contains(t, "question", r.text("wiki-ask-body"), "QA lead", "About us")
	if strings.Contains(r.text("wiki-ask-body"), "Setup") {
		t.Error("the question names a page that is not this person's to sign")
	}
	r.press("wiki-ask-cancel")
	if len(host.done) != 0 || len(r.srv.Requests("sign")) != 0 {
		t.Fatal("a proof was fetched before the person confirmed, or Cancel signed")
	}
	for i := 1; i <= 2; i++ {
		r.signs()
		if len(host.done) != i {
			t.Fatalf("%d proofs asked for, want %d", len(host.done), i)
		}
		contains(t, "note", r.text("wiki-sign-note"), "Sign in again in the window")
		go host.done[i-1]("proof-"+itoa(i), nil) // it comes from another goroutine
		r.said("You signed 1 page.")
		reqs := r.srv.Requests("sign")
		if len(reqs) != i {
			t.Fatalf("%d calls, want %d", len(reqs), i)
		}
		if got := reqs[i-1].Header.Get(wikifs.SigningHeader); got != "proof-"+itoa(i) {
			t.Errorf("call %d carried %q", i, got)
		}
		pages, _ := reqs[i-1].Body["pages"].([]any)
		if len(pages) != 1 || pages[0].(map[string]any)["fingerprint"] != "v1:aa" || reqs[i-1].Body["title"] != "QA lead" {
			t.Errorf("signed %v", reqs[i-1].Body)
		}
	}
	r.signs()
	host.done[2]("", errors.New("the browser blocked the window"))
	r.said("Nothing was signed: the browser blocked the window.")
	if len(r.srv.Requests("sign")) != 2 {
		t.Error("signed without a proof")
	}
	stop := r.refuse("sign", http.StatusForbidden, "SIGNING_PROOF_EXPIRED", "the signing proof has expired")
	defer stop()
	r.signs()
	host.done[3]("proof-4", nil)
	r.said("Nothing was signed: too much time went by")
}

// After a signature the state is read again. Until it is there a press would be
// about what has just changed, and the screen moves under the pointer when it comes:
// the commands are off.
func TestTheSignaturesWaitUntilTheyAreReadAgain(t *testing.T) {
	host := &prover{}
	r := open(t, setup{srv: func(s *wikifake.Server) { s.Signs = signState(true) }, opts: host.options()})
	r.signatures()
	r.signs()
	r.tap("wiki-signatures-sign") // not twice either
	read, reads := make(chan struct{}), len(r.srv.Requests("signatures.state"))
	r.srv.With(func() {
		r.srv.Hold = func(op string, _ map[string]any) {
			if op == "signatures.state" {
				<-read
			}
		}
	})
	host.done[0]("proof-1", nil)
	r.until("the state to be asked for", func() bool { return len(r.srv.Requests("signatures.state")) > reads })
	contains(t, "note", r.text("wiki-sign-note"), "You signed 1 page.")
	for _, id := range []string{"wiki-signatures-sign", "wiki-signatures-withdraw", "wiki-signatures-request"} {
		if r.widget(id).(*inputs.Button).Enabled {
			t.Errorf("%s looks as if a press did something", id)
		}
		r.tap(id)
		if r.isOpen("wiki-ask-dialog") {
			t.Errorf("%s runs on the old state", id)
			r.press("wiki-ask-cancel")
		}
	}
	r.p.sign()
	r.p.withdraw()
	r.p.requestSignatures()
	if r.isOpen("wiki-ask-dialog") {
		t.Error("a command runs on the old state")
	}
	close(read)
	r.said("You signed 1 page.")
	r.signs()
	if len(host.done) != 2 {
		t.Errorf("%d proofs were asked for, want 2", len(host.done))
	}
}

// The person can give up waiting, and what comes after that is dropped.
func TestStopWaitingForTheSignIn(t *testing.T) {
	host := &prover{}
	r := open(t, setup{srv: func(s *wikifake.Server) { s.Signs = signState(true) }, opts: host.options()})
	r.signatures()
	if r.visible("wiki-sign-stop") {
		t.Error("there is something to stop before Sign")
	}
	r.signs()
	r.press("wiki-sign-stop")
	r.said("Nothing was signed.")
	host.done[0]("late", nil)
	r.signs() // it can start again
	if host.stopped != 1 || len(r.srv.Requests("sign")) != 0 {
		t.Errorf("stopped %d times, signed %d", host.stopped, len(r.srv.Requests("sign")))
	}
	// Another server or person ends it too.
	r.p.Retarget(Binding{Endpoint: r.srv.Endpoint(), Token: wikifake.Token, Viewer: Viewer{ID: "u2"}})
	host.done[1]("theirs", nil)
	r.quiet(50 * time.Millisecond)
	if host.stopped != 2 || len(r.srv.Requests("sign")) != 0 {
		t.Errorf("somebody else's signature: stopped %d times, signed %d", host.stopped, len(r.srv.Requests("sign")))
	}
}

// With the dialog closed a message says how the signature ended.
func TestSigningGoesOnWithTheDialogClosed(t *testing.T) {
	host := &prover{}
	r := open(t, setup{srv: func(s *wikifake.Server) { s.Signs = signState(true) }, opts: host.options()})
	r.signatures()
	r.signs()
	r.press("wiki-sign-close")
	host.done[0]("proof-1", nil)
	r.until("the message", func() bool { return r.note("wiki-sign").Text == "You signed 1 page." })
	r.menu("Signatures…")
	r.until("Sign to be on", func() bool { return r.widget("wiki-signatures-sign").(*inputs.Button).Enabled })
}

// servedStub is a host's drawing of one of the plugin's screens.
type servedStub struct {
	*core.BaseWidget
	rows []map[string]any
}

func (s *servedStub) SetRow(row map[string]any) { s.rows = append(s.rows, row) }

// A host that can draw the plugin's screen with the signatures gets its source and the
// commands; one that refuses it gets the page's own.
func TestServedViews(t *testing.T) {
	for _, source := range []string{"package views", "bad"} {
		stub := &servedStub{BaseWidget: core.NewBaseWidget("served")}
		var commands map[string]func()
		r := open(t, setup{
			srv: func(s *wikifake.Server) {
				s.Views = []map[string]string{{"kind": "signatures", "source": source}}
				s.Signs = signState(true)
			},
			opts: Options{ServedView: func(kind, source string, c map[string]func()) (ServedView, error) {
				if source == "bad" {
					return nil, http.ErrNotSupported
				}
				commands = c
				return stub, nil
			}}})
		r.draft("d1")
		r.menu("Signatures…")
		if source == "bad" {
			r.until("the page's own screen", func() bool { return r.p.lookup("wiki-signatures-sign") != nil })
			continue
		}
		r.until("the row", func() bool { return len(stub.rows) > 0 })
		if stub.rows[0]["draft"] != "d1" || len(commands) == 0 {
			t.Errorf("row %v, commands %v", stub.rows[0], commands)
		}
	}
}

// Two lists are on their way and the older answer comes last: it changes nothing.
func TestAnOvertakenListOfDraftsIsDropped(t *testing.T) {
	r := open(t, setup{})
	r.draft("d1")
	first, held := make(chan struct{}), true
	r.srv.With(func() {
		r.srv.Hold = func(op string, _ map[string]any) {
			wait := false
			r.srv.With(func() { wait = held && op == "drafts.list"; held = held && !wait })
			if wait {
				<-first
			}
		}
	})
	asked := len(r.srv.Requests("drafts.list"))
	r.p.loadDrafts()
	r.until("the first question", func() bool { return len(r.srv.Requests("drafts.list")) == asked+1 })
	r.srv.With(func() { r.srv.Drafts["d1"].Errors = 3 })
	r.p.loadDrafts()
	r.until("the second answer", func() bool { return r.text("wiki-status") == "3 errors" })
	close(first)
	r.quiet(100 * time.Millisecond)
	if got := r.text("wiki-status"); got != "3 errors" {
		t.Errorf("the older answer won: %q", got)
	}
}

// A draft that somebody opens by its link has all its commands before the list of drafts is
// there, which can take a while.
func TestTheMenuOfADraftDoesNotWaitForTheList(t *testing.T) {
	list := make(chan struct{})
	r := open(t, setup{srv: func(s *wikifake.Server) {
		s.Hold = func(op string, _ map[string]any) {
			if op == "drafts.list" {
				<-list
			}
		}
	}})
	t.Cleanup(func() { close(list) })
	r.p.OpenHref("/guides/setup?draft=d1")
	r.until("the page in the draft", func() bool { return r.p.ref == "d1" && r.p.active == "/guides/setup.md" })
	r.menu("Changes in this draft…")
	r.menu("Bring in published changes")
	r.until("the published changes", func() bool { return len(r.srv.Requests("draft.sync")) == 1 })
}

// Times show in the person's zone, whatever zone the server wrote them in.
func TestTimes(t *testing.T) {
	was := zone
	zone = time.FixedZone("here", 2*3600)
	t.Cleanup(func() { zone = was })
	for in, want := range map[string]string{
		"2026-12-25T22:37:38Z":      "2026-12-26 00:37",
		"2026-12-25T18:39:53-04:00": "2026-12-26 00:39",
		"yesterday":                 "yesterday",
		"":                          "",
	} {
		if got := shortTime(in); got != want {
			t.Errorf("%q shows as %q, want %q", in, got, want)
		}
	}
}

// The bar shows the name of the draft that is open, not of the one before it.
func TestTheBarNamesTheDraft(t *testing.T) {
	r := open(t, setup{srv: func(s *wikifake.Server) {
		s.Pages["d0"] = maps.Clone(s.Pages[""])
		s.Drafts["d0"] = &wikifake.Draft{Name: "New season"}
	}})
	name := func() []byte {
		r.frame()
		surf := canvas.NewCPUSurface(r.w, r.h)
		r.mw.DrawSurface(surf)
		b := r.p.bar.pick.Bounds()
		var out []byte
		for y := b.Y; y < b.Y+b.H; y++ {
			out = append(out, surf.Image().Pix[surf.Image().PixOffset(b.X, y):surf.Image().PixOffset(b.X+b.W, y)]...)
		}
		return out
	}
	r.draft("d0")
	before := name()
	r.p.sendPublish("d0", wikifs.PublishOptions{})
	r.until("the published pages", func() bool { return r.p.ref == "" && r.p.active != "" && len(r.p.drafts) == 1 })
	name()
	r.draft("d1") // in the same place of the list
	if bytes.Equal(name(), before) {
		t.Error("the bar still names the draft that was published")
	}
}
