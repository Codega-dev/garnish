package cards

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (accessRequestCard *AccessRequestCard) Build() {
	accessRequestCard.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	accessRequestCard.SetStretch(1, 1)
	cardTitle := inputs.NewLabel("cardTitle", "Access request")
	cardTitle.Typography = theme.UITextStyleTitle
	accessRequestCard.AddChild(cardTitle)
	cardWho := inputs.NewLabel("cardWho", "")
	cardWho.SetVisible(false)
	accessRequestCard.AddChild(cardWho)
	cardGroup := inputs.NewLabel("cardGroup", "")
	cardGroup.SetVisible(false)
	accessRequestCard.AddChild(cardGroup)
	cardWhat := inputs.NewLabel("cardWhat", "")
	cardWhat.SetVisible(false)
	cardWhat.Wrap = true
	accessRequestCard.AddChild(cardWhat)
	cardWarn := inputs.NewNotificationList("cardWarn")
	catalog.ApplyVariant(cardWarn, "NotificationList", "Stack")
	cardWarn.SetVisible(false)
	cardWarn.MaxVisible = 1
	cardWarn.Open = false
	accessRequestCard.AddChild(cardWarn)
	cardGrantsTree := inputs.NewTree("cardGrantsTree")
	cardGrantsTree.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Resource"}, inputs.TreeColumn{Title: "Action"}})
	cardGrantsTree.SetVisible(false)
	cardGrantsTree.SuppressHierarchy = true
	cardGrantsTree.HideRoot = true
	cardGrantsTree.OverflowY = inputs.OverflowAuto
	cardGrantsTree.StickyHeader = true
	cardGrantsTree.SetStretch(1, 0)
	cardGrantsTree.SetMaxSize(0, theme.Active().Tokens.Space(80))
	accessRequestCard.AddChild(cardGrantsTree)
	cardCurrent := inputs.NewLabel("cardCurrent", "")
	cardCurrent.SetVisible(false)
	cardCurrent.Typography = theme.UITextStyleCaption
	accessRequestCard.AddChild(cardCurrent)
	cardRolePicker := inputs.NewComboBox("cardRolePicker", []string{})
	cardRolePicker.SetVisible(false)
	cardRolePicker.SetLabel("Role")
	cardRolePicker.SetPlaceholder("Choose a role")
	accessRequestCard.AddChild(cardRolePicker)
	cardBlast := inputs.NewLabel("cardBlast", "")
	cardBlast.SetVisible(false)
	cardBlast.Typography = theme.UITextStyleCaption
	accessRequestCard.AddChild(cardBlast)
	cardModes := inputs.NewContainer("cardModes")
	catalog.ApplyVariant(cardModes, "Container", "Plain")
	cardModes.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	cardModes.SetVisible(false)
	btnApproveMembership := inputs.NewButton("btnApproveMembership", "Approve")
	catalog.ApplyVariant(btnApproveMembership, "Button", "Filled")
	btnApproveMembership.SetVisible(false)
	cardModes.AddChild(btnApproveMembership)
	btnExtend := inputs.NewButton("btnExtend", "Add to role")
	catalog.ApplyVariant(btnExtend, "Button", "Filled")
	btnExtend.SetVisible(false)
	cardModes.AddChild(btnExtend)
	btnNewRole := inputs.NewButton("btnNewRole", "Create exception role")
	catalog.ApplyVariant(btnNewRole, "Button", "Text")
	btnNewRole.SetVisible(false)
	cardModes.AddChild(btnNewRole)
	btnDeny := inputs.NewButton("btnDeny", "Deny")
	catalog.ApplyVariant(btnDeny, "Button", "Outlined")
	btnDeny.SetVisible(false)
	cardModes.AddChild(btnDeny)
	accessRequestCard.AddChild(cardModes)
	cardReason := inputs.NewTextInput("cardReason")
	cardReason.SetVisible(false)
	cardReason.SetLabel("Deny reason")
	accessRequestCard.AddChild(cardReason)
	btnDenyConfirm := inputs.NewButton("btnDenyConfirm", "Confirm deny")
	catalog.ApplyVariant(btnDenyConfirm, "Button", "Filled")
	btnDenyConfirm.SetVisible(false)
	accessRequestCard.AddChild(btnDenyConfirm)
	cardComments := inputs.NewTree("cardComments")
	cardComments.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Author"}, inputs.TreeColumn{Title: "Comment"}})
	cardComments.SetVisible(false)
	cardComments.SuppressHierarchy = true
	cardComments.HideRoot = true
	cardComments.SetStretch(1, 0)
	accessRequestCard.AddChild(cardComments)
	cardError := inputs.NewNotice("cardError", "")
	cardError.SetVisible(false)
	cardError.SetSeverity(inputs.NoticeError)
	accessRequestCard.AddChild(cardError)
	cardStatus := inputs.NewLabel("cardStatus", "")
	cardStatus.SetVisible(false)
	cardStatus.Typography = theme.UITextStyleCaption
	accessRequestCard.AddChild(cardStatus)

	// Wires
	btnApproveMembership.SubscribeClicked(func() { accessRequestCard.approveDirect() })
	btnExtend.SubscribeClicked(func() { accessRequestCard.approveExtend() })
	btnNewRole.SubscribeClicked(func() { accessRequestCard.approveNewRole() })
	btnDeny.SubscribeClicked(func() { accessRequestCard.beginDeny() })
	btnDenyConfirm.SubscribeClicked(func() { accessRequestCard.confirmDeny() })
	cardRolePicker.SubscribeChanged(func(v inputs.ComboChangeEvent) { accessRequestCard.onRolePicked(v) })
}
