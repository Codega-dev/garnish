package pages

import (
	"testing"

	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
)

// TestAccessRequests_CardDeclaredInBuild checks the approval card is declared
// in Build as the only child of ar-card-host, not attached by the constructor.
func TestAccessRequests_CardDeclaredInBuild(t *testing.T) {
	isolatePageEnv(t)

	page := unmountAtEnd(t, NewAccessRequests())

	host := core.FindByID(page, "ar-card-host")
	if host == nil {
		t.Fatal("no ar-card-host")
	}
	kids := host.Children()
	if len(kids) != 1 {
		t.Fatalf("ar-card-host children = %d, want 1", len(kids))
	}
	if got := kids[0].ID(); got != "access-request-card" {
		t.Fatalf("ar-card-host child id = %q, want access-request-card", got)
	}
	card, ok := kids[0].(*cards.AccessRequestCard)
	if !ok || card == nil {
		t.Fatalf("ar-card-host child = %T, want *cards.AccessRequestCard", kids[0])
	}
	if page.card != card {
		t.Fatal("FindByID access-request-card is not the card page.card holds")
	}

	fresh := unmountAtEnd(t, &AccessRequests{BaseWidget: core.NewBaseWidget("access-requests")})
	fresh.Build()
	freshHost := core.FindByID(fresh, "ar-card-host")
	if freshHost == nil {
		t.Fatal("fresh build has no ar-card-host")
	}
	freshKids := freshHost.Children()
	if len(freshKids) != 1 {
		t.Fatalf("fresh ar-card-host children = %d, want 1", len(freshKids))
	}
	if got := freshKids[0].ID(); got != "access-request-card" {
		t.Fatalf("fresh ar-card-host child id = %q, want access-request-card", got)
	}
	if _, ok := freshKids[0].(*cards.AccessRequestCard); !ok {
		t.Fatalf("fresh ar-card-host child = %T, want *cards.AccessRequestCard", freshKids[0])
	}
}
