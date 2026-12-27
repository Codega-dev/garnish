package pages

import (
	"context"
	"testing"

	"example.com/garnish/app/appsettings"
	"github.com/ricochet2200/glimmer/action"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/inputs"
)

// mainShellPageSpecs are the seventeen pages main-shell holds, in order,
// with the destination title and icon each carries. Design work lives in
// the Designer, so there is no Designs destination.
var mainShellPageSpecs = []struct{ id, title, icon string }{
	{"designer", "Designer", "design_services"},
	{"uml", "UML", "account_tree"},
	{"files", "Editor", "edit"},
	{"settings", "Settings", "settings"},
	{"theme-page", "Theme", "palette"},
	{"wiki", "Wiki", "person"},
	{"tickets", "Tickets", "bug_report"},
	{"board", "Board", "view_kanban"},
	{"plugins", "Plugins", "extension"},
	{"objectives", "Objectives", "flag"},
	{"training", "Models", "check_circle"},
	{"gpu-queue", "GPU", "dashboard"},
	{"review", "Review", "visibility"},
	{"workflow", "Workflow", "account_tree"},
	{"templates", "Templates", "content_copy"},
	{"data-browser", "Data", "dashboard"},
	{"access", "Access", "groups"},
}

// assertShellChromePlacement checks that root's main-shell carries the
// window's chrome in its areas: the project button in Brand, the search and
// voice controls in Header, the avatar in Actions.
func assertShellChromePlacement(t *testing.T, root core.Widget) {
	t.Helper()
	shell, ok := core.FindByID(root, "main-shell").(*inputs.AppShell)
	if !ok || shell == nil {
		t.Fatal("main-shell is not an *inputs.AppShell")
	}
	for area, ids := range map[string]struct {
		box *inputs.Container
		ids []string
	}{
		"Brand":   {shell.Brand(), []string{topBarProjectID}},
		"Header":  {shell.Header(), []string{topBarInputID, topBarIconID, topBarMicID, topBarCaptionID, topBarUndoID}},
		"Actions": {shell.Actions(), []string{topBarAvatarID}},
	} {
		for _, id := range ids.ids {
			if core.FindByID(ids.box, id) == nil {
				t.Errorf("%s is not under the shell's %s", id, area)
			}
		}
	}
}

// Build itself declares the chrome, so a bare Build already yields the
// filled shell; the booted page (TestMainShell_BootedShell) keeps it there.
func TestMainShell_ChromePlacementOnBareBuild(t *testing.T) {
	assertShellChromePlacement(t, bareShell(t))
}

// The window is one AppShell in the Rail chrome holding the seventeen pages,
// with no top bar and no rail TabView beside it.
func TestMainShell_IsTheRailAppShell(t *testing.T) {
	s := bareShell(t)
	for _, gone := range []string{"top-bar", "main-rail"} {
		if w := core.FindByID(s, gone); w != nil {
			t.Errorf("%s still exists: %T", gone, w)
		}
	}
	shell := mainShellOf(t, s)
	if shell.Nav != inputs.ShellRail {
		t.Errorf("Nav = %v, want ShellRail", shell.Nav)
	}
	if s.shell != shell {
		t.Error("MainPage.shell is not main-shell")
	}
	if got := shell.PageCount(); got != len(mainShellPageSpecs) {
		t.Fatalf("PageCount = %d, want %d", got, len(mainShellPageSpecs))
	}
	for i, want := range mainShellPageSpecs {
		if core.FindByID(shell.PageAt(i), want.id) == nil {
			t.Errorf("page %d does not hold %q", i, want.id)
		}
		btn := shellDestButton(shell, i)
		if btn == nil {
			t.Errorf("page %d has no destination button", i)
			continue
		}
		if btn.Text != want.title || btn.IconName != want.icon {
			t.Errorf("page %d destination = %q/%q, want %q/%q", i, btn.Text, btn.IconName, want.title, want.icon)
		}
	}
}

// The four wires the old top bar had are declared in Build: search submit and
// the search icon open the palette, the mic toggles the voice history, and
// Undo runs the voice edit back.
func TestMainShell_RestoredWires(t *testing.T) {
	t.Run("search submitted opens the palette", func(t *testing.T) {
		s := bareShell(t)
		t.Cleanup(func() {
			if s.paletteDialog != nil {
				s.paletteDialog.Close()
			}
		})
		in := searchField(t, s)
		in.SetText("save")
		in.OnKeyDown(&core.KeyEvent{Key: core.KeyEnter})
		if got := paletteFilterText(t, shownPalette(t, s)); got != "save" {
			t.Errorf("palette filter = %q, want save", got)
		}
	})
	t.Run("search icon opens the palette", func(t *testing.T) {
		s := bareShell(t)
		t.Cleanup(func() {
			if s.paletteDialog != nil {
				s.paletteDialog.Close()
			}
		})
		icon, _ := core.FindByID(s, topBarIconID).(*inputs.Button)
		if icon == nil {
			t.Fatal("search icon not found")
		}
		icon.TriggerClick()
		shownPalette(t, s)
	})
	// The mic and Undo need a booted page; one shell serves both.
	installFakePresence(t, &fakePresenceCheck{})
	s := newTestShell(t)
	t.Cleanup(func() {
		if s.voiceHistoryPanel != nil {
			s.voiceHistoryPanel.Close()
		}
	})
	t.Run("mic toggles the voice history", func(t *testing.T) {
		s.setVoiceMicShown(true)
		btn := voiceMic(t, s)
		btn.TriggerClick()
		if !s.voiceHistoryOpen {
			t.Fatal("the mic click did not open the history")
		}
		btn.TriggerClick()
		if s.voiceHistoryOpen {
			t.Error("the second mic click did not close the history")
		}
	})
	t.Run("undo runs edit.undo", func(t *testing.T) {
		// A fresh dispatcher: the undo runs from the focused widget, and an
		// earlier test's focus must not stand between it and the page.
		prev := dispatch.SetActiveDispatcher(dispatch.NewDispatcher())
		t.Cleanup(func() { dispatch.SetActiveDispatcher(prev) })
		ran := 0
		_, err := s.commands.Handle(s, "edit.undo", action.Handler{Run: func(context.Context, action.Args) (action.Result, error) {
			ran++
			return action.Result{}, nil
		}})
		if err != nil {
			t.Fatal(err)
		}
		undo, _ := core.FindByID(s, topBarUndoID).(*inputs.Button)
		if undo == nil {
			t.Fatal("undo button not found")
		}
		// The button only acts while a voice edit's caption shows it.
		undo.SetVisible(true)
		undo.TriggerClick()
		if ran != 1 {
			t.Errorf("edit.undo ran %d times after the Undo click, want 1", ran)
		}
	})
}

// The gate owns the window while signed out: it hides the whole shell, areas
// included, and signing in shows it again.
func TestMainShell_AuthGateHidesTheWholeShell(t *testing.T) {
	s := bareShell(t)
	s.barIdentityProbe = func() string { return "" }
	shell := mainShellOf(t, s)
	s.refreshAuthGate()
	if shell.IsVisible() {
		t.Fatal("shell visible while signed out")
	}
	seedTestSettings(t, appsettings.Settings{APIKey: "test-key"})
	s.refreshAuthGate()
	if !shell.IsVisible() {
		t.Fatal("shell hidden after signing in")
	}
}

// A booted page keeps the chrome in the shell's areas, hides the four mci-only
// destinations while mci is absent (a hidden active page hands the selection
// to the first visible one), and its Brand button's menu lists the three
// project actions and runs page.new. One shell serves the three checks.
func TestMainShell_BootedShell(t *testing.T) {
	s := newTestShell(t)
	t.Run("chrome placement", func(t *testing.T) {
		assertShellChromePlacement(t, s)
	})
	t.Run("Brand menu runs page.new", func(t *testing.T) {
		brand, _ := core.FindByID(s.shell.Brand(), topBarProjectID).(*inputs.Button)
		if brand == nil {
			t.Fatal("project button not under Brand")
		}
		var ids []string
		for _, it := range brand.Menu {
			ids = append(ids, it.ActionID)
		}
		if want := []string{"page.new", "project.open", "project.new"}; !equalStrings(ids, want) {
			t.Fatalf("menu actions = %v, want %v", ids, want)
		}
		acts := s.commands.Available(brand)
		var label string
		for _, a := range acts {
			if a.ID == "page.new" {
				label = a.Label
			}
		}
		if label != "New Page…" {
			t.Errorf("page.new reads %q in the registry, want %q", label, "New Page…")
		}
		// Picking the row runs its action from the button, the way the menu does.
		ran := 0
		if _, err := s.commands.Handle(brand, "page.new", action.Handler{Run: func(context.Context, action.Args) (action.Result, error) {
			ran++
			return action.Result{}, nil
		}}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.commands.Run(context.Background(), brand, brand.Menu[0].ActionID, action.EmptyArgs()); err != nil {
			t.Fatalf("running the New Page row: %v", err)
		}
		if ran != 1 {
			t.Errorf("page.new ran %d times, want 1", ran)
		}
	})
	t.Run("dev destinations follow presence", func(t *testing.T) {
		dev := s.devTabIndices()
		if len(dev) != 4 {
			t.Fatalf("devTabIndices = %v, want the four dev pages", dev)
		}
		isDev := map[int]bool{}
		for _, i := range dev {
			isDev[i] = true
		}
		check := func(present bool) {
			t.Helper()
			for i := 0; i < s.shell.PageCount(); i++ {
				btn := shellDestButton(s.shell, i)
				if btn == nil {
					t.Fatalf("destination %d missing", i)
				}
				want := present || !isDev[i]
				if btn.IsVisible() != want {
					t.Errorf("present=%v: destination %d visible = %v, want %v", present, i, btn.IsVisible(), want)
				}
			}
		}
		s.updateDevTabs(false)
		check(false)
		s.updateDevTabs(true)
		check(true)

		s.shell.Select(dev[0])
		s.updateDevTabs(false)
		if got := s.shell.Active(); isDev[got] {
			t.Errorf("active page %d is still a hidden dev page", got)
		}
		if got := s.shell.Active(); got != 0 {
			t.Errorf("selection moved to %d, want the first visible page 0", got)
		}
	})
}
