package sourcetrip

import (
	"go/ast"
	"go/parser"
	"reflect"
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/inputs"
)

// TestTreeColumnTextPartsRoundTrip: a column's parts survive map → literal →
// map identically, styles and separators kept, in one canonical form.
func TestTreeColumnTextPartsRoundTrip(t *testing.T) {
	cols := []interface{}{map[string]interface{}{
		"Title": "Message", "Field": "subject",
		"TextParts": []interface{}{
			map[string]interface{}{"Field": "subject", "Style": "Strong"},
			map[string]interface{}{"Field": "snippet", "Style": "Muted", "Separator": " - "},
			map[string]interface{}{"Field": "when", "Style": "Body"},
		},
	}}
	out := emitSetColumnsLine("tree", cols)
	want := `TextParts: []inputs.TextPart{{Field: "subject", Style: inputs.TextPartStrong}, {Field: "snippet", Style: inputs.TextPartMuted, Separator: " - "}, {Field: "when"}}`
	if !strings.Contains(out, want) {
		t.Fatalf("emitted line missing %s:\n%s", want, out)
	}
	inner := out[strings.Index(out, ".SetColumns(")+len(".SetColumns(") : len(out)-1]
	back := parseColumnsLit(t, inner)
	if !reflect.DeepEqual(back, cols) {
		t.Errorf("map changed:\n got %#v\nwant %#v", back, cols)
	}
	if out2 := emitSetColumnsLine("tree", back); out2 != out {
		t.Errorf("not a fixed point:\n%s\n%s", out, out2)
	}
}

// TestTreeColumnTextPartsElidedForm: typed, bare-typed and elided elements,
// and qualified or bare style idents, all decode.
func TestTreeColumnTextPartsElidedForm(t *testing.T) {
	cols := parseColumnsLit(t, `[]inputs.TreeColumn{{Title: "M", TextParts: []inputs.TextPart{inputs.TextPart{Field: "a", Style: inputs.TextPartCaption}, TextPart{Field: "b", Style: TextPartMuted}, {Field: "c"}}}}`)
	m, _ := cols[0].(map[string]interface{})
	parts, _ := m["TextParts"].([]interface{})
	if len(parts) != 3 {
		t.Fatalf("parts = %#v", m["TextParts"])
	}
	for i, want := range []string{"Caption", "Muted", "Body"} {
		if got := parts[i].(map[string]interface{})["Style"]; got != want {
			t.Errorf("part %d style = %v, want %s", i, got, want)
		}
	}
}

// TestTreeColumnTextPartsBadShapeFails: an unknown part key, a bad style or a
// non-literal value fails the whole literal.
func TestTreeColumnTextPartsBadShapeFails(t *testing.T) {
	for _, src := range []string{
		`[]inputs.TreeColumn{{TextParts: []inputs.TextPart{{Field: "a", Weight: 3}}}}`,
		`[]inputs.TreeColumn{{TextParts: []inputs.TextPart{{Field: "a", Style: inputs.TextPartHuge}}}}`,
		`[]inputs.TreeColumn{{TextParts: []inputs.TextPart{{Style: inputs.TextPartMuted}}}}`,
		`[]inputs.TreeColumn{{TextParts: parts}}`,
	} {
		if cols, ok := decodeTreeColumnsLit(mustExpr(t, src)); ok {
			t.Errorf("%s decoded to %#v, want failure", src, cols)
		}
	}
}

// TestApplyTreeColumnsTextParts: the live Tree's column gets the parts.
func TestApplyTreeColumnsTextParts(t *testing.T) {
	tt := inputs.NewTree("t")
	applyTreeColumns(tt, map[string]interface{}{
		"Columns": []interface{}{
			map[string]interface{}{
				"Title": "Message",
				"TextParts": []interface{}{
					map[string]interface{}{"Field": "subject", "Style": "Strong"},
					map[string]interface{}{"Field": "snippet", "Style": "Nonsense", "Separator": "|"},
				},
			},
		},
	})
	cols := tt.Columns()
	want := []inputs.TextPart{{Field: "subject", Style: inputs.TextPartStrong}, {Field: "snippet", Style: inputs.TextPartBody, Separator: "|"}}
	if len(cols) != 1 || !reflect.DeepEqual(cols[0].TextParts, want) {
		t.Fatalf("live columns = %+v", cols)
	}
}

func mustExpr(t *testing.T, src string) ast.Expr {
	t.Helper()
	e, err := parser.ParseExpr(src)
	if err != nil {
		t.Fatal(err)
	}
	return e
}
