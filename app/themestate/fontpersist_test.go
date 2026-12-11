package themestate

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// TestFontFamilyPersists is a focused diagnostic for the report "selecting a font
// in a font card doesn't save to disk". It mirrors what wireFontCard does on a
// family pick (a discrete EditTokens that sets Family + FontFamily on a role) and
// checks the value survives a write + fresh Init reload.
func TestFontFamilyPersists(t *testing.T) {
	t.Cleanup(func() {
		mu.Lock()
		storePath = ""
		mu.Unlock()
		render.SetUIScale(1.0)
		Init()
	})

	mu.Lock()
	storePath = filepath.Join(t.TempDir(), "theme.json")
	mu.Unlock()
	render.SetUIScale(1.0)
	Init()

	// Bundled family on a type-scale role (UITextStyles).
	EditTokens(func(tk *theme.Tokens) {
		st := tk.UITextStyles[theme.UITextStyleBody]
		st.Family, st.FontFamily = render.FamilySerif, ""
		tk.UITextStyles[theme.UITextStyleBody] = st
	})
	// Custom family on an editor role (EditorTextStyles).
	EditTokens(func(tk *theme.Tokens) {
		st := tk.EditorTextStyles[theme.EditorTextStyleParagraph]
		st.Family, st.FontFamily = render.FamilySans, "Roboto Flex"
		tk.EditorTextStyles[theme.EditorTextStyleParagraph] = st
	})

	if _, err := os.Stat(storePath); err != nil {
		t.Fatalf("edit was not written: %v", err)
	}

	Init() // fresh load from disk

	if got := Logical().UITextStyles[theme.UITextStyleBody].Family; got != render.FamilySerif {
		t.Errorf("UITextStyles[Body].Family after reload = %v, want Serif(%v)", got, render.FamilySerif)
	}
	if got := Logical().EditorTextStyles[theme.EditorTextStyleParagraph].FontFamily; got != "Roboto Flex" {
		t.Errorf("EditorTextStyles[Paragraph].FontFamily after reload = %q, want %q", got, "Roboto Flex")
	}
}
