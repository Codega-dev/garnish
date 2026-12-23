# Field-level binding: columns to widget properties

Status: in progress (2026-12-15)

## Goal

Bind a record column to a widget *property* — `workflowStates.name` to an
Accordion's Title, `kind` through a function to its Icon — instead of only
to the widget's single primary input. The designer scenario that forces
this: a record scope sits on the Accordion itself, and there is no way to
feed its Title from the row.

The foundation is a three-list property model — **fields** (bindable
data), **features** (capability toggles), **style** (presentation) — that
grounds glimmer's existing variant doctrine
(`glimmer/docs/kb/variants-and-styles.md`) in the catalog structure
itself, so the inspector groups by list, variants validate by list, and
bindings address by list. Membership IS the kind: there is no marker to
forget, so no property drifts unclassified.

## Non-goals

- No tree-cell binding. `ColumnBinding` cells are a separate surface and a
  follow-up, not part of Phase 1.
- No write-back. Record bindings are read-only in Phase 1
  (`app/models/record.go:32-35`); this design feeds properties, it does
  not persist them.
- No variant churn: no existing variant pins data (verified: every
  `FieldOverride` in the wild pins a feature or a style), so validation
  changes nothing already shipped. (Bindings DID migrate: see Migration.)

## Doctrine (read first)

This design enforces `glimmer/docs/kb/variants-and-styles.md`; it invents
no new rule. The positions that matter:

- **Pinning test** (lines 86-90): a variant *locks* each listed field to its
  value — picking it forces the value. "No variant pins `Text = "hello"`:
  a look doesn't lock content."
- **Verdict table** (lines 108-115): colors/dims always style; content
  (`Text`, `Title`, `Body`, `Placeholder`, icon names, `Count`) always
  plain; behavior/state/data always plain. Judgment calls (look-affecting
  bool/enum/int/float) went in the `Style` list — the old `FieldSpec.Style`
  flag is removed, absorbed by membership (see Core types).
- **Structural variants sanctioned** (lines 136-141): a variant *may* pin plain
  structure/behavior when it names a shape — Stepper's `Horizontal` pins
  `Orientation`, Checkbox's `CheckboxTask` flips `StrikeOnComplete` — with
  minimality and a `Summary` that says so.
- **Pins have memory**: `ApplyVariant` never reverts what an earlier
  variant wrote (`glimmer/catalog/variant.go:230-232`). A pinned value
  lingers after its reason is gone — tolerable for paint and structure,
  poison for per-row data. Sticky must never own fluid.

What the doctrine lacks, and this design adds: structural kind
(today every property sits in one list — `RegisterVariant` validates
field *existence*, never *kind*), and any statement about bindings (they
postdate it). Three lists are the structural form of the verdict table
plus the structural exception: validation can refuse a `Fields` member
while allowing `Features`, which tells pinnable `Orientation` apart from
never-pinnable `Title` with no marker to forget.

## Evidence

- Emit resolves only the primary input: `in := e.Inputs[0]` in both
  `emitRecordApply` (`app/models/datasetio/bindrecord.go:299`) and
  `emitItemUpdater` (`app/models/datasetio/bind.go:570`). `Target` names a
  widget; the property is implicit and always the first input.
- A scope cannot field-bind itself: `enclosingRecordScope` walks ancestors
  only (`pages/inspector_record.go:644`), and the model invariant demands
  field targets be *descendants* of the scope
  (`app/models/record.go:22`). A scope-root Accordion is structurally
  ineligible to feed its own Title.
- The Field table mixed kinds: `Accordion`'s `Title` (data) sat beside
  `Expanded`/`Square`/`DisableGutters` (capabilities) beside `Fill`-style
  overrides. Fixed by the migration: each lives in its list now.
- Static props and bindings already fight silently: a `Title` typed in the
  Field table is emitted into `Build` while a column binding applies on
  refresh, with no UI signal about which wins.

## Layer decision

```
glimmer   Widget{Fields, Features, Style} + AllFields/LookupField/Group
          helpers + RegisterVariant/TryRegisterVariant refusing Fields
          overrides + Register refusing cross-list duplicates. No Variant
          struct change, no apply-semantics change, no persistence
          change. Lands first with its conformance updates, per the
          cross-repo rule.

garnish   app/models:    RecordFieldBinding.Field (optional property
                         address); invariant self-or-descendant.
  binding datasetio:     parse/emit/validity for the address; refusals in
                         the existing style.
          app/catalog:   runtime Set-by-name helper for generated code.
          pages:         free-solo bind cells in the Fields rows; scope-root
                          offer; Fields/Features/Style grouping; variant
                          editor surfaces refusal errors via
                          TryRegisterVariant.
```

Kind is declared in glimmer as structure with zero domain
leakage upward — the same posture as `FieldType` today. Precedent for
garnish-side declaration registries (`DeclareRecordInput`,
`app/catalog/recordinput.go:36`) is not needed for the bindable
set: **the Fields list IS the opt-in**, marked where the property is
registered.

## Core types

### Property lists (glimmer)

`catalog.Widget` carries three property lists sharing one `FieldSpec`
struct — membership is the kind, so classification is inescapable at
declaration (no marker to forget, no legacy state):

- `Fields`: data fed per instance and per row (`Title`, `Icon`, `Text`).
  Bindable, never variant-pinnable.
- `Features`: capability toggles and behavioral selectors (`Expanded`,
  `Square`, `Orientation`). Pinnable by shape variants, never bound.
- `Style`: presentation slots (`Fill`, `GapUnits`). Pinnable freely.

`AllFields` / `LookupField` / `Group` serve the by-name paths
(apply, allow-lists, sweeps); `Register` panics on a name appearing in
two lists. The old `FieldSpec.Style` flag is removed — absorbed by
membership.

Validation with teeth: `RegisterVariant` panics (and `TryRegisterVariant`
errors, so the Variants panel surfaces it instead of crashing) on any
override naming a `Fields` member. The `Text = "hello"` rule stops
being prose. Nothing shipped pins data, so nothing shipped breaks.

### Property address (garnish model)

```go
// Field, when non-empty, names the catalog FieldSpec the column feeds
// (e.g. "Title", "IconName") instead of the type's primary input.
// Empty is legacy: the primary input, exactly today's behavior, so
// existing docs parse and emit unchanged.
Field string
```

The same type serves item templates (`Dataset.ItemBindings`), so both
paths gain the feature together. The bindable set is the `Fields` list's
string and icon properties — `Title` and `IconName` on Accordion, `Text`
on Label, `Headline`/`Supporting` on Card — gated by the existing
`columnMatchesInput` rule against the property's Go type. Enum, color,
and dim properties are refused in Phase 1 (see Validity); `IconPosition`
stays static.

No second registry is needed: the `Fields` list IS the opt-in, marked
where the property is registered. (An earlier draft proposed a
garnish-side `DeclareFieldInput` registry copying the
`DeclareRecordInput` shape, then a `FieldKind` marker enum; both are
superseded — membership carries grouping, validation, and binding
together.)

Runtime application needs a set-by-name path for *generated* code. The
FieldSpec `Set` closure exists but is only reachable through unexported
helpers (`glimmer/catalog/variant.go:258`), so garnish gets its own thin
export beside the registry, mirroring that panic recovery:

```go
// SetFieldByName applies a FieldSpec.Set by (type, field) for generated
// bindings. Unknown type/field is an error, never a panic.
func SetFieldByName(reg *Registry, w core.Widget, typeName, field string, v any) error
```

Emit (`emitRecordApply`, `emitItemUpdater`) then branches: `Field == ""`
runs today's `Setter` path byte-for-byte; otherwise it validates Kind
(data only) and type-compatibility, coerces with the existing
`recordCoercer(in.Type)` equivalent keyed off the property's Go type,
and emits `catalog.SetFieldByName(reg, <var>, <type>, <field>,
<coerced>)`.
`Func`, `Display`, `Options`, and `Format` ride along unchanged — they
are already per-binding, and a `kind`-to-icon function reuses the
existing `ƒ` machinery (`recordFuncOptions`) untouched.

## Scope-root self-binding

`enclosingRecordScope` also matches the node itself when it hosts a
scope; the record.go invariant relaxes to self-or-descendant. Emit-side,
the root setter already avoids `FindByID`
(`bindrecord_edges_test.go:250`) — implementation verifies the field
apply takes the same root path rather than assuming it. This unblocks the
forcing scenario with no wrapper container: Record on the Accordion,
`name` → its Title, same node.

## Inspector

- Bindable rows (`Fields`-list string/icon properties, in-scope only —
  scope root included) ARE the column picker: strings get a free-solo
  combo (columns/ƒ as options, static text as the free value), icons the
  icon picker vocabulary plus the columns under a "Record" subheader.
  Committing an option binds; anything else sets the static value
  (unbinding first); clearing unbinds. An exact match with a column name
  binds — there is no other way to read it.
- A bound row's cell shows the binding (`name`, or the function label);
  clearing unbinds and the static value underneath returns. Rule, stated
  in the UI and the kb: **the binding wins on every refresh; static text
  is the unbound fallback.**
- The widget-level "Bind field" combo stays as the primary-field shortcut
  (back-compat, shared code path: it writes the primary field's binding),
  but disappears for types with `Fields`-list properties, so one widget
  never offers two paths to the same binding.
- The Field table renders three trees — Fields (data), Features,
  Style — directly from the three lists. Features is the genuinely new
  home: today capability toggles sit beside data with one interaction
  pattern.

## Variants rule (enforcement, not invention)

Variants pin features and style; they do not feed fields. This is the
doctrine's content rule with teeth: `RegisterVariant` panics (and
`TryRegisterVariant` errors, so the Variants panel surfaces it) on any
override naming a `Fields` member. The shape exception stands —
feature-list pins like `Orientation` or `StrikeOnComplete` keep working
under the doc's minimality norm — because list membership is what tells
pinnable `Orientation` apart from never-pinnable `Title`. Nothing shipped
pins data, so enforcement changes nothing already built; it makes the
violation unrepresentable going forward.

## Validity and refusals

In the existing refusal style (cf. `bind_graph.go:52-56`): unknown field
name for the type; non-`Fields` field addressed by a binding; column
type incompatible with the property's Go type; enum/color/dim property
in Phase 1; target outside its scope (updated to self-or-descendant);
variant override naming a `Fields` member (glimmer side). Refusals name
the widget, the field, and the fix — never a silent drop.

## Migration

The legacy primary-input path is removed, not deprecated. A binding that
names no property fails the save against a type WITH bindable properties —
loudly, naming the property to use — so every legacy usage surfaced as a
test or save failure and migrated to `Field` addresses. What remains:

- Types WITHOUT bindable properties (opaque project widgets, synthetic
  sinks) keep the primary path: there is nothing to address.
- Option-list-driven controls (transition and foreign-key pickers) keep
  the primary trio (options + display + setter), which no single property
  covers.
- Parse still tolerates absent `Field`: old files LOAD, then fail on save
  with the named fix — the migration ratchet for shipped docs.

The primary input declares which property it feeds
(`BindInput.Property`), so seeding and legacy display resolve the same
slot the setter writes — no first-prop heuristics. A catalog conformance
test pins every declared mapping.

## Tests

- Glimmer: `Register` panics on a cross-list duplicate name;
  `RegisterVariant` panics on a `Fields`-member override and
  `TryRegisterVariant` errors; existing variants (including the
  structural-exception cases: Stepper Orientation, Checkbox
  StrikeOnComplete) still register.
- Model round-trip with `Field` set and unset (cf.
  `gowrite/record_roundtrip_test.go:274`).
- Emit: property-call shape; MISSING Field refused wherever the type
  declares properties (legacy primary path kept for prop-less types and
  option-list controls); refusals (unknown field, non-`Fields` field, type
  mismatch, enum/color/dim, out-of-scope target).
- Inspector: free-solo bind cell for `Fields`-list properties in scope
  *including the scope root*; static editor where no scope/columns;
  clearing unbinds and the static value underneath returns;
  three-tree rendering.
- Runtime: a scoped Accordion fed `name` → Title and a function-fed Icon,
  asserting headline text and icon name after apply.
- Regression: an existing primary-input doc emits identically before and
  after (byte comparison, not just compilation).

## Phases

0. Glimmer: three lists + helpers + validation + full built-in
   classification + conformance tests. Lands first with its own updates,
   per the cross-repo rule — everything below keys off membership.
   (Done: `Widget{Fields, Features, Style}`, `AllFields`/`LookupField`/
   `Group`, data-pin refusal, `Style`-flag removal, doctrine doc update.)
1. Garnish model + parse/emit/validity + scope-root + tests. No UI;
   provable in isolation. (Done: `RecordFieldBinding.Field`,
   `databinding.SetWidgetField` incl. scalar coercions, `emitFieldBinding`
   in both apply paths, parse/emit round-trip, scope-root offer in
   `enclosingRecordScope`; legacy primary path refused wherever
   properties exist, kept for prop-less types and option-list controls.)
2. Inspector bind cells + scope-root offer. (Done: free-solo cells in the
   Fields rows — strings type-or-pick, icons pick from vocabulary +
   Record group — replacing the per-property `Bind <Prop>` combos and
   bound-row chips; primary combo yields to the cells; option lists
   attach only where the target renders them; designer host wiring
   proven end to end.)
3. kb updates (`configure-data/items.md` family and the workflow page
   notes). (Done: items + configure-graph mapping notes.)
4. Wizard authoring writes `Field` (this round): template picker,
   container restore/func paths, configure-data item toggle, and the
   record seeder resolve the primary property — so saves emit instead
   of refusing. Option-list controls and prop-less sinks keep the
   primary path.

Status: implemented end to end, including authoring. Remaining: Phase 2
candidates below (enum fields, tree cells, write-back).

## Open questions (Phase 2 candidates)

- Color-from-column (`category` → `BorderColor`): answered NO — style
  stays code- and variant-driven by design. Binding a style slot would
  reopen the variant fight with no chip or precedence story on that
  side; state-card borders derive in widget code from bound data
  (category → `SetCategory` → border) instead. The runtime still coerces
  color/dim scalars in `SetWidgetField` for direct API use.
- Enum fields (`IconPosition` ← column): needs per-option validation.
- `ColumnBinding` tree cells: same address idea, different surface.
