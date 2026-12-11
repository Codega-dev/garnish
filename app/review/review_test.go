package review

import (
	"testing"

	// Registers the standard glimmer widgets in the catalog, which is what
	// ComponentWidget resolves against.
	_ "github.com/ricochet2200/glimmer/inputs"
)

func TestComponentWidget_ResolvesALowerCasedLeaf(t *testing.T) {
	cases := map[string]string{
		"glimmer/inputs/spacer":            "Spacer",
		"glimmer/display/notificationlist": "NotificationList",
		"glimmer/inputs/button":            "Button",
		"glimmer/inputs/tree":              "Tree",
		"Button":                           "Button", // already canonical, no path
		"glimmer/inputs/BUTTON":            "Button", // case-insensitive by construction
	}
	for component, want := range cases {
		got, ok := ComponentWidget(component)
		if !ok {
			t.Errorf("ComponentWidget(%q) did not resolve", component)
			continue
		}
		if got != want {
			t.Errorf("ComponentWidget(%q) = %q, want %q", component, got, want)
		}
	}
}

func TestComponentWidget_RejectsWhatIsNotAWidget(t *testing.T) {
	// A package path whose leaf is no widget is the exact case that made mci's
	// grounding bundles come back empty — worth locking here too.
	for _, component := range []string{"glimmer/inputs", "", "/", "glimmer/inputs/nosuchwidget"} {
		if name, ok := ComponentWidget(component); ok {
			t.Errorf("ComponentWidget(%q) resolved to %q, want no match", component, name)
		}
	}
}
