//go:build shots

package pages

import (
	"example.com/garnish/app/workflowgraph"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/render"
)

// This file stages the workflow page shots for the widget-shots harness
// through the same sample path the live page boots from, so the shots
// cannot drift from what the app renders offline.

// WorkflowGroupsShot stages the page with an outcome-routed, guarded
// workflow so the shot harness exercises edge groups end to end: outcome
// icons and the gate badge on real ButtonGroups in edge frames, through
// layout and draw.
// WorkflowShot builds the page through the same sample path the live page
// boots from, so the shot cannot drift from what the app renders offline.
func WorkflowGroupsShot() core.Widget {
	w := NewWorkflow()
	w.SetGraph(workflowgraph.Graph{Kind: "t", States: map[string]workflowgraph.State{
		"s1": {ID: "s1", Name: "queued", Category: "open", Kind: "plugin",
			Handler:  "mci.bugs.fix",
			Outcomes: map[string]string{"success": "s2", "failure": "s3"}},
		"s2": {ID: "s2", Name: "applied", Category: "done", Kind: "human"},
		"s3": {ID: "s3", Name: "dismissed", Category: "done", Kind: "human"},
	}, Edges: []workflowgraph.Transition{
		{ID: "t1", From: "queued", To: "applied", Name: "Apply", Roles: []string{"kind:plugin"}},
		{ID: "t2", From: "queued", To: "dismissed", Name: "Dismiss", Roles: []string{"kind:human"},
			Guard: `v2:{"op":"eq","ref":"actor.kind","val":"human"}`},
	}}, "")
	w.Layout(render.Rect{X: 0, Y: 0, W: 960, H: 700})
	return w
}

// The harness never runs Update, so the deferred fit runs here: lay out at
// the shot size, then frame the arranged diagram before returning.
func WorkflowShot() core.Widget {
	w := NewWorkflow()
	w.Layout(render.Rect{X: 0, Y: 0, W: 960, H: 700})
	if g := w.graph(); g != nil {
		g.ZoomToFit(fitPadding)
		w.pendingFit = false
	}
	return w
}
