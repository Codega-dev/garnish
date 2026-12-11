# Connect tab (SignalConnector) — visual verification

Each section pairs a PNG in `shots/` with the state the scene claims to
demonstrate. Skim every section and flag any whose **Expect** does not
match the rendered image. Scenes are produced by `cmd/widget-shots`
(`buildConnect("<state>")`); each scene constructs an isolated
`SignalConnector`, primes its `Document` with the relevant wires and a
synthesized list of page handlers, then calls `SetSource` to populate the
tree.

The connector renders a single-column tree:

- **Signal row** (parent): one per signal the source widget exposes
  (e.g. `Clicked`, `Deleted`). Expanded by default.
- **Handler row** (child): one per wire targeting that signal. The
  method-call signature is composed inline — `recvID.method(` then the
  typed inputs spliced in at each parameter position, then `)`. The
  per-row delete affordance is the Tree's built-in hover-revealed trash
  icon (`Tree.Deletable=true` + `OnDelete` → `wireKeyByNode` lookup),
  so it inherits the dense 16px sizing and the M3 state-layer treatment
  for free. Signal rows and Add-handler rows opt out via
  `TreeNode.NoDelete`.
- **Add-handler row** (child): a `ComboBox` styled with the
  `TextInputBare` variant and `TextInputSizeSmall` so it reads as a
  quiet inline affordance ("Add handler…" placeholder + trailing
  dropdown chevron). Selecting an entry appends a new wire and
  refreshes the tree.

Page handlers in these scenes are synthesized in the shot builder rather
than scanned from sibling `.go` files so the snapshots don't depend on
the host project's source layout.

## Empty state

### garnish-connect-empty

![garnish-connect-empty](shots/garnish-connect-empty.png)

**Config:** Source = `Button (btn1)`. No wires in the document. Page
handlers offer `HandleClick()`, `SetColor(color.RGBA)`,
`SetErrorCount(int)`, `TwoArgs(int, bool)`.

**Expect:** A single `Clicked` signal row, expanded, with one
bare-variant ComboBox underneath showing "Add handler…" and a
trailing `⌄` chevron. No handler rows. No outline or fill at rest
(TextInputBare); clicking the row opens the dropdown of compatible
targets.

## Single wire, by arg type

### garnish-connect-noargs

![garnish-connect-noargs](shots/garnish-connect-noargs.png)

**Config:** Source = `Button (btn1)`. One wire:
`Clicked → designer.HandleClick`. `HandleClick` has no parameters, so
the wire has no `Args`.

**Expect:** One handler row under `Clicked`: the text
`designer.HandleClick()` (parens flush against the method name, no
inputs). No delete icon visible — the Tree's trailing trash icon is
hover-revealed; see `garnish-connect-mixed-hover` for the hover state.
The bare "Add handler…" combo sits below the handler row.

### garnish-connect-color

![garnish-connect-color](shots/garnish-connect-color.png)

**Config:** Source = `Button (btn1)`. One wire:
`Clicked → designer.SetColor`, `Args = [{color.RGBA, "#3b82f6ff"}]`.

**Expect:** One handler row reading `designer.SetColor(` then a 20×20
square filled-blue color swatch then `)`, no delete icon visible (hover-only). The
swatch is the editable affordance — clicking it should open the color
picker (not exercised in the screenshot).

### garnish-connect-int

![garnish-connect-int](shots/garnish-connect-int.png)

**Config:** Source = `Button (btn1)`. One wire:
`Clicked → designer.SetErrorCount`, `Args = [{int, 5}]`.

**Expect:** One handler row reading `designer.SetErrorCount(` then a
compact (Small-size, `Digits=2`) `NumberInput` showing `5` with `▲▼`
spinners then `)`, no delete icon visible (hover-only). The NumberInput is sized
down via `TextInputSizeSmall` so the row height stays close to a
no-args row; `Digits=2` floors the base width.

### garnish-connect-twoargs

![garnish-connect-twoargs](shots/garnish-connect-twoargs.png)

**Config:** Source = `Button (btn1)`. One wire:
`Clicked → designer.TwoArgs`, `Args = [{int, 7}, {bool, true}]`.

**Expect:** One handler row reading `designer.TwoArgs(` then a
compact NumberInput at `7`, then a `,`, then a checked checkbox
indicator (no reserved label gap), then `)`. No delete icon visible
(hover-only). The comma sits symmetrically between the two inputs —
the SelectableList fix in glimmer skips the indicator→label gap when
options are empty, so the checkbox is flush against its neighbours.

## Multiple wires under one signal

### garnish-connect-mixed

![garnish-connect-mixed](shots/garnish-connect-mixed.png)

**Config:** Source = `Button (btn1)`. Three wires on `Clicked`:
`HandleClick()`, `SetColor(#10b981ff)` (green), `TwoArgs(42, false)`.

**Expect:** Three handler rows under `Clicked`, in document order:
HandleClick (no-args), SetColor (20×20 green swatch), TwoArgs
(compact NumberInput `42`, comma, unchecked checkbox). No delete
icons visible (no row hovered in this snapshot). The bare
"Add handler…" combo sits below all three handler rows.

### garnish-connect-mixed-hover

![garnish-connect-mixed-hover](shots/garnish-connect-mixed-hover.png)

**Config:** Same as `garnish-connect-mixed`, with the SetColor row's
hover state forced via `Tree.SetHot` so the snapshot can show the
hover-revealed delete affordance.

**Expect:** SetColor row paints a hover state-layer overlay (subtle
lighter fill) AND a small 16×16 trash icon appears at the row's right
edge — the Tree's built-in `Deletable=true` affordance, themed flat
and dense. No icon on the other rows. Clicking the trash icon (or
pressing Delete with the row selected) fires `Tree.OnDelete` →
`SignalConnector.onTreeNodeDeleted` → `wireKeyByNode` lookup → wire
removal + refresh.

## Multiple signals on the source

### garnish-connect-multisig

![garnish-connect-multisig](shots/garnish-connect-multisig.png)

**Config:** Source = `Chip (chip1)` (which exposes both `Clicked` and
`Deleted`). Two wires: `Clicked → designer.HandleClick()`,
`Deleted → designer.SetErrorCount(1)`.

**Expect:** Two top-level signal rows, both expanded:
`Clicked` then `Deleted`. Each holds its single wired handler row
followed by a bare "Add handler…" combo (one combo per signal —
picking a handler in one only adds a wire under that signal).

## Multi-arg handlers with signal-payload routing

When the handler takes more than one parameter, each slot is either a
constant the user types in or a signal payload threaded in at dispatch
time. Slots whose type matches one of the signal's payload types render
a **select box** (a ComboBox with a visible `⌄` chevron) instead of a
plain constant input:

- The options are `arg0`, `arg1`, … — one per signal-param index whose
  type matches this slot — followed by a trailing `Other…` entry.
- Picking `argN` binds the slot to that signal payload; the select shows
  `argN` and no constant editor renders.
- Picking `Other…` reverts the slot to a typed constant: the select
  shows `Other…` and the same inline editor used for non-signal slots
  appears beside it, pre-filled with the slot's value.

Each slot binds independently — picking `arg0` for two different slots is
allowed (both read the same payload). Slots whose type matches no signal
payload render only the constant editor (no select box). A nullary signal
(no payload) renders no select boxes at all because there's nothing to
route.

The method-call scaffolding — the `recv.Method(` prefix, the `,`
separators, and the closing `)` — is rigid (never shrinks), so the call
signature stays fully legible even when the arg editors are wider than
the row; the editors absorb any overflow instead.

### garnish-connect-2arg-int-into-int-bool

![garnish-connect-2arg-int-into-int-bool](shots/garnish-connect-2arg-int-into-int-bool.png)

**Config:** Source = `ButtonGroup (sw1)` (`Changed(int)` signal). One
wire: `Changed → designer.HandleStateAt(int, bool)`. The `int` slot has
`FromSignal=true`; the `bool` slot is a constant (`true`).

**Expect:** `designer.HandleStateAt(` `[arg0 ⌄]` `,` `[☑]` `)`.
The int slot renders a select box showing `arg0` — it receives the sole
`int` payload. The bool slot has no select (its type doesn't match the
signal's `int`), so it renders the constant checkbox.
Generated code:
`sw1.SubscribeChanged(func(v int) { designer.HandleStateAt(v, true) })`.

### garnish-connect-2arg-pick-slot0

![garnish-connect-2arg-pick-slot0](shots/garnish-connect-2arg-pick-slot0.png)

**Config:** Source = `ButtonGroup (sw1)`. One wire:
`Changed → designer.HandleCellEdit(int, int, string)`. Slot 0 has
`FromSignal=true`; slot 1 is a constant `0` number.

**Expect:** `designer.HandleCellEdit(` `[arg0 ⌄]` `,` `[Other… ⌄]`
`[0]` `,` `[text "edited"]` `)`. Both int slots render a select box.
Slot 0 reads `arg0` (the payload); slot 1 is on `Other…`, so its
constant number renders beside the select. Picking `arg0` in the slot-1
box would bind it too; picking `Other…` in slot 0 reverts it to a
constant.

### garnish-connect-2arg-pick-slot1

![garnish-connect-2arg-pick-slot1](shots/garnish-connect-2arg-pick-slot1.png)

**Config:** Same handler with the payload bound to slot 1 instead.
Slot 0 is a constant `3` number; slot 1 has `FromSignal=true`.

**Expect:** `designer.HandleCellEdit(` `[Other… ⌄]` `[3]` `,`
`[arg0 ⌄]` `,` `[text "edited"]` `)`. The select-box value moved to the
other slot. Generated
code: `sw1.SubscribeChanged(func(v int) { designer.HandleCellEdit(3, v, "edited") })`.

### garnish-connect-2sig-into-3arg

![garnish-connect-2sig-into-3arg](shots/garnish-connect-2sig-into-3arg.png)

**Config:** Source = `DataGrid (grid1)` exposing `CellEdited(int, int)`
and `Selected(int, int)` — both 2-payload signals (synthetic catalog
overlay; the upstream glimmer catalog will grow these once multi-payload
`Publisher` lands). Wire:
`CellEdited → designer.HandleCellEdit(int, int, string)`.
Slot 0 reads `arg0` (the row payload), slot 1 reads `arg1` (the col
payload), slot 2 is the constant string `"edited"`.

**Expect:** Signal row header reads `CellEdited(int, int)` — multi-
payload types are joined with `, ` inside the parens.
`designer.HandleCellEdit(` `[arg0 ⌄]` `,` `[arg1 ⌄]` `,`
`[text "edited"]` `)`. Both int slots can read either payload, so each
select box lists `arg0`, `arg1`, `Other…`; slot 0 is on `arg0`, slot 1
on `arg1`. The string slot matches no payload, so it renders the plain
text constant. Generated code:
`grid1.SubscribeCellEdited(func(v0 int, v1 int) { designer.HandleCellEdit(v0, v1, "edited") })`.

### garnish-connect-2sig-swapped

![garnish-connect-2sig-swapped](shots/garnish-connect-2sig-swapped.png)

**Config:** Same wire as the previous shot with the two select boxes
pointed at the opposite payloads: slot 0 reads `arg1`, slot 1 reads
`arg0`. Because each slot binds independently, this is just two
direct picks — no sibling is auto-demoted.

**Expect:** `designer.HandleCellEdit(` `[arg1 ⌄]` `,` `[arg0 ⌄]` `,`
`[text "edited"]` `)`. The select boxes read `arg1` / `arg0`. Generated
code:
`grid1.SubscribeCellEdited(func(v0 int, v1 int) { designer.HandleCellEdit(v1, v0, "edited") })` —
the closure params are still `v0, v1` in order, but the call passes
them to the method in the slot order the user chose.

### garnish-connect-2arg-allconst

![garnish-connect-2arg-allconst](shots/garnish-connect-2arg-allconst.png)

**Config:** Source = `Button (btn1)` (`Clicked` is nullary — no
payload). One wire: `Clicked → designer.HandleStateAt(7, true)`.

**Expect:** `designer.HandleStateAt(` `[7 ▲▼]` `,` `[☑]` `)`. No
select boxes render anywhere on the row because the signal has no
payload to thread — both slots are plain constant editors. Verifies the
select is suppressed in cases where there's nothing to pick.

## Known cosmetic issues

These are visible in the screenshots above; flag any others you notice
when reviewing.

- **NumberInput hard floor on width.** `Digits=2` is honoured but the
  field is still ~74 px wide — `numberFieldHPad=16` per side plus the
  28 px `numberAdornmentBoxW` for the ▼▲ column. Going narrower needs
  a Small-variant horizontal-padding override in glimmer.
- **NumberInput doesn't grow with value.** Measure returns
  `DigitsWidth()`, ignoring the actual text width. A 5-digit value in
  a `Digits=2` field clips/scrolls inside the inner TextInput rather
  than widening the field.

## Regenerating

```sh
go run ./cmd/widget-shots
```

Writes all shots (including the existing palette / inspector / DnD
scenes) into `docs/shots/`. The seven connect-tab scenes above are
the ones named `garnish-connect-*.png`.
