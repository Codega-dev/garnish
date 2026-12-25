// Edit this file visually:
//
//	GARNISH_OPEN=pages/access_add_people.glimmer.go go run ./cmd/garnish
package pages

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (accessAddPeople *AccessAddPeople) Build() {
	accessAddPeople.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	access_add_people_entries := inputs.NewChipInput("access-add-people-entries")
	access_add_people_entries.SetHelperText("Email, or @domain for everyone at a domain")
	access_add_people_entries.SetLabel("People")
	accessAddPeople.AddChild(access_add_people_entries)
	access_add_people_no_roles := inputs.NewLabel("access-add-people-no-roles", "This group has no roles yet.")
	access_add_people_no_roles.SetVisible(false)
	accessAddPeople.AddChild(access_add_people_no_roles)
	access_add_people_roles := inputs.NewRadioButton("access-add-people-roles", []string{})
	catalog.ApplyVariant(access_add_people_roles, "RadioButton", "Card")
	access_add_people_roles.SetVisible(false)
	accessAddPeople.AddChild(access_add_people_roles)
	access_add_people_what_title := inputs.NewLabel("access-add-people-what-title", "What happens")
	access_add_people_what_title.Typography = theme.UITextStyleTitle
	accessAddPeople.AddChild(access_add_people_what_title)
	access_add_people_what := inputs.NewLabel("access-add-people-what", "")
	access_add_people_what.Wrap = true
	accessAddPeople.AddChild(access_add_people_what)
	access_add_people_status := inputs.NewLabel("access-add-people-status", "")
	access_add_people_status.Typography = theme.UITextStyleCaption
	accessAddPeople.AddChild(access_add_people_status)

	// Wires
	access_add_people_entries.SubscribeChanged(func(_ []string) { accessAddPeople.onEntriesChanged() })
	access_add_people_roles.SubscribeChanged(func(v inputs.RadioChangeEvent) { accessAddPeople.onRoleChanged(v) })
}
