# Button rules: one primary per region, icons for recognised verbs, tooltips on every icon

Six page rules flag the wrong button: too many Filled buttons side by side,
bulky labelled actions in a row, verbs that have a well-known glyph but
still show a label, icon buttons whose glyph nobody knows, icon buttons
without a tooltip, and pages where Filled buttons take up too much area.
The criteria come from glimmer's button page,
[Choosing a variant](../../../../glimmer/docs/kb/widgets/inputs/button/index.md#choosing-a-variant),
and are not restated here. This page covers what each rule looks at.

Two rules fail CI and four stay advisory. `single-primary` and
`icon-button-tooltip` return **Blocking** findings: more than one Filled
button sharing a container, or an icon-only button with no `Tooltip`, rejects
a build. The other four (`action-run`, `icon-first-action`,
`icon-needs-label`, `button-area-budget`) stay **Advisory**: they encode
taste with thresholds and a vocabulary, and the owner has not asked for them
to fail a build. The rule names live in `conformance/pagerules.go`. The
checks are in `conformance/pagecheck/buttonrules.go` and run from
`CheckDocument` with the other page rules. In `DefaultRLWeights`
(`conformance/score.go`) the two Blocking rules carry `0.15`, the
high-precision composition penalty (like `RuleClipping`); the four advisory
rules are `0.0`, out of the reward like the other page heuristics.

## What the rules can see

These are `pagecheck` rules. Each one materializes a `.glimmer.go` document,
previews it and lays it out, so it sees each button's resolved variant
(including any variant a ButtonGroup stamped onto it) and its real bounds.
The rules read only what `Build()` declares. **They cannot see buttons built
in Go wire code**, so a button added or restyled there is invisible to them.

## Definitions

- A **button** is a visible widget whose concrete type is `*inputs.Button`
  and whose variant is not Tab or Nav. Derived widgets such as Chip and FAB
  are other types, so they are not buttons here.
- **Grouped**: the button's parent is an `*inputs.ButtonGroup`, or the
  button is inside an `*inputs.Toolbar`. A group is one control with its own
  selection model.
- **Icon-only**: `IsIconOnly()` reports true and the label text is empty.
  **Labelled**: the label text is not empty.
- **Contained**: the variant is Filled, Outlined or Elevated, so the button
  paints a container.
- **Siblings**: visible buttons that share one direct parent.
- **Repeated**: at least two other visible buttons in the same document have
  the same label text and the same variant and do not share this button's
  parent. After preview, a stamped row or a card template produces this
  shape.
- **Command row**: a parent with a horizontal linear layout that holds three
  or more visible, ungrouped buttons.
- **Normalised label**: lower-cased, with surrounding space trimmed and a
  trailing "…" or "..." removed.

## single-primary

Flags a parent where more than one ungrouped Sibling is Filled. It reports
one finding per parent and names every Filled sibling. Buttons that are
Grouped are exempt.

- Flagged: Approve, Reject and Unregister, all Filled, in one header row.
- Clean: Approve Filled, Reject Outlined, Cancel Text. Two Filled buttons
  inside a ButtonGroup are also clean.

Fix: keep Filled on the one action the user most likely wants. Make the
alternative that matters Outlined and the rest Text.

## action-run

Flags, in a parent with a horizontal linear layout, a run of three or more
consecutive ungrouped buttons that are each Labelled and Contained. Any other
widget between them breaks the run. A Text or icon button does not break a
run, and it is not counted in one either.

- Flagged: Revise (Filled), Approve (Outlined), Regenerate (Elevated) in one
  row.
- Clean: Revise, then a label "or", then Approve and Regenerate. Also clean:
  Revise, Later (Text), Approve, because only two buttons are counted.

Fix: keep one primary and step the others down to Text. Turn vocabulary
verbs into icon buttons. Move actions past the third into an overflow menu,
which is a Button with `Menu` and the `more_vert` icon.

## icon-first-action

Flags a Labelled, ungrouped button whose normalised label is in the icon
vocabulary, when either:

- the vocabulary entry says `Anywhere`, or
- the entry says `Dense` and the button is Repeated, in a Command row, or
  inside a Toolbar.

Exempt: a button that is the only Filled button among its Siblings. The
region's primary keeps its label.

- Flagged: a lone "Reload…" button beside a title, because `refresh` is
  `Anywhere`. Also flagged: "Edit" stamped into three list rows.
- Clean: "Delete" in a two-button footer, because `Dense` applies only in
  dense chrome. Also clean: the sole Filled "Save".

Fix: use variant Icon with the named icon, and move the label into
`Tooltip`.

## icon-needs-label

Flags an Icon-only button whose icon name is set and is not a known glyph
(`KnownIcon` answers false). Grouped buttons and Checkable buttons are
exempt, since an editor toolbar's formatting glyphs follow their own
convention. A button with no icon name at all is outside this rule: its
glyph is set in wire code, and the static rule `icon-button-content` covers
it.

- Flagged: an icon button showing `rocket_launch`.
- Clean: `more_vert` or `delete` on an icon button. Also clean:
  `format_bold` inside a ButtonGroup, and a Checkable `push_pin`.

Fix: give the button a label. If the glyph really is universally known, add
it to the vocabulary instead.

## icon-button-tooltip

Flags an Icon-only button whose `Tooltip` is empty. Grouped buttons are
**not** exempt.

- Flagged: a `delete` icon button with no tooltip, even inside a
  ButtonGroup.
- Clean: the same button with `Tooltip` set to "Delete".

Fix: set `Tooltip` to the verb the icon stands for.

## button-area-budget

Flags a document whose visible, ungrouped Filled buttons together cover more
than `buttonAreaBudget` of the laid-out page area. The budget starts at
`0.02`, about three medium buttons on the 1000×700 default page. The rule
reports one finding per document and names the buttons and their share of
the page. It is skipped when the page area is zero.

The share is of the page size the check was given, whatever size the root
declares.

- Flagged: five 100×40 Filled buttons on a 1000×700 page (2.9%).
- Clean: three of them (1.7%), or any number of Filled buttons inside a
  ButtonGroup.

Fix: keep one Filled primary per region, and step the rest down to
Outlined, Text or icon buttons.

## The icon vocabulary

The vocabulary is in `conformance/iconvocab.go`. It is data, and the owner
edits it:

- `IconVocabulary` is a table of rows. Each row has a normalised label, the
  glimmer icon name, and where the icon is expected: `Anywhere`, or `Dense`
  (only when the button is Repeated, in a Command row, or inside a Toolbar).
  A verb that is absent from the table keeps its label.
- `KnownGlyphs` lists glyphs that need no verb (`more_horiz`, `menu`,
  chevrons, `drag_indicator`, …). `KnownIcon` answers true for these and for
  every icon in the table.
- `LabelOnlyVerbs` lists consequential verbs that never become an icon
  (approve, reject, unregister, submit, sign out, …). A test asserts that
  none of them is also a vocabulary label.
- `IconForLabel(text)` normalises the text and looks it up.

To change the preference, edit the table. `iconvocab_test.go` checks that
every icon it names ships under glimmer's `icons/material/assets`. Using a
glyph that does not ship means adding it to glimmer first.

## The report

`TestButtonRulesOverPages` (`conformance/pagecheck/buttonsweep_test.go`)
runs the six rules over `pages/*.glimmer.go` and `cards/*.glimmer.go` at the
default page size. It logs one line per finding, then a table of counts per
rule and per file. It asserts no count and fails only when it scanned no
file. It takes about a minute, so it is skipped under `-short`. The sweep
plans read this report:

    go test ./conformance/pagecheck -run TestButtonRulesOverPages -v

## The gate

`TestButtonRulesGate` (`conformance/pagecheck/buttonsweep_test.go`) holds
the line on the two Blocking rules. It runs `CheckGlimmerFile` over
`pages/*.glimmer.go` and `cards/*.glimmer.go` at the default page size,
collects the `single-primary` and `icon-button-tooltip` findings keyed by
rule and repo-relative file, and compares the counts with
`buttonRuleBacklog` (`conformance/pagecheck/buttonrules_backlog.go`):

- a count above its entry, or a finding with no entry, fails, naming the
  file, the rule and the widget ids;
- an entry whose count is now lower, or whose file has no finding or no
  longer exists, fails as stale: lower or delete the entry.

A file that cannot be parsed or materialized headless is skipped with a log
line and is never a pass by silence: the gate logs the number skipped and
fails if every file was skipped. Never add an entry: fix the button instead
(set `Tooltip`, keep one Filled primary per region). Burn down: lower or
delete the entry when the count falls. Like the report sweep it takes about
50 seconds, so it is skipped under `-short` (the comparison itself is covered
under `-short` by `TestDiffButtonBacklog`):

    go test ./conformance/pagecheck -run TestButtonRulesGate
