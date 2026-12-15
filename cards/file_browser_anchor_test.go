package cards

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/render"
)

// anchorSiblingDoc is the sibling file's body: its "# Target Heading" sits
// below enough filler that landing on it scrolls within a short pane.
const anchorSiblingDoc = `# Intro

lead paragraph

filler one

filler two

filler three

filler four

# Target Heading

after the heading
`

// TestFileBrowserCrossFileAnchorScrolls proves a markdown link to a sibling
// file's section ("sibling.md#target-heading") opens that file and lands the
// tab on the heading the fragment names — and re-following the link with the
// tab already open focuses it and scrolls there again.
func TestFileBrowserCrossFileAnchorScrolls(t *testing.T) {
	fb := newFileBrowser()
	m := files.NewMemFS()
	m.Seed(map[string]string{
		"/doc.md":     "# Doc\n\nsee [the target](sibling.md#target-heading)\n",
		"/sibling.md": anchorSiblingDoc,
	})
	fb.SetFS(m)

	fb.followLink("/doc.md", core.ClassifyLink("sibling.md#target-heading"))
	if len(fb.tabPaths) != 1 || fb.tabPaths[0] != "/sibling.md" {
		t.Fatalf("link should open the sibling file; tabPaths = %v", fb.tabPaths)
	}
	ed, ok := firstDescendant[*editors.Editor](fb.tabs)
	if !ok {
		t.Fatal("opened file should produce an Editor tab")
	}
	// The tab has no layout yet when the link scrolls it: the request is
	// remembered and applied by this first layout.
	ed.Layout(render.Rect{X: 0, Y: 0, W: 320, H: 80})
	if off := ed.ScrollOffset(); off <= 0 {
		t.Fatalf("offset on the target heading = %d, want > 0", off)
	}

	// Re-following the link with the tab already open focuses it and
	// scrolls to the heading again — no duplicate tab.
	ed.SetScrollOffset(0)
	fb.followLink("/sibling.md", core.ClassifyLink("sibling.md#target-heading"))
	if len(fb.tabPaths) != 1 {
		t.Fatalf("re-follow should not duplicate the tab; tabPaths = %v", fb.tabPaths)
	}
	if off := ed.ScrollOffset(); off <= 0 {
		t.Fatalf("offset after re-following the link = %d, want > 0", off)
	}
}
