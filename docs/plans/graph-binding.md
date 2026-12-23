# Plan: graph binding as a container variant

Status: proposed (2026-12-15)

A `Graph` that stamps one node per row is a container that stamps nodes
instead of widgets. So this reuses the container flow — same Data picker,
same Widget combo, same inspector field mapping, same `ItemBindings` — plus
one edges source step. No new `DataShape`, no glimmer changes.

## Shape of the reuse

| Container today | Graph variant |
|---|---|
| Data: nodes query (`ds.Op`) | Same picker, same dataset `Op` |
| Edges: — | **New:** second source step → `ds.Edge` (own `Op`, or "same table" + from/to fields for self-edges) |
| Widget: compat-filtered row-widget combo stamps the first doc child as template | **Same component** (extracted, see S3); template child is a hidden prototype, never a visible row |
| Inspector maps template fields → inputs (`ItemBindings`) | **Same, verbatim** — `bindableTemplateWidgets` is doc-structure-based, not type-based |
| Actions step (`ItemWires`) | Skipped v1 (no per-node behaviour step) |
| Preview: stamped widgets + samples | Preview: stamped nodes + resolved edges, layered-arranged, over samples |
| Emit: template closure + updater, placed in layout | Emit: **same closure + updater**, placed via `AddNode`; edges resolved by key; `AutoArrange` |
| Canvas: `stampSamplePreviews` | `applyGraphConfig`: sample nodes + sample edges + arrange |

## What is genuinely new (small)

1. **`EdgeSource` model** (`app/models`, next to `dataset_board.go`):
   `Op gql.Operation` + `FromField, ToField, LabelField string` +
   `SampleRows`. One target, one dataset, one wizard — edges are subordinate
   (no edges without nodes), so they nest on the dataset instead of becoming
   a second dataset with cross-dataset ordering rules.
2. **Edge resolution + arrangement in emit** (`datasetio/bind_graph.go`,
   mirroring `bind_board.go`): stamp nodes (reuse `EmitItemTemplate` +
   `emitItemUpdater`), resolve edge rows to node keys (skip unknown
   endpoints — the Kanban unknown-lane rule), `AutoArrange`. Refuse: no
   template child (container rule), no nodes `Op`, edge source without
   from/to fields.
3. **Widget-step extraction** (`pages/`): the compat combo + seeding guard +
   template stamping moves into a shared component both wizards embed. The
   container keeps its func-combo and Actions step around it.
4. **Routing**: `Graph` declares `DataShapeRows` (same appetite class as
   `Container` — stamps per row) and `openBindingWizard` key-branches to the
   graph flow, exactly like the `*inputs.Container` branch. Gear flows
   through the existing `onConfigureData` path untouched.

## Deliberately out (v1)

- **Positions are derived, never persisted.** Layered arrange on every refresh, like
  the workflow page does today. User drags are transient. A position store
  is a separate feature.
- **No Layout step.** Default layered direction; a direction question is a
  follow-up, not a v1 blocker.
- **No live source.** Snapshot projection + reload (Watch both queries),
  matching the workflow page. A live `SetSource` would fight user edits.
- **No UML typed mapping.** Generic nodes+edges only; class/association
  semantics (attributes, inheritance vs association rendering, the 5-kind
  binder) is its own flow later. No new shape for it either until the seam
  exists (Items lesson).
- **No Filter step.** `ds.Filter` still applies server-side if hand-authored;
  no filter UI, mirroring the container wizard.

## Slices

- **S0 — verify (no code):** `*graphs.Graph` registry key qualifier for the
  target predicates; confirm skipping prototype attach in `materializeNode`
  breaks no child-count invariant (Tab/Step/RadioCard deferrals are the
  pattern to follow); confirm `AutoArrange` default options suffice for
  preview.
- **S1 — model:** `EdgeSource` + `Dataset.Edge`, clone support, emit literal
  + parse decode + round-trip test, `BoardFields`-style edge field helper.
- **S2 — emit + validity:** `IsGraphTarget`, `emitGraphBinding` (table +
  func-node sources; func edges out of scope — refuse loudly), `validDatasets`
  acceptance (template child required, container rule), content + refusal
  tests.
- **S3 — wizard variant:** extract shared Widget-step component from
  `ConfigureContainerData` (container keeps func-combo + Actions);
  `ConfigureGraph` page: Source → Widget (shared) → Edges (second picker +
  from/to/label fields, same-table option) → Preview (arranged samples).
  Handles/round-trip/source/seed/slots/edges/preview/nav tests.
- **S4 — routing + canvas + docs:** `DataShapeRows` declaration is glimmer's
  (one-line catalog edit, landed first per convention); key-branch in
  `openBindingWizard`; "Configure graph…" label; `materializeNode` prototype
  skip; `applyGraphConfig` stamping; menu + canvas tests; KB page
  (`docs/kb/pages/configure-graph.md`).
- **S5 — proof: decided against migrating the workflow page.** Reviewed
  `pages/workflow.go` `SetGraph`: per-state cards with category tinting,
  actor icons, gate-mark edge labels, spine-profile layout, the gate board
  panel, and kind scoping — a bespoke designed surface with no declarative
  home in the generic flow. Migrating it would regress it to prove a point.
  The flow stands on its own proof instead: right-click routing, wizard
  steps, emit-valid Go, and canvas stamping, each tested (see Test contract).
  The workflow page keeps its hand-rolled fetch; a future per-node-style or
  spine-profile feature would reopen the question.

## Test contract (per slice)

Model round-trip; emit content + refusal cases; validity keep/drop;
wizard handles / glimmer round-trip / source + edges choice / seed
idempotence / preview notes / stepper walk; menu routing; canvas stamp from
samples. Pre-existing failures stay pre-existing (verified via stash each
time, as with the board build).
