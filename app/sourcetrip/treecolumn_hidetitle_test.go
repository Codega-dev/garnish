package sourcetrip

import (
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/inputs"
)

// TestTreeColumnHideTitleRoundTrip: HideTitle is a boolean column key like
// NoFilter: emitted only when true, decoded, applied, and a fixed point.
func TestTreeColumnHideTitleRoundTrip(t *testing.T) {
	const src = `[]inputs.TreeColumn{{Title: "Kind", HideTitle: true, Sortable: true}, {Title: "Name"}}`
	cols := parseColumnsLit(t, src)
	out := emitSetColumnsLine("tree", cols)
	const want = `inputs.TreeColumn{Title: "Kind", HideTitle: true, Sortable: true}`
	if !strings.Contains(out, want) {
		t.Fatalf("emitted line missing %q:\n%s", want, out)
	}
	if strings.Count(out, "HideTitle") != 1 {
		t.Errorf("HideTitle emitted for a column that shows its header:\n%s", out)
	}
	inner := out[strings.Index(out, ".SetColumns(")+len(".SetColumns(") : len(out)-1]
	if out2 := emitSetColumnsLine("tree", parseColumnsLit(t, inner)); out != out2 {
		t.Errorf("round trip not byte-identical:\nfirst:  %s\nsecond: %s", out, out2)
	}

	tt := inputs.NewTree("t")
	applyTreeColumns(tt, map[string]interface{}{"Columns": cols})
	got := tt.Columns()
	if len(got) != 2 || !got[0].HideTitle || got[1].HideTitle {
		t.Errorf("live columns HideTitle = %+v", got)
	}
}
