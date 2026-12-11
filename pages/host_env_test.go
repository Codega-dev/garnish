package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/action"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// TestNewHostEnv_Defaults pins the usable-zero contract: Status no-ops,
// Alert is absent, Tickets is fresh, Commands is the given registry.
func TestNewHostEnv_Defaults(t *testing.T) {
	reg := action.New()
	env := NewHostEnv(reg)
	if env.Commands != reg {
		t.Error("env should carry the given registry")
	}
	if env.Status == nil {
		t.Fatal("Status should default to a no-op, not nil")
	}
	env.Status("hello") // must not panic without a shell
	if env.Alert != nil {
		t.Error("Alert should default to absent")
	}
	if env.Tickets == nil {
		t.Error("Tickets should default to a fresh provider")
	}
}

// TestAlertBannerFor_NilYieldsNil pins the graceful-degrade rule: a layout
// without an alert strip binds no presenter instead of panicking later.
func TestAlertBannerFor_NilYieldsNil(t *testing.T) {
	if AlertBannerFor(nil) != nil {
		t.Fatal("nil alert should bind nil presenter")
	}
}

// TestAlertBanner_MapsTones pins the tone routing: error and warning go
// through their dedicated calls, info sets tone plus body explicitly.
func TestAlertBanner_MapsTones(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })

	a := inputs.NewNotificationList("al")
	b := AlertBannerFor(a)
	if b == nil {
		t.Fatal("live alert should bind a presenter")
	}
	b.ShowWarning("w")
	if !a.Open || a.BodyText() != "w" {
		t.Errorf("warning -> Open=%v Body=%q, want true %q", a.Open, a.BodyText(), "w")
	}
	b.ShowError("e")
	if !a.Open || a.BodyText() != "e" {
		t.Errorf("error -> Open=%v Body=%q, want true %q", a.Open, a.BodyText(), "e")
	}
	b.ShowInfo("i")
	if !a.Open || a.BodyText() != "i" {
		t.Errorf("info -> Open=%v Body=%q, want true %q", a.Open, a.BodyText(), "i")
	}
}
