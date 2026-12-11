// Edit this file visually:
//
//	GARNISH_OPEN=pages/prose_tab_pane.glimmer.go go run ./cmd/garnish
package pages

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (proseTabPane *ProseTabPane) Build() {
	proseTabPane.SetLayout(layout.NewVerticalLayout(0))
	proseTabPane.SetStretch(1, 1)
	tb := editors.NewUnboundEditorToolbar(proseTabPane.ID() + "-toolbar")
	row := core.NewBaseWidget(proseTabPane.ID() + "-row")
	row.SetLayout(layout.NewHorizontalLayout(0))
	row.SetStretch(1, 1)
	canvas := inputs.NewContainer(proseTabPane.ID() + "-canvas")
	canvas.Fill = theme.ColorValue{Token: "SurfaceDim"}
	canvas.SetLayout(layout.NewVerticalLayout(0))
	canvas.SetStretch(1, 1)
	canvas.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(theme.InsetUnitLg), Top: theme.Active().Tokens.Space(theme.InsetUnitLg), Right: theme.Active().Tokens.Space(theme.InsetUnitLg), Bottom: theme.Active().Tokens.Space(theme.InsetUnitLg)}})
	ed := editors.NewEditor(proseTabPane.ID()+"-doc", nil)
	ed.Fill = theme.ColorValue{Token: "Surface"}
	ed.SetStretch(1, 1)
	canvas.AddChild(ed)
	row.AddChild(canvas)
	comments := inputs.NewDiscussion(proseTabPane.ID() + "-comments")
	comments.SetFixedSize(320, 0)
	comments.SetStretch(0, 1)
	row.AddChild(comments)
	proseTabPane.AddChild(tb)
	proseTabPane.AddChild(row)
}