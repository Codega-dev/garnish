# hand-wiring: signal subscriptions belong in the `.glimmer.go`

The `hand-wiring` conformance rule keeps signal→handler connections visible
to the designer: a `x.Subscribe<Signal>(…)` call outside the designer-owned
`.glimmer.go` is a connection the Connect tab and the wizard's Row Behaviour
step cannot show, edit, or even know exists — the page behaves, the designer
lies. The fix is a wire: move the handler body into a page method and
connect it in `Build()` (`Tree1.RowClicked → bug.SetRecordID` on the bugs
page was the migration that ended the hand-written `showBug`).

## Scope

In scope is every consumer file whose path contains `pages/` or `cards/`, or
starts with `docpage/` (the page `pages/files.go` mounts) or `wikipage/` (the wiki client on it): a card is designer-visible UI exactly like a page. Until the rule widened, only
paths containing `pages/` were checked, so `cards/` (66 files, on the order
of 280 sites) was never checked.

Out of scope:

- **`.glimmer.go` files** — the sanctioned home for wires (designer-owned
  `doc.Wires`, parsed back by `goread`).
- **`widgets/`** — a garnish widget subscribing to its own composed children
  is internal composition, not page behaviour.
- **`*_shot.go` files** — shot scaffolding stages whichever scene the
  finding at hand needs; its subscriptions are conditional by construction,
  so there is no static wire to lift (same exemption `hand-compose` takes).
- **The bare `.Subscribe(`** of a `core.Publisher` — not a widget signal;
  only the generated `Subscribe<Name>` forms count.

Tracked reference screens under `cards/refscreens/` are scanned like any other
Consumer code; they currently have no hand-wiring sites.

## Backlog and escalation

`conformance/handwiring_backlog.go` holds the shrink-only `file → count`
map of the pre-existing sites (130 files, 600 sites, snapshotted when the
rule widened to `cards/`). Every entry is the same debt with the same fix:
convert by moving the handler into a page method and connecting it as a
wire in `Build()`.

`CheckHandWiring` re-stamps findings per file: findings at or under a
listed file's count stay Advisory (debt being converted); any finding in a
file with no entry, or past its count, is Blocking with the
`above the hand-wiring backlog (new code wires in the .glimmer.go)` prefix.
New code wires in the `.glimmer.go` from the start — there is no entry to
add, and a file leaves the map when its subscriptions become wires.

`TestHandWiringBacklogShrinkOnly` fails for an entry whose count fell (lower
the entry) and for an entry whose file no longer exists (a backlog entry for
a deleted file excuses nothing). A rise is already a Blocking finding from
`CheckHandWiring` itself, so `TestConformance` fails on it.

## Ignore directive

A subscription the wire model cannot express (a non-widget event source, a
multi-statement handler) carries `// conformance:ignore hand-wiring
<reason>` on its own line or the line above (`ignoredOnLine`, the shared
line-level override in `conformance/scan.go`). It silences exactly that
site. It is the escape hatch for an intentionally off-spec line, and the
reason travels with the code — file-level exemptions stay the mechanism
for the pre-existing backlog above.

## Relation to `dual-wiring` and wire-config

- **`dual-wiring`** shares this rule's scope (`handWiringScope`: `pages/`
  or `cards/`, never `widgets/`). It is Blocking: a `(widget, signal)` subscribed in BOTH the designer doc (its
  `.glimmer.go` wires, parsed by `goread`) and hand-written code. Either
  side alone is legal — a designer wire is the ideal, a lone code
  subscription is `hand-wiring`'s advisory territory — but together they
  fire two handlers per gesture with nothing arbitrating (the plugins page
  shipped exactly this: an Enabled checkbox with a designer wire and a code
  subscription on the same Changed signal). The fix is one owner: keep the
  designer wire (or the code subscription) and remove the other.
- **wire-config** (the Connect tab surface over `doc.Wires`: sender,
  signal, handler method, case) is what both rules point at. A
  `hand-wiring` finding names behaviour the wire-config cannot see; a
  `dual-wiring` finding names behaviour the wire-config shares with code.
  Converting a file off the backlog means every entry's subscription
  becomes a wire-config entry: handler method on the page plus connection
  in `Build()`.

## Gate

`hand-wiring` is Advisory for pre-existing sites (at or under the
backlog entry) and Blocking for new wiring (unlisted files, counts past
the entry). `TestConformance` fails on any Blocking finding and logs the
Advisory population for migration.
