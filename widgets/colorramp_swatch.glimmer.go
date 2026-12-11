package widgets

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
//
// The caption stretches along the row; the badge and the edit button trail
// with tight gaps between 1-unit side padding, centred on the row. The
// badge and button start hidden — the ramp shows them only for the seed /
// editable stops it binds. The tooltip carries no text until the ramp
// binds the stop's usage note; it sits right after the caption so its
// zero width and the row spacing around it are absorbed by the caption's
// stretch, leaving the trailing badge/button at the box edge.
func (colorRampSwatch *ColorRampSwatch) Build() {
	colorRampSwatch.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	colorRampSwatch.SetLayoutCrossAlign(core.AlignCenter)
	colorRampSwatch.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(1), Right: theme.Active().Tokens.Space(1)}})
	label := inputs.NewLabel(colorRampSwatch.ID()+"-label", "")
	label.Inert = true
	label.Typography = theme.UITextStyleButton
	label.SetStretch(1, 0)
	colorRampSwatch.AddChild(label)
	tip := inputs.NewToolTip(colorRampSwatch.ID()+"-tip", "")
	colorRampSwatch.AddChild(tip)
	seedbadge := inputs.NewLabel(colorRampSwatch.ID()+"-seedbadge", "Base")
	seedbadge.SetVisible(false)
	seedbadge.Inert = true
	seedbadge.Typography = theme.UITextStyleButton
	seedbadge.Align = inputs.TextAlignRight
	colorRampSwatch.AddChild(seedbadge)
	edit := inputs.NewButton(colorRampSwatch.ID()+"-edit", "")
	catalog.ApplyVariant(edit, "Button", "Icon")
	edit.SetVisible(false)
	edit.SetIconName("edit")
	edit.SetTooltip("Edit")
	colorRampSwatch.AddChild(edit)
}
