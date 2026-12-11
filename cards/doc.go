// Package cards holds garnish's reusable pure-composition units: cards
// stamped per row, kind, or host slot inside trees, boards, graphs,
// radios, dialogs, and ticket detail columns — the card itself, never
// its host layout.
//
// A card does no painting of its own (no Draw beyond delegate to an
// embedded container); every pixel comes from child widgets and cards.
// Rich Go behavior is fine — record bindings, publishers, per-kind
// ticket faces — as long as the unit stays host-driven and repeatable.
// Domain widgets with their own Draw (Canvas, ColorRamp) stay in
// widgets/; routed full views, dialogs included, live in pages/.
//
// The Training page's step cards (training_<state>.glimmer.go, one per
// workflow state of the run kind, plus training_new_run for the New run
// dialog) are the worked example of cards that all read one record. Each
// declares its Outlined stage-<state> Card in Build and exposes
// Refill(run, scores, labels); the page selects one run ticket and refills
// every card from it, so a card never fetches its own copy of the row.
//
// The designer's own chrome (Inspector, Palette, Variants,
// SignalConnector, GlimmerView, FileBrowser, PrintPreview, PluginConfig,
// CommentPanel, HandlerPicker, the materializer) lives here because it
// composes; it is mounted by the Designer page, not stamped per row, and
// the .glimmer.go ones are designer-editable like any card.
//
// **invariant:** every exported card type is nil-tolerated on its
// designer-resolved controls — Build is designer-editable, so a renamed
// or deleted control degrades to a card that lacks that piece rather
// than panicking on a hot path.
package cards
