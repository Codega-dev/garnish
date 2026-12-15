package pages

import (
	"example.com/garnish/app/databinding"
	"example.com/garnish/app/models"
	"example.com/garnish/app/server/gqlsource"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (authPage *AuthPage) Build() {
	authPage.SetStyle(&render.Style{BackgroundColorToken: "token:Theme/SurfaceDim"})
	auth_card := inputs.NewContainer("auth-card")
	auth_card.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitLoose)))
	auth_card.SetFixedSize(320, 0)
	auth_title := inputs.NewLabel("auth-title", "Sign in to omni")
	auth_title.Typography = theme.UITextStyleHeadline
	auth_card.AddChild(auth_title)
	auth_subtitle := inputs.NewLabel("auth-subtitle", "Use your Google account to continue.")
	auth_card.AddChild(auth_subtitle)
	auth_signin := inputs.NewButton("auth-signin", "Sign in with Google")
	catalog.ApplyVariant(auth_signin, "Button", "Filled")
	auth_signin.SetFullWidth(true)
	auth_card.AddChild(auth_signin)
	auth_offline := inputs.NewButton("auth-offline", "Use offline")
	catalog.ApplyVariant(auth_offline, "Button", "Text")
	auth_offline.SetFullWidth(true)
	auth_card.AddChild(auth_offline)
	auth_status := inputs.NewNotificationList("auth-status")
	catalog.ApplyVariant(auth_status, "NotificationList", "Stack")
	auth_status.MaxVisible = 1
	auth_card.AddChild(auth_status)
	auth_extra_signin := inputs.NewContainer("auth-extra-signin")
	catalog.ApplyVariant(auth_extra_signin, "Container", "Plain")
	auth_extra_signin.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitLoose)))
	auth_extra_signin.SetVisible(false)
	auth_extra_signin_button := inputs.NewButton("auth-extra-signin-button", "Sign in with …")
	catalog.ApplyVariant(auth_extra_signin_button, "Button", "Outlined")
	auth_extra_signin_button.SetFullWidth(true)
	auth_extra_signin.AddChild(auth_extra_signin_button)
	auth_card.AddChild(auth_extra_signin)
	auth_email_note := inputs.NewLabel("auth-email-note", "You can also sign in with an email passcode.")
	auth_email_note.SetVisible(false)
	auth_email_note.Typography = theme.UITextStyleLabel
	auth_card.AddChild(auth_email_note)
	authPage.AddChild(auth_card)

	// Wires
	auth_signin.SubscribeClicked(func() { authPage.onPrimarySignIn() })
	auth_offline.SubscribeClicked(func() { authPage.useOffline() })

	// Data
	authPage.bindData()
}

// Data bindings — authored in the designer's Configure data wizard. Each Dataset binds a
// widget (its Target) to a query; the binding runtime reads these to wire it.
var AuthPageExtraSignInDataset = models.Dataset{
	Name:       "extraSignIn",
	Target:     "auth-extra-signin",
	SourceFunc: &models.FuncSource{Recv: "AuthPage", Name: "ExtraSignInSource"},
	ItemBindings: []models.RecordFieldBinding{
		{Target: "auth-extra-signin-button", Column: "label", Field: "Text"},
	},
	ItemWires: []models.ItemWire{
		{Sender: "auth-extra-signin-button", Signal: "Clicked", Method: "startSignInFor", PassKey: true},
	},
}

// bindData wires this page's datasets to their widgets — generated from
// the Configure data wizard; re-generated on every save.
func (authPage *AuthPage) bindData() {
	auth_extra_signin, _ := core.FindByID(authPage, "auth-extra-signin").(*inputs.Container)

	// auth-extra-signin ← AuthPageExtraSignInDataset
	auth_extra_signin.SetSource(authPage.ExtraSignInSource(), func() (core.Widget, func(data.Row)) {
		auth_extra_signin_button := inputs.NewButton("auth-extra-signin-button", "Sign in with …")
		catalog.ApplyVariant(auth_extra_signin_button, "Button", "Outlined")
		auth_extra_signin_button.SetFullWidth(true)
		var rowData data.Row
		auth_extra_signin_button.SubscribeClicked(func() { authPage.startSignInFor(string(rowData.Key)) })
		innerUpdate := func(r data.Row) {
			databinding.SetWidgetField(auth_extra_signin_button, "Button", "Text", databinding.AsString(gqlsource.RecordValue(r.Record, "label")))
		}
		return auth_extra_signin_button, func(r data.Row) { rowData = r; innerUpdate(r) }
	})
}
