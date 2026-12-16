package crmrecord

import (
	"example.com/garnish/app/models"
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
func (crmRecord *CrmRecord) Build() {
	crmRecord.SetLayout(layout.NewVerticalLayout(0))
	crm_header := inputs.NewContainer("crm-header")
	catalog.ApplyVariant(crm_header, "Container", "Filled")
	crm_header.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	crm_header.SetLayoutCrossAlign(core.AlignCenter)
	crm_header.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(3), Top: theme.Active().Tokens.Space(1), Right: theme.Active().Tokens.Space(3), Bottom: theme.Active().Tokens.Space(1)}})
	crm_appname := inputs.NewLabel("crm-appname", "Sales Hub")
	crm_appname.Typography = theme.UITextStyleSubtitle
	crm_appname.IconName = "widgets"
	crm_header.AddChild(crm_appname)
	crm_header_spacer := inputs.NewSpacer("crm-header-spacer")
	crm_header.AddChild(crm_header_spacer)
	crm_me := inputs.NewAvatar("crm-me", "")
	catalog.ApplyVariant(crm_me, "Avatar", "Circular")
	crm_me.SetLabel("RS")
	crm_me.SetSize(32)
	crm_header.AddChild(crm_me)
	crmRecord.AddChild(crm_header)
	crm_page := inputs.NewContainer("crm-page")
	catalog.ApplyVariant(crm_page, "Container", "Plain")
	crm_page.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(3)))
	crm_page.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(4), Top: theme.Active().Tokens.Space(3), Right: theme.Active().Tokens.Space(4), Bottom: theme.Active().Tokens.Space(3)}})
	crm_page.SetStretch(1, 1)
	crm_highlights := inputs.NewContainer("crm-highlights")
	catalog.ApplyVariant(crm_highlights, "Container", "Outlined")
	crm_highlights.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(3)))
	crm_highlights.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(4), Top: theme.Active().Tokens.Space(4), Right: theme.Active().Tokens.Space(4), Bottom: theme.Active().Tokens.Space(4)}})
	crm_hl_top := inputs.NewContainer("crm-hl-top")
	catalog.ApplyVariant(crm_hl_top, "Container", "Plain")
	crm_hl_top.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(3)))
	crm_hl_top.SetLayoutCrossAlign(core.AlignCenter)
	crm_hl_icon := inputs.NewAvatar("crm-hl-icon", "")
	catalog.ApplyVariant(crm_hl_icon, "Avatar", "Rounded")
	crm_hl_icon.Icon = "corporate_fare"
	crm_hl_icon.SetSize(48)
	crm_hl_icon.Fill = theme.ColorValue{Token: "Warning"}
	crm_hl_icon.TextColor = theme.ColorValue{Token: "OnWarning"}
	crm_hl_top.AddChild(crm_hl_icon)
	crm_hl_title := inputs.NewContainer("crm-hl-title")
	catalog.ApplyVariant(crm_hl_title, "Container", "Plain")
	crm_hl_title.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(0)))
	crm_hl_kind := inputs.NewLabel("crm-hl-kind", "Opportunity")
	crm_hl_kind.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	crm_hl_kind.Typography = theme.UITextStyleCaption
	crm_hl_title.AddChild(crm_hl_kind)
	crm_hl_name := inputs.NewLabel("crm-hl-name", "Northwind Traders - Platform renewal FY27")
	crm_hl_name.Typography = theme.UITextStyleTitle
	crm_hl_title.AddChild(crm_hl_name)
	crm_hl_top.AddChild(crm_hl_title)
	crm_hl_spacer := inputs.NewSpacer("crm-hl-spacer")
	crm_hl_top.AddChild(crm_hl_spacer)
	crm_follow := inputs.NewButton("crm-follow", "Follow")
	catalog.ApplyVariant(crm_follow, "Button", "Outlined")
	crm_follow.SetIconName("add")
	crm_hl_top.AddChild(crm_follow)
	crm_highlights.AddChild(crm_hl_top)
	crm_hl_fields := inputs.NewContainer("crm-hl-fields")
	catalog.ApplyVariant(crm_hl_fields, "Container", "Plain")
	crm_hl_fields.SetLayout(layout.NewGridLayout(5, theme.Active().Tokens.Space(3), theme.Active().Tokens.Space(3)))
	crm_hl_fields.SetStretch(1, 0)
	crm_hl_account := inputs.NewContainer("crm-hl-account")
	catalog.ApplyVariant(crm_hl_account, "Container", "Plain")
	crm_hl_account.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(0)))
	crm_hl_account.SetStretch(1, 0)
	crm_hl_account_label := inputs.NewLabel("crm-hl-account-label", "Account Name")
	crm_hl_account_label.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	crm_hl_account_label.Typography = theme.UITextStyleCaption
	crm_hl_account.AddChild(crm_hl_account_label)
	crm_hl_account_value := inputs.NewLabel("crm-hl-account-value", "Northwind Traders")
	crm_hl_account.AddChild(crm_hl_account_value)
	crm_hl_fields.AddChild(crm_hl_account)
	crm_hl_close := inputs.NewContainer("crm-hl-close")
	catalog.ApplyVariant(crm_hl_close, "Container", "Plain")
	crm_hl_close.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(0)))
	crm_hl_close.SetStretch(1, 0)
	crm_hl_close_label := inputs.NewLabel("crm-hl-close-label", "Close Date")
	crm_hl_close_label.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	crm_hl_close_label.Typography = theme.UITextStyleCaption
	crm_hl_close.AddChild(crm_hl_close_label)
	crm_hl_close_value := inputs.NewLabel("crm-hl-close-value", "Dec 18, 2026")
	crm_hl_close.AddChild(crm_hl_close_value)
	crm_hl_fields.AddChild(crm_hl_close)
	crm_hl_amount := inputs.NewContainer("crm-hl-amount")
	catalog.ApplyVariant(crm_hl_amount, "Container", "Plain")
	crm_hl_amount.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(0)))
	crm_hl_amount.SetStretch(1, 0)
	crm_hl_amount_label := inputs.NewLabel("crm-hl-amount-label", "Amount")
	crm_hl_amount_label.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	crm_hl_amount_label.Typography = theme.UITextStyleCaption
	crm_hl_amount.AddChild(crm_hl_amount_label)
	crm_hl_amount_value := inputs.NewLabel("crm-hl-amount-value", "$184,500.00")
	crm_hl_amount.AddChild(crm_hl_amount_value)
	crm_hl_fields.AddChild(crm_hl_amount)
	crm_hl_owner := inputs.NewContainer("crm-hl-owner")
	catalog.ApplyVariant(crm_hl_owner, "Container", "Plain")
	crm_hl_owner.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(0)))
	crm_hl_owner.SetStretch(1, 0)
	crm_hl_owner_label := inputs.NewLabel("crm-hl-owner-label", "Opportunity Owner")
	crm_hl_owner_label.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	crm_hl_owner_label.Typography = theme.UITextStyleCaption
	crm_hl_owner.AddChild(crm_hl_owner_label)
	crm_hl_owner_row := inputs.NewContainer("crm-hl-owner-row")
	catalog.ApplyVariant(crm_hl_owner_row, "Container", "Plain")
	crm_hl_owner_row.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(1)))
	crm_hl_owner_row.SetLayoutCrossAlign(core.AlignCenter)
	crm_hl_owner_avatar := inputs.NewAvatar("crm-hl-owner-avatar", "")
	catalog.ApplyVariant(crm_hl_owner_avatar, "Avatar", "Circular")
	crm_hl_owner_avatar.SetLabel("PR")
	crm_hl_owner_avatar.SetSize(24)
	crm_hl_owner_row.AddChild(crm_hl_owner_avatar)
	crm_hl_owner_value := inputs.NewLabel("crm-hl-owner-value", "Priya Raman")
	crm_hl_owner_row.AddChild(crm_hl_owner_value)
	crm_hl_owner.AddChild(crm_hl_owner_row)
	crm_hl_fields.AddChild(crm_hl_owner)
	crm_hl_prob := inputs.NewContainer("crm-hl-prob")
	catalog.ApplyVariant(crm_hl_prob, "Container", "Plain")
	crm_hl_prob.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(0)))
	crm_hl_prob.SetStretch(1, 0)
	crm_hl_prob_label := inputs.NewLabel("crm-hl-prob-label", "Probability")
	crm_hl_prob_label.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	crm_hl_prob_label.Typography = theme.UITextStyleCaption
	crm_hl_prob.AddChild(crm_hl_prob_label)
	crm_hl_prob_value := inputs.NewLabel("crm-hl-prob-value", "60%")
	crm_hl_prob.AddChild(crm_hl_prob_value)
	crm_hl_fields.AddChild(crm_hl_prob)
	crm_highlights.AddChild(crm_hl_fields)
	crm_page.AddChild(crm_highlights)
	crm_path := inputs.NewContainer("crm-path")
	catalog.ApplyVariant(crm_path, "Container", "Outlined")
	crm_path.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	crm_path.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(4), Top: theme.Active().Tokens.Space(4), Right: theme.Active().Tokens.Space(4), Bottom: theme.Active().Tokens.Space(4)}})
	crm_path.SetStretch(1, 0)
	crm_path_row := inputs.NewContainer("crm-path-row")
	catalog.ApplyVariant(crm_path_row, "Container", "Plain")
	crm_path_row.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(3)))
	crm_path_row.SetLayoutCrossAlign(core.AlignCenter)
	crm_path_stages := inputs.NewStepper("crm-path-stages")
	catalog.ApplyVariant(crm_path_stages, "Stepper", "Horizontal")
	crm_path_stages.SetStretch(1, 0)
	crm_path_row.AddChild(crm_path_stages)
	crm_path_complete := inputs.NewButton("crm-path-complete", "Mark Stage as Complete")
	catalog.ApplyVariant(crm_path_complete, "Button", "Filled")
	crm_path_complete.SetIconName("check")
	crm_path_row.AddChild(crm_path_complete)
	crm_path.AddChild(crm_path_row)
	crm_guidance := inputs.NewAccordion("crm-guidance", "Guidance for success")
	crm_guidance.IconName = "info"
	crm_guidance.SetExpanded(true)
	crm_guidance.SetStretch(1, 0)
	crm_guidance_text := inputs.NewLabel("crm-guidance-text", "Confirm the proposal contact, the decision date and the approved discount before moving on. Share the mutual success plan with finance and log every pricing call so the quote history stays in sync.")
	crm_guidance_text.Wrap = true
	crm_guidance.AddChild(crm_guidance_text)
	crm_path.AddChild(crm_guidance)
	crm_page.AddChild(crm_path)
	crm_body := inputs.NewContainer("crm-body")
	catalog.ApplyVariant(crm_body, "Container", "Plain")
	crm_body.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(3)))
	crm_body.SetStretch(1, 1)
	crm_left := inputs.NewContainer("crm-left")
	catalog.ApplyVariant(crm_left, "Container", "Outlined")
	crm_left.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(0)))
	crm_left.SetStretch(4, 1)
	crm_left.SetMaxSize(460, 0)
	crm_left_tabs := inputs.NewTabView("crm-left-tabs")
	crm_left_tabs.SetStretch(1, 1)
	crm_details := inputs.NewContainer("crm-details")
	catalog.ApplyVariant(crm_details, "Container", "Plain")
	crm_details.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	crm_details.OverflowY = inputs.OverflowAuto
	crm_details.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(3), Top: theme.Active().Tokens.Space(3), Right: theme.Active().Tokens.Space(3), Bottom: theme.Active().Tokens.Space(3)}})
	crm_details.SetStretch(1, 1)
	crm_sec_key := inputs.NewAccordion("crm-sec-key", "Key Information")
	crm_sec_key.SetExpanded(true)
	crm_sec_key_grid := inputs.NewContainer("crm-sec-key-grid")
	catalog.ApplyVariant(crm_sec_key_grid, "Container", "Plain")
	crm_sec_key_grid.SetLayout(layout.NewGridLayout(2, theme.Active().Tokens.Space(3), theme.Active().Tokens.Space(3)))
	crm_sec_key_grid.SetStyle(&render.Style{Padding: render.Box{Left: 0, Top: theme.Active().Tokens.Space(1), Right: 0, Bottom: theme.Active().Tokens.Space(2)}})
	crm_f_owner := inputs.NewContainer("crm-f-owner")
	catalog.ApplyVariant(crm_f_owner, "Container", "Plain")
	crm_f_owner.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(0)))
	crm_f_owner.SetStretch(1, 0)
	crm_f_owner_label := inputs.NewLabel("crm-f-owner-label", "Opportunity Owner")
	crm_f_owner_label.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	crm_f_owner_label.Typography = theme.UITextStyleCaption
	crm_f_owner.AddChild(crm_f_owner_label)
	crm_f_owner_value := inputs.NewLabel("crm-f-owner-value", "Priya Raman")
	crm_f_owner.AddChild(crm_f_owner_value)
	crm_sec_key_grid.AddChild(crm_f_owner)
	crm_f_account := inputs.NewContainer("crm-f-account")
	catalog.ApplyVariant(crm_f_account, "Container", "Plain")
	crm_f_account.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(0)))
	crm_f_account.SetStretch(1, 0)
	crm_f_account_label := inputs.NewLabel("crm-f-account-label", "Account Name")
	crm_f_account_label.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	crm_f_account_label.Typography = theme.UITextStyleCaption
	crm_f_account.AddChild(crm_f_account_label)
	crm_f_account_value := inputs.NewLabel("crm-f-account-value", "Northwind Traders")
	crm_f_account.AddChild(crm_f_account_value)
	crm_sec_key_grid.AddChild(crm_f_account)
	crm_f_name := inputs.NewContainer("crm-f-name")
	catalog.ApplyVariant(crm_f_name, "Container", "Plain")
	crm_f_name.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(0)))
	crm_f_name.SetStretch(1, 0)
	crm_f_name_label := inputs.NewLabel("crm-f-name-label", "Opportunity Name")
	crm_f_name_label.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	crm_f_name_label.Typography = theme.UITextStyleCaption
	crm_f_name.AddChild(crm_f_name_label)
	crm_f_name_value := inputs.NewLabel("crm-f-name-value", "FY27 renewal")
	crm_f_name.AddChild(crm_f_name_value)
	crm_sec_key_grid.AddChild(crm_f_name)
	crm_f_type := inputs.NewContainer("crm-f-type")
	catalog.ApplyVariant(crm_f_type, "Container", "Plain")
	crm_f_type.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(0)))
	crm_f_type.SetStretch(1, 0)
	crm_f_type_label := inputs.NewLabel("crm-f-type-label", "Type")
	crm_f_type_label.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	crm_f_type_label.Typography = theme.UITextStyleCaption
	crm_f_type.AddChild(crm_f_type_label)
	crm_f_type_value := inputs.NewLabel("crm-f-type-value", "Renewal")
	crm_f_type.AddChild(crm_f_type_value)
	crm_sec_key_grid.AddChild(crm_f_type)
	crm_f_amount := inputs.NewContainer("crm-f-amount")
	catalog.ApplyVariant(crm_f_amount, "Container", "Plain")
	crm_f_amount.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(0)))
	crm_f_amount.SetStretch(1, 0)
	crm_f_amount_label := inputs.NewLabel("crm-f-amount-label", "Amount")
	crm_f_amount_label.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	crm_f_amount_label.Typography = theme.UITextStyleCaption
	crm_f_amount.AddChild(crm_f_amount_label)
	crm_f_amount_value := inputs.NewLabel("crm-f-amount-value", "$184,500.00")
	crm_f_amount.AddChild(crm_f_amount_value)
	crm_sec_key_grid.AddChild(crm_f_amount)
	crm_f_close := inputs.NewContainer("crm-f-close")
	catalog.ApplyVariant(crm_f_close, "Container", "Plain")
	crm_f_close.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(0)))
	crm_f_close.SetStretch(1, 0)
	crm_f_close_label := inputs.NewLabel("crm-f-close-label", "Close Date")
	crm_f_close_label.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	crm_f_close_label.Typography = theme.UITextStyleCaption
	crm_f_close.AddChild(crm_f_close_label)
	crm_f_close_value := inputs.NewLabel("crm-f-close-value", "12/18/2026")
	crm_f_close.AddChild(crm_f_close_value)
	crm_sec_key_grid.AddChild(crm_f_close)
	crm_f_stage := inputs.NewContainer("crm-f-stage")
	catalog.ApplyVariant(crm_f_stage, "Container", "Plain")
	crm_f_stage.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(0)))
	crm_f_stage.SetStretch(1, 0)
	crm_f_stage_label := inputs.NewLabel("crm-f-stage-label", "Stage")
	crm_f_stage_label.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	crm_f_stage_label.Typography = theme.UITextStyleCaption
	crm_f_stage.AddChild(crm_f_stage_label)
	crm_f_stage_value := inputs.NewLabel("crm-f-stage-value", "Proposal")
	crm_f_stage.AddChild(crm_f_stage_value)
	crm_sec_key_grid.AddChild(crm_f_stage)
	crm_f_prob := inputs.NewContainer("crm-f-prob")
	catalog.ApplyVariant(crm_f_prob, "Container", "Plain")
	crm_f_prob.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(0)))
	crm_f_prob.SetStretch(1, 0)
	crm_f_prob_label := inputs.NewLabel("crm-f-prob-label", "Probability (%)")
	crm_f_prob_label.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	crm_f_prob_label.Typography = theme.UITextStyleCaption
	crm_f_prob.AddChild(crm_f_prob_label)
	crm_f_prob_value := inputs.NewLabel("crm-f-prob-value", "60%")
	crm_f_prob.AddChild(crm_f_prob_value)
	crm_sec_key_grid.AddChild(crm_f_prob)
	crm_f_private := inputs.NewContainer("crm-f-private")
	catalog.ApplyVariant(crm_f_private, "Container", "Plain")
	crm_f_private.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(0)))
	crm_f_private.SetStretch(1, 0)
	crm_f_private_label := inputs.NewLabel("crm-f-private-label", "Private")
	crm_f_private_label.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	crm_f_private_label.Typography = theme.UITextStyleCaption
	crm_f_private.AddChild(crm_f_private_label)
	crm_f_private_value := inputs.NewCheckbox("crm-f-private-value", []string{"Private"})
	crm_f_private.AddChild(crm_f_private_value)
	crm_sec_key_grid.AddChild(crm_f_private)
	crm_f_forecast := inputs.NewContainer("crm-f-forecast")
	catalog.ApplyVariant(crm_f_forecast, "Container", "Plain")
	crm_f_forecast.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(0)))
	crm_f_forecast.SetStretch(1, 0)
	crm_f_forecast_label := inputs.NewLabel("crm-f-forecast-label", "Forecast Category")
	crm_f_forecast_label.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	crm_f_forecast_label.Typography = theme.UITextStyleCaption
	crm_f_forecast.AddChild(crm_f_forecast_label)
	crm_f_forecast_value := inputs.NewLabel("crm-f-forecast-value", "Pipeline")
	crm_f_forecast.AddChild(crm_f_forecast_value)
	crm_sec_key_grid.AddChild(crm_f_forecast)
	crm_sec_key.AddChild(crm_sec_key_grid)
	crm_details.AddChild(crm_sec_key)
	crm_sec_add := inputs.NewAccordion("crm-sec-add", "Additional Information")
	crm_sec_add.SetExpanded(true)
	crm_sec_add_grid := inputs.NewContainer("crm-sec-add-grid")
	catalog.ApplyVariant(crm_sec_add_grid, "Container", "Plain")
	crm_sec_add_grid.SetLayout(layout.NewGridLayout(2, theme.Active().Tokens.Space(3), theme.Active().Tokens.Space(3)))
	crm_sec_add_grid.SetStyle(&render.Style{Padding: render.Box{Left: 0, Top: theme.Active().Tokens.Space(1), Right: 0, Bottom: theme.Active().Tokens.Space(2)}})
	crm_f_source := inputs.NewContainer("crm-f-source")
	catalog.ApplyVariant(crm_f_source, "Container", "Plain")
	crm_f_source.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(0)))
	crm_f_source.SetStretch(1, 0)
	crm_f_source_label := inputs.NewLabel("crm-f-source-label", "Lead Source")
	crm_f_source_label.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	crm_f_source_label.Typography = theme.UITextStyleCaption
	crm_f_source.AddChild(crm_f_source_label)
	crm_f_source_value := inputs.NewLabel("crm-f-source-value", "Partner Referral")
	crm_f_source.AddChild(crm_f_source_value)
	crm_sec_add_grid.AddChild(crm_f_source)
	crm_f_campaign := inputs.NewContainer("crm-f-campaign")
	catalog.ApplyVariant(crm_f_campaign, "Container", "Plain")
	crm_f_campaign.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(0)))
	crm_f_campaign.SetStretch(1, 0)
	crm_f_campaign_label := inputs.NewLabel("crm-f-campaign-label", "Campaign Source")
	crm_f_campaign_label.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	crm_f_campaign_label.Typography = theme.UITextStyleCaption
	crm_f_campaign.AddChild(crm_f_campaign_label)
	crm_f_campaign_value := inputs.NewLabel("crm-f-campaign-value", "FY27 Renewals")
	crm_f_campaign.AddChild(crm_f_campaign_value)
	crm_sec_add_grid.AddChild(crm_f_campaign)
	crm_f_next := inputs.NewContainer("crm-f-next")
	catalog.ApplyVariant(crm_f_next, "Container", "Plain")
	crm_f_next.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(0)))
	crm_f_next.SetStretch(1, 0)
	crm_f_next_label := inputs.NewLabel("crm-f-next-label", "Next Step")
	crm_f_next_label.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	crm_f_next_label.Typography = theme.UITextStyleCaption
	crm_f_next.AddChild(crm_f_next_label)
	crm_f_next_value := inputs.NewLabel("crm-f-next-value", "Redlines Dec 2")
	crm_f_next.AddChild(crm_f_next_value)
	crm_sec_add_grid.AddChild(crm_f_next)
	crm_f_open := inputs.NewContainer("crm-f-open")
	catalog.ApplyVariant(crm_f_open, "Container", "Plain")
	crm_f_open.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(0)))
	crm_f_open.SetStretch(1, 0)
	crm_f_open_label := inputs.NewLabel("crm-f-open-label", "Has Open Activity")
	crm_f_open_label.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	crm_f_open_label.Typography = theme.UITextStyleCaption
	crm_f_open.AddChild(crm_f_open_label)
	crm_f_open_value := inputs.NewCheckbox("crm-f-open-value", []string{"Open activity"})
	crm_f_open.AddChild(crm_f_open_value)
	crm_sec_add_grid.AddChild(crm_f_open)
	crm_f_contract := inputs.NewContainer("crm-f-contract")
	catalog.ApplyVariant(crm_f_contract, "Container", "Plain")
	crm_f_contract.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(0)))
	crm_f_contract.SetStretch(1, 0)
	crm_f_contract_label := inputs.NewLabel("crm-f-contract-label", "Term (months)")
	crm_f_contract_label.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	crm_f_contract_label.Typography = theme.UITextStyleCaption
	crm_f_contract.AddChild(crm_f_contract_label)
	crm_f_contract_value := inputs.NewLabel("crm-f-contract-value", "24")
	crm_f_contract.AddChild(crm_f_contract_value)
	crm_sec_add_grid.AddChild(crm_f_contract)
	crm_f_discount := inputs.NewContainer("crm-f-discount")
	catalog.ApplyVariant(crm_f_discount, "Container", "Plain")
	crm_f_discount.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(0)))
	crm_f_discount.SetStretch(1, 0)
	crm_f_discount_label := inputs.NewLabel("crm-f-discount-label", "Discount (%)")
	crm_f_discount_label.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	crm_f_discount_label.Typography = theme.UITextStyleCaption
	crm_f_discount.AddChild(crm_f_discount_label)
	crm_f_discount_value := inputs.NewLabel("crm-f-discount-value", "12.5%")
	crm_f_discount.AddChild(crm_f_discount_value)
	crm_sec_add_grid.AddChild(crm_f_discount)
	crm_sec_add.AddChild(crm_sec_add_grid)
	crm_details.AddChild(crm_sec_add)
	crm_sec_desc := inputs.NewAccordion("crm-sec-desc", "Description Information")
	crm_sec_desc.SetExpanded(false)
	crm_sec_desc_grid := inputs.NewContainer("crm-sec-desc-grid")
	catalog.ApplyVariant(crm_sec_desc_grid, "Container", "Plain")
	crm_sec_desc_grid.SetLayout(layout.NewGridLayout(1, theme.Active().Tokens.Space(3), theme.Active().Tokens.Space(3)))
	crm_sec_desc_grid.SetStyle(&render.Style{Padding: render.Box{Left: 0, Top: theme.Active().Tokens.Space(1), Right: 0, Bottom: theme.Active().Tokens.Space(2)}})
	crm_f_desc := inputs.NewContainer("crm-f-desc")
	catalog.ApplyVariant(crm_f_desc, "Container", "Plain")
	crm_f_desc.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(0)))
	crm_f_desc.SetStretch(1, 0)
	crm_f_desc_label := inputs.NewLabel("crm-f-desc-label", "Description")
	crm_f_desc_label.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	crm_f_desc_label.Typography = theme.UITextStyleCaption
	crm_f_desc.AddChild(crm_f_desc_label)
	crm_f_desc_value := inputs.NewLabel("crm-f-desc-value", "Two-year renewal with 250 seats and the analytics add-on.")
	crm_f_desc_value.Wrap = true
	crm_f_desc.AddChild(crm_f_desc_value)
	crm_sec_desc_grid.AddChild(crm_f_desc)
	crm_f_created := inputs.NewContainer("crm-f-created")
	catalog.ApplyVariant(crm_f_created, "Container", "Plain")
	crm_f_created.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(0)))
	crm_f_created.SetStretch(1, 0)
	crm_f_created_label := inputs.NewLabel("crm-f-created-label", "Created By")
	crm_f_created_label.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	crm_f_created_label.Typography = theme.UITextStyleCaption
	crm_f_created.AddChild(crm_f_created_label)
	crm_f_created_value := inputs.NewLabel("crm-f-created-value", "Marcus Lee")
	crm_f_created.AddChild(crm_f_created_value)
	crm_sec_desc_grid.AddChild(crm_f_created)
	crm_sec_desc.AddChild(crm_sec_desc_grid)
	crm_details.AddChild(crm_sec_desc)
	crm_left_tabs.AddTab("Details", crm_details)
	crm_related_tab := inputs.NewContainer("crm-related-tab")
	catalog.ApplyVariant(crm_related_tab, "Container", "Plain")
	crm_related_tab.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	crm_related_tab.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(3), Top: theme.Active().Tokens.Space(3), Right: theme.Active().Tokens.Space(3), Bottom: theme.Active().Tokens.Space(3)}})
	crm_related_tab.SetStretch(1, 1)
	crm_related_list := inputs.NewTable("crm-related-list")
	crm_related_list.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Record", Sizing: inputs.ColumnStretch, Field: "name"}, inputs.TreeColumn{Title: "Details", Sizing: inputs.ColumnContent, Field: "meta"}})
	crm_related_list.SuppressHeader = true
	crm_related_list.OverflowY = inputs.OverflowAuto
	crm_related_list.Frameless = true
	crm_related_list.SetStretch(1, 1)
	crm_related_tab.AddChild(crm_related_list)
	crm_related_peek := inputs.NewLabel("crm-related-peek", "")
	crm_related_peek.SetVisible(false)
	crm_related_peek.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	crm_related_peek.Typography = theme.UITextStyleCaption
	crm_related_peek.Wrap = true
	crm_related_tab.AddChild(crm_related_peek)
	crm_left_tabs.AddTab("Related", crm_related_tab)
	crm_left.AddChild(crm_left_tabs)
	crm_body.AddChild(crm_left)
	crm_middle := inputs.NewContainer("crm-middle")
	catalog.ApplyVariant(crm_middle, "Container", "Outlined")
	crm_middle.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(0)))
	crm_middle.SetStretch(1, 1)
	crm_activity_tabs := inputs.NewTabView("crm-activity-tabs")
	crm_activity_tabs.SetStretch(1, 1)
	crm_activity_tab := inputs.NewContainer("crm-activity-tab")
	catalog.ApplyVariant(crm_activity_tab, "Container", "Plain")
	crm_activity_tab.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	crm_activity_tab.OverflowY = inputs.OverflowAuto
	crm_activity_tab.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(3), Top: theme.Active().Tokens.Space(3), Right: theme.Active().Tokens.Space(3), Bottom: theme.Active().Tokens.Space(3)}})
	crm_activity_tab.SetStretch(1, 1)
	crm_composer := inputs.NewContainer("crm-composer")
	catalog.ApplyVariant(crm_composer, "Container", "Plain")
	crm_composer.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	crm_composer.SetStretch(1, 0)
	crm_composer_tabs := inputs.NewTabView("crm-composer-tabs")
	crm_composer_tabs.SetFixedSize(0, 148)
	crm_composer_tabs.SetStretch(1, 0)
	crm_composer_call := inputs.NewContainer("crm-composer-call")
	catalog.ApplyVariant(crm_composer_call, "Container", "Plain")
	crm_composer_call.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	crm_composer_call.SetStyle(&render.Style{Padding: render.Box{Left: 0, Top: theme.Active().Tokens.Space(2), Right: 0, Bottom: 0}})
	crm_composer_call.SetStretch(1, 0)
	crm_composer_call_text := inputs.NewTextInput("crm-composer-call-text")
	crm_composer_call_text.Multiline = true
	crm_composer_call_text.MinRows = 3
	crm_composer_call_text.SetPlaceholder("Enter call notes...")
	crm_composer_call_text.SetStretch(1, 0)
	crm_composer_call.AddChild(crm_composer_call_text)
	crm_composer_tabs.AddTab("Log a Call", crm_composer_call)
	crm_composer_task := inputs.NewContainer("crm-composer-task")
	catalog.ApplyVariant(crm_composer_task, "Container", "Plain")
	crm_composer_task.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	crm_composer_task.SetStyle(&render.Style{Padding: render.Box{Left: 0, Top: theme.Active().Tokens.Space(2), Right: 0, Bottom: 0}})
	crm_composer_task.SetStretch(1, 0)
	crm_composer_task_text := inputs.NewTextInput("crm-composer-task-text")
	crm_composer_task_text.Multiline = true
	crm_composer_task_text.MinRows = 3
	crm_composer_task_text.SetPlaceholder("Task subject and details...")
	crm_composer_task_text.SetStretch(1, 0)
	crm_composer_task.AddChild(crm_composer_task_text)
	crm_composer_tabs.AddTab("New Task", crm_composer_task)
	crm_composer_event := inputs.NewContainer("crm-composer-event")
	catalog.ApplyVariant(crm_composer_event, "Container", "Plain")
	crm_composer_event.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	crm_composer_event.SetStyle(&render.Style{Padding: render.Box{Left: 0, Top: theme.Active().Tokens.Space(2), Right: 0, Bottom: 0}})
	crm_composer_event.SetStretch(1, 0)
	crm_composer_event_text := inputs.NewTextInput("crm-composer-event-text")
	crm_composer_event_text.Multiline = true
	crm_composer_event_text.MinRows = 3
	crm_composer_event_text.SetPlaceholder("Event subject and details...")
	crm_composer_event_text.SetStretch(1, 0)
	crm_composer_event.AddChild(crm_composer_event_text)
	crm_composer_tabs.AddTab("New Event", crm_composer_event)
	crm_composer_email := inputs.NewContainer("crm-composer-email")
	catalog.ApplyVariant(crm_composer_email, "Container", "Plain")
	crm_composer_email.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	crm_composer_email.SetStyle(&render.Style{Padding: render.Box{Left: 0, Top: theme.Active().Tokens.Space(2), Right: 0, Bottom: 0}})
	crm_composer_email.SetStretch(1, 0)
	crm_composer_email_text := inputs.NewTextInput("crm-composer-email-text")
	crm_composer_email_text.Multiline = true
	crm_composer_email_text.MinRows = 3
	crm_composer_email_text.SetPlaceholder("Write an email...")
	crm_composer_email_text.SetStretch(1, 0)
	crm_composer_email.AddChild(crm_composer_email_text)
	crm_composer_tabs.AddTab("Email", crm_composer_email)
	crm_composer.AddChild(crm_composer_tabs)
	crm_composer_actions := inputs.NewContainer("crm-composer-actions")
	catalog.ApplyVariant(crm_composer_actions, "Container", "Plain")
	crm_composer_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	crm_composer_actions.SetLayoutCrossAlign(core.AlignCenter)
	crm_composer_spacer := inputs.NewSpacer("crm-composer-spacer")
	crm_composer_actions.AddChild(crm_composer_spacer)
	crm_composer_save := inputs.NewButton("crm-composer-save", "Save")
	catalog.ApplyVariant(crm_composer_save, "Button", "Filled")
	crm_composer_actions.AddChild(crm_composer_save)
	crm_composer.AddChild(crm_composer_actions)
	crm_activity_tab.AddChild(crm_composer)
	crm_filter_kind := inputs.NewComboBox("crm-filter-kind", []string{"All activities", "Calls", "Tasks", "Events", "Emails"})
	catalog.ApplyVariant(crm_filter_kind, "ComboBox", "Outlined")
	crm_filter_kind.SetLabel("Show")
	crm_filter_kind.SetValue("All activities")
	crm_filter_kind.SetFixedSize(220, 0)
	crm_activity_tab.AddChild(crm_filter_kind)
	crm_timeline := inputs.NewTable("crm-timeline")
	crm_timeline.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Subject", Sizing: inputs.ColumnStretch, Flex: 3, Field: "subject"}, inputs.TreeColumn{Title: "Detail", Sizing: inputs.ColumnStretch, Flex: 2, Field: "detail"}, inputs.TreeColumn{Title: "Date", Sizing: inputs.ColumnContent, Field: "when", Align: inputs.ColumnAlignRight}})
	crm_timeline.SuppressHeader = true
	crm_timeline.OverflowY = inputs.OverflowAuto
	crm_timeline.Frameless = true
	crm_timeline.SetStretch(1, 1)
	crm_activity_tab.AddChild(crm_timeline)
	crm_activity_tabs.AddTab("Activity", crm_activity_tab)
	crm_chatter_tab := inputs.NewContainer("crm-chatter-tab")
	catalog.ApplyVariant(crm_chatter_tab, "Container", "Plain")
	crm_chatter_tab.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	crm_chatter_tab.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(3), Top: theme.Active().Tokens.Space(3), Right: theme.Active().Tokens.Space(3), Bottom: theme.Active().Tokens.Space(3)}})
	crm_chatter_tab.SetStretch(1, 1)
	crm_chatter_empty := inputs.NewLabel("crm-chatter-empty", "Share an update with the team.")
	crm_chatter_empty.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	crm_chatter_tab.AddChild(crm_chatter_empty)
	crm_activity_tabs.AddTab("Chatter", crm_chatter_tab)
	crm_middle.AddChild(crm_activity_tabs)
	crm_body.AddChild(crm_middle)
	crm_right := inputs.NewContainer("crm-right")
	catalog.ApplyVariant(crm_right, "Container", "Plain")
	crm_right.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	crm_right.OverflowY = inputs.OverflowAuto
	crm_right.SetStretch(3, 1)
	crm_right.SetMaxSize(360, 0)
	crm_rl_contacts := inputs.NewContainer("crm-rl-contacts")
	catalog.ApplyVariant(crm_rl_contacts, "Container", "Outlined")
	crm_rl_contacts.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	crm_rl_contacts.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(3), Top: theme.Active().Tokens.Space(3), Right: theme.Active().Tokens.Space(3), Bottom: theme.Active().Tokens.Space(3)}})
	crm_rl_contacts.SetStretch(1, 0)
	crm_rl_contacts_title := inputs.NewLabel("crm-rl-contacts-title", "Contact Roles (3)")
	crm_rl_contacts_title.Typography = theme.UITextStyleLabel
	crm_rl_contacts_title.IconName = "group"
	crm_rl_contacts.AddChild(crm_rl_contacts_title)
	crm_rl_contacts_list := inputs.NewTable("crm-rl-contacts-list")
	crm_rl_contacts_list.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Contact", Sizing: inputs.ColumnStretch, Field: "name"}, inputs.TreeColumn{Title: "Role", Sizing: inputs.ColumnContent, Field: "role"}})
	crm_rl_contacts_list.SuppressHeader = true
	crm_rl_contacts_list.OverflowY = inputs.OverflowAuto
	crm_rl_contacts_list.Frameless = true
	crm_rl_contacts_list.SetStretch(1, 0)
	crm_rl_contacts.AddChild(crm_rl_contacts_list)
	crm_right.AddChild(crm_rl_contacts)
	crm_rl_products := inputs.NewContainer("crm-rl-products")
	catalog.ApplyVariant(crm_rl_products, "Container", "Outlined")
	crm_rl_products.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	crm_rl_products.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(3), Top: theme.Active().Tokens.Space(3), Right: theme.Active().Tokens.Space(3), Bottom: theme.Active().Tokens.Space(3)}})
	crm_rl_products.SetStretch(1, 0)
	crm_rl_products_title := inputs.NewLabel("crm-rl-products-title", "Products (4)")
	crm_rl_products_title.Typography = theme.UITextStyleLabel
	crm_rl_products_title.IconName = "view_module"
	crm_rl_products.AddChild(crm_rl_products_title)
	crm_rl_products_list := inputs.NewTable("crm-rl-products-list")
	crm_rl_products_list.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Product", Sizing: inputs.ColumnStretch, Field: "name"}, inputs.TreeColumn{Title: "Qty", Sizing: inputs.ColumnContent, Field: "qty", Align: inputs.ColumnAlignRight}, inputs.TreeColumn{Title: "Total", Sizing: inputs.ColumnContent, Field: "total", Align: inputs.ColumnAlignRight}})
	crm_rl_products_list.OverflowY = inputs.OverflowAuto
	crm_rl_products_list.Frameless = true
	crm_rl_products_list.SetStretch(1, 0)
	crm_rl_products.AddChild(crm_rl_products_list)
	crm_right.AddChild(crm_rl_products)
	crm_rl_files := inputs.NewContainer("crm-rl-files")
	catalog.ApplyVariant(crm_rl_files, "Container", "Outlined")
	crm_rl_files.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	crm_rl_files.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(3), Top: theme.Active().Tokens.Space(3), Right: theme.Active().Tokens.Space(3), Bottom: theme.Active().Tokens.Space(3)}})
	crm_rl_files.SetStretch(1, 0)
	crm_rl_files_title := inputs.NewLabel("crm-rl-files-title", "Files (3)")
	crm_rl_files_title.Typography = theme.UITextStyleLabel
	crm_rl_files_title.IconName = "attach_file"
	crm_rl_files.AddChild(crm_rl_files_title)
	crm_rl_files_list := inputs.NewTable("crm-rl-files-list")
	crm_rl_files_list.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "File", Sizing: inputs.ColumnStretch, Field: "name"}, inputs.TreeColumn{Title: "Size", Sizing: inputs.ColumnContent, Field: "size", Align: inputs.ColumnAlignRight}})
	crm_rl_files_list.SuppressHeader = true
	crm_rl_files_list.OverflowY = inputs.OverflowAuto
	crm_rl_files_list.Frameless = true
	crm_rl_files_list.SetStretch(1, 0)
	crm_rl_files.AddChild(crm_rl_files_list)
	crm_right.AddChild(crm_rl_files)
	crm_rl_history := inputs.NewContainer("crm-rl-history")
	catalog.ApplyVariant(crm_rl_history, "Container", "Outlined")
	crm_rl_history.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	crm_rl_history.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(3), Top: theme.Active().Tokens.Space(3), Right: theme.Active().Tokens.Space(3), Bottom: theme.Active().Tokens.Space(3)}})
	crm_rl_history.SetStretch(1, 0)
	crm_rl_history_title := inputs.NewLabel("crm-rl-history-title", "Stage History (3)")
	crm_rl_history_title.Typography = theme.UITextStyleLabel
	crm_rl_history_title.IconName = "history"
	crm_rl_history.AddChild(crm_rl_history_title)
	crm_rl_history_feed := inputs.NewTimeline("crm-rl-history-feed")
	catalog.ApplyVariant(crm_rl_history_feed, "Timeline", "Compact")
	crm_rl_history.AddChild(crm_rl_history_feed)
	crm_right.AddChild(crm_rl_history)
	crm_body.AddChild(crm_right)
	crm_page.AddChild(crm_body)
	crmRecord.AddChild(crm_page)

	// Wires
	crm_follow.SubscribeClicked(func() { crmRecord.toggleFollow() })
	crm_path_complete.SubscribeClicked(func() { crmRecord.completeStage() })
	crm_related_list.SubscribeRowClicked(func(v inputs.RowActivated) { crmRecord.peekRelated(v) })
	crm_filter_kind.SubscribeChanged(func(v inputs.ComboChangeEvent) { crmRecord.onKindFilter(v) })
	crm_composer_save.SubscribeClicked(func() { crmRecord.saveActivity() })

	// Data
	crmRecord.bindData()
}

// Data bindings — authored in the designer's Configure data wizard. Each Dataset binds a
// widget (its Target) to a query; the binding runtime reads these to wire it.
var CrmRecordStagesDataset = models.Dataset{
	Name:       "stages",
	Target:     "crm-path-stages",
	SourceFunc: &models.FuncSource{Recv: "CrmRecord", Name: "StagesSource"},
}

var CrmRecordActivityDataset = models.Dataset{
	Name:       "activity",
	Target:     "crm-timeline",
	SourceFunc: &models.FuncSource{Recv: "CrmRecord", Name: "ActivitySource"},
}

var CrmRecordRelatedDataset = models.Dataset{
	Name:       "related",
	Target:     "crm-related-list",
	SourceFunc: &models.FuncSource{Recv: "CrmRecord", Name: "RelatedSource"},
}

var CrmRecordGroupDataset = models.Dataset{
	Name:       "group",
	Target:     "crm-rl-contacts-list",
	SourceFunc: &models.FuncSource{Recv: "CrmRecord", Name: "ContactRolesSource"},
}

var CrmRecordProductsDataset = models.Dataset{
	Name:       "products",
	Target:     "crm-rl-products-list",
	SourceFunc: &models.FuncSource{Recv: "CrmRecord", Name: "ProductsSource"},
}

var CrmRecordFilesDataset = models.Dataset{
	Name:       "files",
	Target:     "crm-rl-files-list",
	SourceFunc: &models.FuncSource{Recv: "CrmRecord", Name: "FilesSource"},
}

var CrmRecordHistoryDataset = models.Dataset{
	Name:       "history",
	Target:     "crm-rl-history-feed",
	SourceFunc: &models.FuncSource{Recv: "CrmRecord", Name: "StageHistorySource"},
}

// bindData wires this page's datasets to their widgets — generated from
// the Configure data wizard; re-generated on every save.
func (crmRecord *CrmRecord) bindData() {
	crm_path_stages, _ := core.FindByID(crmRecord, "crm-path-stages").(*inputs.Stepper)
	crm_timeline, _ := core.FindByID(crmRecord, "crm-timeline").(*inputs.Tree)
	crm_related_list, _ := core.FindByID(crmRecord, "crm-related-list").(*inputs.Tree)
	crm_rl_contacts_list, _ := core.FindByID(crmRecord, "crm-rl-contacts-list").(*inputs.Tree)
	crm_rl_products_list, _ := core.FindByID(crmRecord, "crm-rl-products-list").(*inputs.Tree)
	crm_rl_files_list, _ := core.FindByID(crmRecord, "crm-rl-files-list").(*inputs.Tree)
	crm_rl_history_feed, _ := core.FindByID(crmRecord, "crm-rl-history-feed").(*inputs.Timeline)

	// crm-path-stages ← CrmRecordStagesDataset
	crm_path_stages.SetSource(crmRecord.StagesSource())

	// crm-timeline ← CrmRecordActivityDataset
	crm_timeline.SetSource(crmRecord.ActivitySource())

	// crm-related-list ← CrmRecordRelatedDataset
	crm_related_list.SetSource(crmRecord.RelatedSource())

	// crm-rl-contacts-list ← CrmRecordGroupDataset
	crm_rl_contacts_list.SetSource(crmRecord.ContactRolesSource())

	// crm-rl-products-list ← CrmRecordProductsDataset
	crm_rl_products_list.SetSource(crmRecord.ProductsSource())

	// crm-rl-files-list ← CrmRecordFilesDataset
	crm_rl_files_list.SetSource(crmRecord.FilesSource())

	// crm-rl-history-feed ← CrmRecordHistoryDataset
	crm_rl_history_feed.SetSource(crmRecord.StageHistorySource())
}
