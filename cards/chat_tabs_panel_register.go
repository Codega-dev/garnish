package cards

import (
	"example.com/garnish/app/chatprofiles"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
)

// init registers ChatTabsPanel in glimmer's catalog with one Feature,
// Profile, and one catalog.Variant per chat profile, so a page's glimmer
// file configures its chat declaratively —
// catalog.ApplyVariant(tabs, "ChatTabsPanel", "Planning") — instead of
// calling the typed SetProfile directly. glimmer stays ignorant of the
// panel (garnish calls the generic Register), as with TicketChatPanel
// (ticket_chat_panel_register.go), the precedent this follows.
//
// The panel is registered with an empty Category: it stays out of the
// glimmer palette sections, as before it had a catalog entry of its own.
// Registration carries the id-taking constructor, the "cards" qualifier
// and garnish's import path, so the .glimmer.go round trip resolves
// cards.NewChatTabsPanel("id") back to this entry, writes it the same
// way, and carries an applied variant as a catalog.ApplyVariant line
// (app/projectwidgets.registerChatTabsPanel). Tokens and session ids stay
// runtime state the host sets — tokens must never reach saved docs — so
// the entry has no Fields.
//
// Profile is a Feature, not a Field: it selects how the chat behaves (the
// model seat, the system prompt, the tools) and is never bound to data.
// Its options are chatprofiles.All(), the fixed profile table.
//
// Ships variants: Assistant, Planning, DesignIntake, Wiki.
func init() {
	profiles := chatprofiles.All()
	options := make([]catalog.FieldOption, 0, len(profiles))
	for _, prof := range profiles {
		options = append(options, catalog.FieldOption{Value: prof.Name, Label: prof.Label})
	}
	catalog.Register(catalog.Widget{
		Name:        "ChatTabsPanel",
		Summary:     "Chat sessions as tabs — each tab is a whole TicketChatPanel in built-in mode; host sets the scope via SetScope and calls Start.",
		Category:    "",
		Constructor: "NewChatTabsPanel",
		Qualifier:   "cards",
		ImportPath:  "example.com/garnish/cards",
		New:         func(id string) core.Widget { return NewChatTabsPanel(id) },
		Fields:      []catalog.FieldSpec{},
		Features: []catalog.FieldSpec{
			{
				Name: "Profile", Label: "Profile", Type: catalog.FieldEnum,
				Default: chatprofiles.Assistant,
				Options: options,
				Doc:     "Which chat this is: the seat its model runs in, its system prompt and its tools. A profile with a tier runs as the assistant until the chat plugin lists that tier.",
				Get:     func(w core.Widget) any { return w.(*ChatTabsPanel).Profile() },
				Set:     func(w core.Widget, v any) { w.(*ChatTabsPanel).SetProfile(v.(string)) },
			},
		},
	})

	for _, v := range []struct{ name, profile, summary string }{
		{"Assistant", chatprofiles.Assistant, "Ordinary chat on the default model, with the Model and Backend dropdowns."},
		{"Planning", chatprofiles.Planning, "Planning chat on the strong tier: discusses a change and files a program of plans."},
		{"DesignIntake", chatprofiles.DesignIntake, "Design-intake chat on the strong tier: describes a new design and files a Designs ticket."},
		{"Wiki", chatprofiles.Wiki, "Wiki chat on the default model: answers from the wiki's pages with sources."},
	} {
		catalog.RegisterVariant(catalog.Variant{
			Base:           "ChatTabsPanel",
			Name:           v.name,
			Summary:        v.summary,
			FieldOverrides: []catalog.FieldOverride{{Field: "Profile", Value: v.profile}},
		})
	}
}
