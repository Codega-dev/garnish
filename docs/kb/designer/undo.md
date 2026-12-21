# Designer undo

How the garnish **designer canvas** makes every edit undoable: one coarse
snapshot per mutation, a single funnel every mutation site goes through,
and a saved-baseline comparison for the dirty badge.

This page is the contract. The mechanics it builds on — `undo.History`
(`Apply` captures the inverse before mutating, a fresh edit clears redo,
nil-receiver safe) — live in glimmer and are documented there. The
editor's per-author stacks are a different system with different rules;
nothing here applies to them.

## The funnel in one line

Every canvas mutation records exactly one undo step, and a mutation that
fails records none: clone the document **before** mutating, then
`RecordSnapshot(pre)` **after** the mutation lands (and before
`FireMutate`). The two helpers in `widgets/canvas.go` are the only way
entries reach the timeline:

- `beginMutation(label...)` — captures pre-state up front, for mutations
  that cannot fail once validated (`RenameNode`).
- `RecordSnapshot(pre, label...)` — pushes a caller-cloned pre-state,
  for in-place `node.Props` edits and fallible operations (drop,
  move, duplicate, convert, delete, resize, tree add/remove, wire edits).

`OpReplaceTree` (`app/models/ops.go`) is the single Op type: `Snap` is the
pre-state to restore, `Source` the live document the redo entry is read
from, `Restore` the canvas callback that reseats the document and
rebuilds the tree. Coarse by design — snapshots are cheap (the
`.glimmer.go` round-trip is already the save path), and per-mutation Ops
buy nothing until real-time collab. The fine-grained ops in the same
file are unused; spoken edits go through `Canvas.ApplyEdits`, which records
one snapshot per list.

## Rules that have bitten before

- **Push after success.** `beginMutation` before a fallible
  `InsertChild` / `moveNode` / `instantiate` leaks a no-op entry that
  restores identical state. Clone first, mutate, then record.
- **Moves are atomic.** `moveNode` verifies the destination exists before
  removing anything, and restores the subtree on a failed insert — a
  rejected move must neither lose the node nor push a step.
- **Resize pushes on first delta.** Pressing a handle captures nothing; the
  pre-drag snapshot lands on the first actual movement, and the single
  step is recorded at release. A press without movement is not an edit.
- **Wire callbacks carry pre-state.** The connector mutates first and
  notifies after, so `OnWireRemoved` / `OnWireEdited` receive a deep copy
  of the pre-mutation wire list; the shell rebuilds the pre-document from
  it. Snapshotting the live document in the handler records post-state
  and makes Undo a no-op.
- **Inspector edits collapse to one step.** `refreshInspector` arms a
  baseline; the first inspector edit consumes it via `RecordSnapshot` and
  disarms. `Designer.Undo` / `Redo` refresh the inspector and disarm, so
  the panel never edits against a stale baseline.
- **Dirty is a baseline compare, not a latch.** `MarkSaved` records the
  saved snapshot; `applySnapshot` recomputes dirty against it. Undoing
  back to the saved state reads clean, and `PreviewPath` skips the
  tempfile. History survives a save — Undo past it flips dirty back on.
- **`Reset` preserves undo; `Load` clears it.** Internal rebuilds (drop,
  move, undo itself) re-pass the live document, so entries stay valid.
  Swapping a different document in (`Load`) clears the timeline and opens
  clean — pre-swap snapshots close over the old document.
- **Labels are optional but threaded.** Major steps record one (`Move
  widget`, `Delete widget`, `Add widget`, `Edit wires`, …); the generic
  fallback is `Edit document`. Nothing reports the label any more: a
  successful `Designer.Undo` / `Redo` sends the shell no text — the
  canvas is its own report — and only a no-op reaches the shell, as an
  `Info` toast (`Nothing to undo.` / `Nothing to redo.`).

## Shortcuts

`Ctrl+Z` / `Ctrl+Shift+Z` / `Ctrl+Y` reach the canvas when nothing with
its own history has focus (a file editor with history keeps the key; an
empty canvas-embedded editor bubbles it). The root shortcut routes to
`edit.undo` / `edit.redo`, or to the theme stack when the Theme page is
active. The editor keymap runs first — focus decides, not location.

## Requirements

```omni-table
query: table
table: requirements
columns: [title, origin, coverageState]
hierarchy: parentId
insertDefaults: {"component": "garnish/designer/undo"}
filter: {"component": {"_in": ["garnish", "garnish/designer", "garnish/designer/undo"]}}
```
