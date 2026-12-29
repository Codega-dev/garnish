package docpage

import (
	"slices"
	"testing"
)

func TestSetTabs(t *testing.T) {
	p, _, _ := memPage(t, map[string]string{"/a.md": "a", "/b.md": "b", "/c.md": "c"}, Options{})
	open := func(why string, want ...string) {
		t.Helper()
		if got := p.OpenPaths(); !slices.Equal(got, want) {
			t.Errorf("%s: open are %q, want %q", why, got, want)
		}
	}
	p.OpenPath("/a.md")
	strip := p.editorsTabs.StripHeight
	p.SetTabs(false)
	if p.editorsTabs.StripHeight != 0 || strip == 0 {
		t.Errorf("the strip is %d high and was %d", p.editorsTabs.StripHeight, strip)
	}
	p.OpenPath("/b.md")
	open("one at a time", "/b.md")

	typeInto(t, p.EditorAt("/b.md"), "mine ")
	p.OpenPath("/c.md")
	p.OpenPath("/a.md")
	open("unsaved text stays", "/b.md", "/a.md")
	if p.editorsTabs.StripHeight != strip {
		t.Errorf("two documents are open under a strip %d high", p.editorsTabs.StripHeight)
	}
	p.SavePath("/b.md")
	p.OpenPath("/a.md")
	open("saved, it gives way", "/a.md")

	p.SetTabs(true)
	p.OpenPath("/b.md")
	p.OpenPath("/c.md")
	open("a tab for each", "/a.md", "/b.md", "/c.md")
}
