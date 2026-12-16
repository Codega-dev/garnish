package views

import (
	"example.com/garnish/app/catalog"
)

// TicketDetailsType names the served-doc node a view file places to host
// the default ticket detail view (cards.TicketDetails) inside its own
// layout: the file declares NewTicketDetails("details") where it wants
// the part, and the host renderer fills that slot with the selected
// ticket, driven by the same SetRow/SetRecordID the tickets host calls
// on the view.
const TicketDetailsType = "TicketDetails"

// RegisterStagedHosts teaches a widget registry the served-doc staging
// slots: Evidence, BeforeAfter, LiveWidget, and TicketDetails. These are not widgets —
// the renderer fills their host containers per scope row (see
// evidence.go, beforeafter.go, live.go, and widgets/staged.go) — but a
// served .glimmer.go view must be able to DECLARE them in Build(), and
// goread resolves every constructor through the registry. Without an
// entry the parse fails with "no catalog entry registered", which is why
// the bugs and requirements views stayed JSON long after their siblings
// migrated.
//
// The entries are parse-only by construction: materialize short-circuits
// staged node types to empty hosts before consulting the registry
// (widgets/materialize.go), and the live/evidence passes bind by node
// type plus id. Qualifier "views" names the spelling's home (the served
// files' package); the served files call them bare (NewEvidence(...)),
// matching the same-package idiom, and goread matches constructors by
// bare name. Register on the view-parsing registry (pages.viewGoReg),
// never globally — the designer palette must not offer staging slots as
// droppable widgets.
func RegisterStagedHosts(reg *catalog.Registry) {
	reg.Register(&catalog.Entry{
		Type:            EvidenceType,
		Description:     "Renderer staging slot: the ticket finding's pictures and facts, staged per scope row.",
		Constructor:     "NewEvidence",
		Qualifier:       "views",
		AcceptsChildren: false,
	})
	reg.Register(&catalog.Entry{
		Type:            BeforeAfterType,
		Description:     "Renderer staging slot: the ticket's before/after component pair, staged per scope row.",
		Constructor:     "NewBeforeAfter",
		Qualifier:       "views",
		AcceptsChildren: false,
	})
	reg.Register(&catalog.Entry{
		Type:            LiveWidgetType,
		Description:     "Renderer staging slot: one interactive instance of the component the scope row names.",
		Constructor:     "NewLiveWidget",
		Qualifier:       "views",
		AcceptsChildren: false,
	})
	reg.Register(&catalog.Entry{
		Type:            TicketDetailsType,
		Description:     "Renderer staging slot: the default ticket detail view, placed where the file declares it.",
		Constructor:     "NewTicketDetails",
		Qualifier:       "views",
		AcceptsChildren: false,
	})
}
