# advisory-ratchet: advisory findings may exist, but never grow

An `Advisory` conformance finding is allowed to exist and not allowed to
grow. Blocking findings fail `TestConformance`; advisory findings used to
be only logged (`t.Logf`, visible solely under `-v`, and the one CI step
that passes `-v` ends in `|| true`), so nothing made the count fall and
nothing stopped it rising — a new `gofmt`, `literal-shape-role` or
`catalog-drift` finding was free.

After this plan, every advisory finding is counted in one of two places,
and growth in either place fails a test:

- **`conformance/advisory_baseline.go`** — the `advisoryBaseline`
  `rule → file → count` map. `TestAdvisoryFindingsNeverRise`
  (`conformance/advisory_ratchet_test.go`) runs the same collection as
  `TestConformance` and fails for every advisory (rule, file) group
  counted past its entry (a missing entry counts as zero). A group counted
  below its entry is logged so the entry gets lowered; a baseline entry
  naming a rule that does not exist, or a file that is gone, fails.
- **`conformance/ceilings_test.go`** — `TestShrinkOnlyListsDoNotGrow`
  pins the shrink-only lists: per-rule entry counts for every
  `defaultExemptions()` rule, `len(customSpacingBacklog())`,
  `len(handComposeBacklog)` and its sum of counts,
  `len(handComposeUnconverted)` and its sum of counts. A list larger than
  its ceiling fails; a smaller one logs. Growth now needs two edits in two
  files, one of them an explicit number in a test named for the rule.

## Which findings the baseline counts

Every Advisory finding **except** the rules that carry their own ceiling:
`hand-compose` (counts against `handComposeUnconverted`),
`hand-wiring` (against `handWiringBacklog`), `raw-type` (against
`rawTypeBacklog`), `go-built-cells` (against its own backlog) and
`wire-config` (against `wireConfigBacklog`). Those rules re-stamp their
own findings per file already; the baseline would double-count them.

Keys are the finding's file relative to the directory that holds both
repos (slash form, e.g. `garnish/pages/designs.go`,
`glimmer/dock/floating.go`); a finding whose `File` is not an absolute
path is keyed verbatim. `cards/refscreens/` (untracked scratch work
present only in the owner's checkout) is out of scope: never listed, and
findings under it are not counted.

## Burning an entry down

1. Fix the finding (or, if the rule is wrong, change the rule) — never add
   an entry or raise a count.
2. Re-run `TestAdvisoryFindingsNeverRise`: the group now logs
   `fell N -> M — lower the entry`.
3. Lower the entry to the new count (delete it at zero). The same run
   fails if the file is gone, so a deleted file's entry cannot linger.

## Burning a ceiling down

Same shape, one level up: shrink the list
(`TestShrinkOnlyListsDoNotGrow` logs `shrank N -> M — lower the
ceiling`), then lower the ceiling constant in the test file. Raising a
ceiling needs the owner: say why in the commit. Raising both the list and
its ceiling in one commit is deliberately visible rather than silently
possible — review and `git blame` see both numbers move together, which is
exactly what the old comment-only discipline could not guarantee.

## Gate

`conformance/advisory_baseline.go` holds the seeded `rule → file → count`
map (collector, comparison and the external test's entry point
`CheckAdvisoryBaseline` live with it); `conformance/ceilings_test.go`
holds the ceilings and their comparison. `TestConformance` is unchanged:
it still reports the full stream. The ratchet test shares TestConformance's
collection through the sync.Once-guarded `realTreeCollection` helper in
`conformance_ci_test.go`: the collection runs once per process and both
tests read the same read-only findings slice, so the ratchet no longer
repeats it.
