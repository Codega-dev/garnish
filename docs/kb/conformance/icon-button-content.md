# icon-button-content

An Icon-variant Button with empty text must be given a glyph in its file
(`icon-button-content`).

**Severity:** Advisory.

**Scope:** `glimmer/...`, `garnish/...`.

**Check:** `conformance:CheckIconButtonContent` in [iconbutton.go](../../../conformance/iconbutton.go).

## Why

An Icon-variant Button with no text and no glyph is an empty control. Build-
declared button variables are typically re-resolved in `wire()` through
`FindByID` instead of reused, so the check joins candidates and dressing by
widget-ID suffix (`".back"`), not by variable; tracking variables alone would
flag exactly the dressed buttons it must excuse. The button rules are
described in [buttons.md](buttons.md).

## What the check flags

- A button built with `inputs.NewButton(id, "")` and given the Icon variant
  (`catalog.ApplyVariant(v, "Button", "Icon")`) when the file shows none of:
  a `SetStartIcon` or `SetIconName` call, an `IconName` or `Icon` assignment,
  a `SetText` or `SetLabel` rescue, the button passed to another call (the
  `wire()` helper idiom, e.g. `styleToolbarButton`), or the button resolved via
  `FindByID` for dressing. Structural calls (construction, variant
  application, parenting) do not count as dressing.

## Fixing a finding

Set the glyph with `SetStartIcon`, or dress the button in `wire()` via
`FindByID`; if the control has nothing to show, hide it.

## Exemptions

- The check does not honour the line directive `// conformance:ignore`.
- The only exemption is the file-level list: `advisoryBaseline` in
  `conformance/advisory_baseline.go`, the per-file count of Advisory findings
  measured when the ratchet landed.
- The list only shrinks: an entry is never added and a count is never raised.
