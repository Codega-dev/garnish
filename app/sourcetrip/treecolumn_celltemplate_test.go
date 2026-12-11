package sourcetrip

import (
	"go/parser"
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/inputs"
)

// TestTreeColumnCellTemplateRoundTrip: a column carrying a CellTemplate widget
// cell decodes into the props-level map form and re-emits byte-identically in
// the one canonical spelling (datasetio's emitCellTemplate shape, sorted
// props, as the last field).
func TestTreeColumnCellTemplateRoundTrip(t *testing.T) {
	const src = `[]inputs.TreeColumn{{Title: "Status", Field: "status", CellTemplate: &inputs.CellTemplate{Widget: "Chip", Props: map[string]string{"Label": "status", "Tone": "info"}}}}`
	cols := parseColumnsLit(t, src)
	if len(cols) != 1 {
		t.Fatalf("decoded %d columns, want 1", len(cols))
	}
	m, _ := cols[0].(map[string]interface{})
	tm, _ := m["CellTemplate"].(map[string]interface{})
	if tm["Widget"] != "Chip" {
		t.Errorf("CellTemplate.Widget = %#v, want Chip", tm["Widget"])
	}
	props, _ := tm["Props"].(map[string]interface{})
	if len(props) != 2 || props["Label"] != "status" || props["Tone"] != "info" {
		t.Errorf("CellTemplate.Props = %#v, want Label + Tone", props)
	}
	out := emitSetColumnsLine("tree", cols)
	const want = `tree.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Status", Field: "status", CellTemplate: &inputs.CellTemplate{Widget: "Chip", Props: map[string]string{"Label": "status", "Tone": "info"}}}})`
	if out != want {
		t.Errorf("emitted line:\n got: %s\nwant: %s", out, want)
	}
	// Byte-for-byte: re-decoding the emission and re-emitting is a fixed point.
	inner := out[strings.Index(out, ".SetColumns(")+len(".SetColumns(") : len(out)-1]
	cols2 := parseColumnsLit(t, inner)
	if out2 := emitSetColumnsLine("tree", cols2); out != out2 {
		t.Errorf("round trip not byte-identical:\nfirst:  %s\nsecond: %s", out, out2)
	}
}

// TestTreeColumnCellTemplateRoundTripVariantAndSet: a template carrying a
// Variant look and fixed Set data decodes into the props-level map form and
// re-emits byte-identically, in the Widget, Variant, Set, Props order.
func TestTreeColumnCellTemplateRoundTripVariantAndSet(t *testing.T) {
	const src = `[]inputs.TreeColumn{{Title: "", Field: "", CellTemplate: &inputs.CellTemplate{Widget: "Chip", Variant: "Outlined", Set: map[string]string{"Label": "x"}, Props: map[string]string{"Label": "kind"}}}}`
	cols := parseColumnsLit(t, src)
	if len(cols) != 1 {
		t.Fatalf("decoded %d columns, want 1", len(cols))
	}
	m, _ := cols[0].(map[string]interface{})
	tm, _ := m["CellTemplate"].(map[string]interface{})
	if tm["Widget"] != "Chip" {
		t.Errorf("CellTemplate.Widget = %#v, want Chip", tm["Widget"])
	}
	if tm["Variant"] != "Outlined" {
		t.Errorf("CellTemplate.Variant = %#v, want Outlined", tm["Variant"])
	}
	set, _ := tm["Set"].(map[string]interface{})
	if len(set) != 1 || set["Label"] != "x" {
		t.Errorf("CellTemplate.Set = %#v, want Label=x", tm["Set"])
	}
	props, _ := tm["Props"].(map[string]interface{})
	if len(props) != 1 || props["Label"] != "kind" {
		t.Errorf("CellTemplate.Props = %#v, want Label=kind", tm["Props"])
	}
	out := emitSetColumnsLine("tree", cols)
	const wantLit = `CellTemplate: &inputs.CellTemplate{Widget: "Chip", Variant: "Outlined", Set: map[string]string{"Label": "x"}, Props: map[string]string{"Label": "kind"}}`
	if !strings.Contains(out, wantLit) {
		t.Errorf("emitted line lacks %s:\n%s", wantLit, out)
	}
	// Byte-for-byte: re-decoding the emission and re-emitting is a fixed point.
	inner := out[strings.Index(out, ".SetColumns(")+len(".SetColumns(") : len(out)-1]
	cols2 := parseColumnsLit(t, inner)
	if out2 := emitSetColumnsLine("tree", cols2); out != out2 {
		t.Errorf("round trip not byte-identical:\nfirst:  %s\nsecond: %s", out, out2)
	}
}

// TestTreeColumnCellTemplateWithoutProps: a template naming only the widget
// (no Props, or an empty Props) decodes and emits without the Props key.
func TestTreeColumnCellTemplateWithoutProps(t *testing.T) {
	for _, src := range []string{
		`[]inputs.TreeColumn{{Title: "Status", Field: "status", CellTemplate: &inputs.CellTemplate{Widget: "Chip"}}}`,
		`[]inputs.TreeColumn{{Title: "Status", Field: "status", CellTemplate: &inputs.CellTemplate{Widget: "Chip", Props: map[string]string{}}}}`,
		`[]inputs.TreeColumn{{Title: "Status", Field: "status", CellTemplate: inputs.CellTemplate{Widget: "Chip"}}}`,
	} {
		cols := parseColumnsLit(t, src)
		m, _ := cols[0].(map[string]interface{})
		tm, _ := m["CellTemplate"].(map[string]interface{})
		if tm["Widget"] != "Chip" {
			t.Errorf("%s: CellTemplate.Widget = %#v, want Chip", src, tm["Widget"])
		}
		if _, hasProps := tm["Props"]; hasProps {
			t.Errorf("%s: absent/empty Props must not be stored, got %#v", src, tm["Props"])
		}
		out := emitSetColumnsLine("tree", cols)
		if strings.Contains(out, "Props") {
			t.Errorf("%s: emitted line must not carry Props:\n%s", src, out)
		}
		if !strings.Contains(out, `CellTemplate: &inputs.CellTemplate{Widget: "Chip"}`) {
			t.Errorf("%s: emitted line missing the bare template:\n%s", src, out)
		}
	}
}

// TestTreeColumnCellTemplateBadShapesFail: a template with an unknown key, a
// non-string prop value, an empty Widget, or a nil literal fails the whole
// column literal, as an unknown column key does.
func TestTreeColumnCellTemplateBadShapesFail(t *testing.T) {
	for _, src := range []string{
		`[]inputs.TreeColumn{{Title: "A", CellTemplate: &inputs.CellTemplate{Widget: "Chip", Extra: 1}}}`,
		`[]inputs.TreeColumn{{Title: "A", CellTemplate: &inputs.CellTemplate{Widget: "Chip", Props: map[string]string{"Label": 1}}}}`,
		`[]inputs.TreeColumn{{Title: "A", CellTemplate: &inputs.CellTemplate{Widget: ""}}}`,
		`[]inputs.TreeColumn{{Title: "A", CellTemplate: &inputs.CellTemplate{Props: map[string]string{"Label": "status"}}}}`,
		`[]inputs.TreeColumn{{Title: "A", CellTemplate: nil}}`,
		`[]inputs.TreeColumn{{Title: "A", CellTemplate: "Chip"}}`,
	} {
		e, err := parser.ParseExpr(src)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := decodeTreeColumnsLit(e); ok {
			t.Errorf("bad CellTemplate shape decoded: %s", src)
		}
	}
}

// TestApplyTreeColumnsCellTemplate: applyTreeColumns builds the live Tree
// column's CellTemplate from the props-level map form.
func TestApplyTreeColumnsCellTemplate(t *testing.T) {
	tt := inputs.NewTree("t")
	applyTreeColumns(tt, map[string]interface{}{
		"Columns": []interface{}{
			map[string]interface{}{
				"Title": "Status",
				"Field": "status",
				"CellTemplate": map[string]interface{}{
					"Widget": "Chip",
					"Props": map[string]interface{}{
						"Label": "status",
					},
				},
			},
		},
	})
	cols := tt.Columns()
	if len(cols) != 1 {
		t.Fatalf("live columns = %+v, want 1 column", cols)
	}
	ct := cols[0].CellTemplate
	if ct == nil {
		t.Fatal("column CellTemplate is nil, want the Chip template")
	}
	if ct.Widget != "Chip" {
		t.Errorf("CellTemplate.Widget = %q, want Chip", ct.Widget)
	}
	if len(ct.Props) != 1 || ct.Props["Label"] != "status" {
		t.Errorf("CellTemplate.Props = %#v, want Label=status", ct.Props)
	}
}
