package docpage

import (
	"testing"

	"example.com/garnish/app/fontstore"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// The font picker in a toolbar has the width that the UI scale asks for, as the
// buttons beside it.
func TestTheFontPickerFollowsTheUIScale(t *testing.T) {
	prev := theme.Active()
	t.Cleanup(func() { render.SetUIScale(1); theme.SetTheme(prev) })
	theme.SetTheme(themes.Build(themes.LightTokens()))
	width := func() int {
		p := New()
		p.fonts = &fontstore.Env{Catalog: &fontstore.Catalog{}}
		tb := editors.NewUnboundEditorToolbar("tb")
		p.bindToolbar(tb, editors.NewEditorFromSource("doc", "", editors.RichTextFlavor{}))
		if len(tb.PrefixCommands) == 0 {
			t.Fatal("the toolbar has no font picker")
		}
		return tb.PrefixCommands[0].WidgetWidth
	}
	one := width()
	render.SetUIScale(2)
	theme.SetTheme(themes.Build(themes.LightTokens()))
	if two := width(); one != 220 || two != 2*one {
		t.Errorf("the picker is %d wide, and %d at twice the scale, want 220 and 440", one, two)
	}
}
