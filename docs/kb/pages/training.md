# garnish / pages / training

The Training page is about one thing: a run ticket. A run table lists
every SFT run newest first; selecting a row hands that one ticket to a
vertical Stepper whose rail is the run kind's workflow, and each step
is its own card reading the same ticket. Nothing on the page is a
dataset, a corpus, or a model: those are columns of the run, or files
the run names.

<!-- Repo-side source for the server page garnish/pages/training.md.
     Edit HERE and push with kbupload (root docs/kb/pages, dest prefix
     "garnish/pages"); the server copy is replaced wholesale on upload. -->

## The run is the subject

A run is one row of the `sftTrainings` ticket kind: a dataset file, a
base model, an out dir, the adopt floor a person set at filing, and the
stage outputs the driver writes as the run advances (holdout file,
baseline and tuned scores, worst class, misfits open, the GPU job key,
the two per-row eval files) plus a `data` side-channel. A stage that
has not run leaves its columns null, and null reads as "not reached",
never as zero.

The table binds that list through a dataset (`TrainingRunsTableDataset`):
title, dataset, base, state (the workflow state's name, through the
relation), Baseline → Tuned, worst class, misfits open, filed. The
three computed or nullable columns render through a function column
(`runScoreSpan`, `runDash`) so an absent score reads "—".

## One record, one scope

Selecting a row points the Stepper's record scope at the ticket id. The
scope fetches that one row (every column the cards read, plus the
state through its relation) and applies it once: the run head fills,
the rail syncs, and every card refills. Per-card record scopes were
rejected on purpose: thirteen scopes would be thirteen fetches of the
same row, and the cards would disagree for a frame whenever it
changed. The scope is wired in the page's own code, not in the
designer's generated record form, because that form binds a widget to
a column and this page fills a whole run from one row.

Evidence the row does not carry loads once the row has landed, off the
UI thread, and refills the cards again: the run's `holdoutScores`, the
open Labels queue, the per-stratum counts of the run's files, and the
GPU queue view. A result that arrives for a run the person has already
left is dropped.

## The rail is the kind's workflow

The Stepper's steps are the kind's thirteen states in the order the
kind seeds them — spec, planning, generating, holdout, baseline,
budget, training, mining, misfits, comparing, adopting, done,
withdrawn. A step's key is its state name; the labels and membership
come from the same workflow-states source the other rails use, so a
state the server adds appears and a state it removes drops. If the
states cannot be read, the designed rail stands.

Selecting a run syncs the rail: every earlier step completed, the
run's own state active, the later ones pending. A withdrawn run
completes only the steps its recorded outputs prove it passed.
Clicking a completed step shows that step's card and changes nothing:
the rail is a view of the workflow, and only a decision button moves a
run. Each step carries one live caption, computed from the record and
the evidence (for example `micro 0.920 / macro 0.702` for baseline,
`154 open` for misfits); a step the run has not reached reads "not
reached".

## One card per step

Each step is a file, `cards/training_<state>.glimmer.go`, with a
sibling `.go` declaring the card type and its `Refill(run, scores,
labels)`. The card is the design's Outlined `stage-<state>` Card; the
children are declared flat in Build and the constructor seats them onto
the Card's body and actions row. Every card reads "Not reached." until
the run has got that far, then shows its evidence:

- **Spec** — the dataset file counted by stratum (family from the
  finder table when the file is in it). Accept spec and Withdraw show
  only while the run is in spec.
- **Planning** — the quotas planning derives (100 train and 30 holdout
  per stratum, the training philosophy's numbers) against the file's
  strata, and the GPU-hours cap. The busy indicator shows only while
  the run is in planning.
- **Generating** — the file against the quotas: have, quota, missing.
  The step generates nothing; it parks while a stratum is missing.
- **Holdout** — train and holdout rows per stratum against the target,
  filtered by Floor and Ceiling (a bound of 0 is no bound). Once a
  model has scored, the scored cells' row counts are the holdout counts,
  and with no dataset file on disk the table still lists the scored
  strata. The train-mix warning reads the spread of the strata's shares
  of the train rows: no model has scored when the split happens, so the
  gap to read is the composition, not an accuracy.
- **Baseline** — the base side of `holdoutScores`, worst cell first,
  with micro (hits over rows) and macro (mean of the cells).
- **Budget** — the discriminating budget in the run's data: separating
  rows against the bands the rule box states (80 or more adequate,
  fewer than 20 weak) and the route the band implies.
- **Training** — the job key from the ticket, and from the GPU queue
  the card, elapsed time, or place in line. The progress bar needs a
  recorded step and total.
- **Mining** — the pilot's note, while a run is parked in it. A run past
  mining may or may not have taken the route, and the ticket does not
  say which.
- **Misfits** — the open Labels tickets whose training set is the run's
  dataset, by family and stratum. Relabelled and Carve-out read "—":
  nothing records them per stratum.
- **Comparing** — both sides of `holdoutScores` joined by cell, with
  the delta; tuned micro and macro; the McNemar line; and a warning
  when fewer than 20 items are discordant ("not significant" is not
  "equal").
- **Adopting** — a checklist read from the ticket: the worst class at
  or above the floor filed with the run, the tuned mean score at or
  above 0.85, the McNemar verdict, provenance. Adopt shows only when
  every item passes; an absent value fails its item, so an unmeasured
  run is never offered adoption. Next arm and Withdraw show while the
  run waits here.
- **Done** — the model dir and the scores it was adopted on.
- **Withdrawn** — the reason recorded for the withdrawal.

## Where each number comes from

- **Columns of the run ticket.** Everything in the run head, the table,
  and the adopt checklist's floor and scores.
- **`holdoutScores`.** One query filtered by the run id: family,
  stratum, side (`base` or `tuned`), rows, hits, accuracy, and for the
  widget family compile and mean score. The baseline, holdout and
  comparing steps read it.
- **`labels`.** The open Labels tickets for the run's dataset, grouped
  by family and stratum, for the misfits step and its caption.
- **The files on disk.** The run's dataset file and holdout file, counted
  per stratum without being loaded whole, from the corpus directory
  (the `corpusDir` key of garnish's settings file,
  `<user config dir>/garnish/settings.json`, else the sibling mci checkout).
- **The GPU queue.** The GPU strip, and where the training job stands.
- **The `data` side-channel.** The keys the page reads, which the
  training driver is expected to write: `mcnemar.p`, `mcnemar.discordant`,
  `mcnemar.adopt`, `provenance.stamped`, `provenance.rows`,
  `budget.separating`, `budget.unmatched`, `caps.gpuHours`,
  `withdrawn.reason`, and `training.step`, `training.steps`,
  `training.epoch`, `training.epochs`, `training.loss`. Until the driver
  writes a key its line reads "—".

## What the buttons do

Every decision calls `runsfeed.Feed.Transition`, which moves the run as
the signed-in user: it resolves the target state id by name and writes
it with the kind's own update mutation (`updateSftTrainings`). A reason,
when one was asked (Withdraw), rides in the same mutation under
`data.<target>.reason`, every other `data` key kept. The server checks
the edge, the caller's roles and the guard, and logs the move whether it
is allowed or denied. A refusal's own message lands in the status banner
and nothing moves; an allowed move reloads the run so the rail follows.

New run opens a dialog (dataset file, base model, out dir, adopt floor)
and files a ticket in the kind's entry state, titled "SFT <dataset> on
<base>". Filing the same dataset and base twice names the collision
instead of stacking a ticket, the way `mci sft file` does. Reload
re-reads the table, the run, the rail and the GPU strip.

## Absence

One banner carries the page's absences. With no server configured it says
so and no run is shown; with a server and no runs it says no run has been
filed yet; a failed read names what failed. A step the run has not
reached says "Not reached."; every number the record does not carry
reads "—". A control that cannot act is not drawn: Pause and Resume stay
hidden because the GPU queue offers no pause route, and the ticket,
GPU queue and Labels queue links show only once the shell has handed the
page their routes through `Wire`.

## Provenance

The page is built from the `training-console` design round: its
anatomy is the contract, and the glimmer files keep its ids. Where the
hand-built page differs from the anatomy, it says so: the three
contract boxes carry their sentence in a Label inside the box (no
Container takes text), `page` is a Container under the receiver so the
root row has a construction, each card sits in a Container step so the
designer's round trip keeps the step's label and key, and the status
banner, the dialog's error alert and the per-card "Not reached." note are
additions the design did not draw.

The training-console pages were retired in October 2026 (commit 2da1eed);
their content lives in the step cards. A pagecheck finding filed against
`pages/training_console_*.glimmer.go` maps to the
`cards/training_<state>.glimmer.go` card for that state. Long
single-sentence labels on those cards (rule text, route, note, reason) wrap
rather than clip: the text arrives at runtime, so the headless scan sees them
empty and the card's own tests pin the wrapping. The successors are also
pinned against the clipping rule: `conformance/pagecheck/training_budget_test.go`
for the budget card (bug edbea205) and
`TestTraining_ComparingPaneHasNoClippingFinding` for the comparing pane (bug
b9259624).
