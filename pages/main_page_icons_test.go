package pages

import (
	"os"
	"regexp"
	"testing"

	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// Every rail icon name in main_page.glimmer.go must resolve in the active
// icon set: an IconOnly rail renders an unknown name as a blank, silently
// hiding the whole tab (this is how Review shipped invisible).
func TestMainPageRailIconsResolve(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })

	raw, err := os.ReadFile("main_page.glimmer.go")
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`SetTabIconByName\(\d+, "([^"]+)"\)`)
	names := re.FindAllSubmatch(raw, -1)
	if len(names) == 0 {
		t.Fatal("no rail icons found")
	}
	seen := map[string]bool{}
	for _, m := range names {
		name := string(m[1])
		if seen[name] {
			continue
		}
		seen[name] = true
		if theme.Active().Icons == nil {
			t.Fatal("no icon provider")
		}
		if theme.Active().Icons.Get(name, 24) == nil {
			t.Errorf("rail icon %q does not resolve — the tab renders blank", name)
		}
	}
}
