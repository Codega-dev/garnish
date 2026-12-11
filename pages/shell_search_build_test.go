package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

func TestSearchShell_DeclaredChrome(t *testing.T) {
	s := NewSearchShell("ss")
	kids := s.Widget().Children()
	if len(kids) != 2 || kids[0].ID() != "ss-bar" || kids[1].ID() != "ss-tabs" {
		t.Fatalf("children = %v, want ss-bar, ss-tabs", kids)
	}
	for _, id := range []string{"ss-search", "ss-project"} {
		w := core.FindByID(s.Widget(), id)
		if w == nil {
			t.Fatalf("%s not found", id)
		}
		if p := w.Parent(); p == nil || p.ID() != "ss-bar" {
			t.Fatalf("%s parent = %v, want ss-bar", id, p)
		}
	}
	btn, ok := core.FindByID(s.Widget(), "ss-project").(*inputs.Button)
	if !ok || btn.Tooltip != "More" {
		t.Fatalf("project button tooltip wrong")
	}
	if s.PageCount() != 0 {
		t.Fatalf("PageCount = %d, want 0", s.PageCount())
	}
	for _, p := range shellTestPages() {
		s.AddPage("p", "", p)
	}
	if s.PageCount() != 3 || s.Active() != 0 {
		t.Fatalf("pages=%d active=%d", s.PageCount(), s.Active())
	}
	s2 := NewSearchShell("ss2")
	s2.AddPage("p", "", shellTestPages()[0])
	if s2.PageCount() != 1 {
		t.Fatalf("fresh shell pages = %d", s2.PageCount())
	}
}
