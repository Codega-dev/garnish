# garnish / pages / designs

Design work lives in the Designer: the designs list is the left pane's
Designs tab (`cards.DesignsList`), a design opens as a centre tab, and a
New design button opens the design-intake chat in the right-hand strip's
New design tab. There is no Designs rail destination. The design view is
the same compiled `cards.DesignTicketPanel` the [Tickets page](tickets.md)
hosts for kind `designs`, so a design opens identically from either page.

<!-- Repo-side source for the server page garnish/pages/designs.md.
     Edit HERE and push with kbupload. -->

## In the Designer

- **List (left)** — the `cards.DesignsList` card in the left pane's
  Designs tab: the typed `designs` table — design kind, name, state —
  ordered by `updatedAt` descending. There is no Updated column; the
  Designs table has no round column any more (mci dropped it in Plan 456;
  a Claude Design round count lives in the design's workspace), so
  neither the list query nor the ticket panel's columns name `round`.
  State is content-sized (`ColumnContent`, still sortable) and Name is
  the one growing column. A saved filter that still names Round or
  Updated has its stale rules and sort dropped as it loads
  (`withoutRemovedColumns`), so its other rules apply; the saved-filter
  key stays `pages.Designs/designs-tree`.
  The list starts with the kind icon. On a typed `designs` row `kind` is
  the ticket kind and is always "designs"; the design's kind is
  `designKind`, so the Kind column binds to `designKind`. The list
  filters through the Tree's own filter bar: Kind offers Page, Widget and
  Card (an enum filter source, so the three values list even when no
  design of that kind exists yet), and a filter can be saved and made the
  default. The Kind column is first, content-sized and has no header
  (`HideTitle`, so no header sort for kind; it is still "Kind" in the
  filter bar). It shows value icons in the theme's primary colour
  (`page` → `description`, `widget` → `widgets`, `card` → `label`), with
  the value on hover. A row is routed by how the design is made: a
  page-model design opens the page view, every other design the board
  view.
- **Design view (centre)** — `OpenDesignTab` opens a `DesignTicketPanel`
  as a centre tab (`ActiveDesign` reports it). A list click pushes the
  row; a page-model design (`designKind` page and executor `pagemodel`,
  or `data.engine` `pagemodel`, or data carrying page-model rounds) then
  loads its bundle through `mci.page.bundle`; every other design, a
  page-kind Claude Design canvas included, through `mci.design.bundle`.
  The list selects no executor (a hidden column would change its
  layout), so a list row for a page-kind design is undecided
  (`cards.RouteUndecided`): the panel asks `mci.page.bundle` first,
  which refuses a design the page model does not own, and falls back to
  `mci.design.bundle`.
- **New design (strip)** — a button on the list card, not a form. It
  shows the right-hand strip's last tab, `New design`, whose content is
  the design-intake chat (`cards.NewChatTabsPanel("designs-chat")` with
  the `DesignIntake` variant, declared in `designer.glimmer.go`); the
  tab stays shown until garnish closes. The chat lists the tickets the
  conversation created, a new design among them (see `chat-loop.md`,
  "Tickets the chat created"). When the chat plugin lists the strong
  tier, the chat runs on the strong seat with the design-intake prompt:
  it asks what the design is for, who uses it, what it shows and what
  the person does on it, one question at a time, looks at the existing
  pages and widgets, and ends when it files one Designs ticket whose
  description is the agreed brief. Its tools are omni's search, the
  schema guide, `query` and `mutate`, the mci context, glimmer, variant
  and widget readers, the ticket readers and Designs-ticket filing,
  with no application actions and twenty steps; the composer shows no
  Model or Backend dropdown and the placeholder reads "Describe a new
  design…". With no strong tier (production, or before the first
  `chat.models` reply) it is the ordinary chat, exactly as before: the
  assistant files the Designs ticket with omni's `mutate` tool and says
  what it is called, the dropdowns behave as on any chat and the
  placeholder reads "Ask about the project…" (`chat-loop.md`, "The chat
  panel and its profile"). Either way a design is created by talking to
  that chat. The list picks the new row up by itself: the tree is
  subscribed to the `designs` table, so a created or changed design
  reloads it; the Designer never reloads the tree or selects a row on
  its own account. The design's first round starts when mci's sweep
  picks the ticket up. Known gap: a page design created from chat has
  no engine on its row until its first round runs, so opening it
  before then shows an empty design view.
- Nothing posts an `open_page_design` host action any more: the Assistant
  page that routed it, `Designs.OpenDesignRound` and
  `Tickets.openDesignTicket` were removed together.

## The two bundle kinds

| made by | bundle | view |
| --- | --- | --- |
| page model (kind page, executor `pagemodel`) | `mci.page.bundle`: three alternatives | the [page design view](page-design.md) |
| Claude Design (widget, card, and page-kind canvases) | `mci.design.bundle`: boards (PNG), anatomy, questions, decisions, gaps | `cards.DesignBoardView` |

The route is `cards.IsPageModelRow`; the page's list click and the panel
both use it, on the UI thread.

`app/designs` holds the typed calls (`File`, `Bundle`, `Revise`,
`Approve`) over the shared plugin transport and the bundle type, with
board PNGs decoded (`designs.Bundle` carries no round: the reply has no
`round` key, and one an older mci still sends is ignored; `Bundle.File`
reads the reply's `file`), plus `SaveBrief`, which writes the Designs row's
`description` over GraphQL
(`mutation($id: ID!, $in: DesignsUpdateInput!){ updateDesigns(id:$id, input:$in){ id } }`
with `{"description": text}`). The link bar reads the Designs tickets over
GraphQL with `ForFile` (by repo and file, newest `updatedAt` first) and
`ByID` (one design, with the state's name) into `FileDesign`; a client
with no runner fails `SaveBrief`, `ForFile` and `ByID` instead of
panicking. The live client gets its GraphQL runner through `WithGraphQL`
in `cards/design_ticket.go` (`gql.ClientFromAppSettings().Execute`).

`DesignBoardView` shows, for a widget or card design with boards (or a
round running):

- a **header line** (`db-head`): the name, then kind, repository (when
  there is one) and state joined with " · " (no round number), then
  **Open canvas** at the right (the canvas URL in the system browser);
  the "Round running…" progress line sits under it only while a round
  runs;
- the **tabs**: **Brief** first (key `:brief`, which no board id can
  be), then one tab per board. `BoardCount()` counts boards, not tabs.
  A board tab shows the picked board in the board area as an
  `inputs.Image` inside the `DrawOverlay` (a board with no image shows
  its reason text there instead), with the drawing tools above; a note
  is written on its mark (see "Annotations on boards"), and each board's
  tab carries a count badge of its open notes;
- the revise text and **Revise** → `mci.design.revise {text, picked}`
  (reading "Revise · N notes" while the design has open notes) and
  **Approve** → `mci.design.approve`.

Which tab is open is view state. A newly shown ticket opens on its
picked board, or on Brief when it has no boards (the first round still
running); a refresh for the same ticket keeps the open tab, Brief
included, unless the open board has gone (then a board is re-picked).
Opening Brief never changes the picked board: Revise still sends it, and
going back to its tab shows its strokes. With Brief open the tools and
the board area are hidden (taking no space) and the brief area shows;
with a board open it is the reverse.

### The Brief tab

The brief is the design's brief — the ticket's `description`, which mci
sends the designer on every round — so editing it steers the design. The
brief area (`db-brief`) holds:

- an Editor (`db-brief-editor`, "Glimmer Doc" variant, full width)
  showing the description, with a caption under it ("Edited since the
  last round. The next Revise sends it.", `db-brief-changed`) shown only
  while the bundle's `brief_changed` is true. It is editable only in review with no round
  running; otherwise read-only. A refresh never destroys typing: while
  the editor is dirty a same-ticket bundle leaves its text alone; showing
  another ticket, or clearing, replaces the text and clears the dirty
  state. The description is loaded with `Reload`, so an untouched brief is
  never dirty even where the flavor normalises the text on parse (a
  trailing newline, a single line break inside a paragraph);
- **Save brief** (`db-brief-save`), present only while the editor is
  editable and dirty (absent, never greyed); Ctrl+S in the editor does
  the same. The save runs `SaveBrief` off the UI thread and lands
  through the view's queue: on success the bundle carries the saved text,
  the editor is marked saved and the bundle is reloaded so
  `BriefChanged` is current; on failure the status says "saving the
  brief failed: …" and the edit stays. A late result for a ticket no
  longer shown is dropped. **Revise with an unsaved brief saves it
  first**, and sends the revise only if the save succeeded;
- the notes cards (`db-notes`, stamped): **Change request**,
  **Questions**, **Decisions** and **Gaps**, in that order, each only
  when it has content. There is no Description card: the editor is the
  description.

Actions are absent, never greyed: Revise, Approve, the revise text, the
tools, the note box and Save brief appear only in review; while a round
runs (`running` is set) the view shows progress and the actions are
gone; Open canvas shows in any state that has a canvas URL. A design
whose bundle has no boards yet shows the base fields.

## Annotations on boards

A note is written on its mark. The right-hand strip's `Notes` tab
(`cards.NotesList`, root id `design-notes`) is an index of the active
design's open notes: while a design tab is active it lists every open note
across its boards or alternatives in board (or alternative) order and then
mark order — the mark number, the text ("No text yet" in the caption style
when empty) and where it is (the board's title on a board design; on a page
design the widget id for a widget note and "Whole preview" for a preview
note) — and the tab carries a count badge of the open notes, none at zero.
Activating a row selects that board or alternative and opens the note box
on that mark, exactly as clicking the mark does. The tab only lists and
jumps: it has no text input, Resolve or filter, and writing stays on the
mark.

- **Drawing** a mark (Pen, Arrow or Box) opens the note box — an
  `AnnotationNote` card (`cards/annotation_note.glimmer.go`: caption,
  one text input "What should change here?", Remove and Save) in an
  `inputs.Popover` anchored at the mark's badge (`DrawOverlay.MarkRect`
  mapped to the screen). The popover places itself beside the badge and
  flips or clamps to stay inside the window. The caption is "Note N";
  the text starts empty and the keyboard focus is in the input. The mark
  is staged, not stored, while the box is open.
- **Clicking** a mark opens the box with that note's text; clicking the
  board elsewhere closes it. Only one box is open at a time.
- **Save** (or Enter) stores the note: a new mark posts one ticket comment
  (`createTicketComments`) with its anchor
  (`TicketCommentAnchors`: `{kind: "board", alt: <board id>, target:
  <board id>}`, mark, stroke, no widget ids); a stored note whose text
  changed is updated (`updateTicketComments` with `body`); unchanged
  text makes no call. **Remove** (stored notes only) resolves the comment
  and takes the mark off the board at once.
- **Closing without Save**: a click outside the box, or anything that
  moves or hides its mark (the view scrolls, the window resizes, the tab,
  board or ticket changes, a round starts), saves a non-empty text as Save
  would; an empty text on a new mark discards the mark, and on a stored
  note changes nothing. **Escape** discards: a new mark is removed, a
  stored note reverts. So a mark never exists without a note and typed
  text is never lost to a stray click. The box never follows its mark:
  the annotator checks the badge's screen rectangle every frame and
  closes the box by this rule once it differs.
- **Erase** on an unsaved mark discards it; on a stored note's mark it
  does what Remove does.
- Every call runs off the UI thread and lands through the view's queue. A
  failure says so in the status list ("saving the note failed: …",
  "removing the note failed: …") and leaves the mark and its text as they
  were (a failed remove puts the mark back), so the person can try again.
- **Tab counts**: after every tab reseed and every change to the notes
  each board tab shows a count badge of that board's open notes, none at
  zero; the Brief tab never has one.
- **Revise sends the notes**: Revise goes ahead when the text field is not
  empty, when the design has an open note on any board, or when the brief
  changed since the last round (`brief_changed`, or an unsaved edit, saved
  first); the text may then be empty. With none of them the status says
  "nothing to send yet: write what should change, add a note on a board,
  or edit the brief". A note box open when Revise is clicked closes first
  by the rule above and Revise waits for that save. The round receives
  every open board note (mci draws them as numbered marks on a picture of
  the board) and mci settles them when it lands, so the reloaded bundle
  has no open notes and the marks, badges and count are gone. Nothing in
  garnish resolves notes for a round.
- A note left open when the person presses **Approve** is never sent to a
  round and stays an open comment on the ticket; the tab badges and the
  Revise label still count it, which is the only sign the view gives.

Outside review, and while a round runs, the overlay takes no input, the
tools are absent and no note box opens.

## The UI-thread rule

The design cards (`DesignTicketPanel`, `DesignBoardView`,
`PageDesignView` and the shared annotator) change widgets, visibility,
bundles and ticket ids only on the UI thread: a goroutine makes the
network call and `post`s the result to the card's queue, which its
`OnUpdate` drains before the next draw, and stale-result checks (a
result for a ticket no longer selected is dropped) run there too.
Tests that drive the cards pump `update` (or the page's `drain`) to see
results.

## Shared implementation

`PageDesignView` and `DesignBoardView` embed one `annotator` (draw
overlay, tool group, the stored notes and the staged marks, mark
numbering, the scope a stroke resolves to, the note box with its popover
and the close rule, posting, updating and resolving, the overlay variant
rule and the status list) and one `actionBar` (revise text, Revise,
Approve), both in `cards/page_design_annotator.go`, with the wiring in
`cards/page_design_annotate.go`; each view owns one `AnnotationNote` and
supplies what the overlay holds and what the buttons call. The
annotator's seams (`CommitStroke`, `OpenNote`, `SetNoteText`,
`SaveNote`, `CloseNote`, `DiscardNote`, `RemoveNote`, `EraseMark`,
`NoteOpen`) drive the note box without a pointer. `cards.FileNotes`
(`cards.NewFileNotes`, `cards/file_notes.go`) is the file-tab use of
the same annotator beside the two design views: it drives the canvas
overlay of a file tab for one design ticket, scoped to the file the
link bar computed (a stroke resolving to exactly one node id anchors
`{kind: "widget", alt: <file>, target: <node id>}`, any other stroke
anchors the whole file), with the same seams plus `OpenNotes()`,
`SubscribeNotesChanged` and `ShowNote`, and the overlay variant rule
(Overlay in `review`, ReadOnly otherwise) applied to the canvas
overlay.

## Tests

Fake-client behaviour tests (`cards/design_board_test.go`,
`cards/design_board_tabs_test.go`, `cards/design_board_brief_test.go`,
`cards/designs_list_test.go`, `pages/designer_designs_test.go`): no widget id
starts with `designs-new`; the list card holds the New design button; the
list column order is Kind, Name, State with State no wider than its
content, and the bound query orders by `updatedAt` descending and never
contains `round`; the Kind column carries the three
value icons and a row of each kind gets an icon cell; a row added to an
in-memory source appears after a reload event with the selected design
and the open panel unchanged;
the first tab is Brief and the rest are the boards in order, with
`BoardCount()` still counting boards; the skeleton has `db-head`,
`db-brief`, `db-brief-editor`, `db-brief-save` and `db-notes` and no
description host; a design with boards opens on its picked board, one
without on Brief, and a refresh keeps Brief open; selecting Brief hides
the tools and board area and shows the brief area (and back),
leaving the pick and what Revise sends unchanged; the brief editor round-trips
plain text and simple markdown and an untouched brief is never dirty; the
editor is editable only in review with no round running and Save brief is
absent until the text changes; Save calls `SaveBrief` once with the ticket
id and text and a failure shows the status and keeps the edit; a refresh
keeps unsaved typing and another ticket replaces it; Revise with a dirty
brief calls `SaveBrief` then `Revise`, and no `Revise` when the save fails;
the notes cards show only with content; the subhead holds no round
(`cards/design_board_brief_test.go`); `SaveBrief` sends `updateDesigns`
with the id and `description` and fails with no transport
(`app/designs/client_test.go`);
two boards give two board tabs and picking the second puts its image in the
overlay; a drawn mark opens the note box on it and Save posts once with
scope board and the board id; no `db-annotate*` id exists; tab badges count
each board's open notes and drop after a remove, with none on Brief;
Revise sends the text and the pick, sends an empty text with an open note
or with `BriefChanged`, refuses with the nothing-to-send message
otherwise, labels itself "Revise · N notes" and saves an open note box
first; the brief-changed caption follows `BriefChanged`; Approve the
ticket id; outside review the tools, Revise and Approve are absent and no
note box opens; a real click on a mark's badge on a rendered view opens
the popup on the popup layer next to the mark and inside the window
(`cards/design_board_note_test.go`); a page design keeps the page view; opening page design A then B
shows B and drops a late A; the load and fetch paths are race-free under
`go test -race`; an "is Page" filter on Kind reaches the
bound source as a `designKind` equality with the enum literal, and the
Kind column's filter options are exactly page, widget and card; a saved
filter naming Round or Updated loads with the stale rule and sort dropped
and its other rules kept.
