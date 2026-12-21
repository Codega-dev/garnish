package pages

// The legacy scaffold sources a pre-AppShell project held: a TabView rail,
// a TabView with top tabs and a temporary Drawer over a StackedWidget. They
// exist only so the migration tests start from exactly what an old project
// saved.

const legacyRailSrc = `// main_widget.glimmer.go — the UI layout for the main page.
// Authored in the designer. The Build() method below is called by the
// garnish generator and should not be edited by hand.

package pages

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

// Build installs the side-rail shell: an icon-only left nav rail hosting
// the app's pages. To re-skin, swap this container for another MainWidget
// variant — the pages stay the same.
func (m *MainWidget) Build() {
	m.SetLayout(layout.NewVerticalLayout(0))
	alert := inputs.NewNotificationList("main-alert")
	catalog.ApplyVariant(alert, "NotificationList", "Stack")
	alert.MaxVisible = 1
	alert.Open = false
	m.AddChild(alert)
	shell := inputs.NewTabView("main-shell")
	shell.RailWidth = 80
	shell.Vertical = true
	shell.IconOnly = true
	shell.NavRail = true
	home := inputs.NewContainer("home-page")
	home.SetLayout(layout.NewVerticalLayout(8))
	homeLabel := inputs.NewLabel("home-page-label", "Welcome to your new project")
	home.AddChild(homeLabel)
	shell.AddTab("Home", home)
	shell.SetTabIconByName(0, "home")
	settings := inputs.NewContainer("settings-page")
	settings.SetLayout(layout.NewVerticalLayout(8))
	settingsLabel := inputs.NewLabel("settings-page-label", "Edit pages/main_widget.glimmer.go to design your UI")
	settings.AddChild(settingsLabel)
	shell.AddTab("Settings", settings)
	shell.SetTabIconByName(1, "settings")
	shell.SetStretch(1, 1)
	m.AddChild(shell)
}
`

const legacyTopTabsSrc = `// main_widget.glimmer.go — the UI layout for the main page.
// Authored in the designer. The Build() method below is called by the
// garnish generator and should not be edited by hand.

package pages

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

// Build installs the top-tabs shell: a horizontal tab strip above the
// app's pages. To re-skin, swap this container for another MainWidget
// variant — the pages stay the same.
func (m *MainWidget) Build() {
	m.SetLayout(layout.NewVerticalLayout(0))
	alert := inputs.NewNotificationList("main-alert")
	catalog.ApplyVariant(alert, "NotificationList", "Stack")
	alert.MaxVisible = 1
	alert.Open = false
	m.AddChild(alert)
	shell := inputs.NewTabView("main-shell")
	shell.Emphasis = inputs.TabPrimary
	home := inputs.NewContainer("home-page")
	home.SetLayout(layout.NewVerticalLayout(8))
	homeLabel := inputs.NewLabel("home-page-label", "Welcome to your new project")
	home.AddChild(homeLabel)
	shell.AddTab("Home", home)
	shell.SetTabIconByName(0, "home")
	settings := inputs.NewContainer("settings-page")
	settings.SetLayout(layout.NewVerticalLayout(8))
	settingsLabel := inputs.NewLabel("settings-page-label", "Edit pages/main_widget.glimmer.go to design your UI")
	settings.AddChild(settingsLabel)
	shell.AddTab("Settings", settings)
	shell.SetTabIconByName(1, "settings")
	shell.SetStretch(1, 1)
	m.AddChild(shell)
}
`

const legacyDrawerSrc = `// main_widget.glimmer.go — the UI layout for the main page.
// Authored in the designer. The Build() method below is called by the
// garnish generator and should not be edited by hand.

package pages

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build installs the drawer shell: a top bar with a hamburger button over
// the app's pages, navigated from a temporary drawer. To re-skin, swap this
// container for another MainWidget variant — the pages stay the same.
func (m *MainWidget) Build() {
	m.SetLayout(layout.NewVerticalLayout(0))
	alert := inputs.NewNotificationList("main-alert")
	catalog.ApplyVariant(alert, "NotificationList", "Stack")
	alert.MaxVisible = 1
	alert.Open = false
	m.AddChild(alert)
	bar := inputs.NewContainer("main-bar")
	bar.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	menu := inputs.NewButton("main-menu", "")
	catalog.ApplyVariant(menu, "Button", "Icon")
	menu.SetStartIcon("menu")
	menu.Tooltip = "Menu"
	bar.AddChild(menu)
	title := inputs.NewLabel("main-title", "My Project")
	bar.AddChild(title)
	m.AddChild(bar)

	stack := inputs.NewStackedWidget("main-stack")
	home := inputs.NewContainer("home-page")
	home.SetLayout(layout.NewVerticalLayout(8))
	homeLabel := inputs.NewLabel("home-page-label", "Welcome to your new project")
	home.AddChild(homeLabel)
	stack.AddChild(home)
	settings := inputs.NewContainer("settings-page")
	settings.SetLayout(layout.NewVerticalLayout(8))
	settingsLabel := inputs.NewLabel("settings-page-label", "Edit pages/main_widget.glimmer.go to design your UI")
	settings.AddChild(settingsLabel)
	stack.AddChild(settings)
	stack.SetStretch(1, 1)
	m.AddChild(stack)

	drawer := inputs.NewDrawer("main-drawer")
	drawer.Anchor = inputs.DrawerLeft
	drawer.Variant = inputs.DrawerTemporary
	drawer.Size = 240
	nav := inputs.NewContainer("main-nav")
	nav.SetLayout(layout.NewVerticalLayout(4))
	homeBtn := inputs.NewButton("main-nav-0", "Home")
	catalog.ApplyVariant(homeBtn, "Button", "Text")
	homeBtn.SetStartIcon("home")
	homeBtn.SubscribeClicked(func() { stack.Select(0); drawer.Open = false })
	nav.AddChild(homeBtn)
	settingsBtn := inputs.NewButton("main-nav-1", "Settings")
	catalog.ApplyVariant(settingsBtn, "Button", "Text")
	settingsBtn.SetStartIcon("settings")
	settingsBtn.SubscribeClicked(func() { stack.Select(1); drawer.Open = false })
	nav.AddChild(settingsBtn)
	drawer.AddChild(nav)
	m.AddChild(drawer)

	menu.SubscribeClicked(func() { drawer.Toggle() })
}
`

const legacySidebarSrc = `// main_widget.glimmer.go — the UI layout for the main page.
// Authored in the designer. The Build() method below is called by the
// garnish generator and should not be edited by hand.

package pages

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build installs the sidebar shell: an always-visible labeled left sidebar
// beside the app's pages. To re-skin, swap this container for another
// MainWidget variant — the pages stay the same.
func (m *MainWidget) Build() {
	m.SetLayout(layout.NewHorizontalLayout(0))
	stack := inputs.NewStackedWidget("main-stack")
	home := inputs.NewContainer("home-page")
	home.SetLayout(layout.NewVerticalLayout(8))
	homeLabel := inputs.NewLabel("home-page-label", "Welcome to your new project")
	home.AddChild(homeLabel)
	stack.AddChild(home)
	settings := inputs.NewContainer("settings-page")
	settings.SetLayout(layout.NewVerticalLayout(8))
	settingsLabel := inputs.NewLabel("settings-page-label", "Edit pages/main_widget.glimmer.go to design your UI")
	settings.AddChild(settingsLabel)
	stack.AddChild(settings)

	drawer := inputs.NewDrawer("main-drawer")
	drawer.Anchor = inputs.DrawerLeft
	drawer.Variant = inputs.DrawerPermanent
	drawer.Open = true
	drawer.Size = 240
	side := inputs.NewContainer("main-side")
	side.SetLayout(layout.NewVerticalLayout(8))
	alert := inputs.NewNotificationList("main-alert")
	catalog.ApplyVariant(alert, "NotificationList", "Stack")
	alert.MaxVisible = 1
	alert.Open = false
	side.AddChild(alert)
	header := inputs.NewContainer("main-side-header")
	header.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	title := inputs.NewLabel("main-title", "My Project")
	header.AddChild(title)
	side.AddChild(header)
	nav := inputs.NewContainer("main-nav")
	nav.SetLayout(layout.NewVerticalLayout(4))
	homeBtn := inputs.NewButton("main-nav-0", "Home")
	catalog.ApplyVariant(homeBtn, "Button", "Text")
	homeBtn.SetStartIcon("home")
	homeBtn.SubscribeClicked(func() { stack.Select(0) })
	nav.AddChild(homeBtn)
	settingsBtn := inputs.NewButton("main-nav-1", "Settings")
	catalog.ApplyVariant(settingsBtn, "Button", "Text")
	settingsBtn.SetStartIcon("settings")
	settingsBtn.SubscribeClicked(func() { stack.Select(1) })
	nav.AddChild(settingsBtn)
	side.AddChild(nav)
	drawer.AddChild(side)
	m.AddChild(drawer)

	stack.SetStretch(1, 1)
	m.AddChild(stack)
}
`
