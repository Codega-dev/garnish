package cards

import (
	"os"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/goread"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestTicketChatPanel_ApprovalDecidedIsWire pins the Build() wire: the
// chat's ApprovalDecided signal is connected once, to
// onApprovalDecided, instead of a hand subscription.
func TestTicketChatPanel_ApprovalDecidedIsWire(t *testing.T) {
	src, err := os.ReadFile("ticket_chat_panel.glimmer.go")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := goread.ParseSource("ticket_chat_panel.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatal(err)
	}
	var found []int
	for i, w := range doc.Wires {
		if w.SignalName == "ApprovalDecided" {
			found = append(found, i)
		}
	}
	if len(doc.Wires) != 1 || len(found) != 1 {
		t.Fatalf("doc.Wires = %+v, want exactly one ApprovalDecided wire", doc.Wires)
	}
	if got := doc.Wires[found[0]].Method; got != "onApprovalDecided" {
		t.Errorf("wire Method = %q, want %q", got, "onApprovalDecided")
	}
}

// TestTicketChatPanel_ApprovalDecidedIgnoredInThreadMode pins the
// thread-mode guard: a bound panel's decisions never reach the gate,
// even for a transcript row carrying a proposal.
func TestTicketChatPanel_ApprovalDecidedIgnoredInThreadMode(t *testing.T) {
	withTheme(t)
	p := NewTicketChatPanel("tcp-approval-thread")
	defer p.Close()
	p.SetTicketID("t-1")

	idx := p.Chat().AppendMessage(inputs.ChatRoleAssistant, "approve?")
	p.Chat().SetMessage(idx, inputs.ChatMessage{
		ID:   p.Chat().Messages()[idx].ID,
		Role: inputs.ChatRoleAssistant,
		Text: "approve?",
		Meta: map[string]string{"proposal": "prop-1"},
	})
	// No endpoint is set, so any gate contact would be visible as a
	// panic or a spawned Decide; the guard must return first.
	before := p.builtinSvc
	p.onApprovalDecided(p.Chat().Messages()[idx].ID, true)
	p.onApprovalDecided(p.Chat().Messages()[idx].ID, false)
	if p.builtinSvc != before {
		t.Error("thread-mode decision reached the gate")
	}
}
