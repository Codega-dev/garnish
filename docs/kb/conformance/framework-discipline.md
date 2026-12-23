# framework-discipline: rules that cover every glimmer package

Two conformance rules guard the framework as a whole, not just its widget
packages, and a third keeps the `New*` constructor convention honest. This
page covers the two scopes and the `make-constructor` rule. The checks live
in `conformance/imports.go` (`leaky-import`), `conformance/noreflect.go`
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
- **`no-runtime-reflect`** (Blocking): a Framework-tier file must not import
  `reflect`. glimmer runs in the browser as standard Go for js/wasm, where
  a reflective method lookup defeats the linker's dead-method removal, so
  framework APIs use typed closures or codegen. An import implies use (an
  unused import would not compile), and a mere mention of the word in a doc
  comment carries no import and is correctly ignored. Consumer-tier files
  are exempt: garnish desktop is not the wasm target.

Both rules honour `// conformance:ignore <rule>` like every other rule,
and `Config.Exemptions` the same way.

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

## The gate

`TestFrameworkDisciplineCoversEveryGlimmerPackage`
(`conformance/frameworkwide_test.go`) runs `RunAll` over
`FrameworkWideConfig` and fails on any Blocking finding; it logs each
finding as `[rule] path:line: message`. `GLIMMER_SRC` resolves the same way
as `TestConformance`. `TestFrameworkWideConfigReachesNonWidgetPackages`
pins the root set (`core`, `theme`, `render`, `layout` in; `inputs` out)
and that every rule but the two discipline rules plus `scan` is disabled.
