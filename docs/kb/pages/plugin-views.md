# Plugin cards and pages are glimmer files

A plugin's UI is `<kind>.glimmer.go` files in its `cards/` and `pages/`
directories — the same Build + Data format this designer edits for pages.
Each file opens as a normal editable canvas tab.

## Plugin shape: 0–1 pages, 0+ cards, 0 widgets

A plugin ships **at most one page**, read and placed by the main widget;
**any number of cards** (row templates and per-kind faces mounted by
hosts); and **no widgets** — plugins compose catalog widgets only and
never paint their own. Existing multi-file plugins predate this rule;
classify every new file by it.

## Nomenclature (garnish-scoped)

Glimmer calls everything a widget. Garnish refines its own built things
along two orthogonal axes:

- Owner: glimmer (generic, no consumer concepts) vs garnish
  (domain-specific). Domain logic decides where code lives, never whether
  something is a widget or a card.
- Construction: a **widget** does its own painting (non-trivial `Draw` —
  sync-state + delegate to an embedded container does not count); a
  **card** is pure composition (no `Draw`, or delegate-only; every pixel
  comes from child widgets/cards); a **page** is a routed full view that
  composes widgets, cards, and layouts and owns its viewport, fetching,
  and commands. Dialogs are pages. Layouts are engines, not widgets.

So: `cards/` holds repeatable pure-composition units (row templates
stamped in trees, boards, graphs, radios — the card itself, never its
host layout); `pages/` holds the plugin's at-most-one full view (dialogs
included).

## Why Go is safe here

Compilable Go is configuration: the file is parsed with `go/ast`, never
compiled or executed. Development parses off disk (`goread.Parse` via the
folder loader over `ViewDirs` — one directory per plugin; the loader
reads the directory root plus its `cards/` and `pages/` subfolders);
runtime parses the bytes the plugin serves over
`"<name>.views.describe"`
(`goread.ParseSource` in `app/views.DocFromGoSource`). Layout comes from
`Build()`, fetchable datasets from `models.Dataset` vars, push-only scopes
and command wires from the file's `Bindings` const. Unknown widgets
degrade to notes, unknown commands are no-ops. Parses share one view
registry and are serialised (`docFromViewSource` in `pages`), because a
parse registers the source's root type.

## What this means in the designer

- Plugin folders are configured in `ViewDirs` (omni, mci, any
  roster plugin garnish is made aware of). Folder files win per plugin
  over surveyed ones, so a local edit always overrides the served bytes.
- `.glimmer.go` card/page files open as canvas tabs with the live catalog
  registry — the same widget paths as pages. A bare constructor the catalog
  does not know but the file's own package declares is an opaque node (see
  [conventions](../conventions.md)); any other unknown constructor fails
  loudly here (re-run the widget generator); at runtime it degrades.
- Saving writes back to the plugin's folder (`cards/` or `pages/`); the
  next listing picks it up with no refresh step, and the plugin serves
  the same bytes over RPC elsewhere.
- A face built from a design round is checked against its anatomy's
  variant and fields, not just its widget tree: `pagegen.ParseFields`
  turns each row's fields into props, and mci's `design_verify` /
  `design_fidelity` report a wrong variant or a missing field per row.
- A card or page that `design_build` writes keeps its anatomy ids: every
  row is constructed under its own row id, unprefixed, and a subtree the
  design names as a card (`card: <name>`) builds as `cards/<name>.glimmer.go`
  with the rows inside it still under their anatomy ids.

The server-side contract (envelope, validation) lives in omni at
`../omni/docs/kb/plugins/views.md` and `PLUGINS.md` — read those before touching
`app/tickets/fileload.go`, `app/views/gosource.go`, or
`pages/plugin_view_docs.go`.

## Command scope: sealed at the view's root

A view's wires run through the application's action registry
(`HostEnv.Commands`), but each mounted view gets its own sealed scope
(`app/views.Scope`): on mount the view's root widget is sealed, its own
commands are bound as handlers at that root with wire arguments read
positionally, and unmounting removes the seal, the handlers and the
fallback. Resolution that starts inside the view stops at its edge, so a
wire can never reach an application action — naming `file.save` or
`ticket.mark-done` from a view is a no-op, logged once per id. Handlers
run before the fallback; an id that resolves nowhere is a no-op, which is
what "unknown commands are no-ops" requires.

What each kind of view can reach:

- A plugin view (plugins page About tab, ticket descriptor views) binds
  its host commands (`refresh`, `selectTicket`) and installs the plugin
  proxy fallback (`views.Proxy`): dotted ids (`mci.decide`) forward to the
  plugin's reverse-RPC handler with their arguments in order, and the
  reply's message shows on the view's result line. Bare ids stay local.
- A saved view binds `refresh` only and installs no fallback: a dotted id
  is a no-op that makes no network call, so a view anyone in a group
  stored as text cannot invoke a handler as the viewer.
- The wiki dialogs keep exactly the commands they register today
  (`draft.publish` / `draft.discard` for drafts, none for history), sealed
  the same way.

The rule: a view never reaches an application action. The seal is what
makes sharing one command system safe — a glimmer file from a plugin or a
person can name anything without touching the application's verbs.
