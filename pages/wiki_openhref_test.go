package pages

import "testing"

// OpenHref is what the app route (#/wiki/<slug>) calls: given a page link it
// loads that page into the viewer.
func TestWikiOpenHrefLoadsPage(t *testing.T) {
	f := newAnchorFixture(t, map[string]string{"guides/setup": "# Setup\n\nDetails."}, nil)

	f.w.OpenHref("/guides/setup")
	f.waitBody(t, "# Setup")
}
