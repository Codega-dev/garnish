package sourcetrip

import (
	"go/parser"
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/inputs"
)

// TestValueIconToneRoundTrips: a column literal with Tone: inputs.ToneWarning
// loads into the map as "warning", re-emits byte-identically, and reads into
// inputs.TreeColumn with ValueIcon.Tone == inputs.ToneWarning.
func TestValueIconToneRoundTrips(t *testing.T) {
	const src = `[]inputs.TreeColumn{{Title: "Status", ValueIcons: []inputs.ValueIcon{inputs.ValueIcon{Value: "blocked", Icon: "lock", Tone: inputs.ToneWarning}}}}`
	cols := parseColumnsLit(t, src)
	m, _ := cols[0].(map[string]interface{})
	icons, _ := m["ValueIcons"].([]interface{})
	em, _ := icons[0].(map[string]interface{})
	if em["Tone"] != "warning" {
		t.Fatalf("decoded Tone = %v (%T), want %q", em["Tone"], em["Tone"], "warning")
	}
	out := emitSetColumnsLine("tree", cols)
	want := `ValueIcons: []inputs.ValueIcon{inputs.ValueIcon{Value: "blocked", Icon: "lock", Tone: inputs.ToneWarning}}`
	if !strings.Contains(out, want) {
		t.Fatalf("emitted line missing the tone:\n%s", out)
	}
	inner := out[strings.Index(out, ".SetColumns(")+len(".SetColumns(") : len(out)-1]
	if out2 := emitSetColumnsLine("tree", parseColumnsLit(t, inner)); out != out2 {
		t.Errorf("round trip not byte-identical:\nfirst:  %s\nsecond: %s", out, out2)
	}
	tt := inputs.NewTree("t")
	applyTreeColumns(tt, map[string]interface{}{"Columns": cols})
	vi := tt.Columns()[0].ValueIcons
	if len(vi) != 1 || vi[0].Tone != inputs.ToneWarning {
		t.Errorf("applied value icon = %+v, want ToneWarning", vi)
	}
}

// TestValueStyleChipRoundTrips: ValueStyle: inputs.ValueStyleChip loads,
// re-emits byte-identically, and reads into inputs.TreeColumn; a column with
// the zero style emits no ValueStyle key.
func TestValueStyleChipRoundTrips(t *testing.T) {
	const src = `[]inputs.TreeColumn{{Title: "Status", ValueStyle: inputs.ValueStyleChip}, {Title: "Note"}}`
	cols := parseColumnsLit(t, src)
	m, _ := cols[0].(map[string]interface{})
	if m["ValueStyle"] != "Chip" {
		t.Fatalf("decoded ValueStyle = %v (%T), want %q", m["ValueStyle"], m["ValueStyle"], "Chip")
	}
	out := emitSetColumnsLine("tree", cols)
	if !strings.Contains(out, "ValueStyle: inputs.ValueStyleChip") {
		t.Fatalf("emitted line missing ValueStyle:\n%s", out)
	}
	if !strings.Contains(out, "inputs.TreeColumn{Title: \"Note\"}") {
		t.Errorf("zero style must not emit a ValueStyle key:\n%s", out)
	}
	inner := out[strings.Index(out, ".SetColumns(")+len(".SetColumns(") : len(out)-1]
	if out2 := emitSetColumnsLine("tree", parseColumnsLit(t, inner)); out != out2 {
		t.Errorf("round trip not byte-identical:\nfirst:  %s\nsecond: %s", out, out2)
	}
	tt := inputs.NewTree("t")
	applyTreeColumns(tt, map[string]interface{}{"Columns": cols})
	got := tt.Columns()
	if got[0].ValueStyle != inputs.ValueStyleChip || got[1].ValueStyle != inputs.ValueStyleIcon {
		t.Errorf("applied styles = %+v / %+v, want Chip then Icon", got[0].ValueStyle, got[1].ValueStyle)
	}
}

// TestValueIconWithoutIconKept: a chip column may map a value to a label and
// tone with no icon; the empty-Icon entry survives decode and emit.
func TestValueIconWithoutIconKept(t *testing.T) {
	const src = `[]inputs.TreeColumn{{Title: "Status", ValueStyle: inputs.ValueStyleChip, ValueIcons: []inputs.ValueIcon{inputs.ValueIcon{Value: "open", Label: "Open", Tone: inputs.ToneInfo}}}}`
	cols := parseColumnsLit(t, src)
	m, _ := cols[0].(map[string]interface{})
	icons, _ := m["ValueIcons"].([]interface{})
	if len(icons) != 1 {
		t.Fatalf("decoded %d icons, want 1", len(icons))
	}
	em, _ := icons[0].(map[string]interface{})
	if em["Icon"] != "" {
		t.Fatalf("entry = %#v, want empty Icon", em)
	}
	out := emitSetColumnsLine("tree", cols)
	want := `inputs.ValueIcon{Value: "open", Icon: "", Label: "Open", Tone: inputs.ToneInfo}`
	if !strings.Contains(out, want) {
		t.Fatalf("emitted line lost the iconless entry:\n%s", out)
	}
	tt := inputs.NewTree("t")
	applyTreeColumns(tt, map[string]interface{}{"Columns": cols})
	vi := tt.Columns()[0].ValueIcons
	if len(vi) != 1 || vi[0].Icon != "" || vi[0].Label != "Open" || vi[0].Tone != inputs.ToneInfo {
		t.Errorf("applied value icon = %+v", vi)
	}
}

// TestUnknownValueIconKeyStillFails: a ValueIcon key other than Value, Icon,
// Label, Tone and Color fails the whole literal, as before.
func TestUnknownValueIconKeyStillFails(t *testing.T) {
	const src = `[]inputs.TreeColumn{{Title: "A", ValueIcons: []inputs.ValueIcon{{Value: "p", Icon: "i", Shade: 1}}}}`
	e, err := parser.ParseExpr(src)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := decodeTreeColumnsLit(e); ok {
		t.Errorf("unknown key Shade decoded: %s", src)
	}
}

// TestNeutralToneOmitted: an entry whose tone is neutral (the zero value)
// emits no Tone key and round-trips byte-identically.
func TestNeutralToneOmitted(t *testing.T) {
	const src = `[]inputs.TreeColumn{{Title: "Status", ValueIcons: []inputs.ValueIcon{inputs.ValueIcon{Value: "open", Icon: "check"}}}}`
	cols := parseColumnsLit(t, src)
	out := emitSetColumnsLine("tree", cols)
	if strings.Contains(out, "Tone") {
		t.Fatalf("neutral tone emitted a Tone key:\n%s", out)
	}
	inner := out[strings.Index(out, ".SetColumns(")+len(".SetColumns(") : len(out)-1]
	if out2 := emitSetColumnsLine("tree", parseColumnsLit(t, inner)); out != out2 {
		t.Errorf("round trip not byte-identical:\nfirst:  %s\nsecond: %s", out, out2)
	}
}
