//go:build shots

package cards

import (
	"example.com/garnish/app/workflowgraph"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/predicate"
)

// This file stages the workflow state panel shot for the widget-shots
// harness through the same setters the page uses, so the shot cannot
// drift from the app.

// WorkflowStatePanelShot stages the panel with one guarded move open —
// for the shot harness, through the same setters the page uses. The guard
// nests a group inside a group and carries messages on some leaves, so the
// shot shows the indent, the combinators and the notes the real boards use.
func WorkflowStatePanelShot() core.Widget {
	guard := predicate.Node{Op: predicate.OpAnd, Args: []predicate.Node{
		{Op: predicate.OpNotEmpty, Ref: "ticket.component", Msg: "no component — producer must place this finding"},
		{Op: predicate.OpOr, Args: []predicate.Node{
			{Op: predicate.OpAnd, Args: []predicate.Node{
				{Op: predicate.OpEq, Ref: "ticket.source", Val: "visual"},
				{Op: predicate.OpNotEmpty, Ref: "data.page"},
			}},
			{Op: predicate.OpEq, Ref: "ticket.source", Val: "conformance"},
		}},
		{Op: predicate.OpEq, Ref: "actor.kind", Val: "human", Msg: "needs a person"},
	}}
	p := NewWorkflowStatePanel()
	p.SetWorkflowState(workflowgraph.State{
		ID: "st-fix", Name: "fix_proposed", Category: "in_progress", Kind: "plugin",
	}, []workflowgraph.Transition{
		{ID: "t1", From: "fix_proposed", To: "applied", Name: "Apply", Roles: []string{"kind:plugin"}},
		{ID: "t2", From: "fix_proposed", To: "changes_requested", Name: "Request changes", Roles: []string{"kind:human"}, Guard: guard.Canonical()},
	}, []workflowgraph.State{
		{ID: "st-fix", Name: "fix_proposed"},
		{ID: "st-applied", Name: "applied"},
		{ID: "st-changes", Name: "changes_requested"},
	})
	p.ExpandGuard("t2")
	return p
}
