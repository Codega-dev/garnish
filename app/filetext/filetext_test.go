package filetext

import (
	"testing"

	"github.com/ricochet2200/glimmer/editors"
)

func TestSplitAndJoin(t *testing.T) {
	const fm = "---\ntitle: X\n---\n\n"
	md, page, doc := editors.MarkdownFlavor{}, editors.MarkdownFlavor{FrontMatter: true}, editors.NewGlimmerDocFlavor()
	for _, c := range []struct {
		fl         editors.Flavor
		file, text string
		end        Ending
		again      string // what Join writes, "" for the file itself
	}{
		{md, "a\n", "a", "\n", ""},
		{md, "a", "a", "", ""},
		{md, "a\n\n\n", "a", "\n\n\n", ""},
		{md, "a\r\n", "a", "\n", "a\n"},
		{doc, "a\n", "a", "\n", ""},
		{page, fm + "a\n", fm + "a", "\n", ""},
		{page, fm + "a", fm + "a", "", ""},
		{page, fm, fm, "\n", ""},
		{page, "---\r\ntitle: X\r\n---\r\n\r\na\n", "---\r\ntitle: X\r\n---\r\n\r\na", "\n", ""},
		{editors.PlainTextFlavor{}, "a\n", "a\n", "", ""},
		{editors.PlainTextFlavor{}, "a\r\n\r\n", "a\r\n\r\n", "", ""},
		{editors.RichTextFlavor{}, "a\n", "a\n", "", ""},
	} {
		text, end := Split(c.fl, []byte(c.file))
		if text != c.text || end != c.end {
			t.Errorf("Split(%q) = %q, %q; want %q, %q", c.file, text, end, c.text, c.end)
		}
		if got := editors.NewEditorFromSource("ed", c.file, c.fl).Source(); got != text {
			t.Errorf("%q: the editor holds %q, and Split says %q", c.file, got, text)
		}
		want := c.again
		if want == "" {
			want = c.file
		}
		if got := string(Join(c.fl, text, end)); got != want {
			t.Errorf("Join(%q, %q) = %q, want %q", text, end, got, want)
		}
		if got := Holds(c.fl, text, []byte(c.file)); got != (want == c.file) {
			t.Errorf("Holds(%q, %q) = %v", text, c.file, got)
		}
	}
	// No text, no ending; the first text gets one newline.
	for _, file := range []string{"", "\n", "\n\n"} {
		text, end := Split(md, []byte(file))
		if text != "" || end != OneNewline || len(Join(md, text, end)) != 0 || string(Join(md, "a", end)) != "a\n" {
			t.Errorf("%q: %q, %q", file, text, end)
		}
	}
	// Empty paragraphs at the end are not in the file.
	if got := string(Join(md, "a\n\n\n\n", "\n")); got != "a\n" || !Holds(md, "a\n\n", []byte(got)) {
		t.Errorf("with empty paragraphs: %q", got)
	}
}
