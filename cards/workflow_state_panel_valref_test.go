package cards

import (
	"testing"

	"example.com/garnish/app/workflowgraph"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/predicate"
)

// TestRouteWhenReadyAcceptsValRef pins that a routing row whose
// condition compares a field to another field (ValRef, no Val) counts
// as complete.
func TestRouteWhenReadyAcceptsValRef(t *testing.T) {
	leaf := predicate.Node{Op: predicate.OpEq, Ref: "result.outcome", ValRef: "result.error"}
	if !routeWhenReady(leaf) {
		t.Fatal("routeWhenReady rejected a ValRef-only leaf")
	}
	if routeWhenReady(predicate.Node{Op: predicate.OpEq, Ref: "result.outcome"}) {
		t.Fatal("routeWhenReady accepted a leaf with neither Val nor ValRef")
	}
}

// TestWorkflowStatePanel_RoutesSaveFiresValRefRow drives a save with a
// ValRef routing row end to end.
func TestWorkflowStatePanel_RoutesSaveFiresValRefRow(t *testing.T) {
	p := NewWorkflowStatePanel()
	st, outgoing, states := samplePanelState()
	p.SetWorkflowState(st, outgoing, states)
	add, ok := core.FindByID(p, "panel-route-add").(*inputs.Button)
	if !ok || add == nil {
		t.Fatal("no + route button")
	}
	add.TriggerClick()
	p.routeEd(0).SetNode(predicate.Node{Op: predicate.OpEq, Ref: "result.outcome", ValRef: "result.error"})
	p.routeDest(0).SetValue("st-dead")
	p.fallbackEd.SetValue("st-changes")
	var gotRoutes []workflowgraph.Route
	p.OnRoutesChanged = func(_ string, rs []workflowgraph.Route, _ string) { gotRoutes = rs }
	save, ok := core.FindByID(p, "panel-routes-confirm").(*inputs.Button)
	if !ok || save == nil {
		t.Fatal("no save routing button")
	}
	save.TriggerClick()
	if len(gotRoutes) != 1 || gotRoutes[0].To != "st-dead" {
		t.Fatalf("routes = %+v, want one ValRef row to st-dead", gotRoutes)
	}
}
