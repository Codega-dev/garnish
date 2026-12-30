# garnish knowledge base

garnish is a WYSIWYG designer that consumes glimmer. You describe your
interface by arranging widgets on a canvas; garnish turns the arrangement
into a running application backed by omni — the same widget catalog
glimmer renders, the same ticket store mci works, one project document
model underneath.

This knowledge base covers garnish's own surfaces: the designer canvas
and the pages shipped with it. The widget contracts live in glimmer's
knowledge base; the server and plugin contracts live in omni's and mci's.
Each page here is a context file — the assumptions that travel with the
topic, pitched at what-and-why so a refactor doesn't invalidate it.

Every page is the repo-side source for its server copy: edit here and
push with `kbupload -root docs/kb/pages` to `/garnish/pages`; uploading
overwrites pages of the same name and deletes nothing. See
[garnish.md](garnish.md)'s "Where the kb goes when uploaded".

## Orientation

Read the project README first for what garnish is; then:

- **[Ecosystem primer](garnish.md)** — the four repositories (glimmer,
  garnish, omni, mci), what each owns, where every question is answered,
  and the one attribution rule: every write names the signed-in viewer
  (`app/viewer`), never the first human on a user list.
- **[Conventions](conventions.md)** — the rules specific to this repository:
  no leaky abstractions in either direction, app-level invariants in
  `main.go`, the design directories and their generator, hand-drawing as a
  hard gate, a retired widget migrates in the loader, a designer save loses
  nothing and every `.glimmer.go` round-trips byte-identically, a glimmer
  file may declare any child its package can construct, cross-repo change
  order.
- **[Designer drag-and-drop](designer/drag-and-drop/index.md)** — the canvas
  contract: drop regions, ghost previews, and what a drop may target.
  With its [drop-region behavior](designer/drag-and-drop/drop-regions.md)
  and [visual verification](designer/drag-and-drop/verification.md).
- **[Designer undo](designer/undo.md)** — the canvas undo contract: one
  snapshot per mutation, the push-after-success funnel, and the
  saved-baseline dirty rule.
- **[Typed edits](designer/typed-edits.md)** — the `Edit` type, the three
  ladder rules, the all-or-nothing and one-undo-step contract, and `NodeAt`.
- **[Grid layout](designer/grid-layout.md)** — a Grid container's two modes
  (fit to width, fixed), its inspector rows, a child's Span, and the file form.
- **[Field conditions](designer/field-conditions.md)** — every inspector field
  takes ordered *when → value* conditions in place: what they can compare,
  per-row conditions on variants, and how they persist.
- **[Editing and validation](designer/editing-and-validation.md)** — the
  column Editing card (editor kind, static options, Min / Max / Step, message)
  in the binding dialog and the canvas column menu, and the inspector's
  Validation block on every field.
- **[Button rules](conformance/buttons.md)** — six advisory page rules
  that flag the wrong button: more than one Filled sibling, runs of bulky
  labelled actions, verbs that should be icons, unknown glyphs, icon
  buttons without a tooltip, and the Filled-area budget. Also covers the
  icon vocabulary they read and the sweep report.
  Beside it: [dnd-contract / dnd-dead-target](conformance/dnd.md) and
  [hand-compose](conformance/hand-compose.md).
- **[Every rule, what enforces it, what it misses](conformance/rules.md)** —
  the full rule index: every name in `AllRuleNames()`, its severity, where
  it runs, and the rule page or source behind it — plus the
  documented-rule-versus-enforcement table with each known gap and where it
  stands. Beside it: [raw-type](conformance/raw-type.md),
  [go-built-cells](conformance/go-built-cells.md),
  [wire-config](conformance/wire-config.md),
  [hand-wiring](conformance/hand-wiring.md),
  [unknown-names](conformance/unknown-names.md),
  [unknown-icon](conformance/unknown-icon.md),
  [page-check-live](conformance/page-check-live.md),
  [page-check-gate](conformance/page-check-gate.md),
  [preview-parity](conformance/preview-parity.md),
  [advisory-ratchet](conformance/advisory-ratchet.md),
  [scan-roots](conformance/scan-roots.md), [glyphs](conformance/glyphs.md),
  [suppressions](conformance/suppressions.md),
  [package-docs](conformance/package-docs.md),
  [hand-drawing](conformance/hand-drawing.md) and
  [framework-discipline](conformance/framework-discipline.md); and under
  the designer entries [roundtrip-write](designer/roundtrip-write.md) and
  [roundtrip-gates](designer/roundtrip-gates.md).
- **[Catalog–schema inventory](catalog-schema-inventory.md)** — the saved
  schema fields glimmer's catalog does not list (the reverse of the parity
  gate), each sorted into alias / style / base / dedicated path / not a
  property with its glimmer package; the fate of every `skipConfigFields` and
  `curatedFields` entry; tree-shape element structs against glimmer child
  kinds; every place a field name is persisted as data and whether a rename
  needs a migration; and the saved uses, schema-only types and glimmer's
  save-access backlog the next stage needs.

## Pages

- **[Auth](pages/auth.md)** — sign-in through omni SSO: the per-user key
  is the only data token, the operator token is for operator actions
  only, and the sign-in gate owns the window while no key is stored.
- **[Settings](pages/settings.md)** — the app-settings form: connection
  config only, the operator token field, the signed-in state with
  sign-out, and why existing settings files need no migration.
- **[Tickets](pages/tickets.md)** — the cross-kind queue: the
  open-category inclusion filter, multi-select with bulk edit, and the
  page's write-error alert. Designs tickets with a page-model bundle
  render the [page design view](pages/page-design.md) in the detail
  column.
- **[Wiki](pages/wiki.md)** — the wiki client as garnish mounts it: who is
  signed in, `#/wiki` addresses, the chat, the plugin's screens, and
  `#/tickets/<ticket id>` (and its comment form) opening a ticket from a page.
- **[Board](pages/board.md)** — the kanban board over running tickets:
  the person's own lanes, the filter bar with saved filters, drag moves
  along the workflow's legal edges, and opening a ticket from a card.
- **[Page design](pages/page-design.md)** — the page-model loop: the
  three alternatives as thumbnails, the picked live tree, the editable
  brief card, pins, questions, and Revise / Approve / Open in canvas;
  entered from the Designer's New design chat tab or a Designs ticket.
- **[Designs](pages/designs.md)** — design work in the Designer: the
  design list with a kind filter, design tabs beside the files, a New
  design button opening chat in the strip, and the board view for
  widget and card designs.
- **[Data browser](pages/data-browser.md)** — the Data destination: a
  tab view of Tables (any table the caller can read, editable in place, no
  page designed for it), Views and Groups, whose tree edits a group's handle.
- **[Saved views](pages/saved-views.md)** — the Views tab: a screen an AI
  client stored in omni, opened with no designer chrome under the viewer's
  token, a refresh-only controller and a read-only list.
- **[Saved filters](pages/saved-filters.md)** — the bookmark picker on
  every bound table: private and shared named filters, who sees and
  changes them (omni decides), and the per-person default.
- **[Workflow](pages/workflow.md)** — the workflow surface: a ticket kind's
  state machine as a graph, its gates as a board, one merged timeline.
  Reads the dumb tables so the same code serves every plugin's kinds.
  See the mci side: `plugins/mci/workflow-guards`.
- **[Objectives](pages/objectives.md)** — one card per live Objective,
  missed targets first; clicking a card opens that objective's ticket.
- **[Training](pages/training.md)** — the run ticket as the subject: a run
  table over a vertical Stepper whose rail is the kind's workflow and whose
  steps are cards reading one record; where each number comes from, what the
  decision buttons write as the signed-in user for the server to check,
  and how absence reads.
- **[GPU queue](pages/gpu-queue.md)** — one tree of the machine's
  resources (each card, CPU, Cloud), what is resident, routed, running and
  queued on each, and which resources would take every queued job; drag to
  reorder or move a job to another card, edit the placement rules beside it.
- **[Configure data](pages/configure-data.md)** — the wizard that authors a
  row binding: [rows](pages/configure-data/rows.md),
  [value](pages/configure-data/value.md),
  [items](pages/configure-data/items.md),
  [options](pages/configure-data/options.md), and
  [table blocks](pages/configure-data/fence.md).
- **[Configure chart](pages/configure-chart.md)** — binding a chart to a
  time series.
- **[Configure board](pages/configure-board.md)** — binding a Kanban to rows
  grouped into lanes.
- **[Configure graph](pages/configure-graph.md)** — binding a Graph to node
  and edge queries, reusing the container's template flow.
- **[Configure diagram](pages/configure-uml.md)** — binding a UML Diagram to
  class and association queries with typed edges.
- **[Configure fields](pages/configure-fields.md)** — giving a Condition its
  field list from a table's columns and their types.
- **[Notifications](pages/notifications.md)** — the notification feed end
  to end: omni's Notifications table, the binding dialog's audience and
  field mapping, the feed widget, and who sees what (the server enforces
  it; the scope clause is presentation).
- **[Commands](pages/commands.md)** — the named-action surface: registry,
  ambient context, ticket verbs, macros, the Ctrl+K palette, and why
  skills are listed but never substituted.
- **[Printing](pages/printing.md)** — turning a designer page into
  paginated paper.
- **[Plugin cards and pages](pages/plugin-views.md)** — why a plugin's UI
  is real `.glimmer.go` files in `cards/` and `pages/` (legacy `panels` directories
  read as pages): parsed, never executed, editable as normal. Defines
  the garnish widget / card / page split.
- **[Chat loop](pages/chat-loop.md)** — the turn loop behind the Chat
  tab: the four seams, one turn step by step, approvals, the step
  limit, the model tier and narrowed tool lists, and the three chat
  profiles declared in `app/chatprofiles`.
- **[Voice commands](pages/voice-commands.md)** — the hold-to-speak
  hotkey: transcribe, the pointer-mark rule, the four answer kinds,
  the designer's surface seam, and the project's chat session.
- **[Access](pages/access.md)** — the group tree and the people of a
  group: who holds a role here, who is an indirect member, source and sync
  lock, and removing a hand-added membership.
- **[Access requests](pages/access-requests.md)** — one list and one
  approve/deny card for human and plugin access: requesting a role or
  grants, approving with a blast-radius line, denying with a reason,
  and folding exception roles back into regular ones.
- **[Plugins](pages/plugins.md)** — the operator roster's Access tab:
  declared manifest vs granted, needs-permissions, role templates, and
  enabling a plugin for a group.
- **[Project](pages/project.md)** — what a project folder is, how it is
  detected, and what opening one re-roots.
- **[Projects on the server](pages/server-projects.md)** — how a person opens, saves and
  publishes a project in the browser build, and what is different there.
- **[Project sync](pages/project-sync.md)** — the git-like client behind
  projects in the browser build: base versions, drafts, merges and
  conflicts, what is held back and why, and what the app must do for it.
- **[File access](pages/file-access.md)** — how `files.FS`, its sources, `os`,
  webdisk and project sync relate, and the rule for naming them.
- **[webdisk](pages/webdisk.md)** — the browser build's file system: which folders
  there are, what is kept in IndexedDB, mounting a person's repository, and what
  happens where the browser lacks something.
- **[Files](pages/files.md)** — the explorer and editor tabs over the omni
  Files store, with a comment margin beside prose editors.
- **[docpage](pages/docpage.md)** — the package behind the Files page, which
  other applications import: its hooks, and the rule that it reaches no
  designer package.
- **[wikipage](pages/wikipage.md)** — the wiki client on docpage, which other
  applications import: drafts, saves and merges, checks, links, images,
  signatures, addresses, and what a host supplies.
- **[servedpage](pages/servedpage.md)** — pages that a plugin or the server serves, shown in an
  application without the designer.
- **[servedhost](pages/servedhost.md)** — such a page as a screen of its own, with its calls,
  questions and messages.
- **[chatpanel](pages/chat-loop.md#a-chat-in-another-application)** — the chat with the
  assistant as a panel other applications import.
- **[New page](pages/new-page.md)** — the New Page dialog: starting-point
  cards, server-side clarify and feature nomination, and page creation.
- **[Shell (MainWidget)](pages/shell.md)** — the GUI entry point and its
  six navigation shells: one page list across two widget families, how
  the designer edits it, and the re-skin contract.
- **[glimmer-augment](tools/glimmer-augment.md)** — the tool that
  multiplies a curated `.glimmer.go` file into exact variant, theme and size
  pairs for the training lake: what an edit is and what is skipped.
- **[glimmer-compare](tools/glimmer-compare.md)** — compares a built
  `.glimmer.go` file with an approved draft: missing, type and parent
  findings by widget id, what it does not compare, and the exit codes.
- **[page-render](tools/page-render.md)** — renders a page to a PNG,
  headless and without cgo: flags, sample rows, and the reads and writes.
- **[perf](tools/perf.md)** — the `--perf` raster and
  memory diagnostic: what it prints, what a healthy window looks like, what
  each memory number means when it is large, and the two shell memory budget
  tests.
- **[project-e2e](tools/project-e2e.md)** — runs projects in the browser build, and
  their sync engine, against a real omni server: how to run it, and what to change when
  a button moves.
- **[wiki-e2e](tools/wiki-e2e.md)** — runs the wiki pages against a real omni
  server that omni's own test sets up: how to run it, what it goes through, and
  what to do with a fault it finds.
