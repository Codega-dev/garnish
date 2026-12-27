package pages

import (
	"context"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/authstate"
	"example.com/garnish/app/databinding"
	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	"example.com/garnish/app/savedfilters"
	"example.com/garnish/app/server/gqlsource"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/charts"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (plugins *Plugins) Build() {
	plugins.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	plugins.SetStretch(1, 1)
	Alert3 := inputs.NewNotificationList("Alert3")
	catalog.ApplyVariant(Alert3, "NotificationList", "Stack")
	Alert3.SetVisible(false)
	Alert3.MaxVisible = 1
	Alert3.Open = false
	plugins.AddChild(Alert3)
	pluginsBody := inputs.NewContainer("pluginsBody")
	pluginsBody.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	pluginsBody.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(theme.ScreenMarginUnits), Top: theme.Active().Tokens.Space(theme.ScreenMarginUnits), Right: theme.Active().Tokens.Space(theme.ScreenMarginUnits), Bottom: theme.Active().Tokens.Space(theme.ScreenMarginUnits)}})
	pluginsBody.SetStretch(1, 1)
	pluginsHead := inputs.NewContainer("pluginsHead")
	catalog.ApplyVariant(pluginsHead, "Container", "Plain")
	pluginsHead.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	pluginsHead.SetLayoutCrossAlign(core.AlignCenter)
	pluginsHeadLead := inputs.NewSpacer("pluginsHeadLead")
	pluginsHead.AddChild(pluginsHeadLead)
	accessRequestsBtn := inputs.NewButton("accessRequestsBtn", "Access requests")
	catalog.ApplyVariant(accessRequestsBtn, "Button", "Text")
	pluginsHead.AddChild(accessRequestsBtn)
	pluginsBody.AddChild(pluginsHead)
	PluginSplit := inputs.NewContainer("PluginSplit")
	catalog.ApplyVariant(PluginSplit, "Container", "Plain")
	PluginSplit.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.ScreenMarginUnits)))
	PluginSplit.SetStretch(1, 1)
	Tree1 := inputs.NewTree("Tree1")
	Tree1.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Connected", ValueIcons: []inputs.ValueIcon{inputs.ValueIcon{Value: "true", Icon: "fiber_manual_record_fill", Color: theme.ColorValue{Token: "Success"}}, inputs.ValueIcon{Value: "false", Icon: "fiber_manual_record", Color: theme.ColorValue{Token: "Outline"}}}}, inputs.TreeColumn{Title: "Name"}, inputs.TreeColumn{Title: "Version"}, inputs.TreeColumn{Title: "Approved", ValueIcons: []inputs.ValueIcon{inputs.ValueIcon{Value: "approved", Icon: "check_circle", Color: theme.ColorValue{Token: "Success"}}, inputs.ValueIcon{Value: "pending", Icon: "schedule", Color: theme.ColorValue{Token: "Warning"}}, inputs.ValueIcon{Value: "rejected", Icon: "close", Color: theme.ColorValue{Token: "Error"}}}}})
	Tree1.SuppressHeader = true
	Tree1.StickyHeader = true
	Tree1.ShowFilter = true
	Tree1.SetFixedSize(300, 0)
	Tree1.SetStretch(0, 1)
	PluginSplit.AddChild(Tree1)
	PluginDetail := inputs.NewContainer("PluginDetail")
	PluginDetail.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitLoose)))
	PluginDetail.SetStretch(1, 1)
	PluginDetail.SetMinSize(380, 0)
	pluginDetailHead := inputs.NewContainer("pluginDetailHead")
	catalog.ApplyVariant(pluginDetailHead, "Container", "Plain")
	pluginDetailHead.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	pluginDetailHead.SetLayoutCrossAlign(core.AlignCenter)
	ButtonGroup1 := inputs.NewButtonGroup("ButtonGroup1", 0)
	catalog.ApplyVariant(ButtonGroup1, "ButtonGroup", "Outlined")
	ButtonGroup1.AddButton("ButtonGroup1_btn_0", "Start")
	ButtonGroup1.AddButton("ButtonGroup1_btn_1", "Stop")
	ButtonGroup1.AddButton("ButtonGroup1_btn_2", "Restart")
	ButtonGroup1.Gap = 4
	ButtonGroup1.CollapseToMenu = true
	ButtonGroup1.SetStretch(1, 0)
	pluginDetailHead.AddChild(ButtonGroup1)
	Spacer5 := inputs.NewSpacer("Spacer5")
	pluginDetailHead.AddChild(Spacer5)
	Checkbox1 := inputs.NewCheckbox("Checkbox1", []string{})
	catalog.ApplyVariant(Checkbox1, "Checkbox", "Checkbox")
	pluginDetailHead.AddChild(Checkbox1)
	pluginApprovedLabel := inputs.NewLabel("pluginApprovedLabel", "")
	pluginApprovedLabel.Typography = theme.UITextStyleCaption
	pluginDetailHead.AddChild(pluginApprovedLabel)
	pluginApprove := inputs.NewButton("pluginApprove", "Approve")
	catalog.ApplyVariant(pluginApprove, "Button", "Filled")
	pluginApprove.SetVisible(false)
	pluginDetailHead.AddChild(pluginApprove)
	pluginReject := inputs.NewButton("pluginReject", "Reject")
	catalog.ApplyVariant(pluginReject, "Button", "Outlined")
	pluginReject.SetVisible(false)
	pluginDetailHead.AddChild(pluginReject)
	pluginUnregister := inputs.NewButton("pluginUnregister", "Unregister")
	catalog.ApplyVariant(pluginUnregister, "Button", "Text")
	pluginUnregister.SetVisible(false)
	pluginDetailHead.AddChild(pluginUnregister)
	pluginReviewSchema := inputs.NewButton("pluginReviewSchema", "Review schema…")
	catalog.ApplyVariant(pluginReviewSchema, "Button", "Text")
	pluginReviewSchema.SetVisible(false)
	pluginDetailHead.AddChild(pluginReviewSchema)
	PluginDetail.AddChild(pluginDetailHead)
	pluginTabs := inputs.NewTabView("pluginTabs")
	pluginTabs.SetStretch(0, 1)
	pluginTabAbout := inputs.NewContainer("pluginTabAbout")
	pluginTabAbout.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	pluginAboutMsg := inputs.NewLabel("pluginAboutMsg", "")
	pluginAboutMsg.Typography = theme.UITextStyleTitle
	pluginTabAbout.AddChild(pluginAboutMsg)
	Editor1 := editors.NewEditor("Editor1", nil)
	catalog.ApplyVariant(Editor1, "Editor", "Glimmer Doc")
	Editor1.SetSource("This is a full **fledge** widget *document with*\n\n- bullet poitns\n\n1. nubmers\n\n- [ ] checkboxes?\n\n| Column 1 | Column 2 |\n| --- | --- |\n| 1 | 2 |")
	pluginTabAbout.AddChild(Editor1)
	pluginAboutView := cards.NewGlimmerView("pluginAboutView")
	pluginTabAbout.AddChild(pluginAboutView)
	pluginTabs.AddTab("About", pluginTabAbout)
	pluginTabHealth := inputs.NewContainer("pluginTabHealth")
	pluginTabHealth.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	pluginTabHealth.SetStretch(0, 1)
	pluginCpuChart := charts.NewChart("pluginCpuChart")
	catalog.ApplyVariant(pluginCpuChart, "Chart", "TimeSeries")
	pluginCpuChart.SetStretch(0, 1)
	pluginTabHealth.AddChild(pluginCpuChart)
	pluginRssChart := charts.NewChart("pluginRssChart")
	catalog.ApplyVariant(pluginRssChart, "Chart", "TimeSeries")
	pluginRssChart.SetStretch(0, 1)
	pluginTabHealth.AddChild(pluginRssChart)
	pluginCompareTitle := inputs.NewLabel("pluginCompareTitle", "Against the fleet — resident set, every running plugin, now")
	pluginCompareTitle.Typography = theme.UITextStyleCaption
	pluginTabHealth.AddChild(pluginCompareTitle)
	pluginCompare0 := inputs.NewContainer("pluginCompare0")
	pluginCompare0.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	pluginCompare0.SetLayoutCrossAlign(core.AlignCenter)
	pluginCompare0.SetVisible(false)
	pluginCompare0_name := inputs.NewLabel("pluginCompare0-name", "")
	pluginCompare0.AddChild(pluginCompare0_name)
	pluginCompare0_bar := inputs.NewProgressBar("pluginCompare0-bar")
	pluginCompare0_bar.SetStretch(1, 1)
	pluginCompare0.AddChild(pluginCompare0_bar)
	pluginCompare0_value := inputs.NewLabel("pluginCompare0-value", "")
	pluginCompare0_value.Typography = theme.UITextStyleCaption
	pluginCompare0.AddChild(pluginCompare0_value)
	pluginTabHealth.AddChild(pluginCompare0)
	pluginCompare1 := inputs.NewContainer("pluginCompare1")
	pluginCompare1.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	pluginCompare1.SetLayoutCrossAlign(core.AlignCenter)
	pluginCompare1.SetVisible(false)
	pluginCompare1_name := inputs.NewLabel("pluginCompare1-name", "")
	pluginCompare1.AddChild(pluginCompare1_name)
	pluginCompare1_bar := inputs.NewProgressBar("pluginCompare1-bar")
	pluginCompare1_bar.SetStretch(1, 1)
	pluginCompare1.AddChild(pluginCompare1_bar)
	pluginCompare1_value := inputs.NewLabel("pluginCompare1-value", "")
	pluginCompare1_value.Typography = theme.UITextStyleCaption
	pluginCompare1.AddChild(pluginCompare1_value)
	pluginTabHealth.AddChild(pluginCompare1)
	pluginCompare2 := inputs.NewContainer("pluginCompare2")
	pluginCompare2.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	pluginCompare2.SetLayoutCrossAlign(core.AlignCenter)
	pluginCompare2.SetVisible(false)
	pluginCompare2_name := inputs.NewLabel("pluginCompare2-name", "")
	pluginCompare2.AddChild(pluginCompare2_name)
	pluginCompare2_bar := inputs.NewProgressBar("pluginCompare2-bar")
	pluginCompare2_bar.SetStretch(1, 1)
	pluginCompare2.AddChild(pluginCompare2_bar)
	pluginCompare2_value := inputs.NewLabel("pluginCompare2-value", "")
	pluginCompare2_value.Typography = theme.UITextStyleCaption
	pluginCompare2.AddChild(pluginCompare2_value)
	pluginTabHealth.AddChild(pluginCompare2)
	pluginCompare3 := inputs.NewContainer("pluginCompare3")
	pluginCompare3.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	pluginCompare3.SetLayoutCrossAlign(core.AlignCenter)
	pluginCompare3.SetVisible(false)
	pluginCompare3_name := inputs.NewLabel("pluginCompare3-name", "")
	pluginCompare3.AddChild(pluginCompare3_name)
	pluginCompare3_bar := inputs.NewProgressBar("pluginCompare3-bar")
	pluginCompare3_bar.SetStretch(1, 1)
	pluginCompare3.AddChild(pluginCompare3_bar)
	pluginCompare3_value := inputs.NewLabel("pluginCompare3-value", "")
	pluginCompare3_value.Typography = theme.UITextStyleCaption
	pluginCompare3.AddChild(pluginCompare3_value)
	pluginTabHealth.AddChild(pluginCompare3)
	pluginCompare4 := inputs.NewContainer("pluginCompare4")
	pluginCompare4.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	pluginCompare4.SetLayoutCrossAlign(core.AlignCenter)
	pluginCompare4.SetVisible(false)
	pluginCompare4_name := inputs.NewLabel("pluginCompare4-name", "")
	pluginCompare4.AddChild(pluginCompare4_name)
	pluginCompare4_bar := inputs.NewProgressBar("pluginCompare4-bar")
	pluginCompare4_bar.SetStretch(1, 1)
	pluginCompare4.AddChild(pluginCompare4_bar)
	pluginCompare4_value := inputs.NewLabel("pluginCompare4-value", "")
	pluginCompare4_value.Typography = theme.UITextStyleCaption
	pluginCompare4.AddChild(pluginCompare4_value)
	pluginTabHealth.AddChild(pluginCompare4)
	pluginTabs.AddTab("Health", pluginTabHealth)
	pluginTabConfigure := inputs.NewContainer("pluginTabConfigure")
	pluginTabConfigure.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	pluginConfigFormHost := inputs.NewContainer("pluginConfigFormHost")
	pluginConfigFormHost.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	pluginConfigForm := cards.NewPluginConfig("pluginConfigForm")
	pluginConfigFormHost.AddChild(pluginConfigForm)
	pluginTabConfigure.AddChild(pluginConfigFormHost)
	pluginTabs.AddTab("Configure", pluginTabConfigure)
	pluginTabActivity := inputs.NewContainer("pluginTabActivity")
	pluginTabActivity.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	pluginActivityMsg := inputs.NewLabel("pluginActivityMsg", "No plugin selected.")
	pluginActivityMsg.Typography = theme.UITextStyleCaption
	pluginTabActivity.AddChild(pluginActivityMsg)
	pluginTabs.AddTab("Activity", pluginTabActivity)
	pluginTabAccess := inputs.NewContainer("pluginTabAccess")
	pluginTabAccess.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	accessStatus := inputs.NewLabel("accessStatus", "")
	accessStatus.Typography = theme.UITextStyleTitle
	pluginTabAccess.AddChild(accessStatus)
	accessManifest := inputs.NewLabel("accessManifest", "")
	accessManifest.Wrap = true
	pluginTabAccess.AddChild(accessManifest)
	accessTemplates := inputs.NewLabel("accessTemplates", "")
	accessTemplates.Wrap = true
	pluginTabAccess.AddChild(accessTemplates)
	accessSync := inputs.NewLabel("accessSync", "")
	accessSync.Typography = theme.UITextStyleCaption
	accessSync.Wrap = true
	pluginTabAccess.AddChild(accessSync)
	accessActions := inputs.NewContainer("accessActions")
	accessActions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	permissionsBtn := inputs.NewButton("permissionsBtn", "Permissions")
	catalog.ApplyVariant(permissionsBtn, "Button", "Outlined")
	permissionsBtn.SetVisible(false)
	accessActions.AddChild(permissionsBtn)
	enableGroupBtn := inputs.NewButton("enableGroupBtn", "Enable for group…")
	catalog.ApplyVariant(enableGroupBtn, "Button", "Outlined")
	accessActions.AddChild(enableGroupBtn)
	pluginTabAccess.AddChild(accessActions)
	pluginTabs.AddTab("Access", pluginTabAccess)
	PluginDetail.AddChild(pluginTabs)
	PluginSplit.AddChild(PluginDetail)
	pluginsBody.AddChild(PluginSplit)
	plugins.AddChild(pluginsBody)
	access_requests_dialog := dialogs.NewDialog("access-requests-dialog")
	access_requests_dialog.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	access_requests_dialog.MaxWidthVariant = dialogs.DialogMaxWidthMD
	access_requests_dialog.FullWidth = true
	access_requests := NewAccessRequests()
	access_requests_dialog.AddChild(access_requests)
	access_requests_dialog_actions := inputs.NewContainer("access-requests-dialog-actions")
	catalog.ApplyVariant(access_requests_dialog_actions, "Container", "Plain")
	access_requests_dialog_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	access_requests_dialog_actions_lead := inputs.NewSpacer("access-requests-dialog-actions-lead")
	access_requests_dialog_actions.AddChild(access_requests_dialog_actions_lead)
	access_requests_dialog_close := inputs.NewButton("access-requests-dialog-close", "Close")
	catalog.ApplyVariant(access_requests_dialog_close, "Button", "Text")
	access_requests_dialog_actions.AddChild(access_requests_dialog_close)
	access_requests_dialog.AddChild(access_requests_dialog_actions)
	access_requests_dialog_bottom := inputs.NewSpacer("access-requests-dialog-bottom")
	access_requests_dialog_bottom.SetFixedSize(0, theme.Active().Tokens.Space(2))
	access_requests_dialog.AddChild(access_requests_dialog_bottom)
	plugins.AddChild(access_requests_dialog)
	plugin_permissions_dialog := dialogs.NewDialog("plugin-permissions-dialog")
	plugin_permissions_dialog.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	plugin_permissions_dialog.Title = "Permissions"
	plugin_permissions_dialog.MaxWidthVariant = dialogs.DialogMaxWidthMD
	plugin_permissions_dialog.FullWidth = true
	plugin_permissions_card := cards.NewPluginPermissionsCard()
	plugin_permissions_dialog.AddChild(plugin_permissions_card)
	plugin_permissions_dialog_bottom := inputs.NewSpacer("plugin-permissions-dialog-bottom")
	plugin_permissions_dialog_bottom.SetFixedSize(0, theme.Active().Tokens.Space(2))
	plugin_permissions_dialog.AddChild(plugin_permissions_dialog_bottom)
	plugins.AddChild(plugin_permissions_dialog)
	plugin_stop_confirm := dialogs.NewDialog("plugin-stop-confirm")
	plugin_stop_confirm.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	plugin_stop_confirm.Title = "Stop plugin?"
	plugin_stop_confirm.MaxWidthVariant = dialogs.DialogMaxWidthSM
	plugin_stop_status := inputs.NewLabel("plugin-stop-status", "")
	plugin_stop_status.Wrap = true
	plugin_stop_confirm.AddChild(plugin_stop_status)
	plugin_stop_actions := inputs.NewContainer("plugin-stop-actions")
	plugin_stop_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	plugin_stop_actions.SetLayoutCrossAlign(core.AlignEnd)
	plugin_stop_spacer := inputs.NewSpacer("plugin-stop-spacer")
	plugin_stop_actions.AddChild(plugin_stop_spacer)
	plugin_stop_cancel := inputs.NewButton("plugin-stop-cancel", "Cancel")
	catalog.ApplyVariant(plugin_stop_cancel, "Button", "Text")
	plugin_stop_actions.AddChild(plugin_stop_cancel)
	plugin_stop_confirm_btn := inputs.NewButton("plugin-stop-confirm-btn", "Stop")
	catalog.ApplyVariant(plugin_stop_confirm_btn, "Button", "Filled")
	plugin_stop_actions.AddChild(plugin_stop_confirm_btn)
	plugin_stop_confirm.AddChild(plugin_stop_actions)
	plugins.AddChild(plugin_stop_confirm)
	plugin_approve_confirm := dialogs.NewDialog("plugin-approve-confirm")
	plugin_approve_confirm.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	plugin_approve_confirm.Title = "Approve plugin?"
	plugin_approve_confirm.MaxWidthVariant = dialogs.DialogMaxWidthSM
	plugin_approve_status := inputs.NewLabel("plugin-approve-status", "")
	plugin_approve_status.Wrap = true
	plugin_approve_confirm.AddChild(plugin_approve_status)
	plugin_approve_actions := inputs.NewContainer("plugin-approve-actions")
	plugin_approve_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	plugin_approve_actions.SetLayoutCrossAlign(core.AlignEnd)
	plugin_approve_spacer := inputs.NewSpacer("plugin-approve-spacer")
	plugin_approve_actions.AddChild(plugin_approve_spacer)
	plugin_approve_cancel := inputs.NewButton("plugin-approve-cancel", "Cancel")
	catalog.ApplyVariant(plugin_approve_cancel, "Button", "Text")
	plugin_approve_actions.AddChild(plugin_approve_cancel)
	plugin_approve_confirm_btn := inputs.NewButton("plugin-approve-confirm-btn", "Approve")
	catalog.ApplyVariant(plugin_approve_confirm_btn, "Button", "Filled")
	plugin_approve_actions.AddChild(plugin_approve_confirm_btn)
	plugin_approve_confirm.AddChild(plugin_approve_actions)
	plugins.AddChild(plugin_approve_confirm)
	plugin_reject_confirm := dialogs.NewDialog("plugin-reject-confirm")
	plugin_reject_confirm.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	plugin_reject_confirm.Title = "Reject plugin?"
	plugin_reject_confirm.MaxWidthVariant = dialogs.DialogMaxWidthSM
	plugin_reject_status := inputs.NewLabel("plugin-reject-status", "")
	plugin_reject_status.Wrap = true
	plugin_reject_confirm.AddChild(plugin_reject_status)
	plugin_reject_actions := inputs.NewContainer("plugin-reject-actions")
	plugin_reject_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	plugin_reject_actions.SetLayoutCrossAlign(core.AlignEnd)
	plugin_reject_spacer := inputs.NewSpacer("plugin-reject-spacer")
	plugin_reject_actions.AddChild(plugin_reject_spacer)
	plugin_reject_cancel := inputs.NewButton("plugin-reject-cancel", "Cancel")
	catalog.ApplyVariant(plugin_reject_cancel, "Button", "Text")
	plugin_reject_actions.AddChild(plugin_reject_cancel)
	plugin_reject_confirm_btn := inputs.NewButton("plugin-reject-confirm-btn", "Reject")
	catalog.ApplyVariant(plugin_reject_confirm_btn, "Button", "Filled")
	plugin_reject_actions.AddChild(plugin_reject_confirm_btn)
	plugin_reject_confirm.AddChild(plugin_reject_actions)
	plugins.AddChild(plugin_reject_confirm)
	plugin_unregister_confirm := dialogs.NewDialog("plugin-unregister-confirm")
	plugin_unregister_confirm.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	plugin_unregister_confirm.Title = "Unregister plugin?"
	plugin_unregister_confirm.MaxWidthVariant = dialogs.DialogMaxWidthSM
	plugin_unregister_status := inputs.NewLabel("plugin-unregister-status", "")
	plugin_unregister_status.Wrap = true
	plugin_unregister_confirm.AddChild(plugin_unregister_status)
	plugin_unregister_actions := inputs.NewContainer("plugin-unregister-actions")
	plugin_unregister_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	plugin_unregister_actions.SetLayoutCrossAlign(core.AlignEnd)
	plugin_unregister_spacer := inputs.NewSpacer("plugin-unregister-spacer")
	plugin_unregister_actions.AddChild(plugin_unregister_spacer)
	plugin_unregister_cancel := inputs.NewButton("plugin-unregister-cancel", "Cancel")
	catalog.ApplyVariant(plugin_unregister_cancel, "Button", "Text")
	plugin_unregister_actions.AddChild(plugin_unregister_cancel)
	plugin_unregister_confirm_btn := inputs.NewButton("plugin-unregister-confirm-btn", "Unregister")
	catalog.ApplyVariant(plugin_unregister_confirm_btn, "Button", "Filled")
	plugin_unregister_actions.AddChild(plugin_unregister_confirm_btn)
	plugin_unregister_confirm.AddChild(plugin_unregister_actions)
	plugins.AddChild(plugin_unregister_confirm)
	plugin_restart_confirm := dialogs.NewDialog("plugin-restart-confirm")
	plugin_restart_confirm.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	plugin_restart_confirm.Title = "Restart plugin?"
	plugin_restart_confirm.MaxWidthVariant = dialogs.DialogMaxWidthSM
	plugin_restart_status := inputs.NewLabel("plugin-restart-status", "")
	plugin_restart_status.Wrap = true
	plugin_restart_confirm.AddChild(plugin_restart_status)
	plugin_restart_actions := inputs.NewContainer("plugin-restart-actions")
	plugin_restart_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	plugin_restart_actions.SetLayoutCrossAlign(core.AlignEnd)
	plugin_restart_spacer := inputs.NewSpacer("plugin-restart-spacer")
	plugin_restart_actions.AddChild(plugin_restart_spacer)
	plugin_restart_cancel := inputs.NewButton("plugin-restart-cancel", "Cancel")
	catalog.ApplyVariant(plugin_restart_cancel, "Button", "Text")
	plugin_restart_actions.AddChild(plugin_restart_cancel)
	plugin_restart_confirm_btn := inputs.NewButton("plugin-restart-confirm-btn", "Restart")
	catalog.ApplyVariant(plugin_restart_confirm_btn, "Button", "Filled")
	plugin_restart_actions.AddChild(plugin_restart_confirm_btn)
	plugin_restart_confirm.AddChild(plugin_restart_actions)
	plugins.AddChild(plugin_restart_confirm)
	plugin_start_confirm := dialogs.NewDialog("plugin-start-confirm")
	plugin_start_confirm.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	plugin_start_confirm.Title = "Start plugin?"
	plugin_start_confirm.MaxWidthVariant = dialogs.DialogMaxWidthSM
	plugin_start_status := inputs.NewLabel("plugin-start-status", "")
	plugin_start_status.Wrap = true
	plugin_start_confirm.AddChild(plugin_start_status)
	plugin_start_actions := inputs.NewContainer("plugin-start-actions")
	plugin_start_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	plugin_start_actions.SetLayoutCrossAlign(core.AlignEnd)
	plugin_start_spacer := inputs.NewSpacer("plugin-start-spacer")
	plugin_start_actions.AddChild(plugin_start_spacer)
	plugin_start_cancel := inputs.NewButton("plugin-start-cancel", "Cancel")
	catalog.ApplyVariant(plugin_start_cancel, "Button", "Text")
	plugin_start_actions.AddChild(plugin_start_cancel)
	plugin_start_confirm_btn := inputs.NewButton("plugin-start-confirm-btn", "Start")
	catalog.ApplyVariant(plugin_start_confirm_btn, "Button", "Filled")
	plugin_start_actions.AddChild(plugin_start_confirm_btn)
	plugin_start_confirm.AddChild(plugin_start_actions)
	plugins.AddChild(plugin_start_confirm)
	plugin_schema_review := dialogs.NewDialog("plugin-schema-review")
	plugin_schema_review.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	plugin_schema_review.Title = "Review schema"
	plugin_schema_review.MaxWidthVariant = dialogs.DialogMaxWidthSM
	plugin_schema_review_steps := inputs.NewLabel("plugin-schema-review-steps", "")
	plugin_schema_review_steps.Wrap = true
	plugin_schema_review_steps.SetSelectable(true)
	plugin_schema_review_steps.SetMinSize(360, 0)
	plugin_schema_review.AddChild(plugin_schema_review_steps)
	plugin_schema_review_actions := inputs.NewContainer("plugin-schema-review-actions")
	plugin_schema_review_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	plugin_schema_review_actions.SetLayoutCrossAlign(core.AlignEnd)
	plugin_schema_review_spacer := inputs.NewSpacer("plugin-schema-review-spacer")
	plugin_schema_review_actions.AddChild(plugin_schema_review_spacer)
	plugin_schema_review_cancel := inputs.NewButton("plugin-schema-review-cancel", "Cancel")
	catalog.ApplyVariant(plugin_schema_review_cancel, "Button", "Text")
	plugin_schema_review_actions.AddChild(plugin_schema_review_cancel)
	plugin_schema_review_apply := inputs.NewButton("plugin-schema-review-apply", "Apply")
	catalog.ApplyVariant(plugin_schema_review_apply, "Button", "Filled")
	plugin_schema_review_actions.AddChild(plugin_schema_review_apply)
	plugin_schema_review.AddChild(plugin_schema_review_actions)
	plugins.AddChild(plugin_schema_review)

	// Wires
	Tree1.SubscribeRowClicked(func(v inputs.RowActivated) { databinding.SetRecordID(pluginTabAbout, string(v.Key)) })
	Tree1.SubscribeRowClicked(func(v inputs.RowActivated) { plugins.selectPlugin(string(v.Key)) })
	Tree1.SubscribeSelectionChanged(func(_ *inputs.TreeNode) { plugins.refreshAccessTab() })
	permissionsBtn.SubscribeClicked(func() { plugins.openPermissions() })
	enableGroupBtn.SubscribeClicked(func() { plugins.openEnableDialog() })
	accessRequestsBtn.SubscribeClicked(func() { plugins.openAccessRequests() })
	access_requests_dialog.SubscribeDismissed(func() { plugins.refreshAccess() })
	access_requests_dialog_close.SubscribeClicked(func() { access_requests_dialog.Close() })
	plugin_permissions_card.SubscribeDecided(func() { plugins.refreshAccess() })
	plugin_permissions_card.SubscribeClosed(func() { plugin_permissions_dialog.Close() })
	ButtonGroup1.SubscribeChanged(func(v int) { plugins.onHeaderAction(v) })
	Checkbox1.SubscribeChanged(func(_ []int) { plugins.toggleSelectedPluginEnabled() })
	ButtonGroup1.Button(0).SubscribeClicked(func() { plugins.confirmStart("Start the plugin?") })
	ButtonGroup1.Button(2).SubscribeClicked(func() { plugins.confirmRestart("Restart the Plugin?") })
	ButtonGroup1.Button(1).SubscribeClicked(func() { plugins.confirmStop("") })
	plugin_stop_cancel.SubscribeClicked(func() { plugins.cancelStopConfirm() })
	plugin_stop_confirm_btn.SubscribeClicked(func() { plugins.doStopConfirm() })
	plugin_approve_cancel.SubscribeClicked(func() { plugins.cancelApproveConfirm() })
	plugin_approve_confirm_btn.SubscribeClicked(func() { plugins.doApproveConfirm() })
	plugin_reject_cancel.SubscribeClicked(func() { plugins.cancelRejectConfirm() })
	plugin_reject_confirm_btn.SubscribeClicked(func() { plugins.doRejectConfirm() })
	plugin_unregister_cancel.SubscribeClicked(func() { plugins.cancelUnregisterConfirm() })
	plugin_unregister_confirm_btn.SubscribeClicked(func() { plugins.doUnregisterConfirm() })
	plugin_restart_cancel.SubscribeClicked(func() { plugins.cancelRestartConfirm() })
	plugin_restart_confirm_btn.SubscribeClicked(func() { plugins.doRestartConfirm() })
	plugin_start_cancel.SubscribeClicked(func() { plugins.cancelStartConfirm() })
	plugin_start_confirm_btn.SubscribeClicked(func() { plugins.doStartConfirm() })
	plugin_schema_review_cancel.SubscribeClicked(func() { plugins.cancelSchemaReview() })
	plugin_schema_review_apply.SubscribeClicked(func() { plugins.doSchemaReviewApply() })

	// Data
	plugins.bindRecords()
	plugins.bindData()
}

// PluginRosterConfigColumns are the optional columns a current server
// also selects: the plugin's announced schema plus its redacted values,
// and the lifecycle switch the detail Configure tab toggles. Older servers
// predate them (the whole query fails on unknown fields), so
// wireRosterSection
// introspects first and projects these only when the live schema carries
// all four — rows on old servers show no cached values and read enabled
// instead of blanking the page.
var PluginRosterConfigColumns = []models.ColumnBinding{
	{Field: "configSchema"},
	{Field: "config"},
	{Field: "configSecretsSet"},
	{Field: "enabled"},
}

// Data bindings — authored in the designer's Configure data wizard. Each Dataset binds a
// widget (its Target) to a query; the binding runtime reads these to wire it.
var PluginsTree1Dataset = models.Dataset{
	Name:    "tree1",
	Target:  "Tree1",
	Op:      ops.TableQuery{Field: "plugins"},
	Columns: []models.ColumnBinding{{Field: "connected"}, {Field: "name"}, {Field: "version"}, {Field: "approved"}},
}

var PluginsPluginCpuChartDataset = models.Dataset{
	Name:   "pluginCpuChart",
	Target: "pluginCpuChart",
	Op:     ops.TableQuery{Field: "pluginHealth"},
	Series: &models.SeriesSpec{Relative: "7d", Aggregates: []string{"avg", "stddev", "count"}, Fill: "NONE", QueryField: "pluginHealthSeries", Filter: "v2:{\"op\":\"and\",\"args\":[{\"op\":\"eq\",\"ref\":\"plugin\",\"val\":{\"column\":\"name\",\"field\":\"selectedRow\",\"onEmpty\":\"skip\",\"widget\":\"Tree1\"}},{\"op\":\"eq\",\"ref\":\"metric\",\"val\":\"cpu\"}]}"},
	ChartLayers: []models.ChartLayer{
		{Mark: "line", X: "time", Y: "avg", Spread: "stddev", Count: "count", Uncertainty: "sd", Nulls: "gap"},
	},
}

var PluginsPluginRssChartDataset = models.Dataset{
	Name:   "pluginRssChart",
	Target: "pluginRssChart",
	Op:     ops.TableQuery{Field: "pluginHealth"},
	Series: &models.SeriesSpec{Relative: "7d", Aggregates: []string{"avg", "stddev", "count"}, Fill: "NONE", QueryField: "pluginHealthSeries", Filter: "v2:{\"op\":\"and\",\"args\":[{\"op\":\"eq\",\"ref\":\"plugin\",\"val\":{\"column\":\"name\",\"field\":\"selectedRow\",\"onEmpty\":\"skip\",\"widget\":\"Tree1\"}},{\"op\":\"eq\",\"ref\":\"metric\",\"val\":\"rss\"}]}"},
	ChartLayers: []models.ChartLayer{
		{Mark: "line", X: "time", Y: "avg", Spread: "stddev", Count: "count", Uncertainty: "sd", Nulls: "gap"},
	},
}

var PluginsCheckbox1OptionsDataset = models.Dataset{
	Name:        "Checkbox1Options",
	Targets:     []string{"Checkbox1"},
	StaticItems: []string{"Enabled"},
}

// bindData wires this page's datasets to their widgets — generated from
// the Configure data wizard; re-generated on every save.
func (plugins *Plugins) bindData() {
	cfg := appsettings.Load()
	ctx, cancel := context.WithCancel(context.Background())
	plugins.AddUnmountCancel(cancel)

	Checkbox1, _ := core.FindByID(plugins, "Checkbox1").(*inputs.Checkbox)
	Tree1, _ := core.FindByID(plugins, "Tree1").(*inputs.Tree)
	pluginCpuChart, _ := core.FindByID(plugins, "pluginCpuChart").(*charts.Chart)
	pluginRssChart, _ := core.FindByID(plugins, "pluginRssChart").(*charts.Chart)

	// Tree1 ← PluginsTree1Dataset
	tree1Src := gqlsource.NewFromDataset(cfg.ServerURL, cfg.DataToken(), PluginsTree1Dataset, gqlsource.FieldsFromColumns(Tree1.Columns(), PluginsTree1Dataset.Fields()))
	tree1Src.SetAPIKeyFn(func() string { return appsettings.Load().DataToken() })
	tree1Src.SetAuthFailFn(authstate.Fail)
	Tree1.SetSource(tree1Src)
	if !Tree1.Designer.InDesigner {
		Tree1.SetSavedFilters(savedfilters.ForTree(cfg, "pages.Plugins/Tree1"))
	}
	tree1Binding := databinding.Bind(databinding.Config{Source: tree1Src, Filters: nil})
	Tree1.SubscribeReload(tree1Binding.Refresh)
	Tree1.SubscribeUpdate(tree1Binding.Poll)
	tree1ColumnOptions := gqlsource.NewColumnOptions(cfg.ServerURL, cfg.DataToken(), nil, map[int]gqlsource.ColumnOptionSpec{
		0: gqlsource.ColumnOptionSpec{Kind: gqlsource.OptionsDistinct, Table: "plugins", Field: "connected"},
		1: gqlsource.ColumnOptionSpec{Kind: gqlsource.OptionsDistinct, Table: "plugins", Field: "name"},
		2: gqlsource.ColumnOptionSpec{Kind: gqlsource.OptionsDistinct, Table: "plugins", Field: "version"},
		3: gqlsource.ColumnOptionSpec{Kind: gqlsource.OptionsDistinct, Table: "plugins", Field: "approved"},
	})
	Tree1.Designer.ColumnFilterOptionsFor = func(col int) []inputs.ComboOption {
		if tree1ColumnOptions.Overflow(col) {
			return nil
		}
		opts := tree1ColumnOptions.FilterOptions(col)
		out := make([]inputs.ComboOption, len(opts))
		for i, o := range opts {
			out[i] = inputs.ComboOption{Value: o.Value, Label: o.Label}
		}
		return out
	}
	go tree1ColumnOptions.PrefetchWhen(context.Background(), tree1Src.Activated())
	Tree1.OnAppear = func() { tree1Src.Activate() }
	go tree1Src.Watch(ctx)

	// pluginCpuChart ← PluginsPluginCpuChartDataset
	pluginCpuChartSrc := gqlsource.NewFrameSource(gqlsource.FrameConfig{
		SeriesConfig: gqlsource.SeriesConfig{
			Endpoint:   cfg.ServerURL,
			APIKey:     cfg.DataToken(),
			QueryField: "pluginHealthSeries",
		},
	})
	pluginCpuChartRefreshSeries := func() {
		spec := models.SeriesSpec{Relative: "7d", Aggregates: []string{"avg", "stddev", "count"}, Fill: "NONE", QueryField: "pluginHealthSeries", Filter: "v2:{\"op\":\"and\",\"args\":[{\"op\":\"eq\",\"ref\":\"plugin\",\"val\":{\"column\":\"name\",\"field\":\"selectedRow\",\"onEmpty\":\"skip\",\"widget\":\"Tree1\"}},{\"op\":\"eq\",\"ref\":\"metric\",\"val\":\"cpu\"}]}"}
		resolve := func(r models.SeriesWidgetRef) any {
			switch models.SeriesRefKey(r) {
			case "Tree1.selectedRow.name":
				return Tree1.SelectedRowField("name")
			}
			return nil
		}
		q, skip := spec.QueryResolved(time.Now(), resolve)
		if skip {
			pluginCpuChart.Clear()
			return
		}
		pluginCpuChart.Query = q
		pluginCpuChart.Refresh()
	}
	pluginCpuChart.Layers = []charts.Layer{
		charts.Layer{X: "time", Y: "avg", Spread: "stddev", Count: "count", Uncertainty: charts.UncertaintySD},
	}
	pluginCpuChartRefreshSeries()
	pluginCpuChart.OnAppear = func() {
		pluginCpuChartRefreshSeries()
	}
	pluginCpuChart.SetSource(pluginCpuChartSrc)
	Tree1.SubscribeSelectionChanged(func(*inputs.TreeNode) { pluginCpuChartRefreshSeries() })

	// pluginRssChart ← PluginsPluginRssChartDataset
	pluginRssChartSrc := gqlsource.NewFrameSource(gqlsource.FrameConfig{
		SeriesConfig: gqlsource.SeriesConfig{
			Endpoint:   cfg.ServerURL,
			APIKey:     cfg.DataToken(),
			QueryField: "pluginHealthSeries",
		},
	})
	pluginRssChartRefreshSeries := func() {
		spec := models.SeriesSpec{Relative: "7d", Aggregates: []string{"avg", "stddev", "count"}, Fill: "NONE", QueryField: "pluginHealthSeries", Filter: "v2:{\"op\":\"and\",\"args\":[{\"op\":\"eq\",\"ref\":\"plugin\",\"val\":{\"column\":\"name\",\"field\":\"selectedRow\",\"onEmpty\":\"skip\",\"widget\":\"Tree1\"}},{\"op\":\"eq\",\"ref\":\"metric\",\"val\":\"rss\"}]}"}
		resolve := func(r models.SeriesWidgetRef) any {
			switch models.SeriesRefKey(r) {
			case "Tree1.selectedRow.name":
				return Tree1.SelectedRowField("name")
			}
			return nil
		}
		q, skip := spec.QueryResolved(time.Now(), resolve)
		if skip {
			pluginRssChart.Clear()
			return
		}
		pluginRssChart.Query = q
		pluginRssChart.Refresh()
	}
	pluginRssChart.Layers = []charts.Layer{
		charts.Layer{X: "time", Y: "avg", Spread: "stddev", Count: "count", Uncertainty: charts.UncertaintySD},
	}
	pluginRssChartRefreshSeries()
	pluginRssChart.OnAppear = func() {
		pluginRssChartRefreshSeries()
	}
	pluginRssChart.SetSource(pluginRssChartSrc)
	Tree1.SubscribeSelectionChanged(func(*inputs.TreeNode) { pluginRssChartRefreshSeries() })

	// Checkbox1 ← PluginsCheckbox1OptionsDataset (shared static list)
	Checkbox1OptionsStrings := data.NewStrings(PluginsCheckbox1OptionsDataset.StaticItems...)
	Checkbox1.SetSource(Checkbox1OptionsStrings)
}

// Record bindings — authored in the designer's Configure data wizard. Each binds a
// container (its Target) to one row; bindRecords wires its fields.
var PluginTabAboutRecord = models.RecordBinding{
	Target: "pluginTabAbout",
	Op:     ops.TableQuery{Field: "plugins"},
	Key:    models.RefWidget("Tree1", "selectedRow"),
	Fields: []models.RecordFieldBinding{
		{Target: "pluginAboutMsg", Column: "name", Field: "Text"},
	},
}

var PluginDetailRecord = models.RecordBinding{
	Target: "PluginDetail",
	Op:     ops.TableQuery{Field: "plugins"},
	Key:    models.RefWidget("Tree1", "selectedRow"),
	Fields: []models.RecordFieldBinding{
		{Target: "Checkbox1", Column: "enabled", Field: "Checked"},
		{Target: "pluginApprovedLabel", Field: "Text", Func: &models.FuncCall{Func: "pluginTrustWord", Args: []string{"approved"}}},
	},
}

// bindRecords wires this page's record-scope containers to their rows —
// generated from the Configure data wizard; re-generated on every save.
func (plugins *Plugins) bindRecords() {
	cfg := appsettings.Load()

	Checkbox1, _ := core.FindByID(plugins, "Checkbox1").(*inputs.Checkbox)
	PluginDetail, _ := core.FindByID(plugins, "PluginDetail").(*inputs.Container)
	Tree1, _ := core.FindByID(plugins, "Tree1").(*inputs.Tree)
	pluginAboutMsg, _ := core.FindByID(plugins, "pluginAboutMsg").(*inputs.Label)
	pluginApprovedLabel, _ := core.FindByID(plugins, "pluginApprovedLabel").(*inputs.Label)
	pluginTabAbout, _ := core.FindByID(plugins, "pluginTabAbout").(*inputs.Container)

	// pluginTabAbout ← PluginTabAboutRecord
	pluginTabAboutRec := gqlsource.NewRecord(gqlsource.RecordConfig{Endpoint: cfg.ServerURL, APIKey: cfg.DataToken(), Query: "plugins", Fields: []string{"name"}})
	pluginTabAboutRec.SetAPIKeyFn(func() string { return appsettings.Load().DataToken() })
	pluginTabAbout.OnUpdate = pluginTabAboutRec.Poll
	databinding.AttachRecord(pluginTabAbout, databinding.BindRecord(databinding.RecordConfig{
		Source: pluginTabAboutRec,
		Key:    func() string { return string(Tree1.SelectedRowKey()) },
		SubscribeKey: func(notify func()) func() {
			return Tree1.SubscribeSelectionChanged(func(*inputs.TreeNode) { notify() })
		},
		Apply: func(row map[string]any) {
			databinding.SetWidgetField(pluginAboutMsg, "Label", "Text", databinding.AsString(gqlsource.RecordValue(row, "name")))
		},
		Access: func(row map[string]any) {
			pluginAboutMsg.SetAccess(databinding.RecordFieldAccess(row, "name", false))
		},
	}))

	// PluginDetail ← PluginDetailRecord
	PluginDetailRec := gqlsource.NewRecord(gqlsource.RecordConfig{Endpoint: cfg.ServerURL, APIKey: cfg.DataToken(), Query: "plugins", Fields: []string{"enabled", "approved"}})
	PluginDetailRec.SetAPIKeyFn(func() string { return appsettings.Load().DataToken() })
	PluginDetail.OnUpdate = PluginDetailRec.Poll
	databinding.AttachRecord(PluginDetail, databinding.BindRecord(databinding.RecordConfig{
		Source: PluginDetailRec,
		Key:    func() string { return string(Tree1.SelectedRowKey()) },
		SubscribeKey: func(notify func()) func() {
			return Tree1.SubscribeSelectionChanged(func(*inputs.TreeNode) { notify() })
		},
		Apply: func(row map[string]any) {
			databinding.SetWidgetField(Checkbox1, "Checkbox", "Checked", databinding.AsBool(gqlsource.RecordValue(row, "enabled")))
			databinding.SetWidgetField(pluginApprovedLabel, "Label", "Text", pluginTrustWord(databinding.AsString(gqlsource.RecordValue(row, "approved"))))
		},
		Write: func(ctx context.Context, id string, fields map[string]any) error {
			return PluginDetailRec.Update(ctx, id, fields)
		},
		Fields: []databinding.RecordFieldWrite{
			{WriteField: "enabled", Read: func() any { return Checkbox1.Checked() }, Subscribe: func(notify func()) func() { return Checkbox1.SubscribeChanged(func([]int) { notify() }) }},
		},
		Access: func(row map[string]any) {
			Checkbox1.SetAccess(databinding.RecordFieldAccess(row, "enabled", false))
			pluginApprovedLabel.SetAccess(databinding.RecordFieldAccess(row, "approved", false))
		},
	}))
}

// garnish:generated record-setter
// SetPluginTabAboutRecordID points the "pluginTabAbout" record scope at one row id — the seam a host uses
// when the id comes from outside this page (a list selection, a route, a
// caller). Empty clears the scope. Safe before the data section is wired.
func (plugins *Plugins) SetPluginTabAboutRecordID(id string) {
	databinding.SetRecordID(core.FindByID(plugins, "pluginTabAbout"), id)
}

// garnish:generated record-setter
// SetPluginTabAboutRecord drives the "pluginTabAbout" record scope from a row the caller already has,
// with no query of its own — what a bound container calls on each item it
// stamps. A nil row blanks the fields. Safe before the data section is wired.
func (plugins *Plugins) SetPluginTabAboutRecord(row map[string]any) {
	databinding.SetRecordRow(core.FindByID(plugins, "pluginTabAbout"), row)
}

// garnish:generated record-setter
// SetPluginDetailRecordID points the "PluginDetail" record scope at one row id — the seam a host uses
// when the id comes from outside this page (a list selection, a route, a
// caller). Empty clears the scope. Safe before the data section is wired.
func (plugins *Plugins) SetPluginDetailRecordID(id string) {
	databinding.SetRecordID(core.FindByID(plugins, "PluginDetail"), id)
}

// garnish:generated record-setter
// SetPluginDetailRecord drives the "PluginDetail" record scope from a row the caller already has,
// with no query of its own — what a bound container calls on each item it
// stamps. A nil row blanks the fields. Safe before the data section is wired.
func (plugins *Plugins) SetPluginDetailRecord(row map[string]any) {
	databinding.SetRecordRow(core.FindByID(plugins, "PluginDetail"), row)
}
