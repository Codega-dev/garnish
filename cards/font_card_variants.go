package cards

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
)

// init installs one catalog.Variant per archetype, so the Theme page
// configures a card's archetype declaratively —
// catalog.ApplyVariant(card, "FontCard", "Button") — instead of reaching for the
// typed SetArchetype directly. glimmer stays ignorant of FontCard (garnish calls
// the generic Register), so this respects the no-leaky-abstractions rule; per
// CLAUDE.md §5, projects register their own variants.
//
// FontCard itself is registered with an empty Category: it stays out of the
// widget palette — a Theme-page-internal tool, never drag-dropped. It is
// constructed with an id (NewFontCard(id)) and registered through the catalog,
// not as a project widget: the id-taking constructor, the "cards" qualifier
// and garnish's import path keep the .glimmer.go round trip resolving
// cards.NewFontCard("id") back to this entry and, unlike the generated
// project-widget builders, carry an applied variant as a catalog.ApplyVariant
// line (app/projectwidgets.registerTicketChatPanel is the precedent), so a
// page's catalog.ApplyVariant(card, "FontCard", "<Archetype>") survives a
// designer save. Registration also anchors the variants below, which require
// a registered base.
//
// The Archetype override is the structural half of each variant (it swaps the
// preview specimen and toggles the block-text controls — a variant covers
// behaviour, not just paint).
//
// Ships variants: Text, Button, Tooltip, Overline, Placeholder, Code.
func init() {
	catalog.Register(catalog.Widget{
		Name:        "FontCard",
		Summary:     "Per-role type specimen editor — archetype-driven preview plus size / weight / font / colour controls.",
		Category:    "",
		Constructor: "NewFontCard",
		Qualifier:   "cards",
		ImportPath:  "example.com/garnish/cards",
		New:         func(id string) core.Widget { return NewFontCard(id) },
		Fields:      []catalog.FieldSpec{},
		Features: []catalog.FieldSpec{
			{
				Name: "Archetype", Label: "Archetype", Type: catalog.FieldEnum,
				Default: FontArchetypeText,
				Doc:     "Which specimen the card previews and which controls it exposes.",
				Get:     func(w core.Widget) any { return w.(*FontCard).archetype },
				Set:     func(w core.Widget, v any) { w.(*FontCard).SetArchetype(v.(FontArchetype)) },
			},
		},
	})

	for _, a := range []FontArchetype{
		FontArchetypeText,
		FontArchetypeButton,
		FontArchetypeTooltip,
		FontArchetypeOverline,
		FontArchetypePlaceholder,
		FontArchetypeCode,
	} {
		catalog.RegisterVariant(catalog.Variant{
			Base:           "FontCard",
			Name:           a.String(),
			Summary:        "FontCard " + a.String() + " archetype.",
			FieldOverrides: []catalog.FieldOverride{{Field: "Archetype", Value: a}},
		})
	}
}
