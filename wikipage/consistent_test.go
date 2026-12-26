package wikipage

import (
	"slices"
	"strings"
	"testing"

	"example.com/garnish/wikipage/wikifake"
)

func (r *rig) entries() []string {
	var out []string
	for _, n := range r.p.docs.Explorer().VisibleNodes() {
		out = append(out, n.Label)
	}
	return out
}

// A hidden page is not in the published listing or its search, opens by its
// address, and is there for an editor in a draft.
func TestHiddenPages(t *testing.T) {
	pages := site()
	pages["secret.md"] = "---\ntitle: Not ready yet\nhidden: true\n---\n\nHidden.\n"
	r := open(t, setup{pages: pages})
	lists := func() bool {
		return slices.ContainsFunc(r.entries(), func(s string) bool { return strings.Contains(s, "Not ready yet") })
	}
	r.until("the listing", func() bool { return len(r.entries()) > 1 })
	if lists() {
		t.Errorf("published listing = %q", r.entries())
	}
	r.page("/secret.md")
	r.draft("d1")
	r.until("the draft's listing", lists)
}

// The bar and the badge beside it speak of the same errors.
func TestOneStatementAboutErrors(t *testing.T) {
	r := open(t, setup{})
	r.draft("d1")
	r.page("/about.md")
	bar := func(want string) func() bool {
		return func() bool { return strings.Contains(r.text("wiki-status"), want) }
	}
	r.until("a clean page", bar("No errors"))
	r.ed().SetSource(doc("About us", "[a](/no1/) [b](/no2/)"))
	r.typeText("x ")
	r.until("the unsaved errors", bar("2 errors in your unsaved text"))
	if strings.Contains(r.text("wiki-status"), "No errors") {
		t.Errorf("status = %q", r.text("wiki-status"))
	}
	// Errors that are published as well do not stop the draft.
	broken := doc("About us", "[a](/no1/)")
	r.srv.With(func() { r.srv.Pages[""]["about.md"], r.srv.Pages["d1"]["about.md"] = broken, broken })
	r.ed().Reload(broken)
	r.until("the older error", bar("1 older error on this page"))
	if r.p.bar.pill.Errors() != 1 {
		t.Errorf("badge = %d", r.p.bar.pill.Errors())
	}
}

// A page that is read again is checked again: its findings do not vanish with the
// old text.
func TestReloadedPageIsCheckedAgain(t *testing.T) {
	broken := doc("About us", "[a](/no1/)")
	r := open(t, setup{srv: func(s *wikifake.Server) { s.Pages["d1"]["about.md"] = broken }})
	r.draft("d1")
	r.page("/about.md")
	r.until("the finding", func() bool { return r.p.bar.pill.Errors() == 1 })
	n := len(r.srv.Requests("validate"))
	r.ed().Reload(broken + "\nMore.\n")
	r.frame()
	if r.p.bar.pill.Errors() != 1 {
		t.Error("the page counts as clean before it is checked")
	}
	r.until("another check", func() bool { return len(r.srv.Requests("validate")) > n && r.p.bar.pill.Errors() == 1 })
}
