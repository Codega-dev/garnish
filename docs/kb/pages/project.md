# garnish / pages / project

A project is a folder on disk. There is no single project file — one
`.glimmer.go` file is one page, and the folder that holds them (plus
their sidecars) is the project. Opening a project means rooting the
designer's explorers, canvas tabs, and catalog at that folder, so
a `codega` project folder shows codega pages and never garnish pages.

In the browser build the folder is a copy of one in the server's repository:
[projects on the server](server-projects.md) says what is different there.

A project is a **garnish construct**, not glimmer's. Glimmer parses
single files (`goread`) and owns the widget catalog; it must not know
which folder the designer treats as current. See `CLAUDE.md`
("no leaky abstractions in reverse").

<!-- Repo-side source for the server page garnish/pages/project.md.
     Edit HERE and push with kbupload. -->

## One page = one file pair

* `foo.glimmer.go` — `func (Foo) Build()` widget tree. Parsed on open
  (`pages/doc_io.go: openDoc` via `goread`), written on save via
  `gowrite`. Signal wires live inside `Build()` as subscriptions.
* `foo.go` — sibling: `var FooDataset`, `var FooRecord`, click funcs.
  Scanned for the inspector's pickers, never parsed as a page.

`models.Document` (`app/models/project.go`) is in-memory only and is
never saved as one blob.

## Project layout (v1)

Required at the root:

* `garnish.json` — `{version: 1, name, entry}` marker. `entry` is the
  page opened on project open (e.g. `pages/main_page.glimmer.go`).
* `pages/` with at least one `*.glimmer.go`. A page is a routed full
  view (dialogs included) composing widgets, cards, and layouts.
* `go.mod` — module path for `goread`/`gowrite` imports.

Nomenclature is garnish-scoped (glimmer calls everything a widget):
a **widget** does its own painting (non-trivial `Draw`), a **card** is
pure composition (no `Draw` beyond delegate; the repeatable unit stamped
in trees, boards, graphs, and radios), a **page** is the full view.
Owner is orthogonal — generic code belongs in glimmer, domain code stays
in garnish — and never decides widget vs card.

Optional sidecars in the same root:

* `widgets/` — project-local domain widgets (non-trivial `Draw`;
  flattened into the `Custom` palette section with `pages/`).
* `cards/` — project-local pure-composition cards (repeatable units and
  row templates; flattened into the `Custom` palette section with
  `pages/` and `widgets/`).
* `models/*.go` — per-table `<name>.go` files; win over `doc.Tables` on open.
* `variants_gen.go` (`app/models/variantio: FileName`) — project-wide
  variants, registered under owner `project:<dir>` and unregistered
  on switch (`pages/doc_variants.go: loadProjectVariants`). Where each
  variant is written is below.
* `configs/server.json | theme.json` — wizard outputs.
  `server.json` doubles as the project's omni binding (see below).
* `docs/`, `app/`, `cmd/<name>/` — scaffold outputs, not read by open.

Legacy folders without `garnish.json` but with `pages/` plus a
`.glimmer.go` open as before; the designer offers to migrate by
writing the marker, never by moving files.

## Where user-authored variants are written

A variant is written only into the generated file of the package that owns
its base widget — the package that declares the base's constructor
(`app/models/variantio: OwnerPackage`, resolved through glimmer's catalog,
with virtual child kinds resolving through their owning parent). A save of
glimmer's `inputs` package therefore never receives another package's
variants (2026-11-13: a save of glimmer's chat composer page wrote garnish
`cards` FontCard variants into the inputs variants file, breaking every build
until the file was moved out of the tree).

Two rules keep every emitted file compiling and loading in its package:

* **No self-import.** An enum constant from the target package itself
  emits bare (`TimelineCompact`, not `inputs.TimelineCompact`) and its
  import is left out — a package may not import itself (the same rule
  `gowrite` applies to constructors). A qualifier naming the file's own
  package is stripped at the single place qualifiers are decided.
* **Right home.** `FilterForPackage` drops variants whose base belongs
  elsewhere before emit. A widget package — one that declares the
  constructor of some widget registered in the running binary's catalog
  (glimmer's `inputs`, `charts`, …; in the designer also garnish's
  `cards` and `pages`) — gets a file holding only its own bases' variants,
  so its init never registers a base the package does not have. Any other
  package keeps the project-wide overlay model and may hold variants of any
  base, because the project binary imports every owner and the global
  catalog resolves them all.

**invariant:** a package is told by its import path, never by its name
(`variantio.Package`): a project's own `pages` folder is not garnish's. A
folder with no `go.mod` above it is a project's. A widget outside glimmer
therefore says its `ImportPath` when it registers.

### What a save changes

A folder's file holds this project's variants and those that the person made
in this session, or changed of the app's (`pages/doc_variants.go:
variantsToSave`). The app's own and plugins' are never claimed. Files of older
versions have copies of the app's own (`FontCard`, `ChatTabsPanel`,
`TicketChatPanel`, `Timeline/CompactDots`); those stay until somebody deletes them, and
the app's own definition counts while they are open.

**invariant:** a save writes only the difference between what the app loaded
and what there is now (`variantio.Update`). Without one the file stays byte for
byte. What could not be loaded, or is no variant that this version
understands, stays as it is; the file goes only when nothing is left in it.
A change that would lose something is refused: of a variant with a
setting that this version does not know, in a file that does not parse, or
under a name that a variant which was not loaded has.

The catalog has the variants of one folder at a time. Those of the other
folders wait in `variantFolders`, so a save of a tab from there still has them.

In the browser build unsaved variants count by themselves, folder by folder
(`variantsTouched`): a folder whose variants differ from its file is unsaved even
when no tab of it is, so closing asks and *Save All* writes them. On the desktop the tab
in which a variant was edited is marked, as before.

Before writing, the save (`writeProjectVariants` through
`variantio.WriteFile`) checks the file type-checks in its target package
(`variantio.Check`: parse, package-clause match, self-import refusal,
`go/types` over the file with bare names resolved against the target
package's own scope, loaded fresh for each check). When it would not
compile the save refuses: nothing is written, any prior file stays, and
the designer's error toast reads "Save failed: page saved, but its
variants file was not written: <file>: <reason>". A project with no
`go.mod` above it has no package to check against, so its file is
written filtered but unchecked, as is every file in the browser build,
which has no `go` command.

## Detection

`isProjectDir(dir) = exists(dir/garnish.json)`. The New Project wizard
(`pages/main_widget.go: CreateNewProjectWithOptions`) writes the marker
alongside the scaffold; opening a legacy folder writes one for the
resolved entry (auto-migrate, status-reported, never clobbering) — plus
the legacy `pages/` fallback above.

## Open semantics

Validating the marker, then: Save-all-&-switch / Discard-&-switch /
Cancel when canvas tabs are dirty (same shape as the tab-close guard),
close every canvas tab, set `projectDir`, re-root the Designer explorer
(opening the launch checkout restores its full workspace — project plus
shared plugin cards and pages plus the dev glimmer checkout; any other
project shows exactly itself), open `entry`, persist per-project place
(`session.SaveProject`) so restart restores each project separately.
Dirty file editors gate the switch first (Save-all / Discard / Cancel at
the MainPage level, since editors belong to the sibling Files page);
their saves land on the old server before the binding moves.

Relaunch restores the project too: `session.json` carries the project
root alongside destination and document, so the next boot re-opens the
same project (explorer, server binding, entry + active document) rather
than the launch directory.

## Server binding

One omni server per project — no `project` field on tickets,
requirements, or plugin data. The binding is the open project's
`server.json` in its `configs` folder (`{"serverURL": …}`); the app-global setting is
the fallback for projects without one (`gql.CurrentServerURL`). The
bearer always comes from app settings: one SSO identity across servers.

On switch the host retargets the boot-wired backends (wiki page, file
explorer store) and closes or warns on stale editor tabs; everything
constructed per call (workflow, ticket verbs, feeds) follows
the binding with no rewire, and the voice command controller resolves
its clients per command for the same reason. Each developer runs omni
locally per project in dev; the team shares one public omni server per
project that the project's `server.json` points at.

A Bootstrap project's dev server is provisioned, not hand-built:
creating the project runs `omni project-server init <dir>`, which
creates the `omni_<slug>` database, claims a free port from 8080,
merges `PORT` and a password-free `DATABASE_URL` into the project's
gitignored `configs/omni.local.ini` (configuration) and `PGPASSWORD`
plus the file-storage secrets (`B2_KEY_ID`/`B2_APP_KEY`, from the shell
or the checkout `.env` — the server is fatal without them) into its
`.env` (secrets) — adding only, explicit values win — writes
the project's `server.json` when unbound, and
registers the directory in `~/.config/omni/projects` so `omni dev --all`
discovers it — one directory per line, or `name | directory` to label
the stack in the logs (`garnish | C:\…` reads `[garnish/server]`
instead of the directory basename). Discovery merges the Windows and
WSL home files, and paths translate across the boundary, so the
registering shell doesn't have to match the running one. Re-running
repairs instead of duplicating, and moves a pre-split project's `.env`
`PORT`/`DATABASE_URL` into the ini. Each child server runs in its
project directory and reads that project's `configs/omni.local.ini`
over the omni checkout's ini layers; what the launcher decides rides
the child's command line as `--dev-*` flags, never its environment: its
display name (`--dev-project`, project-qualified plugin logs), its port
(`--dev-port`, pinned in the project ini or assigned from 8080), an
absolute schema dir (`--dev-schema-dir`, one shared schema, many working
directories), the checkout (`--dev-repo-dir`) and supervision. A shell
export can never hijack a project onto the wrong database; the startup
line says which database each server uses, and warns when a project
names none. An orphan pipe per launcher
run makes every server child exit if the launcher dies, so killed
shells can't strand servers holding ports. `dev --all --tmux` (needs
tmux installed) trades the interleaved stream for one tmux window per
project — server pane plus shell pane, named for the stack —
persisting past the terminal by design (`tmux kill-session` stops
all); re-running only adds windows for new projects. Provisioning is
best-effort after the scaffold: if Postgres is down the project still
stands and the new-project success toast carries the one-liner to run
later. The scaffold's `.gitignore` keeps the project `.env`
uncommitted.
