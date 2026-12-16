package hrprofile

import (
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/menus"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (hrprofile *Hrprofile) Build() {
	hrprofile.SetLayout(layout.NewVerticalLayout(0))
	hrp_nav := inputs.NewContainer("hrp-nav")
	catalog.ApplyVariant(hrp_nav, "Container", "Filled")
	hrp_nav.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	hrp_nav.SetLayoutCrossAlign(core.AlignCenter)
	hrp_nav.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(4), Top: theme.Active().Tokens.Space(2), Right: theme.Active().Tokens.Space(4), Bottom: theme.Active().Tokens.Space(2)}})
	hrp_logo := inputs.NewAvatar("hrp-logo", "")
	catalog.ApplyVariant(hrp_logo, "Avatar", "Rounded")
	hrp_logo.Icon = "hub"
	hrp_logo.SetSize(36)
	hrp_nav.AddChild(hrp_logo)
	hrp_brand := inputs.NewLabel("hrp-brand", "Northwind People")
	hrp_brand.Typography = theme.UITextStyleTitle
	hrp_nav.AddChild(hrp_brand)
	hrp_nav_spacer := inputs.NewSpacer("hrp-nav-spacer")
	hrp_nav.AddChild(hrp_nav_spacer)
	hrp_search := inputs.NewTextInput("hrp-search")
	hrp_search.SetLeadingIcon("search")
	hrp_search.SetPlaceholder("Filter direct reports")
	hrp_search.SetFixedSize(240, 0)
	hrp_nav.AddChild(hrp_search)
	hrp_me := inputs.NewAvatar("hrp-me", "")
	hrp_me.SetLabel("MO")
	hrp_me.SetSize(32)
	hrp_nav.AddChild(hrp_me)
	hrprofile.AddChild(hrp_nav)
	hrp_band := inputs.NewContainer("hrp-band")
	catalog.ApplyVariant(hrp_band, "Container", "Filled")
	hrp_band.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(6)))
	hrp_band.SetLayoutCrossAlign(core.AlignCenter)
	hrp_band.Fill = theme.ColorValue{Token: "Primary"}
	hrp_band.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(8), Top: theme.Active().Tokens.Space(6), Right: theme.Active().Tokens.Space(8), Bottom: theme.Active().Tokens.Space(6)}})
	hrp_photo := inputs.NewAvatar("hrp-photo", "")
	catalog.ApplyVariant(hrp_photo, "Avatar", "Circular")
	hrp_photo.SetLabel("MO")
	hrp_photo.SetSize(150)
	hrp_photo.Fill = theme.ColorValue{Token: "SurfaceHighest"}
	hrp_photo.TextColor = theme.ColorValue{Token: "Primary"}
	hrp_band.AddChild(hrp_photo)
	hrp_identity := inputs.NewContainer("hrp-identity")
	catalog.ApplyVariant(hrp_identity, "Container", "Plain")
	hrp_identity.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(1)))
	hrp_identity.SetStretch(1, 0)
	hrp_name := inputs.NewLabel("hrp-name", "Marisol Okafor")
	hrp_name.TextColor = theme.ColorValue{Token: "OnPrimary"}
	hrp_name.Typography = theme.UITextStyleTitle
	hrp_identity.AddChild(hrp_name)
	hrp_jobtitle := inputs.NewLabel("hrp-jobtitle", "Senior Product Designer")
	hrp_jobtitle.TextColor = theme.ColorValue{Token: "OnPrimary"}
	hrp_jobtitle.Typography = theme.UITextStyleSubtitle
	hrp_identity.AddChild(hrp_jobtitle)
	hrp_meta := inputs.NewLabel("hrp-meta", "Employee #1042  |  Design  |  Austin, TX")
	hrp_meta.TextColor = theme.ColorValue{Token: "OnPrimary"}
	hrp_identity.AddChild(hrp_meta)
	hrp_band.AddChild(hrp_identity)
	hrp_request := inputs.NewButton("hrp-request", "Request a Change")
	catalog.ApplyVariant(hrp_request, "Button", "Elevated")
	hrp_request.EndIconName = "expand_more"
	hrp_request.Menu = []menus.MenuItem{{Label: "Job Information", IconName: "description"}, {Label: "Compensation", IconName: "numbers"}, {Label: "Employment Status", IconName: "account_circle"}}
	hrp_band.AddChild(hrp_request)
	hrprofile.AddChild(hrp_band)
	hrp_body := inputs.NewContainer("hrp-body")
	catalog.ApplyVariant(hrp_body, "Container", "Plain")
	hrp_body.SetLayout(layout.NewHorizontalLayout(0))
	hrp_body.SetStretch(1, 1)
	hrp_rail := inputs.NewContainer("hrp-rail")
	catalog.ApplyVariant(hrp_rail, "Container", "Plain")
	hrp_rail.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	hrp_rail.OverflowY = inputs.OverflowAuto
	hrp_rail.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(6), Top: theme.Active().Tokens.Space(4), Right: theme.Active().Tokens.Space(4), Bottom: theme.Active().Tokens.Space(4)}})
	hrp_rail.SetFixedSize(320, 0)
	hrp_phone := inputs.NewLabel("hrp-phone", "(512) 555-0142")
	hrp_phone.IconName = "call"
	hrp_rail.AddChild(hrp_phone)
	hrp_email := inputs.NewLabel("hrp-email", "marisol.okafor@example.com")
	hrp_email.IconName = "mail"
	hrp_rail.AddChild(hrp_email)
	hrp_rail_sep1 := inputs.NewSeparator("hrp-rail-sep1")
	catalog.ApplyVariant(hrp_rail_sep1, "Separator", "FullWidth")
	hrp_rail.AddChild(hrp_rail_sep1)
	hrp_hired := inputs.NewLabel("hrp-hired", "Hired Mar 4, 2019")
	hrp_hired.IconName = "event"
	hrp_rail.AddChild(hrp_hired)
	hrp_tenure := inputs.NewLabel("hrp-tenure", "7 years, 8 months with the company")
	hrp_tenure.Typography = theme.UITextStyleCaption
	hrp_rail.AddChild(hrp_tenure)
	hrp_department := inputs.NewLabel("hrp-department", "Design")
	hrp_department.IconName = "corporate_fare"
	hrp_rail.AddChild(hrp_department)
	hrp_location := inputs.NewLabel("hrp-location", "Austin, TX")
	hrp_location.IconName = "location_on"
	hrp_rail.AddChild(hrp_location)
	hrp_rail_sep2 := inputs.NewSeparator("hrp-rail-sep2")
	catalog.ApplyVariant(hrp_rail_sep2, "Separator", "FullWidth")
	hrp_rail.AddChild(hrp_rail_sep2)
	hrp_reportsto_title := inputs.NewLabel("hrp-reportsto-title", "Reports to")
	hrp_reportsto_title.Typography = theme.UITextStyleOverline
	hrp_rail.AddChild(hrp_reportsto_title)
	hrp_manager := inputs.NewContainer("hrp-manager")
	catalog.ApplyVariant(hrp_manager, "Container", "Plain")
	hrp_manager.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(3)))
	hrp_manager.SetLayoutCrossAlign(core.AlignCenter)
	hrp_manager_avatar := inputs.NewAvatar("hrp-manager-avatar", "")
	hrp_manager_avatar.SetLabel("DR")
	hrp_manager_avatar.SetSize(40)
	hrp_manager.AddChild(hrp_manager_avatar)
	hrp_manager_text := inputs.NewContainer("hrp-manager-text")
	catalog.ApplyVariant(hrp_manager_text, "Container", "Plain")
	hrp_manager_text.SetLayout(layout.NewVerticalLayout(0))
	hrp_manager_name := inputs.NewLabel("hrp-manager-name", "Daniel Reyes")
	hrp_manager_text.AddChild(hrp_manager_name)
	hrp_manager_title := inputs.NewLabel("hrp-manager-title", "VP of Design")
	hrp_manager_title.Typography = theme.UITextStyleCaption
	hrp_manager_text.AddChild(hrp_manager_title)
	hrp_manager.AddChild(hrp_manager_text)
	hrp_rail.AddChild(hrp_manager)
	hrp_reports_title := inputs.NewLabel("hrp-reports-title", "Direct reports")
	hrp_reports_title.Typography = theme.UITextStyleOverline
	hrp_rail.AddChild(hrp_reports_title)
	hrp_reports := inputs.NewList("hrp-reports")
	hrp_reports.SetFixedSize(0, 208)
	hrp_rail.AddChild(hrp_reports)
	hrp_reports_email := inputs.NewLabel("hrp-reports-email", "Select a report to see their title and email")
	hrp_reports_email.Typography = theme.UITextStyleCaption
	hrp_rail.AddChild(hrp_reports_email)
	hrp_body.AddChild(hrp_rail)
	hrp_tabs := inputs.NewTabView("hrp-tabs")
	hrp_tabs.SetStretch(1, 1)
	hrp_personal := inputs.NewContainer("hrp-personal")
	catalog.ApplyVariant(hrp_personal, "Container", "Plain")
	hrp_personal.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(4)))
	hrp_personal.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(4), Top: theme.Active().Tokens.Space(4), Right: theme.Active().Tokens.Space(6), Bottom: theme.Active().Tokens.Space(4)}})
	hrp_personal_card := inputs.NewCard("hrp-personal-card")
	catalog.ApplyVariant(hrp_personal_card, "Card", "Outlined")
	hrp_personal_card.SetHeadline("Basic Information")
	hrp_personal_fields := inputs.NewContainer("hrp-personal-fields")
	catalog.ApplyVariant(hrp_personal_fields, "Container", "Plain")
	hrp_personal_fields.SetLayout(layout.NewGridLayout(4, theme.Active().Tokens.Space(3), theme.Active().Tokens.Space(3)))
	hrp_pf_first_label := inputs.NewLabel("hrp-pf-first-label", "First name")
	hrp_pf_first_label.Typography = theme.UITextStyleCaption
	hrp_personal_fields.AddChild(hrp_pf_first_label)
	hrp_pf_last_label := inputs.NewLabel("hrp-pf-last-label", "Last name")
	hrp_pf_last_label.Typography = theme.UITextStyleCaption
	hrp_personal_fields.AddChild(hrp_pf_last_label)
	hrp_pf_birth_label := inputs.NewLabel("hrp-pf-birth-label", "Birth date")
	hrp_pf_birth_label.Typography = theme.UITextStyleCaption
	hrp_personal_fields.AddChild(hrp_pf_birth_label)
	hrp_pf_pronouns_label := inputs.NewLabel("hrp-pf-pronouns-label", "Pronouns")
	hrp_pf_pronouns_label.Typography = theme.UITextStyleCaption
	hrp_personal_fields.AddChild(hrp_pf_pronouns_label)
	hrp_pf_first := inputs.NewLabel("hrp-pf-first", "Marisol")
	hrp_personal_fields.AddChild(hrp_pf_first)
	hrp_pf_last := inputs.NewLabel("hrp-pf-last", "Okafor")
	hrp_personal_fields.AddChild(hrp_pf_last)
	hrp_pf_birth := inputs.NewLabel("hrp-pf-birth", "Jun 17, 1991")
	hrp_personal_fields.AddChild(hrp_pf_birth)
	hrp_pf_pronouns := inputs.NewLabel("hrp-pf-pronouns", "she / her")
	hrp_personal_fields.AddChild(hrp_pf_pronouns)
	hrp_personal_card.AddChild(hrp_personal_fields)
	hrp_personal.AddChild(hrp_personal_card)
	hrp_tabs.AddTab("Personal", hrp_personal)
	hrp_job := inputs.NewContainer("hrp-job")
	catalog.ApplyVariant(hrp_job, "Container", "Plain")
	hrp_job.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(4)))
	hrp_job.OverflowY = inputs.OverflowAuto
	hrp_job.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(4), Top: theme.Active().Tokens.Space(4), Right: theme.Active().Tokens.Space(6), Bottom: theme.Active().Tokens.Space(4)}})
	hrp_employment := inputs.NewContainer("hrp-employment")
	catalog.ApplyVariant(hrp_employment, "Container", "Outlined")
	hrp_employment.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	hrp_employment_head := inputs.NewContainer("hrp-employment-head")
	catalog.ApplyVariant(hrp_employment_head, "Container", "Plain")
	hrp_employment_head.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	hrp_employment_head.SetLayoutCrossAlign(core.AlignCenter)
	hrp_employment_title := inputs.NewLabel("hrp-employment-title", "Employment Status")
	hrp_employment_title.Typography = theme.UITextStyleTitle
	hrp_employment_title.IconName = "account_circle"
	hrp_employment_head.AddChild(hrp_employment_title)
	hrp_employment_spacer := inputs.NewSpacer("hrp-employment-spacer")
	hrp_employment_head.AddChild(hrp_employment_spacer)
	hrp_employment_add := inputs.NewButton("hrp-employment-add", "Add entry")
	catalog.ApplyVariant(hrp_employment_add, "Button", "Text")
	hrp_employment_add.SetIconName("add")
	hrp_employment_head.AddChild(hrp_employment_add)
	hrp_employment.AddChild(hrp_employment_head)
	hrp_employment_table := inputs.NewTable("hrp-employment-table")
	catalog.ApplyVariant(hrp_employment_table, "Tree", "Embedded")
	hrp_employment_table.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Effective Date", Sizing: inputs.ColumnFixed, Width: 160, CellType: "date", Field: "date"}, inputs.TreeColumn{Title: "Employment Status", Sizing: inputs.ColumnFixed, Width: 200, Field: "status"}, inputs.TreeColumn{Title: "Comments", Field: "comment"}})
	hrp_employment_table.Deletable = true
	hrp_employment_table.SetFixedSize(0, 160)
	hrp_employment.AddChild(hrp_employment_table)
	hrp_job.AddChild(hrp_employment)
	hrp_jobinfo := inputs.NewContainer("hrp-jobinfo")
	catalog.ApplyVariant(hrp_jobinfo, "Container", "Outlined")
	hrp_jobinfo.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	hrp_jobinfo_head := inputs.NewContainer("hrp-jobinfo-head")
	catalog.ApplyVariant(hrp_jobinfo_head, "Container", "Plain")
	hrp_jobinfo_head.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	hrp_jobinfo_head.SetLayoutCrossAlign(core.AlignCenter)
	hrp_jobinfo_title := inputs.NewLabel("hrp-jobinfo-title", "Job Information")
	hrp_jobinfo_title.Typography = theme.UITextStyleTitle
	hrp_jobinfo_title.IconName = "description"
	hrp_jobinfo_head.AddChild(hrp_jobinfo_title)
	hrp_jobinfo_spacer := inputs.NewSpacer("hrp-jobinfo-spacer")
	hrp_jobinfo_head.AddChild(hrp_jobinfo_spacer)
	hrp_jobinfo_add := inputs.NewButton("hrp-jobinfo-add", "Add entry")
	catalog.ApplyVariant(hrp_jobinfo_add, "Button", "Text")
	hrp_jobinfo_add.SetIconName("add")
	hrp_jobinfo_head.AddChild(hrp_jobinfo_add)
	hrp_jobinfo.AddChild(hrp_jobinfo_head)
	hrp_job_table := inputs.NewTable("hrp-job-table")
	catalog.ApplyVariant(hrp_job_table, "Tree", "Embedded")
	hrp_job_table.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Effective Date", Sizing: inputs.ColumnFixed, Width: 160, CellType: "date", Field: "date"}, inputs.TreeColumn{Title: "Location", Field: "location"}, inputs.TreeColumn{Title: "Department", Field: "department"}, inputs.TreeColumn{Title: "Job Title", Flex: 2, Field: "title"}, inputs.TreeColumn{Title: "Reports To", Field: "reports"}})
	hrp_job_table.Deletable = true
	hrp_job_table.SetFixedSize(0, 208)
	hrp_jobinfo.AddChild(hrp_job_table)
	hrp_job.AddChild(hrp_jobinfo)
	hrp_comp := inputs.NewContainer("hrp-comp")
	catalog.ApplyVariant(hrp_comp, "Container", "Outlined")
	hrp_comp.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	hrp_comp_head := inputs.NewContainer("hrp-comp-head")
	catalog.ApplyVariant(hrp_comp_head, "Container", "Plain")
	hrp_comp_head.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	hrp_comp_head.SetLayoutCrossAlign(core.AlignCenter)
	hrp_comp_title := inputs.NewLabel("hrp-comp-title", "Compensation")
	hrp_comp_title.Typography = theme.UITextStyleTitle
	hrp_comp_title.IconName = "numbers"
	hrp_comp_head.AddChild(hrp_comp_title)
	hrp_comp_spacer := inputs.NewSpacer("hrp-comp-spacer")
	hrp_comp_head.AddChild(hrp_comp_spacer)
	hrp_comp_add := inputs.NewButton("hrp-comp-add", "Add entry")
	catalog.ApplyVariant(hrp_comp_add, "Button", "Text")
	hrp_comp_add.SetIconName("add")
	hrp_comp_head.AddChild(hrp_comp_add)
	hrp_comp.AddChild(hrp_comp_head)
	hrp_comp_table := inputs.NewTable("hrp-comp-table")
	catalog.ApplyVariant(hrp_comp_table, "Tree", "Embedded")
	hrp_comp_table.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Effective Date", Sizing: inputs.ColumnFixed, Width: 160, CellType: "date", Field: "date"}, inputs.TreeColumn{Title: "Pay Rate", Field: "rate"}, inputs.TreeColumn{Title: "Pay Per", Field: "per"}, inputs.TreeColumn{Title: "Pay Type", Field: "type"}, inputs.TreeColumn{Title: "Change Reason", Flex: 2, Field: "reason"}})
	hrp_comp_table.Deletable = true
	hrp_comp_table.SetFixedSize(0, 208)
	hrp_comp.AddChild(hrp_comp_table)
	hrp_job.AddChild(hrp_comp)
	hrp_tabs.AddTab("Job", hrp_job)
	hrp_timeoff := inputs.NewContainer("hrp-timeoff")
	catalog.ApplyVariant(hrp_timeoff, "Container", "Plain")
	hrp_timeoff.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(4)))
	hrp_timeoff.OverflowY = inputs.OverflowAuto
	hrp_timeoff.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(4), Top: theme.Active().Tokens.Space(4), Right: theme.Active().Tokens.Space(6), Bottom: theme.Active().Tokens.Space(4)}})
	hrp_timeoff_head := inputs.NewContainer("hrp-timeoff-head")
	catalog.ApplyVariant(hrp_timeoff_head, "Container", "Plain")
	hrp_timeoff_head.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	hrp_timeoff_head.SetLayoutCrossAlign(core.AlignCenter)
	hrp_timeoff_title := inputs.NewLabel("hrp-timeoff-title", "Time Off")
	hrp_timeoff_title.Typography = theme.UITextStyleTitle
	hrp_timeoff_title.IconName = "calendar_month"
	hrp_timeoff_head.AddChild(hrp_timeoff_title)
	hrp_timeoff_spacer := inputs.NewSpacer("hrp-timeoff-spacer")
	hrp_timeoff_head.AddChild(hrp_timeoff_spacer)
	hrp_timeoff_request := inputs.NewButton("hrp-timeoff-request", "Request Time Off")
	catalog.ApplyVariant(hrp_timeoff_request, "Button", "Filled")
	hrp_timeoff_request.SetIconName("add")
	hrp_timeoff_head.AddChild(hrp_timeoff_request)
	hrp_timeoff.AddChild(hrp_timeoff_head)
	hrp_balances_section := inputs.NewContainer("hrp-balances-section")
	catalog.ApplyVariant(hrp_balances_section, "Container", "Outlined")
	hrp_balances_section.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	hrp_balances_title := inputs.NewLabel("hrp-balances-title", "Time Off Balances")
	hrp_balances_title.Typography = theme.UITextStyleTitle
	hrp_balances_title.IconName = "calendar_month"
	hrp_balances_section.AddChild(hrp_balances_title)
	hrp_balances := inputs.NewTable("hrp-balances")
	catalog.ApplyVariant(hrp_balances, "Tree", "Embedded")
	hrp_balances.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Policy", Field: "policy"}, inputs.TreeColumn{Title: "Available", Field: "left", Align: inputs.ColumnAlignRight}, inputs.TreeColumn{Title: "Accrued this year", Field: "accrued", Align: inputs.ColumnAlignRight}, inputs.TreeColumn{Title: "Used", Field: "used", Align: inputs.ColumnAlignRight}})
	hrp_balances.SetFixedSize(0, 160)
	hrp_balances_section.AddChild(hrp_balances)
	hrp_timeoff.AddChild(hrp_balances_section)
	hrp_upcoming_section := inputs.NewContainer("hrp-upcoming-section")
	catalog.ApplyVariant(hrp_upcoming_section, "Container", "Outlined")
	hrp_upcoming_section.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	hrp_upcoming_title := inputs.NewLabel("hrp-upcoming-title", "Upcoming Time Off")
	hrp_upcoming_title.Typography = theme.UITextStyleTitle
	hrp_upcoming_title.IconName = "event"
	hrp_upcoming_section.AddChild(hrp_upcoming_title)
	hrp_upcoming := inputs.NewTable("hrp-upcoming")
	catalog.ApplyVariant(hrp_upcoming, "Tree", "Embedded")
	hrp_upcoming.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Dates", Sizing: inputs.ColumnFixed, Width: 220, Field: "when"}, inputs.TreeColumn{Title: "Request", Field: "what"}, inputs.TreeColumn{Title: "Status", Field: "status", ValueIcons: []inputs.ValueIcon{inputs.ValueIcon{Value: "approved", Icon: "check_circle", Color: theme.ColorValue{Token: "Success"}}, inputs.ValueIcon{Value: "pending", Icon: "schedule", Color: theme.ColorValue{Token: "Warning"}}}}})
	hrp_upcoming.SetFixedSize(0, 168)
	hrp_upcoming_section.AddChild(hrp_upcoming)
	hrp_timeoff.AddChild(hrp_upcoming_section)
	hrp_history_section := inputs.NewContainer("hrp-history-section")
	catalog.ApplyVariant(hrp_history_section, "Container", "Outlined")
	hrp_history_section.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	hrp_history_head := inputs.NewContainer("hrp-history-head")
	catalog.ApplyVariant(hrp_history_head, "Container", "Plain")
	hrp_history_head.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	hrp_history_head.SetLayoutCrossAlign(core.AlignCenter)
	hrp_history_title := inputs.NewLabel("hrp-history-title", "Time Off History")
	hrp_history_title.Typography = theme.UITextStyleTitle
	hrp_history_title.IconName = "history"
	hrp_history_head.AddChild(hrp_history_title)
	hrp_history_spacer := inputs.NewSpacer("hrp-history-spacer")
	hrp_history_head.AddChild(hrp_history_spacer)
	hrp_year := inputs.NewComboBox("hrp-year", []string{"2026", "2025", "2024"})
	catalog.ApplyVariant(hrp_year, "ComboBox", "Outlined")
	hrp_year.SetLabel("Year")
	hrp_year.SetFixedSize(140, 0)
	hrp_history_head.AddChild(hrp_year)
	hrp_history_section.AddChild(hrp_history_head)
	hrp_leave_table := inputs.NewTable("hrp-leave-table")
	catalog.ApplyVariant(hrp_leave_table, "Tree", "Embedded")
	hrp_leave_table.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Date", Sizing: inputs.ColumnFixed, Width: 160, CellType: "date", Field: "date"}, inputs.TreeColumn{Title: "Type", Field: "type"}, inputs.TreeColumn{Title: "Days", Field: "days", Align: inputs.ColumnAlignRight}, inputs.TreeColumn{Title: "Status", Field: "status", ValueIcons: []inputs.ValueIcon{inputs.ValueIcon{Value: "approved", Icon: "check_circle", Color: theme.ColorValue{Token: "Success"}}, inputs.ValueIcon{Value: "pending", Icon: "schedule", Color: theme.ColorValue{Token: "Warning"}}, inputs.ValueIcon{Value: "denied", Icon: "cancel", Color: theme.ColorValue{Token: "Error"}}}}, inputs.TreeColumn{Title: "Note", Flex: 2, Field: "note"}})
	hrp_leave_table.SetFixedSize(0, 288)
	hrp_history_section.AddChild(hrp_leave_table)
	hrp_timeoff.AddChild(hrp_history_section)
	hrp_tabs.AddTab("Time Off", hrp_timeoff)
	hrp_documents := inputs.NewContainer("hrp-documents")
	catalog.ApplyVariant(hrp_documents, "Container", "Plain")
	hrp_documents.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	hrp_documents.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(4), Top: theme.Active().Tokens.Space(4), Right: theme.Active().Tokens.Space(6), Bottom: theme.Active().Tokens.Space(4)}})
	hrp_documents_empty := inputs.NewLabel("hrp-documents-empty", "No documents have been shared with this employee yet.")
	hrp_documents_empty.IconName = "folder_open"
	hrp_documents.AddChild(hrp_documents_empty)
	hrp_tabs.AddTab("Documents", hrp_documents)
	hrp_benefits := inputs.NewContainer("hrp-benefits")
	catalog.ApplyVariant(hrp_benefits, "Container", "Plain")
	hrp_benefits.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	hrp_benefits.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(4), Top: theme.Active().Tokens.Space(4), Right: theme.Active().Tokens.Space(6), Bottom: theme.Active().Tokens.Space(4)}})
	hrp_benefits_empty := inputs.NewLabel("hrp-benefits-empty", "Benefit enrollment opens on Jan 4.")
	hrp_benefits_empty.IconName = "favorite"
	hrp_benefits.AddChild(hrp_benefits_empty)
	hrp_tabs.AddTab("Benefits", hrp_benefits)
	hrp_training := inputs.NewContainer("hrp-training")
	catalog.ApplyVariant(hrp_training, "Container", "Plain")
	hrp_training.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	hrp_training.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(4), Top: theme.Active().Tokens.Space(4), Right: theme.Active().Tokens.Space(6), Bottom: theme.Active().Tokens.Space(4)}})
	hrp_training_empty := inputs.NewLabel("hrp-training-empty", "No training courses are assigned.")
	hrp_training_empty.IconName = "task"
	hrp_training.AddChild(hrp_training_empty)
	hrp_tabs.AddTab("Training", hrp_training)
	hrp_notes := inputs.NewContainer("hrp-notes")
	catalog.ApplyVariant(hrp_notes, "Container", "Plain")
	hrp_notes.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	hrp_notes.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(4), Top: theme.Active().Tokens.Space(4), Right: theme.Active().Tokens.Space(6), Bottom: theme.Active().Tokens.Space(4)}})
	hrp_notes_empty := inputs.NewLabel("hrp-notes-empty", "No notes yet.")
	hrp_notes_empty.IconName = "description"
	hrp_notes.AddChild(hrp_notes_empty)
	hrp_tabs.AddTab("Notes", hrp_notes)
	hrp_body.AddChild(hrp_tabs)
	hrprofile.AddChild(hrp_body)

	// Wires
	hrp_search.SubscribeChanged(func(v string) { hrprofile.filterReports(v) })
	hrp_reports.SubscribeRowClicked(func(v inputs.RowActivated) { hrprofile.selectReport(v) })
	hrp_employment_table.SubscribeRowsChanged(func(v inputs.RowsChanged) { hrprofile.rowsChanged("employment", v) })
	hrp_job_table.SubscribeRowsChanged(func(v inputs.RowsChanged) { hrprofile.rowsChanged("job", v) })
	hrp_comp_table.SubscribeRowsChanged(func(v inputs.RowsChanged) { hrprofile.rowsChanged("comp", v) })
	hrp_employment_add.SubscribeClicked(func() { hrprofile.addEntry("employment") })
	hrp_jobinfo_add.SubscribeClicked(func() { hrprofile.addEntry("job") })
	hrp_comp_add.SubscribeClicked(func() { hrprofile.addEntry("comp") })
	hrp_timeoff_request.SubscribeClicked(func() { hrprofile.requestTimeOff() })
	hrp_year.SubscribeChanged(func(v inputs.ComboChangeEvent) { hrprofile.filterYear(v) })

	// Data
	hrprofile.bindData()
}

// Data bindings — authored in the designer's Configure data wizard. Each Dataset binds a
// widget (its Target) to a query; the binding runtime reads these to wire it.
var HrprofileEmploymenttableDataset = models.Dataset{
	Name:       "employmenttable",
	Target:     "hrp-employment-table",
	SourceFunc: &models.FuncSource{Recv: "Hrprofile", Name: "EmploymentSource"},
}

var HrprofileJobtableDataset = models.Dataset{
	Name:       "jobtable",
	Target:     "hrp-job-table",
	SourceFunc: &models.FuncSource{Recv: "Hrprofile", Name: "JobSource"},
}

var HrprofileComptableDataset = models.Dataset{
	Name:       "comptable",
	Target:     "hrp-comp-table",
	SourceFunc: &models.FuncSource{Recv: "Hrprofile", Name: "CompSource"},
}

var HrprofileLeavetableDataset = models.Dataset{
	Name:       "leavetable",
	Target:     "hrp-leave-table",
	SourceFunc: &models.FuncSource{Recv: "Hrprofile", Name: "LeaveSource"},
}

var HrprofileUpcomingDataset = models.Dataset{
	Name:       "upcoming",
	Target:     "hrp-upcoming",
	SourceFunc: &models.FuncSource{Recv: "Hrprofile", Name: "UpcomingSource"},
}

var HrprofileReportsDataset = models.Dataset{
	Name:       "reports",
	Target:     "hrp-reports",
	SourceFunc: &models.FuncSource{Recv: "Hrprofile", Name: "ReportsSource"},
}

var HrprofileBalancesDataset = models.Dataset{
	Name:       "balances",
	Target:     "hrp-balances",
	SourceFunc: &models.FuncSource{Recv: "Hrprofile", Name: "BalancesSource"},
}

// bindData wires this page's datasets to their widgets — generated from
// the Configure data wizard; re-generated on every save.
func (hrprofile *Hrprofile) bindData() {
	hrp_employment_table, _ := core.FindByID(hrprofile, "hrp-employment-table").(*inputs.Tree)
	hrp_job_table, _ := core.FindByID(hrprofile, "hrp-job-table").(*inputs.Tree)
	hrp_comp_table, _ := core.FindByID(hrprofile, "hrp-comp-table").(*inputs.Tree)
	hrp_leave_table, _ := core.FindByID(hrprofile, "hrp-leave-table").(*inputs.Tree)
	hrp_upcoming, _ := core.FindByID(hrprofile, "hrp-upcoming").(*inputs.Tree)
	hrp_reports, _ := core.FindByID(hrprofile, "hrp-reports").(*inputs.Tree)
	hrp_balances, _ := core.FindByID(hrprofile, "hrp-balances").(*inputs.Tree)

	// hrp-employment-table ← HrprofileEmploymenttableDataset
	hrp_employment_table.SetSource(hrprofile.EmploymentSource())

	// hrp-job-table ← HrprofileJobtableDataset
	hrp_job_table.SetSource(hrprofile.JobSource())

	// hrp-comp-table ← HrprofileComptableDataset
	hrp_comp_table.SetSource(hrprofile.CompSource())

	// hrp-leave-table ← HrprofileLeavetableDataset
	hrp_leave_table.SetSource(hrprofile.LeaveSource())

	// hrp-upcoming ← HrprofileUpcomingDataset
	hrp_upcoming.SetSource(hrprofile.UpcomingSource())

	// hrp-reports ← HrprofileReportsDataset
	hrp_reports.SetSource(hrprofile.ReportsSource())

	// hrp-balances ← HrprofileBalancesDataset
	hrp_balances.SetSource(hrprofile.BalancesSource())
}
