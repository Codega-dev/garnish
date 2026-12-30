package servedpage

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/inputs"
)

// Focus gives the keyboard to the first text field that the page shows, for a host that
// has just opened a page to fill in. Without one it changes nothing. The command "toggle"
// does the same with what it shows.
func (v *View) Focus() { focusIn(v) }

func focusIn(at core.Widget) bool {
	if !at.Base().IsVisible() {
		return false
	}
	if field, ok := at.(*inputs.TextInput); ok && field.Enabled {
		dispatch.SetFocus(field)
		return true
	}
	for _, child := range at.Base().Children() {
		if focusIn(child) {
			return true
		}
	}
	return false
}
