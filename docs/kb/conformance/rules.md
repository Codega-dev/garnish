# Every rule, what enforces it, what it misses

The documented rules and the checks that enforce them drifted apart, and
nothing listed the gaps in one place. This page is that list: one row per
rule name in `AllRuleNames()` (`conformance/score.go`), then the
documented-rule-versus-enforcement table with each known gap and where it
stands after this program's rule-page passes.

`TestRulesDocListsEveryRule` (`conformance/rulesdoc_test.go`) keeps this
page true: a registered rule missing from the Rule index fails, and so does
a hyphenated lower-case token in the index's first column that names no
registered rule. `TestRulesDocLinksResolve` checks that every relative link
below pointing at a file under `docs/kb/` resolves.

Severity values: **Blocking** fails CI; **Advisory** is printed and counted
but gates nothing; **Advisory + ceiling** is Advisory up to a shrink-only
per-file count and Blocking past it (new code has no entry to hide under).

Where-it-runs values: **static** runs in the source walk (`RunAll` over the
repo roots); **runtime** constructs widgets and drives them
(`conformance/runtime`); **page check** judges a materialized page
(`conformance/pagecheck` over `CheckGlimmerFile` / `CheckWidget`).

The Rule index also has three further columns:

- **Scope**: per tier, where the rule applies, as path patterns like
  `glimmer/...` (for example `` `glimmer/...`, `garnish/...` `` for a rule
  that runs in both tiers, or `` `garnish/pages/...`, `garnish/cards/...` ``
  for a page rule).
- **Check**: the format `` `<dir>:<Function>` ``, where `<dir>` is the
  directory relative to the repository root that declares the function
  (`.` for the root). The function is the rule's Check for static rules,
  the runtime or page-check function for the others, and
  `conformance:RunAll` for `scan`.
- **Backlog**: exactly `listed` when any backlog or exemption lists an
  entry for the rule and `empty` when none does, never a count. It
  changes only when the last entry goes or an empty rule gains one.

## Adding a rule

Add the rule's `Rule{…}` literal to `ruleTable` in
`conformance/rules_table.go` (the order there is the order `RunAll` runs and
`Rules()` reports), then a row to the index below. A new rule's row needs
Scope, Check, Backlog and a Page under `docs/kb/conformance/` that names
the rule in backticks (for example `` `my-rule` ``). Do not register a rule from
an `init`: the browser build links this package through `conformance/pagecheck`
for `Finding` and the rule-name constants, an `init` always runs, and a rule
registered from one keeps its check, and everything the check calls, linked into
the browser binary. `TestNoInitRegistersRules` fails on such an `init`.

Checks only get stronger. When a check raises false alarms, make it more
exact and fix what it then finds; do not remove it, loosen it, or lower its
severity. Offer to remove a check only with evidence that it never caught
anything.

## Ignoring a finding

A line-level exception is a comment on the finding's line or on the line above:

    // conformance:ignore <rule>[,<rule>...] -- <reason>

Only the comma-separated names before the `--` are rule names; the reason is
free text and is never matched, so a reason that happens to name another rule
silences nothing extra. There is no catch-all: a line exempt from several rules
names each of them. Each name must be a rule in the index below, the reason is
required, and the number of directives per rule is capped at the rule's budget
(see [suppressions.md](suppressions.md); the budget only goes down).

File-level exemptions (`Config.Exemptions`) remain the mechanism for a
pre-existing backlog; the directive is the escape hatch for one intentionally
off-spec line, and the reason travels with the code.

## Rule index

| Rule | Severity | Where it runs | Scope | Check | Backlog | Page |
|---|---|---|---|---|---|---|
| `action-run` | Advisory | page check | `garnish/pages/...`, `garnish/cards/...` | `conformance/pagecheck:CheckActionRun` | empty | [buttons.md](buttons.md) |
| `button-area-budget` | Advisory | page check | `garnish/pages/...`, `garnish/cards/...` | `conformance/pagecheck:CheckButtonAreaBudget` | empty | [buttons.md](buttons.md) |
| `catalog-drift` | Advisory | runtime | `glimmer/...` | `conformance/runtime:CheckCatalogCompleteness` | listed | [runtime/catalog.go](../../../conformance/runtime/catalog.go) |
| `child-host-contract` | Blocking | static | `glimmer/...`, `garnish/...` | `conformance:CheckChildHostContract` | empty | [child-host-contract.md](child-host-contract.md) |
| `children-draw-pairing` | Blocking | static | `glimmer/...`, `garnish/...` | `conformance:CheckChildrenDrawPairing` | listed | [children-draw-pairing.md](children-draw-pairing.md) |
| `chip-contrast` | Advisory | page check | `garnish/pages/...`, `garnish/cards/...` | `conformance/pagecheck:CheckChipContrast` | empty | [page-check-gate.md](page-check-gate.md) |
| `claims-offered-height` | Blocking | runtime | `glimmer/...` | `conformance/runtime:CheckClaimsOfferedHeight` | listed | [runtime/claimsheight.go](../../../conformance/runtime/claimsheight.go) |
| `clipping` | Advisory | runtime | `glimmer/...` | `conformance/runtime:CheckClippingAll` | listed | [runtime/clipping.go](../../../conformance/runtime/clipping.go) |
| `compose-not-repaint` | Blocking | static | `glimmer/...`, `garnish/...` | `conformance:CheckComposeDontRepaint` | empty | [compose-not-repaint.md](compose-not-repaint.md) |
| `composed-cell` | Blocking | static | `glimmer/...`, `garnish/...` | `conformance:CheckComposedCell` | empty | [composed-cell.md](composed-cell.md) |
| `custom-spacing` | Blocking | static | `glimmer/...`, `garnish/...` | `conformance:CheckCustomSpacing` | listed | [spacing.md](spacing.md) |
| `dead-record-scope` | Blocking | static | `garnish/...` | `conformance:CheckDeadRecordScope` | empty | [dead-record-scope.md](dead-record-scope.md) |
| `dnd-contract` | Blocking | static | `glimmer/...`, `garnish/...` | `conformance:CheckDndContract` | empty | [dnd.md](dnd.md) |
| `dnd-dead-target` | Blocking | static | `glimmer/...`, `garnish/...` | `conformance:CheckDndDeadTarget` | empty | [dnd.md](dnd.md) |
| `doc-invariant` | Blocking | static | `glimmer/...` | `conformance:CheckDocInvariants` | listed | [package-docs.md](package-docs.md) |
| `dual-wiring` | Blocking | static | `garnish/pages/...`, `garnish/cards/...`, `garnish/docpage/...`, `garnish/wikipage/...` | `conformance:CheckDualWiring` | empty | [hand-wiring.md](hand-wiring.md) |
| `empty-container` | Advisory | page check | `garnish/pages/...`, `garnish/cards/...` | `conformance/pagecheck:CheckEmptyContainer` | listed | [page-check-gate.md](page-check-gate.md) |
| `field-fuzz` | Blocking | runtime | `glimmer/...` | `conformance/runtime:CheckFieldFuzzAll` | empty | [runtime/runtime.go](../../../conformance/runtime/runtime.go) |
| `go-built-cells` | Blocking (Advisory within hook backlog) | static | `garnish/...` | `conformance:CheckGoBuiltCells` | listed | [go-built-cells.md](go-built-cells.md) |
| `gofmt` | Blocking | static | `glimmer/...`, `garnish/...` | `conformance:CheckGofmt` | empty | [gofmt.md](gofmt.md) |
| `hand-compose` | Blocking | static | `garnish/...` | `conformance:CheckHandCompose` | listed | [hand-compose.md](hand-compose.md) |
| `hand-drawing` | Blocking | static | `glimmer/...`, `garnish/...` | `conformance:CheckHandDrawing` | listed | [hand-drawing.md](hand-drawing.md) |
| `hand-wiring` | Advisory + ceiling | static | `garnish/pages/...`, `garnish/cards/...`, `garnish/docpage/...`, `garnish/wikipage/...` | `conformance:CheckHandWiring` | listed | [hand-wiring.md](hand-wiring.md) |
| `icon-button-content` | Advisory | static | `glimmer/...`, `garnish/...` | `conformance:CheckIconButtonContent` | listed | [icon-button-content.md](icon-button-content.md) |
| `icon-button-tooltip` | Blocking | page check | `garnish/pages/...`, `garnish/cards/...` | `conformance/pagecheck:CheckIconButtonTooltip` | listed | [buttons.md](buttons.md) |
| `icon-first-action` | Advisory | page check | `garnish/pages/...`, `garnish/cards/...` | `conformance/pagecheck:CheckIconFirstAction` | empty | [buttons.md](buttons.md) |
| `icon-needs-label` | Advisory | page check | `garnish/pages/...`, `garnish/cards/...` | `conformance/pagecheck:CheckIconNeedsLabel` | empty | [buttons.md](buttons.md) |
| `icon-unresolved` | Blocking | page check | `garnish/pages/...`, `garnish/cards/...` | `conformance/pagecheck:CheckIconUnresolved` | empty | [live-icons-and-glyphs.md](live-icons-and-glyphs.md) |
| `ignore-directive-budget` | Blocking | static | `glimmer/...`, `garnish/...` | `conformance:CheckIgnoreBudget` | listed | [suppressions.md](suppressions.md) |
| `leaky-import` | Blocking | static | `glimmer/...` | `conformance:CheckLeakyImports` | empty | [framework-discipline.md](framework-discipline.md) |
| `literal-shape-role` | Advisory | static | `glimmer/...`, `garnish/...` | `conformance:CheckLiteralShapeRole` | listed | [literal-shape-role.md](literal-shape-role.md) |
| `magic-geometry` | Blocking | static | `glimmer/...`, `garnish/...` | `conformance:CheckMagicGeometry` | listed | [magic-geometry.md](magic-geometry.md) |
| `make-constructor` | Blocking | static | `glimmer/...`, `garnish/...` | `conformance:CheckMakeConstructor` | empty | [framework-discipline.md](framework-discipline.md) |
| `min-size-floor` | Advisory | runtime | `glimmer/...` | `conformance/runtime:CheckMinSizeFloor` | listed | [runtime/sizehints.go](../../../conformance/runtime/sizehints.go) |
| `named-spacing` | Advisory + ceiling | static | `glimmer/...`, `garnish/...` | `conformance:CheckNamedSpacing` | listed | [spacing.md](spacing.md) |
| `no-runtime-reflect` | Blocking | static | `glimmer/...`, `garnish/...` | `conformance:CheckNoRuntimeReflect` | empty | [framework-discipline.md](framework-discipline.md) |
| `off-grid-spacing` | Advisory | page check | `garnish/pages/...`, `garnish/cards/...` | `conformance/pagecheck:CheckOffGridSpacing` | empty | [page-check-gate.md](page-check-gate.md) |
| `preview-parity` | Advisory | page check | `garnish/pages/...`, `garnish/cards/...` | `conformance/pagecheck:CheckPreviewParity` | empty | [preview-parity.md](preview-parity.md) |
| `row-alignment` | Blocking | page check | `garnish/pages/...`, `garnish/cards/...` | `conformance/pagecheck:CheckRowAlignment` | empty | [page-check-gate.md](page-check-gate.md) |
| `purity` | Blocking | runtime | `glimmer/...` | `conformance/runtime:CheckPurityAll` | empty | [runtime/runtime.go](../../../conformance/runtime/runtime.go) |
| `ragged-width` | Advisory | page check | `garnish/pages/...`, `garnish/cards/...` | `conformance/pagecheck:CheckRaggedWidth` | empty | [page-check-gate.md](page-check-gate.md) |
| `raw-color` | Blocking | static | `glimmer/...`, `garnish/...` | `conformance:CheckRawColors` | listed | [raw-color.md](raw-color.md) |
| `raw-type` | Advisory + ceiling | static | `glimmer/...`, `garnish/...` | `conformance:CheckRawType` | listed | [raw-type.md](raw-type.md) |
| `redundant-chrome` | Blocking | static | `glimmer/...`, `garnish/...` | `conformance:CheckRedundantChrome` | listed | [redundant_chrome.go](../../../conformance/redundant_chrome.go) |
| `redundant-nesting` | Advisory | page check | `garnish/pages/...`, `garnish/cards/...` | `conformance/pagecheck:CheckRedundantNesting` | listed | [page-check-gate.md](page-check-gate.md) |
| `scan` | Blocking | static | `glimmer/...`, `garnish/...` | `conformance:RunAll` | listed | [scan-roots.md](scan-roots.md) |
| `single-active-signal` | Blocking | static | `glimmer/...`, `garnish/...` | `conformance:CheckSingleActiveSignal` | empty | [single_active.go](../../../conformance/single_active.go) |
| `single-primary` | Blocking | page check | `garnish/pages/...`, `garnish/cards/...` | `conformance/pagecheck:CheckSinglePrimary` | empty | [buttons.md](buttons.md) |
| `state-layer-opacity` | Blocking | static | `glimmer/...`, `garnish/...` | `conformance:CheckStateLayerOpacity` | empty | [statelayer.go](../../../conformance/statelayer.go) |
| `suppression-has-a-reason` | Blocking | static | `glimmer/...`, `garnish/...` | `conformance:CheckSuppressionReason` | empty | [suppressions.md](suppressions.md) |
| `tab-reinvent` | Blocking | static | `glimmer/...`, `garnish/...` | `conformance:CheckTabReinvent` | empty | [tabreinvent.go](../../../conformance/tabreinvent.go) |
| `text-contrast` | Advisory | page check | `garnish/pages/...`, `garnish/cards/...` | `conformance/pagecheck:CheckTextContrast` | listed | [page-check-gate.md](page-check-gate.md) |
| `text-truncation` | Advisory | page check | `garnish/pages/...`, `garnish/cards/...` | `conformance/pagecheck:CheckTextTruncation` | empty | [page-check-gate.md](page-check-gate.md) |
| `touching-buttons` | Advisory | page check | `garnish/pages/...`, `garnish/cards/...` | `conformance/pagecheck:CheckTouchingButtons` | empty | [page-check-gate.md](page-check-gate.md) |
| `undeclared-running` | Advisory | page check | `garnish/pages/...`, `garnish/cards/...` | `conformance/pagecheck:CheckUndeclaredRunning` | listed | [preview-parity.md](preview-parity.md) |
| `unbound-view` | Advisory | page check | `garnish/pages/...`, `garnish/cards/...` | `conformance/pagecheck:CheckUnboundView` | listed | [page-check-gate.md](page-check-gate.md) |
| `undrawable-text` | Blocking | page check | `garnish/pages/...`, `garnish/cards/...` | `conformance/pagecheck:CheckUndrawableText` | empty | [live-icons-and-glyphs.md](live-icons-and-glyphs.md) |
| `unknown-color-token` | Blocking | static | `glimmer/...`, `garnish/...` | `conformance:CheckUnknownColorToken` | empty | [unknown-names.md](unknown-names.md) |
| `unknown-icon` | Blocking | static | `garnish/...` | `conformance:CheckUnknownIcon` | empty | [unknown-icon.md](unknown-icon.md) |
| `unknown-variant` | Blocking | static | `glimmer/...`, `garnish/...` | `conformance:CheckUnknownVariant` | empty | [unknown-names.md](unknown-names.md) |
| `variant-style-field` | Advisory | static | `glimmer/...`, `garnish/...` | `conformance:CheckVariantStyleField` | listed | [variants.go](../../../conformance/variants.go) |
| `widget-overlap` | Advisory | page check | `garnish/pages/...`, `garnish/cards/...` | `conformance/pagecheck:CheckWidgetOverlap` | empty | [page-check-gate.md](page-check-gate.md) |
| `wire-config` | Advisory + ceiling | static | `garnish/...` | `conformance:CheckWireConfig` | listed | [wire-config.md](wire-config.md) |

## Gate index

These are the repository-wide gates the conformance suite runs besides the
per-rule checks above: each row names a gate in plain words, the Go test that
implements it, and what it holds. `TestRulesDocListsEveryGate` compares this
table with `Gates()` in `conformance/gates.go` and checks that every named
test exists, so a new gate cannot be left out of the registry or this index.

| Gate | Test | What it holds |
|---|---|---|
| main conformance suite | `TestConformance` | runs every static rule over the real tree and fails on any Blocking finding |
| advisory ratchet | `TestAdvisoryFindingsNeverRise` | advisory (rule, file) counts equal `advisoryBaseline` exactly |
| exemption hygiene | `TestExemptionsAreNotStale` | every file exemption still suppresses a live finding and names a declared rule |
| exact ceilings | `TestCeilingsEqualCounts` | every ceiling and per-file backlog count equals its live count exactly |
| exempt directories | `TestNoExemptTrackedDirectory` | an exempt directory with tracked Go files states a non-untracked reason |
| gofmt backlog | `TestGofmtBacklogExact` | the gofmt backlog is the exact set of unformatted off-limits files |
| package docs | `TestEveryGarnishPackageHasADocInvariant` | every garnish package has a `doc.go` with an `**invariant:**` line |
| binary invariants | `TestEveryCmdPackageStatesAnInvariant` | every `cmd/<name>` binary states an invariant in `main.go` |
| scan completeness | `TestEveryWidgetBuilderIsScanned` | every widget-building file sits under a scan root or is listed with a reason |
| glimmer build completeness | `TestEveryWidgetTypeHasAGlimmerBuild` | every widget type in pages/, cards/, chatpanel/, docpage/, wikipage/ or widgets/ has an own Build() in a .glimmer.go of its package, an own Draw, or an exception entry — see [glimmer-build.md](glimmer-build.md) |
| glimmer round trip | `TestGlimmerFilesRoundTrip` | every `.glimmer.go` file survives a parse and re-emit byte-identically |
| round trip feature set | `TestRoundTripFixedSetCoversEmitterFeatures` | the fixed round-trip corpus covers the emitter's feature set |
| browser build deps | `TestBrowserBuildDeps` | the browser build keeps its dependency boundary |
| browser build compiles | `TestBrowserBuildCompiles` | the webapp build compiles for js/wasm |
| browser build link | `TestBrowserBuildLink` | the linked browser binary has no reflective method lookup and stays within its size budget |
| browser reflect callers | `TestReflectMethodCallers` | no reflective method lookup is linked into the browser binary |
| no runtime reflect | `TestNoRuntimeReflectOnTheRealRepository` | no non-test garnish file imports `reflect` |
| no runtime reflect exemptions | `TestNoRuntimeReflectHasNoExemption` | the reflect rule has no exemption and no backlog |
| lean closures | `TestLeanPackagesReachNoDesignerPackage` | a package other applications import reaches no designer package |
| browser go flags | `TestBrowserGoFlags` | the browser build passes its required Go flags |
| glyph coverage | `TestGarnishGlyphConformance` | every non-test garnish string literal uses runes the bundled font draws |
| glyph backlog hygiene | `TestGarnishGlyphBacklogEntriesAreLive` | every glyph backlog entry still flags a live literal |
| claude md pointer | `TestClaudeMdIsAPointer` | `CLAUDE.md` stays a pointer to `docs/kb/index.md` with resolvable paths |
| legacy token | `TestNoLegacyNameInSource` | no source or doc names the retired ground token |
| retired segmented forms | `TestNoGarnishReferenceToRetiredSegmentedForms` | nothing references the retired segmented widget forms |
| docs links | `TestDocsLinksResolve` | every relative markdown link and anchor under `docs/` resolves |
| docs paths | `TestDocsPathsExist` | every inline-code repository path under `docs/kb` exists |
| tool pages | `TestEveryToolHasAPage` | every `cmd/` tool has a page under `docs/kb/tools/` or an exclusion reason |
| page specs | `TestEveryPageHasASpec` | every registered application page has a spec under `docs/kb/pages/` |
| plan statuses | `TestPlansCarryAStatus` | every plan document carries a `Status:` line |
| rules doc coverage | `TestRulesDocListsEveryRule` | every registered rule is listed in the Rule index |
| rules doc links | `TestRulesDocLinksResolve` | every relative link in `rules.md` resolves |
| rule index backlog | `TestRuleIndexBacklog` | a rule with backlog entries says `listed` in the Rule index |
| rule index parses | `TestRuleIndexParses` | the Rule index has exactly one row per `AllRuleNames` entry |
| rule index scope and check | `TestRuleIndexScopeAndCheck` | each Rule index row's Scope and Check name real locations |
| rule index severity | `TestRuleIndexSeverityMatchesRegistry` | each Rule index Severity matches its registered rule |
| rule index pages | `TestRuleIndexPages` | each Rule index Page links its rule page |
| rule table order | `TestRuleTableOrder` | `Rules()` keeps its stable registration order |
| no init registers rules | `TestNoInitRegistersRules` | no `init` registers a rule or check (browser link boundary) |
| reward weights | `TestRLWeightsCoverEveryRule` | `DefaultRLWeights` is in bijection with `AllRuleNames` |
| rule names declared once | `TestRuleNamesAreDeclaredOnce` | every rule-name constant reaches `AllRuleNames` |
| pathological corpus | `TestEveryRuleSurvivesPathologicalSource` | every rule survives legal pathological Go source and keeps the finding invariant |
| framework discipline | `TestFrameworkDisciplineCoversEveryGlimmerPackage` | every glimmer package is covered by the framework-wide discipline rules |
| page-check sweep | `TestEveryDesignedPageIsPageChecked` | every designed page is checked and its sweep counts match `sweepBacklog` exactly |
| live card sweep | `TestRegisteredCardsPassLivePageChecks` | every registered card is built and its live counts match `liveBacklog` exactly |
| button rule gate | `TestButtonRulesGate` | the two Blocking button rules match `buttonRuleBacklog` exactly |
| preview parity sweep | `TestRegisteredCardsMatchTheirPreview` | each built preview matches the compiled materialization under `parityBacklog` exactly |
| preview parity panels | `TestPreviewParitySweepCoversTheBindPanels` | every bind panel is covered by the preview-parity sweep |
| page rule index backlog | `TestPageRuleIndexBacklog` | a pagecheck rule with backlog entries says `listed` in the Rule index |
| pages live sweep | `TestRegisteredPagesPassLivePageChecks` | every registered page builds live and its counts match `pagesLiveBacklog` exactly |
| pages live sweep coverage | `TestRegisteredPagesLiveSweepBuildsMostPages` | at least 25 pages build headless |
| rule index all backlogs | `TestRuleIndexBacklogAllBacklogs` | the Rule index Backlog column matches every backlog across packages |
| designer save loses nothing | `TestDesignerSaveLosesNothing` | a designer save of a `.glimmer.go` loses nothing |
| every glimmer file round trips | `TestEveryGlimmerFileRoundTripsByteIdentically` | every `.glimmer.go` round-trips byte-identically |
| changed glimmer files pass | `TestChangedGlimmerFilesPassTheFullGate` | modified `.glimmer.go` files pass the full round-trip gate |
| no runtime.Caller in conformance tests | `TestConformanceTestsNeverCallRuntimeCaller` | no conformance test calls `runtime.Caller` or `runtime.Callers` (mci gates build with `-trimpath`) |
| gate index coverage | `TestRulesDocListsEveryGate` | the Gate index matches `Gates()` and every registered test exists |

## Repository-hygiene tests

These tests keep the repository's shape true. They are not conformance
rules: they are not in `AllRuleNames()`, carry no weight, and have no row
in the Rule index.

- `TestClaudeMdIsAPointer` (`conformance/claudemd_test.go`) keeps
  `CLAUDE.md` a pointer to `docs/kb/index.md`, the only source of rules.
  The file may have at most 15 non-blank lines, no list items and at most
  one `# ` and one `## ` heading, and every path it names in backticks must
  exist. Why: a rule list in `CLAUDE.md` drifts from the kb and goes stale;
  the old file pointed at a path that no longer existed.
- **documentation links resolve** — `TestDocsLinksResolve`
  (`conformance/docs_links_test.go`) checks every relative markdown link and
  image under `docs/` and in `README.md`: the target must exist, and an
  `#anchor` must match a heading of the target by GitHub's slug rules.
  Absolute URLs and links in fenced or inline code are skipped. Historical
  records are never rewritten to satisfy today's paths: `docsLinkBacklog` in
  `conformance/docs_backlog.go` pins the exact broken-link count per file,
  and its recorded total is 12 broken links, all in the historical plan
  `docs/plans/client-architecture.md`. An unlisted file, a higher count or
  a lower count fails.
- **documented paths exist** — `TestDocsPathsExist`
  (`conformance/docs_paths_test.go`) checks every inline-code span under
  `docs/kb` that looks like a repository path (contains `/` and ends in
  `.go`, `.md`, `.json`, `.sh`, `.yml` or `/`): it must name an existing
  file or directory. Paths beginning `../glimmer/`, `../omni/` or `../mci/`
  are checked only when that sibling checkout is present. A historical
  mention may remain only through an explicit entry with a reason in
  `docsPathAllowlist` in `conformance/docs_backlog.go`; the allow-list is
  currently empty.

- **every tool has a page** — `TestEveryToolHasAPage`
  (`conformance/docs_coverage_test.go`) checks that each directory under
  `cmd/` either has a page under `docs/kb/tools/` or an entry in the
  explicit exclusion list with a reason.
- **every page has a spec** — `TestEveryPageHasASpec`
  (`conformance/docs_coverage_test.go`) checks that each registered
  application page has a spec under `docs/kb/pages/`.
- **plans carry a status** — `TestPlansCarryAStatus`
  (`conformance/docs_coverage_test.go`) checks that every plan document
  under `docs/plans/` carries a `Status:` line near the top.

## Narrowings of the advisory heuristics

- `tab-reinvent`: in a file that also builds a `Drawer`, `Icon`-variant
  buttons are not counted. They are the drawer shell's app-bar chrome, not a
  tab strip. Without a drawer, icon buttons count like any others.
- `variant-style-field`: a struct with a `Variant string` field and a
  `Set map[string]string` field (glimmer's `CellTemplate` shape) is plain data
  naming another widget's variant and is not flagged.

## What is documented and what is checked

Status after this program names the rule page that now records the
position, or says open where no fixing plan has landed.

| Documented rule (source) | Enforcing check | Severity | Gap | Status after this program |
|---|---|---|---|---|
| Every package has `doc.go` with an `**invariant:**` line; exported stateful types too (glimmer contributing; garnish conventions say it applies unchanged) | glimmer `TestDocConformance`; garnish `doc-invariant` | Blocking | `doc-invariant` runs on glimmer packages only; 60 of 108 garnish non-`cmd` packages have no `doc.go` | `package-docs.md` landed, with shrink-only backlogs for packages and binaries; the garnish-side gap is closed (the exported-stateful-type half is deliberately not extended to garnish) |
| No raw colours (glimmer contributing calls it `no-raw-colors`) | `raw-color` | Blocking | wrong name in two glimmer pages; scans only packages under the roots; a hex string passed to a string-colour API is not read | Partial: the rule page [raw-color.md](raw-color.md) landed; the glimmer page rename and the string-colour read stay unfiled |
| Geometry is a `Space` multiple | `magic-geometry`, `custom-spacing` | Blocking | `custom-spacing` skips `*.glimmer.go`; `off-grid-spacing` (page check) is Advisory | [spacing.md](spacing.md) landed: `custom-spacing` also flags named spacing constants (a `Mult`/`Units` suffix speaks in Space multiples and is carved out), and Advisory `named-spacing` ratchets bare unit counts in gaps and insets toward the named roles |
| State layers from `render` constants | `state-layer-opacity` | Blocking | none found | No gap found; no page needed |
| One active signal per state | `single-active-signal` | Blocking | none found | No gap found; no page needed |
| Anti-alias curved edges | `hand-drawing` (per-pixel `Set`/`SetRGBA`, both tiers) | Blocking | only the per-pixel form is detected | Partial: `hand-drawing.md` landed, and the rule now also covers the import-gated painting shapes (`render.Draw*`, `vector.*`, ebiten paint, `canvas.Surface`); the curve-form gap the page names remains |
| Compose, don't repaint | `hand-drawing` (garnish: no direct drawing), `compose-not-repaint`, `tab-reinvent`, `composed-cell` | Blocking | `hand-drawing` did not see `canvas.Surface` painting | Partial: `hand-drawing.md` covers the garnish Blocking direction including `canvas.Surface`; `compose-not-repaint`, `tab-reinvent` and `composed-cell` are Blocking |
| Elevation is semi-flat; responsive is fit or swap | none | n/a | no rule found; judgement | open: no rule; judgement |
| A container routes every child method | `child-host-contract` | Blocking | none found | No gap found; no page needed |
| Constructors are `New*`, never `Make*` | none | n/a | `Make*` was unchecked (a production `Make*` is invisible to the catalog and runtime rules) | `framework-discipline.md` landed: `make-constructor` is Blocking |
| Package init order must not depend on file-name order | none | n/a | no rule found; would need a cross-file `init` analysis | open: no rule; would need a cross-file `init` analysis |
| Widgets own their size hints | `min-size-floor` (runtime) | Advisory | 48 findings, no ratchet | Partial: `advisory-ratchet.md` counts it in the baseline so it cannot grow silently; no per-rule ratchet; the clipping check lays each widget out at or above its declared minimum, so a finding names a missing or too-small minimum; claims-offered-height fails a widget whose Measure reports the height it is offered; min-size-floor skips overlay catalog entries (dialogs, menus, tooltips), like clipping and claims-offered-height, because the system positions them in the overlay pass and no parent can shrink them; every runtime probe builds its widget through one Starter-aware constructor (`constructWithStarter` in `conformance/runtime/runtime.go`: `New`, then `catalog.ApplyStarter`, then `core.PreviewTree`), so min-size-floor, claims-offered-height, purity, field-fuzz, clipping and the stale-exemption check all measure the widget a host builds — a widget whose content lives only in its Starter (BadgeOverlay's bell host) is no longer measured as the empty `New` — and a Starter error is reported as a finding rather than swallowed |
| Buttons: one primary, icons where the glyph is known | six button page rules | Advisory | run by per-page tests only; no sweep gated; the icon vocabulary is a short list | `buttons.md` landed with two of the six rules Blocking, plus `page-check-gate.md` (gate and full sweep); the icon vocabulary stays short by owner choice |
| No dead controls | `dnd-dead-target`, `dead-record-scope` | Blocking | covers two narrow shapes only; judgement otherwise | Partial: `dnd.md` landed; wider dead-control detection stays judgement (open) |
| Collections expose `SetSource` | `unbound-view` (page), glimmer `TestTreeBindingsConformance` | Advisory / Blocking | on a built widget none; in the document tier, for a file with no live builder, the `FindByID` excuse remains | `page-check-live.md`: built widgets are judged by source, visibility and content |
| Never filter, search or sort a partial set | none | n/a | judgement | open: judgement |
| No leaky abstractions; no runtime reflection | `leaky-import`, `no-runtime-reflect` | Blocking | `no-runtime-reflect` scanned only the ten widget packages, and only at Framework tier — garnish was documented as exempt, and a second rule policed the consumer side by looking for reflective method lookups | `framework-discipline.md` landed: `leaky-import` and `no-runtime-reflect` run over every glimmer package via `FrameworkWideConfig`, and `no-runtime-reflect` now covers every non-test Go file of garnish by walking the repository (no roots list, no exemption, no backlog). The consumer-side rule is gone: it needed a reflect import to fire, which the whole-tree rule already forbids, and its reason is recorded on the reflect section of `framework-discipline.md` |
| garnish concepts never move into glimmer | `leaky-import` (the other direction) | Blocking | one direction only by design | By design one direction only; `framework-discipline.md` records the boundary |
| Hand-drawing is a hard gate (garnish) | `hand-drawing` | Blocking | see "Compose, don't repaint" | `hand-drawing.md` landed (hard gate, Blocking) |
| Hand-compose is a hard gate | `hand-compose` | Blocking above the ceiling | scope was `widgets/ cards/ pages/`; `Row.Cells` built in Go and `StartAdornment = inputs.New...` were invisible; the rule saw only `AddChild`/`InsertChild`/`RemoveChild` while other attaching methods passed unseen | `hand-compose.md` landed with scope over every consumer file; the `Row.Cells` / `StartAdornment` shapes moved to `go-built-cells.md`; the method-switch gap is closed — the rule derives glimmer's whole child-attaching API from its source (`SetChildren`, `ClearChildren`, `SetContent`, `DetachChild`/`DetachChildren`, `AddTab`, `AddPage`, `AddAction`, `SetTrailing`, ...) and records the 199 findings added by the widening across 64 files as exact per-file counts in `conformance/handcompose_backlog.go` (`handComposeFindingsBacklog`) |
| Wires belong in the file | `hand-wiring`, `dual-wiring`, `dead-record-scope` | Advisory / Blocking | `pages/` only; no ceiling; constant configuration in `wire()` was invisible | `hand-wiring.md` landed (scope now `pages/` and `cards/`, per-file ceiling) and `wire-config.md` landed (constant configuration in `wire()`); gap closed |
| A designer save loses nothing | `TestDesignerSaveLosesNothing`, `TestEveryGlimmerFileRoundTripsByteIdentically` | Blocking, full tier only | carried drops were free; `-short` ran six fixed files; `glimmer-roundtrip -w` bypassed the gate | `docs/kb/designer/roundtrip-write.md` and `docs/kb/designer/roundtrip-gates.md` landed: refusal instead of a lossy rewrite, a drop budget, and a changed-files stand-in for `-short`; gap closed |
| Page composition (clipping, truncation, contrast, nesting, ...) | the page rules in `conformance/pagecheck` | Advisory | judged a designer preview only, first tab only, own parts exempt, no gate | `page-check-live.md`, `page-check-gate.md` and `preview-parity.md` landed: a live tier, every tab and state walked, a sweep with a backlog; still Advisory by design (no gate); preview-parity compares each registered card's file with its constructor and its backlog is empty; pages are also judged as built, by the sweep in package pages |

## See also

- [Garnish conventions](../conventions.md) — the repository rules this page's second table is checked against.
