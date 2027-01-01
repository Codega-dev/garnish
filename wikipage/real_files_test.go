//go:build wikireal

package wikipage

import (
	"net/http"
	"slices"
	"strings"
	"time"

	"example.com/garnish/app/wikifs"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// linksToFiles has Rita follow links to files that are no pages.
func (s *story) linksToFiles() {
	const pdf = "%PDF-1.4 high water at noon\n"
	r := s.rita
	together(r)
	s.srv.Push("guides/tide table.pdf", pdf)
	r.until("the wiki to have what was pushed", func() bool {
		var at struct{ URL string }
		code, _ := s.srv.Call("rita", "data.read", map[string]any{"path": "guides/tide table.pdf"}, &at)
		return code == http.StatusOK && at.URL != ""
	})
	r.chooseDraft("", "/guides/setup.md")
	saved := map[string]string{}
	r.p.opts.SaveFile = func(name string, data []byte, done func(error)) { saved[name] = string(data); done(nil) }
	r.p.followLink("/guides/setup.md", core.ClassifyLink("tide%20table.pdf"))
	r.until("the PDF", func() bool { return saved["tide table.pdf"] == pdf })
	r.p.followLink("/guides/setup.md", core.ClassifyLink("images/pier.png"))
	r.until("the picture", func() bool { return strings.HasPrefix(saved["pier.png"], "\x89PNG") })
	if r.p.active != "/guides/setup.md" || r.notice() != "" {
		s.Errorf("%s is in front and says %q", r.p.active, r.notice())
	}
	r.p.followLink("/guides/setup.md", core.ClassifyLink("none.pdf"))
	r.until("the word about it", func() bool { return strings.Contains(r.notice(), "There is no file at /guides/none.pdf") })
	r.page("/guides/setup.md")
}

// discards has Eli throw his draft away.
func (s *story) discards() {
	s.Helper()
	r := s.eli
	r.pick("Discard this draft…")
	r.press("wiki-ask-ok")
	r.until("the published pages", func() bool { return r.p.ref == "" && r.p.active != "" })
	s.draft = ""
}

// restoresAPage has Eli delete a page and take that back.
func (s *story) restoresAPage() {
	r := s.eli
	together(r)
	r.chooseDraft("", "/guides/setup.md") // his draft is gone
	s.newDraft("Without the old one", "/old.md")
	draft := string(s.draft)
	was, _ := s.srv.Source(draft, "old.md")
	_ = r.p.deleteEntries([]files.FileEntry{{Path: "/old.md", Name: "old.md", Label: r.p.PageTitle("/old.md")}})
	r.until("a question or the end", func() bool {
		return r.isOpen("wiki-ask-dialog") || strings.Contains(r.notice(), "is deleted in this draft")
	})
	if r.isOpen("wiki-ask-dialog") {
		r.press("wiki-ask-ok")
	}
	r.until("the offer", func() bool { return strings.Contains(r.notice(), "is deleted in this draft") })
	r.page("/guides/setup.md")
	r.p.OpenHref("/old/")
	r.until("the offer at the address", func() bool { return strings.Contains(r.notice(), "is deleted in this draft") })
	r.shot("deleted-page")
	r.action("Restore")
	r.showing("/old.md")
	if src, _ := s.srv.Source(draft, "old.md"); src != was {
		s.Errorf("came back as %q, was %q", src, was)
	}
	s.discards()
}

// losesADraft has Eli discard the draft that Emma is in. She is told, and opens the next
// one in the bar.
func (s *story) losesADraft() {
	eli, emma := s.eli, s.emma
	together(eli, emma)
	s.newDraft("Spring tides", "/guides/setup.md")
	next := s.draft
	eli.chooseDraft("", "/guides/setup.md")
	s.newDraft("Neap tides", "/guides/setup.md")
	emma.chooseDraft(s.draft, "/guides/setup.md")
	s.discards()
	pick := emma.p.bar.pick
	emma.until("Emma to be told", func() bool { return strings.HasPrefix(emma.notice(), "This draft is gone") })
	if got := pick.Options()[pick.Selected]; emma.p.ref == "" || got != "Neap tides" {
		s.Errorf("Emma is in %q, which the bar calls %q", emma.p.ref, got)
	}
	emma.quiet(time.Second) // what the server answers about it has come
	if alert := emma.widget("file-browser-alert").(*inputs.NotificationList); alert.Open || emma.visible("wiki-publish") {
		s.Errorf("Emma is told %q too, and is offered to publish: %v", alert.BodyText(), emma.visible("wiki-publish"))
	}
	emma.shot("draft-gone")
	theme.SetTheme(themes.Dark())
	emma.shot("draft-gone-dark")
	theme.SetTheme(themes.Light())
	emma.pickOption(pick, "Spring tides")
	emma.until("a page", func() bool { return emma.notice() == "" && emma.p.active != "" })
	emma.quiet(time.Second) // nothing leads elsewhere
	if emma.p.ref != next || pick.Value() != string(next) || !emma.ed().Editable() {
		s.Errorf("Emma picked %q and is in %q, the bar has %q", next, emma.p.ref, pick.Value())
	}
	emma.shot("draft-after-one-gone")
	eli.chooseDraft(next, "/guides/setup.md")
	s.discards()
	emma.until("Emma to be told again", func() bool { return strings.HasPrefix(emma.notice(), "This draft is gone") })
	emma.action("Go to the published pages")
	emma.until("Emma's published pages", func() bool { return emma.p.ref == "" && emma.p.active != "" })
}

// publishedMeanwhile has Pat look at the schedule of a draft, which is published elsewhere
// before they have decided.
func (s *story) publishedMeanwhile() {
	eli, pat := s.eli, s.pat
	together(eli, pat)
	s.newDraft("Winter moorings", "/guides/setup.md")
	draft := string(s.draft)
	s.srv.Must("eli", "save_many", map[string]any{"draft": draft, "message": "Ice", "files": []any{map[string]any{"path": "policies/ice.md", "base_version": "",
		"source": "---\ntitle: Ice\n---\n\nKeep off it.\n"}}}, nil)
	var check struct{ Head string }
	s.srv.Must("pat", "draft.publish_check", map[string]any{"draft": draft}, &check)
	s.srv.Must("pat", "draft.schedule", map[string]any{"draft": draft, "head": check.Head, "publish_at": time.Now().Add(time.Hour).UTC().Format(time.RFC3339)}, nil)
	pat.chooseDraft(s.draft, "/guides/setup.md")
	pat.until("the schedule in the bar", func() bool { return strings.Contains(pat.text("wiki-status"), "To be published") })
	pat.press("wiki-publish")
	pat.until("the schedule", func() bool {
		return pat.servedOpen() && pat.p.lookup("wiki-send-unschedule") != nil && pat.visible("wiki-send-unschedule")
	})
	pat.shot("publish-question")
	s.srv.Must("pat", "draft.publish", map[string]any{"draft": draft}, nil)
	pat.until("Pat to be told", func() bool { return strings.HasPrefix(pat.notice(), "This draft is gone") })
	if pat.servedOpen() {
		s.Error("Pat can still change the schedule of a draft that is gone")
	}
	pat.shot("publish-question-gone")
	theme.SetTheme(themes.Dark())
	pat.shot("publish-question-gone-dark")
	theme.SetTheme(themes.Light())
	for who, r := range map[string]*rig{"Eli": eli, "Pat": pat} {
		r.until(who+" to be told", func() bool { return strings.HasPrefix(r.notice(), "This draft is gone") })
		r.action("Go to the published pages")
		r.until(who+"'s published pages", func() bool { return r.p.ref == "" && r.p.active != "" })
	}
	s.draft = ""
}

// namesAFile has Eli name the file of a new page, in a folder that is not there yet.
func (s *story) namesAFile() {
	r := s.eli
	together(r)
	s.newDraft("Rope work", "/guides/setup.md")
	draft := string(s.draft)
	r.pick("New page…")
	r.fill("wiki-new-title", "How to splice an eye")
	r.fill("wiki-new-file", "Setup")
	r.press("wiki-new-ok")
	r.until("the reason", func() bool { return strings.Contains(r.text("wiki-new-error"), "a page at this address") })
	r.press("wiki-new-cancel")
	r.pick("New page…")
	r.fill("wiki-new-title", "How to splice an eye")
	r.fill("wiki-new-file", "rope-work/eye")
	r.shot("new-page-with-a-file-name")
	r.press("wiki-new-ok")
	r.showing("/guides/rope-work/eye.md")
	for file, title := range map[string]string{"guides/rope-work/eye.md": "How to splice an eye", "guides/rope-work/_index.md": "Rope work"} {
		if src, _ := s.srv.Source(draft, file); strings.TrimSpace(src) != "---\ntitle: "+title+"\n---" {
			s.Errorf("%s is %q", file, src)
		}
	}
	r.until("the new folder in the list", func() bool {
		return slices.ContainsFunc(r.p.pages(), func(pg wikifs.Page) bool { return pg.Path == "/guides/rope-work/_index.md" })
	})
	s.discards()
}

// mentions has Eli name Emma in a comment on a page; Rita, who may comment but not ask who
// there is, is offered nobody.
func (s *story) mentions() {
	const page = "/guides/setup.md"
	eli, rita, emma := s.eli, s.rita, s.srv.People["emma"]
	together(eli, rita)
	s.newDraft("Ropes", page)
	eli.ed().Selection = over(s.T, eli.ed(), "Moor")
	if !eli.p.docs.CommentsShown() {
		eli.p.docs.ToggleComments()
		eli.frame()
	}
	in := margin(eli.p, "composer-text").(*inputs.TextInput)
	eli.press(in.ID())
	eli.keys("@E")
	eli.until("several people to be offered", func() bool { return len(eli.dropped()) > 1 })
	eli.keys("mm")
	eli.until("only Emma to be offered", func() bool {
		who := eli.dropped()
		return len(who) == 1 && strings.HasPrefix(who[0], emma.Name)
	})
	eli.shot("mention")
	eli.key(core.KeyEnter)
	eli.keys("which rope?")
	if in.Text() != "@"+emma.Name+" which rope?" {
		s.Fatalf("the composer has %q", in.Text())
	}
	eli.press(margin(eli.p, "composer-submit").ID())
	want := s.srv.People["eli"].ID + ":[@" + emma.Name + "](user:" + emma.ID + ") which rope?"
	eli.until("the comment", func() bool { return strings.Contains(said(eli.ed()), want) && !eli.p.HasUnsavedChanges() })
	rita.chooseDraft(s.draft, page)
	rita.until("the comment at Rita's", func() bool { return strings.Contains(said(rita.ed()), want) })
	rita.press(margin(rita.p, "composer-text").ID())
	rita.keys("@E")
	rita.until("the refusal", func() bool { return rita.p.aside.nobody == rita.p.wiki })
	if who := rita.dropped(); len(who) > 0 {
		s.Errorf("Rita is offered %q", who)
	}
	margin(rita.p, "composer-text").(*inputs.TextInput).SetText("")
	rita.chooseDraft("", page)
	s.discards()
}
