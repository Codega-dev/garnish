package goread

import (
	"go/parser"
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

func TestReadBoxNamedSide(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light()) // SpacingBase 4: Space(2)=8
	t.Cleanup(func() { theme.SetTheme(prev) })

	e, err := parser.ParseExpr(`render.Box{Left: theme.Active().Tokens.Space(theme.InsetUnitSm), Top: theme.Active().Tokens.Space(2)}`)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]interface{}{}
	if err := decodeBoxLit(e, "pad", out); err != nil {
		t.Fatalf("decodeBoxLit: %v", err)
	}
	// A named side keeps its role; a numeric side keeps folding to pixels.
	if out["padLeft"] != "space:InsetUnitSm" {
		t.Errorf("padLeft = %v (%T), want space:InsetUnitSm", out["padLeft"], out["padLeft"])
	}
	if out["padTop"] != 8 {
		t.Errorf("padTop = %v (%T), want 8", out["padTop"], out["padTop"])
	}
	// On the canvas the named side resolves to the same pixels as its
	// numeric form.
	sv, ok := theme.ParseSpaceValue(out["padLeft"].(string))
	if !ok {
		t.Fatalf("ParseSpaceValue(%q) failed", out["padLeft"])
	}
	if got, want := sv.Resolve(theme.Active().Tokens), out["padTop"]; got != want {
		t.Errorf("named side resolves to %d px, numeric form is %v px", got, want)
	}
}

func TestReadBoxUnknownName(t *testing.T) {
	e, err := parser.ParseExpr(`render.Box{Left: theme.Active().Tokens.Space(theme.NoSuchUnit)}`)
	if err != nil {
		t.Fatal(err)
	}
	err = decodeBoxLit(e, "pad", map[string]interface{}{})
	if err == nil {
		t.Fatal("unknown spacing name parsed, want a parse error")
	}
	if !strings.Contains(err.Error(), "theme.SpaceUnitNames") {
		t.Errorf("error = %q, want it to name theme.SpaceUnitNames", err)
	}
}
