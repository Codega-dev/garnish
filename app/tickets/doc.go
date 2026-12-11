// Package tickets is garnish's ticket-kind registry: it maps a ticket row's
// kind slug to the bottom-panel spec that renders it, so the tickets page
// never names the kinds it can show.
//
// The Tickets anchor carries what all tickets share (kind, title, state,
// people); typed kinds (bugs, requirements, ...) and runtime
// TemplateTickets extend it. The queue reads the anchor; the panel reads
// the extension. A kind with no registered panel falls back to the base
// ("*") panel, which renders the anchor plus the generic data custom
// fields — so an instance without the mci vocabulary still works.
//
// **invariant:** Lookup never fails — an unknown kind resolves to the "*"
// base spec, and an unregistered base resolves to a synthetic anchor-only
// spec rather than a missing panel.
// **invariant:** NormalizeKind is total — a missing or non-string kind
// reports the bare anchor "ticket", never "".
package tickets
