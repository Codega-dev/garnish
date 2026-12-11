package pagecheck

import (
	"testing"

	"example.com/garnish/conformance"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// TestIconNeedsLabelAcceptsDestinations: the destination glyphs and the
// favourite toggle need no label on an icon-only button; mail still does.
func TestIconNeedsLabelAcceptsDestinations(t *testing.T) {
	root := bcol("page",
		iconBtn("home", "home", "Home"),
		iconBtn("notif", "notifications", "Notifications"),
		iconBtn("acct", "person", "Account"),
		iconBtn("fav", "star", "Favourite"),
	)
	if n := countRule(CheckIconNeedsLabel(root, "test"), conformance.RuleIconNeedsLabel); n != 0 {
		t.Errorf("destination glyphs and the favourite toggle must not flag, got %d", n)
	}
	fs := CheckIconNeedsLabel(bcol("page", iconBtn("mail", "mail", "Mail")), "test")
	if n := countRule(fs, conformance.RuleIconNeedsLabel); n != 1 {
		t.Fatalf("mail on an icon-only button must still flag, got %d", n)
	}
}

// TestIconNeedsLabelAcceptsNewFolder: the create_new_folder glyph needs no
// label on an icon-only button.
func TestIconNeedsLabelAcceptsNewFolder(t *testing.T) {
	b := inputs.NewButton("b", "")
	b.SetVariant(theme.ButtonIcon)
	b.SetStartIcon("create_new_folder")
	root := inputs.NewContainer("root")
	root.AddChild(b)
	root.Layout(render.Rect{X: 0, Y: 0, W: 200, H: 100})
	if fs := CheckIconNeedsLabel(root, "x"); len(fs) != 0 {
		t.Errorf("create_new_folder on an icon-only button must not flag, got %d: %v", len(fs), fs)
	}
}
