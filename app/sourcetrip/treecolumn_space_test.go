package sourcetrip

import (
	"go/parser"
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/theme"
)

// TestTreeColumnSpaceWidthsDecode pins the reader side of the column-width
// model: a TreeColumn Width / MinWidth written as a theme.Active().Tokens.Space(…)
// call must decode like any other column key, not fail the whole literal (which
// would make the round-trip carry the SetColumns call verbatim and drop the
// designer's edits).
func TestTreeColumnSpaceWidthsDecode(t *testing.T) {
	snippets := []string{
		`[]inputs.TreeColumn{inputs.TreeColumn{Title: "Type", Sizing: inputs.ColumnFixed}}`,
		`[]inputs.TreeColumn{inputs.TreeColumn{Title: "Column", MinWidth: theme.Active().Tokens.Space(28)}}`,
		`[]inputs.TreeColumn{inputs.TreeColumn{Title: "Type", Width: theme.Active().Tokens.Space(20)}}`,
	}
	for _, src := range snippets {
		e, err := parser.ParseExpr(src)
		if err != nil {
			t.Fatalf("parse %q: %v", src, err)
		}
		if _, ok := decodeTreeColumnsLit(e); !ok {
			t.Errorf("decodeTreeColumnsLit rejected %q", src)
		}
	}
	// The Space(...) forms persist as the theme.SpaceValue storage string —
	// the same form layout spacing uses.
	cols := parseColumnsLit(t, snippets[1])
	if m, _ := cols[0].(map[string]interface{}); m["MinWidth"] != "space:28" {
		t.Errorf("MinWidth = %v (%T), want \"space:28\"", m["MinWidth"], m["MinWidth"])
	}
	cols = parseColumnsLit(t, snippets[2])
	if m, _ := cols[0].(map[string]interface{}); m["Width"] != "space:20" {
		t.Errorf("Width = %v (%T), want \"space:20\"", m["Width"], m["Width"])
	}
}

// TestTreeColumnSpaceWidthsRoundTrip covers the designer's persistence path
// for Space()-authored column widths: Go source -> props map -> Go source.
// The literal must come back byte-identically, the way every hand-authored
// page's SetColumns call does.
func TestTreeColumnSpaceWidthsRoundTrip(t *testing.T) {
	const src = `[]inputs.TreeColumn{` +
		`inputs.TreeColumn{Title: "Column", MinWidth: theme.Active().Tokens.Space(28)}, ` +
		`inputs.TreeColumn{Title: "Type", Sizing: inputs.ColumnFixed, Width: theme.Active().Tokens.Space(20)}, ` +
		`inputs.TreeColumn{Title: "Role", MinWidth: theme.Active().Tokens.Space(32)}}`
	cols := parseColumnsLit(t, src)
	got := emitSetColumnsLine("ChartChannels", cols)
	if want := "ChartChannels.SetColumns(" + src + ")"; got != want {
		t.Errorf("round trip:\n got %s\nwant %s", got, want)
	}
}

// TestTreeColumnSpaceWidthsNamed pins the named-role form: a width authored
// as theme.Active().Tokens.Space(theme.<Name>) persists as "space:<Name>" and
// re-emits as the same named call, never converged to its bare multiple.
func TestTreeColumnSpaceWidthsNamed(t *testing.T) {
	const name = "GapUnitTight"
	cols := parseColumnsLit(t, `[]inputs.TreeColumn{inputs.TreeColumn{Title: "A", Width: theme.Active().Tokens.Space(theme.GapUnitTight)}}`)
	if m, _ := cols[0].(map[string]interface{}); m["Width"] != "space:"+name {
		t.Errorf("Width = %v (%T), want \"space:%s\"", m["Width"], m["Width"], name)
	}
	out := emitSetColumnsLine("tree", cols)
	if want := "Width: theme.Active().Tokens.Space(theme." + name + ")"; !strings.Contains(out, want) {
		t.Errorf("emitted line missing %q:\n%s", want, out)
	}
}

// TestTreeColumnSpaceWidthsApply covers the live-widget side: the applier
// resolves the storage string against the active theme's tokens, passes an
// integer through unchanged, and rejects anything unparsable.
func TestTreeColumnSpaceWidthsApply(t *testing.T) {
	if got, ok := columnWidthPx("space:20"); !ok || got != theme.Active().Tokens.Space(20) {
		t.Errorf(`columnWidthPx("space:20") = %d, %v; want %d, true`,
			got, ok, theme.Active().Tokens.Space(20))
	}
	if got, ok := columnWidthPx(120); !ok || got != 120 {
		t.Errorf("columnWidthPx(120) = %d, %v; want 120, true", got, ok)
	}
	if _, ok := columnWidthPx("bogus"); ok {
		t.Error(`columnWidthPx("bogus") should report ok=false`)
	}
}

// TestTreeColumnIntWidthsUnchanged keeps the integer form exactly as it was:
// an int stays an int in the props map and emits as a bare pixel literal.
func TestTreeColumnIntWidthsUnchanged(t *testing.T) {
	cols := parseColumnsLit(t, `[]inputs.TreeColumn{inputs.TreeColumn{Title: "A", Width: 120, Flex: 2, MinWidth: 40, MaxWidth: 300}}`)
	m, _ := cols[0].(map[string]interface{})
	if w, ok := m["Width"].(int); !ok || w != 120 {
		t.Errorf("Width = %v (%T), want int 120", m["Width"], m["Width"])
	}
	out := emitSetColumnsLine("tree", cols)
	if want := "Width: 120, Flex: 2, MinWidth: 40, MaxWidth: 300"; !strings.Contains(out, want) {
		t.Errorf("emitted line missing %q:\n%s", want, out)
	}
}

// TestTreeColumnSpaceFlexRejected: Flex is a ratio, not geometry — it stays
// integer-only, so a Space(...) Flex must fail the whole literal.
func TestTreeColumnSpaceFlexRejected(t *testing.T) {
	e, err := parser.ParseExpr(`[]inputs.TreeColumn{inputs.TreeColumn{Title: "A", Flex: theme.Active().Tokens.Space(2)}}`)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := decodeTreeColumnsLit(e); ok {
		t.Error("a Space(...) Flex must not decode")
	}
}
