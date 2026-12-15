package pages

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/discussion"
	"example.com/garnish/app/server/gql"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/menus"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// The top bar is the sheet's chrome strip above the rail: the project menu
// button, the "Ask Garnish…" search field, the voice control, and the
// signed-in avatar. Build (main_page.glimmer.go) declares the tree; this
// file owns the wiring that follows the uml.go padToolbar pattern — layout
// knobs set post-Build survive a designer round-trip, and the Build file
// stays a faithful declaration of the tree.
//
// The IDs live here so the wiring and the tests never drift from Build.
const (
	topBarID        = "top-bar"
	topBarProjectID = "topbar-project"
	topBarInputID   = "topbar-search-input"
	topBarIconID    = "topbar-search-icon"
	topBarGapID     = "topbar-gap"
	topBarMicID     = "topbar-voice-mic"
	topBarCaptionID = "topbar-voice-caption"
	topBarUndoID    = "topbar-voice-undo"
	topBarAvatarID  = "topbar-avatar"
)

// topBarHeight is the sheet's bar height: Space(14) = 56dp at the 4dp base.
func topBarHeight() int { return theme.Active().Tokens.Space(14) }

// wireTopBar applies the bar's chrome: the horizontal inset that keeps the
// children off the window edge (InsetUnitLg sides, InsetUnitSm top/bottom)
// and the search field's stretch reset. The field's constructor installs
// stretch(1,0) so a stretched field grows in a form; here it would share the
// bar's leftover with the gap, so it goes back to content-sized. The reset
// is a layout knob, not tree data — post-Build like the padding, where a
// designer round-trip cannot drop it. The bar is declared hidden in Build;
// refreshAuthGate raises it with the rail on sign-in.
func (s *MainPage) wireTopBar() {
	bar, ok := core.FindByID(s, topBarID).(*inputs.Container)
	if !ok || bar == nil {
		return
	}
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
// the account glyph with a menu holding the user's name (as a quiet initials
// row) and the sign-out action. An empty name is no identity: the avatar
// stands down rather than offer a menu about no one.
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
	btn.Menu = []menus.MenuItem{
		{Label: name, Initials: discussion.Initials(name), Disabled: true},
		{Label: "Sign out", OnClick: s.signOutFromBar},
	}
	btn.SetTooltip("Signed in as " + name)
	btn.SetVisible(true)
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

// resolveBarName returns the signed-in user's display name: the first HUMAN
// user the key can see (the same rule intake uses for attribution), whose
// name may be empty — an empty name leaves the avatar unresolved. Bounded:
// an unreachable server degrades to no avatar, never to a stalled shell.
func resolveBarName(endpoint, token string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	raw, err := gql.New(endpoint, token).Execute(ctx, `{ users { id name kind } }`, nil)
	if err != nil {
		return ""
	}
	var resp struct {
		Users []struct {
			Name string `json:"name"`
			Kind string `json:"kind"`
		} `json:"users"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return ""
	}
	for _, u := range resp.Users {
		if strings.EqualFold(u.Kind, "human") {
			return u.Name
		}
	}
	return ""
}

// signOutFromBar clears the stored credential — the Settings page's sign-out,
// offered from the bar. The main page's per-frame poll picks the lost token
// up and raises the sign-in gate; the bar and rail come down with it. No key
// material is ever shown — the menu says who, the bar says nothing else.
func (s *MainPage) signOutFromBar() {
	cfg := appsettings.Load()
	cfg.APIKey = ""
	_ = appsettings.Save(cfg)
}
