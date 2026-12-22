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
     Edit HERE and push with kbupload (root docs/kb/pages, dest prefix
     "garnish/pages"); the server copy is replaced wholesale on upload. -->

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
  sign-out elsewhere takes effect without a restart. See [Auth](auth.md).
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
`Ctrl+Shift+S` save all, `Ctrl+Z` undo, `Ctrl+Shift+Z` / `Ctrl+Y` redo and
`Ctrl+K` open the palette. The Theme page resolves undo/redo inside itself to
theme history; the designer and the files editor resolve their own scope.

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

## Presence of mci and the dev-only surfaces

Objectives, Models (the Training page), GPU and Review (the Models page) read
mci-backed data, and the voice controller answers through mci. While mci is
absent those four destinations and the voice controls are hidden rather than
left as empty pages; they appear when mci attaches without a restart, and a
hidden destination being selected moves the selection to the first visible
page.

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
- `notify.Note` values through the shell toasts; the optional build report
  decoded from `app/supervise` at launch.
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
