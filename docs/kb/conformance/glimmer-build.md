# glimmer-build

Every page and card widget type has a `Build()` in a `.glimmer.go` file of
its own package, paints, or is listed with a reason (`glimmer-build`).

**Severity:** Blocking.

**Scope:** `garnish/pages/...`, `garnish/cards/...`, `garnish/chatpanel/...`,
`garnish/docpage/...`, `garnish/wikipage/...`, `garnish/widgets/...`.

**Check:** `conformance:discoverGlimmerWidgets` in
[glimmerbuild_native.go](../../../conformance/glimmerbuild_native.go), judged
by `conformance:evaluateGlimmerBuilds` in
[glimmerbuild.go](../../../conformance/glimmerbuild.go); the gate test
`TestEveryWidgetTypeHasAGlimmerBuild` in
[glimmerbuild_test.go](../../../conformance/glimmerbuild_test.go).

## Why

A widget type with no `Build()` in a `.glimmer.go` cannot be opened in the
designer, and an AI-proposed design for it has nothing to land in. The other
rules look at call sites; this one looks at the type itself, so a new page
or card cannot slip in as hand-built Go code.

## What the check flags

- A named struct type declared in a non-test Go file under one of the scope
  directories (`testdata` excluded) whose value or pointer implements
  glimmer's `core.Widget` as the default build compiles it, and which has
  no own `Build()` in a `.glimmer.go` file of its own package, no own
  `Draw` method, and no entry in the exception list. An inherited `Build()`
  (from an embedded type) does not count, and neither does a `Build()` in a
  plain `.go` file. A package that fails to type-check fails the test.
- An exception entry whose type no longer exists, whose type now passes
  without it, or whose reason is empty.

## Fixing a finding

Declare `Build()` in a `.glimmer.go` file of the type's own package, or
give the type its own `Draw` if it paints. Do not add an exception entry:
a new page or card starts as a glimmer file.

## Exemptions

- The exception list is the single shrink-only map
  `glimmerBuildExceptions` in
  [glimmerbuild.go](../../../conformance/glimmerbuild.go), keyed by
  package-qualified type name to a reason written from what the code
  shows. It may only shrink: a new entry is never added.
