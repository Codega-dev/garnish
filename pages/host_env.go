package pages

import (
	"example.com/garnish/app/fontstore"
	"example.com/garnish/app/notify"
	"example.com/garnish/app/ticketcmd"
	"github.com/ricochet2200/glimmer/action"
	"github.com/ricochet2200/glimmer/inputs"
)

// HostEnv groups the app-level services MainPage builds once and threads
// into pages at Wire time: the action registry, the shell toast sink,
// the shell alert strip, the ambient ticket selection, and fonts. One
// struct instead of five parameters so the next service joins the struct,
// never every Wire signature. Zero value is usable: Notify no-ops, Alert is
// absent, Tickets is a fresh provider, Fonts nil.
type HostEnv struct {
	Commands *action.Registry
	Notify   notify.Func
	Alert    Alerter
	Tickets  *ticketcmd.Provider
	Fonts    *fontstore.Env
}

// NewHostEnv builds the service set around an action registry. Notify
// defaults to a no-op until the shell's toast slot is bound; Alert stays
// nil until the shell's alert strip is bound.
func NewHostEnv(commands *action.Registry) HostEnv {
	return HostEnv{
		Commands: commands,
		Notify:   notify.Func(nil),
		Tickets:  ticketcmd.NewProvider(),
	}
}

// Alerter presents shell-level alert messages on whatever strip the
// active shell reserves. Nil means no strip is bound — callers check
// before presenting, so a layout edit that drops the strip degrades
// gracefully instead of panicking.
type Alerter interface {
	ShowError(body string)
	ShowWarning(body string)
	ShowInfo(body string)
}

// alertBanner adapts a live *inputs.NotificationList to Alerter, mirroring
// the tone routing the build report needs: error and warning go through
// their dedicated surface-preserving calls, info sets the severity and
// body explicitly.
type alertBanner struct {
	alert *inputs.NotificationList
}

// AlertBannerFor binds the named alert widget, or nil when the layout
// carries no alert strip.
func AlertBannerFor(alert *inputs.NotificationList) Alerter {
	if alert == nil {
		return nil
	}
	return alertBanner{alert: alert}
}

func (a alertBanner) ShowError(body string)   { a.alert.ShowError(body) }
func (a alertBanner) ShowWarning(body string) { a.alert.ShowWarning(body) }
func (a alertBanner) ShowInfo(body string) {
	a.alert.SetSeverity(inputs.NoticeInfo)
	a.alert.SetBody(body)
	a.alert.Show()
}
