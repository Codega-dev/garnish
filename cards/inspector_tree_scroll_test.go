package cards

import (
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
)

func treeNode(variant string) *models.NodeJSON {
	return &models.NodeJSON{Type: "Tree", ID: "Tree1", Props: map[string]interface{}{"VariantName": variant}}
}

func fieldRowLabels(in *Inspector) []string {
	var out []string
	for _, r := range pageProps(in.FeaturesSource(), "").Items {
		if r.Field.Name != "" {
			out = append(out, r.Field.Name)
		}
	}
	return out
}

// A Tree can already absorb its granted height and scroll its rows internally
// (inputs.Tree.OverflowY), but the designer had no way to ask for it. The
// inspector must offer the switch, or the capability is unreachable from the
// canvas.
func TestInspector_TreeOffersOverflowFields(t *testing.T) {
	in := NewInspector()
	in.SetSelection(treeNode("Tree"))
	got := fieldRowLabels(in)
	for _, want := range []string{"OverflowY", "OverflowX"} {
		if !hasName(got, want) {
			t.Errorf("the inspector should let a Tree be made scrollable via %q: %v", want, got)
		}
	}
}

// The hierarchical Tree variant lost its style opt-ins to the Show-toggle bug,
// which left the inspector's Style section empty and therefore hidden. Pin that
// it has rows and is visible.
func TestInspector_TreeVariantShowsStyleSection(t *testing.T) {
	in := NewInspector()
	in.SetSelection(treeNode("Tree"))
	if rows := pageProps(in.StyleSource(), "").Items; len(rows) == 0 {
		t.Error("Tree on its hierarchical variant should surface style rows")
	}
	if w := core.FindByID(in, "ip-style"); w == nil || !w.Base().IsVisible() {
		t.Error("the Style section should be visible when the variant opts style fields in")
	}
}

// HideRoot is fixed by the hierarchical shape (a Tree shows its root), so it is
// not offered per-instance — the Variants tab's Show column and the inspector
// must agree on that.
func TestInspector_TreeVariantHidesHideRoot(t *testing.T) {
	in := NewInspector()
	in.SetSelection(treeNode("Tree"))
	if got := fieldRowLabels(in); hasName(got, "HideRoot") {
		t.Errorf("HideRoot is not in the Tree variant's Show list but the inspector surfaced it: %v", got)
	}
}
