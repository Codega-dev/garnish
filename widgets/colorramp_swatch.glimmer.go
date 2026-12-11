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
// binds the stop's usage note.
func (colorRampSwatch *ColorRampSwatch) Build() {
	colorRampSwatch.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	colorRampSwatch.SetLayoutCrossAlign(core.AlignCenter)
	colorRampSwatch.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(1), Right: theme.Active().Tokens.Space(1)}})
	swatch_label := inputs.NewLabel(colorRampSwatch.ID()+"-label", "")
	swatch_label.Typography = theme.UITextStyleButton
	swatch_label.Inert = true
	swatch_label.SetStretch(1, 0)
	colorRampSwatch.AddChild(swatch_label)
	swatch_badge := inputs.NewLabel(colorRampSwatch.ID()+"-seedbadge", "Base")
	swatch_badge.Typography = theme.UITextStyleButton
	swatch_badge.Inert = true
	swatch_badge.Align = inputs.TextAlignRight
	swatch_badge.SetVisible(false)
	colorRampSwatch.AddChild(swatch_badge)
	swatch_edit := inputs.NewButton(colorRampSwatch.ID()+"-edit", "")
	catalog.ApplyVariant(swatch_edit, "Button", "Icon")
	swatch_edit.SetIconName("edit")
	swatch_edit.SetTooltip("Edit")
	swatch_edit.SetVisible(false)
	colorRampSwatch.AddChild(swatch_edit)
	swatch_tip := inputs.NewToolTip(colorRampSwatch.ID()+"-tip", "")
	colorRampSwatch.AddChild(swatch_tip)
}
