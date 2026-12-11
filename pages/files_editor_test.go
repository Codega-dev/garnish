package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"

	"example.com/garnish/conformance"
	"example.com/garnish/conformance/pagecheck"
)

// TestFilesEditor_NoEmptyContainerFinding pins the files editor page clean of
// empty-container: the page was fixed, not the rule weakened. The four pad
// spacer containers and the two editorstate groups that stood in for the paper
// column's inset were removed in favour of a SetStyle padding on the column,
// so pagecheck must report no such finding for this file.
func TestFilesEditor_NoEmptyContainerFinding(t *testing.T) {
	findings, err := pagecheck.CheckGlimmerFile("files_editor.glimmer.go", 1000, 700)
	if err != nil {
		t.Fatalf("CheckGlimmerFile files_editor.glimmer.go: %v", err)
	}
	for _, f := range findings {
		if f.Rule == conformance.RuleEmptyContainer {
			t.Errorf("empty-container finding: [%s] %s", f.Rule, f.Message)
		}
	}
}

// TestFilesEditor_PaperPaddingReplacesPadContainers pins the structural fix:
// the four pad spacer containers, the midrow and the two editorstate groups
// are gone; files-editor-vertical-group-3 is the paper column with its own
// Padding style; files-editor-card is a direct child of that column; and
// files-editor-vertical-group-4 still exists.
func TestFilesEditor_PaperPaddingReplacesPadContainers(t *testing.T) {
	fe := unmountAtEnd(t, NewFilesEditor())

	for _, id := range []string{
		"files-editor-editorstate-vertical-group",
		"files-editor-editorstate-vertical-group-2",
		"files-editor-pad-top",
		"files-editor-pad-left",
		"files-editor-pad-right",
		"files-editor-pad-bottom",
		"files-editor-midrow",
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
	want := theme.Active().Tokens.Space(4)
	p := st.Padding
	if p.Left != want || p.Top != want || p.Right != want || p.Bottom != want {
		t.Errorf("paper column padding = %+v, want %d on all sides", p, want)
	}

	var card *inputs.Card
	for _, child := range col.Children() {
		if child.ID() == "files-editor-card" {
			card, _ = child.(*inputs.Card)
			break
		}
	}
	if card == nil {
		t.Error("files-editor-card must be a direct child of files-editor-vertical-group-3")
	}

	if core.FindByID(fe, "files-editor-vertical-group-4") == nil {
		t.Error("files-editor-vertical-group-4 must still exist")
	}
}
