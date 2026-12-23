# framework-discipline: rules that cover every package of both repositories

Two conformance rules guard the framework as a whole, not just its widget
packages, a third keeps the `New*` constructor convention honest, and the
reflect rule spans both repositories. This page covers the two scopes, the
`make-constructor` rule and the reflect rule. The checks live in
`conformance/imports.go` (`leaky-import`), `conformance/noreflect.go`
(`no-runtime-reflect`) and `conformance/makector.go` (`make-constructor`);
the scope lives in `conformance/frameworkwide.go`
(`FrameworkWideConfig`).

## Two scopes

- **Widget packages** (`DefaultConfig`): the ten designer-facing glimmer
  packages (`dialogs`, `dock`, `editors`, `files`, `graphs`, `inputs`,
  `menus`, `uml`, `datetime`, `charts`). Every rule runs here — including
  the styling rules (`raw-color`, `hand-drawing`, `magic-geometry`,
  `custom-spacing`, …).
- **Every package** (`FrameworkWideConfig`): every top-level directory of
  the glimmer tree outside those ten, outside `docs/`, `cmd/`, `.git` and
  hidden directories — `core`, `layout`, `render`, `theme`, `canvas`,
  `catalog`, `icons`, `data`, `dnd` and the rest. The root set is read from
  the directory listing at run time, so a new top-level package is covered
  without a code change. Only three rules run here: `leaky-import`,
  `no-runtime-reflect` and `scan`.

The styling rules deliberately stay on the widget packages: `../glimmer/render/` and
`../glimmer/themes/` define the raw values the styling rules forbid elsewhere, so
running them framework-wide would flag the definitions, not violations. An
`image/color` literal in `../glimmer/core/` is clean; the same literal in `../glimmer/inputs/` is
a `raw-color` finding.

## The discipline rules

- **`leaky-import`** (Blocking): a Framework-tier file must not import a
  downstream consumer (`example.com/garnish/...`). glimmer never references
  the applications built on it — no leaky abstractions. Consumer-tier files
  are not checked: garnish importing garnish is normal.
- **`no-runtime-reflect`** (Blocking): no Go file of either repository may
  import `reflect`. An import implies use (an unused import would not
  compile), and a mere mention of the word in a doc comment carries no
  import and is correctly ignored. See the section below for the two sides.

`leaky-import` honours `// conformance:ignore <rule>` like every other
rule, and `Config.Exemptions` the same way. `no-runtime-reflect` does not:
it has no exemption and no backlog (see below).

## make-constructor

Production widgets construct through `New*` — the catalog rule and every
runtime rule match `New` constructors, so a widget born from anything else
is invisible to them. `Make*` is reserved for review mutants: temporary
defect carriers in files named `*_mut.go` or `*_mut_<operator>.go`, which
the suite never reads.

**`make-constructor`** (Blocking, RLWeight `0.10`) flags a top-level
function declaration whose name is `Make` followed by an upper-case letter,
in any tier, in any file the walk reads:

- Flagged: `func MakeChip() *Chip` in a normal file.
- Clean: `func makeRow()` (unexported), `func (c *C) MakeThing()` (a
  method, not a constructor), `func Maker()` (lower-case after `Make`),
  `func NewChip(id string)` (the production convention), and anything in a
  `*_mut*.go` file (never read).

Fix: name the constructor `New<Widget>` so the catalog and runtime rules
see it. If the `Make*` shape is the defect under review, put it in a
mutant file instead.

## `no-runtime-reflect`: both repositories, no exemption

**glimmer (Framework tier).** A Framework-tier file must not import
`reflect`. glimmer runs in the browser as standard Go for js/wasm, where a
reflective method lookup defeats the linker's dead-method removal, so
framework APIs use typed closures or codegen.

**garnish (every directory).** Every non-test Go file of garnish must not
import `reflect` either. The rule is not scoped to a list of roots: it walks
the repository, so `app`, `cards`, `pages`, `widgets`, `cmd`, `conformance`,
`scripts` and any directory added later are covered without a code change.
It skips `.git`, hidden directories and `testdata`, and reads every file it
does reach whatever its build tags are — the walk parses bytes and never
loads a package, so a `//go:build js` or `!js` file is read like any other.
A renamed import (`import r "reflect"`) and a blank import (`import _
"reflect"`) are findings too: the path is what counts.

The three reasons, in the order they bite:

1. **The linker keeps every method.** A reflective method lookup anywhere in
   the program makes the Go linker keep every exported method of every type;
   it cost about 20 MB of the browser binary. garnish links the same browser
   build as glimmer (`scripts/build-webapp.sh`), so a lookup in a garnish
   package pays the same bill.
2. **TinyGo does not support all of reflect.** The browser build's toolchain
   implements a subset; a garnish file that reaches for the rest compiles on
   the desktop and fails, or silently misbehaves, in the browser.
3. **A type error should show when compiling.** Reflection turns a type
   mistake into a runtime surprise. A type switch, a generated table (see
   `cmd/genwidgetschema`) or a typed closure is checked by the compiler, and
   the finding's message names those three means.

**Test files are not checked, on purpose.** A `_test.go` file is not shipped:
a test may compare against `reflect.DeepEqual` to pin a hand-written helper
(`app/models` keeps `Equal`, a hand-written comparison whose contract is
`reflect.DeepEqual`), and none of that lands in the binary. Review mutants (`*_mut.go`, `*_mut_<op>.go`) are skipped for the same
reason the shared walk skips them — they are temporary defect carriers for
live adjudication, never shipped.

**There is no exemption, no backlog and no `// conformance:ignore` for this
rule.** A garnish file that imports reflect is fixed, not excused: an entry
would excuse that file forever and the next regression there would land
silently. `TestNoRuntimeReflectHasNoExemption` fails if the rule grows an
entry in `defaultExemptions`, a backlog, or a Config exemption that changes
its result.

Fix a finding by replacing the reflective use: a type switch over the
concrete types, a table the generator emits, or a typed closure stored where
the reflective dispatch used to be.

## The gate

`TestFrameworkDisciplineCoversEveryGlimmerPackage`
(`conformance/frameworkwide_test.go`) runs `RunAll` over
`FrameworkWideConfig` and fails on any Blocking finding; it logs each
finding as `[rule] path:line: message`. `GLIMMER_SRC` resolves the same way
as `TestConformance`. `TestFrameworkWideConfigReachesNonWidgetPackages`
pins the root set (`core`, `theme`, `render`, `layout` in; `inputs` out)
and that every rule but the two discipline rules plus `scan` is disabled.
