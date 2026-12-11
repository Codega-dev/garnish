package conformance

import "strings"

// IconContext says where a vocabulary verb is expected to render as an icon
// button rather than a labelled one.
type IconContext int

const (
	// Anywhere: the glyph is recognised on its own, so the verb is an icon
	// button wherever it appears.
	Anywhere IconContext = iota
	// Dense: only when the button is Repeated (at least two other visible
	// buttons in the document carry the same label and variant under other
	// parents — a stamped row or card template), in a Command row (a
	// horizontal linear layout holding three or more visible, ungrouped
	// buttons), or inside a Toolbar. Elsewhere the label stays.
	Dense
)

func (c IconContext) String() string {
	if c == Dense {
		return "Dense"
	}
	return "Anywhere"
}

// IconVerb is one row of the icon vocabulary: a normalised button label, the
// glimmer icon name it becomes, and where the icon is expected.
type IconVerb struct {
	Label string
	Icon  string
	Where IconContext
}

// IconVocabulary is the owner's list of verbs whose glyph is universally
// recognised. Edit the table to change the preference; a verb that is absent
// keeps its label. Labels are normalised (see NormaliseLabel); icons are
// glimmer icon names that ship under glimmer's icons/material/assets
// (iconvocab_test.go proves each one exists).
//
// **invariant:** no LabelOnlyVerbs entry appears here as a Label.
var IconVocabulary = []IconVerb{
	{"refresh", "refresh", Anywhere},
	{"reload", "refresh", Anywhere},
	{"more", "more_vert", Anywhere},
	{"undo", "undo", Anywhere},
	{"redo", "redo", Anywhere},
	{"print", "print", Anywhere},
	{"search", "search", Anywhere},
	{"settings", "settings", Anywhere},
	{"copy", "content_copy", Anywhere},
	{"filter", "filter_list", Anywhere},
	{"sort", "sort", Anywhere},
	{"send", "send", Anywhere},
	{"×", "close", Anywhere},
	{"↑", "arrow_upward", Anywhere},
	{"↓", "arrow_downward", Anywhere},
	{"▾", "expand_more", Anywhere},

	{"close", "close", Dense},
	{"dismiss", "close", Dense},
	{"remove", "close", Dense},
	{"delete", "delete", Dense},
	{"edit", "edit", Dense},
	{"add", "add", Dense},
	{"new", "add", Dense},
	{"new folder", "create_new_folder", Dense},
	{"+", "add", Dense},
	{"save", "save", Dense},
	{"back", "arrow_back", Dense},
	{"duplicate", "file_copy", Dense},
	{"download", "download", Dense},
	{"upload", "upload", Dense},
	{"share", "share", Dense},
	{"link", "link", Dense},
	{"move up", "arrow_upward", Dense},
	{"move down", "arrow_downward", Dense},
	{"pause", "pause", Dense},
	{"resume", "play_arrow", Dense},
	{"play", "play_arrow", Dense},
	{"history", "history", Dense},
	{"help", "help", Dense},
	{"info", "info", Dense},
	{"comment", "comment", Dense},
}

// KnownGlyphs are icons that need no verb: navigation, disclosure and
// destination glyphs, and the favourite toggle, whose meaning is universal
// on an icon-only button. KnownIcon answers true
// for these and for every icon in IconVocabulary.
var KnownGlyphs = []string{
	"more_horiz", "menu", "chevron_left", "chevron_right", "arrow_forward",
	"keyboard_arrow_up", "keyboard_arrow_down", "drag_indicator", "fullscreen",
	"visibility",
	// Destinations and the favourite toggle, recognised without a label on
	// an icon-only button (owner decision, 2026-11-25); mail, apps, widgets
	// and dashboard deliberately are not.
	"home", "notifications", "person", "star",
}

// LabelOnlyVerbs are the verbs that never become an icon, whatever the
// context, because the action is consequential: the user must read what the
// button does before pressing it.
var LabelOnlyVerbs = []string{
	"approve", "reject", "deny", "withdraw", "unregister", "accept", "adopt",
	"submit", "confirm", "sign in", "sign out", "apply",
}

// NormaliseLabel lower-cases text, trims surrounding space, and removes a
// trailing "…" or "..." — the form IconVocabulary labels are written in.
func NormaliseLabel(text string) string {
	s := strings.ToLower(strings.TrimSpace(text))
	s = strings.TrimSuffix(s, "…")
	s = strings.TrimSuffix(s, "...")
	return strings.TrimSpace(s)
}

// IconForLabel looks text up in IconVocabulary after normalising it, and
// returns the icon the verb becomes and where it is expected. ok is false
// when the verb is absent (it keeps its label).
func IconForLabel(text string) (icon string, where IconContext, ok bool) {
	n := NormaliseLabel(text)
	if n == "" {
		return "", Anywhere, false
	}
	for _, v := range IconVocabulary {
		if v.Label == n {
			return v.Icon, v.Where, true
		}
	}
	return "", Anywhere, false
}

// KnownIcon reports whether name is an icon IconVocabulary names or one of
// KnownGlyphs — a glyph universally recognised without a label.
func KnownIcon(name string) bool {
	if name == "" {
		return false
	}
	for _, v := range IconVocabulary {
		if v.Icon == name {
			return true
		}
	}
	for _, g := range KnownGlyphs {
		if g == name {
			return true
		}
	}
	return false
}
