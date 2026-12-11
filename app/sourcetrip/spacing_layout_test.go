package sourcetrip

import (
	"go/ast"
	"go/parser"
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// TestLayoutSpacing_UnitBinding is the regression for binding a layout gap to the
// spacing base: a "space:N" prop must resolve to the themed pixels on the live
// canvas and emit as a theme.Active().Tokens.Space(N) call so the built app tracks
// the theme, while a legacy raw integer still emits a plain literal.
func TestLayoutSpacing_UnitBinding(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light()) // SpacingBase 4 → Space(3) = 12
	t.Cleanup(func() { theme.SetTheme(prev) })

	unit := map[string]interface{}{"layout": "Vertical", "spacing": "space:3"}
	if px := layoutSpacingPx(unit); px != 12 {
		t.Errorf("layoutSpacingPx(space:3) = %d, want 12 at base 4", px)
	}
	lines, _, _ := emitSpecialProps("*inputs.Container", "c", unit)
	if joined := strings.Join(lines, "\n"); !strings.Contains(joined, "c.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(3)))") {
		t.Errorf("unit gap must emit a theme-following call; got:\n%s", joined)
	}

	// A legacy raw integer stays a flat literal.
	raw := map[string]interface{}{"layout": "Vertical", "spacing": 10}
	if l, _, _ := emitSpecialProps("*inputs.Container", "c", raw); !strings.Contains(strings.Join(l, "\n"), "NewVerticalLayout(10)") {
		t.Errorf("raw gap should emit a literal; got:\n%s", strings.Join(l, "\n"))
	}
}

// TestLayoutSpacing_IntegerLiteralRoundTrip: a literal gap that is a whole
// multiple of the base unit reads as the token form the emitter writes (so
// goread(gowrite(goread(f))) == goread(f)); any other integer stays an integer
// and is written back as one.
func TestLayoutSpacing_IntegerLiteralRoundTrip(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light()) // SpacingBase 4
	t.Cleanup(func() { theme.SetTheme(prev) })

	for _, tc := range []struct {
		src  string
		want interface{}
		emit string
	}{
		{"8", "space:2", "Space(2)"},
		{"4", "space:1", "Space(1)"},
		{"20", "space:5", "Space(5)"},    // a whole multiple off the curated scale
		{"2", 2, "NewVerticalLayout(2)"}, // half a unit
		{"6", 6, "NewVerticalLayout(6)"}, // 1.5 units
		{"10", 10, "NewVerticalLayout(10)"},
		{"0", 0, "NewVerticalLayout(0)"},
		// A named gap reads back as itself and re-emits as the same named
		// call — never converged to its bare multiple. A numeric Space(4)
		// is never rewritten to a name (GapUnitDefault is 2 units, but the
		// authored 4 stays a bare multiple).
		{"theme.Active().Tokens.Space(theme.GapUnitTight)", "space:GapUnitTight", "Space(theme.GapUnitTight)"},
		{"theme.Active().Tokens.Space(theme.GapUnitDefault)", "space:GapUnitDefault", "Space(theme.GapUnitDefault)"},
		{"theme.Active().Tokens.Space(4)", "space:4", "Space(4)"},
	} {
		e, err := parser.ParseExpr(tc.src)
		if err != nil {
			t.Fatal(err)
		}
		got, ok := layoutSpacingFromArg(e)
		if !ok || got != tc.want {
			t.Errorf("read %s = %v (%v), want %v", tc.src, got, ok, tc.want)
			continue
		}
		props := map[string]interface{}{"layout": "Vertical", "spacing": got}
		lines, _, _ := emitSpecialProps("*inputs.Container", "c", props)
		if joined := strings.Join(lines, "\n"); !strings.Contains(joined, tc.emit) {
			t.Errorf("%s emitted %q, want it to contain %q", tc.src, joined, tc.emit)
		}
		// Fixed point: the emitted gap reads back to the same value.
		if got2, _ := layoutSpacingFromArg(mustSpacingArg(t, lines)); got2 != got {
			t.Errorf("%s: re-read %v, want %v", tc.src, got2, got)
		}
	}
}

// mustSpacingArg extracts the first argument of the emitted NewVerticalLayout.
func mustSpacingArg(t *testing.T, lines []string) ast.Expr {
	t.Helper()
	for _, l := range lines {
		if i := strings.Index(l, "SetLayout("); i >= 0 {
			e, err := parser.ParseExpr(strings.TrimPrefix(l[i:], "SetLayout"))
			if err != nil {
				t.Fatal(err)
			}
			return e.(*ast.ParenExpr).X.(*ast.CallExpr).Args[0]
		}
	}
	t.Fatal("no SetLayout line")
	return nil
}
