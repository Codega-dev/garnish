// Edit this file visually:
//
//	GARNISH_OPEN=pages/uml.glimmer.go go run ./cmd/garnish
package pages

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/uml"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (uml_ *Uml) Build() {
	uml_.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	uml_.SetStretch(1, 1)
	uml_toolbar := core.NewBaseWidget("uml-toolbar")
	uml_toolbar.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	uml_preview := inputs.NewButton("uml-preview", "Preview")
	catalog.ApplyVariant(uml_preview, "Button", "Text")
	uml_toolbar.AddChild(uml_preview)
	uml_apply := inputs.NewButton("uml-apply", "Apply to server")
	catalog.ApplyVariant(uml_apply, "Button", "Outlined")
	uml_toolbar.AddChild(uml_apply)
	uml_auto_arrange := inputs.NewButton("uml-auto-arrange", "Auto arrange")
	catalog.ApplyVariant(uml_auto_arrange, "Button", "Text")
	uml_toolbar.AddChild(uml_auto_arrange)
	uml_dsl_status := inputs.NewLabel("uml-dsl-status", "")
	uml_toolbar.AddChild(uml_dsl_status)
	uml_.AddChild(uml_toolbar)
	uml_groups := inputs.NewContainer("uml-groups")
	catalog.ApplyVariant(uml_groups, "Container", "Plain")
	uml_groups.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	uml_groups.SetVisible(false)
	uml_.AddChild(uml_groups)
	uml_canvas := uml.NewDiagram("uml-canvas")
	uml_canvas.ShowGrid = true
	uml_canvas.SetStretch(1, 1)
	uml_empty_state := inputs.NewLabel("uml-empty-state", "Nothing shown yet. Pick a group above, or right-click a table to bring in what links to it.")
	uml_empty_state.SetVisible(false)
	uml_empty_state.Wrap = true
	uml_canvas.AddChild(uml_empty_state)
	uml_.AddChild(uml_canvas)
}
