# Garnish client architecture plan

Status: in progress (2026-12-15)

## Context

The ticketing pages (Tickets, Groups, Templates, WorkflowDesigner,
TicketLinks, People) have shipped end-to-end against the codegen
engine and converged on a recurring shape: a `gqlsource.Source` for
the list view, hand-written GraphQL mutation strings inside button
handlers, and manual `Reload()` on success. The pattern works but
costs ergonomically — each new page repeats it, mutations are
stringly-typed, validation has no home, and there's no shared place
to attach cross-cutting concerns (retries, tracing, error display).

This plan establishes three foundations the future binding work will
build on:
  
1. **Op-as-type** — every query/mutation is a typed Go struct that
   owns its GraphQL text, validates its inputs, and decodes into a
   typed result. The current inline-string pattern becomes one Op
   per call. A generic runner handles validation, transport, and
   decoding once.
2. **Client-side validation codegen** — typed `Validate()` methods
   generated from the same DSL `validate(...)` rules the server
   evaluates (see [codegen/docs/plans/server-expansion.md](../../codegen/docs/plans/server-expansion.md) M2).
   Mirrors the server's rule vocabulary so a fuzz test can assert
   client and server agree.
3. **Dataset declarations in `project.Document`** — named queries
   with filters declared as typed Go values that pages reference by
   name. No runtime magic; pages still wire datasets to widgets
   imperatively. Sets up the substrate for the future binding spec
   without committing to its full runtime.

The full binding spec runtime — reactive dataset graph, two-way
binding for `TextInput`, selection-state lifecycle, conditional
bindings — is **deferred** to a separate plan. Several open design
questions need to settle first; see "What this plan deliberately
doesn't include" below.

## Confirmed decisions

These were settled in design discussion; they're inputs, not open
questions.

1. **Go is the only language.** Specs, ops, validators, future
   bindings — all are typed Go values. No YAML, no JSON, no
   expression language. Closures handle conditionals and
   computations.
2. **No reflection at runtime.** Glimmer's TinyGo/wasm constraint.
   Validators are generated as typed switches per rule kind, not
   tag-scanning at runtime.
3. **No macros, no formula language.** The escape hatch is hand-
   written Go. When a binding can't be expressed declaratively, the
   user writes a method on the page struct and the spec references
   it by name.
4. **Validation rule vocabulary mirrors `go-playground/validator`.**
   Same rule names and semantics. Closed set (~25 rules) defined
   server-side; client codegen mirrors them.
5. **Op-as-type structure**: an `Operation` interface (`GraphQL()`,
   `Vars()`, optional `Validate()`) and a generic `Run[Res any]`
   runner. Result types are plain Go structs decoded via standard
   `encoding/json`.
6. **gqlsource stays** for list-bound widgets (Tree, Autocomplete).
   It already does paged streaming, subscriptions, filter/orderBy
   injection. Op-as-type covers the non-list mutation surface; the
   two coexist with a clear seam (`Source.Execute` for ad-hoc
   mutations is deprecated in favor of `Run` once the refactor lands,
   but the read path stays).
7. **Dataset declarations are page-level Go values**, not document-
   level metadata. They live in the page's `*.go` file alongside the
   `Build()` method. `project.Document` carries no dataset metadata;
   garnish reads them from the Go AST when the designer needs them.

## Phases

Each phase is independently shippable. Phase 2 is gated on server
M2; Phase 3 has a small dependency on Phase 1's Op interface.

### Phase 1 — Op-as-type framework + page refactor

The core abstraction and the migration of existing pages to use it.

- New package `garnish/gql/`:
  - `gql/operation.go`: `Operation` interface (`GraphQL() string`,
    `Vars() map[string]any`), `Validator` interface (`Validate() error`).
  - `gql/run.go`: generic `Run[Res any](ctx, client, op) (Res, error)`
    runner. Calls `Validate()` if implemented, dispatches, decodes,
    surfaces structured errors.
  - `gql/client.go`: `Client` wrapper around the existing
    `gqlsource.doGraphQL` transport. Carries endpoint, API key, HTTP
    client. `ClientFromAppSettings()` factory.
  - `gql/error.go`: `ValidationError`, `TransportError`,
    `GraphQLError` types so callers can `errors.Is` against them.
- New package `garnish/ops/`:
  - One file per table family: `ops/tickets.go`, `ops/groups.go`,
    `ops/templates.go`, etc.
  - Each file defines the Op structs and result types used by the
    page that owns the table.
  - Example shape:
    ```go
    type CreateTicket struct {
        Title    string
        GroupID  string
        ParentID string  // empty = root
    }
    func (op CreateTicket) GraphQL() string { return `mutation(...){...}` }
    func (op CreateTicket) Vars() map[string]any { ... }
    type CreateTicketResult struct {
        CreateTickets struct { ID, Path string } `json:"createTickets"`
    }
    ```
- Refactor pages to use Ops. Existing pages and the count of inline
  mutation strings:
  - [pages/tickets.go](../../pages/tickets.go) — 3 mutation strings (Create,
    Update path, Delete) + 1 query (fetchTicketPath)
  - [pages/groups.go](../../pages/groups.go) — same shape as tickets
  - [pages/templates.go](../../pages/templates.go) — 4 mutations (template + field
    CRUD)
  - [pages/workflow_designer.go](../../pages/workflow_designer.go) — 4 mutations
  - [pages/ticket_links.go](../../pages/ticket_links.go) — 2 mutations
  - [pages/people.go](../../pages/people.go) — 2 mutations
  - Total: ~17 inline mutations → ~17 Op structs.
- Keep `gqlsource.Source` for the list views; only the inline
  `Source.Execute(ctx, "mutation { ... }", vars)` calls migrate.
- Tests:
  - Per-Op unit tests: construct, `Vars()` returns expected map,
    `GraphQL()` returns parseable query text (parse via codegen's
    parser).
  - Mock `Client` for testing handler logic without hitting the
    network.
- Cleanup: once all pages are migrated, deprecate `Source.Execute`
  (rename to `executeRaw` and unexport, or remove if no callers
  remain).

**Scope cost**: 3-5 days. Mechanical refactor + framework code.
**Risk**: low. The refactor is one mutation at a time; each can
land independently.

### Phase 2 — Client-side validation codegen

**Depends on server-expansion M2** (DSL `validate(...)` parsing into
IR `[]ValidateRule`).

- New tool `cmd/genvalidators/main.go`:
  - Reads the project's `schema/*.dsl` via the existing
    [internal/project/dslimport](../../internal/project/dslimport/) package.
  - Per table, emits one `validate_<table>.go` file with a typed
    function `Validate<Table>Input(in <Table>Input) error`.
  - Output location: alongside the existing `models/` directory,
    new directory `validators/`. Pattern matches the existing
    `models/<name>.go` round-trip.
- The generator emits a switch over the same rule kinds the server
  evaluates. Each rule is a hand-written function in a shared
  package (`gql/validate/rules.go`) — `Required`, `Email`, `Min`,
  `Max`, `Len`, `OneOf`, etc. The generator only stitches calls
  together; the rule implementations live in source.
- Op input structs gain `Validate()` methods that delegate to the
  generated function:
  ```go
  func (op CreateTicket) Validate() error {
      return validators.ValidateTicketsInput(validators.TicketsInput{
          Title: op.Title, GroupID: op.GroupID,
      })
  }
  ```
- `go generate ./validators/...` runs the codegen, same pattern as
  the existing `widgetschema` regeneration.
- Tests:
  - Per-rule unit tests on the rule functions (`Required("")` →
    error; `Required("x")` → nil).
  - **Parity fuzz test**: same inputs through the client validator
    and the server validator (in-process via the engine package);
    assert identical errors. Catches semantic drift.

**Scope cost**: 3-4 days.
**Risk**: medium. Drift between client and server rule semantics
is the main bug class; the parity test mitigates it but only catches
cases the test covers.

### Phase 3 — Dataset declarations in project documents

Names the queries pages already issue. Sets up the substrate for
the binding spec without committing to its runtime.

- New file `garnish/internal/project/dataset.go`:
  ```go
  type Dataset struct {
      Name    string             // referenced from bindings
      Op      gql.Operation      // the query (typed Op)
      Filter  map[string]Ref     // ref to widget value, ctx, constant
      OrderBy []OrderClause
      Refresh RefreshPolicy      // on subscription, on mount, manual
  }

  type Ref struct {
      Kind   RefKind  // RefWidget, RefContext, RefConstant
      Source string   // widget id, context key, constant value
      Field  string   // attribute on the source (e.g. "value")
  }
  ```
- Datasets are defined as package-level `var` declarations in the
  page's `.go` file, parallel to how subscribers are defined today
  in `models/<name>.go`:
  ```go
  var TicketsListDataset = project.Dataset{
      Name: "openTickets",
      Op:   ops.ListTickets{},
      Filter: map[string]project.Ref{
          "groupId": project.RefWidget("tickets-group", "value"),
      },
      OrderBy: []project.OrderClause{{Field: "path", Dir: project.Asc}},
      Refresh: project.RefreshOnEvent("ticketsEvents"),
  }
  ```
- `gqlsource.Source` gets a `NewFromDataset(cfg, dataset)` factory
  that translates a Dataset into the existing Config shape. Pages
  call this instead of inlining Config:
  ```go
  src := gqlsource.NewFromDataset(cfg, TicketsListDataset)
  ```
- Designer integration: the UML page (or a new "Data" panel) can
  parse the page's Go file (already done by
  [internal/project/goread](../../internal/project/goread/)) to list
  the datasets a page declares. This is read-only in Phase 3 — the
  designer doesn't author datasets visually yet.
- Tests:
  - Round-trip: a project with datasets saves and loads without
    losing fields (via the existing `garnishemit` test pattern).
  - `NewFromDataset` produces the same `gqlsource.Source` as the
    equivalent inline `Config` would have.

**Scope cost**: 2-3 days.
**Risk**: low. Pure-data additions; the runtime is unchanged
beyond the factory.

### Phase 4 (DEFERRED) — Binding spec runtime

Open questions in this area:

- **Reactivity primitive** — closures need to subscribe to their
  dependencies. Manual wrapping (caller writes `c.Dataset(...)`)
  vs. static analysis (compiler/codegen identifies deps from
  closure body). Affects whether bindings feel like SwiftUI or
  like raw callbacks.
- **Selection state lifecycle** — when `tickets-tree.selectedRow`
  disappears after a reload, does it auto-clear or stay stale?
- **Dataset shape vocabulary** — `shape: single` first-class
  (typed differently from list) or just `list with limit:1`?
- **Two-way binding semantics for TextInput** — debounce policy,
  optimistic vs. confirmed, conflict resolution on server push.
- **Cross-dataset filter dependencies** — dependency-graph walking
  algorithm, ordering, glitch-free updates.
- **Constants and lookups** — how `$constants.templates.initiative`
  resolves through a lookup against another dataset.

These need design discussion before implementation. Phase 4 lands
as its own plan once the questions settle.

## Implementation order

Phases 1 and 3 are independent and can run in parallel.
Phase 2 is gated on server-expansion M2.

```
Phase 1 (Op-as-type + refactor) ──┐
                                  │ Phase 2 (validation codegen)
Phase 3 (Datasets in Document) ───┘   (gated on server M2)
```

Suggested order if single-stream: Phase 1, then Phase 3, then Phase 2
when server M2 lands. Phase 1 first because it produces the typed
Op structs that Phase 3 references and that Phase 2 attaches
`Validate()` to.

Total: roughly 1-2 weeks of focused work.

## Architecture sketch

```
┌──────────────────────────────────────────────────────┐
│  page (e.g. pages/tickets.go)                        │
│                                                      │
│  var TicketsListDataset = project.Dataset{...}       │
│                                                      │
│  func (t *Tickets) onAdd() {                         │
│    op := ops.CreateTicket{                           │
│      Title: textOf(t.titleIn),                       │
│      GroupID: textOf(t.groupIn),                     │
│    }                                                 │
│    res, err := gql.Run[ops.CreateTicketResult](      │
│      ctx, t.client, op)                              │
│    ...                                               │
│  }                                                   │
└──────┬───────────────────────────────────────────────┘
       │
       ▼
┌──────────────────────────────────────────────────────┐
│  garnish/gql/                                        │
│    Operation interface, Run runner, Client wrapper   │
│    Validator interface                               │
└──────┬───────────────────────────────────────────────┘
       │
       ▼
┌──────────────────────────────────────────────────────┐
│  garnish/gqlsource/  (existing; transport layer)     │
│    doGraphQL, WS subscriptions, list paging          │
└──────────────────────────────────────────────────────┘
```

Generated artifacts under `validators/<table>.go` and (eventually)
under `bindings/<page>.go`.

## Critical files

Existing files touched:

- [garnish/gqlsource/source.go](../../gqlsource/source.go) — add
  `NewFromDataset(cfg, ds)` factory; deprecate `Source.Execute` once
  pages migrate.
- [garnish/pages/tickets.go](../../pages/tickets.go) and the other 5
  page files — replace inline mutation strings with Op + `gql.Run`.
- [garnish/internal/project/](../../internal/project/) — add
  `dataset.go` with the new types.
- [garnish/cmd/genprojectwidgets/main.go](../../cmd/genprojectwidgets/main.go)
  — pattern reference for the new `genvalidators` tool.
- [garnish/internal/project/dslimport/dslimport.go](../../internal/project/dslimport/dslimport.go)
  — the codegen reads through here to get DSL → IR.

New files:

- `garnish/gql/operation.go`, `run.go`, `client.go`, `error.go`,
  `validate/rules.go`.
- `garnish/ops/<table>.go` — one per table family.
- `garnish/internal/project/dataset.go`.
- `garnish/cmd/genvalidators/main.go` — the validator codegen tool.
- Per-project `validators/<table>.go` — generated.

## Verification per phase

**Phase 1**:
- `go build ./... && go test ./...` clean.
- Each refactored page works against a live codegen server (manual
  smoke: create, list, delete a row on each page).
- Each Op has a unit test covering `Vars()` shape and `GraphQL()`
  parseability (use the codegen DSL parser to verify the query
  text parses).

**Phase 2**:
- Per-rule unit tests pass.
- Generator output reproducible: `go generate ./validators/...`
  produces byte-identical files on repeat runs.
- Parity fuzz test: 1000 random inputs through both client and
  server validators, assert identical (rule, field) tuples in errors.
- `go test` clean after regeneration.

**Phase 3**:
- Round-trip: project with declared datasets saves to `.garnish.go`
  and reloads with identical content.
- `NewFromDataset` produces the same `Source` (compared by
  generated query text and config fields) as the equivalent
  hand-written `Config`.
- Existing page tests pass after `Source` creation is rewritten
  to use `NewFromDataset`.

## Open risks

- **gqlsource overlap.** Today's `gqlsource.Config` and the new
  `project.Dataset` carry overlapping fields (filter, orderBy,
  refresh). The factory bridges them, but they're effectively two
  spellings of the same concept. Long-term consolidation: drop
  Config and have gqlsource accept Dataset directly. Defer until
  Phase 4 is on the horizon and the shapes are stable.
- **Subscription path.** Each page hand-builds `Watch()` against a
  hard-coded subscription field. Ops don't speak subscriptions yet;
  the binding spec phase will need a subscription Op concept.
  Acceptable for now — pages still work — but worth flagging that
  the Phase 1 Op layer is queries + mutations only.
- **Generator file ownership.** `validators/<table>.go` is fully
  generator-owned; the file header must say "DO NOT EDIT" and CI
  should fail if a developer hand-edits one. Same convention as
  `widgetschema_gen.go` and `page_builders_generated.go` today.
- **Migration churn.** ~17 inline mutations move to ~17 Op structs
  during Phase 1. Possible to break a page in subtle ways
  (variable type changes, error-handling shifts). Mitigation: do
  one page at a time, run the full test suite after each, commit
  per page.
- **DSL → client codegen path** (Phase 2): the project's IR is
  consumed by dslimport. If a DSL field's `validate(...)` rules
  parse on the server but not the client (due to parser bugs in
  either), drift goes undetected. Mitigation: server M2 lands the
  parser; this plan's Phase 2 reuses it via dslimport, so there's
  only one parser to maintain.

## What this plan deliberately doesn't include

- **Binding spec runtime.** Deferred to Phase 4; needs answers to
  open questions on reactivity, selection lifecycle, two-way
  binding, cross-dataset deps.
- **Visual designer for datasets.** Datasets are authored as Go
  in Phase 3. A Data panel in the designer (read or write) comes
  with Phase 4.
- **Computed/derived values.** No formula language. When a value
  must be derived, the user writes a method on the page struct;
  the binding (Phase 4) references it by name.
- **LLM-assisted Op authoring.** The Op-as-type pattern is
  LLM-friendly by construction (small, typed, regular). A
  generator that produces Ops from informal user intent comes
  after the spec is stable; not part of this plan.
- **Subscription Ops.** Mutations and queries first; subscription
  Ops when the binding work needs them.

## How a fresh session picks this up

1. Read this file end to end.
2. Read [codegen/docs/plans/server-expansion.md](../../codegen/docs/plans/server-expansion.md)
   for the dependency story (Phase 2 needs server M2).
3. Read [garnish/gqlsource/source.go](../../gqlsource/source.go)
   and [garnish/gqlsource/gql.go](../../gqlsource/gql.go) for the
   current transport layer.
4. Read one existing page end to end (suggested:
   [pages/tickets.go](../../pages/tickets.go)) to see the current
   pattern Phase 1 refactors away.
5. Pick a phase, write tests first, implement.
6. For Phase 1: do the framework first, then refactor pages one at
   a time. Commit per page.
7. For Phase 2: wait for server M2 to land; then write the
   generator, hand-write rule functions, regenerate, parity-test.
8. For Phase 3: add Dataset types first, then the factory, then
   migrate one page's `Source` construction to use it.

Commits reference this plan:
`client-architecture Phase 1: Op-as-type framework`,
`client-architecture Phase 1: refactor tickets page to Ops`, etc.

There are no architecture decisions left at the plan level —
the "Confirmed decisions" section settled them. Per-phase choices
(exact Op naming, file layout under `ops/`, generator output
formatting) are at the implementer's discretion guided by
existing conventions.
