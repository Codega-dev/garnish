package sourcetrip

import (
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/inputs"
)

// TestSourcetrip_ColumnRowIcon: RowIcon is a boolean column key like
// HideTitle: emitted only when true, decoded from the column literal,
// applied to the live column, and a fixed point.
func TestSourcetrip_ColumnRowIcon(t *testing.T) {
	const src = `[]inputs.TreeColumn{{Title: "Kind", RowIcon: true, ValueIcons: []inputs.ValueIcon{{Value: "open", Icon: "circle", Tone: inputs.ToneInfo}, {Value: "done", Icon: "check", Tone: inputs.ToneSuccess}}}, {Title: "Name"}}`
	cols := parseColumnsLit(t, src)
	out := emitSetColumnsLine("tree", cols)
	const want = `inputs.TreeColumn{Title: "Kind", RowIcon: true, ValueIcons: []inputs.ValueIcon{inputs.ValueIcon{Value: "open", Icon: "circle", Tone: inputs.ToneInfo}, inputs.ValueIcon{Value: "done", Icon: "check", Tone: inputs.ToneSuccess}}}, inputs.TreeColumn{Title: "Name"}`
	if !strings.Contains(out, want) {
		t.Fatalf("emitted line missing %q:\n%s", want, out)
	}
	if strings.Count(out, "RowIcon") != 1 {
		t.Errorf("RowIcon emitted for a column without it:\n%s", out)
	}
	inner := out[strings.Index(out, ".SetColumns(")+len(".SetColumns(") : len(out)-1]
	if out2 := emitSetColumnsLine("tree", parseColumnsLit(t, inner)); out != out2 {
		t.Errorf("round trip not byte-identical:\nfirst:  %s\nsecond: %s", out, out2)
	}

	tt := inputs.NewTree("t")
	applyTreeColumns(tt, map[string]interface{}{"Columns": cols})
	got := tt.Columns()
	if len(got) != 2 || !got[0].RowIcon || got[1].RowIcon {
		t.Errorf("live columns RowIcon = %+v", got)
	}
	if len(got[0].ValueIcons) != 2 || got[0].ValueIcons[0].Tone != inputs.ToneInfo || got[0].ValueIcons[1].Tone != inputs.ToneSuccess {
		t.Errorf("live column ValueIcons = %+v", got[0].ValueIcons)
	}
}
