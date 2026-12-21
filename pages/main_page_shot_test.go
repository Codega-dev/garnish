//go:build shots

package pages

import (
	"os"
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// MainPageShot shows the signed-in window without touching the real config
// directory: the environment it redirects comes back, and the shell is up
// with its gate down.
func TestMainPageShotIsSignedInAndLeavesTheEnvironmentAlone(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "/xdg-before")
	t.Setenv("HOME", "/home-before")
	t.Setenv("APPDATA", "/appdata-before")

	mp := MainPageShot()
	t.Cleanup(func() { core.FireUnmount(mp) })

	for name, want := range map[string]string{"XDG_CONFIG_HOME": "/xdg-before", "HOME": "/home-before", "APPDATA": "/appdata-before"} {
		if got := os.Getenv(name); got != want {
			t.Errorf("%s = %q after the shot, want %q restored", name, got, want)
		}
	}
	shell, _ := core.FindByID(mp, "main-shell").(*inputs.AppShell)
	if shell == nil || !shell.IsVisible() {
		t.Fatal("the shot's shell is not shown")
	}
	if gate, _ := core.FindByID(mp, "auth-gate").(*inputs.Container); gate == nil || gate.IsVisible() {
		t.Error("the sign-in gate is up in the signed-in shot")
	}
	if btn, _ := core.FindByID(mp, topBarAvatarID).(*inputs.Button); btn == nil || !btn.IsVisible() {
		t.Error("the avatar is not shown at the end of the bar")
	}
}
