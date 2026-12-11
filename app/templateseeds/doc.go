// Package templateseeds is garnish's reusable process-template library: a
// template seed is one epic hierarchy (epic plus its tasks, to any depth)
// stored as a flat JSON array under the project's template-seeds folder,
// one subdirectory per template. Seeds render through the same project
// widgets as live tickets but never live in the tickets tables, so no
// board, filter, or burndown query ever needs a "not a seed" clause.
//
// Cloning replays the seed parent-first with local keys remapped to new
// ticket IDs; template verbs (new/duplicate/instantiate actions) stay
// nullary with operands from Deps, so menus, palette picks, and agent
// turns fire the same actions.
//
// **invariant:** Save never persists an invalid Seed — Validate gates
// every write, so a file on disk always loads.
// **invariant:** List returns slugs in sorted order with per-slug rejection
// reasons, and CreateOrder always emits parents before children — cloning
// never names a parent that does not exist yet.
package templateseeds
