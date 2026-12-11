package sourcetrip

import (
	"go/parser"
	"strings"
	"testing"
)

// parseColumnsLit parses a `[]inputs.TreeColumn{…}` source snippet into the
// props-level []interface{} of maps decodeTreeColumnsLit produces.
func parseColumnsLit(t *testing.T, src string) []interface{} {
	t.Helper()
	e, err := parser.ParseExpr(src)
	if err != nil {
		t.Fatalf("parse %q: %v", src, err)
	}
	cols, ok := decodeTreeColumnsLit(e)
	if !ok {
		t.Fatalf("decodeTreeColumnsLit rejected %q", src)
	}
	return cols
}

// TestTreeColumnSizingRoundTrip covers the designer's persistence path for the
// column-sizing model: Go source -> props map -> Go source. A field the decoder
// or emitter forgets is silently dropped on the next save, so every sizing knob
// needs to survive the round trip.
func TestTreeColumnSizingRoundTrip(t *testing.T) {
	const src = `[]inputs.TreeColumn{` +
		`{Title: "Name", Sizing: inputs.ColumnFixed, Width: 120, MinWidth: 40, MaxWidth: 300}, ` +
		`{Title: "Notes", Sizing: inputs.ColumnStretch, Flex: 3}, ` +
		`{Title: "Type", Sizing: inputs.ColumnContent}}`

	cols := parseColumnsLit(t, src)
	if len(cols) != 3 {
		t.Fatalf("decoded %d columns, want 3", len(cols))
	}

	first, _ := cols[0].(map[string]interface{})
	for key, want := range map[string]interface{}{
		"Sizing": "Fixed", "Width": 120, "MinWidth": 40, "MaxWidth": 300,
	} {
		if got := first[key]; got != want {
			t.Errorf("column 0 %s = %v (%T), want %v", key, got, got, want)
		}
	}
	if second, _ := cols[1].(map[string]interface{}); second["Sizing"] != "Stretch" || second["Flex"] != 3 {
		t.Errorf("column 1 = %v, want Sizing Stretch / Flex 3", second)
	}

	out := emitSetColumnsLine("tree", cols)
	for _, want := range []string{
		"Sizing: inputs.ColumnFixed", "Width: 120", "MinWidth: 40", "MaxWidth: 300",
		"Sizing: inputs.ColumnStretch", "Flex: 3",
		"Sizing: inputs.ColumnContent",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("emitted line missing %q:\n%s", want, out)
		}
	}
}

// TestTreeColumnAutoStaysImplicit keeps ColumnAuto — the zero value and the
// overwhelmingly common case — out of the emitted literal, so migrating a page
// doesn't churn every column with a redundant `Sizing: inputs.ColumnAuto`.
func TestTreeColumnAutoStaysImplicit(t *testing.T) {
	cols := parseColumnsLit(t, `[]inputs.TreeColumn{{Title: "Name", Sizing: inputs.ColumnAuto}, {Title: "Other"}}`)
	out := emitSetColumnsLine("tree", cols)
	if strings.Contains(out, "Sizing:") {
		t.Errorf("ColumnAuto should stay implicit, got:\n%s", out)
	}
	if !strings.Contains(out, `Title: "Name"`) || !strings.Contains(out, `Title: "Other"`) {
		t.Errorf("titles lost:\n%s", out)
	}
}

// TestColumnSizingNameMapping pins the props spelling against the enum. Props
// carry the NAME, so a reordered enum must not repoint persisted columns.
func TestColumnSizingNameMapping(t *testing.T) {
	for _, name := range columnSizingNames {
		if got := columnSizingName(columnSizingFromName(name)); got != name {
			t.Errorf("round trip %q -> %q", name, got)
		}
	}
	if got := columnSizingFromName("nonsense"); got != 0 {
		t.Errorf("unknown sizing = %v, want ColumnAuto (0)", got)
	}
}

// TestTreeColumnFilterKindRoundTrip: FilterKind, NoFilter and Align are column
// knobs a hand-authored page sets (pages/tickets.glimmer.go forces Name to a
// text filter); the reader and emitter both have to carry them or a designer
// save deletes the filter configuration.
func TestTreeColumnFilterKindRoundTrip(t *testing.T) {
	const src = `[]inputs.TreeColumn{` +
		`{Title: "Name", Sortable: true, FilterKind: inputs.FilterKindText}, ` +
		`{Title: "Qty", NoFilter: true, Align: inputs.ColumnAlignRight}}`
	cols := parseColumnsLit(t, src)
	out := emitSetColumnsLine("tree", cols)
	for _, want := range []string{"FilterKind: inputs.FilterKindText", "NoFilter: true", "Align: inputs.ColumnAlignRight"} {
		if !strings.Contains(out, want) {
			t.Errorf("emitted line missing %q:\n%s", want, out)
		}
	}
}

// TestTreeColumnUnknownKeyIsNotModelled: a column key the reader does not model
// fails the whole literal (so goread carries the call verbatim) rather than
// being silently dropped from a narrower rebuilt literal.
func TestTreeColumnUnknownKeyIsNotModelled(t *testing.T) {
	e, err := parser.ParseExpr(`[]inputs.TreeColumn{{Title: "A", Bogus: 1}}`)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := decodeTreeColumnsLit(e); ok {
		t.Fatal("a column with an unmodelled key must not decode")
	}
}
