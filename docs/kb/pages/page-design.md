# garnish / pages / page design

The page-design loop is the user-facing half of the page model: a person
chats about the page they want, the chat becomes a brief, mci returns
three alternative pages, and the person picks one, pins what must stay,
answers the model's questions and approves. Everything the model
predicts is shown beside the brief that produced it, so a bad
alternative is explainable (its base page, its edit counts, its
coverage) rather than a black box. This view is NOT a plugin view:
plugin views are display-only by contract, and this view takes input
(picks, pins, answers, revised briefs).

<!-- Repo-side source for the server page garnish/pages/page-design.md.
     Edit HERE and push with kbupload. -->

## The loop

```
Chat (New design sheet) ──brief v3──▶  Designs ticket (kind "page", round 1)
                                  │ state review
                                  ▼
               alternatives bundle (3 × .glimmer.go + anatomy + summary + questions)
                                  │ state review
                                  ▼
               Tickets page, Designs detail: the page design view
               ┌───────────┬───────────┬───────────┐   questions panel (one single-select each)
               │  alt 1    │  alt 2    │  alt 3    │   pins (keep / remove / change-widget)
               │ thumbnail │ thumbnail │ thumbnail │   brief card (kind pick, region item chips)
               └───────────┴───────────┴───────────┘   Revise · Approve · Open in canvas
                                  │ Revise = {picked, pins, answers, revise}
                                  ▼
               round 2: retrieve-and-edit again, constrained by the pick and pins
                                  │ Approve
                                  ▼
               handoff: the picked alternative written into the project, opened in a canvas tab
```

The record of truth is the Designs ticket (kind `page`): the same
review → revise → next-round loop every Designs ticket shares. There is
no building step for pages — the model output already passes
`page-corpus check`, and Approve writes the picked `.glimmer.go` into
the project and opens it in a canvas tab. A later Revise reads the
newest person-authored comment; widget and card designs keep the Claude
path and the base view.

## Entering the view

A page design arrives as a Designs ticket (kind `page`) filed server-side
by mci. garnish opens the Designer on that design from its New design
chat tab or a designs-list click, or the Tickets page opens it from
the queue — it does not call `mci.page.generate` here. The chat the
designer keeps is the side panel's Chat tab (`cards.TicketChatPanel`); no
chat surface posts an `open_page_design` host action any more, since the
Assistant page that routed it is gone.

## The view

The Designer hosts this view for page designs and the
board view for widget and card designs; both share one overlay,
note box and revise/approve bar.

`cards.DesignTicketPanel` is the compiled view for ticket kind
`designs` (registered with `tickets.Register`): a page design with a
page-model bundle shows the page design view below; a widget or card
design with boards shows the board view (see [designs](designs.md)); every
other design shows the base fields and the comments pane as the base
view does today. `cards.PageDesignView` is the view itself, composition from
catalog widgets only, geometry from `Space` multiples, no dead controls
(absent, never greyed):

- **Header** — design name, round, state, timing (brief seconds, model
  seconds).
- **Alternatives strip** — the three alternatives as thumbnails with,
  under each, the base page, the base kind, kept / deleted / inserted
  counts and coverage; clicking one makes it the picked alternative.
- **Picked alternative** — the live materialised tree (display-only
  input except selection). The tree is filled with preview data
  (`core.PreviewTree`: charts draw series, tables show rows) and hosted
  at the overlay's width and its own natural height (`pageHost`): the
  page is measured at that width with unbounded height, so no Label is
  squeezed; the view sits in a scrolling column, so height is free.
  `pagedesign.PinNaturalHeights` first caps fill-height leaves (charts)
  at their natural height, because a leaf that answers Measure(MaxH)
  with MaxH makes the vertical layout shrink every sibling. A parse or
  materialise failure shows a one-line notice in the live host in place
  of the tree. The summary (counts, placeholders
  count, kind label "declared X, classified Y 0.81"). Placeholder
  texts are marked as placeholders.
- **Brief card** — the kind as a pick over the brief v3 kinds
  (prefilled with the brief's kind, the classified kind shown beside
  it), and per region (sections indented below it) a wrapping row of
  `inputs.Chip` (Deletable), one per heading, per field ("caption ·
  type"), per action, per list ("table · 5 columns · 10 rows") and per
  media kind present ("1 chart"); deleting a chip removes exactly that
  item. The brief is `pagedesign.Brief`, the brief v3 record; fields
  the card does not edit (data, nav, unknown keys, in regions and items
  too) round-trip verbatim, so an unedited Regenerate sends a brief
  equal to the one received. Add rule (region entry or "Add item", which
  targets the first region): text `<caption>: <type>` with a v3 field
  type adds a field; text whose first word is the first word of one of
  the region's actions ("View reports" beside "View all tickets") adds
  an action; anything else adds a heading. Regenerate →
  `mci.page.brief`. Not a gate: the alternatives are already shown.
- **Pins** — selecting a widget in the live tree (hit test on
  laid-out bounds → the anatomy node id the source carries) shows
  Keep / Remove / Change (Change opens a widget pick limited to the
  catalog widgets the page model may emit); pins appear as deletable
  `inputs.Chip`s in a wrapping row. The Pins title is absent while
  there are no pins.
- **Questions** — one single-select per bundle question with its
  options; the title is absent while there are none.
- **Status** — one `NotificationList`, visible and open only while it
  has a message (parse, materialise, send, revise, regenerate and
  approve failures), absent otherwise.
- **Actions** — a horizontal row at natural width: Revise (sends `{picked, pins, answers, revise}` with
  the revise text) → `mci.page.revise`; Approve → `mci.page.approve`;
  after handoff, Open in canvas → `OpenCanvasTab` on the written
  source. While a round runs, the view shows progress and the actions
  that cannot apply are absent.

## The contracts it reads

- The round bundle (`app/pagedesign`): `mci.page.generate`,
  `mci.page.bundle`, `mci.page.brief`, `mci.page.revise`,
  `mci.page.approve` over the shared `gql` plugin transport
  (`POST /plugin/<handler>` with the user's bearer); the bundle with
  per-alternative `source`, `anatomy`, `summary`, `kind_label`,
  `placeholders`, `provenance`, and `questions`; the feedback object
  `{picked, pins: [{id, action: keep|remove|change, widget?}], answers,
  revise}`.
- Rendering a served `.glimmer.go`: `goread.ParseSource`,
  `cards.Materialize`, the parse → materialise → mount pattern,
  thumbnails on the CPU rasteriser in the active theme (the
  page-render code path; never a subprocess): the whole page is
  rendered at 1280 wide and its natural height (capped at 1600) and
  scaled to 360×240 preserving aspect, letterboxed on
  `SurfaceDim` — never a crop; layout rects are in page
  coordinates. Cached per (ticket, round, alternative, theme). Pick
  buttons sit under their thumbnail at natural width.
- The mci service seam: `mci.page.*` handlers, the bundle with three
  alternatives, the per-project pool and the feedback log
  (`../mci/docs/kb/plugins/mci/page-model.md` on the mci side).

## Annotations

The picked alternative paints inside a glimmer `DrawOverlay`: variant
`Overlay` while the design is in review, `ReadOnly` in every later state
(`isReviewState`: `review`, `in-review`, empty). The tool group (Pen,
Arrow, Box, Erase, `pd-tools`) sits above the overlay and is present only
in review with no round running; otherwise the tools are absent, never
greyed, and no note box opens.

A note is written on its mark, exactly as on a board (see
[designs](designs.md), "Annotations on boards"): drawing a mark opens the
view's `AnnotationNote` in a popover anchored at the mark's badge, with
the focus in its input; clicking a mark opens its note; Save or Enter
stores it, Remove settles it, a click outside saves a non-empty text and
discards an empty new mark, Escape discards, Erase on a stored mark
removes it. The right-hand strip's `Notes` tab lists the page design's open
notes while its design tab is active (see [designs](designs.md),
"Annotations on boards"): each row names the mark number, the note's text
("No text yet" when empty) and where — the widget id for a widget note,
"Whole preview" for a preview note — in alternative order then mark order,
with a count badge of the open notes on the tab, none at zero. Activating a
row selects that alternative and opens its mark's note box. The tab only
lists and jumps: there is no scope chip, Open / All filter, composer or
Resolve button, and a note is still written on its mark.

Notes are stored with their widget scope; the page model does not act on
them (the revise text carries the instruction):

- A drawn stroke's normalised points map through the overlay's
  `ContentRect()` to the live tree's laid-out bounds, collecting the
  anatomy ids of the leaf widgets under it: for Pen and Arrow the widgets
  under the stroke's points, for Box the widgets inside or crossing the
  box. Exactly one hit gives scope `widget` + that id; otherwise the
  scope is `preview` + the alternative. The note box's caption names it:
  "Note N · <widget id>" or "Note N · whole preview".
- Save writes one ticket comment (`createTicketComments`) and one
  `TicketCommentAnchors` row beside it: `kind` (preview / widget), `alt`,
  `target`, the stroke (tool, mark and normalised points, encoded in one
  column) and the space-separated `widget_ids`. An edited note updates
  the comment's body (`updateTicketComments`).
- Remove sets the comment's `resolution` to resolved; the mark leaves the
  overlay at once, and returns with a status message if the call fails.
  Reopening (or switching alternatives) restores each alternative's open
  notes' marks from the stored comments with `SetStrokes`.

The page view's Revise is unchanged: it sends the picked alternative,
pins, answers and the revise text, not the notes.

## Tests

- The fixture is a real generation (`cards/testdata/pagedesign_real`:
  three alternatives of the dashboard brief plus its brief v3), loaded
  by `realBundle`.
- View goldens (CPU rasteriser, light and dark) for that bundle in
  review: alternatives strip, picked live tree, brief card, one pin,
  one question. They compare with a tolerance (at most 32 pixels
  differing by more than 4/255 per channel) so Windows and Linux agree;
  `-update` rewrites them.
- Behaviour tests with a fake client: picking alternative 2 then Revise
  sends `picked: alt2` with the pins and answers; Change sends the
  chosen widget; Regenerate sends the edited brief; Approve then Open
  in canvas opens the written path; a widget design still renders the
  base view.
- Note box tests (`cards/page_design_annotate_test.go`): a mark over one
  widget opens the box and Save posts widget scope with the stroke; a box
  over three widgets posts preview scope; closing with text saves,
  closing empty or Escape discards and posts nothing; a stored note's
  text shows, an edit calls `UpdateAnnotation`, unchanged text calls
  nothing; Remove and Erase resolve and take the mark off, a failed
  remove restores it with a status; outside review no box opens and the
  tools are absent; reopening restores open notes' marks and switching
  alternatives shows that alternative's only; no `pd-annotate*` id
  exists; the anchor input columns, parsing and stroke restore.
