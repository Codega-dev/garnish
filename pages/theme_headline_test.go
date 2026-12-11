package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/theme"
)

// The Theme page's UI role catalog lists the Display and Headline roles, largest
// first, each with a usage line for its font card.
func TestThemePageListsDisplayAndHeadline(t *testing.T) {
	cat := uiTextStyleCatalog()
	idx := map[theme.UITextStyleVariant]int{}
	for i, v := range cat {
		idx[v.variant] = i
	}
	for _, want := range []struct {
		variant theme.UITextStyleVariant
		name    string
	}{
		{theme.UITextStyleDisplay, "Display"},
		{theme.UITextStyleHeadline, "Headline"},
	} {
		i, ok := idx[want.variant]
		if !ok {
			t.Errorf("uiTextStyleCatalog() has no %s row", want.name)
			continue
		}
		if cat[i].name != want.name {
			t.Errorf("row %d name = %q, want %q", i, cat[i].name, want.name)
		}
		if cat[i].desc == "" {
			t.Errorf("%s row has no description", want.name)
		}
		if uiTextStyleUsage(want.variant) == "" {
			t.Errorf("%s has no usage line", want.name)
		}
	}
	if idx[theme.UITextStyleDisplay] != 0 || idx[theme.UITextStyleHeadline] != 1 {
		t.Errorf("Display/Headline at %d/%d, want 0/1 (ahead of Title)", idx[theme.UITextStyleDisplay], idx[theme.UITextStyleHeadline])
	}
}
