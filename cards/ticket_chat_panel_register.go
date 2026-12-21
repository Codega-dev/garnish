package cards

import (
	"example.com/garnish/app/chatprofiles"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
)

// init registers TicketChatPanel in glimmer's catalog with one Feature,
// Profile, and one catalog.Variant per chat profile, so a page's glimmer
// file configures its chat declaratively —
// catalog.ApplyVariant(chat, "TicketChatPanel", "Planning") — instead of
// calling the typed SetProfile directly. glimmer stays ignorant of the
// panel (garnish calls the generic Register), as with FontCard
// (font_card_variants.go), the precedent this follows.
//
// The panel is registered with an empty Category: it stays out of the
// glimmer palette sections, as before it had a catalog entry of its own.
// Registration carries the id-taking constructor, the "cards" qualifier
// and garnish's import path, so the .glimmer.go round trip resolves
// cards.NewTicketChatPanel("id") back to this entry, writes it the same
// way, and carries an applied variant as a catalog.ApplyVariant line
// (app/projectwidgets.registerTicketChatPanel). The ticket, endpoint and
// token stay runtime state the host sets — tokens must never reach saved
// docs — so the entry has no Fields.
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
		Name:        "TicketChatPanel",
		Summary:     "Ticket-thread chat — host sets the ticket via SetRecordID; endpoint and token read app settings, and the thread streams live below.",
		Category:    "",
		Constructor: "NewTicketChatPanel",
		Qualifier:   "cards",
		ImportPath:  "example.com/garnish/cards",
		New:         func(id string) core.Widget { return NewTicketChatPanel(id) },
		Fields:      []catalog.FieldSpec{},
		Features: []catalog.FieldSpec{
			{
				Name: "Profile", Label: "Profile", Type: catalog.FieldEnum,
				Default: chatprofiles.Assistant,
				Options: options,
				Doc:     "Which chat this is: the seat its model runs in, its system prompt and its tools. A profile with a tier runs as the assistant until the chat plugin lists that tier.",
				Get:     func(w core.Widget) any { return w.(*TicketChatPanel).Profile() },
				Set:     func(w core.Widget, v any) { w.(*TicketChatPanel).SetProfile(v.(string)) },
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
			Base:           "TicketChatPanel",
			Name:           v.name,
			Summary:        v.summary,
			FieldOverrides: []catalog.FieldOverride{{Field: "Profile", Value: v.profile}},
		})
	}
}
