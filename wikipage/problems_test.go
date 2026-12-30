package wikipage

import (
	"testing"
)

// Who only reads is not offered the list; the server would refuse it.
func TestProblemsOfTheWiki_ForWhoEdits(t *testing.T) {
	r := open(t, setup{})
	r.showing("/_index.md")
	r.p.access.Edit = false
	for _, it := range r.p.menuItems() {
		if it.Label == "Problems in the wiki…" {
			t.Error("a reader is offered the problems")
		}
	}
}
