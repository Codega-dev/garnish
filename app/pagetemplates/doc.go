// Package pagetemplates is the named-layout tier above pagegen's block
// composites: a Template is a whole page arrangement whose data blocks name
// slots instead of entities, so one template serves whatever entity a caller
// binds into it.
//
// Instantiating a template substitutes each slot's placeholder entity into the
// layout and runs pagegen's resolver. What comes back is an ordinary
// *pagegen.Page — a document that already renders with sample data, and that
// already carries the bindable nodes a binding UI needs to attach real queries
// to. Nothing here paints, queries, or writes files: the caller decides whether
// to emit the page, bind it, or discard it.
//
// The slot indirection is the whole point. A page template that hardcoded its
// entity would be a fixture; one that names "$items" is a shape that the
// designer's picker, the binding wizard, and the page-generation pipeline can
// each fill from a different direction.
//
// **invariant:** every slot a registered Template's layout references (as
// Block.Entity "$name") is declared in that Template's Slots, and every
// declared slot is referenced by the layout and carries a placeholder
// EntitySpec — so Instantiate always has an entity to substitute, never
// resolves a dangling reference, and never offers a binding step that would
// wire nothing.
// **invariant:** template IDs are unique across the registry and stable across
// runs, and All/Curated return templates in ID order — generated artifacts
// (thumbnails, embeddings) key on that order.
package pagetemplates
