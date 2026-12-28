package pages

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/canvasedit"
	"example.com/garnish/app/voicecmd"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// topBarProjectMenu pins the bar half of the project menu: the bar's
// project button is the menu's only owner on a rail shell — it carries the
// rows, the rail keeps no menu entry, and the button's glyph state follows
// the open project (menu glyph with none, name + chevron with one).
func topBarProjectMenu(t *testing.T, s *MainPage) {
	btn, ok := core.FindByID(s, topBarProjectID).(*inputs.Button)
	if !ok || btn == nil {
		t.Fatal("project button not found")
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
	// No destination carries a project-menu entry.
	rail := mainShellOf(t, s)
	for i := 0; i < rail.PageCount(); i++ {
		if b := shellDestButton(rail, i); b != nil && len(b.Menu) > 0 {
			t.Fatal("a destination still carries the project menu")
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
	// newMainPage resolves the shell once Build has made it; a bare Build
	// stands in for that step.
	mp.shell = mainShellOf(t, mp)
	return mp
}

// searchField finds the bar's search field.
func searchField(t *testing.T, s *MainPage) *inputs.TextInput {
	t.Helper()
	in, ok := core.FindByID(s, topBarInputID).(*inputs.TextInput)
	if !ok || in == nil {
		t.Fatal("header search field not found")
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

// TestTopBarSearchOpensPalette pins the search field's ask: the field
// opens the palette on focus or click carrying the text on screen (the
// dispatcher grants focus on a click, so one focus-gain wire carries both),
// Enter submits it the same way, and a dismissed palette does not block the
// next ask. The field keeps its text — refining the query is the palette's
// job now.
func TestTopBarSearchOpensPalette(t *testing.T) {
	s := bareShell(t)
	t.Cleanup(func() {
		if s.paletteDialog != nil {
			s.paletteDialog.Close()
		}
	})
	s.wireTopBar()
	in := searchField(t, s)
	in.SetText("save")
	// Focus opens the palette seeded with the text on screen.
	in.Base().OnFocus(&core.FocusEvent{Gained: true})
	first := shownPalette(t, s)
	if got := paletteFilterText(t, first); got != "save" {
		t.Errorf("palette filter = %q, want %q", got, "save")
	}
	if got := in.Text(); got != "save" {
		t.Errorf("search field text = %q after the ask, want it kept", got)
	}
	// A dismissed palette does not block the next ask: dismissing closes
	// the shown paper, and the next focus opens a fresh palette carrying
	// the field's new text.
	first.Dismiss()
	if s.paletteDialog.IsOpen() {
		t.Fatal("the palette dialog survived its dismissal")
	}
	in.SetText("file")
	in.Base().OnFocus(&core.FocusEvent{Gained: true})
	second := shownPalette(t, s)
	if second == first {
		t.Fatal("the second ask reused the dismissed palette")
	}
	if got := paletteFilterText(t, second); got != "file" {
		t.Errorf("palette filter = %q, want %q", got, "file")
	}
	// Enter on the field submits it into the palette the same way.
	second.Dismiss()
	in.OnKeyDown(&core.KeyEvent{Key: core.KeyEnter})
	third := shownPalette(t, s)
	if got := paletteFilterText(t, third); got != "file" {
		t.Errorf("palette filter after Enter = %q, want %q", got, "file")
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

// topBarProjectMenuStaysOnBrand pins the menu's one home: whatever chrome
// the shell shows, the Brand button owns the project menu and stays visible.
func topBarProjectMenuStaysOnBrand(t *testing.T, s *MainPage) {
	s.shell.SetNav(inputs.ShellDrawer)
	s.wireProjectMenu()

	btn, ok := core.FindByID(s.shell.Brand(), topBarProjectID).(*inputs.Button)
	if !ok || btn == nil {
		t.Fatal("project button not found under the shell's Brand")
	}
	if !btn.IsVisible() {
		t.Fatal("project button stood down")
	}
	if len(btn.Menu) != 3 {
		t.Fatalf("project button has %d menu rows, want 3", len(btn.Menu))
	}
}

// avatarButtonOf finds the bar's avatar button.
func avatarButtonOf(t *testing.T, s *MainPage) *inputs.Button {
	t.Helper()
	btn, ok := core.FindByID(s, topBarAvatarID).(*inputs.Button)
	if !ok || btn == nil {
		t.Fatal("header avatar button not found")
	}
	return btn
}

// barOf finds the header bar: main-shell's Header area.
func barOf(t *testing.T, s *MainPage) *inputs.Container {
	t.Helper()
	if s.shell == nil {
		t.Fatal("main-shell not found")
	}
	return s.shell.Header()
}

// TestTopBarOrder pins the chrome's place and its declared order: main-shell
// sits between the two pages that stand in for it (auth-gate, page-end) and the toast
// sink with no separate bar, the
// project button is in its Brand, the header runs search field, search icon,
// gap, mic, caption, Undo, and the avatar is in its Actions. The gap is the
// sole stretcher, sitting between the query side and the voice side.
func TestTopBarOrder(t *testing.T) {
	s := bareShell(t)
	// The page's children, in order, and last the toast sink that replaced
	// the status line.
	wantPage := []string{"Alert1", "auth-gate", "page-end", "main-shell", "main-toasts", "unsaved-close-confirm", "project-switch-editors-confirm"}
	kids := s.Children()
	if len(kids) != len(wantPage) {
		t.Fatalf("page has %d children, want %d", len(kids), len(wantPage))
	}
	for i, w := range kids {
		if w.ID() != wantPage[i] {
			t.Errorf("page child %d = %q, want %q", i, w.ID(), wantPage[i])
		}
	}
	// The toast sink is the message surface: a NotificationList in the
	// Toasts layout wearing the Toasts Light variant's fields. The declared
	// confirm dialogs follow it in the tree, out of flow while closed.
	toasts, ok := kids[4].(*inputs.NotificationList)
	if !ok {
		t.Fatalf("child 4 = %T, want *inputs.NotificationList", kids[4])
	}
	if toasts.ListLayout != inputs.NotificationListLayoutToasts {
		t.Errorf("toast list layout = %v, want Toasts", toasts.ListLayout)
	}
	if toasts.Surface != inputs.NoticeStandard || toasts.MaxVisible != 3 {
		t.Errorf("toast list surface/maxVisible = %v/%d, want the Toasts Light %v/3", toasts.Surface, toasts.MaxVisible, inputs.NoticeStandard)
	}
	for _, area := range []struct {
		name string
		box  *inputs.Container
		want []string
	}{
		{"Brand", s.shell.Brand(), []string{topBarProjectID}},
		{"Header", s.shell.Header(), []string{
			topBarServerID, topBarInputID, topBarIconID, topBarGapID,
			topBarMicID, topBarCaptionID, topBarUndoID,
		}},
		{"Actions", s.shell.Actions(), []string{topBarAvatarID}},
	} {
		var got []string
		for _, w := range area.box.Children() {
			got = append(got, w.ID())
		}
		if !slices.Equal(got, area.want) {
			t.Errorf("%s children = %v, want %v", area.name, got, area.want)
		}
	}
}

// TestTopBarCompact pins the bar's compact-breakpoint shape: below the
// compact tier the caption collapses and the search field becomes its icon
// button (which opens the palette); at or above it the field returns and
// the caption follows the voice surface. The per-frame watch classifies the
// bar's granted width: below the compact tier collapses, zero bounds (not
// laid out yet) reads wide.
func TestTopBarCompact(t *testing.T) {
	s := bareShell(t)
	t.Cleanup(func() {
		if s.paletteDialog != nil {
			s.paletteDialog.Close()
		}
	})
	s.wireVoiceControl()
	in := searchField(t, s)
	icon, ok := core.FindByID(s, topBarIconID).(*inputs.Button)
	if !ok || icon == nil {
		t.Fatal("header search icon button not found")
	}
	lbl, ok := core.FindByID(s, topBarCaptionID).(*inputs.Label)
	if !ok || lbl == nil {
		t.Fatal("header caption label not found")
	}
	// Wide: the field shows, the icon button stands down, and a posted
	// caption shows.
	s.applyBarCompact(false)
	if !in.IsVisible() {
		t.Fatal("search field hidden at the wide shape")
	}
	if icon.IsVisible() {
		t.Error("search icon shows at the wide shape")
	}
	in.SetText("save")
	s.showVoiceCaption("Heard: make the button big", false)
	if !lbl.IsVisible() {
		t.Fatal("caption hidden at the wide shape")
	}
	// Below the compact breakpoint the caption collapses and the search
	// field becomes an icon button.
	s.applyBarCompact(true)
	if in.IsVisible() {
		t.Error("search field stayed visible below the compact breakpoint")
	}
	if !icon.IsVisible() {
		t.Error("search did not become an icon button below the compact breakpoint")
	}
	if lbl.IsVisible() {
		t.Error("caption stayed visible below the compact breakpoint")
	}
	// The icon button opens the palette carrying the typed text.
	icon.TriggerClick()
	pal := shownPalette(t, s)
	if got := paletteFilterText(t, pal); got != "save" {
		t.Errorf("palette filter = %q, want %q", got, "save")
	}
	// Back at width the field returns and the caption follows the voice
	// surface (its text stayed while it stood down).
	s.applyBarCompact(false)
	if !in.IsVisible() {
		t.Error("search field did not return at the wide shape")
	}
	if !lbl.IsVisible() {
		t.Error("caption did not return with the wide shape")
	}
	// The per-frame watch: the bar's granted width decides the shape.
	s.topBar = barOf(t, s)
	s.topBar.SetBounds(render.Rect{W: core.BreakpointSm - 1})
	s.refreshBarBreakpoint()
	if !s.barCompact {
		t.Error("the bar did not collapse below the compact tier")
	}
	s.topBar.SetBounds(render.Rect{W: 0})
	s.refreshBarBreakpoint()
	if s.barCompact {
		t.Error("the bar read compact before it was laid out")
	}
	// The bar's chrome: the wiring's inset keeps the children off the
	// window edge, and the content-sized children leave the slack to the
	// single gap.
	s.wireTopBar()
	bar := barOf(t, s)
	gap := core.FindByID(s, topBarGapID)
	if gap == nil {
		t.Fatal("bar gap not found")
	}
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
}

// TestTopBarVoiceReplacesRailEntry pins the voice surface's move from the
// rail to the bar: the rail carries no Voice entry and no voice-toasts list
// survives, the bar's mic is hidden while voice cannot run, and the checked
// treatment is the on state while a command records and thinks.
func TestTopBarVoiceReplacesRailEntry(t *testing.T) {
	s := bareShell(t)
	s.wireVoiceControl()
	// No rail entry named Voice.
	rail := mainShellOf(t, s)
	for i := 0; i < rail.PageCount(); i++ {
		if b := shellDestButton(rail, i); b != nil && b.Text == "Voice" {
			t.Fatalf("rail entry %d is still the Voice entry", i)
		}
	}
	// No voice-toasts list anywhere in the tree.
	if w := core.FindByID(s, "voice-toasts"); w != nil {
		t.Fatalf("a voice-toasts list survived the move: %T", w)
	}
	// Hidden while voice cannot run: no controller, no mic.
	if s.voiceCtrl != nil {
		t.Fatal("a voice controller exists without presence")
	}
	mic := voiceMic(t, s)
	if mic.IsVisible() {
		t.Fatal("the mic is visible while voice cannot run")
	}
	// The on state while listening and thinking: the checked treatment.
	s.setVoiceMicShown(true)
	if !mic.IsVisible() {
		t.Fatal("the mic did not rise with the controller")
	}
	s.voiceEvent(voicecmd.Event{State: voicecmd.Listening})
	if !voiceMicLit(t, s) {
		t.Fatal("the mic is not lit while listening")
	}
	s.voiceEvent(voicecmd.Event{State: voicecmd.Thinking, Heard: "make the button big"})
	if !voiceMicLit(t, s) {
		t.Fatal("the mic is not lit while thinking")
	}
}

// TestTopBarCaption pins the bar's caption lifecycle: the heard caption
// lands while the command thinks, the outcome caption carries its Undo
// after an edit, a document moved by any hand retires the offer, and the
// caption clears after the ten-second expiry or when the next command
// replaces it. The mic opens the voice-history popover below it.
func TestTopBarCaption(t *testing.T) {
	fake := &fakePresenceCheck{}
	installFakePresence(t, fake)
	s := newTestShell(t)
	t.Cleanup(func() {
		if s.voiceHistoryPanel != nil {
			s.voiceHistoryPanel.Close()
		}
	})
	// The caption waits ten seconds before it retires on its own.
	if voiceCaptionExpiry != 10*time.Second {
		t.Errorf("caption expiry = %v, want 10s", voiceCaptionExpiry)
	}
	s.voiceCaptionTTL = time.Hour

	// Heard while the command thinks, then Said with its Undo button.
	s.voiceEvent(voicecmd.Event{State: voicecmd.Thinking, Heard: "make the button big"})
	if got := voiceCaptionBody(t, s); got != "Heard: make the button big" {
		t.Fatalf("heard caption = %q, want %q", got, "Heard: make the button big")
	}
	if voiceUndoShown(t, s) {
		t.Error("the heard caption carries an Undo button")
	}
	s.voiceEvent(voicecmd.Event{State: voicecmd.Idle, Kind: "edits", Said: "Made the button big."})
	if got := voiceCaptionBody(t, s); got != "Made the button big." {
		t.Fatalf("outcome caption = %q, want %q", got, "Made the button big.")
	}
	if !voiceUndoShown(t, s) {
		t.Fatal("the outcome caption carries no Undo button")
	}

	// A document moved by any hand has ended the offer: the caption and
	// its Undo button retire on the next canvas change.
	d := designerOf(t, s)
	canvas := d.ActiveCanvas()
	if canvas == nil {
		t.Fatal("the booted shell holds no canvas")
	}
	if _, err := canvas.ApplyEdits([]canvasedit.Edit{
		{Op: canvasedit.OpInsert, Widget: "Label", Parent: "root", Index: 0},
	}, "hand"); err != nil {
		t.Fatalf("applying the hand edit: %v", err)
	}
	if got := voiceCaptionBody(t, s); got != "" {
		t.Errorf("the caption survived a later canvas edit: %q", got)
	}
	if voiceUndoShown(t, s) {
		t.Error("the Undo button survived a later canvas edit")
	}

	// The next command replaces the caption: one caption at a time.
	s.voiceEvent(voicecmd.Event{State: voicecmd.Idle, Kind: "no_fit", Said: "That look will not fit here."})
	if got := voiceCaptionBody(t, s); got != "That look will not fit here." {
		t.Fatalf("caption = %q, want the next command's sentence", got)
	}

	// Cleared after the expiry: a short TTL stands in for the ten seconds.
	s.voiceCaptionTTL = 20 * time.Millisecond
	s.voiceEvent(voicecmd.Event{State: voicecmd.Idle, Kind: "chat", Said: "hello"})
	if got := voiceCaptionBody(t, s); got != "Sent to the chat." {
		t.Fatalf("caption = %q, want the chat sentence", got)
	}
	time.Sleep(40 * time.Millisecond)
	pumpFrames(t, s, 5)
	if got := voiceCaptionBody(t, s); got != "" {
		t.Errorf("the caption survived its expiry: %q", got)
	}
	if voiceUndoShown(t, s) {
		t.Error("the Undo button survived the caption's expiry")
	}

	// The mic opens the voice-history popover below it.
	s.setVoiceMicShown(true)
	btn := voiceMic(t, s)
	btn.TriggerClick()
	if !s.voiceHistoryOpen || s.voiceHistory == nil {
		t.Fatal("the click opened no history popover")
	}
	if s.voiceHistory.Placement != inputs.PopoverBelow {
		t.Errorf("placement = %v, want PopoverBelow", s.voiceHistory.Placement)
	}
	btn.TriggerClick()
	if s.voiceHistoryOpen {
		t.Error("the second click did not close the popover")
	}
}

// TestTopBarAvatarMenu pins the signed-in avatar: no avatar until the
// lookup answers, then the name's initials ride on the button itself and
// the menu holds the person's name (quiet), the Settings row that selects
// the Settings page, and Sign out that clears the stored credential so the
// gate's poll brings the bar down. A lookup that fails leaves no avatar —
// the bar never offers a menu about no one.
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
	// The initials are the avatar: the glyph gives way to the name's
	// initials on the button itself.
	if got := btn.Text; got != "AL" {
		t.Errorf("avatar text = %q, want the initials AL", got)
	}
	if btn.IconName != "" {
		t.Errorf("avatar glyph = %q, want none beside the initials", btn.IconName)
	}
	// The menu: the person's name (quiet, with its initials), Settings and
	// Sign out.
	if len(btn.Menu) != 3 {
		t.Fatalf("avatar menu has %d rows, want 3 (name, Settings, Sign out)", len(btn.Menu))
	}
	who, settings, out := btn.Menu[0], btn.Menu[1], btn.Menu[2]
	if who.Label != "Ada Lovelace" || who.Initials != "AL" || !who.Disabled {
		t.Errorf("identity row = %+v, want the name with initials AL, quiet", who)
	}
	if settings.Label != "Settings" || settings.OnClick == nil {
		t.Errorf("settings row = %+v, want a live Settings", settings)
	}
	if out.Label != "Sign out" || out.OnClick == nil {
		t.Errorf("sign-out row = %+v, want a live Sign out", out)
	}
	// Settings selects the Settings page: a real shell carrying one, with
	// another page before it so the selection is observable.
	sh := inputs.NewAppShell("avatar-test-shell")
	unmountAtEnd(t, sh)
	sh.AddPage("Home", "", inputs.NewLabel("avatar-test-home", "Home"))
	sh.AddPage("Settings", "", NewSettings())
	s.shell = sh
	settings.OnClick()
	if sh.Active() != 1 {
		t.Errorf("active page = %d after the Settings row, want 1", sh.Active())
	}
	// Sign out clears the stored credential; the gate's poll brings the bar
	// down on the next flip.
	seedTestSettings(t, appsettings.Settings{APIKey: "test-key"})
	out.OnClick()
	if appsettings.Load().HasDataToken() {
		t.Fatal("sign-out from the bar left the credential stored")
	}
	// A lookup that fails leaves no avatar: the bar never offers a menu
	// about no one.
	s.barIdentityProbe = func() string { return "" }
	s.resolveBarIdentityAsync()
	if btn.IsVisible() {
		t.Fatal("avatar rose without a resolved identity")
	}
	if len(btn.Menu) != 0 {
		t.Fatalf("avatar kept %d menu rows without an identity", len(btn.Menu))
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

// TestTopBarHiddenUntilSignedIn pins the gate's half on the chrome: unsigned
// in, the whole shell stands down and the sign-in control owns the window; a
// stored credential raises it at the next refresh.
func TestTopBarHiddenUntilSignedIn(t *testing.T) {
	s := bareShell(t)
	s.barIdentityProbe = func() string { return "" }
	s.refreshAuthGate()
	if s.shell.IsVisible() {
		t.Fatal("shell visible while unsigned in")
	}
	seedTestSettings(t, appsettings.Settings{APIKey: "test-key"})
	s.refreshAuthGate()
	if !s.shell.IsVisible() {
		t.Fatal("shell did not rise with the stored credential")
	}
}

// assertBarNoScroll checks the no-scroll header contract at one laid-out
// shape: the header is laid out, its vertical axis never scrolls (no
// scrollbar, no offset), and every visible child lies vertically within its
// bounds.
func assertBarNoScroll(t *testing.T, bar *inputs.Container) {
	t.Helper()
	if bar.Bounds().H <= 0 {
		t.Errorf("bar height = %d, want it laid out", bar.Bounds().H)
	}
	if bar.ScrollsY() {
		t.Error("bar scrolls vertically; a header must never scroll")
	}
	if _, y := bar.ScrollOffset(); y != 0 {
		t.Errorf("bar vertical scroll offset = %d, want 0", y)
	}
	for _, kid := range core.VisibleChildren(bar.Children()) {
		if kid == nil {
			continue
		}
		if kid.Bounds().Y < bar.Bounds().Y || kid.Bounds().Y+kid.Bounds().H > bar.Bounds().Y+bar.Bounds().H {
			t.Errorf("bar child %q at %+v escapes the bar's vertical bounds %+v", kid.ID(), kid.Bounds(), bar.Bounds())
		}
	}
}

// TestTopBarNeverScrolls pins the header as a non-scrolling strip: it offers
// no vertical scrollbar and never lets a child escape its vertical bounds.
// Checked at the wide shape (the page laid out at 1280x800) and at the compact
// shape (the page laid out below the compact tier), with the shell raised as
// on sign-in and the avatar shown.
func TestTopBarNeverScrolls(t *testing.T) {
	s := bareShell(t)
	s.wireTopBar()
	bar := barOf(t, s)
	// The shell rises on sign-in; the avatar shows the signed-in user's
	// initials.
	core.FindByID(s, "auth-gate").(*inputs.Container).SetVisible(false)
	s.shell.SetVisible(true)
	s.applyBarIdentity("Rick S")
	avatar, ok := core.FindByID(s, topBarAvatarID).(*inputs.Button)
	if !ok || avatar == nil {
		t.Fatal("avatar button not found")
	}
	if !avatar.IsVisible() {
		t.Error("avatar not shown after applyBarIdentity")
	}
	// Wide: the page laid out at 1280x800.
	core.Widget(s.BaseWidget).Layout(render.Rect{W: 1280, H: 800})
	assertBarNoScroll(t, bar)
	// Compact: the whole page laid out below the compact tier's width, so
	// the bar is laid out narrow; the per-frame watch applies the compact
	// shape before the next pass.
	s.topBar.SetBounds(render.Rect{W: core.BreakpointSm - 1})
	s.refreshBarBreakpoint()
	if !s.barCompact {
		t.Fatal("the bar did not collapse below the compact tier")
	}
	core.Widget(s.BaseWidget).Layout(render.Rect{W: core.BreakpointSm - 1, H: 800})
	if got := bar.Bounds().W; got > core.BreakpointSm-1 {
		t.Errorf("bar width = %d at the compact layout, want <= %d", got, core.BreakpointSm-1)
	}
	assertBarNoScroll(t, bar)
}

// TestTopBarNameIsTheViewer pins the bar's identity: the name it shows is
// the signed-in viewer's, also for a person who may not read the list of users,
// as most may not. Without a name there is no menu to sign out with.
func TestTopBarNameIsTheViewer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Query string `json:"query"`
		}
		_ = json.Unmarshal(body, &req)
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(req.Query, "users") {
			_, _ = w.Write([]byte(`{"data":null,"errors":[{"message":"not authorized to read Users"}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":{"viewer":{"id":"u-b","name":"Bea Bo"}}}`))
	}))
	t.Cleanup(srv.Close)
	if got := new(person).ask(srv.URL, "test-key").name; got != "Bea Bo" {
		t.Errorf("bar name = %q, want the signed-in viewer Bea Bo", got)
	}
	// Somebody without a name can sign out too.
	nameless := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"viewer":{"id":"u-c","name":null}}}`))
	}))
	t.Cleanup(nameless.Close)
	s := bareShell(t)
	seedTestSettings(t, appsettings.Settings{ServerURL: nameless.URL, APIKey: "test-key"})
	s.resolveBarIdentityAsync()
	btn := avatarButtonOf(t, s)
	if !btn.IsVisible() || btn.Text != "" || btn.IconName != "account_circle" || len(btn.Menu) != 3 || btn.Menu[2].Label != "Sign out" {
		t.Errorf("without a name: visible %v, %q, %q, %d rows", btn.IsVisible(), btn.Text, btn.IconName, len(btn.Menu))
	}

	// A key with no viewer resolves to no name: the bar offers no avatar
	// rather than signing someone else in.
	signedOut := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"viewer":null}}`))
	}))
	t.Cleanup(signedOut.Close)
	if got := new(person).ask(signedOut.URL, "test-key").name; got != "" {
		t.Errorf("bar name = %q for a signed-out key, want no avatar", got)
	}
}
