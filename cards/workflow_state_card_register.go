package cards

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
)

// init registers WorkflowStateCard in glimmer's catalog with its bindable
// properties, so graph/container template bindings can address them and
// the inspector lists them — the FontCard precedent (font_card_variants.go):
// glimmer stays ignorant of the widget (garnish calls the generic
// Register), and the project-widget generator keeps owning construction.
func init() {
	catalog.Register(catalog.Widget{
		Name:        "WorkflowStateCard",
		Summary:     "One workflow state as a card: kind icon + name header, category border.",
		Category:    "widgets",
		Constructor: "NewWorkflowStateCard",
		Qualifier:   "cards",
		ImportPath:  "example.com/garnish/cards",
		New:         func(string) core.Widget { return NewWorkflowStateCard() },
		Fields: []catalog.FieldSpec{
			{
				Name: "Title", Label: "Title", Type: catalog.FieldString, Default: "",
				Doc: "State name: the header title beside the kind icon.",
				Get: func(w core.Widget) any {
					c, ok := w.(*WorkflowStateCard)
					if !ok || c == nil {
						return ""
					}
					return c.TitleText()
				},
				Set: func(w core.Widget, v any) { w.(*WorkflowStateCard).SetTitle(v.(string)) },
			},
			{
				Name: "Category", Label: "Category", Type: catalog.FieldString, Default: "",
				Doc: "State category: recolors the border (todo/outline, in-progress/primary, done/success, dropped/error).",
				Get: func(w core.Widget) any { return w.(*WorkflowStateCard).category },
				Set: func(w core.Widget, v any) { w.(*WorkflowStateCard).SetCategory(v.(string)) },
			},
			{
				Name: "ActorKind", Label: "Actor kind", Type: catalog.FieldString, Default: "",
				Doc: "State kind: human states get the person icon, everything else the terminal one.",
				Get: func(w core.Widget) any { return w.(*WorkflowStateCard).kind },
				Set: func(w core.Widget, v any) { w.(*WorkflowStateCard).SetActorKind(v.(string)) },
			},
			{
				Name: "Handler", Label: "Handler", Type: catalog.FieldString, Default: "",
				Doc: "Bound plugin function for computer states (workflowStates.handler). Seeds the binder; empty clears it.",
				Get: func(w core.Widget) any { return w.(*WorkflowStateCard).Handler() },
				Set: func(w core.Widget, v any) { w.(*WorkflowStateCard).SetHandler(v.(string)) },
			},
			{
				Name: "StateID", Label: "State ID", Type: catalog.FieldString, Default: "",
				Doc: "Workflow state id for save-back. Carried through stamping so handler picks persist against the right row.",
				Get: func(w core.Widget) any { return w.(*WorkflowStateCard).stateID },
				Set: func(w core.Widget, v any) { w.(*WorkflowStateCard).SetStateID(v.(string)) },
			},
		},
	})
}
