# Round-trip gates

Every `.glimmer.go` file must survive a designer save: the file on disk
equals its re-emit (byte-identical), and the re-emit loses no `Build()`
statement or data declaration (lossless). Three tests in
`cmd/glimmer-roundtrip` hold this at two speeds.

## The full tier

Runs with `go test ./cmd/glimmer-roundtrip/...` (no `-short`).

- `TestEveryGlimmerFileRoundTripsByteIdentically` walks every `.glimmer.go`
  in garnish and in the glimmer module and requires each file to equal its
  re-emit, with no exception list.
- `TestDesignerSaveLosesNothing` requires the same walk to be lossless: the
  re-emit reads back to the same document and keeps every `Build()`
  statement and data declaration. Files goread refuses are logged and
  skipped.
- `TestGlimmerFilesHaveNoDrops` fails on any drop in a designed file
  outside `testdata` (see below).

The full tier takes about 10 seconds; the `-short` budget is about 20.

## Tier-1 display widgets

`cmd/glimmer-roundtrip/testdata/lossless/` holds one small fixture per
display widget that the palette offers as a drop, so the lossless promise is
pinned for each: `avatar_group.glimmer.go`, `empty_state.glimmer.go` (its
`SubscribeActionClicked` wire included), `badge_overlay.glimmer.go` (the
nil-host constructor form the palette constructs, host added as a child), and
`filter_chip.glimmer.go` (a Chip in its built-in `Filter` variant). Each is
checked byte-identically and losslessly by the full-tier walk, and by the
`-short` changed-files gate while it is modified or untracked. The
`BadgeOverlay` fixture exercises the generator's `ctorArgOverrides`: its host
argument is emitted as `nil` and never modelled, so a designer save neither
gains nor drops a constructor argument (see `cmd/genwidgetschema`).

## The `-short` tier

`go test -short ./...` is the everyday gate. The two exhaustive walks skip,
and two faster tests keep their promises instead:

- `TestRoundTripFixedSetCoversEmitterFeatures` checks one small real file
  per emitter feature (`roundTripFixedSet`), each both byte-identical and
  lossless.
- `TestChangedGlimmerFilesPassTheFullGate` runs the full tier over every
  `.glimmer.go` git reports as modified or untracked, in garnish and in the
  glimmer module. A new or edited designed page is therefore round-tripped
  by the gate that would have caught its drift. On a clean checkout the set
  is empty and the test passes; outside a work tree it skips with a reason.

A conformance rule never leaves `-short` without a stand-in for the same
rule; the changed-files test is the stand-in for the two exhaustive walks.

## No drops

A drop is a `Build()` statement the designer's reader cannot model: it is
kept on save, but the designer cannot show or edit it. A designed file may
have no drops at all — the rule is zero, with no number to raise.
`TestGlimmerFilesHaveNoDrops` (full tier) fails on any drop in a designed
file outside `testdata`, and `TestChangedGlimmerFilesPassTheFullGate`
(`-short`) fails a changed file on any drop, so a new or edited file cannot
introduce one; each drop is one `file:line reason stmt` line. Files under a `testdata` directory are fixtures: some
hold drops on purpose, to test that an unknown statement in a user's own
file is kept on save, and they are exempt from the rule. When a file has a
drop, the fix is always to teach `sourcetrip` the statement (following the
carried-call rule in [conventions](../conventions.md)) or to move the
statement into hand-written Go; there is no list to add the file to.
`glimmer-roundtrip --explain <path>` lists a file's drops.
`cards/refscreens/` is untracked scratch and out of scope: do not list,
edit or count it.
