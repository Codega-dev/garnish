package pages

import "github.com/ricochet2200/glimmer/inputs"

// textOf reads a TextInput's text, tolerating a nil widget (a renamed id).
// Shared by the data pages (groups, templates, tickets, …).
func textOf(in *inputs.TextInput) string {
	if in == nil {
		return ""
	}
	return in.Text()
}

// clearInput blanks a TextInput and schedules a repaint. Shared by the data
// pages alongside textOf.
func clearInput(in *inputs.TextInput) {
	if in == nil {
		return
	}
	in.SetText("")
	in.Repaint()
}
