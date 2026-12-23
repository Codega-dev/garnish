package workflowgraph

import (
	"testing"
	"time"

	"github.com/ricochet2200/glimmer/predicate"
)

func TestGuardPreviewAgreesWithPredicateEvaluateOutsideUTC(t *testing.T) {
	prev := time.Local
	time.Local = time.FixedZone("test", -4*3600)
	defer func() { time.Local = prev }()

	node := predicate.Node{Op: predicate.OpBefore, Ref: "ticket.due", Val: "2026-10-15T12:00:00Z"}
	routes := []Route{{When: node.Canonical(), To: "next"}}
	resolve := func(ref string) any {
		if ref == "ticket.due" {
			return "2026-10-15 10:00:00"
		}
		return nil
	}

	got := RouteFor(routes, "fallback", resolve)
	pass, _ := predicate.Evaluate(node, resolve)

	want := "fallback"
	if pass {
		want = "next"
	}
	if got != want {
		t.Fatalf("preview = %q, want %q (Evaluate=%v)", got, want, pass)
	}
}
