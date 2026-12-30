//go:build wikireal

package wikipage

import (
	"net/http"
	"strings"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/files"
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
