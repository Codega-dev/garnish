# Pluggable ticket detail panels

Status: in progress (2026-12-15)

## Goal

The tickets page shows one queue across all kinds and a detail bottom panel
that varies by ticket type: bugs, requirements, tasks/features, plus a base
ticket view that renders `data` jsonblob custom fields. The page must not
name the kinds it can show: an instance without the mci vocabulary has no
`bugs` view and must still work, falling back to the base panel.

This is the UI half of the backend rule already in place: `Tickets` is the
anchor, typed kinds (`ticket Bugs {}`, `ticket Requirements {}` in
`omni/schema/mci.dsl`) and runtime `TemplateTickets` (`omni/schema/
core-tickets.dsl:37-46`) extend it. The page reads the anchor; the panel
reads the extension.

## Non-goals

- No ticket widget in glimmer. Glimmer stays domain-free per
  `glimmer/CLAUDE.md` no-leaky-abstractions; it supplies only the generic
  seams this design reuses (registry, resolver, FS-style backend). The
  ticket panels live in garnish.
- No runtime Go plugin loading in wasm. Backend plugins are separate
  processes over reverse-RPC and cannot inject Go into the garnish binary.
  This design uses build-time Go registration (Tier 1) with a clean path to
  descriptor-driven rendering served by plugins (Tier 2). No JS/WASM
  frontend plugin bundles.
- No change to the queue query. It keeps reading the `Tickets` anchor with
  anchor-only columns (`pages/tickets.glimmer.go:91-99`). Typed columns stay
  on per-kind views.

## Layer decision

```
glimmer          generic toolkit: Container, Tree, Editor, catalog.Register,
                 command.SetCommandResolver, browser.SetOpener,
                 files.FS / BindImage, inputs.RegisterChatTransport,
                 editors.Flavor. No ticket import, ever.

garnish/widgets core TicketDetail + BaseTicketPanel (anchor header, comments/
  or  app/tickets links/tags, CustomFieldsForm). Generic, ships always.

garnish typed   BugPanel (existing widgets/Bug refactored), RequirementPanel,
  panels        ... each in its own file, self-registering via init().
                Absent when its vocabulary is absent.
```

Precedent for the registry shape is `widgets/filesource.go:30-50`
(`RegisterFileSource` / `FileSourceNames` / `NewFileSource`): a small
mutex-guarded map, built-ins registered in `init()`, consumers can add
their own. Panels copy that shape, not a new framework.

## Core types

New package `garnish/app/tickets` (not `widgets/`, so pages and widgets
both import it without a cycle):

```go
// Normalized kind slug: lower-cased `ticket` block name.
// "ticket" = bare anchor row, "templatetickets" = runtime templates,
// "bugs"/"requirements"/"tests" = mci vocabulary. Normalize with
// strings.ToLower; empty means "ticket".
func NormalizeKind(row map[string]any) string

type Panel interface {
    core.Widget
    // SetRow renders one ticket. Row is either the typed row (fetch path)
    // or the queue's anchor row (push path). Nil clears. Must tolerate
    // missing typed columns by degrading to anchor-only output.
    SetRow(row map[string]any)
    // SetRecordID points the panel's own record scope at a row id (empty
    // clears it). Push-only panels (base) ignore non-empty ids.
    SetRecordID(id string)
}

type Spec struct {
    // Kind slug this panel serves, e.g. "bugs". "*" is the base fallback.
    Kind string
    // Typed view to fetch for a full row, e.g. "bugs". Empty = anchor is
    // enough (base panel, and any kind that needs no extension columns).
    View string
    // Columns to select from View beyond what Apply binds (evidence keys,
    // data, component/repo/filePath...). Mirrors bugShotColumns in
    // widgets/bug_shotbody.go:23-27: the reason the query selects more
    // than the form binds.
    ExtraColumns []string
    New func() Panel
}

func Register(spec Spec)
func Lookup(kind string) (Spec, bool) // exact match, else ("*", true)
func RegisteredKinds() []string
```

Rules:

1. The page switches on `Lookup(NormalizeKind(row))`, never on string
   literals. The current `EqualFold(kind, "bugs")` in `pages/tickets.go` and
   the two-branch test in `pages/tickets_select_test.go:17-52` become
   registry lookups; the test gains a third case (unknown kind ->
   base panel, anchor row pushed).
2. Columns win over `data`. Copy the `BugShotBody` merge rule
   (`widgets/bug_shotbody.go:10-17`) into the base custom-fields reader:
   typed columns are the record; a same-named key inside `data` is a stale
   echo and never wins. Each typed panel declares its own column map next
   to the merge that needs it.
3. One panel instance per kind per detail host, swapped as a child. Keep
   the existing `databinding` contract: FETCH (`SetRecordID` -> query ->
   `Apply`) vs PUSH (`SetRecordRow`/`ApplyRow`, no query) from
   `app/databinding/record.go:39-44`. Push is what the queue uses when it
   already holds the row; fetch is the fallback for unknown ids.

## Base panel (always ships)

`BaseTicketPanel`: the `"*"` spec. Serves `ticket` (bare anchor) and any
kind with no registered panel, including all `templatetickets`.

Contents, in order:

1. Anchor header: title, state (display label via transitions, as
   `widgets/bug.glimmer.go:115` does), assignee/reporter. Bound to the
   anchor row only.
2. `CustomFieldsForm`: generic renderer driven by `TicketTemplateFields`
   rows for the ticket's `template_id`: `field_type` -> input widget
   (`text/int/decimal/bool/timestamptz/enum/uuid`), honoring `required`,
   `default_value`, `enum_values`, `display_order`. Values read/write the
   ticket's `data` map. No per-template Go code.
3. Shared appendages: comments, links, tags, attachments (anchor-referenced,
   uniform across kinds).

The base panel never queries a typed view (`View: ""`). It renders from
whatever row the host hands it.

## Typed panels (self-registering)

Each typed kind gets one file owning its widget, its record binding, its
column map, and its `init()` registration:

```go
// widgets/bug_panel.go (refactor of widgets/bug.go + bug.glimmer.go)
func init() {
    tickets.Register(tickets.Spec{
        Kind: "bugs", View: "bugs",
        ExtraColumns: []string{"data", "component", "repo", "filePath", "severity"},
        New: func() tickets.Panel { return NewBug() },
    })
}
```

- `BugPanel`: today's `widgets.Bug` + `ReviewPanel` evidence staging
  (`pages/bugs_review.go:168-193`) + workflow decision buttons
  (`offerTicketDecision`). Only generic-ticket reads stay in `ReviewPanel`
  (`SetTicket`/`TicketFromRow`); bug-only keys move into the panel.
- `RequirementPanel`, `TestPanel`, ...: same shape, owned by whoever owns
  the vocabulary. A third-party plugin's kinds ship as base-panel-only
  until someone writes their panel — the page still lists and edits them.

`RequirementPanel` etc. must satisfy the same `SetRow(nil)` clears and
missing-column degrades contract so a queue anchor row never blanks the
detail (the behavior `selectTicket` already implements for non-bugs rows).

## Host behavior (tickets page)

The detail host (`pages/tickets.go`)
owns: selection -> kind -> panel swap -> push-or-fetch.

```
onSelect(id, eventRow):
  row = eventRow ?? queueRowOf(id)   // never staler than the list
  kind = NormalizeKind(row)          // "" when list not loaded
  spec = Lookup(kind)
  panel = ensurePanel(spec)          // reuse if same kind, else swap child
  if row != nil && rowHasTypedColumns(row, spec) || spec.View == "":
      panel.SetRow(row)              // PUSH, no query
  else:
      panel.SetID(id)                // FETCH typed view by id
      onNull -> panel.SetRow(queueRowOf(id))  // wrong-kind byID resolves
                                          // null; fall back to anchor
```

- `queueRowOf` is the existing `listRowOf`/`queueRows` (visible nodes
  first, static root fallback).
- `rowHasTypedColumns` is per-spec: the panel reports which keys prove the
  row is already typed; default is "has View-specific key or kind ==
  templatetickets/ticket".
- Reuse the panel across selections of the same kind (keeps focus/scroll);
  swap only on kind change. As built, panels cache per spec kind and toggle
  visibility inside the detail column rather than being removed — record
  bindings and FindByID paths keep resolving while only the matching panel
  shows; the hidden panel is cleared so it holds no stale ticket.
- Decision writes (workflow transitions) stay with the host/panel as today
  (`decideTicket` -> store -> `advanceTicket` walks `queueRows`), not in
  the registry.

When mci is absent: `bugs` view missing, no `bugs` spec registered (its
file is behind the same build/file boundary as `mci.dsl`), `Lookup("bugs")`
misses, base panel renders the anchor row. Queue still lists the tickets
that exist (templates), because it never queried a typed view.

## Designer integration

- Panels are code-owned layouts (`*.glimmer.go` Build + `bindRecords`),
  same as `widgets/bug.glimmer.go:67-119` today. The designer edits inside
  them; it does not author the registry.
- Each panel registers a `catalog` entry + `DeclareRecordInput` (as
  `ReviewPanel` does in `review_panel.go:59-67`) so record binding and the
  inspector keep working.
- The existing `custom-fields` container slot pattern
  (`pages/designer_wiring.go:817-821`) becomes the `CustomFieldsForm` host:
  hide when the template defines no fields.

## Tier 2 (later, no rebuild for new kinds)

 Without changing the page: allow a backend plugin to serve a panel
 descriptor over reverse-RPC (e.g. `tickets.describePanel {kind}` ->
 `{fields, layout, view, columns}`), and add a `DescriptorPanel` that
 renders it with the same generic form builder as `CustomFieldsForm`.
 `Lookup` checks Go registry first, descriptor cache second, `"*"` last.
 Schema-fragment markers (`GET /schema/dsl` `# --- <name>.dsl ---`, see
 `omni/docs/kb/plugin-schema.md:67-81`) let garnish attribute `ticket`
 blocks to their owning plugin and ask the right one. Tier 1 panels keep
 working unchanged; descriptors cover kinds with no Go panel.

 State-dependent actions (per the requirements workflow: accept/reject
 on proposed, attest/withdraw past it) are served as per-state variant
 docs, not client conditionals: the describe payload carries
 `{state, doc}` variants beside the default doc, and the host mounts the
 variant matching the row's stored state name (case-insensitive,
 `state.name` path, default on unknown). Verdict writes go through
 proxied panel commands (`<plugin>.<kind>.decide` with a verb arg, ticket
 id in the proxy envelope); on success the host refetches the row, whose
 arrival reselects the variant — so a state move swaps faces with no host
 branching per kind. No expression language: visibility never evaluates
 in the client, per the binding-spec deferral.

### As built (client side)

The client half of Tier 2 landed as the view/controller split:

- `app/panels` — the wire `Doc` (layout `NodeJSON` + table-named datasets,
  record scopes, allowlisted wires; JSON-safe, no funcs) and the layered
  `Controller` command registry (host ids win, unknown commands no-op).
- `widgets.GlimmerView` — the shared renderer: `Materialize` layout (no
  designer chrome) + runtime `gqlsource`/`databinding` binding + wire
  installation. Implements `tickets.Panel`, so it mounts anywhere a panel
  mounts. v1 limits: Tree-target datasets with no filters, generic
  Label/TextInput/Editor/ComboBox record fields, Button/Clicked and
  Tree/RowClicked+Activated wires.
- `tickets.Spec.Doc` — a spec may carry a served doc instead of a `New`
  constructor; the tickets host mounts it in a per-kind `GlimmerView`
  (ids prefixed, changed docs remount) driven by a host controller
  (`selectTicket`). The plugins page renders the same docs in per-plugin
  accordions behind the `PluginPanelDocs` source seam (nil = section
  empty, page unchanged).

### As built, continued (folders + hosts + designer)

- `app/panels.ValidateDoc/ValidateSpec` — structural validation (unique
  ids, targets in-tree, fields inside scopes, allowlisted wire signals,
  view/scope fetch agreement). `tickets.LoadDirs` reads each configured
  plugin folder (one `<kind>.glimmer.go` file per kind, view derived at
  parse time); `tickets.RegisterDescriptors` registers the
  valid panels and rejects the rest with reasons; nothing invalid renders.
- Panel folders are configured in app settings (`panelDirs`, plugin name
  to directory); mci's live in `mci/panels/`. The tickets host loads them
  at page mount (`TicketPanelSurvey` seam) and re-reads on missing-kind
  selections, so saving a file upgrades the showing selection with no
  rebuild. Single doc per kind: verdict buttons left the panels for the
  command palette, so there are no per-state variants on disk.
- Commands proxy through `gql.PluginCall` (user identity, never the admin
  token) via `panels.Proxy` (dotted ids forward, bare host ids stay
  local, results async). Replies surface on `GlimmerView.SetNotice` on
  tickets and on per-card status lines on the plugins page.
- The designer explorer lists configured panel folders as roots and opens
  a `.glimmer.go` file as an editable canvas tab. The old reverse-RPC describe path and the virtual
  `plugin-views:` explorer are gone.

mci serves five kinds plus the status card from files
(`mci/panels/`, validated by its own suite). No kind ships a compiled
panel: the only compiled specs are the `"*"` base fallback (and test
fixtures) — kind UI lives in plugin folders or it does not exist.
Verdicts ride the command palette, not panel buttons, so panel files
carry a single doc with no per-state variants. The bugs file stages the
ticket's finding through a shared Evidence node the renderer fills from
the scope row; the node reuses the finding-content builder read-only,
with no full-size expander.

### As built, 2026-12

`cards.TicketDetails` replaces `BaseTicket` and `TemplateTicketPanel` as
the one default view for every kind with no view of its own. Files win
over compiled views: `tickets.Lookup` orders served view file, compiled
view, `"*"` — reversing the earlier "compiled views always win" rule, so
a kind's `<kind>.glimmer.go` file always overrides its compiled panel.
`NewTicketDetails` is the part a file places (`NewTicketDetails("details")`)
to embed the default view in its own layout; the tickets host drives the
placed part with the same `SetRow`/`SetRecordID` it calls on the view.

## Rollout

1. Add `app/tickets` registry + `NormalizeKind`, no behavior change.
2. Extract `BaseTicketPanel` (anchor + `CustomFieldsForm` + appendages);
   register as `"*"`. Keep `Bug` as-is, register as `"bugs"`.
3. Rewrite `selectTicket`/`selectTicketRow` to `Lookup` + push-or-fetch;
   extend `tickets_select_test.go` with unknown-kind -> base case.
4. Split `TicketFromRow`/`BugShotBody`: generic reads stay shared,
   bug keys move to `BugPanel`. Add record-query test per panel (as
   `bug_record_test.go` does: every selected column is read somewhere).
5. Move/rename Bugs page toward Tickets queue (anchor columns only);
   per-kind evidence/decision code moves into its panel file.
6. Tier 2 descriptor endpoint + `DescriptorPanel` when a second plugin
   needs custom UI without a garnish release.

## Verification

- `go build ./... && go test ./...` clean in garnish (and glimmer
  untouched — no ticket import may appear there; grep-gate it).
- `TestSelectTicket_RoutesByKind` extended: bugs -> typed fetch,
  templatetickets -> pushed anchor, unknown kind -> base panel push,
  unknown id -> fetch fallback.
- Per-panel record-query test: columns selected == columns read.
- Manual: full mci instance shows bug/requirement/task panels; instance
  with `mci.dsl` removed lists template tickets with base panels only,
  no blank detail, no missing-view errors.
