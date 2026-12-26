package conformance

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/models/gowrite"
	glimtheme "github.com/ricochet2200/glimmer/theme"
)

// vocabPreamble imports both vocabularies a fixture needs: theme for the
// token spellings, catalog for ApplyVariant. The catalog import is bound as
// catalog (and aliased in one case) so importsPkg resolution is exercised.
const vocabPreamble = "package w\n\nimport (\n\t\"github.com/ricochet2200/glimmer/catalog\"\n\t\"github.com/ricochet2200/glimmer/theme\"\n)\n\n"

// TestUnknownColorToken_Forms is the catch / don't-catch table for colour
// tokens. Every "catch" case is a spelling of a token the theme does not
// define; every "skip" case must stay legal, because flagging it would push
// widget code away from the variable and literal forms that are correct.
func TestUnknownColorToken_Forms(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		body string
		want int
	}{
		// ── must catch ──────────────────────────────────────────────
		{"keyed token, qualified type", `var _ = theme.ColorValue{Token: "Tertiary"}`, 1},
		{"keyed token, misspelt case, bare type", `var _ = ColorValue{Token: "primary"}`, 1},
		{"TokenColor call", `var _ = theme.TokenColor("Nope")`, 1},
		{"bare TokenColor call", `var _ = TokenColor("Nope")`, 1},
		{"ColorToken conversion", `var _ = theme.ColorToken("Nope")`, 1},
		{"bare ColorToken conversion", `var _ = ColorToken("Nope")`, 1},
		{"aliased theme import", "import th \"github.com/ricochet2200/glimmer/theme\"\nvar _ = th.ColorValue{Token: \"Tertiary\"}", 1},

		// ── must NOT catch ──────────────────────────────────────────
		{"valid token", `var _ = theme.ColorValue{Token: "Primary"}`, 0},
		{"valid token conversion", `var _ = theme.ColorToken("Primary")`, 0},
		{"variable token", "var _ = theme.ColorValue{Token: tok}", 0},
		{"variable TokenColor arg", "var _ = theme.TokenColor(tok)", 0},
		{"literal payload", "var _ = theme.ColorValue{Literal: c}", 0},
		{"other key", `var _ = theme.ColorValue{Dim: "Nope"}`, 0},
		{"other struct, same key", `var _ = other.ColorValue{Token: "Nope"}`, 0},
		{"other function, same name shape", `var _ = other.TokenColor("Nope")`, 0},
		{"comment mentioning a token", "// theme.ColorValue{Token: \"Tertiary\"} in prose\nvar x = 1", 0},
		{"string containing a token", `var s = "theme.ColorValue{Token: \"Tertiary\"}"`, 0},
	}

	for _, tier := range []Tier{Framework, Consumer} {
		tier := tier
		t.Run(tier.String(), func(t *testing.T) {
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					src := vocabPreamble + tc.body + "\n"
					if strings.HasPrefix(tc.body, "import ") {
						src = "package w\n\n" + tc.body + "\n"
					}
					cfg := fixtureRoot(t, tier, map[string]string{"x.go": src})
					got := findingsIn(CheckUnknownColorToken(cfg), "x.go")
					if len(got) != tc.want {
						t.Errorf("findings = %d, want %d\nsrc:\n%s\ngot: %+v", len(got), tc.want, src, got)
					}
					for _, f := range got {
						if f.Severity != Blocking {
							t.Errorf("unknown-color-token must be Blocking, got %v", f.Severity)
						}
					}
				})
			}
		})
	}
}

// TestUnknownColorToken_GeneratedFilesStayInScope pins the deliberate
// asymmetry the plan calls out: the token rule covers every file INCLUDING
// *.glimmer.go (a designer save deletes the bad statement there), while a
// *_test.go never reports (the shared walk skips test files).
func TestUnknownColorToken_GeneratedFilesStayInScope(t *testing.T) {
	t.Parallel()
	for _, tier := range []Tier{Framework, Consumer} {
		tier := tier
		t.Run(tier.String(), func(t *testing.T) {
			cfg := fixtureRoot(t, tier, map[string]string{
				"x.glimmer.go": vocabPreamble + "var _ = theme.ColorValue{Token: \"Tertiary\"}\n",
				"x_test.go":    vocabPreamble + "var _ = theme.ColorValue{Token: \"Tertiary\"}\n",
			})
			if n := len(findingsIn(CheckUnknownColorToken(cfg), "x.glimmer.go")); n != 1 {
				t.Errorf("unknown token in a generated page must flag, got %d", n)
			}
			if n := len(findingsIn(CheckUnknownColorToken(cfg), "x_test.go")); n != 0 {
				t.Errorf("a _test.go file is out of scope, must not flag, got %d", n)
			}
		})
	}
}

// TestUnknownColorToken_Ignored pins the escape hatch: a conformance:ignore
// directive on the line above (or trailing on the finding's own line)
// suppresses the finding, with the reason travelling with the code.
func TestUnknownColorToken_Ignored(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Framework, map[string]string{
		"above.go":    vocabPreamble + "// conformance:ignore unknown-color-token -- run-time theme, registered at startup\nvar _ = theme.ColorValue{Token: \"Tertiary\"}\n",
		"trailing.go": vocabPreamble + "var _ = theme.ColorValue{Token: \"Tertiary\"} // conformance:ignore unknown-color-token -- run-time theme\n",
		"other.go":    vocabPreamble + "// conformance:ignore unknown-variant -- wrong rule, must not excuse this\nvar _ = theme.ColorValue{Token: \"Tertiary\"}\n",
	})
	if got := CheckUnknownColorToken(cfg); len(got) != 1 {
		t.Fatalf("want exactly the wrong-rule finding, got %+v", got)
	} else if got[0].File != "" && !strings.HasSuffix(got[0].File, "other.go") {
		t.Errorf("the surviving finding must be other.go, got %s", got[0].File)
	}
}

// TestUnknownVariant_Forms is the catch / don't-catch table for variant
// names. Only a call whose base AND name are both string literals can be
// checked statically; anything else may resolve at run time and is skipped,
// never guessed.
func TestUnknownVariant_Forms(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		body string
		want int
	}{
		// ── must catch ──────────────────────────────────────────────
		{`unknown variant, known base`, `func f(b any) { catalog.ApplyVariant(b, "Button", "NoSuchVariant") }`, 1},
		{`unknown base`, `func f(b any) { catalog.ApplyVariant(b, "NoSuchWidget", "Filled") }`, 1},
		{`aliased catalog import`, "import glimcat \"github.com/ricochet2200/glimmer/catalog\"\nfunc f(b any) { glimcat.ApplyVariant(b, \"Button\", \"NoSuchVariant\") }", 1},

		// ── must NOT catch ──────────────────────────────────────────
		{`known pair`, `func f(b any) { catalog.ApplyVariant(b, "Button", "Filled") }`, 0},
		{`variable base and name`, `func f(b, base, name any) { catalog.ApplyVariant(b, base, name) }`, 0},
		{`variable name`, `func f(b any, name string) { catalog.ApplyVariant(b, "Button", name) }`, 0},
		{`variable base`, `func f(b any, base string) { catalog.ApplyVariant(b, base, "Filled") }`, 0},
		{`other package's ApplyVariant`, `func f(b any) { other.ApplyVariant(b, "Button", "NoSuchVariant") }`, 0},
		{`comment mentioning a call`, "// catalog.ApplyVariant(b, \"Button\", \"NoSuchVariant\") in prose\nvar x = 1", 0},
	}

	for _, tier := range []Tier{Framework, Consumer} {
		tier := tier
		t.Run(tier.String(), func(t *testing.T) {
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					src := vocabPreamble + tc.body + "\n"
					if strings.HasPrefix(tc.body, "import ") {
						src = "package w\n\n" + tc.body + "\n"
					}
					cfg := fixtureRoot(t, tier, map[string]string{"x.go": src})
					got := findingsIn(CheckUnknownVariant(cfg), "x.go")
					if len(got) != tc.want {
						t.Errorf("findings = %d, want %d\nsrc:\n%s\ngot: %+v", len(got), tc.want, src, got)
					}
					for _, f := range got {
						if f.Severity != Blocking {
							t.Errorf("unknown-variant must be Blocking, got %v", f.Severity)
						}
						if !strings.Contains(f.Message, "Button") && !strings.Contains(f.Message, "NoSuchWidget") {
							t.Errorf("message must name the base, got %q", f.Message)
						}
					}
				})
			}
		})
	}
}

// TestUnknownVariant_GeneratedFilesStayInScope pins that the variant rule,
// like the token rule, covers *.glimmer.go (a bad name there survives the
// round trip untouched) while *_test.go stays out of scope.
func TestUnknownVariant_GeneratedFilesStayInScope(t *testing.T) {
	t.Parallel()
	for _, tier := range []Tier{Framework, Consumer} {
		tier := tier
		t.Run(tier.String(), func(t *testing.T) {
			cfg := fixtureRoot(t, tier, map[string]string{
				"x.glimmer.go": vocabPreamble + "func f(b any) { catalog.ApplyVariant(b, \"Button\", \"NoSuchVariant\") }\n",
				"x_test.go":    vocabPreamble + "func f(b any) { catalog.ApplyVariant(b, \"Button\", \"NoSuchVariant\") }\n",
			})
			if n := len(findingsIn(CheckUnknownVariant(cfg), "x.glimmer.go")); n != 1 {
				t.Errorf("unknown variant in a generated page must flag, got %d", n)
			}
			if n := len(findingsIn(CheckUnknownVariant(cfg), "x_test.go")); n != 0 {
				t.Errorf("a _test.go file is out of scope, must not flag, got %d", n)
			}
		})
	}
}

// TestUnknownVariant_Ignored pins the escape hatch for the run-time-only
// case: a designer-authored custom variant registered at startup is unknown
// to the init-time registry, so the line carries its reason with it.
func TestUnknownVariant_Ignored(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Framework, map[string]string{
		"above.go":    vocabPreamble + "func f(b any) {\n// conformance:ignore unknown-variant -- custom variant, registered by the app at startup\ncatalog.ApplyVariant(b, \"Button\", \"NoSuchVariant\")\n}\n",
		"trailing.go": vocabPreamble + "func f(b any) { catalog.ApplyVariant(b, \"Button\", \"NoSuchVariant\") } // conformance:ignore unknown-variant -- custom variant\n",
		"other.go":    vocabPreamble + "func f(b any) { catalog.ApplyVariant(b, \"Button\", \"NoSuchVariant\") } // conformance:ignore unknown-color-token -- wrong rule\n",
	})
	got := CheckUnknownVariant(cfg)
	if len(got) != 1 {
		t.Fatalf("want exactly the wrong-rule finding, got %+v", got)
	}
	if !strings.HasSuffix(got[0].File, "other.go") {
		t.Errorf("the surviving finding must be other.go, got %s", got[0].File)
	}
}

// TestUnknownColorTokenMessageListsValidTokens pins the message contract the
// fix harness reads back: the valid-token list after "valid tokens: " is
// exactly theme.AllColorTokens, so the rule cannot drift from the theme.
func TestUnknownColorTokenMessageListsValidTokens(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Framework, map[string]string{
		"x.go": vocabPreamble + "var _ = theme.ColorValue{Token: \"Tertiary\"}\n",
	})
	got := findingsIn(CheckUnknownColorToken(cfg), "x.go")
	if len(got) != 1 {
		t.Fatalf("want 1 finding, got %d: %+v", len(got), got)
	}
	const prefix = "valid tokens: "
	idx := strings.Index(got[0].Message, prefix)
	if idx < 0 {
		t.Fatalf("message %q does not list valid tokens", got[0].Message)
	}
	msgTokens := strings.Split(got[0].Message[idx+len(prefix):], ", ")
	var want []string
	for _, tok := range glimtheme.AllColorTokens() {
		want = append(want, string(tok))
	}
	sort.Strings(want)
	if len(msgTokens) != len(want) {
		t.Fatalf("message lists %d tokens, theme has %d:\nmsg: %v\nwant: %v", len(msgTokens), len(want), msgTokens, want)
	}
	for i := range want {
		if msgTokens[i] != want[i] {
			t.Fatalf("message token list differs from theme.AllColorTokens:\nmsg: %v\nwant: %v", msgTokens, want)
		}
	}
}

// TestUnknownVariantMessageNamesValidVariants pins that an unknown-variant
// finding names the base and the variants that do exist, so the fix has
// somewhere to go without opening the catalog.
func TestUnknownVariantMessageNamesValidVariants(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Framework, map[string]string{
		"x.go": vocabPreamble + "func f(b any) { catalog.ApplyVariant(b, \"Button\", \"NoSuchVariant\") }\n",
	})
	got := findingsIn(CheckUnknownVariant(cfg), "x.go")
	if len(got) != 1 {
		t.Fatalf("want 1 finding, got %d: %+v", len(got), got)
	}
	if !strings.Contains(got[0].Message, `"Button"`) || !strings.Contains(got[0].Message, `"NoSuchVariant"`) {
		t.Errorf("message must name base and variant, got %q", got[0].Message)
	}
	if !strings.Contains(got[0].Message, "Filled") {
		t.Errorf("message must list the variants that do exist (want Filled), got %q", got[0].Message)
	}
}

// TestUnknownTokenRefStrings covers the two ref forms the rule gained: a
// "token:Theme/<name>" string literal anywhere (here a render.Style
// BackgroundColorToken) and the literal argument of ColorRef / ColorRefPtr.
// A token name and a swatch display name ("Surface Dim") are valid.
func TestUnknownTokenRefStrings(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, body string
		want       int
	}{
		{"style token field", `var _ = Style{BackgroundColorToken: "token:Theme/Tertiary"}`, 1},
		{"ColorRef arg", `var _ = theme.ColorRef("token:Theme/Tertiary")`, 1},
		{"ColorRefPtr arg", `var _ = theme.ColorRefPtr("token:Theme/Nope")`, 1},
		{"ColorRef non-ref arg", `var _ = theme.ColorRef("Tertiary")`, 1},
		{"conditional value", `var _ = catalog.Conditional{When: "x", Value: "token:Theme/Nope"}`, 1},
		{"ref in a Token key, one finding", `var _ = theme.ColorValue{Token: "token:Theme/Nope"}`, 1},

		{"valid token ref", `var _ = Style{BackgroundColorToken: "token:Theme/Primary"}`, 0},
		{"display name ref", `var _ = Style{BackgroundColorToken: "token:Theme/Surface Dim"}`, 0},
		{"valid ColorRef", `var _ = theme.ColorRef("token:Theme/Primary")`, 0},
		{"display name ColorRefPtr", `var _ = theme.ColorRefPtr("token:Theme/Surface Dim")`, 0},
		{"variable ColorRef", `var _ = theme.ColorRef(ref)`, 0},
		{"other ColorRef", `var _ = other.ColorRef("Nope")`, 0},
		{"comment ref", "// \"token:Theme/Tertiary\" in prose\nvar x = 1", 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src := vocabPreamble + tc.body + "\n"
			cfg := fixtureRoot(t, Consumer, map[string]string{"x.go": src})
			got := findingsIn(CheckUnknownColorToken(cfg), "x.go")
			if len(got) != tc.want {
				t.Errorf("findings = %d, want %d\nsrc:\n%s\ngot: %+v", len(got), tc.want, src, got)
			}
			for _, f := range got {
				if f.Rule != ruleUnknownColorToken || f.Severity != Blocking {
					t.Errorf("finding must be the Blocking %s rule, got %+v", ruleUnknownColorToken, f)
				}
			}
		})
	}
}

// TestLegacyTokenHint pins that a retired token name (theme.LegacyColorToken)
// is still unknown to the rule — source must name the new token — and that its
// finding names the replacement, in each spelling the rule checks.
func TestLegacyTokenHint(t *testing.T) {
	t.Parallel()
	for _, body := range []string{
		`var _ = theme.ColorValue{Token: "SurfaceContainer"}`,
		`var _ = Style{BackgroundColorToken: "token:Theme/SurfaceContainer"}`,
		`var _ = theme.TokenColor("SurfaceContainer")`,
	} {
		src := vocabPreamble + body + "\n"
		cfg := fixtureRoot(t, Consumer, map[string]string{"x.go": src})
		got := findingsIn(CheckUnknownColorToken(cfg), "x.go")
		if len(got) != 1 {
			t.Fatalf("%s: findings = %d, want 1: %+v", body, len(got), got)
		}
		if !strings.Contains(got[0].Message, "renamed to SurfaceDim") {
			t.Errorf("%s: message lacks the rename hint: %q", body, got[0].Message)
		}
	}
	// A plain unknown name carries no rename hint.
	cfg := fixtureRoot(t, Consumer, map[string]string{"x.go": vocabPreamble + `var _ = theme.ColorValue{Token: "Tertiary"}` + "\n"})
	if got := findingsIn(CheckUnknownColorToken(cfg), "x.go"); len(got) != 1 || strings.Contains(got[0].Message, "renamed to") {
		t.Errorf("Tertiary: want one finding without a rename hint, got %+v", got)
	}
}

// TestUnknownTokenRefusedByDesigner pins that the rule and the designer agree:
// the Tertiary probe compiles, the rule flags it, the reader keeps it as
// spelled, and a designer save (gowrite.Save) refuses the document naming the
// widget, field and value, leaving the file on disk untouched. The rule is the
// static early warning; the save refusal is the guarantee nothing is dropped.
func TestUnknownTokenRefusedByDesigner(t *testing.T) {
	t.Parallel()
	src := "package probe\n\nimport (\n\t\"github.com/ricochet2200/glimmer/core\"\n\t\"github.com/ricochet2200/glimmer/inputs\"\n\t\"github.com/ricochet2200/glimmer/theme\"\n)\n\ntype Probe struct{ *core.BaseWidget }\n\nfunc (p *Probe) Build() {\n\tx := inputs.NewLabel(\"x\")\n\tx.TextColor = theme.ColorValue{Token: \"Tertiary\"}\n\tp.AddChild(x)\n}\n"
	dir := t.TempDir()
	abs := filepath.Join(dir, "probe.glimmer.go")
	if err := os.WriteFile(abs, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := Config{Roots: []Root{{Dir: dir, RepoRoot: dir, Repo: "fixture", Tier: Consumer}}}

	got := findingsIn(CheckUnknownColorToken(cfg), "probe.glimmer.go")
	if len(got) != 1 {
		t.Fatalf("the rule must flag the Tertiary probe, got %d: %+v", len(got), got)
	}

	reg := catalog.New()
	doc, err := goread.Parse(abs, reg)
	if err != nil {
		t.Fatalf("Parse on the probe: %v", err)
	}
	err = gowrite.Save(abs, doc, reg)
	if err == nil {
		t.Fatal("a designer save must refuse the Tertiary probe, not drop the statement")
	}
	for _, want := range []string{`"x"`, "TextColor", "Tertiary"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("save error %q does not name %q", err, want)
		}
	}
	after, rerr := os.ReadFile(abs)
	if rerr != nil || string(after) != src {
		t.Errorf("a refused save changed the file (err %v):\n%s", rerr, after)
	}
	for _, tok := range glimtheme.AllColorTokens() {
		if string(tok) == "Tertiary" {
			t.Errorf("Tertiary must not be a valid token; theme defines %+v", glimtheme.AllColorTokens())
		}
	}
}
