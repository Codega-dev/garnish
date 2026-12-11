package workflowgraph

import (
	"testing"

	"github.com/ricochet2200/glimmer/predicate"
)

// TestGuardSchemaForSeedsStoredRefs pins that refs already stored on a
// state's guards validate: the ticket namespace is open server-side, so
// the panel must seed what storage contains instead of flagging it.
func TestGuardSchemaForSeedsStoredRefs(t *testing.T) {
	guard := `v2:{"op":"and","args":[{"op":"not_empty","ref":"ticket.premise"},{"op":"eq","ref":"ticket.status","val":"open"}]}`
	s := GuardSchemaFor([]string{guard})
	v := s.Field
	if _, ok := v("ticket.premise"); !ok {
		t.Error("stored ref ticket.premise must validate")
	}
	if _, ok := v("ticket.status"); !ok {
		t.Error("curated ref ticket.status must validate")
	}
	if _, ok := v("ticket.ownr"); ok {
		t.Error("fresh typo ticket.ownr must still flag invalid")
	}
}

// TestLegacyOutcomesMigrateToRoutes pins that a stored outcomes map
// routes identically before and after migration: stable key order, one
// result.outcome row per key, fallback carried through, and the simple
// rows mirroring back to the same map.
func TestLegacyOutcomesMigrateToRoutes(t *testing.T) {
	outcomes := map[string]string{"success": "s2", "failure": "s3"}
	routes, fallback := MigrateOutcomesToRoutes(outcomes, "s1")
	if fallback != "s1" {
		t.Errorf("fallback = %q, want s1", fallback)
	}
	if len(routes) != 2 || routes[0].To != "s3" || routes[1].To != "s2" {
		t.Fatalf("routes = %+v, want sorted [failure→s3 success→s2]", routes)
	}
	resolve := func(outcome string) predicate.Resolver {
		return func(ref string) any {
			if ref == "result.outcome" {
				return outcome
			}
			return nil
		}
	}
	if got := RouteFor(routes, fallback, resolve("failure")); got != "s3" {
		t.Errorf("failure routes to %q, want s3", got)
	}
	if got := RouteFor(routes, fallback, resolve("success")); got != "s2" {
		t.Errorf("success routes to %q, want s2", got)
	}
	if got := RouteFor(routes, fallback, resolve("timeout")); got != "s1" {
		t.Errorf("unknown outcome routes to %q, want fallback s1", got)
	}
	if mirror := MirrorRoutesToOutcomes(routes); len(mirror) != 2 || mirror["success"] != "s2" {
		t.Errorf("mirror = %v, want the original map", mirror)
	}
}

// TestRouteForFirstMatchWins pins ordered evaluation with rich
// conditions beyond single outcome words.
func TestRouteForFirstMatchWins(t *testing.T) {
	routes := []Route{
		{When: predicate.Node{Op: predicate.OpAnd, Args: []predicate.Node{
			{Op: predicate.OpEq, Ref: "result.outcome", Val: "failure"},
			{Op: predicate.OpGt, Ref: "result.attempts", Val: "3"},
		}}.Canonical(), To: "dead"},
		{When: OutcomeWhen("failure"), To: "retry"},
	}
	resolve := func(outcome, attempts string) predicate.Resolver {
		return func(ref string) any {
			switch ref {
			case "result.outcome":
				return outcome
			case "result.attempts":
				return attempts
			}
			return nil
		}
	}
	if got := RouteFor(routes, "fallback", resolve("failure", "5")); got != "dead" {
		t.Errorf("got %q, want dead", got)
	}
	if got := RouteFor(routes, "fallback", resolve("failure", "1")); got != "retry" {
		t.Errorf("got %q, want retry", got)
	}
}
