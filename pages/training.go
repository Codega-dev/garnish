package pages

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/databinding"
	"example.com/garnish/app/gpuqueue"
	"example.com/garnish/app/labelfeed"
	"example.com/garnish/app/models/datasetio"
	"example.com/garnish/app/runsfeed"
	"example.com/garnish/app/server/gqlsource"
	"example.com/garnish/app/trainingdata"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// stepCard is what the page asks of every step card: refill from the run
// ticket, the run's holdout scores, and the open Labels count (negative when
// unknown). Each card owns what it shows from those three.
type stepCard interface {
	Refill(run runsfeed.Run, scores []runsfeed.Score, labels int)
}

// The optional capabilities a step card may add. The page looks each up by
// interface, so a card takes only the evidence it shows and the page never
// names a card type.
type (
	// corpusCard shows per-stratum row counts read from the run's files.
	corpusCard interface{ SetCorpus(runsfeed.Corpus) }
	// gridCard shows the run's Family → Domain → Stratum grid, bound to the
	// page's one corpus source.
	gridCard interface{ SetGrid(inputs.DataSource) }
	// boundedGridCard is a gridCard with controls of its own that narrow the
	// grid: it takes the concrete source so it can mirror it privately.
	boundedGridCard interface{ SetGrid(*runsfeed.CorpusSource) }
	// cellsCard shows the open Labels queue grouped by family and stratum.
	cellsCard interface{ SetCells([]runsfeed.MisfitCell) }
	// jobCard shows where the run's GPU job stands in the queue.
	jobCard interface{ SetJob(runsfeed.Job) }
	// decisionCard raises the human decisions (Accept spec, Adopt, Next arm,
	// Withdraw) as the workflow state each one targets.
	decisionCard interface{ SetOnTransition(func(target string)) }
	// gpuLinkCard and labelsLinkCard take the shell's navigation routes;
	// each hides its link while no route is set.
	gpuLinkCard    interface{ SetOnOpenGPUQueue(func()) }
	labelsLinkCard interface{ SetOnOpenLabelsQueue(func()) }
)

// TrainingHooks are the shell's navigation routes. A hook left nil hides the
// control that would use it: a link with nowhere to go is a dead control.
type TrainingHooks struct {
	// OpenTicket opens the run's ticket by id.
	OpenTicket func(id string)
	// OpenGPUQueue raises the GPU queue.
	OpenGPUQueue func()
	// OpenLabelsQueue raises the Labels queue.
	OpenLabelsQueue func()
}

// trainingGPU is one stamped card of the GPU strip: the probe's picture of
// a single GPU, shaped for the strip's function source.
type trainingGPU struct {
	Index        int
	Title, Skill string
	Util         float64
}

// Training is the Training page. The subject is the run ticket: a run table
// sits over a vertical Stepper whose rail is the run kind's workflow and
// whose steps are separate cards (cards/training_<state>.glimmer.go), all
// reading the one selected ticket. Selecting a row points the Stepper's
// record scope at that ticket; each time the record lands the header, the
// rail, and every card refill from it, then again when the run's holdout
// scores, open Labels, corpus counts and GPU job arrive off-thread.
//
// A decision button moves the run as the signed-in user
// (runsfeed.Feed.Transition: the server checks the move, garnish writes it),
// and a denial's message lands in the status banner; the rail is a view of
// the workflow, so clicking a step only shows it and never transitions
// anything.
//
// **invariant:** widget state is mutated only on the UI goroutine — load
// goroutines marshal every mutation through pendingUI, drained by Update
// each frame (the Assistant discipline).
// **invariant:** an off-thread result applies only to the run it was loaded
// for: seq advances on every run change, and a result carrying an older seq
// is dropped.
type Training struct {
	*core.BaseWidget
	pendingUI chan func()

	feed   runsfeed.Feed
	corpus string
	hooks  TrainingHooks

	runsTable *inputs.Tree
	stepper   *inputs.Stepper
	banner    *inputs.NotificationList
	runHead   *inputs.Container
	runTitle  *inputs.Label
	chips     struct{ dataset, base, outDir, floor, state *inputs.Chip }
	openLink  *inputs.Link
	gpuCards  *inputs.Container
	gpuLink   *inputs.Link
	gpuSrc    *inputs.SliceSource[trainingGPU]
	newRun    *cards.TrainingNewRun
	withdraw  *cards.TrainingWithdraw
	rec       *gqlsource.RecordSource

	steps   []stepCard
	corpuss []corpusCard
	// grid is the one source behind every strata grid on the page: reset
	// with the shown run's corpus counts and holdout scores.
	grid  *runsfeed.CorpusSource
	cells []cellsCard
	jobs  []jobCard

	run        runsfeed.Run
	hasRun     bool
	scores     []runsfeed.Score
	openLabels int
	corpusData runsfeed.Corpus
	gpuView    gpuqueue.View
	seq        int

	newDataset string
	wired      bool
	// presence gates the boot loads while the shell hides this tab: with
	// mci absent a hidden tab does not load. Nil (standalone pages, older
	// tests) means ungated — the page loads exactly as before.
	presence *PresenceWatcher
	// bootPending marks the first-load trio (rail, GPU strip, runs check)
	// still to run. wire defers them to the first Update so the shell can
	// attach the watcher before anything loads; PresenceGained re-arms
	// them when mci attaches after boot.
	bootPending bool
}

// NewTraining constructs the Training page: seeds the base widget, runs
// Build() to install the designed layout, then wires the table, the record
// scope, the cards and the dialog.
func NewTraining() *Training {
	t := &Training{
		BaseWidget: core.NewBaseWidget("training"),
		pendingUI:  make(chan func(), 64),
		feed:       runsfeed.FromAppSettings(),
		corpus:     trainingdata.CorpusDir(),
		openLabels: -1,
		grid:       runsfeed.NewCorpusSource(),
	}
	t.gpuSrc = &inputs.SliceSource[trainingGPU]{Key: func(g trainingGPU) inputs.RowKey { return inputs.RowKey(strconv.Itoa(g.Index)) }, Row: func(g trainingGPU) inputs.Row {
		return inputs.Row{Key: inputs.RowKey(strconv.Itoa(g.Index)), Label: g.Title, Record: map[string]any{"title": g.Title, "skill": g.Skill, "util": g.Util}}
	}}
	t.Build()
	t.wire()
	return t
}

// Wire gives the page the shell's navigation routes. Safe to call before or
// after the page is shown; a nil hook hides its control.
func (t *Training) Wire(h TrainingHooks) {
	t.hooks = h
	if t.openLink != nil {
		t.openLink.SetVisible(h.OpenTicket != nil && t.hasRun)
	}
	if t.gpuLink != nil {
		t.gpuLink.SetVisible(h.OpenGPUQueue != nil)
	}
	for _, c := range t.stepCardsOf() {
		if g, ok := c.(gpuLinkCard); ok {
			g.SetOnOpenGPUQueue(h.OpenGPUQueue)
		}
		if l, ok := c.(labelsLinkCard); ok {
			l.SetOnOpenLabelsQueue(h.OpenLabelsQueue)
		}
	}
}

// SetRunID points the page at one run ticket by id (empty clears it): the
// seam the run table's selection uses, and the one a host or a test uses to
// show a run without a row. Safe before the data section is wired.
func (t *Training) SetRunID(id string) {
	databinding.SetRecordID(t.stepper, id)
}

// SetPresenceWatcher attaches the shell's mci presence watcher. While it
// reports absent the page starts no loads; PresenceGained reloads once mci
// attaches. Nil clears the gate (standalone use loads unconditionally).
func (t *Training) SetPresenceWatcher(w *PresenceWatcher) {
	t.presence = w
}

// mciAllowed reports whether the page may start a load: the hidden tab
// does not load, so with mci absent every load entry point holds.
func (t *Training) mciAllowed() bool {
	return t.presence == nil || t.presence.Present()
}

// PresenceGained reloads the page for a newly attached mci, so a tab first
// shown after mci appears paints data instead of an empty page. No-op
// while mci is absent.
func (t *Training) PresenceGained() {
	if !t.mciAllowed() {
		return
	}
	t.bootPending = true
	t.maybeBootLoad()
}

// maybeBootLoad runs the first-load trio once the gate allows it: the rail
// states, the GPU strip and the runs check. Deferred past wire so the
// shell's watcher is attached before anything loads.
func (t *Training) maybeBootLoad() {
	if !t.bootPending || !t.mciAllowed() {
		return
	}
	t.bootPending = false
	t.loadRail()
	t.loadGPU()
	t.checkRuns()
}

// Update drains UI work marshalled back from load goroutines.
func (t *Training) Update() {
	t.maybeBootLoad()
	for {
		select {
		case fn := <-t.pendingUI:
			fn()
		default:
			return
		}
	}
}

// post marshals fn back to the UI thread (run by Update).
func (t *Training) post(fn func()) { t.pendingUI <- fn }

// wire resolves the designed widgets, configures the table, binds the run
// record to the Stepper, finds the step cards, wires the buttons and the New
// run dialog, then starts the loads that need the server. Idempotent — a
// second run would stack duplicate subscriptions.
func (t *Training) wire() {
	if t.wired {
		return
	}
	t.wired = true
	t.runsTable, _ = core.FindByID(t, "runs-table").(*inputs.Tree)
	t.stepper, _ = core.FindByID(t, "stage-tabs").(*inputs.Stepper)
	t.banner, _ = core.FindByID(t, "status-banner").(*inputs.NotificationList)
	t.runHead, _ = core.FindByID(t, "run-head").(*inputs.Container)
	t.runTitle, _ = core.FindByID(t, "run-title").(*inputs.Label)
	t.chips.dataset, _ = core.FindByID(t, "chip-dataset").(*inputs.Chip)
	t.chips.base, _ = core.FindByID(t, "chip-base").(*inputs.Chip)
	t.chips.outDir, _ = core.FindByID(t, "chip-outdir").(*inputs.Chip)
	t.chips.floor, _ = core.FindByID(t, "chip-floor").(*inputs.Chip)
	t.chips.state, _ = core.FindByID(t, "chip-state").(*inputs.Chip)
	t.openLink, _ = core.FindByID(t, "open-ticket").(*inputs.Link)
	t.gpuCards, _ = core.FindByID(t, "gpu-cards").(*inputs.Container)
	t.gpuLink, _ = core.FindByID(t, "gpu-queue").(*inputs.Link)

	if t.banner != nil {
		t.banner.SubscribeClosed(func() { t.banner.Hide() })
	}
	t.configureTable()
	t.wireButtons()
	t.wireCards()
	t.wireRunRecord()
	t.wireNewRun()
	t.wireWithdraw()
	t.Wire(t.hooks) // every route starts nil: the links start hidden
	t.clearRun()

	if !t.feed.Configured() {
		t.showBanner("No ticket store is configured, so there are no runs to show. Set the data server in Settings.", inputs.NoticeWarning)
		return
	}
	// Boot loads wait for the first Update: the shell attaches its
	// presence watcher between construction and the first frame, and a
	// hidden tab must not load while mci is absent. Standalone pages
	// (nil watcher) load on their first Update exactly as before.
	t.bootPending = true
}

// configureTable installs the table chrome Build cannot declare: a single
// selection whose change selects the run, and the table's own scroll region.
func (t *Training) configureTable() {
	if t.runsTable == nil {
		return
	}
	t.runsTable.Selection = inputs.SelectionSingle
	t.runsTable.SetFixedSize(0, theme.Active().Tokens.Space(48))
	t.runsTable.SubscribeSelectionChanged(func(n *inputs.TreeNode) {
		if n == nil {
			t.SetRunID("")
			return
		}
		t.SetRunID(string(t.runsTable.RowKeyOf(n)))
	})
}

// wireButtons wires the header buttons and the links.
func (t *Training) wireButtons() {
	if b, ok := core.FindByID(t, "new-run").(*inputs.Button); ok {
		b.SubscribeClicked(t.openNewRun)
	}
	if b, ok := core.FindByID(t, "reload").(*inputs.Button); ok {
		b.SubscribeClicked(t.reload)
	}
	if t.openLink != nil {
		t.openLink.SubscribeClicked(func() {
			if t.hooks.OpenTicket != nil && t.hasRun {
				t.hooks.OpenTicket(t.run.ID)
			}
		})
	}
	if t.gpuLink != nil {
		t.gpuLink.SubscribeClicked(func() {
			if t.hooks.OpenGPUQueue != nil {
				t.hooks.OpenGPUQueue()
			}
		})
	}
}

// stepCardsOf is every step card in rail order.
func (t *Training) stepCardsOf() []core.Widget {
	var out []core.Widget
	for _, st := range runsfeed.RailOrder {
		if w := core.FindByID(t, "training-"+st); w != nil {
			out = append(out, w)
		}
	}
	return out
}

// wireCards finds each step card and collects the capabilities it offers;
// the decision buttons raise their target state into transition.
func (t *Training) wireCards() {
	for _, w := range t.stepCardsOf() {
		if c, ok := w.(stepCard); ok {
			t.steps = append(t.steps, c)
		}
		if c, ok := w.(corpusCard); ok {
			t.corpuss = append(t.corpuss, c)
		}
		if c, ok := w.(gridCard); ok {
			c.SetGrid(t.grid)
		}
		if c, ok := w.(boundedGridCard); ok {
			c.SetGrid(t.grid)
		}
		if c, ok := w.(cellsCard); ok {
			t.cells = append(t.cells, c)
		}
		if c, ok := w.(jobCard); ok {
			t.jobs = append(t.jobs, c)
		}
		if c, ok := w.(decisionCard); ok {
			c.SetOnTransition(t.transition)
		}
	}
}

// wireRunRecord binds the Stepper's record scope to the sftTrainings table:
// pointing it at an id fetches that one ticket, and every landed fetch
// applies the row through applyRow. The scope is the Stepper, so the rail
// and every card read the same record. It is wired here, in hand-owned code,
// because the designer's generated record form binds widgets to columns and
// this page fills a whole run from one row.
func (t *Training) wireRunRecord() {
	if t.stepper == nil {
		return
	}
	cfg := appsettings.Load()
	t.rec = gqlsource.NewRecord(gqlsource.RecordConfig{
		Endpoint: cfg.ServerURL, APIKey: cfg.DataToken(),
		Query: "sftTrainings", Fields: runsfeed.RecordFields,
	})
	t.rec.SetAPIKeyFn(func() string { return appsettings.Load().DataToken() })
	t.stepper.OnUpdate = t.rec.Poll
	databinding.AttachRecord(t.stepper, databinding.BindRecord(databinding.RecordConfig{
		Source: t.rec,
		Apply:  t.applyRow,
	}))
}

// applyRow is the record scope's Apply: a fetched row becomes the shown run;
// a nil row (nothing selected, or cleared) blanks the page.
func (t *Training) applyRow(row map[string]any) {
	if row == nil {
		t.clearRun()
		return
	}
	t.showRun(runsfeed.RunFromRow(row))
}

// clearRun blanks the page to "no run selected": the header names the
// absence, the rail rests, and every card reads "not reached".
func (t *Training) clearRun() {
	t.seq++
	t.run, t.hasRun = runsfeed.Run{}, false
	t.scores, t.openLabels, t.corpusData = nil, -1, runsfeed.Corpus{}
	if t.runTitle != nil {
		t.runTitle.SetText("No run selected")
	}
	for _, c := range []*inputs.Chip{t.chips.dataset, t.chips.base, t.chips.outDir, t.chips.floor, t.chips.state} {
		if c != nil {
			c.SetVisible(false)
		}
	}
	if t.openLink != nil {
		t.openLink.SetVisible(false)
	}
	t.refillCards()
}

// showRun shows one run: header, rail and cards from the record, then starts
// the off-thread loads that complete them.
func (t *Training) showRun(run runsfeed.Run) {
	t.seq++
	seq := t.seq
	t.run, t.hasRun = run, true
	t.scores, t.openLabels, t.corpusData = nil, -1, runsfeed.Corpus{}
	t.refillHeader()
	t.refillCards()
	t.syncRail()
	go t.loadEvidence(run, seq)
}

// refillHeader fills the run head from the record.
func (t *Training) refillHeader() {
	run := t.run
	if t.runTitle != nil {
		title := run.Title
		if title == "" {
			title = runsfeed.Absent
		}
		t.runTitle.SetText(title)
	}
	set := func(c *inputs.Chip, text string) {
		if c == nil {
			return
		}
		c.SetText(text)
		c.SetVisible(true)
	}
	set(t.chips.dataset, "dataset "+orAbsent(run.Dataset))
	set(t.chips.base, "base "+orAbsent(run.Base))
	set(t.chips.outDir, "out "+orAbsent(run.OutDir))
	set(t.chips.floor, fmt.Sprintf("adopt floor %.2f", run.MinClassAccuracy))
	set(t.chips.state, orAbsent(run.StateName))
	styleStateChip(t.chips.state, run)
	if t.openLink != nil {
		t.openLink.SetText("Open ticket")
		t.openLink.SetVisible(t.hooks.OpenTicket != nil)
	}
}

func orAbsent(s string) string {
	if strings.TrimSpace(s) == "" {
		return runsfeed.Absent
	}
	return s
}

// styleStateChip tones the state chip by who owns the state, from the design
// tokens: a state waiting on a person reads InfoContainer, one the computer
// is working reads Primary filled, done reads SuccessContainer, and a
// withdrawn run is an outline.
func styleStateChip(chip *inputs.Chip, run runsfeed.Run) {
	if chip == nil {
		return
	}
	chip.ChipVariant = inputs.ChipFilled
	chip.Color = inputs.WidgetColorPrimary
	chip.Fill, chip.TextColor, chip.BorderColor = theme.ColorValue{}, theme.ColorValue{}, theme.ColorValue{}
	switch {
	case run.StateName == "withdrawn":
		chip.ChipVariant = inputs.ChipOutlined
		chip.Color = inputs.WidgetColorDefault
	case run.Done:
		chip.Fill = theme.TokenColor(theme.ColorSuccessContainer)
		chip.TextColor = theme.TokenColor(theme.ColorOnSuccessContainer)
	case run.StateTurn == "human":
		chip.Fill = theme.TokenColor(theme.ColorInfoContainer)
		chip.TextColor = theme.TokenColor(theme.ColorOnInfoContainer)
	}
	chip.Repaint()
}

// refillCards refills every step card from the shown run and the evidence
// loaded so far.
func (t *Training) refillCards() {
	t.grid.Set(t.corpusData, t.scores)
	for _, c := range t.steps {
		c.Refill(t.run, t.scores, t.openLabels)
	}
	for _, c := range t.corpuss {
		c.SetCorpus(t.corpusData)
	}
	for _, c := range t.cells {
		c.SetCells(nil)
	}
	t.refillJob()
}

// refillJob hands the training card the run's place in the GPU queue.
func (t *Training) refillJob() {
	job := runsfeed.JobFor(t.gpuView, t.run.JobKey)
	for _, c := range t.jobs {
		c.SetJob(job)
	}
}

// syncRail points the rail at the run's state: every earlier step completed,
// the run's own state active, the later ones pending — a withdrawn run
// completes only the steps its recorded outputs show it passed — and each
// step's caption set to the one live fact it names.
func (t *Training) syncRail() {
	if t.stepper == nil || !t.hasRun {
		return
	}
	if !t.stepper.SyncWorkflowState(t.run.StateName) {
		return
	}
	if t.run.StateName == "withdrawn" {
		at := t.stepper.IndexOfStepKey("withdrawn")
		for i := 0; i < at; i++ {
			t.stepper.SetStepCompleted(i, t.run.Reached(t.stepper.StepKey(i)))
		}
	}
	captions := runsfeed.Captions(t.run, t.scores, t.corpusData, t.openLabels)
	for _, st := range runsfeed.RailOrder {
		if i := t.stepper.IndexOfStepKey(st); i >= 0 {
			t.stepper.SetStepOptional(i, captions[st])
		}
	}
}

// loadEvidence reads what the record does not carry, off the UI thread: the
// run's holdout scores, the open Labels queue for its dataset, and the
// per-stratum counts of its files. Failures name themselves in the banner and
// leave their step reading "—"; they never read as zero.
func (t *Training) loadEvidence(run runsfeed.Run, seq int) {
	if !t.mciAllowed() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), runsfeed.Timeout)
	defer cancel()
	scores, scoreErr := t.feed.ScoresFor(ctx, run.ID)
	var cells []runsfeed.MisfitCell
	labels := -1
	var labelErr error
	if lf := labelfeed.FromAppSettings(); lf.Configured() {
		open, err := lf.Open(ctx)
		if err != nil {
			labelErr = err
		} else {
			cells = runsfeed.MisfitCells(open, run.Dataset)
			labels = runsfeed.OpenCount(cells)
		}
	}
	corpus := runsfeed.ReadCorpus(t.corpus, run)
	t.post(func() {
		if t.seq != seq {
			return
		}
		t.scores, t.openLabels, t.corpusData = scores, labels, corpus
		t.refillCards()
		for _, c := range t.cells {
			c.SetCells(cells)
		}
		t.syncRail()
		switch {
		case scoreErr != nil:
			t.showBanner("Could not read this run's holdout scores: "+scoreErr.Error(), inputs.NoticeError)
		case labelErr != nil:
			t.showBanner("Could not read the Labels queue: "+labelErr.Error(), inputs.NoticeError)
		}
	})
}

// loadRail binds the Stepper's membership to the kind's workflow states, in
// the order the kind seeds them. A step's key is its state name — the keys
// the designed steps already carry — so each card travels with its state
// and the labels come from the same source the other rails use. When the
// states cannot be read the designed rail stands.
func (t *Training) loadRail() {
	if !t.mciAllowed() {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), runsfeed.Timeout)
		defer cancel()
		states, err := t.feed.Rail(ctx)
		t.post(func() {
			if err != nil {
				t.showBanner("Could not read the run workflow, so the rail shows its designed steps: "+err.Error(), inputs.NoticeWarning)
				return
			}
			t.bindRail(states)
		})
	}()
}

// bindRail installs states as the Stepper's source and re-syncs the rail to
// the shown run.
func (t *Training) bindRail(states []runsfeed.State) {
	if t.stepper == nil || len(states) == 0 {
		return
	}
	ws := make([]WorkflowState, 0, len(states))
	for _, s := range states {
		ws = append(ws, WorkflowState{ID: s.Name, Name: s.Name})
	}
	t.stepper.SetSource(NewWorkflowStatesSource(ws))
	t.syncRail()
}

// loadGPU probes the GPU queue off-thread and renders the strip: one card
// per GPU with its resident skill and utilization. The same view tells the
// training card where the run's job stands.
func (t *Training) loadGPU() {
	if !t.mciAllowed() {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), runsfeed.Timeout)
		defer cancel()
		view, err := gpuqueue.Fetch(ctx, appsettings.Load())
		t.post(func() {
			if err != nil {
				t.renderGPU(gpuqueue.View{}, err)
				return
			}
			t.gpuView = view
			t.renderGPU(view, nil)
			t.refillJob()
		})
	}()
}

// GPURows is the function source behind the GPU strip's stamped cards (TrainingGpuCardsDataset).
func (t *Training) GPURows() data.PagedSource[data.Row] { return t.gpuSrc }

// renderGPU stamps one card per GPU into the strip, or says the probe could
// not answer.
func (t *Training) renderGPU(view gpuqueue.View, err error) {
	if t.gpuCards == nil {
		return
	}
	var kids []core.Widget
	if err != nil || len(view.GPUs) == 0 {
		text := "GPU probe unavailable"
		if err != nil {
			text += ": " + err.Error()
		}
		lbl := inputs.NewLabel("gpu-none", text)
		lbl.SetSelectable(true)
		t.gpuCards.SetChildren([]core.Widget{lbl})
		return
	}
	for _, g := range view.GPUs {
		card := inputs.NewContainer(fmt.Sprintf("gpu-card-%d", g.Index))
		card.SetVariant(theme.ContainerPlain)
		card.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(1)))
		name := inputs.NewLabel(fmt.Sprintf("gpu-name-%d", g.Index), fmt.Sprintf("GPU %d · %s", g.Index, g.Name))
		name.SetSelectable(true)
		skill := inputs.NewLabel(fmt.Sprintf("gpu-skill-%d", g.Index), residentSkills(view, g.Index))
		skill.Typography = theme.UITextStyleCaption
		skill.SetSelectable(true)
		bar := inputs.NewProgressBar(fmt.Sprintf("gpu-util-%d", g.Index))
		bar.SetValue(float64(g.UtilPct) / 100)
		card.AddChild(name)
		card.AddChild(skill)
		card.AddChild(bar)
		kids = append(kids, card)
	}
	t.gpuCards.SetChildren(kids)
}

// residentSkills names the skills the queue keeps loaded on one card.
func residentSkills(view gpuqueue.View, gpu int) string {
	var names []string
	for _, s := range view.Skills {
		if s.GPU == gpu && s.Lane == gpuqueue.LaneGPU {
			names = append(names, s.Skill)
		}
	}
	if len(names) == 0 {
		return "nothing resident"
	}
	return "resident " + strings.Join(names, ", ")
}

// checkRuns tells "no runs filed yet" from "the table did not load", with
// one cheap query, and says so in the banner.
func (t *Training) checkRuns() {
	if !t.mciAllowed() {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), runsfeed.Timeout)
		defer cancel()
		any, err := t.feed.HasRuns(ctx)
		t.post(func() {
			switch {
			case err != nil:
				t.showBanner("Could not read the runs: "+err.Error(), inputs.NoticeError)
			case !any:
				t.showBanner("No runs have been filed yet. Use New run to file one.", inputs.NoticeInfo)
			}
		})
	}()
}

// reload re-reads everything the page shows: the table, the shown run, the
// rail, the GPU strip, and the runs check.
func (t *Training) reload() {
	if t.runsTable != nil {
		t.runsTable.Reload()
	}
	if t.rec != nil {
		t.rec.Reload()
	}
	if !t.feed.Configured() {
		return
	}
	t.hideBanner()
	t.loadRail()
	t.loadGPU()
	t.checkRuns()
}

// transition is what every card's decision calls. Withdraw first asks why,
// through the Withdraw dialog; every other move writes the new state directly.
func (t *Training) transition(target string) {
	if !t.hasRun {
		return
	}
	if target == "withdrawn" {
		t.openWithdraw()
		return
	}
	t.move(target, "")
}

// move writes the shown run to target as the signed-in user, with the
// person's reason when one was asked. A server refusal lands in the status
// banner and moves nothing; an allowed move reloads the run so the rail
// follows the workflow. When the move succeeded but the reason write after
// it did not, the banner says the reason was not saved and the run still
// reloads — the move stands.
func (t *Training) move(target, reason string) {
	if !t.hasRun {
		return
	}
	id := t.run.ID
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), runsfeed.Timeout)
		defer cancel()
		err := t.feed.Transition(ctx, id, target, reason)
		t.post(func() {
			var notSaved *runsfeed.ReasonNotSavedError
			if errors.As(err, &notSaved) {
				t.reload()
				t.showBanner(notSaved.Error(), inputs.NoticeError)
				return
			}
			if err != nil {
				t.showBanner(err.Error(), inputs.NoticeError)
				return
			}
			t.hideBanner()
			t.reload()
		})
	}()
}

// showBanner shows the one status banner in a tone.
func (t *Training) showBanner(msg string, tone inputs.NoticeSeverity) {
	if t.banner == nil {
		return
	}
	t.banner.SetBody(msg)
	t.banner.SetSeverity(tone)
	t.banner.Show()
}

// hideBanner hides the status banner.
func (t *Training) hideBanner() {
	if t.banner != nil {
		t.banner.Hide()
	}
}

// ---- the Withdraw dialog ----

// wireWithdraw builds the Withdraw dialog and wires its two buttons:
// Withdraw sends the move with the reason typed, Cancel moves nothing.
func (t *Training) wireWithdraw() {
	t.withdraw = cards.NewTrainingWithdraw()
	if b, ok := core.FindByID(t.withdraw, "withdraw-confirm").(*inputs.Button); ok {
		b.SubscribeClicked(t.confirmWithdraw)
	}
	if b, ok := core.FindByID(t.withdraw, "withdraw-cancel").(*inputs.Button); ok {
		b.SubscribeClicked(func() {
			if d := t.withdrawDialog(); d != nil {
				d.Close()
			}
		})
	}
}

// withdrawDialog is the dialog the Withdraw card declares.
func (t *Training) withdrawDialog() *dialogs.Dialog {
	d, _ := core.FindByID(t.withdraw, "withdraw-dialog").(*dialogs.Dialog)
	return d
}

// openWithdraw clears the reason and shows the dialog.
func (t *Training) openWithdraw() {
	d := t.withdrawDialog()
	if d == nil {
		return
	}
	if in, ok := core.FindByID(t.withdraw, "withdraw-reason-input").(*inputs.TextInput); ok {
		in.SetText("")
	}
	d.OpenIn(t)
}

// confirmWithdraw closes the dialog and sends the withdraw with the reason
// typed. An empty reason still withdraws: the withdrawn step then says no
// reason was recorded.
func (t *Training) confirmWithdraw() {
	reason := ""
	if in, ok := core.FindByID(t.withdraw, "withdraw-reason-input").(*inputs.TextInput); ok {
		reason = strings.TrimSpace(in.Text())
	}
	if d := t.withdrawDialog(); d != nil {
		d.Close()
	}
	t.move("withdrawn", reason)
}

// ---- the New run dialog ----

// wireNewRun builds the dialog content and wires its two buttons and the
// dataset combo. The dialog is opened by the header's New run button.
func (t *Training) wireNewRun() {
	t.newRun = cards.NewTrainingNewRun()
	if combo, ok := core.FindByID(t.newRun, "new-dataset").(*inputs.ComboBox); ok {
		combo.SubscribeChanged(func(ev inputs.ComboChangeEvent) { t.newDataset = ev.Value })
	}
	if floor, ok := core.FindByID(t.newRun, "new-floor").(*inputs.NumberInput); ok {
		floor.Min, floor.Max, floor.Step, floor.Decimals = 0, 1, 0.05, 2
	}
	if b, ok := core.FindByID(t.newRun, "file-run").(*inputs.Button); ok {
		b.SubscribeClicked(t.fileRun)
	}
	if b, ok := core.FindByID(t.newRun, "cancel-new").(*inputs.Button); ok {
		b.SubscribeClicked(func() {
			if d := t.newRunDialog(); d != nil {
				d.Close()
			}
		})
	}
}

// newRunDialog is the dialog the content card declares.
func (t *Training) newRunDialog() *dialogs.Dialog {
	d, _ := core.FindByID(t.newRun, "new-run-dialog").(*dialogs.Dialog)
	return d
}

// openNewRun resets the form against the dataset files on disk and shows the
// dialog. With no dataset file to file against the dataset field and File run
// are hidden and the dialog says why.
func (t *Training) openNewRun() {
	d := t.newRunDialog()
	if d == nil {
		return
	}
	files := runsfeed.DatasetFiles(t.corpus)
	combo, _ := core.FindByID(t.newRun, "new-dataset").(*inputs.ComboBox)
	file, _ := core.FindByID(t.newRun, "file-run").(*inputs.Button)
	errAlert, _ := core.FindByID(t.newRun, "new-error").(*inputs.NotificationList)
	if errAlert != nil {
		errAlert.SetBody("")
		errAlert.Hide()
	}
	t.newDataset = ""
	if combo != nil {
		combo.SetVisible(len(files) > 0)
		combo.SetOptions(files)
		if len(files) > 0 {
			combo.SetSelected(0, true)
			t.newDataset = files[0]
		}
	}
	if file != nil {
		file.SetVisible(len(files) > 0)
	}
	if len(files) == 0 && errAlert != nil {
		errAlert.ShowWarning("No dataset files were found under the corpus directory, so there is nothing to file a run against.")
	}
	if floor, ok := core.FindByID(t.newRun, "new-floor").(*inputs.NumberInput); ok {
		floor.SetValue(0.80)
	}
	d.OpenIn(t)
}

// fileRun files the run the form describes. A problem with the form, or the
// server's refusal (a run with that title already exists), shows inside the
// dialog and leaves it open; success closes it, reloads, and selects the new
// run.
func (t *Training) fileRun() {
	errAlert, _ := core.FindByID(t.newRun, "new-error").(*inputs.NotificationList)
	fail := func(msg string) {
		if errAlert != nil {
			errAlert.ShowError(msg)
		}
	}
	text := func(id string) string {
		in, _ := core.FindByID(t.newRun, id).(*inputs.TextInput)
		if in == nil {
			return ""
		}
		return strings.TrimSpace(in.Text())
	}
	floor := 0.0
	if f, ok := core.FindByID(t.newRun, "new-floor").(*inputs.NumberInput); ok {
		floor = f.Value()
	}
	dataset, base, out := t.newDataset, text("new-base"), text("new-outdir")
	switch {
	case dataset == "":
		fail("Pick a dataset file.")
		return
	case base == "":
		fail("Name the base model.")
		return
	case out == "":
		fail("Name the out dir.")
		return
	case floor <= 0 || floor > 1:
		fail("The adopt floor is a per-class accuracy between 0 and 1.")
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		id, err := t.feed.File(ctx, dataset, base, out, floor)
		t.post(func() {
			if err != nil {
				fail(err.Error())
				return
			}
			if d := t.newRunDialog(); d != nil {
				d.Close()
			}
			t.reload()
			t.showBanner("Filed "+runsfeed.Title(dataset, base)+".", inputs.NoticeInfo)
			t.SetRunID(id)
		})
	}()
}

// ---- the runs table's Baseline → Tuned column ----

func init() {
	// runScoreSpan and runDash feed the runs table's func columns; the
	// binding emitter resolves a column's function through this registry.
	datasetio.RegisterFunc(datasetio.FuncDef{
		Name:    "runDash",
		Args:    []string{"string"},
		Returns: "string",
		GoName:  "runDash",
		Call: func(args []any) (any, error) {
			v, _ := args[0].(string)
			return runDash(v), nil
		},
	})
	datasetio.RegisterFunc(datasetio.FuncDef{
		Name:    "runScoreSpan",
		Args:    []string{"string", "string"},
		Returns: "string",
		GoName:  "runScoreSpan",
		Call: func(args []any) (any, error) {
			baseline, _ := args[0].(string)
			tuned, _ := args[1].(string)
			return runScoreSpan(baseline, tuned), nil
		},
	})
}

// runScoreSpan renders the Baseline → Tuned cell of the runs table from the
// two mean scores; a score that is absent reads "—", never zero.
func runScoreSpan(baseline, tuned string) string {
	return runDash(baseline) + " → " + runDash(tuned)
}

// runDash renders a runs-table cell whose column is null until its stage has
// run (worst class, misfits open) as an em dash, never a blank or a zero.
func runDash(v string) string {
	if v == "" {
		return runsfeed.Absent
	}
	return v
}
