package ops_test

import (
	"strings"
	"testing"

	"example.com/garnish/app/ops"
)

func TestCreateTicketLinkValidate(t *testing.T) {
	if err := (ops.CreateTicketLink{FromTicketID: "a", ToTicketID: "b", Kind: "blocks"}).Validate(); err != nil {
		t.Fatalf("blocks: %v", err)
	}
	if err := (ops.CreateTicketLink{FromTicketID: "a", ToTicketID: "b", Kind: "blocked_by"}).Validate(); err == nil {
		t.Fatal("blocked_by must be rejected (derived, not stored)")
	}
	if err := (ops.CreateTicketLink{FromTicketID: "a", ToTicketID: "a", Kind: "blocks"}).Validate(); err == nil {
		t.Fatal("self link must be rejected")
	}
}

func TestCreateTicketLinkSendsEnumLiteral(t *testing.T) {
	op := ops.CreateTicketLink{GroupID: "g", FromTicketID: "a", ToTicketID: "b", Kind: "blocks"}
	doc := op.GraphQL()
	if !strings.Contains(doc, "kind:blocks") {
		t.Errorf("kind must be sent as the enum literal, got %s", doc)
	}
	if strings.Contains(doc, "$k") {
		t.Errorf("kind must not be a String variable, got %s", doc)
	}
	if _, ok := op.Vars()["k"]; ok {
		t.Error("Vars must not carry k")
	}
}
