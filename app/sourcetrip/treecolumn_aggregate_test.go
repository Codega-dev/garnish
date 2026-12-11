package sourcetrip

import (
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/inputs"
)

// TestTreeColumnAggregateRoundTrip: Aggregate decodes, re-emits byte-identically.
func TestTreeColumnAggregateRoundTrip(t *testing.T) {
	const src = `[]inputs.TreeColumn{{Title: "Amount", Aggregate: inputs.AggregateSum}, {Title: "N", Aggregate: inputs.AggregateMax}}`
	cols := parseColumnsLit(t, src)
	if m, _ := cols[0].(map[string]interface{}); m["Aggregate"] != "Sum" {
		t.Fatalf("decoded %#v", cols[0])
	}
	out := emitSetColumnsLine("tree", cols)
	if !strings.Contains(out, "Aggregate: inputs.AggregateSum") || !strings.Contains(out, "Aggregate: inputs.AggregateMax") {
		t.Fatalf("emitted:\n%s", out)
	}
	inner := out[strings.Index(out, ".SetColumns(")+len(".SetColumns(") : len(out)-1]
	if out2 := emitSetColumnsLine("tree", parseColumnsLit(t, inner)); out != out2 {
		t.Errorf("not a fixed point:\n%s\n%s", out, out2)
	}
}

// TestTreeColumnAggregateAbsentWhenNone: None writes nothing.
func TestTreeColumnAggregateAbsentWhenNone(t *testing.T) {
	cols := []interface{}{map[string]interface{}{"Title": "A", "Aggregate": "None"}}
	if out := emitSetColumnsLine("tree", cols); strings.Contains(out, "Aggregate") {
		t.Errorf("None emitted: %s", out)
	}
}

// TestApplyTreeColumnsAggregate: the live column gets the aggregate.
func TestApplyTreeColumnsAggregate(t *testing.T) {
	tt := inputs.NewTree("t")
	applyTreeColumns(tt, map[string]interface{}{"Columns": []interface{}{
		map[string]interface{}{"Title": "A", "Aggregate": "Average"},
		map[string]interface{}{"Title": "B"},
	}})
	cols := tt.Columns()
	if len(cols) != 2 || cols[0].Aggregate != inputs.AggregateAverage || cols[1].Aggregate != inputs.AggregateNone {
		t.Fatalf("live columns = %+v", cols)
	}
}
