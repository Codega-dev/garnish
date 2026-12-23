# Objectives: seed metrics, readers, and the card

Status: in progress (2026-12-15)

## Goal

Turn the Objectives page from stubs into the loop's only dashboard: one
`ObjectiveCard` per objective, red first, each with current-vs-target, a
samples chart with a goal line, and children that explain a miss. Every
number on the page arrives through `metrics.Sample`; every judgment a
person makes arrives through a ticket verdict.

Background: `mci/docs/kb/plugins/mci/objectives.md` (what an Objective
is), `harness-loop.md` (miners, experiments, codify), `adjudication.md`
(every judgment a ticket). TMOG notes from the prior review: distinguish
zero from unavailable, leave gaps, replay the slow hour, and put
whole-machine history beside per-process evidence.

## Step 0 — ObjectiveCard widget (done)

`widgets/objective_card.glimmer.go` + `widgets/objective_card.go`:

- One `ObjectiveCard` per objective, stamped by `pages/objectives.go`
  `wireCards` (missed, active, met). Click carries the row key to the
  ticket surface via `OnOpen`.
- Template IDs (stable, inspector-mappable): `objective-title`,
  `objective-description`, `objective-value`, `objective-children`,
  `objective-samples`. `DeclareRecordInput("ObjectiveCard", title/string/
  SetTitle)` so the container wizard's Widget step offers it as a row
  template for the `objectives` table.
- Presentation owned by the widget: token-derived state border, em-dash
  for missing current (never a zero that never sampled), `FillNone` chart
  with a `MarkRule` goal line in ThresholdLine.
- `BindSamples` for the card; `NewObjectiveSamplesChart` for the bugs
  review evidence face — one binding home (`bindSamplesChart`).
- Reader limits found while building (do not regress): `Card.Body()` and
  the `charts` package calls have no reader form, so `Build` declares the
  content rows plus an `objective-samples` placeholder and the constructor
  wraps them in the `inputs.Card` chrome and swaps in the live chart under
  the same id. In-`Build` comments beyond the standard header do not
  round-trip either. Verified with
  `go run ./cmd/glimmer-roundtrip -q widgets/objective_card.glimmer.go`
  (must print nothing).
- 2026-09-12 GUI pass from the screenshot: one title per card (the body
  title/description labels duplicated the card headline/supporting, so
  they were removed — headline/supporting are the only title now), cards
  host is a 2-column grid with stretching cards, titles are selectable
  via the new glimmer Label default (selectable everywhere, tab order
  unchanged via `SkipTabStop`; Button/Link/Chip constructors clear the
  inherited opt-out, guarded by test), the turnaround ticket retargeted
  to 24h, and every card carries the bugs funnel beside its samples
  chart so time-per-state and count-per-state read without opening the
  ticket.
- 2026-09-12 funnel + goal visuals: new `MarkFunnel` in glimmer (centred
  trapezoids, widths ∝ count, stage/count/dwell labels, axes hidden),
  card and served funnel layers moved onto it, goal rules paint dotted
  red globally. Drive-by fix: goal layers were authored with
  `Horizontal: true`, which draws a *vertical* line at x=value (the flag
  names the value's axis) — every goal in the product was an invisible
  off-chart line. Now unset, doc comment corrected, tests updated.
- 2026-09-15 Sankey replaces the trapezoid on the card and the served
  face: new `MarkSankey` + `Sankey` variant in glimmer (one column per
  stage in frame order, pillar height is inventory on a square-root
  scale so small stages stay pillars, ribbons the in-window moves on
  an absolute square-root scale, exits repeat at the layer they left
  from with unsettled stock settled in a final column, moves back to an
  earlier stage re-entering like any other offramp (the outer-loop
  routing was tried and read as plumbing, so loops are gone), hover
  brightening on the primary/error tokens, labels inside the pillars,
  all chrome off). Zero-count links never resolve — the mark skips them
  before joining. Follow-up for near-zero windows: hairline overflow
  captions go only to stocked or flow-touched stages with collision
  culling, and the quiet regime has its own shot scene
  (`SankeyQuietShot`). omni
  `ticketFunnel` grew a `links` field (from/to/count over the window,
  same scope as stages) and garnish `FunnelSource` serves it as the
  `funnel-links` frame the mark joins by name. Drive-by fix,
  load-bearing: the engine audit recorder persisted pgx `[16]byte`
  uuids as JSON number arrays in every before/after snapshot
  (`marshalSnapshot` now normalizes to canonical strings,
  regression-tested), which had blinded ALL trail joins — live dwell,
  links, and the turnaround p90 all read empty. 542 existing rows
  repaired in place (backed up first, verified zero arrays left).
  Restart garnish to see it — the running GUI predates the new mark.
- Manual-chart follow-up (done 2026-09-12, `docs/plans/chart-filter-goal.md`):
  the Configure-chart dialog now authors const filters (new Filter step)
  and const goal lines (Plot step), `Series`/`ChartLayers` survive save →
  reopen, and authored datasets project onto served `DocSeries`. Row-driven
  filter/goal (per-card charts) is designed there, not built.

## Step 1 — Converge the kind, file four seeds

Served-doc format extension (done, dogfooding): `panels.Doc` now
carries series bindings (`DocSeries`: chart target, scope row, series
field, filter const-or-row, span const-or-row, bucket, aggregate, goal
const-or-row, title const-or-row), value functions on record fields
(`DocField.Func`, evaluated through the datasetio registry), and
`Card/Clicked` wires. Validation fails closed at registration
(`RegisterDescriptors` → `ValidateSpec`); the renderer degrades
(skips unresolvable charts, keeps field content on failed calls, paints
nothing until a scoped filter resolves). Two renderer findings are
baked in: installing a Clicked wire makes the card selectable (the
served Card schema has no Selectable field), and `NewChart` ships one
default layer (unbound means no query, not no layers).

mci already serves the new shape: the objectives detail face carries a
`samples` chart on its own series with the goal from `target`, and the
value label renders through `objectiveValueText`. The display text
itself is shared contract — `panels.ValueText`, with the compiled card
delegating to it, so served and compiled read letter-identical. (It
lives in `app/panels` rather than `widgets` so mci's "every served
kind validates" suite resolves the same registry without importing
GUI.) Also fixed here: the served face bound a nonexistent `window`
column; it binds `span`, matching `tickets.go:objectiveFields`.

Schema already names the trailing span `span` (`mci/internal/tickets/
tickets.go:objectiveFields` — `window` is a Postgres reserved word).

File each spec below via `CreateObjective` (lands in `proposed`), then a
human activates. Targets are drafts — confirm against the ledger/bench
history before activating; a rate carries a minimum sample (a perfect
week of eight fixes is not a trend).

| # | Title | Metric (reader) | Target | Direction | Span |
|---|---|---|---|---|---|
| 1 | Local fixes land | `fix.local_rate` (`fix-stats`) | 0.5 | above | 7d |
| 2 | Deterministic share rises | `fix.deterministic_share` (`fix-stats`) | 0.3 | above | 7d |
| 3 | Open audit findings at zero | `audit.open_findings` (`consistency-audit`) | 0 | below | 1d |
| 4 | Stack stays up | `stack.up` (`watchdog`) | 0.99 | above | 7d |

```go
// Seed 1 — headline loop health: most fixes land without escalating.
tickets.ObjectiveSpec{
    Title: "Local fixes land",
    Description: "Trailing-week share of fixes resolved without escalation. " +
        "Children: harness-gap Tasks filed by the ledger miner.",
    Metric: "fix.local_rate", Target: 0.5, Direction: "above", Span: "7d",
}
// Seed 2 — the codify goal: stop paying a model for mechanical work.
tickets.ObjectiveSpec{
    Title:       "Deterministic share rises",
    Description: "Share of resolved work settled by a deterministic rung ahead of the model. Children: codify Tasks from the codification miner.",
    Metric:      "fix.deterministic_share", Target: 0.3, Direction: "above", Span: "7d",
}
// Seed 3 — clean main branch proxy. Gauge, so a short span.
tickets.ObjectiveSpec{
    Title:       "Open audit findings at zero",
    Description: "Open consistency-audit findings. Missed means the sweep or file-audit already filed the explaining bug underneath.",
    Metric:      "audit.open_findings", Target: 0, Direction: "below", Span: "1d",
}
// Seed 4 — uptime. The watchdog's bugs parent here, not beside it.
tickets.ObjectiveSpec{
    Title:       "Stack stays up",
    Description: "Share of watchdog polls with the stack healthy. Children: watchdog bugs (spills, foreign models, stale status, restart streaks).",
    Metric:      "stack.up", Target: 0.99, Direction: "above", Span: "7d",
}
```

Next objectives after the seeds earn their place the same way: `mci
bench` already Samples every suite key with reader `bench`
(`grounding.accept_on/off`, `taskgen.gate_rate`, `pagebench.valid`,
`pagebench.gaps`, `replay.accept`, `testgen.kept`), and the coverage
source Samples `testgen.kept_per_gpu_hour` — file pagebench-gaps and
kept-tests objectives without writing a new reader.

## Step 2 — Go-bench reader (sketch, not yet built)

Wrap `go test -bench`, don't Sample it raw. One reader runs the
benchmarks pinned and parses the reporters both `-bench=.` and
`-benchmem` produce:

```sh
go test -run=^$ -bench=. -benchmem -benchtime=1x -count=3 ./...
```

```go
// cmd/mci/gobench_source.go (sketch): parse each result line and Sample
// two series per benchmark. The reader tag pins the machine; the metric
// name pins pkg+bench. Bench numbers never compare across machines.
var benchLine = regexp.MustCompile(`^(Benchmark\S+?)(?:-\d+)?\s+\d+\s+([\d.]+)\s+ns/op(?:\s+([\d.]+)\s+B/op)?(?:\s+([\d.]+)\s+allocs/op)?`)

func reportGoBench(ctx context.Context, pkg, name string, nsPerOp, allocsPerOp float64, host string) {
    base := "bench.go." + sanitize(pkg) + "." + sanitize(name)
    metrics.Sample(ctx, base+".ns_per_op", nsPerOp, "go-bench:"+host)
    metrics.Sample(ctx, base+".allocs_per_op", allocsPerOp, "go-bench:"+host)
}
```

Rules: run on one pinned machine at a pinned commit, on the conformance
lane when the bug tier is empty (like the objectives source); watch the
series with an above/below objective over a trailing window with a
minimum sample — never judge one run. Bench-harness failures (build
breaks, missing machine) are runtime bugs, not samples; bench
regressions are objective misses with the experiment Task underneath.

## Step 3 — Errors/warnings become bugs; model disagreements do not

Errors and warnings follow the miner discipline (`harness-loop.md`):
file per signature, not per occurrence; dedup-keyed, capped (`maxNew`),
`filedBy` set, parented to the serving objective at filing time, and
reconciled with auto-resolve when the signal goes quiet. The log miner
(panics, back-off streaks, model-endpoint errors, gate abstentions) and
the resource miner (spills, idle card with queued work) are the two to
wire first; the ledger and codification miners file Tasks, not bugs.

Bad model results stay on the Labels track (`adjudication.md`):
`misfit-sync` files confident disagreements, humans verdict confirmed /
 dismissed / malformed, and only decided tickets join training
data via `misfit-build`. A model being wrong is a label question, never
a bug.

## Step 4 — Make a miss explain itself

When the objective source flips met/missed, extend the one-line comment
it already posts into the four-reading form: symptom (current crossed
target), cause (top contributing child or metric), check (second
bottleneck ruled out), action (link to the child ticket). The
description carries the subtree roll-up; retiring never cascades.

## Step 5 — Turnaround objective + funnel face (done 2026-09-12)

"Bugs close within 24 hours" (retargeted from the provisional week):
p90 detect→terminal hours (`bugs.turnaround_hours_p90`, below 24, 7d —
calibrate from the first week of capture). Reader:
`cmd/mci/turnaround_source.go` (30m, conformance lane, min 5 closes or
no sample), wired in serve. Needed the audit trail first: `core-audit.dsl`
was never recorded in `schema_fragments` (seed-once), so `auditevents` never
existed and `ticketFunnel` errored — landed via `/schema/apply
{fragment: core-audit}`, capture verified flowing. Funnel face: `DocFunnel`
+ renderer + validation, served on the objectives detail doc (bugs
population) beside the samples chart.

Bugs fixed along the way (both now with regression tests): mci sample
writes sent `groupId`, which the server input does not declare — every
sample spooled forever; omni read every `decimal` as null (`pgtype.Numeric`
past graphql-go's Float, silently) — no target/current ever surfaced, so
the evaluator could never flip. Both serves restarted; the sweep card
went missed/181 red on the next evaluation.

## Validators (run after every step)
```sh
go build ./... && go vet ./widgets/ ./pages/
go test ./widgets/ ./app/projectwidgets/ -count=1
go test ./pages/ -run 'Objective|BugShot|BugsReview|Review' -count=1
go run ./cmd/glimmer-roundtrip -q widgets/objective_card.glimmer.go
../mci/mci.exe symcheck widgets/objective_card.go
../mci/mci.exe symcheck --glimmer widgets/objective_card.glimmer.go
go generate ./app/projectwidgets/...   # after any widgets/*.glimmer.go add/rename
```

Known-red before this plan (not caused by it, do not chase here):
`TestGroupFilter_PersistsToDoc`, `TestGroupPanel_SelectionHidesNodes`,
and `TestGlimmerFilesRoundTrip` on `pages/objectives.glimmer.go`,
`pages/plugins.glimmer.go`, `pages/review.glimmer.go`,
`widgets/review_panel.glimmer.go` — all fail with this plan's changes
reverted too.
