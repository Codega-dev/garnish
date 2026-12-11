package pages

import (
	"image/color"
	"strconv"
	"strings"
	"testing"

	"example.com/garnish/app/themestate"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// The editor role list is exactly the type roles (H1–H6, Paragraph, Code), every
// one with a usage line, and Code's reads as the one role for all code.
func TestEditorTextStyleCatalogIsTypeRolesOnly(t *testing.T) {
	cat := editorTextStyleCatalog()
	if len(cat) != 8 {
		t.Fatalf("catalog has %d roles, want 8 (H1–H6, Paragraph, Code)", len(cat))
	}
	for _, v := range cat {
		if editorTextStyleUsage(v.variant) == "" {
			t.Errorf("role %q has no usage line", v.name)
		}
	}
	if got, want := editorTextStyleUsage(theme.EditorTextStyleCode), "Use for code, inline and in blocks."; got != want {
		t.Errorf("Code usage = %q, want %q", got, want)
	}
}

// findFamily returns the colour family keyed key from colorFamilies.
func findFamily(t *testing.T, key string) colorFamily {
	t.Helper()
	for _, f := range colorFamilies() {
		if f.key == key {
			return f
		}
	}
	t.Fatalf("colorFamilies has no %q family", key)
	return colorFamily{}
}

// TestCategoricalFamilyEditsSlot: the Categorical family lists the ten
// palette slots named from theme.CategoricalNames; editing slot 4 writes the
// logical token and moves the built tone's Strong, and the slot's reset
// restores the default hue.
func TestCategoricalFamilyEditsSlot(t *testing.T) {
	render.SetUIScale(1.0)
	themestate.Init()
	t.Cleanup(func() { themestate.Init() })

	f := findFamily(t, "Categorical")
	var slots []derivedTone
	for _, d := range f.derived {
		if d.editable {
			slots = append(slots, d)
		}
	}
	if len(slots) != theme.CategoricalCount {
		t.Fatalf("Categorical family has %d editable swatches, want %d", len(slots), theme.CategoricalCount)
	}
	for i, d := range slots {
		if want := strconv.Itoa(i+1) + " " + theme.CategoricalNames[i]; d.label != want {
			t.Errorf("slot %d label = %q, want %q", i, d.label, want)
		}
		if d.reset == nil {
			t.Errorf("slot %d (%s) has no reset", i, d.label)
		}
		if u := d.usageFn(themestate.Logical(), theme.Active().Tokens); !strings.Contains(u, ":1") {
			t.Errorf("slot %d usage %q carries no Ink/Soft ratio", i, u)
		}
	}

	before := theme.Active().CategoricalTone(4).Strong
	def := themestate.Logical().Categorical[4]
	pick := color.RGBA{R: 0x20, G: 0x60, B: 0x30, A: 0xff}
	themestate.EditTokens(func(tk *theme.Tokens) { slots[4].set(tk, pick) })
	if got := themestate.Logical().Categorical[4]; got != pick {
		t.Errorf("Logical().Categorical[4] = %v, want %v", got, pick)
	}
	if got := theme.Active().CategoricalTone(4).Strong; got == before {
		t.Errorf("built Strong of slot 4 stayed %v after the edit", got)
	}
	if got := slots[4].get(themestate.Logical()); got != pick {
		t.Errorf("slot 4 swatch reads %v, want %v", got, pick)
	}

	themestate.EditTokens(slots[4].reset)
	want := theme.DefaultCategorical(theme.IsDarkGround(themestate.Logical()))[4]
	if got := themestate.Logical().Categorical[4]; got != want || got != def {
		t.Errorf("after reset Categorical[4] = %v, want default %v", got, want)
	}
	if got := theme.Active().CategoricalTone(4).Strong; got != before {
		t.Errorf("after reset built Strong = %v, want %v", got, before)
	}
}

// TestStatusEditRederives: editing Warning through the Status family
// re-derives its On-colour, container and on-container from the new colour
// by glimmer's rules, so every built contrast pair holds its minimum; an
// explicitly edited On Warning is kept.
func TestStatusEditRederives(t *testing.T) {
	render.SetUIScale(1.0)
	themestate.Init()
	t.Cleanup(func() { themestate.Init() })

	f := findFamily(t, "Status")
	tone := func(label string) derivedTone {
		for _, d := range f.derived {
			if d.label == label {
				return d
			}
		}
		t.Fatalf("Status family has no %q tone", label)
		return derivedTone{}
	}
	warning, onWarning := tone("Warning"), tone("On Warning")

	old := theme.Active().Tokens
	green := color.RGBA{R: 0x2e, G: 0x7d, B: 0x32, A: 0xff}
	themestate.EditTokens(func(tk *theme.Tokens) { warning.set(tk, green) })
	built := theme.Active().Tokens

	// What glimmer's rules make of the new seed alone, the derived tones zeroed.
	seed := themestate.Logical()
	seed.OnWarning, seed.WarningContainer, seed.OnWarningContainer = color.RGBA{}, color.RGBA{}, color.RGBA{}
	want := themes.Build(seed).Tokens
	for _, c := range []struct {
		name            string
		got, want, prev color.RGBA
	}{
		{"OnWarning", built.OnWarning, want.OnWarning, old.OnWarning},
		{"WarningContainer", built.WarningContainer, want.WarningContainer, old.WarningContainer},
		{"OnWarningContainer", built.OnWarningContainer, want.OnWarningContainer, old.OnWarningContainer},
	} {
		if c.got != c.want {
			t.Errorf("built %s = %v, want %v derived from the new seed", c.name, c.got, c.want)
		}
		if c.got == c.prev {
			t.Errorf("built %s stayed at its old value %v", c.name, c.prev)
		}
	}
	for _, cp := range themes.ContrastPairs(built) {
		if r := render.ContrastRatio(cp.Fill, cp.Ink); r < cp.Min {
			t.Errorf("pair %s: %.2f:1 below its minimum %.1f:1", cp.Name, r, cp.Min)
		}
	}
	if u := warning.usageFn(themestate.Logical(), built); !strings.Contains(u, ":1") {
		t.Errorf("Warning usage %q carries no pair ratio", u)
	}

	// An explicit ink is the user's choice: the build keeps it.
	ink := color.RGBA{R: 0xf8, G: 0xf8, B: 0xf0, A: 0xff}
	themestate.EditTokens(func(tk *theme.Tokens) { onWarning.set(tk, ink) })
	if got := themestate.Logical().OnWarning; got != ink {
		t.Errorf("Logical().OnWarning = %v, want the edited %v", got, ink)
	}
	if got := theme.Active().Tokens.OnWarning; got != ink {
		t.Errorf("built OnWarning = %v, want the edited %v kept", got, ink)
	}
}

// TestStatusUsageSaysWhenAdjusted: a status swatch whose built fill differs
// from the authored one says the fill was adjusted to reach 4.5:1.
func TestStatusUsageSaysWhenAdjusted(t *testing.T) {
	render.SetUIScale(1.0)
	var spec swatchSpec
	for _, s := range semanticSpecs() {
		if s.name == "Warning" {
			spec = s
		}
	}
	lg := themes.Build(themes.LightTokens()).Tokens
	lg.Warning = color.RGBA{R: 0xff, G: 0xd0, B: 0x60, A: 0xff}
	lg.OnWarning = color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff} // white on pale amber forces a nudge
	built := themes.Build(lg).Tokens
	if built.Warning == lg.Warning {
		t.Fatalf("precondition: the build kept the fill %v", built.Warning)
	}
	if u := statusUsage(spec, lg, built); !strings.Contains(u, "adjusted to reach 4.5:1") {
		t.Errorf("usage %q does not say the fill was adjusted to reach 4.5:1", u)
	}
	if u := statusUsage(spec, built, built); strings.Contains(u, "adjusted") {
		t.Errorf("usage %q says adjusted for an unmoved fill", u)
	}
}
