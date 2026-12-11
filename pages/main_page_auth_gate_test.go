package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// TestMainPageDeclaresAuthGate pins Plan 909.8: the sign-in gate is
// declared in the Build (main_page.glimmer.go's auth-gate slot) instead of
// being mounted from wireAuthGate, and wiring the completion hook never
// mounts a second gate.
func TestMainPageDeclaresAuthGate(t *testing.T) {
	theme.SetTheme(themes.Light())
	s := newTestShell(t)

	slot, ok := core.FindByID(s, "auth-gate").(*inputs.Container)
	if !ok || slot == nil {
		t.Fatal("auth-gate slot not found in Build")
	}
	kids := slot.Children()
	if len(kids) != 1 {
		t.Fatalf("auth-gate children = %d, want exactly one (the declared gate)", len(kids))
	}
	gate, ok := kids[0].(*AuthPage)
	if !ok || gate == nil {
		t.Fatalf("auth-gate child is %T, want *AuthPage", kids[0])
	}
	if gate.onAuthed == nil {
		t.Fatal("declared gate's onAuthed hook is nil; wireAuthGate did not wire it")
	}
	if !slot.IsVisible() {
		t.Error("unsigned in: auth-gate slot should be visible")
	}
	if rail, ok := core.FindByID(s, "main-rail").(*inputs.TabView); !ok || rail == nil {
		t.Fatal("main-rail not found in shell")
	} else if rail.IsVisible() {
		t.Error("unsigned in: main-rail should be hidden")
	}

	// The hook drives refreshAuthGate; firing it must not mount a second gate.
	gate.onAuthed()
	gate.onAuthed()
	if kids := slot.Children(); len(kids) != 1 {
		t.Fatalf("after onAuthed, auth-gate children = %d, want still exactly one", len(kids))
	}
}
