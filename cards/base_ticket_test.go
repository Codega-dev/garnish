package cards

import (
	"testing"

	"example.com/garnish/app/databinding"
	"example.com/garnish/app/tickets"
	"github.com/ricochet2200/glimmer/core"
)

// The base panel is the fallback every unknown kind lands on: it renders
// the anchor title, the ticket body, and names the data custom-field keys
// without per-template Go code. Nil clears back to the placeholder.
func TestBaseTicket_RendersAnchorAndCustomKeys(t *testing.T) {
	b := NewBaseTicket()
	if databinding.RecordFor(b) == nil {
		t.Fatal("base panel has no record scope — the host has nothing to push to")
	}
	if b.title.Text == "" {
		t.Fatal("base panel title starts empty — want the placeholder")
	}

	b.SetRow(map[string]any{
		"id":    "t-1",
		"title": "Add retry",
		"data":  map[string]any{"severity": "high", "rule": "x"},
	})
	if b.title.Text != "Add retry" {
		t.Errorf("title = %q, want the row's title", b.title.Text)
	}
	if got := b.custom.Text; got == "" || !baseTicketContains(got, "severity") {
		t.Errorf("custom line = %q, want the data keys named", got)
	}

	b.SetRow(nil)
	if b.title.Text == "" {
		t.Error("cleared base panel lost its placeholder")
	}
	var _ tickets.View = b
}

// A row carrying a description shows its own words: a kind with no
// registered panel (Labels today) is still readable through the fallback.
// A row without one shows no body rather than a blank box; nil clears it.
func TestBaseTicket_RendersBodyWhenPresent(t *testing.T) {
	b := NewBaseTicket()
	b.SetRow(map[string]any{"id": "t-1", "title": "Misfit", "description": "Which label is right?"})
	if got := b.BodyText(); got != "Which label is right?" {
		t.Errorf("body = %q, want the row's description", got)
	}
	b.SetRow(map[string]any{"id": "t-2", "title": "Bare"})
	if got := b.BodyText(); got != "" {
		t.Errorf("body = %q, want hidden-without-text", got)
	}
	b.SetRow(nil)
	if got := b.BodyText(); got != "" {
		t.Errorf("cleared body = %q, want empty", got)
	}
}

func baseTicketContains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

// The static tree is declared in base_ticket.glimmer.go: title, body and
// custom labels resolve by id and stay mounted across rows (populated,
// empty, cleared).
func TestBaseTicket_ChildIDs(t *testing.T) {
	b := NewBaseTicket()
	for _, id := range []string{"base-title", "base-body", "base-custom"} {
		if core.FindByID(b, id) == nil {
			t.Fatalf("FindByID(%q) = nil, want the declared child", id)
		}
	}
	if b.title == nil || b.body == nil || b.custom == nil {
		t.Fatal("wired fields are nil — Build ids did not rebind")
	}
	seen := map[string]bool{}
	for _, ch := range b.Children() {
		seen[ch.ID()] = true
	}
	for _, id := range []string{"base-title", "base-body", "base-custom"} {
		if !seen[id] {
			t.Errorf("child %q not among %v", id, b.Children())
		}
	}

	b.SetRow(map[string]any{"id": "t-1", "title": "T", "description": "D", "data": map[string]any{"k": "v"}})
	b.SetRow(map[string]any{"id": "t-2", "title": "T2"})
	b.SetRow(nil)
	for _, id := range []string{"base-title", "base-body", "base-custom"} {
		if core.FindByID(b, id) == nil {
			t.Errorf("after rows and clear, FindByID(%q) = nil", id)
		}
	}
}
