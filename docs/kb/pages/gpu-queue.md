# garnish / pages / gpu-queue

The GPU page answers three questions about the machine's compute in one
tree: where does each piece of work sit, which resources would take it,
and which rule sent it there. Resources are the first level — each card
by its display name, then CPU, Cloud, Unassigned and Waiting. Under a
resource the work is grouped, the groups hold rows, and a queued row
names every resource that could run it. Dragging a queued row reorders it
or moves it to another card; a rule is edited in the pane beside the tree.

<!-- Repo-side source for the server page garnish/pages/gpu-queue.md.
     Edit HERE and push with kbupload (root docs/kb/pages, dest prefix
     "garnish/pages"); the server copy is replaced wholesale on upload. -->

## Where it comes from

Everything on the page is one reply from mci's `gpu.queue` handler: the
cards (inventory, `accepts`, `held_by`), the placement `rules`, the
running, queued and parked jobs (each queued job with its `fits` and the
`rule` that placed it), the resident skills, the telemetry rings and the
cloud allowance. The page keeps no scheduling logic of its own and edits
nothing locally: every change is one call to mci, and the tree re-renders
from the reply. The page fetches when it shows and every 15 seconds while
it stays on screen; the Reload button fetches now.

## The tree

Columns: **Job** (the row's name), **Kind**, **Tier**, **Skill**,
**Wait/Elapsed**, **Fits**.

| Level | What it is | Notable cells |
| --- | --- | --- |
| Resource | A card, CPU, Cloud, Unassigned or Waiting | Skill: the skills resident on the card. Fits: memory and load (`14.9 / 16.0 GB · 94%`), or Cloud's allowance (`45% of 5h spent`, `no credential`) |
| Group | Resident, Routes here, Running, Queued — with a count | — |
| Resident | A skill the card keeps loaded | Kind: the lane it serves |
| Routes here | One row per placement rule that names this card (the card's `accepts`) | Kind and Skill: what the rule matches (`any` for everything); Tier: its override; Fits: its lane |
| Running | An in-flight job holding the resource | Wait/Elapsed: how long it has run |
| Queued | Waiting work in drain order | Wait/Elapsed: time queued. **Fits: the resources that take the job** |

Resident and Routes here start folded; Running and Queued start open.
Opening or folding a group survives the 15-second refresh. The grid keeps its
carets and indentation: the Table variant's flattening is switched back off,
because this tree is a hierarchy.

### Which resource a queued job sits under

CPU and cloud work sit under their lanes. A pinned job sits under the card
it is pinned to (matched by UUID, which survives the index reordering
across reboots). Any other job sits under the card its placing rule
targets: the job's `rule` is the rendering the server gives the rule that
placed it (`kind|skill|lane→card`), and the page finds that rule in the
policy — it never re-implements the server's glob matching. A rule with no
card of its own targets the card hosting its lane's resident skill. A job no rule
matches reads under **Unassigned** ("add a rule or load the skill"), except
small-lane work, which still reads on the small skill's card, as the
server runs it. **Waiting** holds keys parked on remote work: visible,
holding no worker, neither draggable nor deletable.

## The detail pane

Clicking a row fills the pane to the right; clicking a group, a resident
skill, CPU or Cloud keeps what is showing.

- **A job** — its kind, tier, lane, skill, how it was placed (`pinned to
  <card>`, the rule, or `no rule matches`), its wait, and the **full fits
  table**: one row per resource, yes or no, and the server's reason for
  every no (`needs 14 GB, card has 6`). A running job has already
  chosen, so it shows its facts and no fits table. A bug job
  (`bug:<id>:<state>`) offers an *Open ticket* link when the shell has
  given the page a route to the ticket surface (`OnOpenTicket`); with no
  route the link is hidden.
- **A card** — memory, temperature, power, resident skills, how many rules
  route here, which running training or eval job holds the whole card,
  its queue depth, and three sparklines (utilization, memory, temperature)
  from the card's samples.
- **A rule** — the rule form, below.

Above the tree a strip of three charts shows utilization, memory and
spillover, one series per card (spillover: per resident model). A failed
poll never blanks them.

## Moving work

| Gesture | What it does | Handler |
| --- | --- | --- |
| Drag a queued row onto another row of its tier group | Reorder within the group | `gpu.move` (`to: position`, index counted without the dragged row; below the last row is the back) |
| Drag a queued row onto another resource's Queued group — its header or a row in it | Pin the job to that card | `gpu.retarget` with the card's `gpu_uuid` |
| Row kebab: *Tier: …* | Change the job's tier (the current tier is not offered) | `gpu.retarget` with `tier` |
| Row kebab: *Unpin* (pinned jobs only) | Return the job to the policy's routing | `gpu.retarget` with `unpin` |
| Row kebab: *Remove* | Drop the queued job | `gpu.remove` |
| Rule form: Save, Delete; header *New rule* | Edit the policy | `gpu.placement.set` with the **whole** rule list |
| Reload; the 15-second poll | Refetch | `gpu.queue` |

A drop is offered only where the server will take it. A retarget needs the
destination to be a card in the job's own `fits` with `ok` true; hovering a
card the job does not fit shows no gap and a drop there does nothing, so
the server's refusal is not how a person finds out. Running rows lift like
any row but land nowhere; headers, groups, rules and parked rows are not
drag sources and refuse every drop. The kebab appears only on queued rows
and lists only the actions that row can take; it is the one way to remove a
job (the tree's own hover ✕ is off — it would squeeze the kebab to a sliver).

When the server does refuse — a stale view, a card that stopped fitting —
the reason reads in the status line (`Couldn't move that job: … does not
fit gpu1: needs 14 GB, card has 6 — nothing was moved`) and the tree stays as
the server last said it.

## The rule form

A rule routes unpinned work: the first rule whose kind, skill glob and lane
match a job names the resource it runs on. A pin beats every rule, and a
rule never places a job where the fits say no.

| Field | Meaning |
| --- | --- |
| Kind | `any kind`, `training`, `eval` or `inference` |
| Skill pattern | A glob over the job's skill (`code-*`); empty matches everything |
| Lane | `cpu`, `gpu`, `cloud` or `small` — always matched exactly, there is no any-lane |
| Target resource | `lane default`, or a card (by UUID, shown by name) |
| Tier | `no override`, or the tier the job is admitted at |
| VRAM estimate (MB) | The need assumed for jobs this rule places; 0 leaves the kind default |

Save posts the whole list with this rule replaced (or appended, for a new
one); Delete posts the list without it, and appears only on a rule that
exists. The server validates the list against the live inventory and a
refusal names the rule (`rule 2 (…): unknown card …`) in the status line,
leaving the old policy in force and the form as typed. A saved policy
refetches the page, because every card's *Routes here* and every job's
placement moved with it. A target card the inventory no longer lists stays
selectable as its UUID, so saving an untouched form never rewrites a rule.

## Absence

- **mci not answering** — an error banner ("mci is not answering. The GPU
  queue cannot be read."), the reason in the status line, and the last
  render kept; the next good fetch clears it.
- **No cards** (no `nvidia-smi`) — the tree holds Cloud, plus CPU and
  Unassigned when they have work.
- **Cloud with no credential** reads `no credential`, never a bare zero
  that looks like an exhausted allowance. A budgeted Cloud reads the
  share spent and any deferrals.
- **No fits from the server** (an older mci) — the Fits cell is blank; a job
  nothing takes reads `none`.
- **Nothing parked** — no Waiting resource and no chip; with parked work
  the header chip counts it (`3 parked`).
- **No rules** — every card's Routes here group reads `(0)`.

## What the page does not do

The design draws a *paused* chip and a Pause action for training rows. mci
serves no pause handler and no paused count, so the page offers neither:
the chip counts parked keys instead, and there is no Pause. A job's
script and spec are not in the `gpu.queue` reply, so the job pane shows the
job's own columns and its placement rather than its command line. Both
return when mci serves them.

## Requirements

```omni-table
query: table
table: requirements
columns: [title, origin, coverageState]
hierarchy: parentId
insertDefaults: {"component": "garnish/pages/gpu-queue"}
filter: {"component": {"_in": ["garnish", "garnish/pages", "garnish/pages/gpu-queue"]}}
```
