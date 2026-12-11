//go:build shots

package cards

import (
	"example.com/garnish/app/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

// This file stages the handler picker shot for the widget-shots harness
// over demo candidates — the same builder the connector uses, so the shot
// cannot drift from the real affordance.

// HandlerPickerShot stages the picker over demo candidates for the shot
// harness — the same builder the connector uses, so the shot cannot drift
// from the real affordance. Rendered open, since a closed dropdown shows
// nothing but its placeholder.
func HandlerPickerShot() core.Widget {
	cands := []targetCandidate{
		{kind: candPage, recvID: "root", recvType: "AuthPage",
			method: catalog.MethodEntry{Name: "refresh", Doc: "Re-runs the active query against the configured server, reconciles the result with any unsaved local edits, and repaints the table without disturbing the scroll position."}},
		{kind: candPage, recvID: "root", recvType: "AuthPage",
			method: catalog.MethodEntry{Name: "onAdd", Doc: "Inserts a blank person row."}},
		{kind: candPage, recvID: "root", recvType: "AuthPage",
			method: catalog.MethodEntry{Name: "onSubmit", ParamTypes: []string{"string"}, Doc: "Validates and saves the form."}},
	}
	// Anchored at the top of a filling column so the opened dropdown — which
	// falls below its trigger — is wholly in frame.
	host := core.NewBaseWidget("hp-shot-host")
	host.SetLayout(layout.NewVerticalLayout(0))
	host.SetStretch(1, 1)
	host.AddChild(newHandlerPicker("hp-shot", cands, "AuthPage", func(targetCandidate) {}))
	host.AddChild(inputs.NewSpacer("hp-shot-spacer"))
	return host
}
