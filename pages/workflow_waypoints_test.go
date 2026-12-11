package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/graphs"
	"github.com/ricochet2200/glimmer/render"
)

// TestWorkflow_WaypointsEditable: the workflow canvas opts into the
// waypoint gestures (session-only — SetGraph reseeds and re-arranges,
// so nothing persists them). An added point publishes through the
// standard event for manual router exercise.
func TestWorkflow_WaypointsEditable(t *testing.T) {
	w := NewWorkflow()
	gr := w.graph()
	if gr == nil {
		t.Fatal("workflow graph missing")
	}
	if !gr.WaypointsEditable {
		t.Fatal("WaypointsEditable not set on the workflow graph")
	}
	edges := gr.Edges()
	if len(edges) == 0 {
		t.Fatal("sample graph has no edges to waypoint")
	}
	id := edges[0].EdgeID
	var events []graphs.EdgeWaypointsEvent
	gr.SubscribeEdgeWaypointsChanged(func(ev graphs.EdgeWaypointsEvent) {
		events = append(events, ev)
	})
	if idx := gr.AddEdgeWaypoint(id, render.Point{X: 200, Y: 150}); idx < 0 {
		t.Fatalf("AddEdgeWaypoint(%s) refused", id)
	}
	if len(events) != 1 || events[0].EdgeID != id || len(events[0].Points) != 1 {
		t.Fatalf("events = %+v, want one single-point event for %s", events, id)
	}
}
