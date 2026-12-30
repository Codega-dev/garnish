package servedhost

import (
	"encoding/json"

	"example.com/garnish/app/servedpage"
	"github.com/ricochet2200/glimmer/core"
)

// Gaps are what the page kind of owner with this source has and an application with words
// has not, for the application's test: such parts are missing on the screen. slots are those
// that the application fills. The commands are copy, message, save, open and close. It takes the
// application to give Options.Subscribe, which a page with a list that has On needs.
//
// **On error:** the source is no page, or binds what is not there.
func Gaps(owner, kind, source string, words *servedpage.Vocabulary, slots ...string) ([]string, error) {
	o := servedpage.Options{Owner: owner, Words: words, Commands: servedpage.Commands{}, Slots: map[string]func(servedpage.Args) core.Widget{},
		Call:      func(string, map[string]any, func(json.RawMessage, error)) {},
		Subscribe: func(string, func()) func() { return func() {} },
		Confirm:   func(servedpage.Question, func()) {}, PickFile: func([]string, func(string, []byte, error)) {}}
	for _, name := range []string{"copy", "message", "save", "open", "close"} {
		o.Commands[name] = func(servedpage.Args) {}
	}
	for _, name := range slots {
		o.Slots[name] = func(servedpage.Args) core.Widget { return nil }
	}
	v, err := servedpage.New(kind, source, o)
	if err != nil {
		return nil, err
	}
	defer v.Close()
	return v.Gaps(), nil
}
