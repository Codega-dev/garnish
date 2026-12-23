# garnish / pages / models (Review)

The Review destination is the model-review page. `Models` (`pages/models.go`,
laid out by `pages/models.glimmer.go`) keeps the widget id `review` and is
wired once by `MainPage` (`Wire`). Its tabs cover the adjudication queue
(Labels), the architecture catalog and training queue (Runs), coverage and
holdout figures, ticket-driven live mutant previews, and claimlet text
entailment rows. `NewModels` builds the page and binds the Runs sources;
`Update` drains UI work marshalled back from fetch goroutines through
`pendingUI`.

<!-- Repo-side source for the server page garnish/pages/models.md.
     Edit HERE and push with kbupload (root docs/kb/pages, dest prefix
     "garnish/pages"); the server copy is replaced wholesale on upload. -->

## What the user can do

- **Labels:** choose a dataset set, filter and order, and step through the
  queue with Previous/Skip or `J`/`K`. Judge each row with Keep (`A`), Relabel
  real (`1`), Relabel false-positive, Drop (`D`, `X`) or drop; the two sides
  can be marked correct directly (`decideLeftCorrect`, `decideRightCorrect`).
  Toggle region marks (`annot`, `M`), zoom the preview (`P`), and ask a
  question about a finding in the inline chat (`wireAskChat`). The strata
  grid renders the last fetched strata report with per-cell conditional
  formatting (`renderStrata`, `loadStrata`).
- **Runs:** browse the architecture catalog (`loadArchCatalog`,
  `renderArchCatalog`), pick an architecture (`selectArch`), stage a dataset
  for it (`stageDatasetForArch`), and queue the staged composition
  (`queueTraining`, which reports that the training submit is not served
  yet). The dataset picker merges the review sets with the catalog's dataset
  names (`refreshDatasetPicker`).
- **Mutants:** when the filter is the mutants queue, load ticket-driven
  mutants (`loadMutants`), preview one live in the designer (`previewMutant`),
  and stop the preview (`stopPreviewMutant`).
- **Claims:** switch to the claimlet source (`wireClaims`), edit a premise
  (`setPremise`), and decide each claim with Keep, Drop or Relabel
  (`decideClaim`, numbers `1`–`3`), with Undo (`undoClaim`).
- Open a Review card's preview in a zoomed view (`zoomPreview`).

## Data it reads and writes

- The adjudication service through `app/adjudication`, using the server URL
  and data token from `appsettings`: `adjudication.Sets` fills the set picker,
  `adjudication.Queue` loads the queue,
  `adjudication.FetchItem` loads a row's candidate/baseline figures, and
  `adjudication.Decide` records keep/relabel/drop verdicts. Coverage and
  strata reports load through the same package.
- Ticket-backed mutants through `app/bugfeed` (the live preview rebuilds a
  staged mutant and reports on failure).
- Claimlet claims, sets and queue statistics through `app/claimfeed`.
- App settings (`appsettings.Settings`) for the connection it queries.
- The page writes verdicts back to the review service; it does not edit
  project files. It reads `mci` presence from the shell watcher and starts no
  loads while that watcher reports absent.

## States

- Loading: `loadSets` fills the set picker with a "loading" queue status,
  then `load` fetches the queue (`loadClaims` or `loadMutants` for those
  modes) and renders the card when it arrives. Labels coverage/tab wiring is
  deferred until mci presence allows loading.
- Empty: the queue pane shows its empty/placeholder state when a set has no
  items or the filter excludes them; the status line reports what was cleared
  or that nothing is staged, and a missing architecture or dataset reports
  instead of silently staging.
- Error: a failed fetch or decision sets the status banner with the failure
  (and rate-limit wording when `adjudication.IsRateLimited` matches); the
  reload button retries. A failed mutant preview or restart dialog reports on
  the page instead of leaving a half-mounted preview. While mci is absent the
  page loads nothing and shows the shell's hidden destination until mci
  attaches (`PresenceGained` reloads once).
