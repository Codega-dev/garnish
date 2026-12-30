package wikifs

import (
	"fmt"
	"strings"

	"github.com/ricochet2200/glimmer/files"
)

// Revision is one version a page has had: in the published pages what one publish made
// of it, in a draft also each save. An older plugin leaves all but the first five empty.
type Revision struct {
	Sha     string `json:"sha"`
	Date    string `json:"date"`
	Author  string `json:"author"` // "" from a plugin that does not say
	Message string `json:"message"`
	Diff    string `json:"diff"`

	Authors    []string `json:"authors"`     // who wrote what was published
	Version    string   `json:"version"`     // of the text, for PageVersion and Restore; "" where the page was deleted
	Before     string   `json:"before"`      // of the text until then, "" where the page was new
	DocVersion string   `json:"doc_version"` // the page's own version then
	PDF        string   `json:"pdf"`         // its PDF in the archive, for ArchivedPDF
}

// ArchivedPDF is PDF for one the archive has of a page, by its Name.
func (v *View) ArchivedPDF(p, name string, done func(name string, data []byte, err error)) {
	v.pdf(map[string]any{"path": rel(p), "draft": string(v.ref), "archived": name}, done)
}

// Restored is how putting an earlier version back ended. Draft is where it is now.
type Restored struct {
	Draft     files.Ref
	Unchanged bool // the page was like that already: nothing was saved, and no draft made
	Errors    int  // that the page has now and had not before
}

// Restore saves a page as it was at a version into the draft ref, or into a new one
// without it (wiki.history.restore).
func (w *WikiFS) Restore(ref files.Ref, p, version string, done func(Restored, error)) {
	req := map[string]any{"path": rel(p), "draft": string(ref), "version": version}
	ask(w, "history.restore", nil, req, func(a saveAnswer, err error) {
		out := Restored{Draft: files.Ref(a.Draft), Errors: a.Counts.NewErrors}
		switch {
		case err != nil:
		case a.Status == "saved":
		case a.Status == "unchanged":
			out.Unchanged = true
		case a.Status == "stale", a.Status == "moved":
			err = &MovedError{Draft: a.Draft, Head: a.Head}
		default:
			err = fmt.Errorf("wiki.history.restore: unknown status %q", a.Status)
		}
		done(out, err)
	})
}

func rel(p string) string { return strings.TrimPrefix(cleanPath(p), "/") }
