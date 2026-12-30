// Edit this file visually:
//
//	GARNISH_OPEN=wikipage/guide_dialogs.glimmer.go go run ./cmd/garnish
package wikipage

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/selection"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (guideDialogs *GuideDialogs) Build() {
	wiki_guide_add_dialog := dialogs.NewDialog("wiki-guide-add-dialog")
	wiki_guide_add_dialog.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	wiki_guide_add_dialog.Title = "Add pages"
	wiki_guide_add_dialog.MaxWidthVariant = dialogs.DialogMaxWidthSM
	wiki_guide_add_where := inputs.NewLabel("wiki-guide-add-where", "")
	wiki_guide_add_where.Wrap = true
	wiki_guide_add_dialog.AddChild(wiki_guide_add_where)
	wiki_guide_add_query := inputs.NewTextInput("wiki-guide-add-query")
	wiki_guide_add_query.SetLabel("Title or address")
	wiki_guide_add_query.SetStretch(1, 0)
	wiki_guide_add_dialog.AddChild(wiki_guide_add_query)
	wiki_guide_add_list := inputs.NewTree("wiki-guide-add-list")
	wiki_guide_add_list.SuppressHierarchy = true
	wiki_guide_add_list.SuppressHeader = true
	wiki_guide_add_list.CellTruncate = inputs.TruncateEllipsis
	wiki_guide_add_list.HideRoot = true
	wiki_guide_add_list.OverflowY = inputs.OverflowAuto
	wiki_guide_add_list.ClickTogglesRow = true
	wiki_guide_add_list.Selection = selection.Multi
	wiki_guide_add_list.SelectionStyle = selection.Checkbox
	wiki_guide_add_list.MinimalChrome = true
	wiki_guide_add_list.SetStretch(1, 0)
	wiki_guide_add_list.SetFixedSize(0, theme.Active().Tokens.Space(80))
	wiki_guide_add_dialog.AddChild(wiki_guide_add_list)
	wiki_guide_add_actions := inputs.NewContainer("wiki-guide-add-actions")
	catalog.ApplyVariant(wiki_guide_add_actions, "Container", "Plain")
	wiki_guide_add_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	wiki_guide_add_actions.SetLayoutCrossAlign(core.AlignCenter)
	wiki_guide_add_actions.SetStyle(&render.Style{Padding: render.Box{Top: theme.Active().Tokens.Space(theme.InsetUnitSm), Bottom: theme.Active().Tokens.Space(theme.InsetUnitMd)}})
	wiki_guide_add_count := inputs.NewLabel("wiki-guide-add-count", "")
	wiki_guide_add_count.Typography = theme.UITextStyleCaption
	wiki_guide_add_actions.AddChild(wiki_guide_add_count)
	wiki_guide_add_spacer := inputs.NewSpacer("wiki-guide-add-spacer")
	wiki_guide_add_actions.AddChild(wiki_guide_add_spacer)
	wiki_guide_add_cancel := inputs.NewButton("wiki-guide-add-cancel", "Cancel")
	catalog.ApplyVariant(wiki_guide_add_cancel, "Button", "Text")
	wiki_guide_add_actions.AddChild(wiki_guide_add_cancel)
	wiki_guide_add_ok := inputs.NewButton("wiki-guide-add-ok", "Add")
	catalog.ApplyVariant(wiki_guide_add_ok, "Button", "Filled")
	wiki_guide_add_actions.AddChild(wiki_guide_add_ok)
	wiki_guide_add_dialog.AddChild(wiki_guide_add_actions)
	guideDialogs.AddChild(wiki_guide_add_dialog)

	// Wires
	wiki_guide_add_query.SubscribeChanged(func(v string) { guideDialogs.findForGuide(v) })
	wiki_guide_add_list.SubscribeSelectionChanged(func(_ *inputs.TreeNode) { guideDialogs.pickedForGuide() })
	wiki_guide_add_cancel.SubscribeClicked(func() { guideDialogs.closeAdd() })
	wiki_guide_add_ok.SubscribeClicked(func() { guideDialogs.addToGuide() })
}
