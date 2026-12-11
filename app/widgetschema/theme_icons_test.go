package widgetschema

import (
	"testing"

	"github.com/ricochet2200/glimmer/theme"
)

func TestThemeIconNamesHasEveryIconConstant(t *testing.T) {
	if ThemeIconNames["IconClose"] != theme.IconClose {
		t.Errorf("IconClose = %q", ThemeIconNames["IconClose"])
	}
	if ThemeIconNames["IconFilter"] != theme.IconFilter {
		t.Errorf("IconFilter = %q", ThemeIconNames["IconFilter"])
	}
	if len(ThemeIconNames) < 40 {
		t.Errorf("only %d entries", len(ThemeIconNames))
	}
}
