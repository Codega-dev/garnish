package pages

import (
	"reflect"
	"testing"

	"example.com/garnish/app/designs"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
)

// TestDesignsPanelIsDeclaredHidden checks the design panel is declared in
// Build inside designs-panel-host, hidden until a design is opened.
func TestDesignsPanelIsDeclaredHidden(t *testing.T) {
	page := offlineDesigns(t, designs.Bundle{})

	childIDs := func() []string {
		detail := core.FindByID(page, "designs-detail")
		if detail == nil {
			t.Fatal("no designs-detail")
		}
		var ids []string
		for _, ch := range detail.Children() {
			ids = append(ids, ch.ID())
		}
		return ids
	}
	want := []string{"designs-detail-empty", "designs-panel-host"}
	if got := childIDs(); !reflect.DeepEqual(got, want) {
		t.Fatalf("designs-detail children = %v, want %v", got, want)
	}

	host := core.FindByID(page, "designs-panel-host")
	empty := core.FindByID(page, "designs-detail-empty")
	if host == nil || empty == nil {
		t.Fatal("designs-panel-host or designs-detail-empty missing")
	}
	if host.Base().IsVisible() {
		t.Fatal("designs-panel-host is visible before a design is opened")
	}
	if !empty.Base().IsVisible() {
		t.Fatal("designs-detail-empty is hidden before a design is opened")
	}

	ticket, _ := core.FindByID(page, "design-ticket").(*cards.DesignTicketPanel)
	if ticket == nil {
		t.Fatalf("design-ticket = %T, want *cards.DesignTicketPanel", core.FindByID(page, "design-ticket"))
	}
	if ticket != page.Panel() {
		t.Fatal("FindByID design-ticket is not the panel page.Panel() returns")
	}

	page.OpenDesign("x")
	if !host.Base().IsVisible() {
		t.Fatal("designs-panel-host is hidden after OpenDesign")
	}
	if empty.Base().IsVisible() {
		t.Fatal("designs-detail-empty is visible after OpenDesign")
	}
	if got := childIDs(); !reflect.DeepEqual(got, want) {
		t.Fatalf("designs-detail children after open = %v, want %v", got, want)
	}

	page.OpenDesign("")
	if host.Base().IsVisible() {
		t.Fatal("designs-panel-host is visible after closing the design")
	}
	if !empty.Base().IsVisible() {
		t.Fatal("designs-detail-empty is hidden after closing the design")
	}
	if got := childIDs(); !reflect.DeepEqual(got, want) {
		t.Fatalf("designs-detail children after close = %v, want %v", got, want)
	}
}
