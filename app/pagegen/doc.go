// Package pagegen assembles an abstract PageSpec — the output of a
// design-stage model that knows nothing about the omni DSL or the glimmer
// catalog — into the two concrete artifacts a running garnish app needs: omni
// schema DSL text (the data half) and a models.Document that emits a
// .glimmer.go file and binds to the applied schema (the layout half).
//
// pagegen is the deterministic rung of a repair ladder. It contains no model
// and makes no network calls of its own: it maps what it can from tables,
// aliases, and defaults, and reports what it could not map as a []Gap for a
// caller (mci) to hand to a model. That split is why every mapper here returns
// (result, []Gap) instead of an error for ambiguous input — a spec that is
// merely under-specified must still produce a schema and a page.
//
// **invariant:** every exported mapper is deterministic — the same spec and
// options always produce byte-identical output and the same gaps, in a stable
// order. No map iteration, no clock, no randomness reaches the output.
// **invariant:** exported mappers never fail on ambiguous or malformed input.
// They repair what they can and drop what they cannot, and every choice that
// discards something the spec said, or invents something the spec did not,
// arrives as a Gap. (Filling in what the grammar unconditionally requires — a
// surrogate primary key, a table's timestamps — is recorded in the result's
// mapping instead, since there is no question there for anyone to answer.) A
// returned error means the generated artifact is structurally broken or the
// caller's environment failed, never that the spec was poor.
//
// A page built from a finished design's anatomy (TranslateAnatomy, then
// Generate) holds one more promise: the build is the design.
//
// **invariant:** the emitted id is the anatomy id. A design layout
// (PageLayout.FromDesign) constructs every widget under its row's id, verbatim
// — no page-name prefix, no renumbering — because that id is what the handover
// and design_verify join on. The page name prefixes ids only for layouts that
// are not built from a design, and where a host wants a prefix it applies one
// itself (views.PrefixIDs). An id the build cannot keep as written is a Gap
// naming what it became.
// **invariant:** the root row is a widget. The design's root is constructed
// with its own layout and added as the receiver's single child, so a verifier
// walking parents reaches every row from the receiver.
// **invariant:** a design's variants, sizes, ratios and column titles are
// emitted as drawn. A variant on any widget, the scaffold included, is the same
// catalog.ApplyVariant call (an unknown one is a Gap, never a drop); a
// Splitter's ratio and orientation are set by constant name; a table's `columns`
// are its headers and nothing from a bound entity adds to or renames them.
// Fixed sizes are emitted as literals — SetFixedSize(0, 160), never
// theme…Space(n) arithmetic — because the designer's round trip drops a
// computed size and keeps a literal.
// **invariant:** a subtree the design names as a card builds as its own file.
// A row carrying `card` (or whose board differs from its parent's) becomes
// cards/<name>.glimmer.go in package cards, a Build() on the type goread derives
// from the file stem; the page constructs it by its constructor where the row
// sat. The rows inside keep their anatomy ids; the card instance in the page
// takes its own id, so no two widgets share one.
// **invariant:** a source that is not a table is not queried. A dataset of kind
// rpc (a reverse-RPC reply) reaches no schema block, no Dataset, no gqlsource
// and no column prefetch; its regions get a record type and one typed setter
// each for the host to call, and the binding ledger cites it as
// "rpc <name>.<path>". The caller's catalog wins a name clash with the
// anatomy's dataset, and the report says where the two disagreed.
package pagegen
