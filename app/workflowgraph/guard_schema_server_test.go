package workflowgraph

import (
	"testing"

	"github.com/ricochet2200/glimmer/predicate"
)

// TestGuardSchemaOffersServerRefs pins the guard field list to the
// operands the server accepts, with actor.kind's choices and stored refs
// still offered.
func TestGuardSchemaOffersServerRefs(t *testing.T) {
	fields := GuardSchema().Fields()
	want := []string{
		"ticket.ownerUserId", "ticket.assigneeId", "ticket.parentId", "ticket.title",
		"actor.kind", "actor.id", "actor.email", "actor.agent",
		"links.blocked_by_open",
	}
	if len(fields) != len(want) {
		t.Fatalf("GuardSchema fields = %d, want %d: %+v", len(fields), len(want), fields)
	}
	for i, ref := range want {
		if fields[i].Ref != ref {
			t.Errorf("field[%d] = %q, want %q", i, fields[i].Ref, ref)
		}
	}
	kind, ok := GuardSchema().Field("actor.kind")
	if !ok || kind.Kind != predicate.KindChoice {
		t.Fatalf("actor.kind = %+v, ok=%v, want KindChoice", kind, ok)
	}
	var opts []string
	for _, o := range kind.Options {
		opts = append(opts, o.Value)
	}
	if len(opts) != 3 || opts[0] != "human" || opts[1] != "plugin" || opts[2] != "service" {
		t.Errorf("actor.kind options = %v, want [human plugin service]", opts)
	}
	if f, ok := GuardSchema().Field("links.blocked_by_open"); !ok || f.Kind != predicate.KindNumber {
		t.Errorf("links.blocked_by_open = %+v, ok=%v, want KindNumber", f, ok)
	}
	// A ref stored on a guard and not in the list is still offered.
	guard := predicate.Node{Op: predicate.OpEq, Ref: "data.region", Val: "eu"}.Canonical()
	if _, ok := GuardSchemaFor([]string{guard}).Field("data.region"); !ok {
		t.Error("stored ref data.region must be offered by GuardSchemaFor")
	}
}
