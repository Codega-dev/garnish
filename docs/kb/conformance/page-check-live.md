# Page check live mode: judging the compiled page with its real rows

`CheckDocument` materializes a `.glimmer.go` file, fills data widgets with
representative sample rows (`core.PreviewTree`), lays the tree out and walks
it. Three defects let real page problems through unreported:

1. **Kanban card titles clipped mid-word.** On a compiled issue board, card
   headlines held 205-313px of text in 184px boxes, and the page check said
   nothing. `CheckTextTruncation` skips any child whose id starts with
   `<parent id>.` — the page author's own chrome is the widget's to judge,
   not the page's. But a Kanban names its lanes and tiles
   `<kanban id>.card.<column>.<key>`, so every tile label of every Kanban
   (and every Tree preview row, NotificationList part, ...) read as own
   chrome and was skipped. That exemption exists for designer placeholder
   rows; it is wrong for a page built with real data.
2. **The page checks never see real data.** `CheckGlimmerFile` parses the
   file, materializes the document and fills data widgets with placeholders.
   A bound table or Kanban gets placeholder rows, not the page's own
   `SetSource` rows (`bindData()` is a carried call, never executed in the
   designer path). The compiled page (`NewX()`) was never checked by
   anything unless a page's own test did it by hand.
3. **Hidden tabs are never checked.** `TabView.Children()` returns the tab
   rail and the stack, whose visible child is the active tab only. A page
   with seven tabs passed with six of them never judged.

## CheckWidget

`pagecheck.CheckWidget(root, name, w, h)` judges a compiled widget: no
materialize, no `PreviewTree` — the widget was built by its own constructor
with its data bound. It lays the tree out at `w`×`h` exactly as
`CheckDocument` does, then runs the same checks through the shared
`checkTree(..., live=true)`. `name` is used as the finding's `File` (the
`.glimmer.go` path of the page, so `wiredIDs(name)` can read the sibling).
`CheckDocument` behaviour is unchanged: it calls the same `checkTree` with
`live=false`.

A page test calls it with the widget its constructor returns:

```go
findings := pagecheck.CheckWidget(NewX(), "x.glimmer.go", pagecheck.DefaultPageW, pagecheck.DefaultPageH)
```

## The own-part rule, by mode

`visitManaged` gained a switch (`visitManagedOpt`): in live mode the
text-truncation check judges own parts too (`skipOwnParts=false`), so the
tile headlines a compiled page actually paints are judged. Document mode
keeps skipping them: the same labels are designer placeholder rows there.

`empty-container` and `unbound-view` judge a built widget by what it
carries, not by a lookup in a Go file: the sibling `FindByID` excuse is
retired in live mode. A `*inputs.Container` with no visible child, and a
collection (`*inputs.Tree` with no source and no root, `*inputs.ComboBox`
with no source and no options), is reported unless one of these holds: it
is hidden (its own `Base().IsVisible()` is false or an ancestor's is); it
has a data source (`Container.Source() != nil`, `Tree.Source() != nil`,
`ComboBox.HasSource()`); it is one of its parent's own parts (`ownPart`,
unchanged); for a collection only, its id contains `{` (unchanged). Only
the widget's own parts stay exempt the way text-truncation changed with
the mode; the managed-subtree excuse fed by `wiredIDs` is never consulted
in live mode. In the document tier a file with a live builder is judged
once, on the built widget — `checkTree` skips these two checks for it —
while a file with no live builder keeps the document behaviour (the
`FindByID` excuse remains, plus the hidden and source-bound skips).

## How states work

`checkTree` runs the whole check list once per UI state (`states.go`):
first the current state, then every non-active `TabView` tab that is
neither the active one nor a spacer/action pseudo-tab (`tv.Select(i)`,
relaid out, judged), then every collapsed `*inputs.Accordion` section
(`SetExpanded(true)`, relaid out, judged). The walk reaches hidden pages
through `AllChildren` where the widget provides it, falling back to
`Children`. One `TabView` varies at a time — never a cartesian product —
and each tab's original selection (and each section's collapsed state) is
restored with a relayout before moving on, so the tree ends where it
started.

A finding from a non-default state carries a ` (tab "<label>")` suffix on
its message, where the label is the header button's text. A finding whose
`Rule` and `Message` equal one already collected (an identical widget
judged reachable in several states) is reported once.

Out of scope: text that a widget paints itself (a Tree cell, a Button
label) is invisible to a Label-based check. Judging painted text needs a
text-recording surface in glimmer — a design decision, not attempted here.
