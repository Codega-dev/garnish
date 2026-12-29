# garnish / pages / tickets

The Tickets page is the queue: a cross-kind list (every ticket kind plus
template-owned states, in one tree, keyed by a globally-unique `stateId`)
beside a detail column that swaps in the matching kind's view. The queue
is human-only by construction: open-category states only, the "a person's
turn" filter. Nothing sits above the tree but the page's write-error
alert (hidden until needed), so the tree keeps an even margin on every side. The multi-select below exists to
answer "I have twenty of these to close" without leaving the list. For
watching running work on a kanban board instead, see the [Board
page](board.md).

<!-- Repo-side source for the server page garnish/pages/tickets.md.
     Edit HERE and push with kbupload. -->

## Inclusion

`stateInclusionRead` (`pages/tickets_filters.go`) is the Read half of the
tree's `stateId` filter: the open-category state ids, resolved against
the server's `workflowStates` lookup — never a literal — so a lookup
still in flight, or a server with no open-category state at all, drops
the clause (`DropClause`) rather than filtering on a guessed list. There
is no scope control above the tree: a "Needs me / In flight / All"
segment row (and an "Access requests" button beside it) used to sit
there, and both were removed on 2026-11-06. A saved-scope switch is a
filter, so it belongs in the tree's own filter bar when it returns, not
in a second control competing with it; and a person never sees tickets
they cannot access, so there is nothing to request access to from here
(the Plugins page still opens the approvals dialog for the people who
grant it).

## Multi-select and bulk edit

`Tree1.Selection = SelectionMulti` with `SelectionStyle = SelectionCheckboxOnHover`:
a row click still drives the detail column exactly as before
(`selectTicketRow`); checking a row's box only adds it to the selection,
never touching the detail. The boxes are not always on (the owner called
them clutter on 2026-11-21): a row's box shows while the row is hovered,
holds the keyboard cursor or is selected, so the open ticket shows only its
own checked box; once two or more rows are selected every row's box and the
header select-all box show, and the header box also shows while the pointer
is over the header. The slot stays reserved, so nothing moves when a box
appears (glimmer `../glimmer/docs/kb/widgets/inputs/tree/selection.md`).

Bulk actions belong to the tree, not the page: see the Tree's
[selection actions](../../../../glimmer/docs/kb/widgets/inputs/tree/index.md).
Checking rows shows a count, **Edit (N)**, **Delete (N)** and a clear icon
in the tree's top band. Edit opens a panel with one field per dropdown
column: Assignee, Owner and State.

**Editing is per column.** Only the Name column declares an Editor
(`inputs.CellEditor{Kind: inputs.EditText}`); Type and Created At are
read-only. Type shows the kind's word while the record holds the slug, so
committing the label would corrupt the kind; Created At is a timestamp the
page never edits. The page used to wrap the mutator in a guard that dropped
Type edits by column index; with no Editor the cell never opens, so the guard
is gone. The Dropdown columns keep `CellType` and `CellDropdownFor` (their
options come from run-time data, not a static list).

The page's only part is the dropdown it already supplies through
`CellDropdownFor`. The State column adds the panel's wording ("Choose a
move…" and "No common move"). Its options are the moves a person may drive
out of each row's state: an edge is offered when its `roles` list admits a
human (an empty list, `kind:human`, or any named role), so the panel offers
only the verbs every selected row shares, and writes each row's own target
state. garnish does not know which roles the signed-in person holds, so an
edge naming a role is offered and the server refuses a move the person may
not make. Verifying a batch is Edit, State, Verify, Apply. A selection with
no shared verb reads "No common move": unlike the old page button, the
panel does not apply a move to the eligible rows and skip the rest.

Row access narrows both dropdowns. The source asks the server what the
caller may change on each row (`_access`) and fills the row's field
access; a column whose write field (the foreign key for a relation
column) is not in `writable` shows as text, so Assignee and Owner stop
being live for rows the caller may not reassign. The State dropdown
wraps the transitions cache's `For` in `gqlsource.AllowedMoves`, so it
offers only the moves in the row's `moves`; a row with an empty `moves`
shows State as text. A row fetched without `_access` is left as before.
See [data binding](../designer/data-binding.md)'s row access section.

Each write goes through `Tree1.Mutator`, the same path as a row's own
dropdown, then the list reloads so a ticket that left the open-category
inclusion drops out. A failed write is reported by bindData's own `Update`
closure, so one failure never stops the rest.

## Write errors

A `tickets-alert` `NotificationList` (Stack layout — a lone banner, per
[the NotificationList
page](../../../../glimmer/docs/kb/widgets/display/notification-list/index.md))
is the first child above the tree (`Open` false at Build, shown on demand). Every
`Tree1.Mutator.Update` failure — a single-cell State dropdown edit or one
row of a bulk edit alike — calls `page.reportTicketWriteError(title,
err)`, which runs the ticket's title and the error through the list's own
`ShowError` (never a hand `Accent` write — tone stays per-item Severity
data on the Notice it posts, per [conventions](../conventions.md)).

## Detail column

`Splitter2` is a vertical splitter (ratio 0.56): the queue list on the left,
the detail column (`Container1`) on the right, so a ticket reads beside the
list instead of below it. The column is one scrolling page: `Container1`
(`OverflowY = OverflowAuto`) is the only widget in it that scrolls, and
everything inside takes its content height. It holds, top to bottom:

- **Empty hint** (`ticket-detail-empty`) — shown until a ticket is selected;
  the header, body and thread are hidden then. `wireDetail` swaps them on
  `SubscribeTicketSelected` (`showDetail`).
- **Header** (`ticket-detail-header`) — a record scope over `tickets`, keyed
  by the selected ticket's id: the binding is declared in
  `ticket_column.glimmer.go` (`bindRecords`) and
  `wireHeader` in `pages/ticket_header.go` only follows its change and
  refusal into the host, so the header reads its own row and a ticket the list does not hold shows its
  own state. It holds, in order: the title; one row with three labelled
  inputs — State (the allowed transitions), Assignee and Owner (the `users`
  options, name with email as fallback); and the waiting line. The Board's
  dialog hides the title here (`SetTitleShown(false)`), because it is the
  dialog's own title. The inputs are bound with the record binding:
  write-back and access follow the row's `_access` (State also needs a
  move), a refused change restores the old value and shows the server's
  sentence in the host's alert, and a successful change updates the row the
  host already holds — ids and their nested display names
  (`assignee.name`, `ownerUser.name`, `state.name`) — and invalidates the
  list's Assignee, Owner and State cells (or re-projects the board's
  cards), so the list row and the board's card follow without a reload.
  `refreshDetailHeader` re-renders the header from the row its own
  record holds, on selection and on each tree update.
- **Body** (`ticket-detail-body`) — the Runs panel and then the declared
  Container `ticket-kind-view`, whose default child is `base-ticket`; the
  selected kind's view is placed in it through `SetContent`. Switching
  kinds builds the next kind's view afresh (a repeat selection within
  the same kind reuses it). The body does not scroll on its own.
- **Activity** (`ticket-thread`, headed "Activity") — declared in Build:
  holds only the title and `ticket-activity-tabs`, with a Comments tab
  (`ticket-discussion`, see [The thread](#the-thread)) and a History tab
  (`ticket-history`, see [The history](#the-history)). No kind view is ever mounted in it.

The comments, each at its full height, and the composer scroll with the rest
of the ticket, and the composer (Note / Email) is the last thing in the
column. This replaced a top/bottom splitter in which the body and the
comment list scrolled separately: the owner chose the single scroll on
2026-11-20, accepting that a long body now pushes the comments down the
page instead of keeping them in view.

**Scroll position.** Selecting a ticket other than the one already selected
(`setCurrent`, on every selection path: a queue click, `selectTicket`,
`openTicket`) scrolls `Container1` to the top. Re-selecting the selected
ticket leaves the scroll where it was (a row click reaches selection twice).

### Fix evidence

A bug's `BeforeAfter` node stages the `FixEvidence` block instead of the old
before/after component pair. The evidence lives on the bug's `data.evidence`
object (written by mci; decoded by `app/fixevidence`, version 1) — the
renderer reads the row's `data`, `stateId` and `state.name` columns through
`views.BeforeAfterColumns`. It needs **no checkout**: every picture and the
stored patch are `omni://<path>` paths read through the omni Files source
(pictures via the default image loader, the patch off the UI goroutine when
the section is opened), so a reviewer can read a fix on a machine with no
component source. A `fix_proposed` or `applied` bug with no recorded evidence
stages the block's empty form: the heading, "No fix evidence was recorded
for this fix.", `data.patch` as the Diff section when present, and the same
action row.

The block shows, top to bottom: a heading "Fix evidence"; a line naming the
repository, the first seven characters of `before_ref` and `after_ref`, and
`at` as a local date and time; one group per shot with its scene, falling
back to the base name of the shot's `name` when it has no scene (and only
then to a picture path), a caption (`<changed_pixels> of <total_pixels>
pixels changed`, "new picture", "picture removed" or "unchanged by this
fix", with " (size changed)" and the shot note when present) and each
existing picture under a small Before / After / Changed label, fit Contain
in a wrapping row; "+N more pictures not shown" when `shots_omitted` is
positive; the checks with a passed or failed icon, name and detail (from
`ok`); "Tests added" mapping each `tests_added` name joined with its
`regression` entry by test name — the entry's `before` value — to its text
and icon (`fail` and `no_build` passed, `pass` warning,
`unknown`/missing neutral); the collapsed Diff section summarising
`<files> file(s), +<added> -<removed>` and loading `omni://<patch_path>`
read-only in a monospace text view when opened (with "Diff cut at 256 KiB"
when `patch_truncated`); the record's `note` when present. Sections with
nothing to show are hidden, never drawn empty.

The action row follows the bug's state and the server's human-drivable
edges (`gqlsource.TransitionOptions`): a button appears only when its target
state is among the transitions out of the bug's current state, and the row
is hidden when neither is offered. In `fix_proposed`, **Approve fix**
(Filled primary) moves the bug to `fix_approved` at once and **Request
changes** (Outlined) reveals a multi-line "What is wrong?" field whose Send
button stays disabled while empty and posts the text as a comment on the bug
before moving it to `changes_requested`. In `applied`, **Verify** (Filled
primary) moves it to `implemented`, and **Reject fix** (Outlined) takes the
same reason-then-comment path to `changes_requested`. While a move is in
flight the action buttons are disabled; on success the selection is redrawn
so the state line and the block follow the new state, and on a refusal the
server's message shows in the page's `tickets-alert` while the buttons come
back and nothing else changes. Every write runs off the UI goroutine.

### The default view and the override order

The kind's view resolves in one order — a served view file for the kind
first, then its compiled view, then the `"*"` fallback — so a kind's view
file always overrides its compiled view. The fallback is the default view,
`cards.TicketDetails`: it renders the pushed queue row at once (title, then
the anchor people, parent and times), fetches the kind's full row in the
background, and lays the kind's fields out schema-first, in the order the
kind's `ticket` block declares them in the schema text (snake_case columns
mapped to the GraphQL camelCase names), humanized. The detail column calls
`SetHeadShown(false)` on it (from `NewTicketColumn`: the glimmer file keeps
only `SetVisible` on a project card), so its own title row and its Assignee,
Owner, Created and Updated meta rows stay out — the header above the body
shows the people, and the history shows the times;
a view file that places `NewTicketDetails()` on its own never calls it
and keeps both. When the schema text
cannot be read or parsed, the server's order is kept and no error is shown.
The field rules: anchor columns, JSON payloads, list,
relation and argument-taking fields, and audit bookkeeping never show as
field rows; a ticket number the title already says ("Epic 1269 — …") is not
repeated as a field; a foreign key shows its relation's label, or stays hidden when
the related type exposes none; long text (multi-line, or over 80
characters) lifts out of the grid into titled sections below it; the
description renders as read-only markdown. Empty values are not rows: they
fold into one disclosure line ("N empty fields") that lists their labels
when opened, and the fold hides when nothing is empty. Template tickets
also show their template's name beside the title, and their `data` keys
follow the template's field definitions (named and ordered by the
template first, remaining keys after). Everything in the default view is
read-only — the grid rows and the description accept no edits.

While the kind's full row loads, a loading indicator shows; if any step of
the fetch fails, the title and anchor data from the pushed queue row stay and
one error line appears ("The rest of the ticket could not be loaded:
<reason>") with a Retry button that runs the fetch again.

A view file may place that same default view inside its own layout with
`NewTicketDetails("details")` at the spot it wants it: the part mounts
there, the host's `SetRow`/`SetRecordID` drive it with the selected ticket
exactly as they drive the compiled default panel, and nodes the file
declares after it render below it.

### The waiting line

Text, not a control: nothing in it is clickable. `TransitionOptions.Waiting(stateID)`
returns the state's name and description and the transitions out of it that
no human may drive (a `roles` list of only `kind:plugin`), each with the
messages of its v2 guard's leaves. When no move is available to a person
from the state, the line reads "Nothing for you to do: this moves on by
itself." When exactly one automatic move exists and it has conditions, a
second line follows: "Waits until: " plus those conditions joined with
"; ". A state a person can move shows no waiting line. The state's
description is not shown on a ticket. A transition's verb never appears in the
waiting line.

### Runs

`cards.TicketRunsPanel` is the first thing in the body, so a cut-off or
crashed run is seen before a long plan. It is a Subtitle, a read-only Tree
and a Transcript button, bound with `gqlsource.NewFromDataset` to `planRuns`
(newest `startedAt` first); `SetRecordID` pushes `ticketId = id` to the source
(never filtered locally). A duration reads "12m 3s", a null model reads
"executor default", and an `outcome` of `running` reads "running" only while
the ticket's state category is `in_progress` (the page feeds that through
`SetTicketInFlight` from `Tree1StateIDs`) and "stopped, no result recorded"
otherwise.

The panel is visible only when `gqlsource.PlanRunsAvailable` found the
`PlanRuns` type on the server (one `__type` introspection, the gate pattern of
`serverTicketsHasDescription`) and the ticket has at least one run; it is
hidden while loading and for tickets that never ran, whatever their kind.
Selecting a run with a `transcriptPath` shows Transcript, which reads the file
from omni Files (`omnifs.NewUploadsFS(...).ReadFile`) into a read-only plain-text
editor in a dialog — plain text because a transcript is not authored markdown
and must not be linted; a read failure shows its error in the dialog.

Shots: `garnish-tickets-detail` (the header with its State, Assignee and
Owner inputs), `garnish-tickets-detail-read` (the same ticket for a person
whose `writable` and `moves` are empty, so all three inputs sit at read
access), `garnish-board-ticket` and `garnish-board-ticket-history` (the
board's ticket dialog with each Activity tab), `garnish-ticket-history`,
`garnish-ticket-details` and `garnish-ticket-runs-panel`
(`go run -tags shots ./cmd/widget-shots -filter garnish-ticket`).

## Designs: the page design view

A Designs ticket with `kind = page` and a page-model bundle renders the
[page design view](page-design.md) below the Runs panel: the three
alternatives as thumbnails, the picked alternative as a live tree, the
editable brief card, pins, questions, and Revise / Approve / Open in
canvas. Every other design (widget and card designs) shows the base
fields with the comments, as before. The destination for design
work is the [Designs page](designs.md), which hosts
this same view beside a design list — a New design button opens
chat in a sheet beside it — and also shows widget and card designs with
boards.

## The history

`cards.TicketHistory` lists what happened to the ticket, newest first and its
creation last, in a Feed `Timeline`:

- **Moves** come from `ticketLog`: "moved it from Queued to Running", and a
  refused or failed move with the server's message. A runner writes a second
  row about a move the server already logged; that row is left out.
- **Edits** by people come from `auditEvents`, with the old and new value
  when both are short ("changed Priority from medium to high").
- **Updates** by programs are read without the row before and after, because
  each carries the whole ticket. Those within ten seconds of a move belong
  to it; the rest read "updated it", with a count for a run of them.
- **Created** is always the last entry. When nothing listed explains the
  ticket's `updatedAt`, the first entry is "Updated" at that time.

Only a system administrator may read `auditEvents`. Everybody else sees the
creation, the moves the server lets them read, and that "Updated" entry. More
than twelve entries fold to the newest ten and the creation until "Show all
history". Nothing is read until the History tab is opened; from then on the card
subscribes to the shown ticket and reads again a second after a change.

## The thread

The thread section hosts `cards.TicketDiscussion`, a glimmer `inputs.Discussion`
(widget: glimmer `../glimmer/docs/kb/widgets/display/discussion/index.md`) bound to the selected ticket.
The old chat transcript is gone from this page; the designer's side-panel Chat tab
hosts `TicketChatPanel`. A link to a comment raises the Comments tab. A ticket link in that panel's drawer (the tickets
the conversation created, `chat-loop.md`) raises this page with the ticket open.

The card and its Discussion do not stretch vertically, and the Discussion is
declared with `OverflowY = inputs.OverflowVisible`: it is as tall as its
thread bar, its rows and its composer, its timeline never scrolls, and the
column's `Container1` does the scrolling. A comment that arrives while the
composer is in view keeps the composer in view after the next layout; one
that arrives while the reader is higher up the page moves nothing.

- **Rows** come from `app/discussion/ticketsource`: one live query over the
  ticket's `ticketComments` (ordered by the `CREATED_AT` enum value of
  `orderBy`, which omni's schema takes upper-case, kept live by the same
  subscription plumbing the chat used), joined client-side with
  `ticketCommentAnchors`, `ticketAttachments` (by `commentId`), `users`
  (author names and initials), `commMessages` (channel Email, direction,
  delivery status and error; an inbound message whose `authVerdict` is `fail`
  raises the "Unverified sender" flag) and mci's `commentDetails` (rows whose
  role is `thinking` or `tool` are left out; `assistant` and `user` rows show).
  A contact's mail has no `authorId`; it shows the author snapshot
  (`authorName`, `authorAddress`). `Mine` is the signed-in viewer's own
  post: the id comes from `app/viewer`'s one `{ viewer { id } }` lookup —
  the same author `cards/ticket_discussion.go` signs a posted comment with —
  never from the first human on the `users` join (that list is names and
  initials only), and a key with no viewer marks nothing `Mine`.
  The audience label is the group's name, or its path below the ticket's group.
- **Modes.** Note posts `audience = group`; the audience picker appears when
  the ticket's group has descendants (the group and its descendants by
  `Groups.path`). Email posts `audience = external`, then calls
  `comms.comment.send {commentId, to, cc}`; it is available only when
  `comms.conversation.parties` answers with a mailbox, its To is prefilled
  from the parties and the person edits it. Otherwise Email is disabled with
  "No external party or mailbox to send from". Retry calls the same send.
- **Commands.** Submit → `createTicketComments` (`audience`,
  `audienceGroupId`, `parentId`; attachments are uploaded then linked with
  `commentId`); `@` completion lists the human, enabled members of the
  ticket's group and writes `[@Name](user:<id>)`; Edit and Delete on the
  person's own notes → `updateTicketComments` / `deleteTicketComments`;
  Resolve, Reopen, Accept, Reject → the `resolution` column; View original →
  `comms.message.raw`, then the host's file opener (`Tickets.SetFileOpener`),
  which attachment chips use too. Nothing is appended locally: every change
  returns through the subscription.
- **Contract.** `SetRecordID(ticketID)` repoints the card; `""` unbinds.
  Tests keep selection offline through `ticketChatAutoConnect`.
- **Deep link.** A mention notification's `action_url`
  `#/tickets/<ticket id>/comments/<comment id>` goes through
  `MainPage.OpenURL`: `openTicketComment` opens the ticket (which, for a
  different ticket, resets the column to the top) and the thread calls
  `SetTarget(commentID)`, highlighting the row. Once the source has the row
  and the page has been laid out, the Discussion reveals it through
  `Container1`, so it lands inside the column's view.
