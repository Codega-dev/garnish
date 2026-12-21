//go:build shots

package pages

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// MainPageShot is garnish's own window as a signed-in person sees it: the
// AppShell in its Rail chrome, the project switcher at the head of the rail,
// the "Ask Garnish…" search in the header bar beside it, the avatar at the
// bar's end, and no second bar above.
//
// The shot never touches the developer's real settings. The signed-in state
// is set directly on the tree — the auth gate hidden, the shell shown — and
// only Build runs, not newMainPage, so nothing calls appsettings.Load or Save.
func MainPageShot() core.Widget {
	mp := &MainPage{BaseWidget: core.NewBaseWidget("mainPage")}
	mp.Build()
	mp.SetStretch(1, 1) // the window fills the canvas
	mp.shell, _ = core.FindByID(mp, "main-shell").(*inputs.AppShell)
	if gate, ok := core.FindByID(mp, "auth-gate").(*inputs.Container); ok {
		gate.SetVisible(false)
	}
	mp.shell.SetVisible(true)
	mp.wireTopBar()
	mp.wireProjectMenu()
	mp.refreshTopBarProject("/home/dev/garnish")
	mp.applyBarIdentity("Rick Sample")
	return mp
}
