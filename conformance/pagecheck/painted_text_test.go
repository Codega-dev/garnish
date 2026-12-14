package pagecheck

import (
	"image/color"
	"strings"
	"testing"

	"example.com/garnish/conformance"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// These tests pin the painted-text seam (plan 1011.2): the truncation,
// contrast and undrawable-text checks judge every run a widget reports
// through core.TextPainter, not just the concrete *inputs.Label cases they
// grew from. A widget that paints its own text — a Button, Chip, TextInput
// value or placeholder, a Tree header title — is judged by the widget that
// paints it.

// TestTruncationJudgesButtonRuns pins that the truncation check reaches a
// Button's label run: text wider than the button's box, with no room to wrap,
// flags and names the button kind. Only *inputs.Label keeps the historical
// "label …" message; every other painter gets a kind-named one.
func TestTruncationJudgesButtonRuns(t *testing.T) {
	withLightTheme(t)

	btn := inputs.NewButton("btn", "Configure")
	btn.Layout(render.Rect{X: 0, Y: 0, W: 20, H: 10})

	fs := CheckTextTruncation(btn, "test")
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

// TestTruncationIgnoresInputValue pins the TextInput exemption: an input
// scrolls its value, so a value wider than its field is normal and its run is
// exempt from truncation. The placeholder — which only shows while the value
// is empty — occupies the same box and is judged like any other text.
func TestTruncationIgnoresInputValue(t *testing.T) {
	withLightTheme(t)

	const long = "A value far longer than this narrow field can show"

	value := inputs.NewTextInput("val")
	value.SetText(long)
	value.Layout(render.Rect{X: 0, Y: 0, W: 60, H: 28})
	if n := countRule(CheckTextTruncation(value, "test"), conformance.RuleTextTruncation); n != 0 {
		t.Errorf("an input's overflowing value must not flag, got %d", n)
	}

	ph := inputs.NewTextInput("ph")
	ph.SetPlaceholder(long)
	ph.Layout(render.Rect{X: 0, Y: 0, W: 60, H: 28})
	if n := countRule(CheckTextTruncation(ph, "test"), conformance.RuleTextTruncation); n != 1 {
		t.Errorf("an overflowing placeholder must flag, got %d", n)
	}
}

// TestContrastUsesRunFill pins that the contrast check judges a run against
// the run's own opaque fill when it names one, not the surface threaded behind
// it. A dark-filled button with near-white text sits on a white card: against
// its own fill the contrast is high, against the card it would be ~1:1, so the
// button not flagging is the proof the run's fill won. A second button with
// near-identical grey text on a grey fill flags against its own fill.
func TestContrastUsesRunFill(t *testing.T) {
	withLightTheme(t)

	card := inputs.NewContainer("card")
	card.Fill = opaque(0xff, 0xff, 0xff)

	good := inputs.NewButton("good", "Save")
	good.Fill = theme.LiteralColor(color.RGBA{R: 0x1a, G: 0x1a, B: 0x2e, A: 0xff})
	good.TextColor = theme.LiteralColor(color.RGBA{R: 0xf5, G: 0xf5, B: 0xf5, A: 0xff})
	good.Layout(render.Rect{X: 0, Y: 0, W: 120, H: 40})
	card.AddChild(good)

	poor := inputs.NewButton("poor", "Save")
	poor.Fill = theme.LiteralColor(color.RGBA{R: 0x7a, G: 0x7a, B: 0x7a, A: 0xff})
	poor.TextColor = theme.LiteralColor(color.RGBA{R: 0x7c, G: 0x7c, B: 0x7c, A: 0xff})
	poor.Layout(render.Rect{X: 0, Y: 0, W: 120, H: 40})
	card.AddChild(poor)

	fs := CheckTextContrast(card, "test")
	if n := countRule(fs, conformance.RuleTextContrast); n != 1 {
		t.Fatalf("want exactly 1 finding (the poor-contrast button), got %d: %v", n, fs)
	}
	if !strings.Contains(fs[0].Message, "poor") {
		t.Errorf("the finding must name the poor-contrast button, got %q", fs[0].Message)
	}
}

// TestUndrawableJudgesChipRuns pins that the undrawable-text check reaches a
// widget beyond the old Label/Button/Avatar/Tree cases: a Chip paints its own
// text run, and a rune the UI font cannot draw in it flags under the chip kind.
func TestUndrawableJudgesChipRuns(t *testing.T) {
	withLightTheme(t)

	chip := inputs.NewChip("chip", "✉ hi")
	chip.Layout(render.Rect{X: 0, Y: 0, W: 80, H: 32})

	fs := CheckUndrawableText(chip, "test")
	if n := len(fs); n != 1 {
		t.Fatalf("want exactly 1 undrawable-text finding for a chip, got %d: %v", n, fs)
	}
	if !strings.Contains(fs[0].Message, "chip") {
		t.Errorf("the finding must name the chip kind, got %q", fs[0].Message)
	}
	if !strings.Contains(fs[0].Message, "✉") || !strings.Contains(fs[0].Message, "U+") {
		t.Errorf("the finding must name the missing rune, got %q", fs[0].Message)
	}
}

// TestTreeHeaderTitleTruncation pins that a Tree's header column titles — runs
// the Tree paints itself while the header shows — are judged by the
// truncation check: a title wider than its column, with no room to wrap, flags
// under the tree kind. Row padding is tightened so the header strip stands
// shorter than two title lines, putting an overflowing title in clip territory.
func TestTreeHeaderTitleTruncation(t *testing.T) {
	withLightTheme(t)

	tr := inputs.NewTree("tree")
	tr.RowPadV = 2
	tr.SetColumns([]inputs.TreeColumn{{Title: "A column title far too wide to fit here"}})
	tr.HideRoot = true
	tr.SuppressHierarchy = true
	tr.SetRoot(&inputs.TreeNode{Expanded: true, Children: []*inputs.TreeNode{{Label: "row"}}})
	tr.Layout(render.Rect{X: 0, Y: 0, W: 100, H: 160})

	fs := CheckTextTruncation(tr, "test")
	if n := countRule(fs, conformance.RuleTextTruncation); n != 1 {
		t.Fatalf("want exactly 1 truncation finding for the tree header title, got %d: %v", n, fs)
	}
	if !strings.Contains(fs[0].Message, "A column title far too wide") {
		t.Errorf("the finding must name the clipped column title, got %q", fs[0].Message)
	}
}