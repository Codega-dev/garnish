# Package docs

Every garnish package carries a `doc.go` whose package comment states the
package's invariant with an `**invariant:**` line — the same convention
glimmer requires of its own code (see glimmer's Contributing, "Documenting
invariants"). Binaries are the exception: a whole-program invariant belongs
in `cmd/<binary>/main.go` (a package comment or a `func main` comment), not
in a package `doc.go` (see [garnish conventions](../conventions.md#app-level-invariants-live-in-maingo)).
A package with genuinely no package-wide invariant writes the escape phrase
`**invariant:** none — see individual exported symbols.` — saying "none" is
a decision someone made, and an empty `doc.go` is not.

## What is required where

- Every directory holding at least one non-test `.go` file must hold a
  `doc.go` whose parsed package comment contains `**invariant:**`.
  Out of scope: everything under `cmd/`, `docs/`, `web/`, `reports/`,
  `research_notes/`, `testdata` directories, `.git`, and directories whose
  name contains a colon. Tracked reference screens under `cards/refscreens/`
  have their own `doc.go` per package and are scanned like any other package.
- Every `cmd/<name>/` directory's non-test files must carry `**invariant:**`
  in a comment attached to the package clause or to `func main`.

## The two backlogs

Both lists are shrink-only: never add an entry.

- `conformance/pkgdoc_backlog.go` (`pkgDocBacklog`): the 61 pre-existing
  package violators (60 without a `doc.go`, 1 whose `doc.go` lacks the line).
- `conformance/pkgdoc_backlog.go` (`cmdInvariantBacklog`): the 19
  pre-existing binaries with no package or `func main` invariant.

## How to retire an entry

1. Write the invariant: add (or fix) the package's `doc.go` package comment
   so it carries an `**invariant:**` line, or add the binary's invariant to a
   package comment or the `func main` comment in `cmd/<binary>/main.go`.
   Write no other `doc.go` on the way past.
2. Delete that directory's entry from the backlog map.
3. Run the gate: `go test -short ./conformance/` — the corresponding
   `TestEveryGarnishPackageHasADocInvariant` /
   `TestEveryCmdPackageStatesAnInvariant` fails on an unlisted violator and
   fails on a listed entry that now passes (or no longer exists), so a
   forgotten deletion is caught in both directions.

The type-level half of glimmer's `doc-invariant` rule (every exported
stateful type carries an invariant) is deliberately not extended to garnish:
package composition, not contract definition, is what garnish packages do.
