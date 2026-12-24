package sourcetrip

import (
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/inputs"
)

// alignLiteral extracts the `[]inputs.TreeColumn{…}` literal back out of an
// emitted SetColumns line so the round trip can be closed.
func alignLiteral(t *testing.T, line string) string {
	t.Helper()
	i := strings.Index(line, "[]inputs.TreeColumn{")
	if i < 0 {
		t.Fatalf("emitted line carries no column literal:\n%s", line)
	}
	if !strings.HasSuffix(line, ")") {
		t.Fatalf("emitted line is not a SetColumns call:\n%s", line)
	}
	return line[i : len(line)-1]
}

// TestTreeColumnAlignRoundTrip: ColumnAlign is a column knob a hand-authored
// page sets, and glimmer now makes ColumnAlignAuto the zero value — so an
// explicit Align must survive parse and emit byte-identically, while Auto
// (omitted or hand-written) stays implicit the way FilterKindAuto does.
func TestTreeColumnAlignRoundTrip(t *testing.T) {
	cols := parseColumnsLit(t, `[]inputs.TreeColumn{`+
		`{Title: "L", Align: inputs.ColumnAlignLeft}, `+
		`{Title: "C", Align: inputs.ColumnAlignCenter}, `+
		`{Title: "R", Align: inputs.ColumnAlignRight}}`)
	for i, want := range []string{"Left", "Center", "Right"} {
		m, _ := cols[i].(map[string]interface{})
		if m["Align"] != want {
			t.Errorf("column %d Align prop = %v, want %q", i, m["Align"], want)
		}
	}
	out := emitSetColumnsLine("tree", cols)
	for _, want := range []string{
		"Align: inputs.ColumnAlignLeft",
		"Align: inputs.ColumnAlignCenter",
		"Align: inputs.ColumnAlignRight",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("emitted line missing %q:\n%s", want, out)
		}
	}
	// The round trip closes: re-parsing the emitted literal reproduces the
	// same props, so Left comes back byte-identically.
	again := parseColumnsLit(t, alignLiteral(t, out))
	for i, want := range []string{"Left", "Center", "Right"} {
		m, _ := again[i].(map[string]interface{})
		if m["Align"] != want {
			t.Errorf("re-parsed column %d Align prop = %v, want %q", i, m["Align"], want)
		}
	}
}

// TestTreeColumnAlignAutoStaysImplicit: an omitted Align and a hand-written
// inputs.ColumnAlignAuto both store "Auto" and emit no `Align:` — the zero
// value stays out of the literal so migrating a page does not churn every
// column with a redundant Align.
func TestTreeColumnAlignAutoStaysImplicit(t *testing.T) {
	cols := parseColumnsLit(t, `[]inputs.TreeColumn{`+
		`{Title: "Omit"}, {Title: "A", Align: inputs.ColumnAlignAuto}}`)
	if pm, _ := cols[0].(map[string]interface{}); pm["Align"] != nil {
		t.Errorf("omitted Align prop = %v, want absent", pm["Align"])
	}
	if pm, _ := cols[1].(map[string]interface{}); pm["Align"] != "Auto" {
		t.Errorf("hand-written Auto prop = %v, want \"Auto\"", pm["Align"])
	}
	out := emitSetColumnsLine("tree", cols)
	if strings.Contains(out, "Align:") {
		t.Errorf("Auto should stay implicit, got:\n%s", out)
	}
	if !strings.Contains(out, `Title: "Omit"`) || !strings.Contains(out, `Title: "A"`) {
		t.Errorf("titles lost:\n%s", out)
	}
}

// TestApplyTreeColumnsLeftIsExplicit: the props name "Left" (or its enum
// spelling) sets ColumnAlignLeft on the live column; an absent Align leaves
// the zero value, ColumnAlignAuto.
func TestApplyTreeColumnsLeftIsExplicit(t *testing.T) {
	tt := inputs.NewTree("t")
	applyTreeColumns(tt, map[string]interface{}{"Columns": []interface{}{
		map[string]interface{}{"Title": "A", "Align": "Left"},
		map[string]interface{}{"Title": "B", "Align": "ColumnAlignLeft"},
		map[string]interface{}{"Title": "C"},
	}})
	cols := tt.Columns()
	if len(cols) != 3 {
		t.Fatalf("live columns = %+v, want 3", cols)
	}
	if cols[0].Align != inputs.ColumnAlignLeft {
		t.Errorf("Align prop \"Left\" = %v, want ColumnAlignLeft", cols[0].Align)
	}
	if cols[1].Align != inputs.ColumnAlignLeft {
		t.Errorf("Align prop \"ColumnAlignLeft\" = %v, want ColumnAlignLeft", cols[1].Align)
	}
	if cols[2].Align != inputs.ColumnAlignAuto {
		t.Errorf("absent Align = %v, want ColumnAlignAuto", cols[2].Align)
	}
}
