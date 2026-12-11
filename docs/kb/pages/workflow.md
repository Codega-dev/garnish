# garnish / pages / workflow

The workflow surface shows a ticket kind's state machine as a graph,
its gates as a board, and its history as one merged timeline. It reads
the dumb tables — `workflowStates`, `workflowTransitions`,
`ticketLog`, `ticketComments` — so the same code serves every plugin's
kinds without understanding any of them.

<!-- Repo-side source for the server page garnish/pages/workflow.md.
     Edit HERE and push with kbupload (root docs/kb/pages, dest prefix
     "garnish/pages"); the server copy is replaced wholesale on upload. -->

## Data

All reads go through `app/workflowgraph` (pure data + fetchers over an
injected query func, UI-free so the designer canvas, a dialog, or a CLI
can render it). `FetchGraph` loads a kind's states and transitions
(typed kinds key on `ticketKind`, templated kinds on `templateID`) and
drops edges naming states outside the kind — each kind draws only its
own workflow. States select the post-kind vocabulary (`stateType`,
`turn`) — never the retired `kind` column — and transitions select the
`roles` list — never the retired `actorKind` / `autoFire` columns. An
unconverged kind draws empty, never an error.
`FetchTimeline` loads `ticketLog` + `ticketComments` for one ticket and
merges them date-sorted via the shared `omni/workflow` lib, with kind
filters (`all | comment | transition | run | error`; combined is the
default). Malformed timestamps sort first so a bad clock never hides a
row; query failures propagate so the GUI shows the error, never a half
workflow.

## Graph and gate board

State cards are elevated one level above the canvas, so the fill follows
the elevation tone with its shadow; the 2px border carries the category
(`InverseSurface` for todo/open, `Primary` for in-progress, `Success` for
done), and an actor line marks human states with the person icon and
automated ones with the terminal icon. The card is the `WorkflowStateCard`
project widget (`cards/workflow_state_card.glimmer.go`), stamped once
per state and offered as a node template by the graph wizard — tweak the
look there, not in the page. Stamping goes through the binding layer:
each state projects to a record row (`stateRow`) fed through the
`stateCardBindings` mapping, the same shape a dataset persists — edges,
spine, gates, and guards stay page-owned.

`Graph.DOT` exports Graphviz DOT for verification and future canvas
rendering (node shape follows `category`: box for open, doublecircle
for done terminals; edges labeled `name + roles text + [guard]`).
`GateBoard` lists `roles  from:to  "name"` in stable order: each edge
shows who may cross it — `anyone` for an empty list, otherwise the
entries with `kind:human` and `kind:plugin` rendered as `people` and
`plugins` (`people, plugins "Propose"`, `approver "Approve"`). The side
panel groups the same transitions by source state (`GroupedGates`,
doubled rows listed once) with verb-first rows —
`"Withdraw" → dismissed · people`, plus a `guarded` tag where a guard
constrains the move. Hiding the button (restrict) and blocking the write
(validate) both read the same guard: the board filters the kind's
transitions for display, the server checks the move and garnish writes it
as the signed-in user, and a denial surfaces the guard's message.

## Display policy

`SetGraph` stamps the stored rows directly — the workflow schema migration
retired the legacy `kind` column and its display mapping, so cards, spine,
and panel agree on `state_type` and `turn` with no normalization branch:
done and dropped states are human (nothing runs in them: person icon,
no handler picker), the entry state is human, and applied plus
fix_proposed are in-progress (primary border).
Computer states carry one `onEnter(string)` handler picker (a combobox, not
the binder); computer states also carry executor and model pickers, seeded
from the values the workflow already uses, saved through the same binding path.
A Level picker (a select combobox below the model picker, hidden on human
states) shows and saves the work level the state asks the scheduler for: "1"
to "4", or "Ticket's own level", which saves null and means the scheduler uses
the ticket's own level. A server without the `level` column still loads the
page: the fetch repeats without the field and every state reads as the
ticket's own level.
The side panel edits handler, guards, and supervision numbers
only — outcome routes live on the diagram edges (success/failure/crash
icons split among a computer state's outgoing moves, unrouted words shown
on its first move, drag an icon onto an edge to reroute) and the panel
preserves them verbatim on save.

## Badges and toolbar

Edge badges ride world-space edge frames (`graphs.EdgeWidget` with
`Clearance: edgeNodeGap`): the graph seats each frame from the live
route, keeping badge chrome `edgeNodeGap` world px clear of both
endpoint cards and earlier same-pair frames, so badges hold the same
gap relative to the card at every zoom and parallel moves queue without
a page-side stagger (all share `edgeGroupT`). Badges stay at their
resting density — Icon-variant, Small, `IconUnitSm` glyph, `edgeGroupGap`
row gap — and the diagram scales them; the page runs no per-frame badge
work in `Update` (only drop arming, the pending-fetch drain, and the
deferred fit). The grab halo around each group is transparent `edgeDropHaloPx`
world px and owns the drop wiring.

The toolbar carries `Space(4)` horizontal / `Space(2)` vertical padding
with a uniform `Space(2)` gap and centre cross-align: Title typography,
the kind box at `TextInputSizeSmall`, Refresh as an icon-only button
(`ButtonIcon` variant, `IconRefresh` glyph, plain "Refresh" tooltip, no
text label), and the status label with stretch and wrap. The Gates panel
ellipsizes single-line summaries (the guard move line) with the full
text on hover while wrapped captions stay wrapped, and carries no
min-size floor — it reads clean at 420 px wide.

## Moving tickets

A move is one write of `stateId` as the signed-in user, through the
kind's own update mutation (`app/bugfeed.Transition` sends `updateBugs`).
The client evaluates no edge and no guard: the server checks that the
edge exists, that its `roles` admit the caller and that the guard
passes, writes the TicketLog row either way, and its refusal message is
the error. A person fires the moves the edge's `roles` admit them to; a
plugin-only move cannot be fired by hand. See the mci side:
`plugins/mci/workflow-guards`.

## Requirements

```omni-table
query: table
table: requirements
columns: [title, origin, coverageState]
hierarchy: parentId
insertDefaults: {"component": "garnish/pages/workflow"}
filter: {"component": {"_in": ["garnish", "garnish/pages", "garnish/pages/workflow"]}}
```
