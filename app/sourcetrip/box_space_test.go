package sourcetrip

import (
	"testing"

	"github.com/ricochet2200/glimmer/theme"
)

// TestPaddingWholeUnitsEmitAsSpace: padding that is a whole multiple of the
// base unit emits as the theme-following Space form (the same convergence
// layoutSpacingExpr applies to layout gaps), while scale rungs, off-scale
// values and the zero no-padding sentinel are unchanged.
func TestPaddingWholeUnitsEmitAsSpace(t *testing.T) {
	sm := map[string]interface{}{
		"padLeft": 20, "padTop": 28, "padRight": 3, "padBottom": 0,
	}
	lit, ok := emitBoxLit(sm, "pad")
	if !ok {
		t.Fatal("emitBoxLit reported no box")
	}
	want := "render.Box{Left: theme.Active().Tokens.Space(5), Top: theme.Active().Tokens.Space(7), Right: 3, Bottom: 0}"
	if lit != want {
		t.Errorf("emitBoxLit:\n got: %s\nwant: %s", lit, want)
	}
	// A scale rung keeps the Space form the theme table resolves.
	sm = map[string]interface{}{"padLeft": 2}
	if lit, _ := emitBoxLit(sm, "pad"); lit != "render.Box{Left: theme.Active().Tokens.Space(0.5)}" {
		t.Errorf("scale rung emitted %q, want the Space(0.5) form", lit)
	}
	// The Space form reads back to the same pixel map: Space(5) resolves to
	// 20 against the active theme, so the emission above is a fixed point.
	if got := theme.Active().Tokens.Space(5); got != 20 {
		t.Fatalf("Space(5) resolves to %d against the active theme, want 20", got)
	}
	if got := theme.Active().Tokens.Space(7); got != 28 {
		t.Fatalf("Space(7) resolves to %d against the active theme, want 28", got)
	}
	for px, units := range map[int]float64{20: 5, 28: 7} {
		v, ok := wholeUnitSpace(px)
		if !ok || v.Units != units {
			t.Errorf("wholeUnitSpace(%d) = %+v, %v — want %v whole units", px, v, ok, units)
		}
	}
	if _, ok := wholeUnitSpace(3); ok {
		t.Error("wholeUnitSpace(3) succeeded, want the raw literal")
	}
	if _, ok := wholeUnitSpace(0); ok {
		t.Error("wholeUnitSpace(0) succeeded, want the zero sentinel")
	}
}
