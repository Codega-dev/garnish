package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// TestFilesEditor_PaperColumnPadsByStyle pins the paper column's inset as the
// column's own Padding style: four empty spacer containers and two empty
// toolbar groups used to stand in for it and were flagged empty-container /
// ragged-width (bug 7305be2e). The card stays an *inputs.Card because
// swapPaper looks it up by id.
func TestFilesEditor_PaperColumnPadsByStyle(t *testing.T) {
	fe := unmountAtEnd(t, NewFilesEditor())

	for _, id := range []string{
		"files-editor-pad-top",
		"files-editor-pad-left",
		"files-editor-pad-right",
		"files-editor-pad-bottom",
		"files-editor-editorstate-vertical-group",
		"files-editor-editorstate-vertical-group-2",
	} {
		if w := core.FindByID(fe, id); w != nil {
			t.Errorf("%s must be gone, found %T", id, w)
		}
	}

	col := core.FindByID(fe, "files-editor-vertical-group-3")
	if col == nil {
		t.Fatal("files-editor-vertical-group-3 not found")
	}
	st := col.Style()
	if st == nil {
		t.Fatal("paper column has no style")
	}
	want := theme.Active().Tokens.Space(theme.InsetUnitLg)
	p := st.Padding
	if p.Left != want || p.Top != want || p.Right != want || p.Bottom != want {
		t.Errorf("paper column padding = %+v, want %d on all sides", p, want)
	}

	if _, ok := core.FindByID(fe, "files-editor-card").(*inputs.Card); !ok {
		t.Error("files-editor-card must still be an *inputs.Card")
	}
}
