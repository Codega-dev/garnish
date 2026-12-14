// Edit this file visually:
//
//	GARNISH_OPEN=pages/main_page.glimmer.go go run ./cmd/garnish
package pages

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (mainPage *MainPage) Build() {
	mainPage.SetLayout(layout.NewVerticalLayout(0))
	Alert1 := inputs.NewNotificationList("Alert1")
	catalog.ApplyVariant(Alert1, "NotificationList", "Stack")
	Alert1.MaxVisible = 1
	Alert1.Open = false
	mainPage.AddChild(Alert1)
	auth_gate := inputs.NewContainer("auth-gate")
	auth_gate.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	auth_gate.SetStretch(1, 1)
	auth := NewAuthGate()
	auth_gate.AddChild(auth)
	mainPage.AddChild(auth_gate)
	main_rail := inputs.NewTabView("main-rail")
	main_rail.SetVisible(false)
	main_rail.RailWidth = 80
	main_rail.Vertical = true
	main_rail.IconOnly = true
	main_rail.NavRail = true
	designer := NewDesigner()
	main_rail.AddTab("Designer", designer)
	main_rail.SetTabIconByName(0, "design_services")
	designs := NewDesigns()
	main_rail.AddTab("Designs", designs)
	main_rail.SetTabIconByName(1, "view_module")
	uml := NewUml()
	main_rail.AddTab("UML", uml)
	main_rail.SetTabIconByName(2, "account_tree")
	files := NewFiles()
	main_rail.AddTab("Editor", files)
	main_rail.SetTabIconByName(3, "edit")
	settings := NewSettings()
	main_rail.AddTab("Settings", settings)
	main_rail.SetTabIconByName(4, "settings")
	theme_page := NewThemePage()
	main_rail.AddTab("Theme", theme_page)
	main_rail.SetTabIconByName(5, "palette")
	wiki := NewWiki()
	main_rail.AddTab("Wiki", wiki)
	main_rail.SetTabIconByName(6, "person")
	Container1 := inputs.NewContainer("Container1")
	catalog.ApplyVariant(Container1, "Container", "Plain")
	Container1.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	Bugs2 := core.NewBaseWidget("Bugs2")
	Bugs2.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	Bugs2.SetStretch(1, 1)
	Bugs1 := core.NewBaseWidget("Bugs1")
	Bugs1.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	Bugs1.SetStretch(1, 1)
	tickets := NewTickets()
	Bugs1.AddChild(tickets)
	Bugs2.AddChild(Bugs1)
	Container1.AddChild(Bugs2)
	main_rail.AddTab("Tickets", Container1)
	main_rail.SetTabIconByName(7, "bug_report")
	Container3 := inputs.NewContainer("Container3")
	catalog.ApplyVariant(Container3, "Container", "Plain")
	Container3.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	board := NewBoard()
	Container3.AddChild(board)
	main_rail.AddTab("Board", Container3)
	main_rail.SetTabIconByName(8, "view_kanban")
	Container2 := inputs.NewContainer("Container2")
	catalog.ApplyVariant(Container2, "Container", "Plain")
	Container2.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	plugins := NewPlugins()
	Container2.AddChild(plugins)
	main_rail.AddTab("", Container2)
	main_rail.SetTabIconByName(9, "extension")
	objectives := NewObjectives()
	main_rail.AddTab("Objectives", objectives)
	main_rail.SetTabIconByName(10, "flag")
	training := NewTraining()
	main_rail.AddTab("Models", training)
	main_rail.SetTabIconByName(11, "check_circle")
	gpu_queue := NewGpuQueue()
	main_rail.AddTab("GPU", gpu_queue)
	main_rail.SetTabIconByName(12, "dashboard")
	review := NewModels()
	main_rail.AddTab("Review", review)
	main_rail.SetTabIconByName(13, "visibility")
	workflow := NewWorkflow()
	main_rail.AddTab("Workflow", workflow)
	main_rail.SetTabIconByName(14, "account_tree")
	templates := NewTemplates()
	main_rail.AddTab("Templates", templates)
	main_rail.SetTabIconByName(15, "content_copy")
	data_browser := NewDataBrowser()
	main_rail.AddTab("Data", data_browser)
	main_rail.SetTabIconByName(16, "dashboard")
	main_rail.AddSpacer()
	main_rail.AddActionTab("Voice", nil)
	main_rail.SetTabIconByName(18, "mic")
	main_rail.AddMenuAction("", nil)
	main_rail.SetTabIconByName(19, "menu")
	mainPage.AddChild(main_rail)
	main_status := inputs.NewLabel("main-status", "")
	mainPage.AddChild(main_status)
	voice_toasts := inputs.NewNotificationList("voice-toasts")
	catalog.ApplyVariant(voice_toasts, "NotificationList", "Toasts")
	voice_toasts.MaxVisible = 1
	mainPage.AddChild(voice_toasts)

	// Wires
	voice_toasts.SubscribeActionTapped(func(v inputs.RowActivated) { mainPage.voiceToastTapped(v) })
}
