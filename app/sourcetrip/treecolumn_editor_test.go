package sourcetrip

import (
	"go/parser"
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/inputs"
)

// TestTreeColumnEditorRoundTrips: each Editor shape decodes to the props map,
// emits in its one canonical spelling, and re-emits byte-identically.
func TestTreeColumnEditorRoundTrips(t *testing.T) {
	cases := []string{
		`inputs.CellEditor{Kind: inputs.EditText}`,
		`inputs.CellEditor{Kind: inputs.EditNumber, Min: 1, HasMin: true, Step: 0.5}`,
		`inputs.CellEditor{Kind: inputs.EditNumber, Max: 99.5, HasMax: true}`,
		`inputs.CellEditor{Kind: inputs.EditNumber, Min: -2, Max: 10, HasMin: true, HasMax: true}`,
		`inputs.CellEditor{Kind: inputs.EditChoice, Options: []string{"a", "b"}, Required: true}`,
		`inputs.CellEditor{Kind: inputs.EditBool}`,
		`inputs.CellEditor{Kind: inputs.EditText, Required: true, Message: "Needs a name"}`,
	}
	for _, ed := range cases {
		src := `[]inputs.TreeColumn{{Title: "A", Field: "a", Editor: ` + ed + `}}`
		cols := parseColumnsLit(t, src)
		out := emitSetColumnsLine("tree", cols)
		want := `tree.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "A", Field: "a", Editor: ` + ed + `}})`
		if out != want {
			t.Errorf("round trip:\n got  %s\n want %s", out, want)
		}
		inner := out[strings.Index(out, ".SetColumns(")+len(".SetColumns(") : len(out)-1]
		if out2 := emitSetColumnsLine("tree", parseColumnsLit(t, inner)); out2 != out {
			t.Errorf("not byte-identical:\n%s\n%s", out, out2)
		}
	}
}

// TestTreeColumnEditorAppliesToTree: the props map reaches TreeColumn.Editor.
func TestTreeColumnEditorAppliesToTree(t *testing.T) {
	cols := parseColumnsLit(t, `[]inputs.TreeColumn{{Title: "A", Editor: inputs.CellEditor{Kind: inputs.EditNumber, Min: 1, HasMin: true, Step: 2}}}`)
	tree := inputs.NewTree("t")
	applyTreeColumns(tree, map[string]interface{}{"Columns": cols})
	got := tree.Columns()[0].Editor
	if got.Kind != inputs.EditNumber || got.Min != 1 || !got.HasMin || got.Step != 2 || got.HasMax {
		t.Errorf("Editor = %+v", got)
	}
}

// TestTreeColumnEditorUnknownKeyCarriesLiteral: a key the reader does not
// model inside CellEditor{} fails the whole literal, so the SetColumns call is
// carried verbatim.
func TestTreeColumnEditorUnknownKeyCarriesLiteral(t *testing.T) {
	for _, ed := range []string{
		`inputs.CellEditor{Kind: inputs.EditText, Extra: true}`,
		`inputs.CellEditor{Kind: someKind}`,
		`inputs.CellEditor{Kind: inputs.EditNumber, Min: someMin}`,
	} {
		e, err := parser.ParseExpr(`[]inputs.TreeColumn{{Title: "A", Editor: ` + ed + `}}`)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := decodeTreeColumnsLit(e); ok {
			t.Errorf("decode accepted %s", ed)
		}
	}
}
