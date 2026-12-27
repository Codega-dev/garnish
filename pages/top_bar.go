package pages

import (
	"context"
	"encoding/json"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/discussion"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/viewer"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/menus"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// The window's chrome lives in main-shell's areas: the project menu button in
// Brand, the "Ask Garnish…" search field and the voice control in Header, and
// the signed-in avatar in Actions. Build (main_page.glimmer.go) declares the
// tree; this file owns the wiring that follows the uml.go padToolbar pattern —
// layout knobs set post-Build survive a designer round-trip, and the Build
// file stays a faithful declaration of the tree.
//
// The IDs live here so the wiring and the tests never drift from Build.
const (
	topBarProjectID = "topbar-project"
	topBarInputID   = "topbar-search-input"
	topBarIconID    = "topbar-search-icon"
	topBarGapID     = "topbar-gap"
	topBarMicID     = "topbar-voice-mic"
	topBarCaptionID = "topbar-voice-caption"
	topBarUndoID    = "topbar-voice-undo"
	topBarAvatarID  = "topbar-avatar"
)

// wireTopBar applies the header's chrome: the inset that keeps its children
// off the window edge (InsetUnitLg sides, InsetUnitSm top/bottom), the search
// field's stretch reset, and the field's focus wire that opens the palette.
// The field's constructor installs stretch(1,0) so a stretched field grows in
// a form; here it would share the header's leftover with the gap, so it goes
// back to content-sized. The reset is a layout knob, not tree data — post-Build
// like the padding, where a designer round-trip cannot drop it.
func (s *MainPage) wireTopBar() {
	if s.shell == nil {
		return
	}
	bar := s.shell.Header()
	s.topBar = bar
	if hl, ok := bar.LayoutEngine().(*layout.HorizontalLayout); ok && hl != nil {
		pad := theme.Active().Tokens
		hl.InnerPadding = render.Box{
			Left:   pad.Space(theme.InsetUnitLg),
			Top:    pad.Space(theme.InsetUnitSm),
			Right:  pad.Space(theme.InsetUnitLg),
			Bottom: pad.Space(theme.InsetUnitSm),
		}
	}
	if in, ok := core.FindByID(s, topBarInputID).(*inputs.TextInput); ok && in != nil {
		in.SetStretch(0, 0)
		// The field opens the palette on focus or click: the dispatcher
		// grants focus on a click, so one focus-gain wire carries both,
		// and the query already on screen seeds the palette. The chain
		// keeps the field's own focus handler (caret, ring) first.
		prevFocus := in.Base().OnFocus
		in.Base().OnFocus = func(ev *core.FocusEvent) {
			if prevFocus != nil {
				prevFocus(ev)
			}
			if ev.Gained {
				s.openPaletteFromSearch()
			}
		}
	}
}

// refreshBarBreakpoint applies the bar's compact-breakpoint shape from the
// bar's granted width: below the compact tier (BpSm) the search field
// collapses to its icon button and the caption stands down. The bounds
// width is the granted width; zero (not laid out yet) reads as wide, so the
// bar boots in its full shape. Called every frame from Update.
func (s *MainPage) refreshBarBreakpoint() {
	if s.topBar == nil {
		return
	}
	w := s.topBar.Bounds().W
	compact := w > 0 && w < core.BreakpointSm
	if compact != s.barCompact {
		s.applyBarCompact(compact)
	}
}

// applyBarCompact reshapes the bar for the compact tier: below it the
// search field collapses to its icon button and the caption stands down
// (its text stays, so the wide shape restores it); at or above it the
// field returns and the caption follows the voice surface.
func (s *MainPage) applyBarCompact(compact bool) {
	s.barCompact = compact
	if s.server != nil {
		s.server.refresh()
	}
	if in, ok := core.FindByID(s, topBarInputID).(*inputs.TextInput); ok && in != nil {
		in.SetVisible(!compact)
	}
	if icon, ok := core.FindByID(s, topBarIconID).(*inputs.Button); ok && icon != nil {
		icon.SetVisible(compact)
	}
	if lbl, ok := core.FindByID(s, topBarCaptionID).(*inputs.Label); ok && lbl != nil {
		if compact {
			lbl.SetVisible(false)
		} else if lbl.Text != "" {
			lbl.SetVisible(true)
		}
	}
}

// refreshTopBarProject renders the bar's project button: the open project's
// display name with a trailing chevron, or the bare menu glyph with no
// project open. The name comes from the same source as the OS window title
// (windowTitleForDir: the garnish.json name, else the folder base), so the
// bar and the window never disagree about which project is open. Build
// declares the glyph state; this is the runtime half, called at boot and on
// every project switch through RefreshWindowTitle.
func (s *MainPage) refreshTopBarProject(dir string) {
	btn, ok := core.FindByID(s, topBarProjectID).(*inputs.Button)
	if !ok || btn == nil {
		return
	}
	if dir == "" {
		btn.SetText("")
		btn.SetStartIcon("menu")
		btn.SetEndIcon("")
		return
	}
	btn.SetText(windowTitleForDir(dir))
	btn.SetStartIcon("")
	btn.SetEndIcon("expand_more")
}

// applyBarIdentity renders the bar's avatar button for the signed-in user:
// the initials of the name on the button itself, with a menu holding the
// user's name (as a quiet initials row), Settings and the sign-out action.
// An empty name is no identity: the avatar stands down rather than offer a
// menu about no one.
func (s *MainPage) applyBarIdentity(name string) {
	btn, ok := core.FindByID(s, topBarAvatarID).(*inputs.Button)
	if !ok || btn == nil {
		return
	}
	if name == "" {
		btn.Menu = nil
		btn.SetVisible(false)
		return
	}
	initials := discussion.Initials(name)
	btn.Menu = []menus.MenuItem{
		{Label: name, Initials: initials, Disabled: true},
		{Label: "Settings", OnClick: s.openSettingsFromBar},
		{Label: "Sign out", OnClick: s.signOutFromBar},
	}
	// The initials are the avatar: the glyph gives way to the name's
	// initials on the button itself.
	btn.SetText(initials)
	btn.SetIconName("")
	btn.SetTooltip("Signed in as " + name)
	btn.SetVisible(true)
}

// openSettingsFromBar raises the Settings page from the avatar's menu: the
// same destination the rail's Settings tab opens, matched by page type so a
// shell reorder or re-skin cannot break the route.
func (s *MainPage) openSettingsFromBar() {
	if s.shell == nil {
		return
	}
	ShellSelectWhere(s.shell, func(w core.Widget) bool {
		_, ok := w.(*Settings)
		return ok
	})
}

// resolveBarIdentityAsync resolves the signed-in user's name off the UI
// thread and applies it: barIdentityProbe substitutes the lookup in tests,
// and the result lands through the shell's UI rendezvous, so an unmounted
// shell applies nothing and no controller ever waits on a dead UI loop.
func (s *MainPage) resolveBarIdentityAsync() {
	name := ""
	if s.barIdentityProbe != nil {
		name = s.barIdentityProbe()
	} else {
		cfg := appsettings.Load()
		name = resolveBarName(cfg.ServerURL, cfg.DataToken())
	}
	s.runVoiceUI(func() { s.applyBarIdentity(name) })
}

// resolveBarName returns the signed-in user's display name: the viewer's —
// app/viewer's one `{ viewer { id } }` lookup picks the id, then the user's
// name — whose name may be empty, and an empty name leaves the avatar
// unresolved. Never the first human on a list: the bar says who is signed
// in. Bounded: an unreachable server degrades to no avatar, never to a
// stalled shell.
func resolveBarName(endpoint, token string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	c := gql.New(endpoint, token)
	id, err := viewer.ID(ctx, c)
	if err != nil {
		return ""
	}
	raw, err := c.Execute(ctx, `{ users { id name kind } }`, nil)
	if err != nil {
		return ""
	}
	var resp struct {
		Users []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"users"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return ""
	}
	for _, u := range resp.Users {
		if u.ID == id {
			return u.Name
		}
	}
	return ""
}

// signOutFromBar clears the stored credential — the Settings page's sign-out,
// offered from the bar. The main page's per-frame poll picks the lost token
// up and raises the sign-in gate; the bar and rail come down with it. No key
// material is ever shown — the menu says who, the bar says nothing else. The Wiki
// asks about unsaved text first, which cannot be saved afterwards.
func (s *MainPage) signOutFromBar() {
	signOut := func() {
		cfg := appsettings.Load()
		cfg.APIKey = ""
		_ = appsettings.Save(cfg)
	}
	if s.server != nil {
		s.server.leave(signOut)
		return
	}
	s.leaveWiki(signOut)
}
