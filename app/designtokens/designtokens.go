// Package designtokens renders glimmer's theme tokens as the tokens.json a
// Claude Design system reads: every family except type is a LIST of
// {name, value, usage}, light theme first, names the Go identifiers verbatim.
//
// It walks theme.Tokens by reflection so a role added in Go appears here with
// no list to maintain. That is acceptable ONLY because this package is imported
// by dev tooling — cmd/design-bundle and mci's design rounds — and never by
// shipped or wasm code, where runtime reflection is off the table.
//
// **invariant:** the colour token list names exactly the exported color.RGBA
// fields of theme.Tokens that are non-transparent in at least one theme; the
// categorical palette (an array, not such a field) is the separate
// color.categorical list of theme.CategoricalCount slots in slot order.
package designtokens

import (
	"encoding/json"
	"fmt"
	"image/color"
	"reflect"
	"strings"
	"time"

	"example.com/garnish/app/themestate"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

type colorTok struct {
	Name        string
	Light, Dark color.RGBA
}

// walkColors enumerates the color roles of theme.Tokens in declaration order.
func walkColors(light, dark theme.Tokens) []colorTok {
	var out []colorTok
	lv, dv := reflect.ValueOf(light), reflect.ValueOf(dark)
	rgba := reflect.TypeOf(color.RGBA{})
	for i := 0; i < lv.NumField(); i++ {
		f := lv.Type().Field(i)
		if !f.IsExported() || f.Type != rgba {
			continue
		}
		out = append(out, colorTok{
			Name:  f.Name,
			Light: lv.Field(i).Interface().(color.RGBA),
			Dark:  dv.Field(i).Interface().(color.RGBA),
		})
	}
	return out
}

type dsTokens struct {
	Name    string        `json:"name"`
	Version int           `json:"version"`
	Meta    dsMeta        `json:"meta"`
	Color   dsColorFamily `json:"color"`
	Type    dsTypeFamily  `json:"type"`
	Spacing dsFamily      `json:"spacing"`
	Radius  dsFamily      `json:"radius"`
}

type dsMeta struct {
	Source    string `json:"source"`
	Repo      string `json:"repo"`
	Generator string `json:"generator"`
	Synced    string `json:"synced"`
	Note      string `json:"note"`
}

type dsColorFamily struct {
	Themes      []dsTheme       `json:"themes"`
	Tokens      []dsColorTokn   `json:"tokens"`
	Categorical []dsCategorical `json:"categorical"`
}

// dsCategorical is one categorical palette slot as built in each theme: its
// zero-based slot, the hue's name (theme.CategoricalNames) and the three
// derived tones (theme.CategoricalTone), each keyed by theme id.
type dsCategorical struct {
	Slot   int               `json:"slot"`
	Name   string            `json:"name"`
	Strong map[string]string `json:"strong"`
	Soft   map[string]string `json:"soft"`
	Ink    map[string]string `json:"ink"`
	Usage  string            `json:"usage"`
}

// categoricalUsage is the usage line every categorical slot carries.
const categoricalUsage = "Categorical palette: series colours, label tags, avatars. " +
	"Strong is the mark (a chart line, dot or bar), Soft the tag or avatar fill, Ink the text on Soft."

type dsTheme struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type dsColorTokn struct {
	Name  string            `json:"name"`
	Value map[string]string `json:"value"`
	Usage string            `json:"usage"`
}

type dsFamily struct {
	Tokens []dsTokn `json:"tokens"`
}

type dsTokn struct {
	Name  string `json:"name"`
	Value string `json:"value"`
	Usage string `json:"usage"`
}

type dsTypeFamily struct {
	Families map[string]string `json:"families"`
	Groups   []dsTypeGroup     `json:"groups"`
}

type dsTypeGroup struct {
	Name   string        `json:"name"`
	Family string        `json:"family"`
	Styles []dsTypeStyle `json:"styles"`
}

type dsTypeStyle struct {
	Name       string `json:"name"`
	FontSize   string `json:"fontSize"`
	LineHeight string `json:"lineHeight,omitempty"`
	FontWeight int    `json:"fontWeight"`
	Usage      string `json:"usage,omitempty"`
}

// hexOf renders a token colour as the page's hex form: 6 digits when opaque,
// 8 when not. glimmer's colour seam is STRAIGHT alpha (never pre-scaled RGB),
// so the channels go out as they are.
func hexOf(c color.RGBA) string {
	if c.A == 0xff {
		return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	}
	return fmt.Sprintf("#%02x%02x%02x%02x", c.R, c.G, c.B, c.A)
}

// colorUsage derives a usage note from the role name. Generated rather than
// hand-written so a new role never ships with a blank note; the families match
// the ones theme.Tokens documents.
func colorUsage(name string) string {
	switch {
	case name == "Primary":
		return "The sole brand fill: filled buttons, FAB, avatars, selection accents."
	case name == "Scrim":
		return "Dims the content behind a modal surface."
	case name == "Shadow":
		return "Elevation shadow colour."
	case name == "SurfaceDim":
		return "The ground: the page canvas every other surface sits on."
	case name == "SurfaceLow", name == "Surface", name == "SurfaceHigh", name == "SurfaceHighest":
		return "Surface elevation ladder, " + strings.TrimPrefix(name, "Surface") + " step above the ground."
	case name == "SurfaceVariant":
		return "The recessed, quiet fill one tone below the resting surface."
	case name == "Outline":
		return "Emphasised borders and dividers."
	case name == "OutlineVariant", name == "Border":
		return "Subtle borders, dividers and hairlines."
	case name == "Disabled":
		return "Fill for a control that cannot act."
	case name == "LinkText", name == "LinkHover":
		return "Hyperlink text, resting and hovered."
	case name == "Error", name == "Warning", name == "Success", name == "Info":
		return "Status accent for " + strings.ToLower(name) + " severity."
	case strings.HasPrefix(name, "Inverse"):
		return "The opposite-brightness counterpart of " + strings.TrimPrefix(name, "Inverse") + ", for snackbars and tooltips."
	case strings.HasPrefix(name, "On"):
		return "Content (text and icons) drawn on " + strings.TrimPrefix(name, "On") + "."
	case strings.HasSuffix(name, "Container"):
		return "The soft container fill for " + strings.TrimSuffix(name, "Container") + "."
	}
	return "The " + name + " role."
}

func typeUsage(name string) string {
	switch name {
	case "Title":
		return "Dialog titles and section headers."
	case "Subtitle":
		return "Secondary headings under a title."
	case "Body":
		return "Main content in dialogs and panels."
	case "Label":
		return "Form field labels and list items."
	case "Caption":
		return "Helper text, timestamps, secondary info."
	case "Button":
		return "Button and action labels."
	case "Overline":
		return "Small uppercase section eyebrows."
	case "Placeholder":
		return "Empty-field prompt text."
	case "Display Large":
		return "Hero headings on display pages."
	case "Display Medium":
		return "Section headings on display pages."
	case "Display Small":
		return "Big dashboard numbers, KPI figures and funnel or flow counts."
	}
	return ""
}

// JSON renders tokens.json in the shape the Claude Design page reads. generator
// names the caller, recorded in meta so a reader can tell where a copy came from.
func JSON(generator string) ([]byte, error) {
	light := themes.Light().Tokens
	dark := themes.Dark().Tokens
	colors := walkColors(light, dark)

	out := dsTokens{
		Name:    "glimmer",
		Version: 1,
		Meta: dsMeta{
			Source:    "glimmer-design-bundle",
			Repo:      "glimmer (local checkout)",
			Generator: generator,
			Synced:    time.Now().UTC().Format(time.RFC3339),
			Note: "Generated from theme.Tokens by reflection. Token names are the Go " +
				"identifiers verbatim. Component metrics, icon sizes, opacities and motion " +
				"durations are deliberately omitted: geometry is a per-widget Space multiple, " +
				"state-layer opacities are constants in render, and motion is not a token family here. " +
				// The retired ground name comes from the saved-theme migration
				// site, the one place garnish code spells it.
				"SurfaceDim was " + themestate.LegacyGroundKey + " (renamed 2026-11; the old name is retired).",
		},
		// Light FIRST: a token with no value for a theme inherits the first
		// theme's, so the primary theme has to lead.
		Color: dsColorFamily{Themes: []dsTheme{{ID: "light", Name: "Light"}, {ID: "dark", Name: "Dark"}}},
		Type:  dsTypeFamily{Families: map[string]string{}},
	}

	for _, c := range colors {
		// A zero-alpha role in both themes is the "no fill" sentinel, not a colour.
		if c.Light.A == 0 && c.Dark.A == 0 {
			continue
		}
		out.Color.Tokens = append(out.Color.Tokens, dsColorTokn{
			Name:  c.Name,
			Value: map[string]string{"light": hexOf(c.Light), "dark": hexOf(c.Dark)},
			Usage: colorUsage(c.Name),
		})
	}

	// Categorical palette: the ten slots as each built theme resolves them.
	// Tokens.Categorical is an array, not a color.RGBA field, so walkColors
	// does not see it; it is listed here from the built tones instead.
	lightTh, darkTh := themes.Light(), themes.Dark()
	for i := 0; i < theme.CategoricalCount; i++ {
		lt, dt := lightTh.CategoricalTone(i), darkTh.CategoricalTone(i)
		pair := func(l, d color.RGBA) map[string]string {
			return map[string]string{"light": hexOf(l), "dark": hexOf(d)}
		}
		out.Color.Categorical = append(out.Color.Categorical, dsCategorical{
			Slot:   i,
			Name:   theme.CategoricalNames[i],
			Strong: pair(lt.Strong, dt.Strong),
			Soft:   pair(lt.Soft, dt.Soft),
			Ink:    pair(lt.Ink, dt.Ink),
			Usage:  categoricalUsage,
		})
	}

	// Spacing: one base unit plus the multiples widgets actually reach for.
	// glimmer's model is tk.Space(mult), so the scale is derived, never authored.
	base := light.SpacingBase
	out.Spacing.Tokens = append(out.Spacing.Tokens, dsTokn{
		Name:  "SpacingBase",
		Value: fmt.Sprintf("%dpx", base),
		Usage: "The one global grid unit. Every component dimension is tk.Space(mult) of this.",
	})
	for m := 1; m <= 8; m++ {
		out.Spacing.Tokens = append(out.Spacing.Tokens, dsTokn{
			Name:  fmt.Sprintf("Space%d", m),
			Value: fmt.Sprintf("%dpx", base*m),
			Usage: fmt.Sprintf("tk.Space(%d) — %d × SpacingBase.", m, m),
		})
	}

	// Radius: the shape-role constants from theme/shape.go, referenced by symbol
	// so a retune there lands here.
	for _, r := range []struct {
		name  string
		value int
		usage string
	}{
		{"RadiusXS", theme.RadiusXS, "Tightest rounding."},
		{"RadiusSm", theme.RadiusSm, "Small controls and chips."},
		{"RadiusMd", theme.RadiusMd, "The Soft shape role: buttons, cards, panels."},
		{"RadiusLg", theme.RadiusLg, "Dialogs and large containers."},
		{"RadiusXL", theme.RadiusXL, "Sheets and the largest surfaces."},
		{"RadiusFull", theme.RadiusFull, "The Pill shape role: resolved to half the short side."},
	} {
		out.Radius.Tokens = append(out.Radius.Tokens, dsTokn{
			Name:  r.name,
			Value: fmt.Sprintf("%dpx", r.value),
			Usage: r.usage,
		})
	}

	// Type: the UI ramp, sizes already materialised from BaseFontSize × Rem.
	out.Type.Families["sans"] = `ui-sans-serif, system-ui, -apple-system, "Segoe UI", sans-serif`
	out.Type.Families["mono"] = `ui-monospace, "Cascadia Code", "SF Mono", Menlo, monospace`
	ui := dsTypeGroup{Name: "UI", Family: "sans"}
	for _, opt := range theme.UITextStyleVariants() {
		ts := light.UITextStyles[opt.Variant]
		if ts.FontSize == 0 {
			continue
		}
		// TextStyle.Weight is the variable-font wght axis and wins when set;
		// 0 derives from Bold. Reading Bold alone flattens Title (600) and
		// Button (500) to regular.
		weight := ts.Weight
		if weight == 0 {
			weight = 400
			if ts.Bold {
				weight = 700
			}
		}
		st := dsTypeStyle{
			Name:       opt.Name,
			FontSize:   fmt.Sprintf("%dpx", ts.FontSize),
			FontWeight: weight,
			Usage:      typeUsage(opt.Name),
		}
		if ts.LineHeight > 0 {
			st.LineHeight = fmt.Sprintf("%dpx", ts.LineHeight)
		}
		ui.Styles = append(ui.Styles, st)
	}
	out.Type.Groups = append(out.Type.Groups, ui)

	raw, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(raw, '\n'), nil
}
