package wikipage

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"example.com/garnish/internal/testwait"
	"example.com/garnish/internal/wikifake"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
)

func access(read, edit, publish bool) func(*wikifake.Server) {
	return func(s *wikifake.Server) { s.Access = map[string]any{"read": read, "edit": edit, "publish": publish} }
}

// The page opens on the front page of the published wiki.
func TestOpensTheFrontPage(t *testing.T) {
	r := open(t, setup{})
	r.showing("/_index.md")
	r.until("the title", func() bool { return r.p.PageTitle("/_index.md") == "Welcome" })
	if r.ed().Editable() || r.p.docs.Editable() {
		t.Error("the published page can be edited")
	}
	if r.p.Draft() != "" {
		t.Errorf("draft = %q", r.p.Draft())
	}
}

// Nothing is asked of the server before the page is shown.
func TestAsksNothingBeforeItIsShown(t *testing.T) {
	srv := wikifake.New(site())
	defer srv.Close()
	p := New(Options{})
	p.Wire(Binding{Endpoint: srv.Endpoint(), Token: wikifake.Token})
	defer core.FireUnmount(p)
	testwait.StaysDo(t, 50*time.Millisecond, "nothing asked", func() {}, func() bool {
		return len(srv.Requests("tree"))+len(srv.Requests("page")) == 0
	})
	for _, op := range []string{"access", "tree", "drafts.list", "page", "query"} {
		if n := len(srv.Requests(op)); n != 0 {
			t.Errorf("%d calls of %s", n, op)
		}
	}
}

func editingChrome(r *rig) []string {
	var out []string
	fe := r.p.docs.Explorer()
	for name, on := range map[string]bool{
		"Edit":            r.visible("wiki-edit"),
		"Publish":         r.visible("wiki-publish"),
		"explorer rename": fe.OnRename != nil,
		"explorer new":    fe.OnNewFile != nil,
		"explorer delete": fe.OnDelete != nil,
		"toolbar":         core.FindByID(r.p, "editor-"+r.p.active+"-toolbar").Base().IsVisible(),
		"page settings":   core.FindByID(r.p, "editor-"+r.p.active+"-meta").Base().IsVisible(),
	} {
		if on {
			out = append(out, name)
		}
	}
	for _, it := range r.p.menuItems() {
		switch it.Label {
		case "New page…", "Save all", "New draft…", "Discard this draft…":
			out = append(out, it.Label)
		}
	}
	return out
}

func TestAReaderSeesNoEditing(t *testing.T) {
	r := open(t, setup{srv: access(true, false, false)})
	r.showing("/_index.md")
	r.until("the rights", func() bool { return r.p.accessIn })
	if got := editingChrome(r); len(got) != 0 {
		t.Errorf("a reader sees %q", got)
	}
	contains(t, "status", r.text("wiki-status"), "Read only")
	// A draft can be read, and still not edited.
	r.draft("d1")
	if got := editingChrome(r); len(got) != 0 || r.ed().Editable() {
		t.Errorf("in a draft a reader sees %q", got)
	}
}

func TestAnEditorWhoMayNotPublish(t *testing.T) {
	r := open(t, setup{srv: access(true, true, false)})
	r.draft("d1")
	if r.visible("wiki-publish") {
		t.Error("Publish shows")
	}
	if !r.ed().Editable() || !r.visible("editor-/_index.md-toolbar") || !r.visible("editor-/_index.md-meta") {
		t.Error("the draft cannot be edited")
	}
}

// When the rights cannot be read the page is read only and says why, and
// asking again gives them.
func TestUnknownRightsAreReadOnly(t *testing.T) {
	r := open(t, setup{srv: func(s *wikifake.Server) {
		s.Answer = func(op string, _ map[string]any) (int, any, bool) {
			return http.StatusBadGateway, map[string]string{"code": "", "message": "roles are resting"}, op == "access"
		}
	}})
	r.showing("/_index.md")
	r.until("the reason", func() bool { return r.notice() != "" })
	contains(t, "notice", r.notice(), "only read", "roles are resting")
	if got := editingChrome(r); len(got) != 0 {
		t.Errorf("shows %q", got)
	}
	r.srv.With(func() { r.srv.Answer = nil })
	r.action("Try again")
	r.until("Edit", func() bool { return r.visible("wiki-edit") })
	if r.notice() != "" {
		t.Errorf("notice = %q", r.notice())
	}
}

// The rights are advice: a refusal by the server shows as one.
func TestAServerRefusalShows(t *testing.T) {
	r := open(t, setup{})
	r.draft("d1")
	r.typeText("mine ")
	r.srv.With(func() {
		r.srv.Answer = func(op string, _ map[string]any) (int, any, bool) {
			return http.StatusBadGateway, map[string]string{"code": "NOT_ALLOWED", "message": "you may not"}, op == "save_many"
		}
	})
	r.p.SaveAll()
	r.until("the refusal", func() bool { return r.notice() != "" })
	contains(t, "notice", r.notice(), "Not saved", "does not allow it", "you may not")
	if !r.ed().IsDirty() {
		t.Error("the text reads as saved")
	}
}

// Everything that names a draft changes together.
func TestADraftIsShownReadAndWrittenTogether(t *testing.T) {
	r := open(t, setup{srv: func(s *wikifake.Server) {
		s.Pages["d1"]["guides/setup.md"] = doc("Setup in the draft", "Draft text.")
	}})
	r.showing("/_index.md")
	r.page("/guides/setup.md")
	contains(t, "published text", r.ed().Source(), "Do this first.")
	r.p.OpenDraft("d1")
	r.until("the draft's text", func() bool { ed := r.p.docs.EditorAt("/guides/setup.md"); return ed != nil && r.p.active != "" })
	contains(t, "draft text", r.ed().Source(), "Draft text.")
	if r.p.view.Ref() != "d1" || r.p.wiki.Draft() != "d1" || r.p.channel("/a.md") != "doc.wiki.d1/a.md" {
		t.Errorf("view %q, writes %q, channel %q", r.p.view.Ref(), r.p.wiki.Draft(), r.p.channel("/a.md"))
	}
	r.until("the draft's titles", func() bool { return r.p.PageTitle("/guides/setup.md") == "Setup in the draft" })
	r.typeText("New. ")
	r.p.SaveAll()
	r.until("the save", func() bool { return !r.ed().IsDirty() })
	if src, _ := r.srv.Page("d1", "guides/setup.md"); !strings.Contains(src, "New. ") {
		t.Errorf("draft holds %q", src)
	}
	if src, _ := r.srv.Page("", "guides/setup.md"); strings.Contains(src, "New. ") {
		t.Error("the published page changed")
	}
}

func TestChannelsNameOneDocument(t *testing.T) {
	seen := map[string]string{}
	for _, c := range []struct{ ref, path string }{
		{"a", "/b/c.md"}, {"a/b", "/c.md"}, {"a%2Fb", "/c.md"}, {"", "/a/b/c.md"}, {"a", "/c.md"},
	} {
		name := channelFor(files.Ref(c.ref), c.path)
		if was, twice := seen[name]; twice {
			t.Errorf("%q names both %s and %v", name, was, c)
		}
		seen[name] = c.ref + " " + c.path
	}
}

// The picker switches drafts; unsaved text is asked about first.
func TestSwitchingDraftsAsksAboutUnsavedText(t *testing.T) {
	r := open(t, setup{})
	r.draft("d1")
	r.typeText("mine ")
	leave := func() {
		r.p.bar.pick.SetValue(publishedPick)
		r.p.bar.picked(inputs.ComboChangeEvent{})
		r.frame()
		if !r.isOpen("wiki-ask-dialog") {
			t.Fatal("no question")
		}
	}
	leave()
	contains(t, "question", r.text("wiki-ask-body"), "Welcome")
	r.press("wiki-ask-cancel")
	if r.p.ref != "d1" || !r.ed().IsDirty() || r.p.bar.pick.Value() != "d1" {
		t.Error("Cancel left the draft")
	}
	// A save that fails keeps everything.
	r.srv.With(func() {
		r.srv.Answer = func(op string, _ map[string]any) (int, any, bool) {
			return http.StatusBadGateway, map[string]string{"message": "disk full"}, op == "save_many"
		}
	})
	leave()
	r.press("wiki-ask-ok")
	r.until("the failure", func() bool { return r.notice() != "" })
	contains(t, "notice", r.notice(), "disk full")
	if r.p.ref != "d1" || !r.ed().IsDirty() {
		t.Fatal("the draft was left although the save failed")
	}
	r.srv.With(func() { r.srv.Answer = nil })
	leave()
	r.press("wiki-ask-ok")
	r.until("the published pages", func() bool { return r.p.ref == "" })
	if src, _ := r.srv.Page("d1", "_index.md"); !strings.Contains(src, "mine ") {
		t.Error("the text was not saved before leaving")
	}
	r.draft("d1")
	r.typeText("dropped ")
	leave()
	r.press("wiki-ask-other")
	r.until("the published pages", func() bool { return r.p.ref == "" })
	if src, _ := r.srv.Page("d1", "_index.md"); strings.Contains(src, "dropped") {
		t.Error("discarded text was saved")
	}
}
