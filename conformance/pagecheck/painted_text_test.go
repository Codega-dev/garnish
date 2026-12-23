package pagecheck

import (
	"strings"
	"testing"

	"example.com/garnish/conformance"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// These tests pin the painted-text seam (plan 1011.5): the truncation,
// contrast and undrawable-text checks judge every run a widget reports
// through core.TextPainter, not just the concrete *inputs.Label cases they
// grew from. A widget that paints its own text — a Button, Chip, TextInput
// value or placeholder, a Tree header title — is judged by the widget that
// paints it.

// TestTruncationJudgesButtonRuns pins that the truncation check reaches a
// Button's label run: "Configure" laid out 40px wide in a Container needs
// more than the box gives and the box is too short to wrap, so it flags and
// names the button kind. Only *inputs.Label keeps the historical "label …"
// message; every other painter gets a kind-named one.
func TestTruncationJudgesButtonRuns(t *testing.T) {
	withLightTheme(t)

	cont := inputs.NewContainer("cont")
	btn := inputs.NewButton("btn", "Configure")
	cont.AddChild(btn)
	btn.Layout(render.Rect{X: 0, Y: 0, W: 40, H: 24})

	fs := CheckTextTruncation(cont, "test")
	if n := countRule(fs, conformance.RuleTextTruncation); n != 1 {
		t.Fatalf("a button painting text wider than its box must flag, got %d: %v", n, fs)
	}
	if !strings.Contains(fs[0].Message, "button") {
		t.Errorf("the finding must name the button kind, got %q", fs[0].Message)
	}
	if !strings.Contains(fs[0].Message, "Configure") {
		t.Errorf("the finding must name the clipped text, got %q", fs[0].Message)
	}
}

// TestTruncationIgnoresHiddenSubtree pins the visibility exemption: a hidden
// widget, or one under a hidden ancestor, paints nothing, so its runs are not
// judged at the box no parent ever laid out for it. The same Button that
// flags at 40px under a visible Container gives no finding under a hidden one.
func TestTruncationIgnoresHiddenSubtree(t *testing.T) {
	withLightTheme(t)

	hidden := inputs.NewContainer("hidden")
	hidden.SetVisible(false)
	hbtn := inputs.NewButton("hbtn", "Configure")
	hidden.AddChild(hbtn)
	hbtn.Layout(render.Rect{X: 0, Y: 0, W: 40, H: 24})
	if n := countRule(CheckTextTruncation(hidden, "test"), conformance.RuleTextTruncation); n != 0 {
		t.Errorf("a button under a hidden container paints nothing and must not flag, got %d", n)
	}

	visible := inputs.NewContainer("visible")
	vbtn := inputs.NewButton("vbtn", "Configure")
	visible.AddChild(vbtn)
	vbtn.Layout(render.Rect{X: 0, Y: 0, W: 40, H: 24})
	if n := countRule(CheckTextTruncation(visible, "test"), conformance.RuleTextTruncation); n != 1 {
		t.Errorf("the same button under a visible container must still flag, got %d", n)
	}
}

// TestTruncationIgnoresInputValue pins the TextInput exemption: an input
// scrolls its value, so a 200-character value in a 120px field is normal and
// its run is exempt from truncation. The exemption is positional — the value
// run is the first run whenever the field holds text — so a masked value is
// exempt too: the first run paints the mask characters, never the secret.
// The placeholder — which only shows while the value is empty — occupies the
// same box and is judged like any other text.
func TestTruncationIgnoresInputValue(t *testing.T) {
	withLightTheme(t)

	// "word " × 40 — exactly 200 characters.
	long := strings.Repeat("word ", 40)
	if n := len([]rune(long)); n != 200 {
		t.Fatalf("fixture drift: the value is %d runes, want 200", n)
	}

	value := inputs.NewTextInput("val")
	value.SetText(long)
	value.Layout(render.Rect{X: 0, Y: 0, W: 120, H: 28})
	if n := countRule(CheckTextTruncation(value, "test"), conformance.RuleTextTruncation); n != 0 {
		t.Errorf("an input's overflowing value must not flag, got %d", n)
	}

	masked := inputs.NewTextInput("masked")
	masked.SetType(theme.TextInputTypePassword)
	masked.SetText(long)
	masked.Layout(render.Rect{X: 0, Y: 0, W: 120, H: 28})
	if n := countRule(CheckTextTruncation(masked, "test"), conformance.RuleTextTruncation); n != 0 {
		t.Errorf("a masked input's overflowing value must not flag, got %d", n)
	}

	ph := inputs.NewTextInput("ph")
	ph.SetPlaceholder(long)
	ph.Layout(render.Rect{X: 0, Y: 0, W: 120, H: 28})
	if n := countRule(CheckTextTruncation(ph, "test"), conformance.RuleTextTruncation); n != 1 {
		t.Errorf("an overflowing placeholder must flag, got %d", n)
	}
}

// TestContrastUsesRunFill pins that the contrast check judges a run against
// the run's own opaque fill when it names one, not the surface threaded behind
// it. A Filled Button whose text colour is set to its own fill paints text on
// that fill at 1:1 — below the WCAG AA minimum — so it flags. A default Filled
// Button keeps the variant's on-colour text on the variant fill, which clears
// 4.5:1 and gives no finding.
func TestContrastUsesRunFill(t *testing.T) {
	withLightTheme(t)

	bad := inputs.NewButton("bad", "Save")
	bad.SetVariant(theme.ButtonFilled)
	bad.Layout(render.Rect{X: 0, Y: 0, W: 120, H: 40})
	runs := bad.PaintedText()
	if len(runs) != 1 || runs[0].Fill.A != 0xff {
		t.Fatalf("the filled button must paint one run on an opaque fill, got %+v", runs)
	}
	bad.TextColor = theme.LiteralColor(runs[0].Fill)

	ok := inputs.NewButton("ok", "Save")
	ok.SetVariant(theme.ButtonFilled)
	ok.Layout(render.Rect{X: 0, Y: 0, W: 120, H: 40})

	cont := inputs.NewContainer("cont")
	cont.AddChild(bad)
	cont.AddChild(ok)

	fs := CheckTextContrast(cont, "test")
	if n := countRule(fs, conformance.RuleTextContrast); n != 1 {
		t.Fatalf("want exactly 1 finding (the button whose text colour equals its fill), got %d: %v", n, fs)
	}
	if !strings.Contains(fs[0].Message, "bad") {
		t.Errorf("the finding must name the low-contrast button, got %q", fs[0].Message)
	}
}

// TestUndrawableJudgesChipRuns pins that the undrawable-text check reaches a
// widget beyond the old Label/Button/Avatar/Tree cases: a Chip paints its own
// text run, and U+2709 ✉ — a rune neither the UI font nor its fallback can
// draw (the fallback covers U+2713 ✓ and U+0394 Δ, which are therefore not
// flagged) — in it flags under the chip kind.
func TestUndrawableJudgesChipRuns(t *testing.T) {
	withLightTheme(t)

	chip := inputs.NewChip("chip", "\u2709 hi")
	chip.Layout(render.Rect{X: 0, Y: 0, W: 80, H: 32})

	fs := CheckUndrawableText(chip, "test")
	if n := len(fs); n != 1 {
		t.Fatalf("want exactly 1 undrawable-text finding for a chip, got %d: %v", n, fs)
	}
	if !strings.Contains(fs[0].Message, "chip") {
		t.Errorf("the finding must name the chip kind, got %q", fs[0].Message)
	}
	if !strings.Contains(fs[0].Message, "\u2709") || !strings.Contains(fs[0].Message, "U+") {
		t.Errorf("the finding must name the missing rune, got %q", fs[0].Message)
	}
}

// TestTreeHeaderTitleTruncation pins that a Tree's header column titles — runs
// the Tree paints itself while the header shows — are judged by the
// truncation check: a "Status" column pinned at 40px, with the tree laid out
// 40px wide, gives the title a 40px box while the header face needs 47px, and
// the strip is too short to wrap, so it flags under the tree kind. Glimmer
// floors a pinned column at its header's own minimum (68px for "Status"), so
// the 40px clip comes from the tree's bounds; RowPadV keeps the header strip
// shorter than two title lines, putting the overflow in clip territory.
func TestTreeHeaderTitleTruncation(t *testing.T) {
	withLightTheme(t)

	tr := inputs.NewTree("tree")
	tr.RowPadV = 2
	tr.SetColumns([]inputs.TreeColumn{{Title: "Status", Sizing: inputs.ColumnFixed, Width: 40}})
	tr.Layout(render.Rect{X: 0, Y: 0, W: 40, H: 160})

	fs := CheckTextTruncation(tr, "test")
	if n := countRule(fs, conformance.RuleTextTruncation); n != 1 {
		t.Fatalf("want exactly 1 truncation finding for the tree header title, got %d: %v", n, fs)
	}
	if !strings.Contains(fs[0].Message, "Status") {
		t.Errorf("the finding must name the clipped column title, got %q", fs[0].Message)
	}
}
