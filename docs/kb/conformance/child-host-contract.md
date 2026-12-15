# child-host-contract

A widget that overrides `AddChild` must also declare `InsertChild`,
`RemoveChild` and `HonorsChildIndex`, never leaving them to the promoted
`core.BaseWidget` versions (`child-host-contract`).

**Severity:** Blocking.

**Scope:** `glimmer/...`, `garnish/...`.

**Check:** `conformance:CheckChildHostContract` in [childhost.go](../../../conformance/childhost.go).

## Why

A widget that overrides only `AddChild` still answers the other three through
the promoted `core.BaseWidget` methods, which read and write a child list the
container never lays out or draws, so an `InsertChild` or `RemoveChild` aimed
at it is silently swallowed. This is the bug class behind "I dragged a widget
into it and nothing happened": a Dialog routed `AddChild` to its internal body
but not `RemoveChild`, so the drag preview stayed in the body forever, and not
`InsertChild`, so an indexed drop vanished.

## What the check flags

- A pointer-receiver type that declares `AddChild` with a non-empty body and
  does not declare one of `InsertChild`, `RemoveChild` or `HonorsChildIndex`
  in the same package directory: one finding per missing method, at the
  `AddChild` declaration.

## Fixing a finding

Route all of `AddChild`, `InsertChild` and `RemoveChild` to the same slots and
declare `HonorsChildIndex` (see `core.ChildHost`). Appending on an insert is
fine; say so by returning false from `HonorsChildIndex`.

## Exemptions

- The check does not honour the line directive `// conformance:ignore`.
- The only exemption is the file-level list, and this rule has no entry in
  it: none.
- The list only shrinks: a new entry is never added.
- The check skips `core.BaseWidget` itself (`childHostBaseExempt`), the
  promoted implementation every widget inherits, and any type whose `AddChild`
  body is empty: that type refuses children and is not a `core.ChildHost`.
