package pages

import (
	"image"

	"example.com/garnish/app/adjudication"
	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/bugfeed"
	"example.com/garnish/app/claimfeed"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

// Models is the model-training page: datasets and their label strata
// (Labels), the architecture catalog and training queue (Runs), and the
// per-model holdout figures (Holdout). It grows out of the old
// adjudication Review page: the queue judges one training row at a time —
// candidate beside baseline, finding text, oracle verdict — with
// single-keystroke keep / relabel / drop, and that queue now lives under
// Labels.
//
// **invariant:** widget state is mutated only on the UI goroutine — fetch
// goroutines marshal every mutation through pendingUI, drained by Update
// each frame (the Assistant discipline).
type Models struct {
	*core.BaseWidget
	pendingUI chan func()

	items []adjudication.QueueItem
	nodes []*inputs.TreeNode
	at    int

	set           string
	filter, order string
	view          string
	cfg           appsettings.Settings
	status        string
	// askRow is the finding the inline chat belongs to; a new row clears it.
	askRow string
	// actionsWired guards wireActions: the question row lives in the panel's
	// Build now, so a second run would stack duplicate subscriptions.
	actionsWired bool

	// mutants mode: ticket-driven live previews instead of training rows.
	mutants []bugfeed.Mutant
	staged  map[string]bool

	// claims corpus: claimlet text entailment rows beside the visual
	// findings. claimStats is the last queue envelope (reviewed counts).
	source       string
	claims       []claimfeed.Claim
	claimStats   claimfeed.Queue
	claimSets    []claimfeed.SetInfo
	claimSet     string
	claimMode    string
	lastClaimKey string

	// runs view state: the architecture catalog from the last fetch,
	// grouped by model (see groupArchEntries). Rendered by
	// renderArchCatalog; the training submit stays unwired.
	archEntries []ArchEntry
	archSrc     *inputs.SliceSource[inputs.Row]
	datasetOpts *data.Strings
	// trainStage is the staged training composition: architecture model
	// name → dataset names to train it on (UC4). Staged client-side
	// until the submit handler exists; queueTraining reports it.
	trainStage map[string][]string
	// stagedArch is the catalog architecture the dataset picker adds
	// to — set by clicking a catalog row.
	stagedArch string
	// stagedDataset is the Runs picker selection staged by Add to run.
	stagedDataset string
	// reviewSets is the last review.sets listing, merged with the claim
	// set names into the Runs dataset picker (one picker across both
	// dataset namespaces until review.datasets unifies them).
	reviewSets []string

	// strata view state: display axes, last fetch, and per-cell bands for
	// the conditional formatting. Bands key on display coordinates
	// (row value, column value) so transposition needs no remap.
	strataRowsAxis    string
	strataColsAxis    string
	lastStrata        adjudication.Strata
	lastStrataBands   map[string]string
	lastStrataColLens []string

	// tabsWired guards the TabView subscription in wireTabs; runsWired
	// guards the Runs catalog subscriptions in wireRuns. Both run once —
	// a second run would stack duplicate subscriptions.
	tabsWired   bool
	strataWired bool
	runsWired   bool
	// claimsWired guards wireClaims' subscriptions.
	claimsWired bool
	// annotOn toggles region marks (on by default: when a row carries a
	// region the marks show without asking); region is the current item's
	// fractional box (nil when the row carries none); clean holds the
	// unmarked decodes to toggle back to.
	annotOn bool
	region  *adjudication.Region
	clean   []image.Image
	// presence gates the queue loads while the shell hides this tab: with
	// mci absent a hidden tab does not load. Nil (standalone pages, older
	// tests) means ungated — the page loads exactly as before.
	presence *PresenceWatcher
	// setsLoaded marks the set listing (and through it the queue) already
	// fetched, so PresenceGained reloads only a page that never loaded.
	setsLoaded bool
}

// NewModels constructs a Models page: seeds the base widget and runs
// Build() to install the designer-defined layout. The base widget keeps
// the "review" ID so saved layouts and FindByID wiring keep resolving;
// the rename is type-level and rail-level, not ID-level.
func NewModels() *Models {
	r := &Models{
		BaseWidget: core.NewBaseWidget("review"),
		pendingUI:  make(chan func(), 16),
		set:        "default",
		filter:     "disputes",
		order:      "widget",
		annotOn:    true,
		trainStage: map[string][]string{},
	}
	r.Hints.StretchH, r.Hints.StretchV = 1, 1
	r.Build()
	r.bindRunsSources()
	return r
}
