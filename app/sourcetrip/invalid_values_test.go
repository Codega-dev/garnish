package sourcetrip

import (
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// TestInvalidValuesReportsEachKind pins one report per slot kind the emitter
// cannot write, each naming the widget, field, value and the valid names.
func TestInvalidValuesReportsEachKind(t *testing.T) {
	cases := []struct {
		name, typeName string
		props          map[string]any
		field, value   string
		want           string // a name the Want list must contain
	}{
		{"colour value token", "*inputs.Chip", map[string]any{"Fill": "token:Theme/Tertiary"}, "Fill", "token:Theme/Tertiary", "Primary"},
		{"enum spelling", "*inputs.Chip", map[string]any{"Color": "Tertiary"}, "Color", "Tertiary", "WidgetColorPrimary"},
		{"style token", "*inputs.Chip", map[string]any{StyleKey: map[string]any{"background": "token:Theme/Nope"}}, "BackgroundColorToken", "token:Theme/Nope", "Primary"},
		{"button state style token", "*inputs.Button", map[string]any{"normalStyle": map[string]any{"textColor": "token:Theme/Nope"}}, "NormalStyle.TextColorToken", "token:Theme/Nope", "Primary"},
		{"value icon colour", "*inputs.Tree", map[string]any{"Columns": []any{map[string]any{"ValueIcons": []any{map[string]any{"Value": "x", "Icon": "check", "Color": "token:Theme/Nope"}}}}}, "Columns[0].ValueIcons[0].Color", "token:Theme/Nope", "Primary"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := InvalidValues(c.typeName, "w1", c.props)
			if len(got) != 1 {
				t.Fatalf("InvalidValues = %+v, want one report", got)
			}
			iv := got[0]
			if iv.WidgetID != "w1" || iv.Field != c.field || iv.Value != c.value {
				t.Errorf("report = %+v, want w1 / %s / %s", iv, c.field, c.value)
			}
			if !strings.Contains(", "+iv.Want+",", " "+c.want+",") {
				t.Errorf("Want = %q, missing %s", iv.Want, c.want)
			}
		})
	}
}

// TestInvalidValuesAcceptsValid pins the false-positive side: valid tokens,
// swatch display names, hex literals, known enums and unset values report
// nothing. A swatch display name resolves only against a loaded theme's role
// palette (as in the designer), so the test loads one.
func TestInvalidValuesAcceptsValid(t *testing.T) {
	prev := theme.Active()
	t.Cleanup(func() { theme.SetTheme(prev) })
	theme.SetTheme(themes.Light())
	props := map[string]any{
		"Fill":   "token:Theme/Primary",
		"Color":  "WidgetColorPrimary",
		StyleKey: map[string]any{"background": "token:Theme/Surface Dim", "textColor": "#112233ff"},
	}
	if got := InvalidValues("*inputs.Chip", "c", props); len(got) != 0 {
		t.Fatalf("InvalidValues = %+v, want none", got)
	}
	if got := InvalidValues("*inputs.Chip", "c", map[string]any{"Fill": "", "Color": nil}); len(got) != 0 {
		t.Fatalf("unset values reported: %+v", got)
	}
}
