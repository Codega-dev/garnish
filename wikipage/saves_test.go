package wikipage

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"example.com/garnish/app/notify"
	"example.com/garnish/wikipage/wikifake"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
)

// refuse answers one handler with a failure until the returned func runs.
func (r *rig) refuse(op string, status int, code, message string) (stop func()) {
	r.srv.With(func() {
		r.srv.Answer = func(o string, _ map[string]any) (int, any, bool) {
			return status, map[string]string{"code": code, "message": message}, o == op
		}
	})
	return func() { r.srv.With(func() { r.srv.Answer = nil }) }
}

func quiet(s *wikifake.Server) { s.Quiet = true }

// Save sends every page in one change.
func TestSaveAllIsOneChange(t *testing.T) {
	r := open(t, setup{})
	r.draft("d1")
	r.typeText("one ")
	r.page("/about.md")
	r.typeText("two ")
	r.menu("Save all")
	r.until("the save", func() bool { return !r.p.HasUnsavedChanges() })
	if n := len(r.srv.Requests("save_many")); n != 1 {
		t.Errorf("%d saves, want 1", n)
	}
	about, _ := r.srv.Page("d1", "about.md")
	contains(t, "about.md", about, "two Who we are.")
	if n := r.note("save:/about.md"); n.Kind != notify.Success {
		t.Errorf("note = %+v", n)
	}
	// The page's own Save button goes the same way.
	r.typeText("three ")
	r.p.docs.SavePath("/about.md")
	r.until("the save", func() bool { return !r.p.HasUnsavedChanges() })
	if n := len(r.srv.Requests("save_many")); n != 2 {
		t.Errorf("%d saves, want 2", n)
	}
}

// Somebody saved the page first: the text stays, and merging brings the other
// side in where the two do not meet.
func TestAStaleSaveMerges(t *testing.T) {
	r := open(t, setup{srv: quiet})
	r.draft("d1")
	r.page("/guides/setup.md")
	r.typeText("Mine: ")
	r.srv.Put("d1", "guides/setup.md", doc("Setup guide", "Do this first.\n\n## Next steps\n\nTheirs. Read [about us](/about/)."))
	r.p.SaveAll()
	r.until("the notice", func() bool { return r.notice() != "" })
	contains(t, "notice", r.notice(), "Not saved", "Somebody else changed this page", "Your text is still here")
	contains(t, "text", r.ed().Source(), "Mine: Do this first.")
	r.action("Merge their changes")
	r.until("the merge", func() bool { return r.notice() == "" })
	contains(t, "merged", r.ed().Source(), "Mine: Do this first.", "Theirs. Read")
	if !r.ed().IsDirty() {
		t.Error("the merge reads as saved")
	}
	r.p.SaveAll()
	r.until("the save", func() bool { return !r.p.HasUnsavedChanges() })
	src, _ := r.srv.Page("d1", "guides/setup.md")
	contains(t, "saved", src, "Mine: Do this first.", "Theirs. Read")
}

// Where both changed the same place, saving waits until each is settled.
func TestAClashHoldsTheSaveUntilItIsSettled(t *testing.T) {
	r := open(t, setup{srv: quiet})
	r.draft("d1")
	r.page("/about.md")
	r.typeText("Mine: ")
	r.srv.Put("d1", "about.md", doc("About us", "Who they are."))
	r.p.SaveAll()
	r.until("the notice", func() bool { return r.notice() != "" })
	r.action("Merge their changes")
	r.until("the clash", func() bool { return strings.Contains(r.notice(), "both changed") })
	if r.ed().UnresolvedClashes() == 0 {
		t.Fatal("no clash to settle")
	}
	before := len(r.srv.Requests("save_many"))
	r.p.SaveAll()
	r.p.docs.SavePath("/about.md")
	r.quiet(100 * time.Millisecond)
	if n := len(r.srv.Requests("save_many")); n != before {
		t.Fatal("a page with an open clash was sent")
	}
	contains(t, "note", r.note("save:/about.md").Text, "settle")
	r.action("Take theirs here")
	r.until("the notice to go", func() bool { return r.notice() == "" })
	r.p.SaveAll()
	r.until("the save", func() bool { return !r.p.HasUnsavedChanges() })
	src, _ := r.srv.Page("d1", "about.md")
	contains(t, "saved", src, "Who they are.")
	if strings.Contains(src, "Mine") {
		t.Errorf("saved %q, want theirs alone", src)
	}
}

// Keeping mine drops their text, and a clash in the page settings is settled
// there.
func TestKeepingMyTextAndSettings(t *testing.T) {
	r := open(t, setup{srv: quiet})
	r.draft("d1")
	r.page("/about.md")
	r.typeText("Mine: ")
	r.ed().SetMetaValue("title", editors.MetaValue{Kind: editors.MetaString, Str: "My title"})
	r.srv.Put("d1", "about.md", doc("Their title", "Who they are."))
	r.p.SaveAll()
	r.until("the notice", func() bool { return r.notice() != "" })
	r.action("Merge their changes")
	r.until("the clash", func() bool { return strings.Contains(r.notice(), "2 places") })
	r.action("Keep mine here")
	r.until("the settings", func() bool { return strings.Contains(r.notice(), "1 place.") && len(r.rows("wiki-notice-list")) == 1 })
	contains(t, "row", r.rows("wiki-notice-list")[0], "Title: ", "Their title")
	r.action("Keep my page settings")
	r.until("the notice to go", func() bool { return r.notice() == "" })
	r.p.SaveAll()
	r.until("the save", func() bool { return !r.p.HasUnsavedChanges() })
	src, _ := r.srv.Page("d1", "about.md")
	contains(t, "saved", src, `"My title"`, "Mine: Who we are.")
}

func TestReloadDropsTheTextOnlyWhenAsked(t *testing.T) {
	r := open(t, setup{srv: quiet})
	r.draft("d1")
	r.page("/about.md")
	r.typeText("Mine: ")
	r.srv.Put("d1", "about.md", doc("About us", "Theirs."))
	r.p.SaveAll()
	r.until("the notice", func() bool { return r.notice() != "" })
	r.action("Drop my text and show theirs")
	r.press("wiki-ask-cancel")
	contains(t, "text", r.ed().Source(), "Mine: ")
	r.action("Drop my text and show theirs")
	r.press("wiki-ask-ok")
	r.until("their text", func() bool {
		ed := r.p.docs.EditorAt("/about.md")
		return ed != nil && strings.Contains(ed.Source(), "Theirs.")
	})
	if r.ed().IsDirty() || r.notice() != "" {
		t.Errorf("dirty %v, notice %q", r.ed().IsDirty(), r.notice())
	}
}

// The page was deleted meanwhile: the text can become a new page.
func TestSavingADeletedPage(t *testing.T) {
	r := open(t, setup{srv: quiet})
	r.draft("d1")
	r.page("/about.md")
	r.typeText("Mine: ")
	r.srv.With(func() { delete(r.srv.Pages["d1"], "about.md") })
	r.p.SaveAll()
	r.until("the notice", func() bool { return r.notice() != "" })
	contains(t, "notice", r.notice(), "deleted in the draft")
	r.action("Save it as a new page")
	r.until("the save", func() bool { return !r.p.HasUnsavedChanges() })
	src, _ := r.srv.Page("d1", "about.md")
	contains(t, "saved", src, "Mine: Who we are.")
	if r.notice() != "" {
		t.Errorf("notice = %q", r.notice())
	}
}

// A save that would add errors shows them, on the page and with their number.
func TestAnInvalidSaveShowsItsFindings(t *testing.T) {
	r := open(t, setup{})
	r.draft("d1")
	r.page("/about.md")
	r.typeText("See ")
	ed := r.ed()
	ed.Reload(strings.Replace(ed.Source(), "Who we are.", "See [the tols](/guides/tols/) and [more](/nowhere/).", 1))
	ed.MarkSavedAs(doc("About us", "Who we are."))
	r.p.SaveAll()
	r.until("the notice", func() bool { return r.notice() != "" })
	contains(t, "notice", r.notice(), "2 problems to fix first", "your text is still here")
	if rows := r.rows("wiki-notice-list"); len(rows) != 2 || !strings.Contains(rows[0], "/guides/tols/") {
		t.Errorf("findings = %q", rows)
	}
	if !ed.IsDirty() {
		t.Error("the text reads as saved")
	}
	r.until("the count beside the page", func() bool { return r.p.bar.pill.Errors() == 2 })
}

func TestOtherFailuresKeepTheText(t *testing.T) {
	r := open(t, setup{})
	r.draft("d1")
	r.typeText("mine ")
	for _, c := range []struct {
		status     int
		code, text string
		want       string
	}{
		{http.StatusBadGateway, "HANDLER_ERROR", "git: disk full", "disk full"},
		{http.StatusServiceUnavailable, "", "", "not running"},
	} {
		stop := r.refuse("save_many", c.status, c.code, c.text)
		r.p.SaveAll()
		r.until("the notice", func() bool { return strings.Contains(r.notice(), c.want) })
		if !r.ed().IsDirty() {
			t.Fatalf("%s: the text reads as saved", c.want)
		}
		stop()
	}
	r.srv.With(func() {
		r.srv.Answer = func(op string, _ map[string]any) (int, any, bool) {
			return 200, map[string]any{"status": "moved", "draft": "d1", "head": "h2"}, op == "save_many"
		}
	})
	r.p.SaveAll()
	r.until("the notice", func() bool { return strings.Contains(r.notice(), "at the same moment") })
	r.srv.With(func() { r.srv.Answer = nil })
	r.action("Save again")
	r.until("the save", func() bool { return !r.p.HasUnsavedChanges() })
	if r.notice() != "" {
		t.Errorf("notice = %q", r.notice())
	}
}

// Text typed while a save is out stays unsaved.
func TestTextTypedDuringASaveStaysUnsaved(t *testing.T) {
	r := open(t, setup{})
	r.draft("d1")
	r.typeText("one ")
	reached, release := make(chan struct{}, 9), make(chan struct{})
	r.srv.With(func() {
		r.srv.Hold = func(op string, _ map[string]any) {
			if op == "save_many" {
				reached <- struct{}{}
				<-release
			}
		}
	})
	r.p.docs.SavePath("/_index.md")
	<-reached
	r.typeText("two ")
	close(release)
	r.until("the save", func() bool { return r.note("save:/_index.md").Kind == notify.Success })
	r.quiet(100 * time.Millisecond)
	if !r.ed().IsDirty() || r.notice() != "" {
		t.Errorf("dirty %v, notice %q", r.ed().IsDirty(), r.notice())
	}
}

// Another person's save reaches an open page: it reloads when nothing was typed
// here, and says so when something was.
func TestOthersSavesReachOpenPages(t *testing.T) {
	r := open(t, setup{})
	r.draft("d1")
	r.page("/about.md")
	r.until("the subscription", func() bool { return r.srv.Subs.Open() == 1 })
	r.srv.Put("d1", "about.md", doc("About us", "Their text."))
	r.until("their text", func() bool { return strings.Contains(r.ed().Source(), "Their text.") })
	if r.ed().IsDirty() {
		t.Error("a reload reads as unsaved")
	}
	r.typeText("Mine: ")
	r.srv.Put("d1", "about.md", doc("About us", "Their text. More."))
	r.until("the notice", func() bool { return strings.Contains(r.notice(), "Somebody else changed") })
	contains(t, "text", r.ed().Source(), "Mine: Their text.")
	// Another draft's change is no news here.
	r.action("Merge their changes")
	r.until("the merge", func() bool { return r.notice() == "" || strings.Contains(r.notice(), "both changed") })
}

// A click on a finding puts the caret at it, ready to type.
func TestAFindingLeadsToItsPlace(t *testing.T) {
	r := open(t, setup{})
	r.draft("d1")
	r.page("/about.md")
	ed := r.ed()
	ed.SetSource(doc("About us", "See [more](/nowhere/)."))
	r.p.SaveAll()
	r.until("the findings", func() bool { return r.notice() != "" && r.p.bar.pill.Errors() == 1 })
	rows := r.rows("wiki-notice-list")
	r.row(r.widget("wiki-notice-list").(*inputs.Tree), rows[0])
	r.in.Type("x")
	r.frame()
	if !strings.Contains(ed.Source(), "x") {
		t.Errorf("typed after the click, the page is %q", ed.Source())
	}
}
