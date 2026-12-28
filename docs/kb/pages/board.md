# garnish / pages / board

The Board page is one person's watch over running mci tickets: a
kanban board with its own filter bar and saved filters, beside the
Tickets queue rather than inside it. The owner decided (2026-11-20)
that the board is its own page, that the person using it arranges which
workflow state shows in which lane, and that a ticket moves by dragging
— every legal move its own drop target.

<!-- Repo-side source for the server page garnish/pages/board.md.
     Edit HERE and push with kbupload. -->

## Data

The page queries the `tickets` table across every kind (`kind`, `title`,
`state.name`, `state.category`, `state.stateType`, `state.turn`,
`stateId`, `assignee.name`, `assigneeId`, `parentId`, `parent.title`,
`createdAt`, `updatedAt`), with the same relation information the Tickets queue
gives assignee and state, so a rule on `state.name` or `assignee.name`
reaches the server by label. There is no fixed state filter: which
states are served follows from the lanes — a state no lane collects is
in no lane and stays out of the served set, so the board never asks
after tickets it cannot show. Only 20 tiles are built per lane (then a
"Show N more" button); the lane's count chip reads the visible cards.

While the board's first load is in flight, each lane shows two loading
placeholders in its body and no "No cards" label. The adapter behind the
board answers `Page` only once it has loaded — a walk of the wrapped
source that started while the source was awake has ended, with rows or
with an error — so until then the lanes are loading, not empty. A walk
that started while the source was still dormant does not count; the real
load starts when the page appears and the source activates.

A card shows its kind's icon in the theme's Primary colour before the
title (the kind's name is the icon's hover text), its title, its state's
label as a small chip, the card fields that are switched on (below), and
its assignee. Two fields read data the `tickets` row does not carry — an
epic task's tier and how many of a ticket's children are done; they come
from one extra request per board reload (Tier and progress, below).

## Card fields

The page declares eight card fields (`ticketboard.CardFields`) and each
card carries a value for each it has (`ticketboard.CardValues`, filled by
the card decorator):

| Field    | Key        | Value                                      | Shown by default |
|----------|------------|--------------------------------------------|------------------|
| Kind     | `kind`     | the kind's label ("Epic task")             | no               |
| State    | `state`    | the state's label, in the state's tone     | no               |
| Assignee | `assignee` | the assignee's name                        | no               |
| Parent   | `parent`   | the parent ticket's title (`parent.title`) | no               |
| Changed  | `changed`  | time since `updatedAt`                     | yes              |
| Tier     | `tier`     | the tier word (`execTier`: "mid")          | yes              |
| Progress | `progress` | a bar and "3 of 7": children done of total | yes              |
| Created  | `created`  | time since `createdAt`                     | no               |

The shown fields' texts sit in the card's body row after the state chip,
joined with " · " and cut short with an ellipsis on a narrow lane; the
hover text lists each as "Label: text", so an epic task changed twelve
minutes ago on tier mid reads "12m · mid". At Comfortable, Progress is
not in that row: it adds a row of its own under it, a bar taking the
spare width and its "3 of 7" after it. At Compact, Progress joins the
body row instead, after the caption and before the avatars, keeping its
bar and text; on a narrow lane the bar is left out and its text stays.
Which fields show is the person's choice, saved with their lane
arrangement; until they choose, Changed, Tier and Progress show. The
choice is made on the Cards tab of
[Board settings](#board-settings). When the body row is tight, the
caption shortens before the label chips.

Changed and Created read as one short unit, rounded down
(`ticketboard.RelativeTime`): "now" under a minute, then minutes ("12m")
under an hour, hours ("3h") under a day, days ("2d") under a week, and
weeks ("5w") from there on. **Changed is the time since the ticket's row
last changed** (`updatedAt`) — any edit counts, a comment or a title
change as much as a move — **not the time the ticket has spent in its
current state.** A true time-in-state needs the ticket log.

The times read the adapter's clock (`KanbanAdapter.CurrentTime`, the
same replaceable clock the lanes' Days-shown caps read). The page keeps
them current without asking the server: when the minute turns, the
per-frame pump calls `KanbanAdapter.Reproject`, which re-reads the held
rows through the decorator (one reload, no request); within a minute
nothing runs and the page goes idle.

### Tier and progress

**Tier** is `execTier` (local, fast, mid or strong) on the typed rows of
two kinds, tasks (`tasks`) and epic tasks (`epicTasks`). Other kinds have
no tier, and a task or epic task whose tier is unset has none either (an
epic task then runs on its epic's tier, which the card does not look
up): a card without one shows nothing for the field — no word, no placeholder,
and no " · " — so an epic, a bug or a chat reads exactly as it did. The
two kinds are `app/tickets`' known kind slugs; the page writes no kind
name of its own.

**Progress** counts a ticket's children: the tickets whose `parentId` is
its id, read by their state's category, never a state name. A child in
category dropped is not counted at all; total is every other child, and
done is those in category done. A ticket with seven counted children,
three done, shows a bar at 3/7 with "3 of 7" in the Info tone; when every
counted child is done the bar is full and in the Success tone. A ticket
with no counted children (none, or only dropped ones) has no progress
value and no bar row.

**Where it comes from** — `ticketboard.Extras`, a background cache the
page owns. omni charges every request against the signed-in person's
query budget, and this page has hit that limit before, so the rule is
**one request per board reload for all extras — never one per card, per
lane or per minute.** After each settled reload of the tickets (a fetch
no change superseded mid-way) the per-frame pump hands Extras the held
rows' ids by kind, and Extras sends one GraphQL document with aliased
fields:

```graphql
query BoardExtras($tasks: [UUID!]!, $epicTasks: [UUID!]!, $parents: [UUID!]!) {
  tasks: tasks(filter: {id: {_in: $tasks}}) { id execTier }
  epicTasks: epicTasks(filter: {id: {_in: $epicTasks}}) { id execTier }
  children: tickets(filter: {parentId: {_in: $parents}}) { parentId state { category } }
}
```

A kind with no card on the board contributes no alias (`$parents` is
every card's id). With the same set of ids as the last request, nothing
is sent — except when the tickets source reported a change since (a
child's state can change without its parent's row changing), when the
reload's one request asks again. Extras never runs two requests at once:
a change during one causes exactly one more after it. A failed request
keeps the previous answers and is not retried on its own; the next
reload asks again. omni lists every matching row when a query gives no
`limit`, so the children are not paged.

The page asks nothing until its lane scope reaches the tickets source: on
a page load the tickets can land before the workflow states, unscoped
and holding tickets no lane shows, and those are never asked after. A
page load makes one extras request, for the rows its lanes show. When
the answers land the pump calls `KanbanAdapter.Reproject` (no tickets
request) and the cards show them; until then a card shows neither field.
The minute's turn re-projects the cards without asking again, and with
nothing landed the page goes idle.

## Look

The owner found the board plain (2026-11-27) and asked for depth and
colour. Each lane is a quiet `SurfaceLow` column with an accent bar
along its top in the lane's tone and a count chip in the tone's soft
pair (the Error role when the lane is over its limit). Cards sit on it
as raised `SurfaceHighest` cards with no outline. The state chip on a
card reads in its state's tone:

- the computer's turn and state type todo: neutral;
- the computer's turn and state type in progress: Info;
- a person's turn while the category is open: Warning;
- category done: Success;
- anything else: neutral.

These are the same tests that sort states into the first-run lanes
(`ticketboard.StateTone` and the default lanes share them), so a lane's
cards read in the lane's tone. The tone comes from the state's category,
state type and turn alone; no state name is written into source. A
consequence: a failed ticket's state has the same category, type and
turn as any other state waiting on a person, so it reads Warning, not
Error. Telling it apart would need a tone column on omni's
`WorkflowStates`.

## Lanes

First run shows four lanes — Queued, Working, Needs me and Done —
sorted from the server's workflow states at run time: Queued
when the turn is the computer's and the state type is todo, Working
when the turn is the computer's and the type is in progress, Needs me
when the turn is a person's and the category is open, Done when the
category is done. A state matching none (a dropped state, a state with
no turn) is in no lane. The first-run lanes are toned Queued neutral,
Working Info, Needs me Warning and Done Success. No state id, state name
list or lane list is written into source; the vocabulary and the
first-run lanes come from the server every launch.

The Lanes tab of [Board settings](#board-settings) (the gear at the
right of the band) is where the person arranges their own lanes:
titles, limits, which values each lane collects, and each lane's colour
(a five-swatch tone picker under the lane's number fields: Neutral,
Info, Success, Warning, Error). Each change shows at once and is saved
once. There is no button that puts the first-run lanes back: Board
settings' footer holds Done alone.
The arrangement is saved per person (omni's `SavedBoardLayouts` table
must be loaded before a lane arrangement can be saved; without it the
lanes still work and the layout error is shown) and replaces what is
shown — a saved layout, or an edit made in the editor, wins over the
first-run lanes and survives the states arriving later.

Each lane also has a "Days shown" number beside its limit: how many days
a card stays in the lane after the ticket's row last changed. Age here
means time since the ticket's row last changed (`updatedAt`), so a done
ticket falls off N days after it was finished — unless someone edits it
later, which starts the count again. Blank means no cap. A capped lane's
header reads "last N days" ("last day" for 1) between the title and the
count. Old tickets in a capped lane are never fetched at all: the page
asks the server for the lane's states only where `updatedAt` is on or
after the on-the-hour cutoff.

First run caps only the Done lane, at 14 days. A lane arrangement saved
before this setting existed has no cap on any lane — Done included —
until the person sets "Days shown" on Board settings' Lanes tab (the
gear).

## Board settings

The gear at the right of the band (hover text "Board settings") opens
Board settings, a popover with two tabs, Lanes and Cards, and a Done
button; Esc or a click outside closes it too. Every control applies to
the board at once and is saved once, per person, with the lane
arrangement in omni's `SavedBoardLayouts` (`card.colorBy` and
`card.compact` beside the lanes and the shown fields). Opening it saves
nothing. The page declares its card fields from the start, so the Cards
tab and the gear are always there; until the workflow states arrive
the Lanes tab is not offered, and the Cards tab shows alone with no tab
strip.

- **Lanes** arranges the lanes ([Lanes](#lanes) above): titles,
  limits, Days shown, colours and which states each lane collects.
- **Fields** (Cards) ticks which of the [card fields](#card-fields) a
  card shows, in the table's order. Ticking Parent, say, writes the
  parent's title into every card's body row.
- **Colour by** (Cards) is None or one card field. A card whose value
  for that field is not empty gets a thin stripe down its leading edge;
  a ticket with no parent (or no assignee) gets none when colouring by
  that field. The stripe's colour is the value's tone when it has one:
  coloured by State, Working cards stripe Info, Needs-me cards Warning
  and Done cards Success, the same as their chips, while a state with
  the neutral tone (a queued one) takes a colour from its label.
  Otherwise the colour comes from the value's text, the way an avatar
  takes its colour from a name, so equal values share a colour:
  coloured by **Parent**, every epic of one program (and every task of
  one epic) carries the same stripe whichever lane it is in, so a
  program's epics read together across the board; coloured by Assignee,
  each person's tickets share a colour; coloured by Kind, each kind has
  its own. Colouring by Changed or Created groups cards by their rounded
  age text ("2d"), which is rarely useful.
- **Density** (Cards) is Comfortable or Compact. Compact tightens each
  card's padding; the fields the person ticked still show, with progress
  on the line of the state chip, where a narrow lane leaves out the bar
  and keeps its text; a person who has never ticked or unticked a field
  sees no field texts and no progress at Compact. The kind icon, title,
  state chip and assignee stay.

## Filter and saved filters

The band above the lanes is the board's own: the saved-filter picker,
one chip per rule, the add button, and the Board settings gear. The
page builds none of it. The filter fields are Kind, Name, State,
Assignee and Created; a rule set through the chip bar, and a saved filter
applied through the picker, reach the server in the tickets request.
Saved filters live under the same store as the Tickets queue's, scoped
to this board.

## Moves

Dragging a card shows one drop target row per legal edge out of the
card's state — "Verb → State" in the lane collecting that state — in
target order. Dropping writes the target state's id; the move shows
when the server echoes it back. A legal move into a state no lane
collects has no target. A refused write shows "title: error" in the
page's alert (the Stack list above the board, hidden until needed) and
the card stays where it was.

## Opening a ticket

A click on a card, or Enter while it is selected, opens that ticket in a
dialog over the board (`pages/board_ticket.go`). The dialog holds the
Tickets page's detail column (`TicketColumn`, driven by the same
`ticketDetail`) under the ticket's own title: its state and people, what it
waits for, its runs, the view for its kind, its comments and its history. It works for a ticket in an in-progress
state too, which the Tickets queue does not list.

A click outside the dialog closes it, and so do Esc and Close. Closing lets
the ticket go and leaves the board as it was. The second click of a
double-click on a card does not close the dialog the first one opened.
**Open in Tickets** closes the dialog and opens the ticket on the Tickets
page, through the same path the chat's tickets drawer uses. Dragging a card
and moving the selection with the arrow keys open nothing.

Shots: `garnish-board`, `garnish-board-dark` and `garnish-board-drag`
are `cmd/widget-shots` table entries at 1400×900 (`pages.BoardShot`,
`pages.BoardDragShot`, and `pages.BoardShot` on the dark theme);
`go run -tags shots ./cmd/widget-shots -filter garnish-board`
regenerates them. The shot's local server answers the extras
request: tiers for the epic tasks, and children for two epics — Epic
448 at 3 of 7, Epic 441 complete at 4 of 4.

## Requirements

```omni-table
query: table
table: requirements
columns: [title, origin, coverageState]
hierarchy: parentId
insertDefaults: {"component": "garnish/pages/board"}
filter: {"component": {"_in": ["garnish", "garnish/pages", "garnish/pages/board"]}}
```
