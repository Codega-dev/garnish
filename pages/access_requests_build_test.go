package pages

import (
	"testing"

	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
)

// TestAccessRequests_CardDeclaredInBuild checks the approval card is
// declared in Build, inside the decision dialog, not attached by the
// constructor.
func TestAccessRequests_CardDeclaredInBuild(t *testing.T) {
	isolatePageEnv(t)

	built := unmountAtEnd(t, &AccessRequests{BaseWidget: core.NewBaseWidget("access-requests")})
	built.Build()
	page := unmountAtEnd(t, NewAccessRequests())
	for name, root := range map[string]core.Widget{"Build": built, "constructor": page} {
		dlg := core.FindByID(root, "ar-decision")
		if dlg == nil {
			t.Fatalf("%s: no ar-decision", name)
		}
		if _, ok := core.FindByID(dlg, "access-request-card").(*cards.AccessRequestCard); !ok {
			t.Errorf("%s: ar-decision holds no approval card", name)
		}
	}
	if page.card == nil || core.FindByID(page, "access-request-card") != core.Widget(page.card) {
		t.Error("page.card is not the declared card")
	}
}
