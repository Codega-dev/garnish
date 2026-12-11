package goread

import (
	"fmt"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/app/sourcetrip"
)

// TestTokenRefStyleRoundTrip covers a root SetStyle whose color is a theme-token
// reference (`&tok.SurfaceDim`) rather than a color.RGBA literal — the
// form hand-written pages use (`bg := tok.SurfaceDim; …&bg`, inlined). It
// used to fail the parse outright ("BackgroundColor: expected composite
// literal"), blocking glimmerize on any page with a token-bound style. goread
// now decodes it to the canonical ColorRef the *ColorToken fields carry, and
// gowrite re-emits it as a live token binding that round-trips stably.
func TestTokenRefStyleRoundTrip(t *testing.T) {
	const src = `package pages

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

func (authPage *AuthPage) Build() {
	authPage.SetStyle(&render.Style{BackgroundColor: &tok.SurfaceDim})
	card := inputs.NewContainer("auth-card")
	authPage.AddChild(card)
}
`
	reg := catalog.New()
	doc, err := ParseSource("auth_page.glimmer.go", []byte(src), reg)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	style, _ := doc.Root.Props[sourcetrip.StyleKey].(map[string]interface{})
	if got := fmt.Sprint(style["background"]); got != "token:Theme/SurfaceDim" {
		t.Fatalf("decoded background = %q, want token:Theme/SurfaceDim", got)
	}

	out, err := gowrite.Build("auth_page.glimmer.go", doc, reg, "pages")
	if err != nil {
		t.Fatalf("gowrite: %v", err)
	}
	if !strings.Contains(string(out), `BackgroundColorToken: "token:Theme/SurfaceDim"`) {
		t.Errorf("emitted source lost the token binding:\n%s", out)
	}

	doc2, err := ParseSource("auth_page.glimmer.go", out, reg)
	if err != nil {
		t.Fatalf("re-parse of emitted source failed: %v", err)
	}
	s2, _ := doc2.Root.Props[sourcetrip.StyleKey].(map[string]interface{})
	if got := fmt.Sprint(s2["background"]); got != "token:Theme/SurfaceDim" {
		t.Errorf("background not stable across round-trip: %q", got)
	}
	if doc2.FindByID("auth-card") == nil {
		t.Error("auth-card child lost on round-trip")
	}
}

// TestLegacyTokenNameMigratesOnRead covers a designed file written before the
// 2026-11 rename: the style string "token:Theme/SurfaceContainer", a
// theme.ColorValue{Token: "SurfaceContainer"} field and a `&tok.SurfaceContainer`
// selector all read as SurfaceDim (theme.LegacyColorToken), and the save
// writes only the new name.
func TestLegacyTokenNameMigratesOnRead(t *testing.T) {
	const legacy = "SurfaceContainer"
	for _, style := range []string{
		`BackgroundColorToken: "token:Theme/` + legacy + `"`,
		`BackgroundColor: &tok.` + legacy,
	} {
		src := `package pages

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

func (authPage *AuthPage) Build() {
	authPage.SetStyle(&render.Style{` + style + `})
	title := inputs.NewLabel("auth-title")
	title.TextColor = theme.ColorValue{Token: "` + legacy + `"}
	authPage.AddChild(title)
}
`
		reg := catalog.New()
		doc, err := ParseSource("auth_page.glimmer.go", []byte(src), reg)
		if err != nil {
			t.Fatalf("%s: parse failed: %v", style, err)
		}
		st, _ := doc.Root.Props[sourcetrip.StyleKey].(map[string]interface{})
		if got := fmt.Sprint(st["background"]); got != "token:Theme/SurfaceDim" {
			t.Errorf("%s: decoded background = %q, want token:Theme/SurfaceDim", style, got)
		}
		title := doc.FindByID("auth-title")
		if title == nil {
			t.Fatalf("%s: auth-title lost", style)
		}
		if got := fmt.Sprint(title.Props["TextColor"]); got != "token:Theme/SurfaceDim" {
			t.Errorf("%s: decoded TextColor = %q, want token:Theme/SurfaceDim", style, got)
		}

		out, err := gowrite.Build("auth_page.glimmer.go", doc, reg, "pages")
		if err != nil {
			t.Fatalf("%s: gowrite: %v", style, err)
		}
		if strings.Contains(string(out), legacy) {
			t.Errorf("%s: saved source still names the retired token:\n%s", style, out)
		}
		for _, want := range []string{`BackgroundColorToken: "token:Theme/SurfaceDim"`, `theme.ColorValue{Token: "SurfaceDim"}`} {
			if !strings.Contains(string(out), want) {
				t.Errorf("%s: saved source lacks %s:\n%s", style, want, out)
			}
		}
	}
}
