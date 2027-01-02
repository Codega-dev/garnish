package wikipage

import (
	"fmt"
	"strings"
	"testing"

	"example.com/garnish/wikipage/wikifake"
	"github.com/ricochet2200/glimmer/files"
)

// printing opens a wiki whose guide, folder and page may be printed in part, and has the
// PDFs saved by name.
func printing(t *testing.T, more ...func(*wikifake.Server)) (*rig, map[string]string) {
	pages, srv := guided()
	partial := func(text string) string { return strings.Replace(text, "\n---\n", "\npartial: true\n---\n", 1) }
	pages["en/crew.md"] = partial(pages["en/crew.md"])
	pages["en/deck/watch.md"] = partial(doc("Watch", "Stay awake.\n\n# Day\n\n## Morning\n\n## Noon\n\n# Dark\n"))
	saved := map[string]string{}
	r := open(t, setup{pages: pages, srv: func(s *wikifake.Server) {
		srv(s)
		for _, fn := range more {
			fn(s)
		}
	}, opts: Options{SaveFile: func(name string, data []byte, done func(error)) { saved[name] = string(data); done(nil) }}})
	r.page("/en/deck/tides.md")
	r.until("the guides", func() bool { return len(r.p.wiki.GuidesOf("/en/deck/tides.md", files.Ref(""))) == 1 })
	return r, saved
}

func (r *rig) leftOut() string {
	q := r.srv.Requests("pdf")
	if len(q) == 0 {
		return "nothing asked"
	}
	return fmt.Sprint(q[len(q)-1].Body["exclude"])
}

// A document that does not allow it, and one the server cannot list, print whole.
func TestPrintingWhole(t *testing.T) {
	r, saved := printing(t, func(s *wikifake.Server) { s.Outline = map[string]any{"title": "x", "partial_allowed": false} })
	r.menu("Save “Crew book” as PDF…")
	r.until("the PDF", func() bool { return len(saved) == 1 })
	if r.servedOpen() {
		t.Error("it asked")
	}
}
