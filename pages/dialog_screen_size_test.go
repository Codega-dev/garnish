package pages

import (
	"testing"

	"example.com/garnish/app/accessrequests"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/overlay"
	"github.com/ricochet2200/glimmer/render"
)

// TestPluginDialogsCoverTheWindow pins that a dialog opened from a page that
// fills only part of the window is sized to the window: the scrim covers
// exactly the size the dialog was shown with, so the page's own size leaves
// the nav rail's width and the top bar's height unshaded.
func TestPluginDialogsCoverTheWindow(t *testing.T) {
	for name, open := range map[string]func(p *Plugins){
		"enable for a group": func(p *Plugins) {
			p.enableDialog(nil, enableFixtureSummary, []accessrequests.Group{{ID: "g-a", Name: "a"}})
		},
		"stop": func(p *Plugins) { p.confirmStop("id-chat") },
	} {
		t.Run(name, func(t *testing.T) {
			p := needsSchemaPage(t, "approved")
			window := inputs.NewContainer("window")
			window.AddChild(p)
			window.SetBounds(render.Rect{W: 1278, H: 788})
			p.SetBounds(render.Rect{X: 103, Y: 66, W: 1175, H: 722})
			open(p)
			var dlg *dialogs.Dialog
			for _, w := range overlay.Widgets() {
				if d, ok := w.(*dialogs.Dialog); ok {
					dlg = d
				}
			}
			if dlg == nil {
				t.Fatal("no dialog opened")
			}
			defer dlg.Close()
			if w, h := dlg.ScreenSize(); w != 1278 || h != 788 {
				t.Errorf("dialog sized to %dx%d, want the 1278x788 window", w, h)
			}
		})
	}
}
