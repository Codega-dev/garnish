package cards_test

import (
	"testing"

	"example.com/garnish/cards"
	"example.com/garnish/conformance/pagecheck"
)

// TestPluginPermissionsMatchesItsPreview pins the file against its own
// constructor: the fresh card's render leaves pp-count as "No permissions
// declared" (CountPermissions of no rows), so Build() must declare that same
// text rather than an empty label.
func TestPluginPermissionsMatchesItsPreview(t *testing.T) {
	findings, err := pagecheck.CheckGlimmerFileParity("plugin_permissions.glimmer.go", cards.NewPluginPermissionsCard())
	if err != nil {
		t.Fatalf("CheckGlimmerFileParity: %v", err)
	}
	if len(findings) != 0 {
		t.Errorf("plugin_permissions.glimmer.go and NewPluginPermissionsCard disagree: %v", findings)
	}
}
