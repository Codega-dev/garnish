package widgets

import (
	"testing"
	"time"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/render"
)

// TestNotificationList_RightClickOpensConfigureBinding is the end-to-end
// proof of the feed's ask: right-clicking a NotificationList on the design
// canvas offers "Configure notifications…" and opening it launches the one
// binding dialog for that feed — the catalog's DataShapeNotifications
// declaration routes it, not a list of type names. Modelled on the ComboBox
// test: a real right-click through the dispatcher, exercising hit-test →
// OnContextMenu bubble → handleContextMenu routing over the live widget.
func TestNotificationList_RightClickOpensConfigureBinding(t *testing.T) {
	prev := dispatch.SetActiveDispatcher(dispatch.NewDispatcher())
	defer dispatch.SetActiveDispatcher(prev)
	d := dispatch.ActiveDispatcher()

	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "NotificationList", ID: "feed"})

	c := NewCanvas(catalog.New(), doc, func(string) {}, func() {})
	opened := ""
	c.OpenBindingWizard = func(id string) { opened = id }
	c.Reset(doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 300})

	cn := c.FindCanvasNode("feed")
	if cn == nil {
		t.Fatal("NotificationList CanvasNode missing after Reset/Layout")
	}
	b := cn.Bounds()
	if b.W <= 0 || b.H <= 0 {
		t.Fatalf("feed laid out with empty bounds %+v — can't right-click it", b)
	}
	pt := render.ScreenPoint{X: b.X + b.W/2, Y: b.Y + b.H/2}
	d.SimulateClick(c, core.MouseButtonRight, pt, 0, time.Now())

	click := configureNotificationsItem(t, c)
	if click == nil {
		t.Fatal("right-clicking a NotificationList on the canvas did not offer 'Configure notifications…'")
	}
	click()
	if opened != "feed" {
		t.Fatalf("'Configure notifications…' opened %q, want feed", opened)
	}
}

// configureNotificationsItem returns the OnClick of the "Configure
// notifications…" context item, or nil when the current menu doesn't have
// it.
func configureNotificationsItem(t *testing.T, c *Canvas) func() {
	t.Helper()
	if c.contextMenu == nil {
		return nil
	}
	for _, it := range c.contextMenu.Items {
		if it.Label == "Configure notifications…" {
			return it.OnClick
		}
	}
	return nil
}
