# hand-compose: data rows stamp, conditional structure declares, the rest is counted

The `hand-compose` conformance rule keeps hand-built composition visible to
the designer: every child-attaching method glimmer exposes belongs in the
designer-owned `.glimmer.go` `Build()` (or the generated `bindData`). The
method set is derived from glimmer's source at test time (`GLIMMER_SRC`):
every exported method whose parameters take `core.Widget` or a slice of one
and attach, replace or remove a child — `AddChild`, `InsertChild`,
`RemoveChild`, `SetChildren`, `ClearChildren`, `DetachChild`,
`DetachChildren`, `SetContent`, `SetTrailing`, `AddTab`, `AddPage`,
`AddAction`, `Add`/`AddAt` on a grid layout, and any new attaching method
glimmer adds — minus a short explicit list of non-composition methods
(`SetSource` is the sanctioned data-row seam; pure setters take no widget).
A genuinely dynamic add carries
`// hand-compose: dynamic <reason> YYYY-MM-DD` on its own line or the line
above; a marker without a date does not silence the rule.

The method-set widening surfaced 199 pre-existing composition findings
across 64 files. They are recorded as exact per-file counts in
`conformance/handcompose_backlog.go` (`handComposeFindingsBacklog`) and stay
Advisory within their entry; no production call site was moved in the
widening task.

## Gate: every unmarked site blocks

- **Scope: every consumer file** — `cards/` as much as `pages/` and
  `widgets/`. Until 2026-11-14 the rule only scanned paths containing
  `pages/` or `widgets/`, so `cards/` (43 files, 314 sites) was never
  checked. Composition moved into a plain-Go `cards/` helper function
  (`PrintSection`, `WikiDialogRoot`, `ConditionNameCell`, …) is therefore
  no longer compliant: "declared once as a card" means a card with its own
  `.glimmer.go` `Build()`, not a Go function that calls `AddChild`.
- **Every unmarked composition site blocks**, except the exact baseline for
  the sites that existed when the method set widened. `handComposeFindingsBacklog`
  lists those 199 sites across 64 files by exact per-file count: a file's
  findings within its entry stay Advisory, while a finding in an unlisted
  file or past its entry is Blocking. `TestHandComposeFindingsBacklogExact`
  fails on an unlisted finding, on a count that rose, and on a stale or
  too-high entry. The map may only shrink; new code composes in a
  `.glimmer.go` from the start and never adds an entry.
- The rule allows only document-driven composition (section
  **Document-driven composition** below), composition inside `Build()` and
  the generated `bindData` of a `.glimmer.go`, and genuinely dynamic adds
  carrying the dated `// hand-compose: dynamic <reason> YYYY-MM-DD` marker.
  Those markers are counted in the shrink-only `handComposeBacklog` map in
  `conformance/handcompose_backlog.go` (`TestHandComposeBacklogShrinkOnly`
  fails if a file's count rises or falls, or a file appears that is not
  listed). `data` and `conditional` markers name a fix, not an exemption,
  and block. `SetContent` is an attaching method too and is covered.
- **Receivers and method signatures are type-checked** (2026-12-05):
  composition is a call whose selected method is one of the derived
  attaching methods and whose signature takes `core.Widget` (or a slice of
  it), so `models.Document.AddChild` (a model edit) and same-named methods
  such as `time.Time.Add` or `FileExplorer.SetRoot(string)` are not
  reported. A call whose selection cannot be resolved is still reported.
  Directories with in-scope files (not `.glimmer.go` or `widgets/canvas.go`)
  are loaded for the type check, with the `shots` build tag enabled so the
  shot scenes resolve too. The type check is compiled out of the browser
  build: the js build stubs it (`conformance/handcompose_types_js.go`), so
  every call stays flagged there.
- **Whole-file exemptions:** only `widgets/canvas.go` remains exempt, with a
  written reason in `handComposeExemptFiles`: the designer canvas builds the
  edited document's widgets from runtime data, so a line count would be
  meaningless. The old `*_shot.go` whole-file exemption is gone; shot scenes
  are counted in the findings backlog like every other file.
- **Inside a `.glimmer.go` only `Build()` and the generated `bindData` compose** (2026-12-05). A template or helper function in the `.glimmer.go` that calls any attaching method is flagged like one in a plain `.go`: the designer reads `Build()` only.

The "Blocking is precise, not blanket" deviation recorded below is
superseded by this section.

## Converting a file off hand-built composition

Done when the file has **zero** unmarked composition sites (or only its
exact findings-backlog baseline): its tree is declared in a `.glimmer.go`
`Build()` and the plain `.go` keeps only behaviour. Runtime content is
composition too — declare the alternatives, stamp rows through `SetSource`,
or mark a genuinely dynamic swap — see **Content chosen at runtime** below.

1. **Read first.** glimmer `../glimmer/docs/kb/glimmer-files-and-catalog.md` (the
   `.glimmer.go` form: Build + Wires + Data, and the `SetSource` seam for
   data-driven containers), `../glimmer/docs/kb/widget-grammar.md` (paint vs compose),
   `../glimmer/docs/kb/core-widget-model.md` (containers that keep children in fields);
   garnish    `docs/kb/conventions.md`. Worked example of the declared-template form: a
   container whose first child in `Build()` is the row prototype, fed by a
   `Data` dataset with `SourceFunc` plus `ItemBindings` / `ItemWires` — see
   `cards/column_schema_form.go` + `cards/column_schema_form.glimmer.go`.
2. **Inventory the sites.** `go test ./conformance -run 'TestConformance$' -v
   2>&1 | grep hand-compose | grep <file>` lists each `AddChild` /
   `InsertChild` / `RemoveChild` (and any other attaching method from the
   derived set: `SetContent`, `SetChildren`, `AddTab`, `AddAction`, ...).
   Classify each one:
   - *static structure* → declare it in `Build()`;
   - *conditional structure* (sometimes hidden) → declare it in `Build()`,
     toggle with `SetVisible` from the wiring;
   - *data rows* (one child per item, rebuilt when data changes, including the
     clear-then-re-add loop) → a `Container` fed through `SetSource` with a
     slice source; the row template is declared in `Build()` as the
     container's first child and stamped through a function-source dataset's
     `ItemBindings` / `ItemWires`, or is its own card **with its own
     `.glimmer.go`** whose list is fed the same way; never a template
     function in the `.glimmer.go`;
   - *a single child swapped at runtime* (a host showing one of several
     views) → declare every alternative in `Build()` and toggle visibility,
     or stamp it through `SetSource`.
3. **Draft with glimmerize, merge by hand.** `go run ./cmd/glimmerize -dir
   cards -type <Type> -out <scratch dir>` drafts the `.glimmer.go` and the
   rewritten behaviour methods. Never pass `-w`. It refuses data-driven loops
   (computed ids); those become `SetSource` stamping by hand.
4. **Constructor:** `New<Type>` calls `Build()` and then the wiring; behaviour
   finds its widgets through fields Build assigns or by id. No child-list
   mutation remains outside the `.glimmer.go`.
5. **Check:** `go run ./cmd/glimmerize -dir cards -type <Type> -check`
   (designer-open parse, save round-trip, wire coverage) passes; the mci
   `glimmer_lint` tool, when available, reports ok.
6. **Prove behaviour is unchanged:** existing tests and goldens pass
   unmodified. Add a test that builds the widget, feeds it representative data
   (for stamped rows: several rows, then fewer, then none) and asserts the
   child ids it shows.
7. **Gate:** `go build ./... && go vet ./... && go test -short ./...`, then
   `go test ./conformance -run 'HandCompose|TestConformance$' -v`: no
   hand-compose finding.

Never, in a conversion:
- edit anything under `conformance/` (the dynamic-marker backlog and the
  exemptions are pruned in a separate pass);
- add a `// hand-compose:` marker of any kind;
- move the composition into another plain-`.go` helper, in any directory:
  the rule follows it there;
- move the composition into a non-`Build` function of a `.glimmer.go`.
- change an exported constructor or method signature used outside the
  plan's surface.

## History

Audit (2026-10-16) found 86 `dynamic` markers across 14 files. When
exemptions outnumber the compliant cases, the rule does not describe the
code — so the markers were classified into three kinds, and only the third
kind is a real exemption. Conversion (Plan 40, 2026-10-16) removed every
`data` and `conditional` marker: 20 `dynamic` markers remain across 8
files (see As-built below), all in the shrink-only backlog.

- **data**: rows built at runtime from a list (routes, guards, conditions,
  schema fields, list items, rule cells). The fix is a stamped `Container`
  fed through `SetSource` with a slice source; the row template is declared
  once (in the `.glimmer.go`, or as a card). These markers name a fix, not
  an exemption.
- **conditional**: static structure built in code only because it is
  sometimes hidden (section skeleton, banners, hints, footers, per-selection
  sections). The fix is to declare the widget in the owning `.glimmer.go`
  `Build()` and toggle it with `SetVisible` from the wiring. These markers
  name a fix, not an exemption.
- **dynamic**: genuinely dynamic composition — programmatic widgets/pages
  with no `.glimmer.go` by design, rule-editor cells, panel assembly, the
  step body mounted by the shell. This count must only fall, enforced by
  `conformance/handcompose_backlog.go` (shrink-only `file → count` map).

Marker grammar: `// hand-compose: dynamic|data|conditional <reason>
YYYY-MM-DD`. After conversion only `dynamic` markers remain;
`conformance/handcompose.go` rejects `data` and `conditional` markers as
BLOCKING findings (they name a fix, not an exemption), and the rule is
registered blocking. Unmarked composition stays ADVISORY — the heuristic
may false-positive on scaffolding the designer genuinely cannot own, so
only precise violations block CI (see Severity split below).

## As-built (2026-10-16, 20 dynamic markers across 8 files)

Every converted site renders the same rows as before (a test per
converted file feeds the source and counts stamped children).

| file | was | now | how |
|---|---|---|---|
| cards/workflow_state_panel.go | 37 | 0 | guard rows + route rows stamp via `Container.SetSource` over sync slice sources (`guardRowsSource`, `routeRowsSource`); routing skeleton + scroll wrap declared in `workflow_state_panel.glimmer.go` `Build()` |
| cards/fieldeditors.go | 4 | 2 | list rows stamp via `SetSource` + `SetTrailing` add button; 2 markers remain inside the row template |
| cards/field_conditions.go | 9 | 0 | name cell + editor body declared once as cards (`ConditionNameCell`, `ConditionEditorBody`); per-open variability rides the arguments |
| cards/pluginconfig.go | 7 | 0 | field rows stamp via `SetSource` over field names with a card row shell (`NewPluginFieldRow` / `BindPluginFieldRow`); chrome declared once (`BuildPluginFormChrome`) and toggled with `SetVisible` |
| cards/variants_rules.go | 3 | 0 | action cluster declared once as a card (`RuleActionCluster`) |
| cards/variants_descendants.go | 4 | 0 | same shared card (4-button shape) |
| pages/inspector_print.go | 3 | 0 | print section assembled once by a card (`PrintSection`) — the section rebuilds per selection, so no single `Build()` owns its content |
| pages/wiki_drafts.go, wiki_history.go | 2+2 | 1+1 | stale markers deleted; dialog roots assembled by a card (`WikiDialogRoot`); toolbar installs keep adjacent `dynamic` markers |
| pages/wiki_print.go | 1 (+1 non-grammar) | 2 | non-grammar marker fixed to the grammar and moved adjacent; toolbar install keeps its marker |
| pages/wiki_save.go | 3 | 3 | toolbar bar/label/save installs, all adjacent and genuine |
| cards/print_preview.go | 5 | 5 | programmatic pager, no `.glimmer.go` by design |
| pages/printing.go | 5 | 5 | pure-Go help page, no `.glimmer.go` by design |
| pages/configure_binding.go | 1 | 1 | step body mounted by the shell |

Two deliberate deviations from the plan text, both in the direction the
plan points:

- **Cards instead of `Build()` where no `Build()` can own the content.**
  The condition editor popover, the print section, the plugin form
  chrome, and the wiki dialog roots rebuild per open/selection/schema
  around per-instance closures — a persistent `Build()` declaration
  with `SetVisible` cannot rebind them (subscriptions would stack, like
  the chrome-drain problem `fillInspectorScaffold` documents). Their
  structure never varies, so it is declared once in `cards/` and the
  variability rides the arguments — the same "row template as a card"
  the plan sanctions for stamped rows.
- **Blocking is precise, not blanket.** The rule scan still reports
  ~350 unmarked composition sites as ADVISORY (pages that build
  programmatic UI the designer cannot own — dialogs, gestures,
  scaffolds). Registering the rule blocking while emitting advisory
  for the heuristic would still fail CI on those, so the gate blocks
  exactly the precise violations: `data`/`conditional` markers and
  backlog growth (`TestHandComposeBacklogShrinkOnly`). Unmarked
  composition remains advisory until each site is classified.

## Gate

`conformance/handcompose_backlog.go` holds both shrink-only `file → count`
maps: `handComposeBacklog` for the remaining `dynamic` markers
(`TestHandComposeBacklogShrinkOnly` fails if a file's count rises or falls,
or a file appears that is not listed) and `handComposeFindingsBacklog` for
the 199 composition findings surfaced by the widened method set
(`TestHandComposeFindingsBacklogExact` fails on an unlisted finding or a
stale or too-high entry). `hand-compose` is blocking for precise violations
(`data`/`conditional` markers, findings in an unlisted file or above its
entry, backlog growth); `docs/kb/conventions.md` lists it alongside
`hand-drawing` as a hard gate.

## Classification table (2026-10-16, 86 sites)

Kind `stale` guards no composition call (marker on a subscribe/constructor
line, silencing nothing) and was deleted outright.

### cards/workflow_state_panel.go — 37 sites

| site | guarded composition | kind |
|---|---|---|
| workflow_state_panel.go:91 | `p.RemoveChild(ch)` — wrap Build children into scroll | conditional |
| workflow_state_panel.go:93 | `scroll.AddChild(ch)` — same wrap | conditional |
| workflow_state_panel.go:96 | `p.AddChild(scroll)` — same wrap | conditional |
| workflow_state_panel.go:125 | `section.AddChild(title)` — routes section skeleton | conditional |
| workflow_state_panel.go:130 | `section.AddChild(cap)` — routes section skeleton | conditional |
| workflow_state_panel.go:135 | `section.AddChild(host)` — routes rows host | conditional |
| workflow_state_panel.go:141 | `section.AddChild(add)` — + route button | conditional |
| workflow_state_panel.go:143 | `section.AddChild(p.buildOtherwiseRow())` — otherwise row | conditional |
| workflow_state_panel.go:150 | `btns.AddChild(save)` — save/cancel row | conditional |
| workflow_state_panel.go:155 | `btns.AddChild(cancel)` — save/cancel row | conditional |
| workflow_state_panel.go:157 | `section.AddChild(btns)` — save/cancel row | conditional |
| workflow_state_panel.go:160 | `parent.InsertChild(section, idx)` — section placement | conditional |
| workflow_state_panel.go:164 | `p.AddChild(section)` — section fallback placement | conditional |
| workflow_state_panel.go:225 | `host.AddChild(lbl)` — selected guard move line | data |
| workflow_state_panel.go:227 | `host.AddChild(p.makeGuardEditor(tr))` — guard editor | data |
| workflow_state_panel.go:231 | `host.AddChild(hint)` — empty guard hint | data |
| workflow_state_panel.go:252 | `box.AddChild(ed)` — guard RuleEditor | data |
| workflow_state_panel.go:274 | `bar.AddChild(save)` — guard save button | data |
| workflow_state_panel.go:282 | `bar.AddChild(cancel)` — guard cancel button | data |
| workflow_state_panel.go:284 | `box.AddChild(bar)` — guard button bar | data |
| workflow_state_panel.go:341 | `host.RemoveChild(ch)` — reseed clears rows host | data |
| workflow_state_panel.go:345 | `host.AddChild(p.buildRouteRow(r))` — reseed stamps rows | data |
| workflow_state_panel.go:367 | `box.AddChild(r.ed)` — route when-editor | data |
| workflow_state_panel.go:372 | `line.AddChild(arrow)` — route arrow | data |
| workflow_state_panel.go:379 | `line.AddChild(r.dest)` — route destination picker | data |
| workflow_state_panel.go:384 | `line.AddChild(up)` — route move-up | data |
| workflow_state_panel.go:389 | `line.AddChild(down)` — route move-down | data |
| workflow_state_panel.go:394 | `line.AddChild(del)` — route delete | data |
| workflow_state_panel.go:396 | `box.AddChild(line)` — route controls line | data |
| workflow_state_panel.go:439 | `host.AddChild(p.buildRouteRow(r))` — add appends a row | data |
| workflow_state_panel.go:454 | `host.RemoveChild(d.box)` — delete drops a row | data |
| workflow_state_panel.go:481 | `host.RemoveChild(r.box)` — move detaches a row | data |
| workflow_state_panel.go:487 | `host.InsertChild(r.box, j)` — move reinserts a row | data |
| workflow_state_panel.go:516 | `row.AddChild(lab)` — otherwise label | conditional |
| workflow_state_panel.go:522 | `row.AddChild(p.fallbackEd)` — otherwise picker | conditional |
| workflow_state_panel.go:524 | `box.AddChild(row)` — otherwise row | conditional |
| workflow_state_panel.go:526 | `box.AddChild(cap)` — otherwise caption | conditional |

### cards/fieldeditors.go — 4 sites (listEditor: one text row per item + add row)

| site | guarded composition | kind |
|---|---|---|
| fieldeditors.go:264 | `row.AddChild(ti)` — item text input | data |
| fieldeditors.go:274 | `row.AddChild(del)` — item delete button | data |
| fieldeditors.go:276 | `box.AddChild(row)` — item row | data |
| fieldeditors.go:286 | `box.AddChild(add)` — trailing add row | data |

### cards/field_conditions.go — 9 sites

| site | guarded composition | kind |
|---|---|---|
| field_conditions.go:143 | `row.AddChild(label)` — name cell label | conditional |
| field_conditions.go:146 | `row.AddChild(add)` — name cell ⊕ (only with refs) | conditional |
| field_conditions.go:264 | `body.AddChild(noRefsHint(...))` — empty-schema hint | conditional |
| field_conditions.go:281 | `body.AddChild(cond)` — per-condition editor | data |
| field_conditions.go:297 | `actions.AddChild(up)` — move-up (only when i > 0) | data |
| field_conditions.go:304 | `actions.AddChild(down)` — move-down (only when not last) | data |
| field_conditions.go:312 | `actions.AddChild(spacer)` — remove alignment spacer | data |
| field_conditions.go:321 | `actions.AddChild(remove)` — remove (one-field schemas) | data |
| field_conditions.go:325 | `body.AddChild(actions)` — actions host (only when non-empty) | conditional |

### cards/pluginconfig.go — 7 sites (schema-driven config form)

| site | guarded composition | kind |
|---|---|---|
| pluginconfig.go:135 | `c.AddChild(none)` — empty-schema hint | conditional |
| pluginconfig.go:143 | `c.AddChild(off)` — offline banner | conditional |
| pluginconfig.go:157 | `c.AddChild(c.fieldTitle(f))` — per-field title | data |
| pluginconfig.go:160 | `c.AddChild(c.fieldCell(f))` — per-field editor | data |
| pluginconfig.go:165 | `c.AddChild(doc)` — per-field doc | data |
| pluginconfig.go:296 | `c.AddChild(c.status)` — footer status | conditional |
| pluginconfig.go:314 | `c.AddChild(c.saveBtn)` — footer save | conditional |

### cards/print_preview.go — 5 sites, all dynamic

Programmatic pager widget with no `.glimmer.go` by design: nav assembly
(53, 55, 57) and sheet/nav mount (59, 61).

| site | guarded composition | kind |
|---|---|---|
| print_preview.go:53 | `nav.AddChild(p.prev)` | dynamic — programmatic widget, no `.glimmer.go` by design |
| print_preview.go:55 | `nav.AddChild(p.pager)` | dynamic — programmatic widget, no `.glimmer.go` by design |
| print_preview.go:57 | `nav.AddChild(p.next)` | dynamic — programmatic widget, no `.glimmer.go` by design |
| print_preview.go:59 | `p.AddChild(p.sheet)` | dynamic — programmatic widget, no `.glimmer.go` by design |
| print_preview.go:61 | `p.AddChild(nav)` | dynamic — programmatic widget, no `.glimmer.go` by design |

### cards/variants_descendants.go — 4 sites, all data

Per-rule action cells (order is application order, movers first-class).

| site | guarded composition | kind |
|---|---|---|
| variants_descendants.go:424 | `row.AddChild(mkbtn up)` | data — per-rule action cell |
| variants_descendants.go:426 | `row.AddChild(mkbtn down)` | data — per-rule action cell |
| variants_descendants.go:428 | `row.AddChild(mkbtn add)` | data — per-rule action cell |
| variants_descendants.go:430 | `row.AddChild(mkbtn del)` | data — per-rule action cell |

### cards/variants_rules.go — 3 sites, all data

Per-rule action cells, same contract as descendants.

| site | guarded composition | kind |
|---|---|---|
| variants_rules.go:416 | `row.AddChild(mkbtn up)` | data — per-rule action cell |
| variants_rules.go:418 | `row.AddChild(mkbtn down)` | data — per-rule action cell |
| variants_rules.go:420 | `row.AddChild(mkbtn del)` | data — per-rule action cell |

### pages/configure_binding.go — 1 site, dynamic

| site | guarded composition | kind |
|---|---|---|
| configure_binding.go:556 | `page.InsertChild(body, 0)` — step body mounted by the shell | dynamic — the step body is the target's panel, mounted by the shell |

### pages/inspector_print.go — 3 sites, all conditional

Print section varies by selection; declare in the inspector `Build()`,
toggle with `SetVisible`.

| site | guarded composition | kind |
|---|---|---|
| inspector_print.go:20 | `box.AddChild(sectionHeader(...))` | conditional — inspector section varies by selection |
| inspector_print.go:22 | `box.AddChild(printBreakCheckbox before)` | conditional — inspector section varies by selection |
| inspector_print.go:24 | `box.AddChild(printBreakCheckbox after)` | conditional — inspector section varies by selection |

### pages/printing.go — 5 sites, all dynamic

Pure-Go help page with no `.glimmer.go` by design (worked example of a
structural print override).

| site | guarded composition | kind |
|---|---|---|
| printing.go:41 | `root.AddChild(ph-title)` | dynamic — programmatic page, no `.glimmer.go` by design |
| printing.go:43 | `root.AddChild(ph-pipe)` | dynamic — programmatic page, no `.glimmer.go` by design |
| printing.go:47 | `root.AddChild(ph-overrides)` | dynamic — programmatic page, no `.glimmer.go` by design |
| printing.go:52 | `root.AddChild(ph-preview)` | dynamic — programmatic page, no `.glimmer.go` by design |
| printing.go:57 | `p.AddChild(root)` | dynamic — programmatic page, no `.glimmer.go` by design |

### pages/wiki_drafts.go, wiki_history.go, wiki_print.go — stale markers

These markers sit on subscribe/constructor lines and silence nothing (the
rule only recognises `AddChild` / `InsertChild` / `RemoveChild` on the
marker line or the next). Deleted.

| site | guarded line | kind |
|---|---|---|
| wiki_drafts.go:50 | `btn.SubscribeClicked(...)` | stale |
| wiki_drafts.go:88 | `d.tree = inputs.NewTree(...)` | stale |
| wiki_history.go:51 | `btn.SubscribeClicked(...)` | stale |
| wiki_history.go:91 | `h.tree = inputs.NewTree(...)` | stale |
| wiki_print.go:94 | `save.SubscribeClicked(...)` | stale |

(`wiki_print.go:36` carries a non-grammar `print-dedicated` marker on a
constructor line; deleted with the same cleanup.)

### pages/wiki_save.go — 3 sites

| site | guarded composition | kind |
|---|---|---|
| wiki_save.go:66 | `host.InsertChild(bar, 0)` — shared toolbar, created once | dynamic — programmatic toolbar, installed once by whoever arrives first |
| wiki_save.go:83 | `bar.AddChild(l)` — shared status label, created once | dynamic — programmatic toolbar, installed once by whoever arrives first |
| wiki_save.go:99 | `save.SubscribeClicked(...)` | stale |

## Gate

`conformance/handcompose_backlog.go` holds the shrink-only `file → count`
map of the remaining `dynamic` markers (`handComposeBacklog`,
`TestHandComposeBacklogShrinkOnly` fails if a file's count rises or falls, or
a file appears that is not listed) and the exact per-file baseline of the
199 findings added by the widened attaching-method set
(`handComposeFindingsBacklog`, `TestHandComposeFindingsBacklogExact` fails on
an unlisted finding or a stale or too-high entry). `hand-compose` is blocking
for precise violations (`data`/`conditional` markers, findings in an unlisted
file or above its entry, backlog growth);

## Content chosen at runtime

Owner rule (2026-12-07), updated by the method-set widening: content is
chosen at runtime. There is no widget dedicated to it: runtime-chosen
content swaps through `Container.SetContent` on a Container declared in
`Build()` — and `SetContent` is itself an attaching method the rule now
reports, so each call site is declared, stamped or marked dynamic. Five
rules:

1. **Known alternatives** (kind views, steps, tabs, a note against content):
   declare each real alternative in `Build()`, the default visible, the rest
   declared hidden; code toggles visibility.
2. **Rows:** `Container.SetSource`.
3. **A widget known only at runtime:** a `Container` declared in `Build()`,
   filled with `Container.SetContent(w)` (`Card.SetContent` for a card body).
   Page and card code never `AddChild` / `RemoveChild` for it. `SetContent`
   mounts a widget later, so it is covered by this rule too: the call needs
   a dated `// hand-compose: dynamic` marker when the content is genuinely
   unknowable at declaration, or the content is declared/stamped instead.
4. **Empty until runtime:** `Build()` declares an `EmptyState` widget (honest
   text) as that Container's child; a runtime `SetContent` replacing it is
   covered like rule 3. Container has no EmptyTitle/EmptyHint fields.
5. **No fake sample content:** designers show the real default or an honest
   empty state — no "sample" Label, no fabricated Button, no `.sample` ids.

`SetContent(w)` removes every earlier child through `RemoveChild` (each is
unmounted and unparented, not parked), so swapping unmounts the previous
child: hold no reference expecting it to survive. A hand-written
`RemoveChild` + `AddChild` pair on one host is flagged, and `SetContent`
itself is now an attaching call the rule reports, not an exemption.

## Document-driven composition

An `AddChild` / `InsertChild` call is **document-driven**, and is not
reported, when its child argument is built from a document node that the
function received from outside. The composition is already declared in the
saved document the designer edits, so there is no hidden child for the
canvas to miss.

A node parameter is a function parameter of type `*<alias>.NodeJSON`
(where `<alias>` is the file's import name for
`example.com/garnish/app/models`). An expression is node-rooted when it is
such a parameter, `&X.Children[i]` for any index where `X` is node-rooted,
or a local variable whose single assignment is a node-rooted expression
(range variables over `X.Children` count too). A child argument is
document-built when it is a call expression one of whose arguments is
node-rooted, or a local variable whose single assignment is such a call.
A node built from a composite literal (`&models.NodeJSON{…}`) inside the
function is never node-rooted.

Examples of where this is used: `cards/materialize.go`
(`MaterializeNode`), `app/pagedesign/thumb.go`, `widgets/canvas_binding.go`
(`stampSamplePreviews` and `buildSampleInstance`), and `pages/preview.go`
(`buildOpaqueNodes`).

`docs/kb/conventions.md` lists it alongside `hand-drawing` as a hard
gate.
