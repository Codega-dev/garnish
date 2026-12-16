package adminsettings

import (
	"example.com/garnish/app/models"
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
func (orgSettings *OrgSettings) Build() {
	orgSettings.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(0)))
	settings_nav := inputs.NewContainer("settings-nav")
	catalog.ApplyVariant(settings_nav, "Container", "Filled")
	settings_nav.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	settings_nav.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(3), Top: theme.Active().Tokens.Space(4), Right: theme.Active().Tokens.Space(3), Bottom: theme.Active().Tokens.Space(4)}})
	settings_nav.SetFixedSize(280, 0)
	settings_nav.SetStretch(0, 1)
	settings_nav_org := inputs.NewContainer("settings-nav-org")
	catalog.ApplyVariant(settings_nav_org, "Container", "Plain")
	settings_nav_org.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(3)))
	settings_nav_org.SetLayoutCrossAlign(core.AlignCenter)
	settings_nav_org_avatar := inputs.NewAvatar("settings-nav-org-avatar", "")
	catalog.ApplyVariant(settings_nav_org_avatar, "Avatar", "Rounded")
	settings_nav_org_avatar.SetLabel("NW")
	settings_nav_org.AddChild(settings_nav_org_avatar)
	settings_nav_org_text := inputs.NewContainer("settings-nav-org-text")
	catalog.ApplyVariant(settings_nav_org_text, "Container", "Plain")
	settings_nav_org_text.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(0)))
	settings_nav_org_name := inputs.NewLabel("settings-nav-org-name", "Northwind")
	settings_nav_org_name.Typography = theme.UITextStyleSubtitle
	settings_nav_org_text.AddChild(settings_nav_org_name)
	settings_nav_org_plan := inputs.NewLabel("settings-nav-org-plan", "Free plan")
	settings_nav_org_plan.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	settings_nav_org_plan.Typography = theme.UITextStyleCaption
	settings_nav_org_text.AddChild(settings_nav_org_plan)
	settings_nav_org.AddChild(settings_nav_org_text)
	settings_nav.AddChild(settings_nav_org)
	settings_nav_sep := inputs.NewSeparator("settings-nav-sep")
	settings_nav.AddChild(settings_nav_sep)
	settings_nav_list := inputs.NewList("settings-nav-list")
	settings_nav_list.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Section", Field: "label"}})
	settings_nav_list.Selection = selection.Single
	settings_nav_list.MinimalChrome = true
	settings_nav_list.SetStretch(1, 1)
	settings_nav.AddChild(settings_nav_list)
	orgSettings.AddChild(settings_nav)
	settings_main := inputs.NewContainer("settings-main")
	catalog.ApplyVariant(settings_main, "Container", "Plain")
	settings_main.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(0)))
	settings_main.OverflowY = inputs.OverflowAuto
	settings_main.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(8), Top: theme.Active().Tokens.Space(6), Right: theme.Active().Tokens.Space(8), Bottom: theme.Active().Tokens.Space(6)}})
	settings_main.SetStretch(1, 1)
	settings_content := inputs.NewContainer("settings-content")
	catalog.ApplyVariant(settings_content, "Container", "Plain")
	settings_content.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(6)))
	settings_content.SetStretch(1, 0)
	settings_content.SetMaxSize(760, 0)
	settings_head := inputs.NewContainer("settings-head")
	catalog.ApplyVariant(settings_head, "Container", "Plain")
	settings_head.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(1)))
	settings_head_title := inputs.NewLabel("settings-head-title", "General")
	settings_head_title.Typography = theme.UITextStyleTitle
	settings_head.AddChild(settings_head_title)
	settings_head_sub := inputs.NewLabel("settings-head-sub", "Manage your organisation's profile, defaults and security settings.")
	settings_head_sub.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	settings_head_sub.Typography = theme.UITextStyleCaption
	settings_head.AddChild(settings_head_sub)
	settings_content.AddChild(settings_head)
	settings_archived := inputs.NewContainer("settings-archived")
	catalog.ApplyVariant(settings_archived, "Container", "Filled")
	settings_archived.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(3)))
	settings_archived.SetLayoutCrossAlign(core.AlignStart)
	settings_archived.SetVisible(false)
	settings_archived.Fill = theme.ColorValue{Token: "WarningContainer"}
	settings_archived.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(4), Top: theme.Active().Tokens.Space(3), Right: theme.Active().Tokens.Space(4), Bottom: theme.Active().Tokens.Space(3)}})
	settings_archived_icon := inputs.NewLabel("settings-archived-icon", "")
	settings_archived_icon.TextColor = theme.ColorValue{Token: "Warning"}
	settings_archived_icon.IconName = "warning"
	settings_archived.AddChild(settings_archived_icon)
	settings_archived_text := inputs.NewLabel("settings-archived-text", "This organisation is archived. Every project is read-only and billing has stopped.")
	settings_archived_text.TextColor = theme.ColorValue{Token: "OnWarningContainer"}
	settings_archived_text.Typography = theme.UITextStyleBody
	settings_archived_text.Wrap = true
	settings_archived_text.SetStretch(1, 0)
	settings_archived.AddChild(settings_archived_text)
	settings_content.AddChild(settings_archived)
	settings_profile := inputs.NewContainer("settings-profile")
	catalog.ApplyVariant(settings_profile, "Container", "Plain")
	settings_profile.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(4)))
	settings_profile_title := inputs.NewLabel("settings-profile-title", "Profile")
	settings_profile_title.Typography = theme.UITextStyleSubtitle
	settings_profile.AddChild(settings_profile_title)
	settings_profile_help := inputs.NewLabel("settings-profile-help", "This information appears on invoices and on your public organisation page.")
	settings_profile_help.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	settings_profile_help.Typography = theme.UITextStyleCaption
	settings_profile_help.Wrap = true
	settings_profile.AddChild(settings_profile_help)
	settings_name := inputs.NewTextInput("settings-name")
	catalog.ApplyVariant(settings_name, "TextInput", "Outlined")
	settings_name.SetLabel("Display name")
	settings_name.SetText("Northwind")
	settings_name.SetStretch(1, 0)
	settings_profile.AddChild(settings_name)
	settings_slug := inputs.NewTextInput("settings-slug")
	catalog.ApplyVariant(settings_slug, "TextInput", "Outlined")
	settings_slug.SetHelperText("Your public address. Letters, numbers and dashes only.")
	settings_slug.SetLabel("URL slug")
	settings_slug.SetText("northwind")
	settings_slug.SetStretch(1, 0)
	settings_profile.AddChild(settings_slug)
	settings_description := inputs.NewTextInput("settings-description")
	catalog.ApplyVariant(settings_description, "TextInput", "Outlined")
	settings_description.Multiline = true
	settings_description.MinRows = 4
	settings_description.MaxLength = 200
	settings_description.ShowCounter = true
	settings_description.SetLabel("Description")
	settings_description.SetText("Northwind builds small tools for independent coffee roasters.")
	settings_description.SetStretch(1, 0)
	settings_profile.AddChild(settings_description)
	settings_profile_actions := inputs.NewContainer("settings-profile-actions")
	catalog.ApplyVariant(settings_profile_actions, "Container", "Plain")
	settings_profile_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	settings_profile_actions.SetLayoutCrossAlign(core.AlignCenter)
	settings_save := inputs.NewButton("settings-save", "Save changes")
	catalog.ApplyVariant(settings_save, "Button", "Filled")
	settings_save.SetIconName("save")
	settings_save.SetEnabled(false)
	settings_profile_actions.AddChild(settings_save)
	settings_discard := inputs.NewButton("settings-discard", "Discard")
	catalog.ApplyVariant(settings_discard, "Button", "Text")
	settings_profile_actions.AddChild(settings_discard)
	settings_profile.AddChild(settings_profile_actions)
	settings_content.AddChild(settings_profile)
	settings_sep_1 := inputs.NewSeparator("settings-sep-1")
	settings_content.AddChild(settings_sep_1)
	settings_prefs := inputs.NewContainer("settings-prefs")
	catalog.ApplyVariant(settings_prefs, "Container", "Plain")
	settings_prefs.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(4)))
	settings_prefs_title := inputs.NewLabel("settings-prefs-title", "Preferences")
	settings_prefs_title.Typography = theme.UITextStyleSubtitle
	settings_prefs.AddChild(settings_prefs_title)
	settings_2fa_row := inputs.NewContainer("settings-2fa-row")
	catalog.ApplyVariant(settings_2fa_row, "Container", "Plain")
	settings_2fa_row.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(4)))
	settings_2fa_row.SetLayoutCrossAlign(core.AlignCenter)
	settings_2fa_row.SetStretch(1, 0)
	settings_2fa_text := inputs.NewContainer("settings-2fa-text")
	catalog.ApplyVariant(settings_2fa_text, "Container", "Plain")
	settings_2fa_text.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(1)))
	settings_2fa_text.SetStretch(1, 0)
	settings_2fa_title := inputs.NewLabel("settings-2fa-title", "Require two-factor authentication")
	settings_2fa_title.Typography = theme.UITextStyleSubtitle
	settings_2fa_text.AddChild(settings_2fa_title)
	settings_2fa_help := inputs.NewLabel("settings-2fa-help", "Members without two-factor are asked to set it up at their next sign-in.")
	settings_2fa_help.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	settings_2fa_help.Typography = theme.UITextStyleCaption
	settings_2fa_help.Wrap = true
	settings_2fa_text.AddChild(settings_2fa_help)
	settings_2fa_row.AddChild(settings_2fa_text)
	settings_2fa_switch := inputs.NewButtonGroup("settings-2fa-switch", 0)
	catalog.ApplyVariant(settings_2fa_switch, "ButtonGroup", "Switch")
	settings_2fa_switch.AddButton("settings_2fa_switch_btn_0", "Off")
	settings_2fa_switch.AddButton("settings_2fa_switch_btn_1", "On")
	settings_2fa_switch.SetSwitchOn(true)
	settings_2fa_row.AddChild(settings_2fa_switch)
	settings_prefs.AddChild(settings_2fa_row)
	settings_sep_pref_1 := inputs.NewSeparator("settings-sep-pref-1")
	settings_prefs.AddChild(settings_sep_pref_1)
	settings_role_row := inputs.NewContainer("settings-role-row")
	catalog.ApplyVariant(settings_role_row, "Container", "Plain")
	settings_role_row.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(4)))
	settings_role_row.SetLayoutCrossAlign(core.AlignCenter)
	settings_role_row.SetStretch(1, 0)
	settings_role_text := inputs.NewContainer("settings-role-text")
	catalog.ApplyVariant(settings_role_text, "Container", "Plain")
	settings_role_text.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(1)))
	settings_role_text.SetStretch(1, 0)
	settings_role_title := inputs.NewLabel("settings-role-title", "Default role for new members")
	settings_role_title.Typography = theme.UITextStyleSubtitle
	settings_role_text.AddChild(settings_role_title)
	settings_role_help := inputs.NewLabel("settings-role-help", "Applied to invitations that do not choose a role.")
	settings_role_help.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	settings_role_help.Typography = theme.UITextStyleCaption
	settings_role_help.Wrap = true
	settings_role_text.AddChild(settings_role_help)
	settings_role_row.AddChild(settings_role_text)
	settings_role_select := inputs.NewComboBox("settings-role-select", []string{"Member", "Viewer", "Billing manager", "Admin"})
	catalog.ApplyVariant(settings_role_select, "ComboBox", "Outlined")
	settings_role_select.SetFixedSize(220, 0)
	settings_role_row.AddChild(settings_role_select)
	settings_prefs.AddChild(settings_role_row)
	settings_sep_pref_2 := inputs.NewSeparator("settings-sep-pref-2")
	settings_prefs.AddChild(settings_sep_pref_2)
	settings_visibility_row := inputs.NewContainer("settings-visibility-row")
	catalog.ApplyVariant(settings_visibility_row, "Container", "Plain")
	settings_visibility_row.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(4)))
	settings_visibility_row.SetLayoutCrossAlign(core.AlignCenter)
	settings_visibility_row.SetStretch(1, 0)
	settings_visibility_text := inputs.NewContainer("settings-visibility-text")
	catalog.ApplyVariant(settings_visibility_text, "Container", "Plain")
	settings_visibility_text.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(1)))
	settings_visibility_text.SetStretch(1, 0)
	settings_visibility_title := inputs.NewLabel("settings-visibility-title", "Default project visibility")
	settings_visibility_title.Typography = theme.UITextStyleSubtitle
	settings_visibility_text.AddChild(settings_visibility_title)
	settings_visibility_help := inputs.NewLabel("settings-visibility-help", "Who can see a project the moment it is created.")
	settings_visibility_help.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	settings_visibility_help.Typography = theme.UITextStyleCaption
	settings_visibility_help.Wrap = true
	settings_visibility_text.AddChild(settings_visibility_help)
	settings_visibility_row.AddChild(settings_visibility_text)
	settings_visibility_radio := inputs.NewRadioButton("settings-visibility-radio", []string{"Private", "Internal", "Public"})
	catalog.ApplyVariant(settings_visibility_radio, "RadioButton", "Ring")
	settings_visibility_radio.SelectedIndex = 0
	settings_visibility_radio.SetFixedSize(220, 0)
	settings_visibility_row.AddChild(settings_visibility_radio)
	settings_prefs.AddChild(settings_visibility_row)
	settings_sep_pref_3 := inputs.NewSeparator("settings-sep-pref-3")
	settings_prefs.AddChild(settings_sep_pref_3)
	settings_digest_row := inputs.NewContainer("settings-digest-row")
	catalog.ApplyVariant(settings_digest_row, "Container", "Plain")
	settings_digest_row.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(4)))
	settings_digest_row.SetLayoutCrossAlign(core.AlignCenter)
	settings_digest_row.SetStretch(1, 0)
	settings_digest_text := inputs.NewContainer("settings-digest-text")
	catalog.ApplyVariant(settings_digest_text, "Container", "Plain")
	settings_digest_text.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(1)))
	settings_digest_text.SetStretch(1, 0)
	settings_digest_title := inputs.NewLabel("settings-digest-title", "Activity digest")
	settings_digest_title.Typography = theme.UITextStyleSubtitle
	settings_digest_text.AddChild(settings_digest_title)
	settings_digest_help := inputs.NewLabel("settings-digest-help", "How often we email a summary of what happened in the organisation.")
	settings_digest_help.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	settings_digest_help.Typography = theme.UITextStyleCaption
	settings_digest_help.Wrap = true
	settings_digest_text.AddChild(settings_digest_help)
	settings_digest_row.AddChild(settings_digest_text)
	settings_digest_seg := inputs.NewButtonGroup("settings-digest-seg", 0)
	catalog.ApplyVariant(settings_digest_seg, "ButtonGroup", "Segmented")
	settings_digest_seg.AddButton("settings_digest_seg_btn_0", "Daily")
	settings_digest_seg.AddButton("settings_digest_seg_btn_1", "Weekly")
	settings_digest_seg.AddButton("settings_digest_seg_btn_2", "Never")
	settings_digest_seg.SetActive(1)
	settings_digest_row.AddChild(settings_digest_seg)
	settings_prefs.AddChild(settings_digest_row)
	settings_sep_pref_4 := inputs.NewSeparator("settings-sep-pref-4")
	settings_prefs.AddChild(settings_sep_pref_4)
	settings_notify := inputs.NewContainer("settings-notify")
	catalog.ApplyVariant(settings_notify, "Container", "Plain")
	settings_notify.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	settings_notify_title := inputs.NewLabel("settings-notify-title", "Notifications")
	settings_notify_title.Typography = theme.UITextStyleSubtitle
	settings_notify.AddChild(settings_notify_title)
	settings_notify_help := inputs.NewLabel("settings-notify-help", "Choose which channels may contact members. Detailed options need their channel switched on first.")
	settings_notify_help.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	settings_notify_help.Typography = theme.UITextStyleCaption
	settings_notify_help.Wrap = true
	settings_notify.AddChild(settings_notify_help)
	settings_notify_email := inputs.NewCheckbox("settings-notify-email", []string{"Email notifications"})
	catalog.ApplyVariant(settings_notify_email, "Checkbox", "Checkbox")
	settings_notify_email.SetChecked(true)
	settings_notify.AddChild(settings_notify_email)
	settings_notify_email_kids_wrap := inputs.NewContainer("settings-notify-email-kids-wrap")
	catalog.ApplyVariant(settings_notify_email_kids_wrap, "Container", "Plain")
	settings_notify_email_kids_wrap.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(0)))
	settings_notify_email_kids_wrap.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(8), Top: 0, Right: 0, Bottom: 0}})
	settings_notify_children := inputs.NewCheckbox("settings-notify-children", []string{"Mentions and replies", "Weekly summary", "Billing alerts"})
	catalog.ApplyVariant(settings_notify_children, "Checkbox", "Checkbox")
	settings_notify_email_kids_wrap.AddChild(settings_notify_children)
	settings_notify.AddChild(settings_notify_email_kids_wrap)
	settings_notify_push := inputs.NewCheckbox("settings-notify-push", []string{"Push notifications"})
	catalog.ApplyVariant(settings_notify_push, "Checkbox", "Checkbox")
	settings_notify.AddChild(settings_notify_push)
	settings_notify_push_kids_wrap := inputs.NewContainer("settings-notify-push-kids-wrap")
	catalog.ApplyVariant(settings_notify_push_kids_wrap, "Container", "Plain")
	settings_notify_push_kids_wrap.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(0)))
	settings_notify_push_kids_wrap.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(8), Top: 0, Right: 0, Bottom: 0}})
	settings_push_children := inputs.NewCheckbox("settings-push-children", []string{"Direct messages", "Deploy failures"})
	catalog.ApplyVariant(settings_push_children, "Checkbox", "Checkbox")
	settings_push_children.SetEnabled(false)
	settings_notify_push_kids_wrap.AddChild(settings_push_children)
	settings_notify.AddChild(settings_notify_push_kids_wrap)
	settings_prefs.AddChild(settings_notify)
	settings_content.AddChild(settings_prefs)
	settings_callout_info := inputs.NewContainer("settings-callout-info")
	catalog.ApplyVariant(settings_callout_info, "Container", "Filled")
	settings_callout_info.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(3)))
	settings_callout_info.SetLayoutCrossAlign(core.AlignStart)
	settings_callout_info.Fill = theme.ColorValue{Token: "InfoContainer"}
	settings_callout_info.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(4), Top: theme.Active().Tokens.Space(3), Right: theme.Active().Tokens.Space(4), Bottom: theme.Active().Tokens.Space(3)}})
	settings_callout_info_icon := inputs.NewLabel("settings-callout-info-icon", "")
	settings_callout_info_icon.TextColor = theme.ColorValue{Token: "Info"}
	settings_callout_info_icon.IconName = "info"
	settings_callout_info.AddChild(settings_callout_info_icon)
	settings_callout_info_text := inputs.NewContainer("settings-callout-info-text")
	catalog.ApplyVariant(settings_callout_info_text, "Container", "Plain")
	settings_callout_info_text.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(1)))
	settings_callout_info_text.SetStretch(1, 0)
	settings_callout_info_title := inputs.NewLabel("settings-callout-info-title", "Single sign-on is not configured")
	settings_callout_info_title.TextColor = theme.ColorValue{Token: "OnInfoContainer"}
	settings_callout_info_title.Typography = theme.UITextStyleSubtitle
	settings_callout_info_text.AddChild(settings_callout_info_title)
	settings_callout_info_body := inputs.NewLabel("settings-callout-info-body", "Members sign in with a password and two-factor code. Connect an identity provider to manage sign-in centrally.")
	settings_callout_info_body.TextColor = theme.ColorValue{Token: "OnInfoContainer"}
	settings_callout_info_body.Typography = theme.UITextStyleBody
	settings_callout_info_body.Wrap = true
	settings_callout_info_text.AddChild(settings_callout_info_body)
	settings_callout_info.AddChild(settings_callout_info_text)
	settings_content.AddChild(settings_callout_info)
	settings_callout_warn := inputs.NewContainer("settings-callout-warn")
	catalog.ApplyVariant(settings_callout_warn, "Container", "Filled")
	settings_callout_warn.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(3)))
	settings_callout_warn.SetLayoutCrossAlign(core.AlignStart)
	settings_callout_warn.Fill = theme.ColorValue{Token: "WarningContainer"}
	settings_callout_warn.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(4), Top: theme.Active().Tokens.Space(3), Right: theme.Active().Tokens.Space(4), Bottom: theme.Active().Tokens.Space(3)}})
	settings_callout_warn_icon := inputs.NewLabel("settings-callout-warn-icon", "")
	settings_callout_warn_icon.TextColor = theme.ColorValue{Token: "Warning"}
	settings_callout_warn_icon.IconName = "warning"
	settings_callout_warn.AddChild(settings_callout_warn_icon)
	settings_callout_warn_text := inputs.NewContainer("settings-callout-warn-text")
	catalog.ApplyVariant(settings_callout_warn_text, "Container", "Plain")
	settings_callout_warn_text.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(1)))
	settings_callout_warn_text.SetStretch(1, 0)
	settings_callout_warn_title := inputs.NewLabel("settings-callout-warn-title", "You are using 24 of 25 seats")
	settings_callout_warn_title.TextColor = theme.ColorValue{Token: "OnWarningContainer"}
	settings_callout_warn_title.Typography = theme.UITextStyleSubtitle
	settings_callout_warn_text.AddChild(settings_callout_warn_title)
	settings_callout_warn_body := inputs.NewLabel("settings-callout-warn-body", "New invitations are blocked once every seat is taken. Remove inactive members or upgrade your plan.")
	settings_callout_warn_body.TextColor = theme.ColorValue{Token: "OnWarningContainer"}
	settings_callout_warn_body.Typography = theme.UITextStyleBody
	settings_callout_warn_body.Wrap = true
	settings_callout_warn_text.AddChild(settings_callout_warn_body)
	settings_callout_warn.AddChild(settings_callout_warn_text)
	settings_content.AddChild(settings_callout_warn)
	settings_sep_2 := inputs.NewSeparator("settings-sep-2")
	settings_content.AddChild(settings_sep_2)
	settings_danger := inputs.NewContainer("settings-danger")
	catalog.ApplyVariant(settings_danger, "Container", "Plain")
	settings_danger.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(3)))
	settings_danger_title := inputs.NewLabel("settings-danger-title", "Danger zone")
	settings_danger_title.TextColor = theme.ColorValue{Token: "Error"}
	settings_danger_title.Typography = theme.UITextStyleSubtitle
	settings_danger.AddChild(settings_danger_title)
	settings_danger_box := inputs.NewContainer("settings-danger-box")
	catalog.ApplyVariant(settings_danger_box, "Container", "Outlined")
	settings_danger_box.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(0)))
	settings_danger_box.BorderColor = theme.ColorValue{Token: "Error"}
	settings_danger_box.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(4), Top: theme.Active().Tokens.Space(3), Right: theme.Active().Tokens.Space(4), Bottom: theme.Active().Tokens.Space(3)}})
	settings_danger_archive := inputs.NewContainer("settings-danger-archive")
	catalog.ApplyVariant(settings_danger_archive, "Container", "Plain")
	settings_danger_archive.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(4)))
	settings_danger_archive.SetLayoutCrossAlign(core.AlignCenter)
	settings_danger_archive.SetStyle(&render.Style{Padding: render.Box{Left: 0, Top: theme.Active().Tokens.Space(3), Right: 0, Bottom: theme.Active().Tokens.Space(3)}})
	settings_danger_archive.SetStretch(1, 0)
	settings_danger_archive_text := inputs.NewContainer("settings-danger-archive-text")
	catalog.ApplyVariant(settings_danger_archive_text, "Container", "Plain")
	settings_danger_archive_text.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(1)))
	settings_danger_archive_text.SetStretch(1, 0)
	settings_danger_archive_title := inputs.NewLabel("settings-danger-archive-title", "Archive organisation")
	settings_danger_archive_title.Typography = theme.UITextStyleSubtitle
	settings_danger_archive_text.AddChild(settings_danger_archive_title)
	settings_danger_archive_desc := inputs.NewLabel("settings-danger-archive-desc", "Make every project read-only. Members keep access and billing stops.")
	settings_danger_archive_desc.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	settings_danger_archive_desc.Typography = theme.UITextStyleCaption
	settings_danger_archive_desc.Wrap = true
	settings_danger_archive_text.AddChild(settings_danger_archive_desc)
	settings_danger_archive.AddChild(settings_danger_archive_text)
	settings_danger_archive_btn := inputs.NewButton("settings-danger-archive-btn", "Archive")
	catalog.ApplyVariant(settings_danger_archive_btn, "Button", "Outlined")
	settings_danger_archive_btn.SetIconName("folder")
	settings_danger_archive_btn.TextColor = theme.ColorValue{Token: "Error"}
	settings_danger_archive_btn.BorderColor = theme.ColorValue{Token: "Error"}
	settings_danger_archive.AddChild(settings_danger_archive_btn)
	settings_danger_box.AddChild(settings_danger_archive)
	settings_danger_archive_sep := inputs.NewSeparator("settings-danger-archive-sep")
	settings_danger_box.AddChild(settings_danger_archive_sep)
	settings_danger_delete := inputs.NewContainer("settings-danger-delete")
	catalog.ApplyVariant(settings_danger_delete, "Container", "Plain")
	settings_danger_delete.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(4)))
	settings_danger_delete.SetLayoutCrossAlign(core.AlignCenter)
	settings_danger_delete.SetStyle(&render.Style{Padding: render.Box{Left: 0, Top: theme.Active().Tokens.Space(3), Right: 0, Bottom: theme.Active().Tokens.Space(3)}})
	settings_danger_delete.SetStretch(1, 0)
	settings_danger_delete_text := inputs.NewContainer("settings-danger-delete-text")
	catalog.ApplyVariant(settings_danger_delete_text, "Container", "Plain")
	settings_danger_delete_text.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(1)))
	settings_danger_delete_text.SetStretch(1, 0)
	settings_danger_delete_title := inputs.NewLabel("settings-danger-delete-title", "Delete organisation")
	settings_danger_delete_title.Typography = theme.UITextStyleSubtitle
	settings_danger_delete_text.AddChild(settings_danger_delete_title)
	settings_danger_delete_desc := inputs.NewLabel("settings-danger-delete-desc", "Permanently delete the organisation, its projects and its audit history. This cannot be undone.")
	settings_danger_delete_desc.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	settings_danger_delete_desc.Typography = theme.UITextStyleCaption
	settings_danger_delete_desc.Wrap = true
	settings_danger_delete_text.AddChild(settings_danger_delete_desc)
	settings_danger_delete.AddChild(settings_danger_delete_text)
	settings_danger_delete_btn := inputs.NewButton("settings-danger-delete-btn", "Delete organisation")
	catalog.ApplyVariant(settings_danger_delete_btn, "Button", "Outlined")
	settings_danger_delete_btn.SetIconName("delete")
	settings_danger_delete_btn.TextColor = theme.ColorValue{Token: "Error"}
	settings_danger_delete_btn.BorderColor = theme.ColorValue{Token: "Error"}
	settings_danger_delete.AddChild(settings_danger_delete_btn)
	settings_danger_box.AddChild(settings_danger_delete)
	settings_danger.AddChild(settings_danger_box)
	settings_content.AddChild(settings_danger)
	settings_main.AddChild(settings_content)
	orgSettings.AddChild(settings_main)
	settings_delete_dialog := dialogs.NewDialog("settings-delete-dialog")
	settings_delete_dialog.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(3)))
	settings_delete_dialog.Title = "Delete organisation"
	settings_delete_dialog.MaxWidthVariant = dialogs.DialogMaxWidthSM
	settings_delete_warning := inputs.NewLabel("settings-delete-warning", "This permanently deletes Northwind, all 41 projects and the audit log. Members lose access immediately and this cannot be undone.")
	settings_delete_warning.Typography = theme.UITextStyleBody
	settings_delete_warning.Wrap = true
	settings_delete_dialog.AddChild(settings_delete_warning)
	settings_delete_prompt := inputs.NewLabel("settings-delete-prompt", "Type Northwind below to confirm.")
	settings_delete_prompt.Typography = theme.UITextStyleLabel
	settings_delete_dialog.AddChild(settings_delete_prompt)
	settings_delete_confirm := inputs.NewTextInput("settings-delete-confirm")
	catalog.ApplyVariant(settings_delete_confirm, "TextInput", "Outlined")
	settings_delete_confirm.SetPlaceholder("Northwind")
	settings_delete_confirm.SetStretch(1, 0)
	settings_delete_dialog.AddChild(settings_delete_confirm)
	settings_delete_actions := inputs.NewContainer("settings-delete-actions")
	catalog.ApplyVariant(settings_delete_actions, "Container", "Plain")
	settings_delete_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	settings_delete_actions.SetLayoutCrossAlign(core.AlignCenter)
	settings_delete_actions_spacer := inputs.NewSpacer("settings-delete-actions-spacer")
	settings_delete_actions.AddChild(settings_delete_actions_spacer)
	settings_delete_cancel := inputs.NewButton("settings-delete-cancel", "Cancel")
	catalog.ApplyVariant(settings_delete_cancel, "Button", "Text")
	settings_delete_actions.AddChild(settings_delete_cancel)
	settings_delete_go := inputs.NewButton("settings-delete-go", "Delete this organisation")
	catalog.ApplyVariant(settings_delete_go, "Button", "Filled")
	settings_delete_go.SetIconName("delete")
	settings_delete_go.SetEnabled(false)
	settings_delete_go.Fill = theme.ColorValue{Token: "Error"}
	settings_delete_go.TextColor = theme.ColorValue{Token: "OnError"}
	settings_delete_actions.AddChild(settings_delete_go)
	settings_delete_dialog.AddChild(settings_delete_actions)
	orgSettings.AddChild(settings_delete_dialog)

	// Wires
	settings_name.SubscribeChanged(func(v string) { orgSettings.onProfileChanged(v) })
	settings_slug.SubscribeChanged(func(v string) { orgSettings.onProfileChanged(v) })
	settings_description.SubscribeChanged(func(v string) { orgSettings.onProfileChanged(v) })
	settings_save.SubscribeClicked(func() { orgSettings.save() })
	settings_discard.SubscribeClicked(func() { orgSettings.discard() })
	settings_2fa_switch.SubscribeChanged(func(v int) { orgSettings.on2FAChanged(v) })
	settings_notify_email.SubscribeChanged(func(v []int) { orgSettings.onNotifyChanged(v) })
	settings_notify_push.SubscribeChanged(func(v []int) { orgSettings.onPushChanged(v) })
	settings_danger_archive_btn.SubscribeClicked(func() { orgSettings.toggleArchive() })
	settings_danger_delete_btn.SubscribeClicked(func() { settings_delete_dialog.Open() })
	settings_delete_confirm.SubscribeChanged(func(v string) { orgSettings.onDeleteTyped(v) })
	settings_delete_cancel.SubscribeClicked(func() { settings_delete_dialog.Close() })
	settings_delete_go.SubscribeClicked(func() { orgSettings.confirmDelete() })

	// Data
	orgSettings.bindData()
}

// Data bindings — authored in the designer's Configure data wizard. Each Dataset binds a
// widget (its Target) to a query; the binding runtime reads these to wire it.
var OrgSettingsSettingsnavlistDataset = models.Dataset{
	Name:       "settingsnavlist",
	Target:     "settings-nav-list",
	SourceFunc: &models.FuncSource{Recv: "OrgSettings", Name: "NavSource"},
}

// bindData wires this page's datasets to their widgets — generated from
// the Configure data wizard; re-generated on every save.
func (orgSettings *OrgSettings) bindData() {
	settings_nav_list, _ := core.FindByID(orgSettings, "settings-nav-list").(*inputs.Tree)

	// settings-nav-list ← OrgSettingsSettingsnavlistDataset
	settings_nav_list.SetSource(orgSettings.NavSource())
}
