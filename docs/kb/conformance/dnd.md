# dnd-contract / dnd-dead-target: every drop target is complete and reachable

Two conformance rules keep a new widget from half-implementing drag-and-drop
(the bug class behind "the drop does nothing", "it landed somewhere
invisible", and "this tab cannot be dragged anywhere"). Both live in
`conformance/dnd.go`; both are covered by the RL-weight bijection
(`TestRLWeightsCoverEveryRule`) and the rule-name declaration test
(`TestRuleNamesAreDeclaredOnce`).

## dnd-contract (Blocking): the five methods ride together, with proof

A type declaring **any** of `AcceptedTypes` / `OnDragEnter` / `OnDragOver` /
`OnDragLeave` / `OnDrop` must declare **all five** — a type with four of the
five compiles and is simply never routed to by the controller, so the drop
silently does nothing with no error anywhere. On top of completeness, the
type must carry the compile-time proof beside it:

- `var _ dnd.DropTarget = (*T)(nil)` when it declares the drop method set,
- `var _ dnd.DragSource = (*T)(nil)` when it declares `StartDrag`,
- `var _ dnd.DragHoverObserver = (*T)(nil)` when it declares `OnDragHover`.

Without the proof line a method rename silently drops the type out of the
contract and only a human reading the method set notices.

Scope: every glimmer widget package (Framework tier) and garnish's own
`widgets/` package. App compositions (`cards/`, `pages/`) wire their drag
plumbing through constructors and callbacks rather than the catalog widget
contract, so they are out of this rule's writ.

## dnd-dead-target (Advisory): every accepted MIME has a producer

Every MIME literal returned from an `AcceptedTypes` body (or passed to
`NewDropTarget`) must appear in a `Payload{Type: …}` literal, a
`NewDraggable` call, or a `const` the two share, somewhere in the scanned
roots. The shape it catches is the dead drop target: `DockGroup` implemented
`DropTarget` for `DockPanelMime` while nothing produced that payload, so the
target could never fire. Resolution is const-aware (an accepted const is
alive when its name or its value is produced; the `OutcomeMimeBase` /
`OutcomeMime(state)` family is alive through its shared stem); dynamic
acceptances (`return d.mimes`) are skipped, not flagged.

## Gate

`dnd-contract` is Blocking with RL weight 0.15 — the AST reads the method
set exactly, like `child-host`, and the bug it catches is silent at runtime.
`dnd-dead-target` is Advisory with RL weight 0.0 — a cross-package flow
reading precise enough to gate CI, but heuristic enough to stay out of the
reward. Unit tests in `conformance/dnd_test.go` cover the shapes: a
four-method target is flagged, a complete proved target is clean, a bare
`StartDrag` needs the `DragSource` proof, an unproduced MIME is flagged
advisory. Exemption key for both rules: the repo-relative file path (an
exempted file is skipped wholesale); `TestExemptionsAreNotStale` fails on an
entry the rule no longer fires on, so exemptions cannot outlive the work.
