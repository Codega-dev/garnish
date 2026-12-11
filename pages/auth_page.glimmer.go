package pages

import (
	"example.com/garnish/app/server/authconn"
	"github.com/ricochet2200/glimmer/catalog"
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

// syncExtraSignInButtons reconciles the runtime sign-in buttons that follow
// the primary one: one per OIDC connection beyond the first, carrying the
// connection's own id (auth-signin-<name>) and display label. Connection
// names arrive from /auth/connections at run time, so no static declaration
// can name them — this strip is data-driven by construction and stays a
// code-owned path beside the Build wires above.
//
// hand-compose: dynamic one button per OIDC connection beyond the first, IDs
// from server data 2026-11-03
//
// Every subscription it creates lives in this file, so pages/auth.go carries
// no signal plumbing; the buttons land before the static email note,
// preserving the order SetConnections has always produced.
func (authPage *AuthPage) syncExtraSignInButtons(oidc []authconn.Connection) {
	for _, b := range authPage.extraBtns {
		authPage.card.RemoveChild(b)
	}
	authPage.extraBtns = nil
	for i, c := range oidc {
		if i == 0 {
			continue
		}
		b := inputs.NewButton("auth-signin-"+c.Name, "Sign in with "+c.Display())
		catalog.ApplyVariant(b, "Button", "Outlined")
		b.SetFullWidth(true)
		name := c.Name
		b.SubscribeClicked(func() { authPage.startSignInFor(name) })
		if note := authPage.emailNote; note != nil {
			at := len(authPage.card.Children())
			for j, ch := range authPage.card.Children() {
				if ch == note {
					at = j
					break
				}
			}
			authPage.card.InsertChild(b, at)
		} else {
			authPage.card.AddChild(b)
		}
		authPage.extraBtns = append(authPage.extraBtns, b)
	}
}
