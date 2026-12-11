# Sourced shell page lists — design note

Ticket-store filing is blocked (mci auth outage); this note holds the
spec until it can be filed verbatim. Status: row shape, envelope,
reconcile, and entry map are BUILT (with tests); dialog hosting and
live-MainPage wiring are specified next slices.

## Goal

One page list, three sources — hardcoded literals (today), plugin
describe answers, omni queries/functions — with per-role GUIs staying
separate hardcoded docs (visualizable, zero machinery) and roles
*within* one GUI as a Filter step on row roles.

## Row shape — built

`app/models.PageRow` + `ValidatePageRow`: stable contribution id
(`:`/`/` allowed, whitespace/`?` refused), title with ID fallback,
icon, served view with placeholder fallback, owning plugin,
roles-with-empty-means-all. Per-entry reasons; whole-answer rejection
forbidden.

## Envelope — built

Optional `pages: [{id, title, icon, view}]` inside `views.describe`
(`app/server/gql`: `DescribedPage`, `Describe` splitting views+pages,
`DescribePages`). One method, one key, no fallback; absent key
contributes nothing. `PageRowFromDescribed` maps entries (empty ids
derive as `plugin:<name>/<slug>`).

## Reconcile — built

`pages.ReconcileShellPages(doc, rows, mint, reg)` — pure doc surgery,
caller owns undo/refresh (the `ReskinRootShell` contract):

- Markers: `pageSourceProp` (`pageSource`) on contributed host
  children; hand-built pages (unmarked) never touched.
- Present rows refresh title/icon compare-before-write (idempotent:
  same rows twice mutate nothing); verbatim labels, even `""`.
- Missing rows mount at end of destinations via the gear adapters
  (`ShellCollectionFor` + `Mintable`), sorted by title among
  themselves; stub constructor when registered (`pluginType` lookup),
  else a bare placeholder retyped on a later pass (user children block
  the retype).
- Absent `plugin:` rows stay (disable keeps position/data; uninstall
  cleanup is explicit gear Remove). Absent host rows drop with
  nav/wires (data semantics).
- Destination rails only (`widgets.TabPageRails`/`TabChildPosAt`):
  spacers own no child, action menu hosts are chrome — carrying
  either duplicates chrome or misaligns labels.

## Entry-per-role — built (read path)

`entriesByRole` in `garnish.json` (`pages/project_open.go`):
role→entry file mapping with silent fallback to the default entry —
unknown roles, missing maps, and missing files can never brick open.
No writer UI yet (hand-edit the map).

## Dialog hosting — next slice (specified, not built)

Route the shell gear's "Bind to data…" at a new ConfigureShellPages
surface reusing `DataSourcePicker` kinds (Standalone literals =
today's popover; Omni table; Function) with a `PageRow` dataset
shape, saving back through `ReconcileShellPages` on commit. Sized
like the ButtonGroup/Container bindings (dedicated surface + gesture
tests) — deliberately not half-built here.

## Live MainPage — next slice (specified, not built)

Same query at boot (`gql` client already held), `shell.AddPage` per
contribution, disable→remove-with-position, re-enable→restore.
Blocked on content mounting: served-doc mounting is per-surface
today (`mountDetailView` pattern) with no generic renderer — lift
one or mount stub constructors per the scaffold pattern.

## Decisions log

- Query-is-manifest over config files and imperative APIs.
- Single envelope key; the legacy panels fallback stays frozen, never
  a pattern to repeat.
- Order: contributed block at end of destinations, sorted among new
  arrivals, existing pages untouched (user order wins); never
  query-completion order.
- Verbatim titles/icons (even empty); child-ID fallback only past the
  recorded arrays.
- Drawer-dismiss decode and `SetStartIcon`→`IconName` prop storage
  (sourcetrip rename-table path) were pre-existing round-trip bugs
  found by the reskin proof tests and fixed alongside.
