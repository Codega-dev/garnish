package servedpage

import (
	"cmp"
	"log"
	"strings"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// Open asks o.Owner for its page kind, builds it and gives it to show. Where there is no
// such page to show, the View says so in its place, why, and what can be done: the person
// can ask again, and then show runs again with what came of it. So a host treats both
// alike; View.Missing tells them apart.
func Open(kind string, o Options, show func(*View)) {
	Source(o.Call, o.Owner, kind, func(source string, err error) {
		title, hint := "This page could not be loaded", ""
		switch {
		case err != nil:
			hint = sentence(cmp.Or(o.plain(err), "The server did not answer."))
		case source == "":
			title = "The server does not have this page"
			hint = "Its part “" + o.Owner + "” is missing, or older than this application. Whoever looks after the server can update it."
		default:
			view, bad := New(kind, source, o)
			if bad == nil {
				show(view)
				return
			}
			err = bad
			title = "This application cannot show this page"
			hint = "The server may be newer than the application. Reload or update the application, then try again."
		}
		log.Printf("servedpage: no page %q of %s: %s (%v)", kind, o.Owner, title, err)
		show(missing(kind, o, title, hint, func() { Open(kind, o, show) }))
	})
}

// Missing reports whether the view only says that there is no page to show.
func (v *View) Missing() bool { return v.missing }

// plain is why the owner did not answer, without what Source says about it.
func (o Options) plain(err error) string {
	return strings.TrimPrefix(err.Error(), "the pages of "+o.Owner+": ")
}

// sentence ends s with a full stop.
func sentence(s string) string {
	if strings.HasSuffix(s, ".") || strings.HasSuffix(s, "!") || strings.HasSuffix(s, "?") {
		return s
	}
	return s + "."
}

// missingPage is what shows in the place of a page.
const missingPage = `package views

type Missing struct{}

func (missing *Missing) Build() {
	missing.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	missing.SetLayoutCrossAlign(core.AlignCenter)
	served_missing := inputs.NewEmptyState("served-missing")
	served_missing.SetIcon("cloud_off")
	served_missing.SetStretch(1, 0)
	missing.AddChild(served_missing)
	served_missing_close := inputs.NewButton("served-missing-close", "Close")
	catalog.ApplyVariant(served_missing_close, "Button", "Text")
	missing.AddChild(served_missing_close)
}

const MissingBindings = ` + "`" + `{
  "Title": "Not available",
  "Width": "sm",
  "Wires": [
    {"SenderID": "served-missing", "Signal": "ActionClicked", "Command": "again"},
    {"SenderID": "served-missing-close", "Signal": "Clicked", "Command": "close"}
  ]
}` + "`"

func missing(kind string, o Options, title, hint string, again func()) *View {
	shut := o.Commands["close"]
	commands := Commands{"again": func(Args) { again() }, "close": func(Args) {
		if shut != nil {
			shut(nil)
		}
	}}
	v, err := New(kind+"-missing", missingPage, Options{Owner: o.Owner, Words: NewVocabulary("Container", "EmptyState", "Button"), Commands: commands})
	if err != nil {
		panic(err) // the source is the one above
	}
	v.missing = true
	at := core.FindByID(v, "served-missing").(*inputs.EmptyState)
	at.SetTitle(title)
	at.SetHint(hint)
	at.SetAction("Try again", "")
	core.FindByID(v, "served-missing-close").Base().SetVisible(shut != nil)
	return v
}
