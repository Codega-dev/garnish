# garnish / pages / shell (MainWidget)

The MainWidget root is the GUI entry point: it owns the main window
(`mainwindow.MainWindow` wraps it in `cmd/<name>/main.go`), initiates the
app constructs (action + catalog registries, fonts, ticket provider,
session restore, voice commands, project menu), and hosts the app's list of
pages inside one of six navigation shells. The page set is identical
across shells — swapping the shell re-skins the app without touching
page code.

A shell is a **garnish construct**, not glimmer's. App shells must not
leak into the framework (see `garnish/CLAUDE.md`, "no leaky abstractions
in reverse"): glimmer owns `TabView` / `StackedWidget` / `Drawer` /
`Button`; garnish owns what they mean as app navigation.

<!-- Repo-side source for the server page garnish/pages/shell.md.
     Edit HERE and push with kbupload (root docs/kb/pages, dest prefix
     "garnish/pages"); the server copy is replaced wholesale on upload. -->

## The six variants are different widgets, not catalog variants

`ShellKind` (`pages/shell.go`) enumerates the layouts; `MainWidgetVariants`
(`pages/shell_variants.go`) lifts them into picker data (summary + tunable
`Chrome` fields — the same role `InspectorFields` plays for glimmer
catalog variants). The runtime behind each kind is a distinct `AppShell`
implementation built by `NewAppShell`, in two families:

- **Tab-backed** (`rail`, `top-tabs`, and the tab strip inside
  `search-header`): a glimmer `TabView` (rail vs top strip differ only in
  constructor flags). Page titles/icons live on the rail
  (`tabLabels` / `tabIcons`), as does each tab's **Badge count**
  (`tabBadges`, rail-indexed; blank or 0 is no badge). The Tab header
  inspector edits Label, Icon and Badge count for a tab entry — spacers
  and actions have no badge row — and inside a record scope the Badge
  count binds to an integer column or `ƒ` per rail slot.
- **Stack-backed** (`drawer`, `sidebar`, `top-bar`): a `StackedWidget`
  holding the pages plus nav `Button`s in an `inputs.ButtonGroup` that
  paints the selected destination (drawer overlay / permanent sidebar /
  title-bar row). Page titles/icons live on the nav buttons'
  `text` / `IconName` props; navigation is `Clicked→Select(i)` wires.

`AppShell` addresses pages by **page index, never rail index**: TabView
rails can carry trailing spacer/action entries, and the drawer has no
rail at all. `MainPage`'s rail carries none — its chrome lives on the
top bar above it, and its rail ends with its last page tab. Match pages
by type (`ShellPageIndex`), not position, so a reorder stays correct.

## Designer: a shell behaves like the widget its variant instantiates

Pages are what the user owns; chrome is what the variant owns.

- The MainWidget root (and a stack host inside one) edits its page list
  through the header-gear popover driven by the host's own adapter:
  tab shells reuse the tab collection (add / rename / reorder / remove
  with rail arrays in lockstep); stack shells keep host children, nav
  buttons, and `Select` wires in lockstep and reindex every nav wire by
  nav order. A stack shell whose chrome was deleted degrades to
  index-named rows instead of going gearless.
- The inspector's layout picker re-skins the root chrome
  (`ReskinRootShell`): pages transplant with IDs preserved (so page wires
  and bindings survive), nav entries are re-titled *and re-iconed* from
  the old ones, stack nav buttons are resized with canonical `Select`
  wires synthesized, and wires touching the old chrome are dropped with
  it. Re-skinning resets chrome customizations by design.
- The canvas switches pages the way the live widget does (header click,
  nav-button `Select`); a closed temporary drawer force-reveals its live
  instance so nav buttons keep a selectable slot, while the doc prop
  stays closed so save/codegen keep the user's choice.

## The layout choice is a dropdown field, not a catalog variant

The inspector's layout picker is the dropdown: six options, the pick
recorded as `Props["Shell"]`, pre-selected from the record else detected
from the chrome. It drives a factory (`NewAppShell` + page transplant),
never a catalog `Variant` — variants configure an instance that already
exists (`FieldOverrides` through `Set`) and cannot construct chrome, so
registering six "variants" that build shells would misuse the mechanism.
If per-layout chrome tuning is ever wanted, that is what garnish-level
variants are for: pinning chrome fields (`RailWidth`, `Title`, …) on top
of the picked layout, not selecting the layout itself.

The picker lights up for any root that hosts pages (`MainWidget` and
garnish's own `MainPage`), not by type name alone. `MainPage` converges
onto the same `AppShell` interface its picker drives: all routing is by
page index with page-type matching, a Build that drops the rail degrades
gracefully instead of panicking, and `Build()` stays the canvas source
of truth (the main rail has no Assistant tab; the chat is the designer's
side-panel Chat tab).

## Wire and search shapes that have bitten before

- The canonical nav wire is single-statement —
  `btn.SubscribeClicked(func() { stack.Select(i) })` — for emit and
  synthesis. A drawer closure may trail a chrome dismiss
  (`drawer.Open = false`); the reader drops it and decodes the `Select`,
  anything else stays undecodable (no wire, no error). Before the
  dismiss peel, drawer nav wires never decoded — opening and saving the
  drawer template silently deleted its navigation.
- Stack title recovery trusts `Select` wire args first (survives renamed
  buttons) and falls back to nav-container order. The nav search skips
  the page-host subtree: a page-internal button row must never hijack
  the shell nav.
- `Props["Shell"]` records the picked layout for picker pre-selection;
  the chrome itself is the source of truth on reopen (detected through
  the shared layout table, so detection agrees with the picker).

## Standard chrome: what every main page provides

Re-skinning must never lose a capability, so every shell provides the
same standard set regardless of chrome shape — required core on the
`AppShell` interface, capabilities as optional interfaces discovered by
type assertion (the `TabView()` assertion pattern), everything degrading
gracefully when chrome is absent. The per-variant `Chrome` allow-list
enumerates which capabilities each layout exposes.

- **Page list** (destinations) — required core.
- **Project/app menu** (`AttachProjectMenu`: New Page, Open/New
  Project, …) — required core.
- **App title** — required where chrome has room (drawer, sidebar,
  top bar, search); the icon-only rail is the codified exception
  (title lives in the menu/tooltip there). The OS window title is the
  project display name verbatim — its `garnish.json` name, else the
  folder base — or plain `Garnish` with no project. Names are
  capitalized at the source (creation and legacy-adopt write them
  display-ready); display surfaces never title-case. `MainPage`
  computes from the open project root and refreshes on boot-restore
  and every project switch, while the launcher (`cmd/garnish`, owner
  of the ebiten driver) applies it — pages never import the driver.
  Scaffolded apps set their static project title in their own
  `main.go` at creation, so every role GUI tells itself apart from
  the first launch.
- **Global search and actions** — mandatory is the `Ctrl+K` command
  palette (root-level, every shell). A shell search *field* stays a
  search-shell capability filtering page content, not a requirement;
  garnish's `MainPage` puts one on its top bar that opens the palette
  seeded with the field's text rather than filtering content.
- **Settings** — a default-present *destination* (scaffold and garnish
  both ship one), user-removable and re-addable through the gear,
  linked from the project menu. Settings content varies per app, so it
  lives in pages, not chrome.
- **Notice strip + toasts** — the shell reserves presentation for
  global messages (build reports, save outcomes). All six scaffold
  templates carry a closed Warning-severity strip (`main-alert`, a
  `NotificationList` in the Stack layout — a lone banner, per [the
  NotificationList
  page](../../../../glimmer/docs/kb/widgets/display/notification-list/index.md);
  the sidebar nests it atop the side column since its root is
  horizontal), and garnish's `MainPage` wires its `Alert1` through the
  `Alerter` presenter. garnish's `MainPage` additionally carries the
  shell toasts (`main-toasts`): a `NotificationList` in the Toasts
  layout (variant "Toasts Light") as the main page's last child. Toasts
  take no layout space, so a message never moves the rest of the shell.
  Global messages *arrive* as toasts: `MainPage`'s last child is a
  `NotificationList` (`main-toasts`) in the Toasts layout on the `Toasts
  Light` variant, and `HostEnv.Notify` (`app/notify.Func`) is the sink
  every page and command posts through. Its kinds are `Info`,
  `Success`, `Warning`, `Error` and `Progress`: `Warning` and `Error`
  stay until dismissed, `Info` and `Success` auto-hide, and `Progress`
  looks like `Info` but stays until the work's outcome replaces it on
  the same `Topic`. Scaffold templates carry the
  strip only — a toast slot with no driver would be dead chrome, so
  template toasts wait for the first scaffolded app that needs one. Above
  the rail sits garnish's top bar (`top-bar`):
  the project menu button, the palette search field, the voice control
  and the signed-in account — hidden until sign-in, raised with the
  rail by the auth gate (pages/top_bar.go). The account is the
  signed-in viewer's own name and initials (`app/viewer`'s one
  `{ viewer { id } }` lookup, then that user's name from the `users`
  join — never the first human on the list), and a key with no viewer
  leaves the bar with no avatar rather than naming somebody else. Voice uses neither shell
  message surface: on `MainPage` the top bar's mic lights while a
  recording runs and each outcome arrives as a caption beside it on the
  bar (the controller publishes through the shell's UI bridge; see the
  voice-commands page).
### Shell messages: toasts, kinds and the Topic rule

A message is a `notify.Note` — a **Topic** naming what it is about, a
**Kind**, and its **Text** — posted through `HostEnv.Notify`
(`app/notify.Func`, whose methods are no-ops on a nil Func so a page
wired before the slot is bound degrades to silence). `MainPage.showNote`
puts it into `main-toasts` with `NotificationList.Put` under the Topic:
Dismissible is always true, and the Kind decides whether the message
stays.

| Kind | Stays? | What it is for |
| --- | --- | --- |
| `Info` | no — times out | nothing to do, a refusal, or a state the screen already shows ("Nothing to save.", "Nothing selected.", an opened project with no pages yet) |
| `Success` | no — times out | an operation that worked (saved, exported, created, renamed, deleted, build OK, schema applied, a task filed) |
| `Warning` | **yes — persistent** | a problem that needs attention but did not fail the operation (bound columns no longer in the server schema, editor tabs still showing the previous server, skipped invalid templates, schema edits that need a data token) |
| `Error` | **yes — persistent** | a failed operation (every "... failed", "Couldn't ...", "Invalid ..." message; a Save All in which any file failed) |

Persistent means the toast outlives `AutoHideDuration` and waits for the
person to dismiss it or for the next note on the same Topic; Info and
Success expire on their own like every other toast.

**The Topic rule.** A Topic names one subject as `operation:subject`
(`save:` plus the path, `open:` plus the file, `schema:` plus the
table); `pages/host_env.go` holds the operation halves. A later note
with the same Topic replaces the earlier one, and a note with empty
**Text** takes the Topic's message away (`Func.Clear`). So the success
and the failure of one operation on one subject share one Topic: a retry
that works replaces the failure it came after instead of stacking on it,
and where the success is dropped the shell holds nothing rather than a
stale failure.

Messages the screen already shows are **dropped**, not posted: the file
a tab opened, the project and page the rail selected, the undo and redo
that worked, the server the tabs talk to, a "<file> — unsaved changes"
note (the tab's own badge carries it), and the "Checking schema
changes ..." / "Applying..." lines that never paint because the request
runs on the UI goroutine. A failure the file browser's own alert
already carries is reported to the shell only when that alert is
missing, so one failure is never reported twice.

- **Unsaved-changes aggregate on close** — behavior, all shells.
  Shipped (scaffolded) apps still need the close-interception half:
  that hook belongs in glimmer's `MainWindow`, which today offers only
  frame duties (measure/layout/draw/update + `Root`), so it is
  deferred across the repo boundary, not waived.

App-level services arrive as fields, not globals: `HostEnv`
(actions, shell toasts, alert presenter, ticket selection, fonts) is
built once in `main`/`newMainPage` and threaded into pages at `Wire`
time, so the next service joins the struct instead of every `Wire`
signature. Services are stable per app — what changes with selection
is routing (active page), which goes through the shell, not through
per-selection injection. Page-level feedback keeps its existing shape
(each page's own banner and `setStatus`); the shell slots are for
global messages only.

Authentication and identity are deliberately excluded here — handled
separately outside this page.

## URLs and bookmarks

Every widget is addressable: a page's URL is `#/<page-root-id>`, a
widget's appends `/<id>`. A running app serves them through glimmer's
router (`glimmer/nav`): the app's `MainWidget` registers its shell as the
router's page host (`nav.SetDefault(nav.New(shell))`) and restores the URL
after the first layout (`nav.Default().Restore()`), so a bookmark lands
on the page — and the widget — it names. Every garnish `AppShell`
satisfies `nav.PageHost` as is (page index, never rail index), so the
router drives any shell with no adapter.

The wasm build serves the same URLs through browser history: glimmer's
history installs itself, and `cmd/garnish` strips a leftover SSO token to
the bare pathname (`replaceState`) before `Restore()` reads the hash — a
token in the hash would misroute the first page. A URL carrying
`#token=…` carries no route and restores to the first page; a route never
carries a token.

## Dev-only surfaces follow mci's presence

mci is a development tool and does not run in production, so the four
shell tabs that work only against mci — Objectives, Models (the Training
page), GPU and Review — hide while mci is not attached and appear when it
is, without a restart. Voice follows the same rule, one layer deeper:
the controller — and with it the in-app F8 hold key — is built only
while mci is present and the platform can capture a microphone,
because every command is spoken to the designer through mci's question
engine. The system-wide hotkey registers on top of that only where the
platform has one. The bar's mic is the voice affordance, and it hides
and shows with the controller through its own visibility. A deployment
without mci shows neither the tabs nor any voice affordance — no error
banners, no empty tabs (the no-dead-controls rule).

- The shell owns one presence watcher (`pages/shell_presence.go`): it
  probes `mcipresence.Available` at start and every 30 seconds, off the
  UI goroutine, and delivers changes to the UI goroutine through the
  shell's post queue. Not signed in counts as absent. A sign-in flip
  re-probes at once instead of waiting out the ticker.
- `Build()` still declares all four tabs (the glimmer rule: what is
  conditional is hidden, never left out of `Build()`). Hiding is the rail
  header button's own visibility, which the ButtonGroup layout and paint
  already skip; if the selected tab becomes hidden the selection moves to
  the first visible tab.
- While mci is absent none of the four pages starts a request to an mci
  handler: a hidden tab does not load. Each page gates its load paths on
  the watcher (Training defers its boot loads to the first Update,
  Review defers its tab wiring, the GPU queue guards its appear-load and
  poll tick), and reloads once when mci attaches.

## Sourced page lists (planned)

A shell page list takes three sources through one row shape
(`app/models.PageRow`: stable contribution id, title with ID fallback,
icon, served view with placeholder fallback, owning plugin, roles with
empty-means-all): hardcoded literals (today's `Build` statements),
plugin describe answers (`pages` in `views.describe`, single key, no
fallback), and omni queries/functions. Sources reconcile by ID —
present rows refresh, missing rows mount at end of destinations
(sorted by title among themselves), absent rows placeholder in place;
user renames, order, and disabled placeholders always win. Per-role
GUIs stay separate hardcoded docs (visualizable, zero machinery);
role filtering inside one GUI is a Filter step on the row's roles
against the ambient actor. Validation is per-entry reasons
(`ValidatePageRow`), never whole-answer rejection.
