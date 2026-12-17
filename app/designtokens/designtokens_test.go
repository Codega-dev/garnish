package designtokens

import (
	"encoding/json"
	"image/color"
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

type parsed struct {
	Color struct {
		Themes []struct{ ID string } `json:"themes"`
		Tokens []struct {
			Name  string            `json:"name"`
			Value map[string]string `json:"value"`
			Usage string            `json:"usage"`
		} `json:"tokens"`
	} `json:"color"`
	Type struct {
		Groups []struct {
			Styles []struct {
				Name       string `json:"name"`
				FontSize   string `json:"fontSize"`
				FontWeight int    `json:"fontWeight"`
				Usage      string `json:"usage"`
			} `json:"styles"`
		} `json:"groups"`
	} `json:"type"`
	Spacing struct {
		Tokens []struct{ Name, Value string } `json:"tokens"`
	} `json:"spacing"`
	Radius struct {
		Tokens []struct{ Name, Value string } `json:"tokens"`
	} `json:"radius"`
}

func render(t *testing.T) parsed {
	t.Helper()
	raw, err := JSON("test")
	if err != nil {
		t.Fatal(err)
	}
	var p parsed
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatalf("not valid JSON: %v", err)
	}
	return p
}

// The page reads families as LISTS; a name→value map is valid JSON it silently
// cannot read. And a token missing a theme inherits the FIRST theme's value, so
// light has to lead.
func TestShapeTheDesignPageReads(t *testing.T) {
	p := render(t)
	if len(p.Color.Themes) < 2 || p.Color.Themes[0].ID != "light" {
		t.Fatalf("themes = %+v, want light first", p.Color.Themes)
	}
	if len(p.Color.Tokens) == 0 || len(p.Spacing.Tokens) == 0 || len(p.Radius.Tokens) == 0 {
		t.Fatal("a token family came out empty")
	}
	seen := map[string]bool{}
	for _, tk := range p.Color.Tokens {
		if seen[tk.Name] {
			t.Errorf("duplicate token name %q drops on the page", tk.Name)
		}
		seen[tk.Name] = true
		if tk.Usage == "" {
			t.Errorf("token %q has no usage note", tk.Name)
		}
		if tk.Value["light"] == "" {
			t.Errorf("token %q has no light value", tk.Name)
		}
	}
}

// Names are the Go identifiers verbatim, so a design that names a token names
// the field a widget reads.
func TestNamesAreGoIdentifiers(t *testing.T) {
	p := render(t)
	want := map[string]bool{}
	for _, c := range walkColors(themes.Light().Tokens, themes.Dark().Tokens) {
		if c.Light.A != 0 || c.Dark.A != 0 {
			want[c.Name] = true
		}
	}
	if len(want) != len(p.Color.Tokens) {
		t.Fatalf("emitted %d color tokens, theme.Tokens has %d non-transparent roles", len(p.Color.Tokens), len(want))
	}
	for _, tk := range p.Color.Tokens {
		if !want[tk.Name] {
			t.Errorf("emitted %q, which is not a theme.Tokens color field", tk.Name)
		}
	}
	if !want["Primary"] || !want["SurfaceDim"] {
		t.Error("expected Primary and SurfaceDim among the roles")
	}
}

// The bundle names the ground SurfaceDim, with its own usage note, and its
// note records the 2026-11 rename so a design that still says SurfaceContainer
// can be read.
func TestBundleNamesSurfaceDim(t *testing.T) {
	raw, err := JSON("test")
	if err != nil {
		t.Fatal(err)
	}
	var p struct {
		Meta  struct{ Note string } `json:"meta"`
		Color struct {
			Tokens []struct{ Name, Usage string } `json:"tokens"`
		} `json:"color"`
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p.Meta.Note, "SurfaceDim was SurfaceContainer") {
		t.Errorf("bundle note does not record the rename: %q", p.Meta.Note)
	}
	found := false
	for _, tk := range p.Color.Tokens {
		if tk.Name == "SurfaceContainer" {
			t.Error("bundle still emits the retired SurfaceContainer token")
		}
		if tk.Name == "SurfaceDim" {
			found = true
			if !strings.Contains(tk.Usage, "ground") {
				t.Errorf("SurfaceDim usage = %q, want the ground's note", tk.Usage)
			}
		}
	}
	if !found {
		t.Error("bundle has no SurfaceDim token")
	}
}

// TextStyle.Weight is the variable-font axis and wins over Bold. Reading Bold
// alone once flattened the entire ramp to 400.
func TestWeightBeatsBold(t *testing.T) {
	p := render(t)
	got := map[string]int{}
	for _, g := range p.Type.Groups {
		for _, s := range g.Styles {
			got[s.Name] = s.FontWeight
		}
	}
	if got["Title"] <= 400 {
		t.Errorf("Title weight = %d; Weight was ignored", got["Title"])
	}
	if got["Body"] != 400 {
		t.Errorf("Body weight = %d, want 400", got["Body"])
	}
}

// The three Display roles carry usage notes (owner decision, 2026-12-17), and
// they replaced the single old "Display" role: the UI group leads with them.
func TestDisplayRolesHaveUsage(t *testing.T) {
	p := render(t)
	if len(p.Type.Groups) == 0 {
		t.Fatal("no type groups emitted")
	}
	styles := p.Type.Groups[0].Styles
	want := []struct{ name, size string }{
		{"Display Large", "72px"},
		{"Display Medium", "56px"},
		{"Display Small", "36px"},
	}
	for i, w := range want {
		if i >= len(styles) {
			t.Fatalf("UI group has %d styles; want %s among the first three", len(styles), w.name)
		}
		s := styles[i]
		if s.Name != w.name {
			t.Errorf("style %d = %q, want %q as one of the first three", i, s.Name, w.name)
		}
		if s.FontSize != w.size {
			t.Errorf("%s fontSize = %q, want %s", w.name, s.FontSize, w.size)
		}
		if s.Usage == "" {
			t.Errorf("%s has no usage note", w.name)
		}
	}
	for _, s := range styles {
		if s.Name == "Display" {
			t.Error("UI group still names the retired \"Display\" role")
		}
	}
}

// The bundle lists the ten categorical slots in slot order, each with light
// and dark Strong / Soft / Ink equal to the built tones.
func TestBundleExportsCategorical(t *testing.T) {
	raw, err := JSON("test")
	if err != nil {
		t.Fatal(err)
	}
	var p struct {
		Color struct {
			Categorical []struct {
				Slot   int               `json:"slot"`
				Name   string            `json:"name"`
				Strong map[string]string `json:"strong"`
				Soft   map[string]string `json:"soft"`
				Ink    map[string]string `json:"ink"`
				Usage  string            `json:"usage"`
			} `json:"categorical"`
		} `json:"color"`
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	cat := p.Color.Categorical
	if len(cat) != theme.CategoricalCount {
		t.Fatalf("categorical has %d entries, want %d", len(cat), theme.CategoricalCount)
	}
	light, dark := themes.Light(), themes.Dark()
	for i, c := range cat {
		if c.Slot != i || c.Name != theme.CategoricalNames[i] {
			t.Errorf("entry %d = slot %d %q, want slot %d %q", i, c.Slot, c.Name, i, theme.CategoricalNames[i])
		}
		if !strings.Contains(c.Usage, "series colours, label tags, avatars") {
			t.Errorf("entry %d usage %q", i, c.Usage)
		}
		lt, dt := light.CategoricalTone(i), dark.CategoricalTone(i)
		for _, tone := range []struct {
			name        string
			got         map[string]string
			light, dark color.RGBA
		}{
			{"strong", c.Strong, lt.Strong, dt.Strong},
			{"soft", c.Soft, lt.Soft, dt.Soft},
			{"ink", c.Ink, lt.Ink, dt.Ink},
		} {
			if tone.got["light"] != hexOf(tone.light) || tone.got["dark"] != hexOf(tone.dark) {
				t.Errorf("%s %s = %v, want light %s dark %s", c.Name, tone.name, tone.got, hexOf(tone.light), hexOf(tone.dark))
			}
		}
	}
}
