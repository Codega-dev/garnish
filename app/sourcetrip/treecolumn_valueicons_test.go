package sourcetrip

import (
	"go/parser"
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/inputs"
)

// TestTreeColumnValueIconsRoundTrip: a column with three entries round-trips
// byte-for-byte through decode + emit in the one canonical form.
func TestTreeColumnValueIconsRoundTrip(t *testing.T) {
	const src = `[]inputs.TreeColumn{{Title: "Kind", ValueIcons: []inputs.ValueIcon{inputs.ValueIcon{Value: "page", Icon: "description"}, inputs.ValueIcon{Value: "widget", Icon: "extension"}, inputs.ValueIcon{Value: "card", Icon: "label"}}}}`
	cols := parseColumnsLit(t, src)
	if len(cols) != 1 {
		t.Fatalf("decoded %d columns, want 1", len(cols))
	}
	m, _ := cols[0].(map[string]interface{})
	icons, _ := m["ValueIcons"].([]interface{})
	if len(icons) != 3 {
		t.Fatalf("decoded %d icons, want 3: %#v", len(icons), m["ValueIcons"])
	}
	out := emitSetColumnsLine("tree", cols)
	if !strings.Contains(out, `ValueIcons: []inputs.ValueIcon{inputs.ValueIcon{Value: "page", Icon: "description"}, inputs.ValueIcon{Value: "widget", Icon: "extension"}, inputs.ValueIcon{Value: "card", Icon: "label"}}`) {
		t.Errorf("emitted line missing canonical ValueIcons:\n%s", out)
	}
	// Byte-for-byte: re-decoding the emission and re-emitting is a fixed point.
	inner := out[strings.Index(out, ".SetColumns(")+len(".SetColumns(") : len(out)-1]
	cols2 := parseColumnsLit(t, inner)
	out2 := emitSetColumnsLine("tree", cols2)
	if out != out2 {
		t.Errorf("round trip not byte-identical:\nfirst:  %s\nsecond: %s", out, out2)
	}
}

// TestTreeColumnValueIconsEmptyIconSurvives: an entry with an empty Icon is
// authored state (a value with no icon shows as text) and must survive.
func TestTreeColumnValueIconsEmptyIconSurvives(t *testing.T) {
	const src = `[]inputs.TreeColumn{{Title: "Kind", ValueIcons: []inputs.ValueIcon{inputs.ValueIcon{Value: "page", Icon: ""}}}}`
	cols := parseColumnsLit(t, src)
	m, _ := cols[0].(map[string]interface{})
	icons, _ := m["ValueIcons"].([]interface{})
	if len(icons) != 1 {
		t.Fatalf("decoded %d icons, want 1", len(icons))
	}
	em, _ := icons[0].(map[string]interface{})
	if em["Value"] != "page" || em["Icon"] != "" {
		t.Errorf("entry = %#v, want Value page + empty Icon", em)
	}
	out := emitSetColumnsLine("tree", cols)
	if !strings.Contains(out, `inputs.ValueIcon{Value: "page", Icon: ""}`) {
		t.Errorf("empty Icon dropped from emission:\n%s", out)
	}
}

// TestTreeColumnValueIconsAbsentWhenEmpty: a column with no entries emits no
// ValueIcons key.
func TestTreeColumnValueIconsAbsentWhenEmpty(t *testing.T) {
	cols := parseColumnsLit(t, `[]inputs.TreeColumn{{Title: "Name"}}`)
	out := emitSetColumnsLine("tree", cols)
	if strings.Contains(out, "ValueIcons") {
		t.Errorf("column with no entries emitted ValueIcons:\n%s", out)
	}
}

// TestTreeColumnValueIconsElidedElementForm: elements without the repeated
// type name still decode.
func TestTreeColumnValueIconsElidedElementForm(t *testing.T) {
	cols := parseColumnsLit(t, `[]inputs.TreeColumn{{Title: "Kind", ValueIcons: []inputs.ValueIcon{{Value: "page", Icon: "description"}}}}`)
	m, _ := cols[0].(map[string]interface{})
	icons, _ := m["ValueIcons"].([]interface{})
	if len(icons) != 1 {
		t.Fatalf("elided element form decoded %d icons, want 1", len(icons))
	}
}

// TestTreeColumnValueIconsBadShapeFails: any other shape inside ValueIcons
// fails the whole literal, as an unknown key does.
func TestTreeColumnValueIconsBadShapeFails(t *testing.T) {
	for _, src := range []string{
		`[]inputs.TreeColumn{{Title: "A", ValueIcons: []inputs.ValueIcon{inputs.ValueIcon{Value: "page", Icon: "description", Extra: 1}}}}`,
		`[]inputs.TreeColumn{{Title: "A", ValueIcons: []string{"page"}}}`,
		`[]inputs.TreeColumn{{Title: "A", ValueIcons: "page"}}`,
	} {
		e, err := parser.ParseExpr(src)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := decodeTreeColumnsLit(e); ok {
			t.Errorf("bad ValueIcons shape decoded: %s", src)
		}
	}
}

// TestApplyTreeColumnsValueIcons: applyTreeColumns copies the list onto the
// live Tree.
func TestApplyTreeColumnsValueIcons(t *testing.T) {
	tt := inputs.NewTree("t")
	applyTreeColumns(tt, map[string]interface{}{
		"Columns": []interface{}{
			map[string]interface{}{
				"Title": "Kind",
				"ValueIcons": []interface{}{
					map[string]interface{}{"Value": "page", "Icon": "description"},
					map[string]interface{}{"Value": "other", "Icon": ""},
				},
			},
		},
	})
	cols := tt.Columns()
	if len(cols) != 1 || len(cols[0].ValueIcons) != 2 {
		t.Fatalf("live columns = %+v, want 1 column with 2 icons", cols)
	}
	if cols[0].ValueIcons[0] != (inputs.ValueIcon{Value: "page", Icon: "description"}) {
		t.Errorf("icon 0 = %+v", cols[0].ValueIcons[0])
	}
	if cols[0].ValueIcons[1] != (inputs.ValueIcon{Value: "other", Icon: ""}) {
		t.Errorf("icon 1 = %+v", cols[0].ValueIcons[1])
	}
}

// TestTreeColumnValueIconColorRoundTrip: a token colour, a literal colour and
// no colour each round-trip byte-for-byte in one canonical form.
func TestTreeColumnValueIconColorRoundTrip(t *testing.T) {
	const entries = `inputs.ValueIcon{Value: "page", Icon: "description", Color: theme.ColorValue{Token: "Primary"}}, ` +
		`inputs.ValueIcon{Value: "widget", Icon: "extension", Color: theme.ColorValue{Literal: color.RGBA{R: 0x11, G: 0x22, B: 0x33, A: 0xff}}}, ` +
		`inputs.ValueIcon{Value: "card", Icon: "label"}`
	const src = `[]inputs.TreeColumn{{Title: "Kind", ValueIcons: []inputs.ValueIcon{` + entries + `}}}`
	cols := parseColumnsLit(t, src)
	out := emitSetColumnsLine("tree", cols)
	if !strings.Contains(out, entries) {
		t.Fatalf("emitted line missing canonical entries:\n%s", out)
	}
	inner := out[strings.Index(out, ".SetColumns(")+len(".SetColumns(") : len(out)-1]
	if out2 := emitSetColumnsLine("tree", parseColumnsLit(t, inner)); out != out2 {
		t.Errorf("round trip not byte-identical:\nfirst:  %s\nsecond: %s", out, out2)
	}

	tt := inputs.NewTree("t")
	applyTreeColumns(tt, map[string]interface{}{"Columns": cols})
	vi := tt.Columns()[0].ValueIcons
	if len(vi) != 3 || vi[0].Color.Token != "Primary" || vi[1].Color.Literal.B != 0x33 || !vi[2].Color.IsZero() {
		t.Errorf("applied value icons = %+v", vi)
	}
}

// TestTreeColumnValueIconUnknownKeyStillFails: Color is the only key besides
// Value and Icon; a malformed Color or any other key fails the literal.
func TestTreeColumnValueIconUnknownKeyStillFails(t *testing.T) {
	for _, src := range []string{
		`[]inputs.TreeColumn{{Title: "A", ValueIcons: []inputs.ValueIcon{{Value: "p", Icon: "i", Tint: 1}}}}`,
		`[]inputs.TreeColumn{{Title: "A", ValueIcons: []inputs.ValueIcon{{Value: "p", Icon: "i", Color: "red"}}}}`,
	} {
		e, err := parser.ParseExpr(src)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := decodeTreeColumnsLit(e); ok {
			t.Errorf("decoded: %s", src)
		}
	}
}

// TestTreeColumnValueIconLabelRoundTrip: an entry's Label (its hover text in
// place of the stored value) survives decode + emit as a fixed point, and an
// entry without one emits no Label key.
func TestTreeColumnValueIconLabelRoundTrip(t *testing.T) {
	const want = `ValueIcons: []inputs.ValueIcon{inputs.ValueIcon{Value: "requirements", Icon: "fact_check", Label: "Requirement"}, inputs.ValueIcon{Value: "page", Icon: "description"}}`
	cols := parseColumnsLit(t, `[]inputs.TreeColumn{{Title: "Type", `+want+`}}`)
	out := emitSetColumnsLine("tree", cols)
	if !strings.Contains(out, want) {
		t.Errorf("emitted line lost the Label:\n%s", out)
	}
	inner := out[strings.Index(out, ".SetColumns(")+len(".SetColumns(") : len(out)-1]
	if out2 := emitSetColumnsLine("tree", parseColumnsLit(t, inner)); out2 != out {
		t.Errorf("round trip not byte-identical:\nfirst:  %s\nsecond: %s", out, out2)
	}
	tree := inputs.NewTree("t")
	applyTreeColumns(tree, map[string]interface{}{"Columns": cols})
	tc := tree.Columns()
	if len(tc) != 1 || len(tc[0].ValueIcons) != 2 || tc[0].ValueIcons[0].Label != "Requirement" || tc[0].ValueIcons[1].Label != "" {
		t.Errorf("applied columns = %+v, want the first entry labelled Requirement", tc)
	}
}
