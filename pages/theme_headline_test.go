package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/theme"
)

// The Theme page's UI role catalog lists the Display roles and Headline,
// largest first, each with a description and a usage line for its font card.
func TestThemePageListsDisplayRoles(t *testing.T) {
	cat := uiTextStyleCatalog()
	want := []struct {
		variant theme.UITextStyleVariant
		name    string
	}{
		{theme.UITextStyleDisplayLarge, "Display Large"},
		{theme.UITextStyleDisplayMedium, "Display Medium"},
		{theme.UITextStyleDisplaySmall, "Display Small"},
		{theme.UITextStyleHeadline, "Headline"},
	}
	if len(cat) < len(want) {
		t.Fatalf("uiTextStyleCatalog() has %d rows, want at least %d", len(cat), len(want))
	}
	for i, w := range want {
		row := cat[i]
		if row.variant != w.variant {
			t.Errorf("row %d variant = %v, want %v (%s)", i, row.variant, w.variant, w.name)
		}
		if row.name != w.name {
			t.Errorf("row %d name = %q, want %q", i, row.name, w.name)
		}
		if row.desc == "" {
			t.Errorf("%s row has no description", w.name)
		}
		if uiTextStyleUsage(w.variant) == "" {
			t.Errorf("%s has no usage line", w.name)
		}
	}
}
