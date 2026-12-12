# Typed edits

Spoken commands are turned into a short list of typed edits. The canvas
applies the whole list as one undo step.

## Edit type

An `Edit` has an `Op` (`insert`, `set_variant`, `set_field`, `move`,
`delete`) plus the fields its op needs: `Node`, `Widget`, `Variant`,
`Field`, `Value`, `Parent`, `Index`, `Fields`.

## Ladder rules

1. Only what exists. An edit names a catalog widget, one of its variants,
   or one of its declared fields. Values decode through
   `catalog.DecodeFieldValue`. The raw `style` map, `hints`, `VariantName`
   and any undeclared `Props` key are never writable through an edit.
2. Nearest variant. After the list is applied, for every inserted or
   changed node, its variant becomes the variant whose overrides all equal
   the node's effective declared-field values, preferring the variant with
   the most overrides (ties keep the current variant, else first in
   `VariantsFor` order). The node then carries no own value that repeats
   that variant.
3. No one-off looks. If a changed node ends up carrying a new own value
   in its widget's `Style` group that no existing variant sets, the whole
   list is refused with `ErrNeedsVariant`.

## Contract

`Canvas.ApplyEdits` is all-or-nothing: on any error the document is
unchanged, no snapshot is recorded and `FireMutate` is not called. On
success one snapshot with the given label is recorded, changed widgets are
rebuilt, the canvas relays out, the last surviving changed node is
selected, and `FireMutate` runs once.

`Canvas.NodeAt(pos)` returns the topmost selectable node under `pos`
(structural wrappers are never returned).
