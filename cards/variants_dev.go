package cards

// DevEditGlimmerVariants unlocks editing of glimmer's BUILT-IN variants in the
// Variants editor and writes each edit back into glimmer's canonical Go source
// (see app/glimmervariantsrc). It exists so the framework author can fix bugs and
// set the correct defaults for a shipped variant from the running designer.
//
// It is a DEVELOPMENT-ONLY capability: a normal build must ship it false so the
// shipped variants stay read-only (a user has no glimmer checkout to write to,
// and their designs must not silently re-tune the framework). It is hardcoded for
// now — a real toggle (build tag / env / settings) comes later.
//
// When true, two things change in the editor:
//   - built-in variant cells become editable (structural everywhere; STYLE only
//     for Container, whose per-variant styles are addressable source literals —
//     Button/IconButton/FAB styles come from shared token-derived factories with
//     no per-variant literal, so they stay read-only);
//   - an accepted edit is persisted to the glimmer source literal in place.
//
// Structural edits are live immediately (the catalog registry is the runtime
// source of truth). A Container STYLE edit is written to themes/build.go but does
// not repaint until garnish is rebuilt — the built-in style resolves from the
// compiled theme tables, not the variant's StyleLayer.
var DevEditGlimmerVariants = true
