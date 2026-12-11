# garnish / designer / roundtrip-write

`glimmer-roundtrip -w` rewrites a drifted `.glimmer.go` file in the canonical
form the designer would write — except when the rewrite would delete
something the file's author wrote. Then it refuses: it prints
`REFUSED <path>` with the lost items, leaves the file byte-identical, and
exits 3. There is deliberately no `--force` flag: a rewrite that loses
content is a reader or emitter bug to fix, not an operation to allow.

<!-- Repo-side source for the server page garnish/designer/roundtrip-write.md.
     Edit HERE and push with kbupload. -->

## What counts as loss

Before writing, `-w` runs the same lossless comparison the
`TestDesignerSaveLosesNothing` gate applies: every Build statement and every
emitter-owned data declaration of the file on disk, with locals mapped to
widget ids, must survive in the re-emit, as must every authored Build
comment. Anything absent from the re-emit is reported as `Build statement
lost`, `declaration lost`, or a missing Build comment. A lossless drift —
reordered setters, a non-canonical import, any difference the comparison does
not see — is rewritten exactly as before. A rewrite that only renames a
retired setter onto its live field (`SetEndIcon` → `EndIconName`,
`SetStartIcon` → `IconName`) is not loss: the reader models the call under
the field, so the comparison reads both spellings as the field form.

## The refusal

```
REFUSED pages/thing.glimmer.go: a rewrite would delete 1 thing(s) the designer cannot model:
  Build statement lost: $w{"x"}.TextColor=theme.ColorValue{Token:"Tertiary"}
```

The listing is capped at 8 items with a `... and N more` tail. The command
returns the `errLoss` sentinel ("not rewritten: would lose content; keep the
file as written and report the reader gap"), which `main` counts as a broken
file, so a run with a refusal exits 3 — the same status as a file the grammar
does not cover. Fix the reader or the emitter gap the items name; do not work
around it.

## --explain answers "what would -w delete"

The `--explain` drop list names what the parse skipped, but a statement the
reader silently keeps out of the model (an unknown colour token, for
example) never appears there. After the drop list, `--explain` prints
`rewrite would lose: N item(s)` whenever the re-emit would delete compared
content, so `--explain` plus the drop list is the complete answer to what a
designer save — or `-w` — would delete.

## Setter or assignment

A field is written as its setter call, `x.Set<Name>(v)`, when it has no
public form (`MethodBacked`) or its type has a qualifying `Set<Name>` method
(`CallSetter`); otherwise it is written as an assignment, `x.<Name> = v`
(`sourcetrip.writesSetter`). The canvas applies a property through the same
setter, so the saved file and the canvas run the same code. The reader accepts
both spellings and reads either into the same prop, so an older file that
assigns such a field still loads and is rewritten to the setter on `-w`.

## Values written by name

The reader accepts two values written by name rather than as a literal:
`theme.TokenColor(theme.Color<Name>)` reads as the token colour
`theme.ColorValue{Token: "<Name>"}` (an unknown token stays a drop), and
`theme.Icon<Name>` reads as the icon's string value (`theme.IconClose` is
`"close"`; the table is the generated `widgetschema.ThemeIconNames`). The
writer is unchanged and writes the literal form, so a file using the named
spelling is drift that `-w` repairs, not a drop.

## Column editors

A column's `Editor` round-trips as `Editor: inputs.CellEditor{...}` in the
`SetColumns` literal. The props form is a map with `Kind` (`Text`, `Number`,
`Choice`, `Bool`; `None` is the read-only zero value and is never written),
`Options` (strings), `Min`, `Max`, `HasMin`, `HasMax`, `Step`, `Required` and
`Message`. The writer emits the keys in the struct's order, leaves zero values
out and writes numbers in their shortest form
(`strconv.FormatFloat(v, 'f', -1, 64)`); the reader accepts the same literal,
also as a bare `CellEditor{...}`. A key or value it does not model (an
unknown field, a non-literal) fails the whole `SetColumns` literal, so
goread carries the call verbatim like any other unmodelled column key.

**The `Editable` migration.** A Tree saved with `Editable = true` and a
decoded Columns prop is read, on load, with `Editor{Kind: "Text"}` on every
column that has no Editor, no `CellType` and no `CellTemplate` (`"Bool"` when
its `ValueKind` is `bool`), and with `Editable` deleted, so the next save
writes Editors and no `Editable`. A tree with no Columns prop keeps
`Editable`, and so does one whose `SetColumns` call is carried verbatim
(never silently made read-only; the round-trip tool reports it).

## Column value style and tone

- `ValueStyle: inputs.ValueStyleChip` in a column literal (written immediately before `ValueIcons`; the zero `ValueStyleIcon` writes nothing) round-trips and reads into `TreeColumn.ValueStyle`.
- `Tone: inputs.ToneInfo` on a `ValueIcon` (written after `Label`, before `Color`; neutral writes nothing) round-trips and reads into `ValueIcon.Tone`. An entry with an empty `Icon` is kept; any other unknown ValueIcon key still fails the literal.

## Shape

Every widget's corner shape is the modelled base field `Shape` (type `render.ShapeRole`), with the four values `ShapeInherit`, `Sharp`, `Soft` and `Pill`. It is read from and written as `x.SetShape(render.<Role>)`, applied on the canvas by `ApplyProps`, and `ShapeInherit` (the default) writes no line.

## Split, Feed and Toolbar

The Tier-2 looks are catalog variants, so they save as the variant line alone, with no restated `Look` or `Mode`: a Split (or SplitOutlined) ButtonGroup is `inputs.NewButtonGroup`, `catalog.ApplyVariant(x, "ButtonGroup", "Split")` and one `AddButton` per member (the icon as `SetStartIcon`, a click as a bare-identifier `SubscribeClicked` on the member local). A Feed Timeline is `ApplyVariant(x, "Timeline", "Feed")` and a Toolbar DateRangePicker is `ApplyVariant(x, "DateRangePicker", "Toolbar")`. `datetime.Mode` is registered in `enumcodec`. A hand-written `inputs.NewSplitButton(id, label, items...)` with string literals reads as that Split group, one member per label (a non-literal is refused), and the next save writes the canonical form: a one-way normalisation, like `NewSwitchGroup`. The `tier2_widgets` lossless fixture pins the forms.
