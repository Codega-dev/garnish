# Suppressions: the directive form and its budget

A `conformance:ignore` comment is the one escape hatch a rule finding honors
on a single line. Two rules keep the hatch honest: `suppression-has-a-reason`
checks what a directive says, `ignore-directive-budget` checks how many there
are. Both are Blocking and run in the static walk
(`conformance/suppressions.go`).

## The form

    // conformance:ignore <rule>[,<rule>...] -- <reason>

A trailing directive covers its own line; a standalone one covers the next
line. Only the comma-separated names between the directive and the `--` are
rule names. The reason after the separator is free text and is never
matched, so a reason that happens to name another rule silences nothing
extra.

There is no catch-all. `all` used to silence every rule on a line; a line
that must be exempt from several rules now names each of them
(`conformance:ignore wire-config,raw-type -- …`).

The old form, with no separator and the first word as the rule name, is
still accepted in glimmer source until glimmer's own directive change lands
(the scan reads glimmer through `GLIMMER_SRC`). Garnish source uses the form
above.

## What `suppression-has-a-reason` flags

- a directive with no `--` (garnish source only), or nothing after it;
- a directive naming no rule;
- `all` as a rule name;
- a rule name the suite does not know: a typo (`raw-typ`) or a stale name
  (`no-raw-colors`) suppresses nothing and reads as though it does, which is
  worse than no directive. The finding lists the closest known names.

## What `ignore-directive-budget` flags

The number of directives in garnish source per rule, as of Epic 1134.1:

| Rule | Budget |
|---|---|
| `custom-spacing` | 7 |
| `go-built-cells` | 1 |
| `hand-wiring` | 10 |
| `raw-type` | 3 |
| `wire-config` | 6 |

A rule with no entry is uncapped. The budget is a ceiling, not a target: a
directive that goes (its finding fixed) lowers the number in
`ignoreBudget` in the same change, and a new suppression of a capped rule
fixes an existing one first or the directive is a finding.

The count is per rule across all of garnish's scanned roots (the widget
packages and `garnishAppUIPkgs`), not per file. glimmer's directives are not
counted against this budget: they are glimmer's own to manage.

## Why the count exists

Nothing counted directives, so their number could grow unnoticed as an
alternative to fixing a finding. The budget makes each one a number in
review: a suppression added without a removal shows in the diff of
`ignoreBudget` as well as in the code.
