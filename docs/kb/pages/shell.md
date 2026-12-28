# garnish / pages / shell (MainPage and MainWidget)

The shell is the application frame around the designer's pages. `MainPage`
(`pages/main_page.go`, laid out by `pages/main_page.glimmer.go`) is garnish's
root widget: `NewMainPage` builds it, installs the shell in `Build()`, and wires
the action registry, catalog registry, host services and sub-pages. `cmd/garnish`
wraps it in `mainwindow.MainWindow` and runs it.

A scaffolded project gets the same shape from `pages/main_widget.go`:
`NewMainWidget` builds `MainWidget`, whose `Build()` is the designer-authored
`main_widget.glimmer.go`. Creating a project writes that file with
`inputs.NewAppShell("main-shell")`, a picked `ShellNav` variant, and a page set
of Home, Settings and any selected plugin pages.

<!-- Repo-side source for the server page garnish/pages/shell.md.
     Edit HERE and push with kbupload. -->

## The shell widget

The shell is glimmer's `inputs.AppShell` — `inputs.NewAppShell(id)` returns one,
and its full widget contract (the three areas, page indexing, badges, the
`nav.PageHost` interface and sizing) is in glimmer's
[AppShell page](../../../../glimmer/docs/kb/widgets/containers/app-shell/index.md).
Garnish does not wrap or replace it.

`ShellNav` selects the chrome: `Rail` (the default), `Top Tabs`, `Drawer`,
`Sidebar`, `Search Header` and `Top Bar`. It is registered as a catalog enum
and lifted to the six built-in `AppShell` variants, so the inspector edits
`Nav` as a variant choice. Changing `Nav` or applying another variant keeps the
same page widget instances, active index and area children; it publishes no
page change.

The shell's three areas — `Brand()`, `Header()` and `Actions()` — are empty
containers the host fills. Pages are addressed by page index, never by chrome
entry index: `AddPage` appends and returns the index, `PageCount`/`PageAt` read
the set, `Active`/`Select` move the shown page, and `SubscribePageChanged`
signals a real change. Every page widget stays reachable through
`core.FindByID` even while its page is inactive.

## What MainPage puts in the shell

`MainPage.Build()` declares the whole tree (`pages/main_page.glimmer.go`):

- **Alert strip** — `Alert1`, a `NotificationList` in the Stack layout, bound
  as the shell's alert presenter and reserved for launch/build reports.
- **Auth gate** — an `auth-gate` container holding the `AuthPage`; while no
  per-user key is stored it owns the window and hides the shell. Signing in
  flips the gate and shell; `Update` polls the stored key so a sign-in or
  sign-out elsewhere takes effect without a restart. See [Auth](auth.md). In the browser
  build the page is loaded anew instead, behind `page-end`
  ([one page load, one sign-in](server-projects.md#one-page-load-one-sign-in)).
- **Main shell** — `main-shell`, an `AppShell` in the `Rail` chrome:
  - Brand: the project-menu button (`topbar-project`), which opens New Page,
    Open Project and New Project.
  - Header: the palette search field and its search icon, plus the voice mic,
    caption label and undo button (hidden until the voice surface is live).
  - Actions: the signed-in account avatar button, hidden until sign-in.
- **Page set** — Designer, Designs, UML, Editor (the Files page), Settings,
  Theme, Wiki, Tickets, Board, the plugins container, Objectives, Models (the
  Training page), GPU, Review (the Models page), Workflow, Templates and Data.
  The Tickets, Board and plugins pages sit inside plain containers so their
  rail entries can carry the surrounding layout; the shell still addresses them
  as single pages.
- **Toasts** — `main-toasts`, a `NotificationList` in the Toasts layout on the
  `Toasts Light` variant, as the page's last child. It takes no layout space,
  so a message never moves the shell.

`newMainPage` finds each page by its stable id, hands pages their services
through `HostEnv`, registers the shell with glimmer's `nav` router (so
`#/<page>/<widget>` URLs restore and bookmark a destination), and wires
session restore. A layout edit that drops `main-shell` logs a message and
disables shell routing instead of panicking.

## What the user can do

- Move between pages through the shell's chrome; the selected destination and
  the open designer document are saved to the session and restored at the next
  launch, per project.
- Open the project menu from the Brand button: New Page, Open Project, New
  Project.
- Open the global command palette from the search field or with `Ctrl+K`.
- Hold `F8` (or the platform hotkey where one exists) to speak a command to
  the designer through mci; the bar's mic opens the voice history popover, its
  caption shows what was heard, and Undo reverts a voice edit.
- Sign in through the auth gate or choose "Use offline"; the top bar's voice
  and account controls appear with a signed-in session.

## Page routing and shortcuts

`MainPage` installs one `nav` router over the shell. Routes owned by the shell:

- `#/tickets/<ticket id>` and `#/tickets/<ticket id>/comments/<comment id>`
  raise the page holding Tickets and open the ticket (and selected comment).
  The Tickets, Board and chat drawers share this path through `openInTickets`.
  Any other shape under `#/tickets` opens nothing.
- `#/wiki/<slug>` (with an optional `#heading`) raises the Wiki page and opens
  that page. See [Wiki](wiki.md).

Root shortcuts bound in `installShortcuts` are `F5` preview, `Ctrl+S` save,
`Ctrl+Shift+S` save all (both with Cmd on a Mac), `Ctrl+Z` undo, `Ctrl+Shift+Z` / `Ctrl+Y` redo and
`Ctrl+K` open the palette. The Theme page resolves undo/redo inside itself to
theme history; the designer and the files editor resolve their own scope.

## Standard chrome

Re-skinning must never lose a capability, so every shell provides the same
standard set regardless of chrome shape — required core on the `AppShell`
interface, optional capabilities discovered by type assertion (the
`TabView()` pattern), everything degrading gracefully when chrome is absent.
The per-variant `Chrome` allow-list enumerates which capabilities each
layout exposes.

- **Page list** (destinations) — required core; `AddPage` appends and returns
  the page index, and the shell addresses pages by index, never by chrome
  entry index.
- **Project/app menu** — on the shell's Brand button (`topbar-project`):
  New Page, Open Project and New Project, resolved through the action
  registry.
- **App title** — required where chrome has room (drawer, sidebar, top bar,
  search); the icon-only rail is the codified exception (the title lives in
  the menu/tooltip there). The OS window title is the project display name
  verbatim — its `garnish.json` name, else the folder base — or plain
  `Garnish` with no project. Names are capitalized at the source (creation
  and legacy-adopt write them display-ready); display surfaces never
  title-case. `MainPage` computes from the open project root and refreshes
  on boot-restore and every project switch, while the launcher (`cmd/garnish`,
  owner of the ebiten driver) applies it — pages never import the driver.
  Scaffolded apps set their static project title in their own `main.go` at
  creation.
- **Global search and actions** — mandatory is the `Ctrl+K` command palette
  (root-level, every shell). A shell search *field* stays a search-shell
  capability filtering page content, not a requirement; garnish's
  `MainPage` puts one in the shell Header that opens the palette seeded with
  the field's text rather than filtering content.
- **Settings** — a default-present destination (scaffold and garnish both
  ship one); Settings content varies per app, so it lives in pages, not
  chrome. `MainPage` reaches it from the account menu on the avatar.
- **Notice strip + toasts** — the shell reserves presentation for global
  messages (build reports, save outcomes). All six scaffold templates carry
  a closed Warning-severity strip (`main-alert`, a `NotificationList` in the
  Stack layout — a lone banner, per [the NotificationList
  page](../../../../glimmer/docs/kb/widgets/display/notification-list/index.md)),
  and garnish's `MainPage` wires its `Alert1` through the `Alerter`
  presenter. `MainPage` additionally carries the shell toasts
  (`main-toasts`): a `NotificationList` in the Toasts layout (variant "Toasts
  Light") as the main page's last child. Toasts take no layout space, so a
  message never moves the rest of the shell. Global messages *arrive* as
  toasts: `HostEnv.Notify` (`app/notify.Func`) is the sink every page and
  command posts through. Its kinds are `Info`, `Success`, `Warning`, `Error`
  and `Progress`: `Warning`, `Error` and `Progress` stay until dismissed,
  `Info` and `Success` auto-hide, and `Progress` looks like `Info` but stays
  until the work's outcome replaces it on the same `Topic`. Scaffold
  templates carry the strip only — a toast slot with no driver would be dead
  chrome, so template toasts wait for the first scaffolded app that needs
  one. The Header's voice and account controls stay hidden until sign-in and
  are raised with the shell by the auth gate (`pages/top_bar.go`). The
  account is the signed-in viewer's own name and initials (`app/viewer`'s one
  `{ viewer { id } }` lookup, then that user's name from the `users` join —
  never the first human on the list), and a key with no viewer leaves the bar
  with no avatar rather than naming somebody else. Voice uses neither shell
  message surface: the Header mic lights while a recording runs and each
  outcome arrives as a caption beside it on the bar (the controller publishes
  through the shell's UI bridge; see the
  [voice commands](voice-commands.md) page).
- **Unsaved-changes aggregate on close** — behavior, all shells:
  `MainPage` aggregates dirty canvas tabs and file editors
  (`HasUnsavedChanges`, `UnsavedSummary`) and `cmd/garnish` intercepts the
  window close to prompt Save / Discard / Cancel. Shipped (scaffolded) apps
  still need the close-interception half: that hook belongs in glimmer's
  `MainWindow`, which today offers only frame duties
  (measure/layout/draw/update + `Root`), so it is deferred across the repo
  boundary, not waived.

App-level services arrive as fields, not globals: `HostEnv` (actions, shell
toasts, alert presenter, ticket selection, fonts) is built once in
`main`/`newMainPage` and threaded into pages at `Wire` time, so the next
service joins the struct instead of every `Wire` signature. Services are
stable per app — what changes with selection is routing (active page),
which goes through the shell, not through per-selection injection.
Page-level feedback keeps its existing shape (each page's own banner and
`setStatus`); the shell slots are for global messages only.

## URLs and bookmarks

Every garnish `AppShell` satisfies `nav.PageHost` as is (page index, never
rail entry index), so glimmer's router drives any shell with no adapter.
`MainPage` installs one router over the shell (`nav.New` / `nav.SetDefault`)
without calling `Restore`: session restore puts the person back where they
were. The shell-owned app routes are described under
[Page routing and shortcuts](#page-routing-and-shortcuts).

On wasm, `cmd/garnish` strips a leftover SSO token (`#token=…` in the hash,
or `?token=…` in the query) with `replaceState` to the bare pathname before
the router reads the hash — a token in the hash would misroute the first
page, and a route never carries a token.

## Shell messages

The shell has two message surfaces:

- **Alert strip** — `Alert1` for a launch/build report, bound through the
  host's `Alert` presenter; silent when there is nothing to report.
- **Toasts** — `main-toasts`, the sink every page posts to through
  `HostEnv.Notify` (`notify.Func`). A note carries a `Topic`, a severity
  `Kind` and `Text`: `Info` and `Success` time out on their own, while
  `Warning`, `Error` and `Progress` stay until dismissed or replaced on the
  same topic. A later note on one topic replaces the earlier note, so a retry
  that succeeds clears the failure before it, and an empty `Text` removes the
  topic's note.

### Toasts: kinds and the Topic rule

A message is a `notify.Note` — a **Topic** naming what it is about, a
**Kind**, and its **Text** — posted through `HostEnv.Notify`
(`app/notify.Func`, whose methods are no-ops on a nil Func so a page wired
before the slot is bound degrades to silence). `MainPage.showNote` puts it
into `main-toasts` with `NotificationList.Put` under the Topic:
Dismissible is always true, and the Kind decides whether the message stays.

| Kind | Stays? | What it is for |
| --- | --- | --- |
| `Info` | no — times out | nothing to do, a refusal, or a state the screen already shows ("Nothing to save.", "Nothing selected.", an opened project with no pages yet) |
| `Success` | no — times out | an operation that worked (saved, exported, created, renamed, deleted, build OK, schema applied, a task filed) |
| `Warning` | **yes — persistent** | a problem that needs attention but did not fail the operation (bound columns no longer in the server schema, editor tabs still showing the previous server, skipped invalid templates, schema edits that need a data token) |
| `Error` | **yes — persistent** | a failed operation (every "... failed", "Couldn't ...", "Invalid ..." message; a Save All in which any file failed) |
| `Progress` | **yes — persistent** | work in flight; shows as `Info` and stays until its outcome replaces it on the same Topic |

Persistent means the toast outlives `AutoHideDuration` and waits for the
person to dismiss it or for the next note on the same Topic; Info and
Success expire on their own like every other toast.

**Server notifications.** Signed-in people also see their omni Notifications
as toasts in `main-toasts`, under keys `server:<notification id>`, so they
never collide with garnish's own Topics. They carry the row's title, body and
severity, plus an action button when the row has an `actionLabel` or
`actionUrl` (an `actionUrl` with no label uses `Open`). `warning` and
`error` stay until closed; `info` and `success` time out like garnish's own
and are marked read once shown, so they do not reappear at the next sign-in.
Closing a toast dismisses the row on the server (a failed dismiss shows
garnish's ordinary error toast saying the notice could not be dismissed);
its action button routes to `actionUrl` through the shell's router and then
dismisses the row. A row dismissed elsewhere (another window, or the server)
removes its toast. Closing one of garnish's own toasts writes nothing to the
server. If notifications cannot be read (older server, no permission, no
connection) the shell shows nothing for them and logs one line per failure
streak.

**The Topic rule.** A Topic names one subject as `operation:subject`
(`save:` plus the path, `open:` plus the file, `schema:` plus the table);
`pages/host_env.go` holds the operation halves. A later note with the same
Topic replaces the earlier one, and a note with empty **Text** takes the
Topic's message away (`Func.Clear`). So the success and the failure of one
operation on one subject share one Topic: a retry that works replaces the
failure it came after instead of stacking on it, and where the success is
dropped the shell holds nothing rather than a stale failure.

Messages the screen already shows are dropped rather than posted, and a
failure a page's own alert already carries is reported to the shell only
when that alert is missing, so one failure is never reported twice.

### Server notifications

omni writes `Notifications` rows for a person (a ticket comment that
mentions them, a backup warning, and so on). While signed in, garnish loads
the caller's still-open rows and shows each as a toast in `main-toasts`
under the key `server:<notification id>`, so they never collide with
garnish's own topics. `info` and `success` time out like garnish's own
toasts and are marked read once shown; `warning` and `error` stay until
closed. Closing a toast dismisses the row on the server; a row dismissed
elsewhere (another window, or the server itself) removes its toast. A failed
dismiss shows garnish's ordinary error toast. If the rows cannot be read
(an older server, no permission, no connection) the shell shows nothing for
them and logs one line per failure streak; the rest of the shell is
unaffected. Signing out stops the feed and removes its toasts; signing in as
someone else shows only that person's notices.

## Presence of mci and the dev-only surfaces

Objectives, Models (the Training page), GPU and Review (the Models page) read
mci-backed data, and the voice controller answers through mci. While mci is
absent those four destinations and the voice controls are hidden rather than
left as empty pages; they appear when mci attaches without a restart, and a
hidden destination being selected moves the selection to the first visible
page.

mci is a development tool and does not run in production, so the four shell
tabs that work only against mci hide while it is not attached. Voice follows
the same rule, one layer deeper: the controller — and with it the in-app `F8`
hold key — is built only while mci is present and the platform can capture a
microphone, because every command is spoken to the designer through mci's
question engine. The system-wide hotkey registers on top of that only where
the platform has one. The Header's mic is the voice affordance, and it hides
and shows with the controller through its own visibility. A deployment
without mci shows neither the tabs nor any voice affordance — no error
banners, no empty tabs (the no-dead-controls rule).

`Build()` still declares all four tabs (the glimmer rule: what is
conditional is hidden, never left out of `Build()`). Hiding is the
destination button's own visibility, which the ButtonGroup layout and paint
already skip; if the selected tab becomes hidden the selection moves to the
first visible tab.

`pages/shell_presence.go` probes `mcipresence.Available` at start and every 30
seconds off the UI thread, delivers changes back through `MainPage`'s post
queue, and re-probes immediately when the signed-in state flips (not signed in
counts as absent). Each guarded page gates its load paths on the watcher and
reloads once when mci appears.

## Data it reads and writes

- `appsettings.Settings` for the server URL and data token (auth gate and
  pages that connect).
- `app/session` for the per-project active page, document and chat tab;
  written on page and document changes and restored at boot.
- The open project's canvas documents, through the Designer page.
- `notify.Note` values through the shell toasts.
- mci presence through the presence watcher, and the glimmer `nav` router for
  app URLs.

## States

- Loading: the shell builds synchronously; fonts finish loading asynchronously
  through `SetFonts`, the presence probe and the auth-key poll run in the
  background, and session restore runs once at boot. Until a session or project
  restores, the window title is plain `Garnish`.
- Empty: with no project the title is `Garnish` and the Designer shows its
  empty canvas; with mci absent the four dev destinations and voice controls
  are hidden. A layout that drops `main-shell` logs and routes nothing rather
  than failing.
- Error: a failed session project restore posts an error toast; a failed
  build report appears in the alert strip; a missing auth key keeps the auth
  gate in front of the shell. Pages show their own load and write errors.
