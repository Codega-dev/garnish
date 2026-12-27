# scan-roots: which directories the conformance walk covers

`TestConformance` runs every static rule over `DefaultConfig`
(`conformance/config_default.go`): ten glimmer widget packages at Framework
tier (`dialogs`, `dock`, `editors`, `files`, `graphs`, `inputs`, `menus`,
`uml`, `datetime`, `charts`) and garnish code at Consumer tier. The garnish
side is `widgets/`, `cards/`, `pages/`, `docpage/`, `wikipage/`, `cmd/` plus eight `app/` UI packages:

Rule names: `scan`.

- `app/omniblocks`, `app/pagedesign`, `app/discussion`,
  `app/server/gqlsource`, `app/runsfeed`, `app/ticketchat`, `app/chatbackend`,
  `app/savedfilters` (`garnishAppUIPkgs`), and `cmd/` (the application main
  and every command tool; a tool that is deliberately not UI code is
  excluded per rule with a reason in `defaultExemptions()`).

These hold widget-building or widget-adapting UI code that lives under
`app/` by layering. Every other `app/` package is designer plumbing or data
and is named, with a reason, in `conformance/scan_complete_backlog.go`.
`cards/refscreens/` is tracked reference material and is scanned like any
other `cards/` code; its findings live in the exact backlogs.

## What the walk skips

`walkFiles` (`conformance/scan.go`) is recursive: nested directories are
covered, and **build tags do not matter** — every non-skipped `.go` file is
parsed whatever its build tags, including `shots`-tagged files and
`*_generated.go` output. Only three populations are skipped: `testdata`
directories, `_test.go` files, and review-mutant files (`*_mut.go`,
`*_mut_<op>.go` — temporary defect carriers, never shipped).

The hand-compose rule scans `*.glimmer.go` files too (only `Build()` and the
generated `bindData` may compose there) and no longer exempts `*_shot.go`
scaffolding — those findings are counted in its findings backlog. Only
`widgets/canvas.go` stays whole-file exempt with a written reason: the
designer canvas builds the edited document's widgets from runtime data.

## Parse-once cache

`walkFiles` parses each file once per process. The parse result (the
`*token.FileSet` and `*ast.File`) is cached process-wide by the file's
absolute path and reused only when the source bytes read on a later walk
are byte-equal to the cached ones; a changed file is re-parsed and the
entry replaced, so at most one entry per path ever exists. Concurrent
walks of the same path and content parse it only once — waiters receive
the leader's result. The shared AST, FileSet and source bytes are
read-only: every `walkFiles` callback treats them as such. Read and
parse errors still surface as the same `scan` Blocking findings.

Measured 2026-12-26, `go test -short -json -count=1 ./conformance`,
package-level `Elapsed` (seconds), five runs each:

- Baseline (before the parse-once cache): 41.83, 45.518, 38.176,
  32.937, 39.831 — median 39.831.
- Final (parse-once cache, bounded collection pool, TestMain priming of
  the gofmt and dual-wiring caches): 9.044, 8.922, 9.326, 9.692, 10.012 —
  median 9.326.

## The completeness test

Widening the roots only helps if a new package that builds widgets cannot
escape the scan. `TestEveryWidgetBuilderIsScanned`
(`conformance/scan_complete_test.go`) walks the garnish repo root, skipping
`.git`, `testdata`, `docs`, `conformance`, `research_notes`, `reports`,
`web`, colon-named directories, and every directory under a `DefaultConfig`
root (which now includes `cmd/`), and parses each remaining non-test
`.go` file. A file builds widgets when it contains a call
`<pkg>.New<Upper>...(` whose qualifier resolves (via the file's imports, or
the widget package's own base name, which covers the binding emitters whose
generated code carries the import) to a glimmer widget package, or any
`.AddChild(` site.

Every `DefaultConfig` root must exist. `TestDefaultConfigRootsExist`
(`conformance/default_config_roots_test.go`) checks each root's directory,
because a missing root otherwise turns into a Blocking `scan` "walk error"
finding from `walkFiles` instead of a clear failure. A renamed or removed
package must therefore be updated in `config_default.go` — remove the stale
root or rename it to the package that replaced it.

Each such file must be listed in `unscannedWidgetBuilders`
(`conformance/scan_complete_backlog.go`) with a one-line reason, else the
test fails naming the file. A listed file that no longer builds widgets, or
is gone, fails shrink-only ("remove it"). The extracted pure function
`widgetBuilders(root, skip)` has fixture tests: a constructor call is found,
`AddChild` alone is found, a composite literal without a constructor
(`inputs.Row{...}`) is not, and `_test.go` and `testdata` files are never
reported.
