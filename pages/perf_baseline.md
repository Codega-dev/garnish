# pages suite performance baseline — Plan 942.1

Measured 2026-12-09 (~11:20 -04) in the plan-942-t1 worktree. This file is the
measurement record for choosing safe cuts to `go test -short ./pages/`; it
changes no code.

## Provenance

Plan 930's hand-off for bug `170cac04-1123-47fc-951b-3c8ce0bcc675` (the
judge/accept comment plus its task 3 output) was not reachable from this run:
the bug id appears nowhere in this worktree, no `mci` binary or `mci_*` tool is
available here, and the resident MCP endpoints (localhost:8080, :8091) answer
`auth: missing bearer token` with no credential in the run's environment.
Both lists below were therefore **regenerated from scratch**, as the plan
permits.

Historical context only: Plan 930 cut `go test -short -count=1 ./pages/` from
45.3s to **39.1s at load about 2**. That number is not a comparison basis; the
valid comparison is the fresh before pair below against a fresh after run, each
with its load line, back to back at load under 5.

## Machine state

- `nproc` = 24; environment sets `GOMAXPROCS=4` and
  `GOFLAGS=-trimpath -timeout=43m0s`.
- Step 2 reading at run start: `6.75 6.66 5.44 11/1065 103` (load was above 5;
  measurement runs were started only once the 1-minute load dropped under 5).

## Fresh before run (step 3)

- Command: `go test -short -count=1 -v -json ./pages/` (JSON saved to
  `/tmp/pages-short.json`).
- Package result: **pass, Elapsed = 39.529s**.
- `/proc/loadavg` immediately before: `4.24 5.64 5.21 11/1011 170`
- `/proc/loadavg` immediately after: `3.16 5.20 5.08 4/1006 355`
- 1223 top-level pass/fail tests, 14 skipped. The top 60 below sum to 30.60s,
  77% of the suite; the two largest entries alone are 14.31s.

### Fresh sorted top-60 top-level tests (elapsed seconds, descending)

Taken from the `elapsed` field of each top-level `pass`/`fail` action in the
`-v -json` stream. Exact `TestXxx` names:

| # | Test | Seconds |
|---|------|---------|
| 1 | TestPageOpen_LaysOutAtEverySize | 8.06 |
| 2 | TestShell_IsFreedWhenItsTestEnds | 6.25 |
| 3 | TestShell_HeapBudget | 1.99 |
| 4 | TestPluginsTabs_SwitchWithMciSelectedFinishes | 1.45 |
| 5 | TestDesignsPage_Goldens | 0.63 |
| 6 | TestDesigner_ThemePageReseedsAfterMutation | 0.56 |
| 7 | TestBoard_ExtrasOneRequestPerLoad | 0.54 |
| 8 | TestDesigner_TabSwitchActivatesCanvas | 0.53 |
| 9 | TestShellPresence_FlipBackHidesMovesSelectionAndUnregisters | 0.49 |
| 10 | TestDesigner_ExplorerRenameIgnoresUnrelatedTabs | 0.42 |
| 11 | TestDesigner_OpenSamePathActivatesExisting | 0.42 |
| 12 | TestDesigner_OpenTwoFilesYieldsTwoNewTabs | 0.37 |
| 13 | TestDesigner_DirtyCanvasLabelsListsOnlyDirtyTabs | 0.37 |
| 14 | TestBoard_ExtrasWaitForTheLaneScope | 0.36 |
| 15 | TestConfigureDataDesignerJourney_GearToTick | 0.33 |
| 16 | TestPageOpen_UmlDiagramIsVisibleOnScreen | 0.33 |
| 17 | TestDesigner_ExplorerRenameUpdatesTab | 0.32 |
| 18 | TestPickerFindsEveryTemplateByName | 0.31 |
| 19 | TestRegisteredPagesLiveSweepBuildsMostPages | 0.31 |
| 20 | TestDesigner_ExplorerDirRenameUpdatesNestedTabs | 0.30 |
| 21 | TestMainPage_GoFormatRoundTrip | 0.29 |
| 22 | TestMainPage_GoFormatPreservesUserHelpers | 0.28 |
| 23 | TestMainPage_CanvasResetRebuildsFromDoc | 0.28 |
| 24 | TestRegisteredPagesPassLivePageChecks | 0.28 |
| 25 | TestDesigner_RenameCanvasFileMovesFileAndTab | 0.27 |
| 26 | TestBindingDialog_FoldedTargetsOpenTheShell | 0.26 |
| 27 | TestShellPresence_AbsentAtStartHidesDevTabsAndHotkey | 0.25 |
| 28 | TestPluginsPage_RosterFillsThePage | 0.23 |
| 29 | TestDesigner_InspectorSwatchSurvivesMutationMidPick | 0.22 |
| 30 | TestMainPage_BuildReportAlert | 0.21 |
| 31 | TestDesigner_RenameCanvasFileRejectsCollision | 0.20 |
| 32 | TestBoard_CardChangedFollowsTheMinute | 0.18 |
| 33 | TestInspectorGear_ClickWithHandDrift_RealLoop | 0.18 |
| 34 | TestPages_ParseRoundTripsToTemp | 0.18 |
| 35 | TestFilterToggle_DebouncesReflow | 0.16 |
| 36 | TestActionFocus_FileSaveRoutesByFocus | 0.15 |
| 37 | TestOpenBindingWizard_RoutesEveryWidgetToTheShell | 0.15 |
| 38 | TestGroupFilter_PersistsToDoc | 0.15 |
| 39 | TestGroupPanel_SelectionHidesNodes | 0.15 |
| 40 | TestFilterToggle_DebouncesSave | 0.15 |
| 41 | TestTogglePin_DebouncesSave | 0.15 |
| 42 | TestDrafts_ExploreListEdges | 0.15 |
| 43 | TestShell_CachedLayerBudget | 0.14 |
| 44 | TestWire_FindByIDTargetsExist | 0.13 |
| 45 | TestShellBuildsGoThroughTheCounter | 0.12 |
| 46 | TestHistory_EmptyLogIsSilent | 0.11 |
| 47 | TestGPUQueueConstructionFetchesNothing | 0.10 |
| 48 | TestPickerAlwaysHasASelectionWhenThereAreResults | 0.10 |
| 49 | TestMaterialize_ChatOpaqueBuildsRealWidgets | 0.10 |
| 50 | TestMaterialize_ChatMessageCardOpaqueBuildsRealWidgets | 0.10 |
| 51 | TestMainPage_LayoutEditRoundTrip | 0.09 |
| 52 | TestRefreshWindowTitle_FollowsOpenProject | 0.09 |
| 53 | TestPageOpen_UmlShowsEveryTable | 0.09 |
| 54 | TestTraining_OpeningWritesNothingToDisk | 0.09 |
| 55 | TestAction_CtrlSReachesPaletteHandler | 0.08 |
| 56 | TestAuthGate_HiddenGateStillBacksOff | 0.08 |
| 57 | TestRecordInspector_FormFieldsAreAllValueSinks | 0.08 |
| 58 | TestReskin_MainPageEmitRoundTrip | 0.08 |
| 59 | TestTraining_ADecisionWritesStateIdDirectlyAndADenialShowsInTheBanner | 0.08 |
| 60 | TestTraining_WithdrawAsksForAReasonAndSendsIt | 0.08 |

## Profile run (step 4)

- Command: `go test -short -count=1 ./pages/ -cpuprofile /tmp/pages-cpu.out` →
  `ok example.com/garnish/pages 38.833s`; profile at `/tmp/pages-cpu.out`,
  top-40 text at `/tmp/pprof-top40.txt`. Load around this run: before
  `3.42 5.16 5.07 3/999 362`, after `3.23 4.87 4.97 2/1006 548`.
- Note: `go tool pprof -top40` is not a defined flag in this Go's pprof
  (`flag provided but not defined: -top40`); the top-40 below was produced with
  `go tool pprof -top 40 /tmp/pages-cpu.out`, which prints exactly 40 rows.
- Profile header: Duration 38.51s, Total samples = 48.08s (124.86%); the
  top-40 nodes account for 34.49s, 71.73% of total; 2949 nodes dropped
  (cum <= 0.24s). Percentages are of total sample time; "flat" is self,
  "cum" is total.

### Top-40 functions (flat% self / cum% total)

| # | Function | flat% | cum% |
|---|----------|-------|------|
| 1 | golang.org/x/image/vector.(*Rasterizer).rasterizeDstRGBASrcUniformOpOver | 7.20 | 8.49 |
| 2 | runtime.scanObjectsSmall | 6.03 | 14.75 |
| 3 | runtime.spanClass.sizeclass (inline) | 5.68 | 5.68 |
| 4 | image/draw.drawCopyOver | 4.74 | 4.76 |
| 5 | internal/runtime/syscall/linux.Syscall6 | 4.24 | 4.24 |
| 6 | runtime.tryDeferToSpanScan | 3.87 | 10.46 |
| 7 | runtime.memclrNoHeapPointers | 3.02 | 3.02 |
| 8 | runtime.scanObject | 2.43 | 7.40 |
| 9 | runtime.futex | 2.31 | 2.31 |
| 10 | runtime.findObject | 1.79 | 2.14 |
| 11 | runtime.memmove | 1.35 | 1.35 |
| 12 | runtime.(*mspan).moveInlineMarks | 1.33 | 1.33 |
| 13 | github.com/ricochet2200/glimmer/core.(*BaseWidget).ID | 1.29 | 1.29 |
| 14 | runtime.nextFreeFast (inline) | 1.19 | 1.19 |
| 15 | runtime.scanSpan | 1.12 | 18.72 |
| 16 | runtime.mallocgcSmallScanNoHeader | 1.08 | 6.34 |
| 17 | runtime.scanObjectSmall | 1.08 | 2.41 |
| 18 | golang.org/x/image/vector.floatingAccumulateMaskSIMD | 1.02 | 1.02 |
| 19 | image/png.(*decoder).readImagePass | 0.94 | 2.20 |
| 20 | runtime.gcDrain | 0.94 | 28.12 |
| 21 | github.com/ricochet2200/glimmer/core.FindByID | 0.81 | 2.95 |
| 22 | runtime.(*mspan).writeHeapBitsSmall | 0.81 | 0.94 |
| 23 | runtime.mallocgc | 0.77 | 11.46 |
| 24 | runtime.sweepone | 0.75 | 3.66 |
| 25 | runtime.extractHeapBitsSmall | 0.73 | 0.73 |
| 26 | aeshashbody | 0.67 | 0.67 |
| 27 | github.com/ricochet2200/glimmer/inputs.(*Label).themedStyle | 0.67 | 0.73 |
| 28 | golang.org/x/image/vector.(*Rasterizer).floatingLineTo | 0.67 | 0.67 |
| 29 | runtime.mallocgcTiny | 0.56 | 0.94 |
| 30 | github.com/ricochet2200/glimmer/core.visibleChildren | 0.54 | 0.62 |
| 31 | github.com/ricochet2200/glimmer/inputs.(*Container).containerAppearance | 0.54 | 0.62 |
| 32 | go/scanner.(*Scanner).Scan | 0.52 | 3.18 |
| 33 | github.com/ricochet2200/glimmer/inputs.fieldBoxGeom | 0.48 | 1.37 |
| 34 | runtime.(*spanSet).push | 0.48 | 0.56 |
| 35 | go/scanner.(*Scanner).next | 0.44 | 0.58 |
| 36 | github.com/ricochet2200/glimmer/canvas.cpuFaceFor | 0.37 | 1.10 |
| 37 | runtime.newobject | 0.37 | 6.41 |
| 38 | runtime.growslice | 0.33 | 1.91 |
| 39 | github.com/ricochet2200/glimmer/inputs.(*Label).Measure | 0.31 | 4.64 |
| 40 | go/scanner.(*Scanner).scanIdentifier | 0.29 | 0.81 |

### Greater-than-5-percent production-hotspot verdict

**none** — no production function outside `*_test.go` in garnish's own code
exceeds 5 percent of CPU. No `example.com/garnish/...` function appears in the
top-40 at all (test or production); the hottest non-test, non-runtime,
non-dependency frames are glimmer's, and the hottest of those is
`core.(*BaseWidget).ID` at 1.29% flat (highest cumulative glimmer frame:
`inputs.(*Label).Measure`, 4.64%). `go/scanner` frames (cum 3.18%) are the
start-up parse of the project's Go files described in `docs/kb/tools/perf.md`.

Exceptions named for completeness — none is garnish or glimmer source, so no
production file was changed and no production change is in scope:

- `golang.org/x/image/vector.(*Rasterizer).rasterizeDstRGBASrcUniformOpOver` —
  7.20% flat, 8.49% cum. Upstream `golang.org/x/image` vector rasterizer on
  glimmer's canvas CPU-rendering path (see `canvas.cpuFaceFor` below it). The
  file lives in the module cache, which this run does not read; a change would
  belong upstream or to glimmer's use of it (glimmer's phase territory), not to
  a garnish plan.
- Go runtime GC internals — `runtime.scanObjectsSmall` (6.03% flat, 14.75%
  cum), `runtime.spanClass.sizeclass` (5.68% flat), and the rest of the
  `runtime.*` rows: runtime, not application code. GC dominance here is a
  symptom of the suite's allocation volume, addressed by test-side cuts, not
  by a production change.

## Buckets for later tasks

Candidates only; each must be confirmed against the code before a cut lands.

### bootedShell read-only candidates — re-confirmed: zero qualifiers

Re-confirmed 2026-12-09 in this worktree (plan 942.13 step 1). Each of the
four candidates plan 942.1 named was checked against the code; **none builds
a shell at all**, so none can take the shared, already-unmounted
`bootedShell` (`pages/pageopen_test.go`) and none would save a counted shell
build:

- `TestWire_FindByIDTargetsExist` (pages/wire_drift_test.go:27) — a static
  source scan: it parses the `.go` files of `.`, `../widgets` and `../cards`
  with `go/parser` and cross-references constructed IDs against `FindByID`
  literals. No shell is involved; its 0.13s is parse time.
- `TestPickerFindsEveryTemplateByName` (pages/new_page_dialog_test.go:202) —
  builds its own `NewPageDialog` via `newPicker` (line 24,
  `unmountAtEnd(t, NewNewPageDialog())`), not a shell, and mutates it every
  iteration (`d.search.SetText`, `d.populate`, lines 206-207).
- `TestRegisteredPagesPassLivePageChecks` (pages/pagecheck_live_test.go:98)
  and `TestRegisteredPagesLiveSweepBuildsMostPages` (line 119) —
  `sweepLivePages` globs `*.glimmer.go`, parses each file and builds the
  widget directly through `projectwidgets.Builders` (line 54); no shell.
  Both also write the global theme registry
  (`theme.SetTheme(themes.Light())`, lines 100 and 121), which no
  shared-fixture caller may do.

Grep proof, all in this worktree:

- `grep -rn "bootedShell" pages/ --include='*.go'` — 9 hits: the definition
  and its contract comment (`pages/pageopen_test.go:104-128`) plus the three
  existing callers (`designs_test.go:737`, `main_page_test.go:258`,
  `shell_budget_test.go:194-201`). None of the four candidate files appears.
- `grep -c "newTestShell\|bootedShell" pages/wire_drift_test.go
  pages/pagecheck_live_test.go pages/new_page_dialog_test.go` — 0, 0, 0:
  none of the three files builds any shell, so there is nothing to convert.

The contract stands unchanged (`pages/pageopen_test.go:111-120`): callers may
not Select, drop, Update, run frames, or write fields, and a test that
changes a shell must keep building its own with `newTestShell`. The three
existing callers already comply. No bootedShell conversion is in scope.

### Parallel-safe candidates from the slowest list

Per `docs/kb/conventions.md`, `t.Parallel()` only where the test touches no
theme, package-level registry or slot, `t.Setenv`, `os.Chdir` or fixed path.
Candidates to investigate (each builds its own fixture today):

- `TestBoard_ExtrasOneRequestPerLoad` (0.54s),
  `TestBoard_ExtrasWaitForTheLaneScope` (0.36s),
  `TestBoard_CardChangedFollowsTheMinute` (0.18s) — board tests on the fake
  omni; check for chdir/env/registry use first.
- `TestDesigner_TabSwitchActivatesCanvas` (0.53s),
  `TestDesigner_OpenSamePathActivatesExisting` (0.42s),
  `TestDesigner_OpenTwoFilesYieldsTwoNewTabs` (0.37s),
  `TestDesigner_DirtyCanvasLabelsListsOnlyDirtyTabs` (0.37s) — designer tab
  tests; the `TestDesigner_ExplorerRename*` family (0.42/0.32/0.30/0.27/0.20s)
  almost certainly runs through `inFixtureDir` (`os.Chdir`) and is therefore
  not parallel-safe.
- `TestConfigureDataDesignerJourney_GearToTick` (0.33s) — check its fixtures
  before converting.
- Not candidates: `TestShell_HeapBudget` (1.99s) — heap measurement is
  process-wide and concurrent tests would disturb it; anything using
  `inFixtureDir`, `t.Setenv`, or shared registries.

### Short stand-in candidates

Full-tier work that still runs under `-short` and could get a cheaper stand-in
(a stand-in must keep the same promise under `-short`, and the skip message
must name it):

- `TestPluginsTabs_SwitchWithMciSelectedFinishes` (1.45s) — switching every
  plugin tab could run a representative few under `-short`.
- `TestPluginsPage_RosterFillsThePage` (0.23s) — same shape as above.
- `TestPickerFindsEveryTemplateByName` (0.31s) — "every template" is
  exhaustive by name; a representative batch could stand in.
- `TestDesignsPage_Goldens` (0.63s),
  `TestDesigner_ThemePageReseedsAfterMutation` (0.56s) — check what a `-short`
  subset would be before moving anything.
- Leave alone: `TestShell_HeapBudget` (1.99s) and `TestShell_CachedLayerBudget`
  (0.14s) are deliberately `-short` today (`docs/kb/tools/perf.md`: they build
  a real shell either way); a stand-in would weaken the gate.

The two largest entries, `TestPageOpen_LaysOutAtEverySize` (8.06s) and
`TestShell_IsFreedWhenItsTestEnds` (6.25s), are already the `-short`
stand-ins of their full-tier sweeps; headroom there is in the shell builds and
frames they run, not in tiering.