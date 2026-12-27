package conformance

import (
	"strings"
	"testing"
)

// colorSrc wraps a body in a file that imports image/color under the given
// local name, so a case can exercise an aliased import without repeating the
// preamble.
func colorSrc(alias, body string) string {
	imp := `"image/color"`
	if alias != "" {
		imp = alias + ` "image/color"`
	}
	return "package w\n\nimport (\n\t" + imp + "\n)\n\n" + body + "\n"
}

// TestCheckRawColors_Forms is the catch / don't-catch table. Every "catch" case
// is a way of writing a fixed colour that the old line regex missed; every
// "skip" case is a shape that must stay legal, because flagging it would push
// widget code away from the tint-of-a-token form that is correct.
func TestCheckRawColors_Forms(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		alias string
		body  string
		want  int
	}{
		// ── must catch ──────────────────────────────────────────────────────
		{"keyed hex RGBA", "", `var C = color.RGBA{R: 0x11, G: 0x22, B: 0x33, A: 0xff}`, 1},
		{"positional hex RGBA", "", `var C = color.RGBA{0x11, 0x22, 0x33, 0xff}`, 1},
		{"decimal channels", "", `var C = color.RGBA{R: 17, G: 34, B: 51, A: 255}`, 1},
		{"out-of-order fields", "", `var C = color.RGBA{A: 0xff, B: 0x33, R: 0x11, G: 0x22}`, 1},
		{"partial keyed", "", `var C = color.RGBA{R: 0x11}`, 1},
		{"NRGBA", "", `var C = color.NRGBA{R: 0x11, G: 0x22, B: 0x33, A: 0xff}`, 1},
		{"RGBA64", "", `var C = color.RGBA64{R: 0x1111, G: 0x2222, B: 0x3333, A: 0xffff}`, 1},
		{"Gray", "", `var C = color.Gray{Y: 0x80}`, 1},
		{"Alpha", "", `var C = color.Alpha{A: 0x80}`, 1},
		{"CMYK", "", `var C = color.CMYK{C: 0x10, M: 0x20, Y: 0x30, K: 0x40}`, 1},
		{"multi-line literal", "", "var C = color.RGBA{\n\tR: 0x11,\n\tG: 0x22,\n\tB: 0x33,\n\tA: 0xff,\n}", 1},
		{"named black", "", `var C = color.Black`, 1},
		{"named white", "", `var C = color.White`, 1},
		{"named transparent", "", `var C = color.Transparent`, 1},
		{"aliased import", "c", `var C = c.RGBA{R: 0x11, G: 0x22, B: 0x33, A: 0xff}`, 1},
		{"aliased named", "c", `var C = c.Black`, 1},
		{"elided type in slice", "", `var P = []color.RGBA{{R: 0x11, G: 0x22, B: 0x33, A: 0xff}, {R: 0x44, G: 0x55, B: 0x66, A: 0xff}}`, 2},
		{"elided type in array", "", `var P = [1]color.RGBA{{R: 0x11, G: 0x22, B: 0x33, A: 0xff}}`, 1},
		{"elided type in map", "", `var P = map[string]color.RGBA{"a": {R: 0x11, G: 0x22, B: 0x33, A: 0xff}}`, 1},

		// ── must NOT catch ──────────────────────────────────────────────────
		{"tint of a token, keyed", "", `var C = color.RGBA{R: tok.Primary.R, G: tok.Primary.G, B: tok.Primary.B, A: 0x60}`, 0},
		{"tint of a token, positional", "", `var C = color.RGBA{rc.R, rc.G, rc.B, 255}`, 0},
		{"zero sentinel", "", `var C = color.RGBA{}`, 0},
		{"transparent sentinel", "", `var C = color.RGBA{A: 0}`, 0},
		{"all-zero channels", "", `var C = color.RGBA{R: 0, G: 0, B: 0, A: 0}`, 0},
		{"comment mentioning a literal", "", "// color.RGBA{R: 0x11, G: 0x22} in prose\nvar X = 1", 0},
		{"string containing a literal", "", `var S = "color.RGBA{R: 0x11}"`, 0},
		{"a non-color struct of the same shape", "", `var C = other.RGBA{R: 0x11, G: 0x22, B: 0x33, A: 0xff}`, 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := fixtureRoot(t, Framework, map[string]string{"x.go": colorSrc(tc.alias, tc.body)})
			got := findingsIn(CheckRawColors(cfg), "x.go")
			if len(got) != tc.want {
				t.Errorf("findings = %d, want %d\nsrc:\n%s\ngot: %+v", len(got), tc.want, colorSrc(tc.alias, tc.body), got)
			}
		})
	}
}

// TestCheckRawColors_AuthoringCarveOut pins the one place a fixed colour is
// legal: as the payload of a theme.ColorValue being authored. The same literal
// must still fail once it reaches a paint call, which is the laundering route
// the carve-out would otherwise open.
func TestCheckRawColors_AuthoringCarveOut(t *testing.T) {
	t.Parallel()
	const preamble = "package w\n\nimport (\n\t\"image/color\"\n\n\t\"github.com/ricochet2200/glimmer/theme\"\n)\n\n"

	cases := []struct {
		name string
		body string
		want int
	}{
		{
			name: "LiteralColor in a variant override",
			body: "var V = catalog.Variant{FieldOverrides: []catalog.FieldOverride{{Field: \"Fill\", Value: theme.LiteralColor(color.RGBA{R: 0x11, G: 0x22, B: 0x33, A: 0xff})}}}",
			want: 0,
		},
		{
			name: "ColorValue{Literal} assigned to a field",
			body: "func f(b *Button) { b.Fill = theme.ColorValue{Literal: color.RGBA{R: 0x11, G: 0x22, B: 0x33, A: 0xff}} }",
			want: 0,
		},
		{
			name: "LiteralColor laundered inside a Draw call",
			body: "func (w *W) Draw(s canvas.Surface) { render.DrawBackgroundBorder(s, theme.LiteralColor(color.RGBA{R: 0x11, G: 0x22, B: 0x33, A: 0xff}), r) }",
			want: 1,
		},
		{
			name: "a bare literal in a Draw call",
			body: "func (w *W) Draw(s canvas.Surface) { render.DrawBackgroundBorder(s, color.RGBA{R: 0x11, G: 0x22, B: 0x33, A: 0xff}, r) }",
			want: 1,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := fixtureRoot(t, Framework, map[string]string{"x.go": preamble + tc.body + "\n"})
			got := findingsIn(CheckRawColors(cfg), "x.go")
			if len(got) != tc.want {
				t.Errorf("findings = %d, want %d\ngot: %+v", len(got), tc.want, got)
			}
		})
	}
}

// TestCheckRawColors_GeneratedFilesStayInScope pins the deliberate asymmetry:
// raw-color is the one rule that does NOT skip .glimmer.go. The designer emits
// colour as a ColorValue, so a bare literal in a generated page is always a bug
// — while the ColorValue a custom picker choice emits is exactly the carve-out.
func TestCheckRawColors_GeneratedFilesStayInScope(t *testing.T) {
	t.Parallel()
	const preamble = "package w\n\nimport (\n\t\"image/color\"\n\n\t\"github.com/ricochet2200/glimmer/theme\"\n)\n\n"
	cfg := fixtureRoot(t, Framework, map[string]string{
		"bad.glimmer.go":  preamble + "func (p *P) Build() { p.SetStyle(&render.Style{BackgroundColor: &color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}}) }\n",
		"good.glimmer.go": preamble + "func (p *P) Build() { p.Fill = theme.ColorValue{Literal: color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}} }\n",
	})
	got := CheckRawColors(cfg)
	if n := len(findingsIn(got, "bad.glimmer.go")); n != 1 {
		t.Errorf("a bare literal in a generated page must flag, got %d: %+v", n, got)
	}
	if n := len(findingsIn(got, "good.glimmer.go")); n != 0 {
		t.Errorf("a ColorValue field assignment is the authored form, must not flag, got %d", n)
	}
}

// TestCheckRawColors_MessageNamesTheLadder keeps the finding text pointing at
// all three legal outcomes, since it is what the fix harness reads back.
func TestCheckRawColors_MessageNamesTheLadder(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Framework, map[string]string{
		"x.go": colorSrc("", `var C = color.RGBA{R: 0x11, G: 0x22, B: 0x33, A: 0xff}`),
	})
	got := findingsIn(CheckRawColors(cfg), "x.go")
	if len(got) != 1 {
		t.Fatalf("want 1 finding, got %d", len(got))
	}
	for _, want := range []string{"Tokens", "derive", "ColorValue"} {
		if !strings.Contains(got[0].Message, want) {
			t.Errorf("message %q does not mention %q", got[0].Message, want)
		}
	}
}
