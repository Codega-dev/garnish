package cards

import (
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
)

// TestInspector_StyleSectionVisibility: the Style section shows exactly the
// style slots the selected node's variant opts in (no dead control). A Tree's
// default (Table) variant opts its geometry + chrome style fields in, so the
// section is visible with rows; a widget whose variant opts in none hides it.
func TestInspector_StyleSectionVisibility(t *testing.T) {
	in := NewInspector()

	// Tree's Table variant surfaces RowH / HeaderH / RowSeparator / StickyHeader /
	// FlatHeader / ColumnDividers as Style rows.
	in.SetSelection(&models.NodeJSON{Type: "Tree", ID: "t", Props: map[string]interface{}{}})
	if rows := pageProps(in.StyleSource(), "").Items; len(rows) == 0 {
		t.Error("Tree (Table variant) should surface its opted-in style rows")
	}
	if w := core.FindByID(in, "ip-style"); w == nil || !w.Base().IsVisible() {
		t.Error("ip-style (Style section) should be visible when style fields are opted in")
	}

	// A Button (Filled) opts no style field in → the section hides.
	in.SetSelection(&models.NodeJSON{Type: "Button", ID: "b", Props: map[string]interface{}{"VariantName": "Filled"}})
	if rows := pageProps(in.StyleSource(), "").Items; len(rows) != 0 {
		t.Errorf("Button with no style opted-in should page 0 Style rows, got %d", len(rows))
	}
	if w := core.FindByID(in, "ip-style"); w == nil || w.Base().IsVisible() {
		t.Error("ip-style (Style section) should be hidden when no style field is opted in")
	}
}
