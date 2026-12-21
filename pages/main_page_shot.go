//go:build shots

package pages

import (
	"os"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// MainPageShot is garnish's own window as a signed-in person sees it: the
// AppShell in its Rail chrome, the project switcher at the head of the rail,
// the "Ask Garnish…" search in the header bar beside it, the avatar at the
// bar's end, and no second bar above.
//
// The shot never touches the developer's real settings. The signed-in state
// is set directly on the tree — the auth gate hidden, the shell shown — so
// nothing calls appsettings.Save; and while the pages build, the config
// directory is pointed at a scratch one, so their construction-time reads see
// an empty configuration, not the developer's server and keys.
func MainPageShot() core.Widget {
	scratch, err := os.MkdirTemp("", "garnish-main-shot-")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(scratch)
	for _, name := range []string{"XDG_CONFIG_HOME", "HOME", "APPDATA"} {
		prev, had := os.LookupEnv(name)
		os.Setenv(name, scratch)
		defer func() {
			if had {
				os.Setenv(name, prev)
			} else {
				os.Unsetenv(name)
			}
		}()
	}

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
