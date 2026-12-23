# Ticket workflows: guards, owner routes, log (built)

Status: done (2026-12-15)

## What landed

**Shared guard + workflow lib** — `omni/workflow/` (public so mci and
garnish both import it; `omni/internal/` is unimportable outside omni):
`guard.go` (v1 JSON-logic: `ticket/data/actor/history/links` refs,
`eq/ne/empty/in/contains/regex/gt/gte/lt/lte/before/after + and/or/not`,
fail-closed), `owner.go` (fragment→kind ownership, handler names,
per-plugin emails, `TransitionRequest/Reply` wire shape, `AllowsActor`),
`log.go` (log kinds/statuses, `Validate`, `MergeTimeline`).

**TicketLog table** — `omni/schema/core-tickets.dsl` (`kind:
transition/run/error`, `status: ok/denied/failed`, `message`,
`data{guard_result, model, audit_event_id}`, `@audit @timestamps
@scoped`). Applies via self-migrate on boot. `guard` column comment now
names the v1 evaluator.

**mci enforcement + owner route** — `internal/tickets`: `TransitionInfo`
carries `Guard`, `transitionAs` evaluates it (deny logged + returned),
`AllowsActor` delegates to the shared lib, every attempt appends
TicketLog best-effort; new `StatesForTicket` + `CreateTicketLog`.
`internal/ticketworkflow`: `mci.workflow.transition` handler (edge →
actor → guard → write → log, denied either way); registered in
`cmd/mci/serve.go` beside `panels.describe`.

**garnish caller** — `app/server/gql/plugin_workflow.go`
(`CallWorkflowTransition`, offline → error). `app/bugfeed`: `Transition`
tries the owner route first (denial surfaces its message), falls back to
an edge-checked, guard-evaluated direct write — the old unchecked write
is gone. Offline review still works.

**GUI data layer** — `app/workflowgraph`: `FetchGraph` (states +
transitions per kind, foreign edges dropped), `GateBoard` (`○/●/·`),
`DOT` export, `FetchTimeline` (ticketLog + comments merged, kind
filters). Tested; canvas rendering stays designer-owned (next).

## Contracts

* Guard text is `""` or `v1:<json>`; unknown versions and eval errors
  deny. All existing rows have empty guards → behavior unchanged.
* Server stays dumb: stores rows, stamps initials, syntax-checks only.
* Audit = commits, comments = people, TicketLog = attempts (including
  failures that mutate nothing).

## Follow-ups (not started)

* Canvas rendering of `Graph.DOT`/gates/timeline in designer files.
* Generic kind→owner discovery via `GET /schema/dsl` markers (bugfeed
  hardcodes `mci` for bugs today).
* Per-plugin service accounts (`plugin-<name>@localhost`; mci keeps its
  legacy address) + patching old transition rows.
* Optional server `CHECK` on guard syntax; opt-in hard gate per kind.
