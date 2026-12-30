//go:build wikireal

package wikipage

import (
	"net/http"
	"strings"

	"github.com/ricochet2200/glimmer/core"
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
