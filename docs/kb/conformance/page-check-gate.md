# Page-check gate: one sweep over every designed page, shrink-only

The page checks (`clipping`, `text-truncation`, `unbound-view`,
`empty-container`, `widget-overlap`, `off-grid-spacing`, the six button
rules, and the rest in `conformance/pagecheck`) are mostly Advisory rules
that run
through `CheckGlimmerFile` (document tier: parse, materialize headless,
preview, lay out at `DefaultPageW` x `DefaultPageH` = 1000x700, capped on
each axis by the maximum the root declares, so a card with a fixed size is
judged at that size) and
`CheckWidget` (live tier: judge an already-built widget). Before this gate,
they ran from exactly three places, and none of them gated anything:

Rule names: `chip-contrast`, `ragged-width`, `redundant-nesting`, `text-contrast`, `touching-buttons`.

`row-alignment` is the exception to the Advisory pattern above: it is
Blocking. `CheckRowAlignment` (`conformance/pagecheck/rowalignment.go`) wraps
glimmer's `layoutcheck.MisalignedRows` over the laid-out tree in every state
the sweep visits (each tab, via `checkTree`'s `eachState`), and reports each
pair in plain words — the two widgets, the row that holds them, and how many
pixels their alignment-box centres are apart. The alignment box is a button's
frame, a field's box less its `AlignBoxer` insets, a `TextPainter`'s single
painted line, or any other widget's bounds; pairs within 2px are aligned.
What it skips: multi-line or stacked text, items taller than 64px, invisible
widgets, and diagram or graph canvases. The sweep is clean for it — no
backlog entries — so a new finding blocks until the row is aligned.

- `TestCheckGlimmerFile_ScanPages` and `TestButtonRulesOverPages` globbed
  `../../pages/*.glimmer.go` and `../../cards/*.glimmer.go`: one directory
  level, so a nested `cards/<name>/*.glimmer.go` was never reached. Both
  logged findings and asserted nothing (`TestButtonRulesOverPages` is also
  skipped under `-short`).
- Each page's own test calls `CheckGlimmerFile` and decides for itself what
  a finding means (a page test may turn a finding into `t.Logf` and nothing
  objects).
- `cmd/redesign-gate`, run by hand.

So a page could ship any number of findings and a new one cost nothing.
The fix is the pattern `hand-compose` already uses: one central test, a
shrink-only count per file, failure on a rise.

## The gate

`TestEveryDesignedPageIsPageChecked` (`conformance/pagecheck/sweep_gate_test.go`)
walks every `*.glimmer.go` under `cards/`, `docpage/`, `pages/`, `widgets/` and `wikipage/`
recursively (`filepath.WalkDir`, skipping directories named `testdata`;
fail if it found none), runs `CheckGlimmerFile` at the default page size on
each, and counts findings per file per rule. `TestRegisteredCardsPassLivePageChecks`
does the same over the live tier: for each `cards/*.glimmer.go` whose
`Build` receiver (`models.OwnBuildReceiver`) is a key of
`projectwidgets.Builders`, and the bind panels, built with a zero `cards.BindEnv` through `panelBuilders`, it builds the widget (a constructor that panics
headless is skipped with a `t.Logf`, never a pass by silence) and runs
`CheckWidget`. Pages receivers are live-checked too, from inside package
`pages`: `TestRegisteredPagesPassLivePageChecks`
(`pages/pagecheck_live_test.go`) builds every `pages/*.glimmer.go` whose
`Build` receiver is a key of `projectwidgets.Builders` and judges the
compiled widget with `CheckWidget`, comparing the per-file per-rule counts
against the shrink-only `pagesLiveBacklog`
(`pages/pagecheck_live_backlog_test.go`) with the same contract: never add
or raise an entry; a page leaves the map by fixing the page.

Comparison is the pure function `compareToBacklog(found, backlog, existing)`:
a count above its entry, a finding with no entry, a count below its entry
(fail with "lower the entry") and an entry for a file that no longer exists
(or that now has no finding) all fail, with the findings printed (capped at
five per file-rule). A file that does not parse must be listed in `sweepUnparsed`
with a reason; an unlisted parse failure fails, and a listed file that now
parses fails ("remove it").

The two pre-existing sweeps found the same population after this plan:
`TestCheckGlimmerFile_ScanPages` and `TestButtonRulesOverPages` use the
shared `designedPageFiles(t)` helper. Neither gains an assertion; they stay
reports.

## The backlog and how to burn it down

`sweep_backlog.go` holds `sweepBacklog` (document tier: file to rule to
count, seeded from a full-tier run: about 125 findings in 41 files),
`liveBacklog` (live tier: file to rule to count for registered cards) and
`sweepUnparsed` (the three pages that do not parse headless:
`pages/models.glimmer.go`, `pages/theme_page.glimmer.go`,
`pages/training.glimmer.go`, each with its "no catalog entry registered"
reason).

Never add or raise an entry. The live tier's `empty-container` and
`unbound-view` entries were seeded once, on the day the sibling-lookup
excuse was retired for built widgets (owner decision 2026-12-03), and that
seeding does not repeat. A file leaves the map by fixing the page; when
a count falls, lower or delete the entry. Tracked reference screens under
`cards/refscreens/` are swept like any other `cards/` pages, so any page
finding there is listed by its exact count or fixed.
Directories named `testdata` are skipped by the walk and never listed.

## The `-short` changed-files tier

The loop gate is `go test -short ./...`, and a full sweep materializes every
page (about a minute), so under `-short` both sweeps run only the
`.glimmer.go` files git reports as modified or untracked:
`changedGlimmerFiles(t)` (`conformance/pagecheck/changed_test.go`) reads
`git status --porcelain=v1 -uall` plus `git diff --name-only HEAD`, keeps
paths under `cards/`, `docpage/`, `pages/`, `widgets/`, `wikipage/` that still exist, and `t.Skip`s
when git is unavailable. Comparison is against the backlog entries for those
files only; a new file has no entry, so any finding fails it. On a clean
checkout the set is empty and the test passes at once.
