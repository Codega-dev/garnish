package servedpage

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

const openable = `package views

type P struct{}

func (p *P) Build() {
	p_note := inputs.NewLabel("p-note", "Here")
	p.AddChild(p_note)
}
`

// Whatever is wrong with a page, the person is told so in its place, in words that say
// what to do, and may ask again.
func TestOpen_SaysWhatIsWrong(t *testing.T) {
	answer := func(source string) json.RawMessage {
		raw, _ := json.Marshal(map[string]any{"views": []any{map[string]any{"kind": "p", "source": source}}})
		return raw
	}
	for name, c := range map[string]struct {
		raw         json.RawMessage
		err         error
		title, hint string
	}{
		"no answer":          {nil, errors.New("the line is cut"), "This page could not be loaded", "the line is cut."},
		"no words":           {nil, errors.New(""), "This page could not be loaded", "The server did not answer."},
		"an older owner":     {json.RawMessage(`{"views":[{"kind":"q","source":"x"}]}`), nil, "The server does not have this page", "Its part “shop” is missing, or older than this application. Whoever looks after the server can update it."},
		"a page of no shape": {answer("package views"), nil, "This application cannot show this page", "The server may be newer than the application. Reload or update the application, then try again."},
	} {
		t.Run(name, func(t *testing.T) {
			var shown []*View
			closed, there := 0, false
			o := Options{Owner: "shop", Words: NewVocabulary("Label"), Commands: Commands{"close": func(Args) { closed++ }}}
			o.Call = func(handler string, _ map[string]any, done func(json.RawMessage, error)) {
				if handler != "shop.views.describe" {
					t.Errorf("asked %q", handler)
				}
				if there {
					done(answer(openable), nil)
					return
				}
				done(c.raw, c.err)
			}
			Open("p", o, func(v *View) { shown = append(shown, v) })
			if len(shown) != 1 || !shown[0].Missing() || len(shown[0].Gaps()) > 0 {
				t.Fatalf("shown %v", shown)
			}
			says := core.FindByID(shown[0], "served-missing").(*inputs.EmptyState)
			if says.Title != c.title || says.Hint != c.hint || says.ActionText != "Try again" {
				t.Errorf("it says %q, %q and offers %q", says.Title, says.Hint, says.ActionText)
			}
			core.FindByID(shown[0], "served-missing-close").(*inputs.Button).TriggerClick()
			shown[0].Refresh() // asks nothing: there are no lists
			there = true
			core.FindByID(says, "served-missing-action").(*inputs.Button).TriggerClick()
			if closed != 1 || len(shown) != 2 || shown[1].Missing() || core.FindByID(shown[1], "p-note") == nil {
				t.Errorf("closed %d times, shown %d", closed, len(shown))
			}
		})
	}
}

// A host with no way to put a page away has no button for it.
func TestOpen_NothingToClose(t *testing.T) {
	var v *View
	Open("p", Options{Owner: "shop", Words: NewVocabulary("Label"), Call: func(_ string, _ map[string]any, done func(json.RawMessage, error)) { done(nil, errors.New("no")) }},
		func(got *View) { v = got })
	if core.FindByID(v, "served-missing-close").Base().IsVisible() {
		t.Error("a button that does nothing")
	}
}
