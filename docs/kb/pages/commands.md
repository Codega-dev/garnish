# garnish / pages / commands

Garnish's verbs run on glimmer's action mechanism: one `action.Registry`
created in `main_page.go` and reached through `HostEnv`, with `dispatch`
firing bound chords and `command.Cmd("id")` in saved layouts dispatching
through the registry from the focused widget. Glimmer owns the mechanism
(declare, scope, resolve, bind) and never a verb; every id, label and
handler is garnish's. A verb is still nullary — operands resolve from
ambient ticket selection and actor at fire time — so one verb serves menus,
shortcuts, palette picks, layouts and agent turns without argument
plumbing.

<!-- Repo-side source for the server page garnish/pages/commands.md.
     Edit HERE and push with kbupload. -->

## Declare, scope, enabled, bind

Verbs are declared once (`Declare` with id + label; a second declaration
of the same id is an error) and bound at a scope (`Handle` at a page root
or application-wide). Resolution walks from the focused widget up its
parents, so the nearest enabled handler wins without registration
ordering: Files binds `file.save`/`edit.undo`/`edit.redo` at the Files
page while the designer binds its canvas handlers at the designer page,
and focus decides which runs. `project.open` has one owner (project
switch), not two registrations.

Gating is `Enabled` closures reading the same ticket selection and actor
the old `Context` provided: ticket verbs disable with no selection,
actor verbs with no user. Dynamic entries (per-state transitions,
per-macro applies) refresh through the `remove` funcs `Handle` returns;
dropping the handler hides the id from `Available` without undeclaring it.

Shortcuts are registry bindings (`Bind` chords to ids: F5, Ctrl+S,
Ctrl+Shift+S (Cmd for these two on a Mac), Ctrl+Z, Ctrl+Shift+Z, Ctrl+Y, Ctrl+K); no hard-coded key
switch remains. The Theme page scopes `edit.undo`/`edit.redo` over its own
history, so Ctrl+Z/Y there undoes theme edits and elsewhere the canvas.

## Ticket verbs (`app/ticketcmd`)

Assign, unassign, prioritize, mark-done, reopen, open, my-work queue,
plus per-state verbs synced from `WorkflowTransitions`
(`SyncTransitions`) so the palette only offers fireable moves. Execution
goes through `Executor` (field updates, transitions, comments); unbound
hooks degrade to status notes, never panics. A denied transition surfaces
verbatim — the server (guards, approvals) decides legality, the verb only
asks — and lands in `TicketLog` with the actor, which is the audit trail.

## Macros (`app/macros`)

Versioned canned responses applied as actions: applying posts the pinned
version's body as a comment on the selection. Bodies are never edited in
place (Save mints a version; re-sync moves picks onto it), deleted macros
drop via their remove funcs, and the store serializes through
Snapshot/Restore for persistence.

## Palette (`pages/command_palette.go`, Ctrl+K)

Rows come from glimmer's `ActionPaletteItems(reg, focused)` — one row per
available argument-free action, label from the action and hint from the
chord, in declaration order — filtered to leave `palette.open` out of its
own list. Picks run through the registry from the same focus; the palette
itself stays dumb and takes whatever items it is given.

It opens centred in the window over a backdrop that dims all of it. Its
content is 560x420, smaller only when the window is, and stays that size
while the filter changes the rows; a longer list scrolls inside it.

## Project menu

The three shell items name their actions by `ActionID` (`page.new`,
`project.open`, `project.new`), and the menu is given the registry, so
rows resolve labels, icons and chords at open time and run through the
registry when picked.

## Chat and the model

Chat is one more action surface, in both directions. Typing `/` in the
Chat tab lists the actions available from the chat widget (via
`Chat.SetActions`, fed from `HostEnv.Commands`): a `/id args` line
parses through `action.ParseArgs` and runs through the registry, with
the result or error as a system row — service and Send never see it. The
model reaches the same actions as tools: glimmer's
`llmchat.NewActionSource` names each available action (dots as underscores)
with a JSON schema from its parameters, runs the call on the UI goroutine,
and asks the person first every time. Data operations are not actions on either
surface: reading and writing data goes through omni's tools, and an
action id never names a data operation.
