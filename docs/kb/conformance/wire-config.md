# wire-config: constant configuration belongs in Build()

The `wire-config` conformance rule keeps constant widget configuration
visible to the designer: a value the author could write in `Build()` as it
stands belongs in the designer-owned `.glimmer.go` `Build()`, not in a
hand-written `wire()`.

The screens declare their tree in `*.glimmer.go` and then, in a `wire()`
called from the constructor, set more configuration on widgets they look up
by id. The existing wiring rules cannot see this: `dual-wiring` needs the
same signal subscribed in both places, and `hand-wiring` reads only
`Subscribe*` calls in `pages/` files (so nothing under `cards/`, where the
screens live).

## Configuration versus behaviour

There is a checkable line between legitimate `wire()` behaviour and
configuration that belongs in the file:

- **Configuration** is a value the author could write in `Build()` as it
  stands: a call `<widget>.Set<Name>(args)` or an assignment
  `<widget>.<Field> = value` where every argument is a compile-time
  constant (a literal, a literal composite such as `[]string{"a","b"}` or
  `[]inputs.ComboBox{{Value: "x", Label: "X"}}`, `true`/`false`/`nil`, an
  exported enum constant such as `inputs.SelectionMulti`), executed once at
  construction. `cb.SetValue("member")`, `d.MaxLength = 200` and
  `cb.SetOptions([]string{...})` are configuration: the designer should
  show and edit them, or at worst carry them as an unknown call inside
  `Build()`, which already round-trips.
- **Behaviour or state** is anything else: a function literal
  (`SetValidator(func...)`, `CellDropdownFor = func...`, `OnClick`), a
  value that refers to the page receiver (`Mutator = memberMutator{p}`), a
  call result, a run-time variable, or any statement inside an event
  handler (a handler's `SetText("")` resets state, it does not configure).
  These legitimately live in Go, and whether the wire grammar should one
  day express them is the owner's call, not this rule's.

A statement moved into `Build()` that the catalog does not model is carried
verbatim and reported by `glimmer-roundtrip --explain`, which is correct:
the catalog gap becomes visible instead of hiding in `wire()`. (See
[A designer save loses nothing](../conventions.md#a-designer-save-loses-nothing).)

## The carve-out

`SetMinSize`, `SetMaxSize` and `SetPreferredSize` in `wire()` are not
gated: the designer exposes only a Fixed size and a Stretch weight, so
there is no `Build()` declaration those calls could move to. This keeps an
earlier decision recorded in glimmer's `build_hygiene_conformance_test.go`
header. `Subscribe*` (wiring, not configuration) and `SetSource` (data, not
a constant) are likewise never flagged.

## Gate

The rule is Advisory with a shrink-only backlog: existing pages carry such
calls and are converted over time.

`conformance/wireconfig_backlog.go` holds the shrink-only `file → count`
map of constant-configuration sites
(`TestWireConfigBacklogShrinkOnly` logs an entry whose file now configures
less so it gets pruned, and fails for an entry whose file is gone).
CheckWireConfig blocks constant configuration in any file not listed there,
and in a listed file whose count rose past its entry; at or under the entry
it stays advisory — that is pre-existing debt being converted. Never add an
entry: move the configuration into the `.glimmer.go` `Build()` instead.

Scope is Consumer-tier files in a directory that holds at least one
`.glimmer.go`; the construction-time functions are `New<T>` plus the
`T`/`*T` methods it calls, transitively, never descending into a func
literal. Tracked reference screens under `cards/refscreens/` are scanned and
listed by exact counts like any other file. A line carrying `// conformance:ignore wire-config <reason>` (on
the line or above) is skipped.
