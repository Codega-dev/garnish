package pages

import (
	"os"
	"path/filepath"
	"testing"

	"example.com/garnish/app/appsettings"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// TestTopBarProjectMenu pins the bar half of the project menu: the bar's
// project button is the menu's only owner on a rail shell — it carries the
// rows, the rail keeps no menu entry, and the button's glyph state follows
// the open project (menu glyph with none, name + chevron with one).
func TestTopBarProjectMenu(t *testing.T) {
	s := newTestShell(t)
	btn, ok := core.FindByID(s, topBarProjectID).(*inputs.Button)
	if !ok || btn == nil {
		t.Fatal("top-bar project button not found")
	}
	// No project open: the bare menu glyph, no name, no chevron.
	if btn.Text != "" {
		t.Fatalf("project button text = %q with no project open, want \"\"", btn.Text)
	}
	if btn.IconName != "menu" || btn.EndIconName != "" {
		t.Fatalf("project button glyph = %q/%q, want the menu glyph with no chevron", btn.IconName, btn.EndIconName)
	}
	// The menu hangs off the bar's button: three rows naming their actions
	// (labels resolve from the registry when the menu opens).
	wantIDs := []string{"page.new", "project.open", "project.new"}
	if len(btn.Menu) != len(wantIDs) {
		t.Fatalf("project button carries %d menu rows, want %d", len(btn.Menu), len(wantIDs))
	}
	for i, it := range btn.Menu {
		if it.ActionID != wantIDs[i] {
			t.Fatalf("menu row %d = %q, want %q", i, it.ActionID, wantIDs[i])
		}
	}
	// The rail no longer carries a project-menu entry.
	rail := mainRailOf(t, s)
	for i := 0; i < rail.RailLen(); i++ {
		if !rail.IsAction(i) {
			continue
		}
		if b := rail.HeaderButton(i); b != nil && len(b.Menu) > 0 {
			t.Fatal("a rail action entry still carries the project menu")
		}
	}
	// With a project open the button shows the display name (the folder
	// base without a marker) and a trailing chevron instead of the glyph.
	dir := filepath.Join(t.TempDir(), "test-project")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	s.refreshTopBarProject(dir)
	if btn.Text != "test-project" {
		t.Fatalf("project button text = %q with a project open, want %q", btn.Text, "test-project")
	}
	if btn.IconName != "" || btn.EndIconName != "expand_more" {
		t.Fatalf("project button glyph = %q/%q, want no leading glyph and a chevron", btn.IconName, btn.EndIconName)
	}
}

// bareShell builds the MainPage tree without booting the shell's services:
// the search field's ask is wiring installed by Build, so the bare tree
// carries it, and the -short shell-build budget stays reserved for tests
// that genuinely need a booted shell.
func bareShell(t *testing.T) *MainPage {
	t.Helper()
	mp := unmountAtEnd(t, &MainPage{BaseWidget: core.NewBaseWidget("mainPage")})
	mp.Build()
	return mp
}

// searchField finds the bar's search field.
func searchField(t *testing.T, s *MainPage) *inputs.TextInput {
	t.Helper()
	in, ok := core.FindByID(s, topBarInputID).(*inputs.TextInput)
	if !ok || in == nil {
		t.Fatal("top-bar search field not found")
	}
	return in
}

// shownPalette reads the palette inside the dialog the shell last opened,
// failing when no palette dialog is open.
func shownPalette(t *testing.T, s *MainPage) *inputs.CommandPalette {
	t.Helper()
	if s.paletteDialog == nil || !s.paletteDialog.IsOpen() {
		t.Fatal("no palette dialog is open")
	}
	pal, ok := s.paletteDialog.Content.(*inputs.CommandPalette)
	if !ok || pal == nil {
		t.Fatalf("palette dialog content is %T, want the command palette", s.paletteDialog.Content)
	}
	return pal
}

// paletteFilterText reads the palette's filter field's text.
func paletteFilterText(t *testing.T, pal *inputs.CommandPalette) string {
	t.Helper()
	in, ok := core.FindByID(pal, "palette.filter").(*inputs.TextInput)
	if !ok || in == nil {
		t.Fatal("the palette's filter field not found")
	}
	return in.Text()
}

// TestTopBarSearchOpensPaletteWithText pins the search field's ask: Enter
// on the field opens the palette seeded with the text on screen, and the
// field keeps its text — refining the query is the palette's job now.
func TestTopBarSearchOpensPaletteWithText(t *testing.T) {
	s := bareShell(t)
	t.Cleanup(func() {
		if s.paletteDialog != nil {
			s.paletteDialog.Close()
		}
	})
	in := searchField(t, s)
	in.SetText("save")
	in.OnKeyDown(&core.KeyEvent{Key: core.KeyEnter})

	pal := shownPalette(t, s)
	if got := paletteFilterText(t, pal); got != "save" {
		t.Errorf("palette filter = %q, want %q", got, "save")
	}
	if got := in.Text(); got != "save" {
		t.Errorf("search field text = %q after the ask, want it kept", got)
	}
}

// TestTopBarSearchReopensAfterDismiss pins that a dismissed palette does
// not block the next ask: dismissing closes the shown paper, and the next
// Enter opens a fresh palette seeded with the field's new text.
func TestTopBarSearchReopensAfterDismiss(t *testing.T) {
	s := bareShell(t)
	t.Cleanup(func() {
		if s.paletteDialog != nil {
			s.paletteDialog.Close()
		}
	})
	in := searchField(t, s)
	in.SetText("save")
	in.OnKeyDown(&core.KeyEvent{Key: core.KeyEnter})
	first := shownPalette(t, s)

	first.Dismiss()
	if s.paletteDialog.IsOpen() {
		t.Fatal("the palette dialog survived its dismissal")
	}

	in.SetText("file")
	in.OnKeyDown(&core.KeyEvent{Key: core.KeyEnter})
	second := shownPalette(t, s)
	if second == first {
		t.Fatal("the second ask reused the dismissed palette")
	}
	if got := paletteFilterText(t, second); got != "file" {
		t.Errorf("palette filter = %q, want %q", got, "file")
	}
}

// TestTopBarWithTopBarShell pins the stand-down rule: a shell with its own
// project chrome receives the project menu, and the bar's project button
// steps aside so the menu is never duplicated.
func TestTopBarWithTopBarShell(t *testing.T) {
	s := newTestShell(t)
	tb := NewAppShell(ShellTopBar, "tb-test-shell")
	unmountAtEnd(t, tb.Widget())
	s.shell = tb
	s.wireProjectMenu()

	btn, ok := core.FindByID(s, topBarProjectID).(*inputs.Button)
	if !ok || btn == nil {
		t.Fatal("top-bar project button not found")
	}
	if btn.IsVisible() {
		t.Fatal("bar project button stayed visible beside the shell's own project button")
	}
	if len(btn.Menu) != 0 {
		t.Fatalf("bar project button kept %d menu rows after standing down", len(btn.Menu))
	}
	// The shell's project button received the items.
	rows := 0
	var walk func(w core.Widget)
	walk = func(w core.Widget) {
		if b, ok := w.(*inputs.Button); ok && len(b.Menu) > 0 {
			rows = len(b.Menu)
		}
		for _, ch := range w.Children() {
			walk(ch)
		}
	}
	walk(tb.Widget())
	if rows != 3 {
		t.Fatalf("shell project button received %d menu rows, want 3", rows)
	}
}

// avatarButtonOf finds the bar's avatar button.
func avatarButtonOf(t *testing.T, s *MainPage) *inputs.Button {
	t.Helper()
	btn, ok := core.FindByID(s, topBarAvatarID).(*inputs.Button)
	if !ok || btn == nil {
		t.Fatal("top-bar avatar button not found")
	}
	return btn
}

// barOf finds the bar's container.
func barOf(t *testing.T, s *MainPage) *inputs.Container {
	t.Helper()
	bar, ok := core.FindByID(s, topBarID).(*inputs.Container)
	if !ok || bar == nil {
		t.Fatal("top bar not found")
	}
	return bar
}

// TestTopBarChildOrder pins the bar's declared order: project button, search
// field, search icon, gap, mic, caption, Undo, avatar. The gap is the sole
// stretcher, sitting between the query side and the voice/account side.
func TestTopBarChildOrder(t *testing.T) {
	s := bareShell(t)
	bar := barOf(t, s)
	want := []string{
		topBarProjectID, topBarInputID, topBarIconID, topBarGapID,
		topBarMicID, topBarCaptionID, topBarUndoID, topBarAvatarID,
	}
	kids := bar.Children()
	if len(kids) != len(want) {
		t.Fatalf("bar has %d children, want %d", len(kids), len(want))
	}
	for i, w := range kids {
		if w.ID() != want[i] {
			t.Errorf("bar child %d = %q, want %q", i, w.ID(), want[i])
		}
	}
}

// TestTopBarCompact pins the bar's chrome: the fixed height, the wiring's
// inset that keeps the children off the window edge, and content-sized
// children with the single gap absorbing the slack. The search field's
// constructor installs a form stretch; the wiring's reset returns it to
// content size.
func TestTopBarCompact(t *testing.T) {
	s := bareShell(t)
	bar := barOf(t, s)
	in := core.FindByID(s, topBarInputID)
	gap := core.FindByID(s, topBarGapID)
	if in == nil || gap == nil {
		t.Fatal("bar search field or gap not found")
	}
	// The constructor's form stretch waits for the wiring's reset.
	if in.Base().Hints.StretchH != 1 {
		t.Errorf("search field stretch before wiring = %d, want the constructor's 1", in.Base().Hints.StretchH)
	}
	s.wireTopBar()
	if in.Base().Hints.StretchH != 0 {
		t.Errorf("search field stretch after wiring = %d, want content-sized 0", in.Base().Hints.StretchH)
	}
	if gap.Base().Hints.StretchH != 1 {
		t.Errorf("gap stretch = %d, want the sole stretcher's 1", gap.Base().Hints.StretchH)
	}
	hl, ok := bar.LayoutEngine().(*layout.HorizontalLayout)
	if !ok || hl == nil {
		t.Fatal("bar layout engine is not horizontal")
	}
	pad := theme.Active().Tokens
	want := render.Box{
		Left:   pad.Space(theme.InsetUnitLg),
		Top:    pad.Space(theme.InsetUnitSm),
		Right:  pad.Space(theme.InsetUnitLg),
		Bottom: pad.Space(theme.InsetUnitSm),
	}
	if hl.InnerPadding != want {
		t.Errorf("bar inset = %+v, want %+v", hl.InnerPadding, want)
	}
	if got := topBarHeight(); got != pad.Space(14) {
		t.Errorf("bar height = %d, want Space(14) = %d", got, pad.Space(14))
	}
}

// TestTopBarAvatarMenu pins the signed-in avatar: a resolved name raises the
// account glyph with a menu holding a quiet identity row (the name with its
// initials) and Sign out, and the sign-out row clears the stored credential
// so the gate's poll brings the bar down.
func TestTopBarAvatarMenu(t *testing.T) {
	s := bareShell(t)
	btn := avatarButtonOf(t, s)
	if btn.IsVisible() {
		t.Fatal("avatar visible before an identity resolved")
	}
	s.barIdentityProbe = func() string { return "Ada Lovelace" }
	// The bare shell's rendezvous runs inline: no UI loop to wait on.
	s.resolveBarIdentityAsync()
	if !btn.IsVisible() {
		t.Fatal("avatar did not rise with the resolved identity")
	}
	if len(btn.Menu) != 2 {
		t.Fatalf("avatar menu has %d rows, want 2 (identity, Sign out)", len(btn.Menu))
	}
	who, out := btn.Menu[0], btn.Menu[1]
	if who.Label != "Ada Lovelace" || who.Initials != "AL" || !who.Disabled {
		t.Errorf("identity row = %+v, want the name with initials AL, quiet", who)
	}
	if out.Label != "Sign out" || out.OnClick == nil {
		t.Errorf("sign-out row = %+v, want a live Sign out", out)
	}
	// Sign-out clears the stored credential; the gate's poll brings the bar
	// down on the next flip.
	seedTestSettings(t, appsettings.Settings{APIKey: "test-key"})
	out.OnClick()
	if appsettings.Load().HasDataToken() {
		t.Fatal("sign-out from the bar left the credential stored")
	}
}

// TestTopBarAvatarIdentityFailure pins the stand-down rule: a name that does
// not resolve (unreachable server, no human user, empty name) leaves the
// avatar hidden — the bar never offers a menu about no one — and a later
// resolution raises it.
func TestTopBarAvatarIdentityFailure(t *testing.T) {
	s := bareShell(t)
	btn := avatarButtonOf(t, s)
	s.barIdentityProbe = func() string { return "" }
	s.resolveBarIdentityAsync()
	if btn.IsVisible() {
		t.Fatal("avatar rose without a resolved identity")
	}
	if len(btn.Menu) != 0 {
		t.Fatalf("avatar kept %d menu rows without an identity", len(btn.Menu))
	}
	s.barIdentityProbe = func() string { return "Ada Lovelace" }
	s.resolveBarIdentityAsync()
	if !btn.IsVisible() {
		t.Fatal("avatar did not rise after the identity resolved")
	}
}

// TestTopBarHiddenUntilSignedIn pins the gate's half on the bar: unsigned
// in, the bar stands down with the rail and the sign-in control owns the
// window; a stored credential raises the bar at the next refresh.
func TestTopBarHiddenUntilSignedIn(t *testing.T) {
	s := bareShell(t)
	s.barIdentityProbe = func() string { return "" }
	bar := barOf(t, s)
	s.refreshAuthGate()
	if bar.IsVisible() {
		t.Fatal("bar visible while unsigned in")
	}
	seedTestSettings(t, appsettings.Settings{APIKey: "test-key"})
	s.refreshAuthGate()
	if !bar.IsVisible() {
		t.Fatal("bar did not rise with the stored credential")
	}
}
