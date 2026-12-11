package pagegen

import (
	"strings"
	"testing"
)

// The common push setters are generated: a text widget shows the cited
// field, a ComboBox offers it per record, a Tree lists a row per record
// when every column names a field. Anything else keeps the TODO.
func TestPushBodyCommonCases(t *testing.T) {
	e := EntitySpec{Name: "gpuQueue", Fields: []FieldSpec{
		{Name: "resourceName", SQLType: "text"}, {Name: "pausedCount", SQLType: "integer"},
		{Name: "utilization", SQLType: "decimal"}, {Name: "fits", SQLType: "boolean"},
	}}
	cases := []struct {
		name, base, card, source string
		columns                  []string
		want                     []string
		imp                      string
	}{
		{"chip shows an int", "Chip", "one", "gpuQueue.pausedCount", nil,
			[]string{"w.SetText(strconv.Itoa(v.PausedCount))"}, "strconv"},
		{"label shows a string", "Label", "one", "gpuQueue.resourceName", nil,
			[]string{"w.SetText(v.ResourceName)"}, ""},
		{"combobox offers a field", "ComboBox", "list", "gpuQueue.resourceName", nil,
			[]string{"opts = append(opts, rec.ResourceName)", "w.SetOptions(opts)"}, ""},
		{"tree lists rows", "Tree", "list", "gpuQueue", []string{"Resource Name", "Utilization", "Fits"},
			[]string{
				"root := &inputs.TreeNode{Expanded: true}",
				`&inputs.TreeNode{Label: rec.ResourceName, Texts: []string{"", strconv.FormatFloat(rec.Utilization, 'g', -1, 64), strconv.FormatBool(rec.Fits)}}`,
				"w.SetRoot(root)",
			}, "strconv"},
	}
	for _, c := range cases {
		body, uses := pushBody(pushRegion{id: "x", source: c.source, cardinality: c.card, entity: e, columns: c.columns}, c.base, "inputs.")
		for _, w := range c.want {
			if !strings.Contains(body, w) {
				t.Errorf("%s: body lacks %q:\n%s", c.name, w, body)
			}
		}
		if got := strings.Join(uses, ","); (c.imp == "" && got != "") || (c.imp != "" && !strings.Contains(got, c.imp)) {
			t.Errorf("%s: imports %q, want %q", c.name, got, c.imp)
		}
	}

	for _, c := range []struct {
		name, base, card, source string
		columns                  []string
	}{
		{"joined cite", "Tree", "list", "gpuQueue.resources + .rules", []string{"Job", "Kind"}},
		{"column names no field", "Tree", "list", "gpuQueue", []string{"Resource Name", "Wait/Elapsed"}},
		{"cite names no field", "Chip", "one", "gpuQueue.queued.ticketId", nil},
		{"widget with no generated shape", "Chart", "list", "gpuQueue.utilization", nil},
	} {
		if body, _ := pushBody(pushRegion{id: "x", source: c.source, cardinality: c.card, entity: e, columns: c.columns}, c.base, "inputs."); body != "" {
			t.Errorf("%s: generated a body the design does not determine:\n%s", c.name, body)
		}
	}
}
