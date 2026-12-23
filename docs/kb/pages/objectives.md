# garnish / pages / objectives

The Objectives page shows one card per live Objective, missed targets
first: a container bound to the `objectives` table, stamping an item
template per row. Each card names the objective against its target,
carries the objective's children and a chart of its samples with the
target drawn as a goal line; clicking a card opens that objective's
ticket.

<!-- Repo-side source for the server page garnish/pages/objectives.md.
     Edit HERE and push with kbupload (root docs/kb/pages, dest prefix
     "garnish/pages"); the server copy is replaced wholesale on upload. -->

## Data

The page queries the Objective ticket kind (`objectives`), whose samples
live in the `objectiveSamplesSeries` series. The card columns are the
kind's columns — title, description, metric, target, direction, span,
current — plus the workflow state for the missed-first ordering. With
no Objective kind converged the page reads as empty rather than an
error; the empty card names the kind to converge.

## Loading, errors and changes

Every objective loads: the page requests pages of 100 until one comes back
short, one load at a time (the source keeps a single paging cursor), and
the cards appear missed, active, met once the last page lands. A failed
load shows the error state declared in the page — "Objectives could not be
loaded" with a Retry button that loads again — and never the empty state:
"No objectives yet" appears only after a successful load with zero rows,
and a later successful load hides the error. Until a load finishes neither
state shows.

The page follows the source's change notification, so created, changed and
removed objectives show without reopening it. Changes coalesce: a change
arriving while a load runs abandons that load, and one refresh from the top
starts on the next frame however many changes arrived. The change
subscription (the source's watch) runs under a context that is cancelled,
and polling stops, when the page is unmounted.

## Item template

One card per row: the headline names the objective, a value label reads
current against target, a children label counts the ticket's subtree,
a chart binds the objective's samples with a goal line at the target,
and a Flow chart (the chart's Sankey mark) shows the tracked population's
flow over the ticket funnel: one pillar per workflow state in the
declared order, a ribbon per in-window move, exits one column past the
stage they leave, and a backward move returned along a lane above the
band in the Reopened colour. Pillar height is the largest of the state's
inventory, inflow and outflow; a stage nothing moved through stays as a
hairline, and terminal stock with no exit in the window settles in a
final column. The chart takes stages in the order the funnel frame
arrives, so the source sends them in workflow order.
The card border follows the workflow state. Template widgets
name their fields by id so generation and the inspector can map them
without guessing. The `ObjectiveCard` project widget is that template:
`objective-value`, `objective-children`, `objective-samples` (the live
chart swaps in under the last id; the card chrome wraps all four at
runtime), `objective-funnel` (the bugs funnel beside it).

## Open ticket

A card click hands the row's key — not the payload — to the ticket
surface, the same route the bugs page uses for its rows.

A ticket serving two Objectives is filed under one and carries a `part_of`
link to the other; roll-ups count containment only.

## Requirements

```omni-table
query: table
table: requirements
columns: [title, origin, coverageState]
hierarchy: parentId
insertDefaults: {"component": "garnish/pages/objectives"}
filter: {"component": {"_in": ["garnish", "garnish/pages", "garnish/pages/objectives"]}}
```
