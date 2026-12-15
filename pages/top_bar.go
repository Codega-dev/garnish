package pages

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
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
