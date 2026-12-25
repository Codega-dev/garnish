package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestMainPage_ShellPageChangedGate pins the boot gate on the main-shell
// PageChanged wire: before wireSessionRestore has loaded the session,
// shellPageChanged must not reach the save path; once the gate is set it
// must. Observed through saveSessionHook, so the test never enables session
// persistence or touches a real session file.
func TestMainPage_ShellPageChangedGate(t *testing.T) {
	mp := &MainPage{BaseWidget: core.NewBaseWidget("mainPage")}
	mp.Build()
	saves := 0
	mp.saveSessionHook = func() { saves++ }

	mp.shellPageChanged(1)
	if saves != 0 {
		t.Fatalf("shellPageChanged before gate set reached save path %d time(s), want 0", saves)
	}

	shell, ok := core.FindByID(mp, "main-shell").(*inputs.AppShell)
	if !ok || shell == nil {
		t.Fatal("main-shell AppShell missing from built page")
	}
	shell.Select(1)
	if saves != 0 {
		t.Fatalf("main-shell page change before gate set reached save path %d time(s), want 0", saves)
	}

	mp.sessionRestored = true
	mp.shellPageChanged(2)
	if saves != 1 {
		t.Fatalf("shellPageChanged after gate set reached save path %d time(s), want 1", saves)
	}
	shell.Select(2)
	if saves != 2 {
		t.Fatalf("main-shell page change after gate set reached save path %d time(s), want 2", saves)
	}
}
