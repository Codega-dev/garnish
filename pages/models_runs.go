package pages

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"example.com/garnish/app/claimfeed"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

// The Runs tab pairs the architecture catalog with the GPU queue: which
// model architectures can train, which datasets each one carries, and the
// cards and backlog that run them. The catalog reads claimlet's sets
// grouped by model until a dedicated architectures handler exists; the
// training submit itself is still unwired (queueTraining says so); runs
// are filed from the Training page's New run dialog instead.

// ArchEntry is one runnable architecture: its model name, the datasets
// it carries, and the queued depth across them.
type ArchEntry struct {
	Model    string
	Datasets []string
	Queued   int
}

// bindRunsSources binds the Runs data sources from construction: the
// architecture catalog tree and the dataset picker both read from
// in-memory sources so the live checks see them bound before any fetch.
// The catalog starts with its honest empty row via renderArchCatalog.
func (r *Models) bindRunsSources() {
	r.archSrc = &inputs.SliceSource[inputs.Row]{
		Key: func(x inputs.Row) inputs.RowKey { return x.Key },
		Row: func(x inputs.Row) inputs.Row { return x },
	}
	r.datasetOpts = data.NewStrings()
	if tree, ok := core.FindByID(r, "models-arch-tree").(*inputs.Tree); ok {
		tree.SetSource(r.archSrc)
	}
	if combo, ok := core.FindByID(r, "models-dataset-picker").(*inputs.ComboBox); ok {
		combo.SetSource(r.datasetOpts)
	}
	r.renderArchCatalog()
}

// wireRuns subscribes the glimmer-declared Runs controls: catalog row
// clicks select the architecture, the picker tracks its selection, and
// the buttons stage and queue. Idempotent — Wire runs it once, like the
// tab subscription in wireTabs.
func (r *Models) wireRuns() {
	if r.runsWired {
		return
	}
	r.runsWired = true
	if tree, ok := core.FindByID(r, "models-arch-tree").(*inputs.Tree); ok {
		tree.SubscribeRowClicked(func(ev inputs.RowActivated) {
			r.selectArch(ev.Node.Label)
		})
	}
	if picker, ok := core.FindByID(r, "models-dataset-picker").(*inputs.ComboBox); ok {
		picker.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
			r.stagedDataset = ev.Value
		})
	}
	if add, ok := core.FindByID(r, "models-dataset-add").(*inputs.Button); ok {
		add.SubscribeClicked(func() {
			r.stageDatasetForArch(r.stagedDataset)
		})
	}
	if train, ok := core.FindByID(r, "models-train").(*inputs.Button); ok {
		train.SubscribeClicked(r.queueTraining)
	}
}

// loadArchCatalog fetches claimlet's sets and groups them by model.
func (r *Models) loadArchCatalog() {
	r.setStatus("loading architectures…")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		sets, err := claimfeed.Sets(ctx, 0)
		r.post(func() {
			if err != nil {
				r.setStatus(reviewOpStatus("load the architecture catalog", "reopen this tab", err))
				return
			}
			r.archEntries = groupArchEntries(sets)
			r.renderArchCatalog()
			r.refreshDatasetPicker()
			r.setStatus("")
		})
	}()
}

// groupArchEntries groups claim sets by model in first-seen order: the
// catalog reads one row per architecture with its datasets beside it.
func groupArchEntries(sets []claimfeed.SetInfo) []ArchEntry {
	var out []ArchEntry
	at := map[string]int{}
	for _, s := range sets {
		model := s.Model
		if model == "" {
			model = "(unscored)"
		}
		name := s.Name
		if name == "" {
			name = s.Set
		}
		i, ok := at[model]
		if !ok {
			i = len(out)
			at[model] = i
			out = append(out, ArchEntry{Model: model})
		}
		out[i].Datasets = append(out[i].Datasets, name)
		out[i].Queued += s.Queued
	}
	return out
}

// renderArchCatalog paints the catalog tree from the last fetch. Empty
// reads as one honest row, never a blank that could mean still-loading.
func (r *Models) renderArchCatalog() {
	if r.archSrc == nil {
		return
	}
	if len(r.archEntries) == 0 {
		r.archSrc.Items = []inputs.Row{{Key: "none", Label: "no architectures served (is claimlet running?)"}}
	} else {
		items := make([]inputs.Row, 0, len(r.archEntries))
		for _, e := range r.archEntries {
			items = append(items, inputs.Row{
				Key:   inputs.RowKey(e.Model),
				Label: e.Model,
				Texts: []string{"", strings.Join(e.Datasets, ", "), fmt.Sprintf("%d", e.Queued)},
			})
		}
		r.archSrc.Items = items
	}
	r.archSrc.Reload()
}

// queueTraining enqueues the staged composition. The submit handler
// does not exist yet, so this reports that — naming the composition so
// the staged intent stays visible instead of vanishing on click.
func (r *Models) queueTraining() {
	if len(r.trainStage) == 0 {
		r.setStatus("nothing staged — pick an architecture and a dataset first")
		return
	}
	r.setStatus("training submit is not served yet (" + describeComposition(r.trainStage) + ")")
}

// selectArch sets the architecture the dataset picker adds to. Unknown
// labels (like the catalog's empty-state row) clear nothing and change
// nothing.
func (r *Models) selectArch(label string) {
	for _, e := range r.archEntries {
		if e.Model == label {
			r.stagedArch = label
			r.renderComposition()
			return
		}
	}
}

// stageDatasetForArch stages one dataset on the selected architecture:
// no architecture, no dataset, or a duplicate all report instead of
// staging silence.
func (r *Models) stageDatasetForArch(dataset string) {
	if r.trainStage == nil {
		r.trainStage = map[string][]string{}
	}
	if r.stagedArch == "" {
		r.setStatus("pick an architecture in the catalog first")
		return
	}
	if dataset == "" {
		r.setStatus("pick a dataset first")
		return
	}
	for _, d := range r.trainStage[r.stagedArch] {
		if d == dataset {
			r.setStatus(dataset + " is already staged on " + r.stagedArch)
			return
		}
	}
	r.trainStage[r.stagedArch] = append(r.trainStage[r.stagedArch], dataset)
	r.renderComposition()
	r.setStatus("")
}

// datasetOptions merges the review sets with the claim set names into
// the Runs picker: one picker across both dataset namespaces until
// review.datasets unifies them. First-seen order, no duplicates.
func (r *Models) datasetOptions() []string {
	var out []string
	seen := map[string]bool{}
	for _, name := range r.reviewSets {
		if name != "" && !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	for _, s := range r.claimSets {
		name := s.Name
		if name == "" {
			name = s.Set
		}
		if name != "" && !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	return out
}

// refreshDatasetPicker repaints the picker options from the latest of
// both dataset namespaces, keeping the selection when it survives.
// No-op before wireTabs assembles the Runs page. The dataset row shows
// only while there is at least one dataset to pick.
func (r *Models) refreshDatasetPicker() {
	combo, ok := core.FindByID(r, "models-dataset-picker").(*inputs.ComboBox)
	if !ok {
		return
	}
	opts := r.datasetOptions()
	if row, ok := core.FindByID(r, "models-pick-row").(*inputs.Container); ok {
		row.SetVisible(len(opts) > 0)
	}
	if r.datasetOpts != nil {
		r.datasetOpts.SetAll(opts)
	}
	keep := -1
	for i, o := range opts {
		if o == r.stagedDataset {
			keep = i
		}
	}
	if keep < 0 && len(opts) > 0 {
		keep = 0
	}
	if keep >= 0 {
		combo.SetSelected(keep, true)
		r.stagedDataset = opts[keep]
	}
}

// renderComposition repaints the staged training composition.
// No-op before wireTabs assembles the Runs page.
func (r *Models) renderComposition() {
	lbl, ok := core.FindByID(r, "models-composition").(*inputs.Label)
	if !ok {
		return
	}
	if len(r.trainStage) == 0 {
		lbl.SetText("No datasets staged — pick an architecture and a dataset.")
		return
	}
	lbl.SetText("Training composition: " + describeComposition(r.trainStage))
}

// describeComposition renders the staged map in catalog order: one
// "model ← a, b" fragment per architecture.
func describeComposition(stage map[string][]string) string {
	var frags []string
	var archs []string
	for a := range stage {
		archs = append(archs, a)
	}
	sort.Strings(archs)
	for _, a := range archs {
		frags = append(frags, a+" ← "+strings.Join(stage[a], ", "))
	}
	return strings.Join(frags, " · ")
}
