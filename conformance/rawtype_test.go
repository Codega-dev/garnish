package conformance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCheckRawType_flagsConstantSizes pins what the rule flags: constant
// arguments to SetFontSizeRem/SetFontSizePx/SetFontWeight (literals, a
// render.Weight<Name> selector, a same-file numeric const) and constant
// FontSize/Weight elements of a TextAttr literal — in hand files and in
// .glimmer.go files alike.
func TestCheckRawType_flagsConstantSizes(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Consumer, map[string]string{
		"pages/sizes.go": "package pages\n\n" +
			"func f(l *Label) {\n" +
			"\tl.SetFontSizeRem(2.5)\n" +
			"\tl.SetFontSizePx(36)\n" +
			"\tl.SetFontWeight(700)\n" +
			"\tl.SetFontWeight(render.WeightBold)\n" +
			"}\n",
		"pages/constarg.go": "package pages\n\n" +
			"const big = 20\n\n" +
			"func f(l *Label) {\n" +
			"\tl.SetFontSizePx(big)\n" +
			"}\n",
		"cards/attrs.go": "package cards\n\n" +
			"import \"github.com/ricochet2200/glimmer/render\"\n\n" +
			"var a = render.TextAttr{FontSize: 22}\n" +
			"var b = &render.TextAttr{Weight: 600}\n",
		"pages/gen.glimmer.go": "package pages\n\n" +
			"func (p *P) Build(host Host) {\n" +
			"\tl.SetFontSizeRem(1.5)\n" +
			"}\n",
	})

	got := byRule(CheckRawType(cfg), ruleRawType)

	if n := len(findingsIn(got, "sizes.go")); n != 4 {
		t.Errorf("sizes.go: want 4 findings, got %d: %+v", n, findingsIn(got, "sizes.go"))
	}
	if n := len(findingsIn(got, "constarg.go")); n != 1 {
		t.Errorf("constarg.go: want 1 finding (same-file const), got %d: %+v", n, findingsIn(got, "constarg.go"))
	}
	if n := len(findingsIn(got, "attrs.go")); n != 2 {
		t.Errorf("attrs.go: want 2 findings (FontSize, Weight), got %d: %+v", n, findingsIn(got, "attrs.go"))
	}
	if n := len(findingsIn(got, "gen.glimmer.go")); n != 1 {
		t.Errorf("gen.glimmer.go: generated files stay in scope, want 1 finding, got %d: %+v", n, findingsIn(got, "gen.glimmer.go"))
	}
	for _, f := range got {
		if !strings.Contains(f.Message, "raw type value") {
			t.Errorf("finding message must name the raw type value, got %q", f.Message)
		}
	}
}

// TestCheckRawType_skipsRuntimeChoices pins what the rule does NOT flag: a
// variable or parameter (the font card's spinners), a call result, a
// Typography assignment (the compliant home), a TextAttr literal carrying
// only non-size keys, an ignored line, and a _test.go file.
func TestCheckRawType_skipsRuntimeChoices(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Consumer, map[string]string{
		"pages/runtime.go": "package pages\n\n" +
			"import (\n" +
			"\t\"github.com/ricochet2200/glimmer/render\"\n" +
			"\t\"github.com/ricochet2200/glimmer/theme\"\n" +
			")\n" +
			"func f(l *Label, v float64, w *Weight) {\n" +
			"\tl.SetFontSizeRem(v)\n" +
			"\tl.SetFontWeight(w.Value())\n" +
			"\tl.Typography = theme.UITextStyleTitle\n" +
			"\t_ = render.TextAttr{Bold: true}\n" +
			"}\n",
		"pages/ignored.go": "package pages\n\n" +
			"func f(l *Label) {\n" +
			"\tl.SetFontSizeRem(2.5) // conformance:ignore raw-type -- specimen preset\n" +
			"\t// conformance:ignore raw-type -- specimen preset\n" +
			"\tl.SetFontWeight(600)\n" +
			"}\n",
		"pages/spec_test.go": "package pages\n\n" +
			"func TestX(t *T) {\n" +
			"\tl.SetFontSizeRem(2.5)\n" +
			"}\n",
	})

	got := byRule(CheckRawType(cfg), ruleRawType)

	for _, name := range []string{"runtime.go", "ignored.go", "spec_test.go"} {
		if n := len(findingsIn(got, name)); n != 0 {
			t.Errorf("%s: want 0 findings, got %d: %+v", name, n, findingsIn(got, name))
		}
	}
}

// TestCheckRawType_escalationFollowsBacklog pins the severity split: a file
// with no backlog entry blocks (new code picks a text style from the start);
// a listed file at its count stays advisory; past its count the extras
// block with the backlog prefix.
func TestCheckRawType_escalationFollowsBacklog(t *testing.T) {
	saved := rawTypeBacklog
	t.Cleanup(func() { rawTypeBacklog = saved })
	rawTypeBacklog = map[string]int{"pages/capped.go": 1, "cards/grew.go": 1}

	cfg := fixtureRoot(t, Consumer, map[string]string{
		"pages/newtype.go": "package pages\n\n" +
			"func f(l *Label) {\n" +
			"\tl.SetFontSizeRem(2.5)\n" +
			"}\n",
		"pages/capped.go": "package pages\n\n" +
			"func f(l *Label) {\n" +
			"\tl.SetFontSizeRem(2.5)\n" +
			"}\n",
		"cards/grew.go": "package cards\n\n" +
			"func f(l *Label) {\n" +
			"\tl.SetFontSizeRem(2.5)\n" +
			"\tl.SetFontWeight(600)\n" +
			"}\n",
	})

	got := byRule(CheckRawType(cfg), ruleRawType)

	nw := findingsIn(got, "newtype.go")
	if len(nw) != 1 || nw[0].Severity != Blocking {
		t.Errorf("newtype.go (unlisted): want 1 blocking finding, got %+v", nw)
	} else if !strings.Contains(nw[0].Message, "above the raw-type backlog") {
		t.Errorf("newtype.go: blocking message must carry the backlog prefix, got %q", nw[0].Message)
	}
	capped := findingsIn(got, "capped.go")
	if len(capped) != 1 || capped[0].Severity != Advisory {
		t.Errorf("capped.go (listed, at its count): want 1 advisory finding, got %+v", capped)
	}
	grew := findingsIn(got, "grew.go")
	if len(grew) != 2 {
		t.Fatalf("grew.go: want 2 findings, got %+v", grew)
	}
	if grew[0].Severity != Advisory {
		t.Errorf("grew.go: first finding (at the entry) must stay advisory, got %+v", grew[0])
	}
	if grew[1].Severity != Blocking || !strings.Contains(grew[1].Message, "above the raw-type backlog") {
		t.Errorf("grew.go: extra finding (count rose 1 -> 2) must block with the prefix, got %+v", grew[1])
	}
}

// TestRawTypeBacklogShrinkOnly logs entries whose file now pins fewer raw
// type values (or is gone) so they get pruned; a rise is already a blocking
// finding from CheckRawType itself, so only the stale direction is checked
// here. A listed file that no longer exists fails: the entry must go.
func TestRawTypeBacklogShrinkOnly(t *testing.T) {
	t.Parallel()
	// Reads the real trees and writes nothing; no theme, env or cwd.
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	garnishRoot := filepath.Dir(cwd) // .../garnish/conformance -> .../garnish
	glimmerSrc := filepath.Join(garnishRoot, "..", "glimmer")
	cfg := DefaultConfig(glimmerSrc, garnishRoot)
	counts := map[string]int{}
	for _, f := range CheckRawType(cfg) {
		if f.Rule != ruleRawType {
			continue
		}
		// Keys span both repos (dialogs/dialog.go lives under glimmerSrc,
		// cards/font_card.go under garnishRoot), so resolve each finding
		// against the root that actually contains it.
		rel := ""
		if r, err := filepath.Rel(glimmerSrc, f.File); err == nil && r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator)) {
			rel = r
		} else if r, err := filepath.Rel(garnishRoot, f.File); err == nil {
			rel = r
		} else {
			t.Fatal(err)
		}
		counts[filepath.ToSlash(rel)]++
	}
	for file, want := range rawTypeBacklog {
		if n := counts[file]; n < want {
			t.Errorf("%s: raw type values fell %d -> %d — lower the rawTypeBacklog entry to %d", file, want, n, n)
		}
		if _, err := os.Stat(filepath.Join(garnishRoot, filepath.FromSlash(file))); err == nil {
			continue
		} else if _, err := os.Stat(filepath.Join(glimmerSrc, filepath.FromSlash(file))); err == nil {
			continue
		} else {
			t.Errorf("%s: listed in rawTypeBacklog but the file no longer exists — remove the entry", file)
		}
	}
}

// TestRawTypeFlagsScaledTextCalls pins the scaled-text check: in garnish's
// own roots (Consumer tier) a call to a render scaled-text API or
// render.BaseEm() is a size no role governs, whatever its arguments; the
// role-reading calls (DrawUIText, UIEm, theme.UIText) are not flagged, an
// ignore directive opts a call out, and glimmer's widget code (Framework
// tier) is left to glimmer's own TestUITextReadsARole.
func TestRawTypeFlagsScaledTextCalls(t *testing.T) {
	t.Parallel()
	const header = "package pages\n\n" +
		"import (\n" +
		"\t\"github.com/ricochet2200/glimmer/render\"\n" +
		"\t\"github.com/ricochet2200/glimmer/theme\"\n" +
		")\n\n"
	files := map[string]string{
		"pages/scaled_draw.go": header +
			"func f(s Surface, c Color) {\n" +
			"\trender.DrawUITextScaled(s, \"x\", 0, 0, c, 1.4)\n" +
			"}\n",
		"pages/scaled_line.go": header +
			"func f() int {\n" +
			"\treturn render.UILineHeightAtScale(1.2)\n" +
			"}\n",
		"pages/scaled_baseem.go": header +
			"func f(s Surface, r Rect, c Color, f Face) {\n" +
			"\trender.DrawFontPreview(s, \"x\", r, c, f, \"\", render.BaseEm())\n" +
			"}\n",
		"pages/role_draw.go": header +
			"func f(s Surface, r Rect, c Color, f Face) {\n" +
			"\trender.DrawUIText(s, \"x\", 0, 0, c)\n" +
			"\trender.DrawFontPreview(s, \"x\", r, c, f, \"\", render.UIEm())\n" +
			"\t_ = theme.UIText(theme.UITextStyleBody)\n" +
			"}\n",
		"pages/scaled_ignored.go": header +
			"func f(s Surface, c Color) {\n" +
			"\trender.DrawUITextScaled(s, \"x\", 0, 0, c, 1.4) // conformance:ignore raw-type -- dev preview\n" +
			"\t// conformance:ignore raw-type -- dev preview\n" +
			"\t_ = render.UILineHeightAtScale(1.2)\n" +
			"}\n",
	}

	got := byRule(CheckRawType(fixtureRoot(t, Consumer, files)), ruleRawType)
	for _, name := range []string{"scaled_draw.go", "scaled_line.go", "scaled_baseem.go"} {
		fs := findingsIn(got, name)
		if len(fs) != 1 {
			t.Errorf("%s: want 1 finding, got %d: %+v", name, len(fs), fs)
			continue
		}
		if !strings.Contains(fs[0].Message, "text size is a role") || !strings.Contains(fs[0].Message, "theme.UIText") {
			t.Errorf("%s: message must name the roles, got %q", name, fs[0].Message)
		}
		// No backlog entry for a fixture file: same escalation as the
		// constant-size findings.
		if fs[0].Severity != Blocking || !strings.Contains(fs[0].Message, "above the raw-type backlog") {
			t.Errorf("%s: unlisted file must block with the backlog prefix, got %+v", name, fs[0])
		}
	}
	for _, name := range []string{"role_draw.go", "scaled_ignored.go"} {
		if fs := findingsIn(got, name); len(fs) != 0 {
			t.Errorf("%s: want 0 findings, got %d: %+v", name, len(fs), fs)
		}
	}

	// glimmer's widget code (Framework tier) is covered by glimmer's own
	// gate: the same calls are not re-reported here.
	fw := byRule(CheckRawType(fixtureRoot(t, Framework, files)), ruleRawType)
	if len(fw) != 0 {
		t.Errorf("Framework tier: scaled calls must not be re-reported, got %+v", fw)
	}
}
