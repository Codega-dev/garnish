package cards

import (
	"strings"
	"testing"
	"time"

	"example.com/garnish/app/runsfeed"
	"example.com/garnish/app/trainingdata"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// The Training page's step cards share one contract: refilled from the run
// ticket, the holdout scores and the open Labels count, each shows its
// evidence or says "Not reached.", and every absent number reads as an em
// dash. These tests drive the cards directly, with no server.

func light(t *testing.T) {
	t.Helper()
	useLightTheme()
}

func f(v float64) *float64 { return &v }
func s(v string) *string   { return &v }

// stepCard is what the page asks of every step card.
type stepCard interface {
	core.Widget
	Refill(run runsfeed.Run, scores []runsfeed.Score, labels int)
}

func allCards() map[string]stepCard {
	return map[string]stepCard{
		"spec": NewTrainingSpec(), "planning": NewTrainingPlanning(), "generating": NewTrainingGenerating(),
		"holdout": NewTrainingHoldout(), "baseline": NewTrainingBaseline(), "budget": NewTrainingBudget(),
		"training": NewTrainingTraining(), "mining": NewTrainingMining(), "misfits": NewTrainingMisfits(),
		"comparing": NewTrainingComparing(), "adopting": NewTrainingAdopting(), "done": NewTrainingDone(),
		"withdrawn": NewTrainingWithdrawn(),
	}
}

func shown(c core.Widget, id string) bool {
	w := core.FindByID(c, id)
	return w != nil && w.Base().IsVisible()
}

func text(c core.Widget, id string) string {
	switch w := core.FindByID(c, id).(type) {
	case *inputs.Label:
		return w.Text
	case *inputs.Chip:
		return w.Text
	case *inputs.NotificationList:
		return w.BodyText()
	}
	return "<missing " + id + ">"
}

func alertShown(c core.Widget, id string) bool {
	a, ok := core.FindByID(c, id).(*inputs.NotificationList)
	return ok && a.Open && a.BodyText() != ""
}

func rows(c core.Widget, id string) [][]string {
	t := treeByID(c, id)
	if t != nil && t.Source() != nil {
		var out [][]string
		for _, n := range t.VisibleNodes() {
			if t.RowKeyOf(n) == "" {
				continue
			}
			row := []string{n.Label}
			if len(n.Texts) > 1 {
				row = append(row, n.Texts[1:]...)
			}
			out = append(out, row)
		}
		return out
	}
	if t == nil || t.Root() == nil {
		return nil
	}
	var out [][]string
	for _, node := range t.Root().Children {
		row := []string{node.Label}
		if len(node.Texts) > 1 {
			row = append(row, node.Texts[1:]...)
		}
		out = append(out, row)
	}
	return out
}

// gridKeys are the keys of a source-bound grid's visible rows, in order.
func gridKeys(c core.Widget, id string) []string {
	t := treeByID(c, id)
	if t == nil || t.Source() == nil {
		return nil
	}
	var out []string
	for _, n := range t.VisibleNodes() {
		if k := t.RowKeyOf(n); k != "" {
			out = append(out, string(k))
		}
	}
	return out
}

// expand opens a source-bound grid's row by key.
func expand(c core.Widget, id, key string) {
	if t := treeByID(c, id); t != nil {
		t.ExpandKey(inputs.RowKey(key))
	}
}

func sameKeys(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Every card carries the anatomy's stage-<state> Card id and keeps the page's
// stepCard contract; a card refilled with no run says "Not reached." and
// shows none of its content.
func TestCards_NoRunReadsNotReached(t *testing.T) {
	light(t)
	for state, c := range allCards() {
		if core.FindByID(c, "stage-"+state) == nil {
			t.Errorf("%s: the anatomy's stage-%s card id is missing", state, state)
		}
		c.Refill(runsfeed.Run{}, nil, -1)
		if !shown(c, state+"-unreached") {
			t.Errorf("%s: no run, but the not-reached note is hidden", state)
		}
	}
}

// A run reaches a step by its workflow position: a run at baseline shows
// spec through baseline and reads "Not reached." for the rest.
func TestCards_ReachedFollowsTheWorkflowPosition(t *testing.T) {
	light(t)
	run := runsfeed.Run{StateName: "baseline", BaselineScore: f(0.41)}
	for state, c := range allCards() {
		c.Refill(run, nil, -1)
		want := runsfeed.RailIndex(state) <= runsfeed.RailIndex("baseline") && state != "mining"
		if got := !shown(c, state+"-unreached"); got != want {
			t.Errorf("%s: reached = %v for a run at baseline, want %v", state, got, want)
		}
	}
}

// With no per-stratum scores recorded the baseline and comparing steps show a
// note and em dashes, never rows of zeros.
func TestCards_AbsentScoresReadAsDashesNeverZeros(t *testing.T) {
	light(t)
	base := NewTrainingBaseline()
	src := runsfeed.NewCorpusSource()
	base.SetGrid(src)
	src.Set(runsfeed.Corpus{}, nil)
	base.Refill(runsfeed.Run{StateName: "baseline"}, nil, -1)
	if got := text(base, "baseline-chips"); got != runsfeed.Absent {
		t.Errorf("baseline chip with nothing recorded = %q, want %q", got, runsfeed.Absent)
	}
	if r := rows(base, "baseline-table"); len(r) != 0 {
		t.Errorf("baseline grid with no scores = %v, want no rows (never rows of zeros)", r)
	}
	// A stratum on disk but unscored reads dashes in the score columns.
	src.Set(runsfeed.Corpus{Train: []trainingdata.StratumCount{{Family: "claim", Stratum: "easy", N: 5}}, TrainOK: true}, nil)
	if r := rows(base, "baseline-table"); len(r) != 1 || r[0][3] != runsfeed.Absent {
		t.Errorf("baseline grid with an unscored family = %v, want a dash under Base", r)
	}
	base.Refill(runsfeed.Run{StateName: "baseline", BaselineScore: f(0.41)}, nil, -1)
	if got := text(base, "baseline-chips"); got != "mean score 0.410" {
		t.Errorf("baseline chip with only a recorded mean = %q", got)
	}

	cmp := NewTrainingComparing()
	cmp.Refill(runsfeed.Run{StateName: "comparing"}, nil, -1)
	if got := text(cmp, "compare-chips"); got != runsfeed.Absent {
		t.Errorf("compare chip with nothing recorded = %q, want %q", got, runsfeed.Absent)
	}
	if got := text(cmp, "mcnemar-line"); got != "McNemar: "+runsfeed.Absent {
		t.Errorf("McNemar line with no data = %q", got)
	}
	if alertShown(cmp, "weak-alert") {
		t.Error("the weak-test warning shows with no discordant count recorded")
	}
}

func scoreOf(family, stratum, side string, nrows, hits int) runsfeed.Score {
	return runsfeed.Score{Family: family, Stratum: stratum, Side: side, N: nrows, Hits: hits, Accuracy: float64(hits) / float64(nrows)}
}

// The baseline and comparing grids page the same source: a family row rolls
// its strata up (micro over rows), a family expands to its strata, and the
// comparing grid joins both sides with the delta. The weak-test warning shows
// under 20 discordant items.
func TestCards_PerStratumGridsFromScores(t *testing.T) {
	light(t)
	scores := []runsfeed.Score{
		scoreOf("claim", "easy", runsfeed.SideBase, 100, 97),
		scoreOf("claim", "hard", runsfeed.SideBase, 40, 21),
		scoreOf("claim", "easy", runsfeed.SideTuned, 100, 99),
		scoreOf("claim", "hard", runsfeed.SideTuned, 40, 28),
	}
	run := runsfeed.Run{StateName: "comparing", TunedScore: f(0.87),
		Data: map[string]any{"mcnemar": map[string]any{"p": 0.48, "discordant": float64(19)}}}
	src := runsfeed.NewCorpusSource()
	src.Set(runsfeed.Corpus{}, scores)

	base := NewTrainingBaseline()
	base.SetGrid(src)
	base.Refill(run, scores, -1)
	br := rows(base, "baseline-table")
	if len(br) != 1 || br[0][0] != "claim" || br[0][3] != "0.843" {
		t.Errorf("baseline family row = %v, want claim at micro 0.843", br)
	}
	expand(base, "baseline-table", "claim")
	br = rows(base, "baseline-table")
	if len(br) != 3 || br[1][0] != "easy" || br[1][3] != "0.970" || br[2][0] != "hard" || br[2][3] != "0.525" {
		t.Errorf("baseline rows = %v, want the family then easy (0.970) and hard (0.525)", br)
	}
	if got := text(base, "baseline-chips"); got != "micro 0.843 · macro 0.748" {
		t.Errorf("baseline chip = %q", got)
	}

	cmp := NewTrainingComparing()
	cmp.SetGrid(src)
	cmp.Refill(run, scores, -1)
	expand(cmp, "compare-table", "claim")
	cr := rows(cmp, "compare-table")
	if len(cr) != 3 || cr[1][0] != "easy" || cr[1][5] != "+0.020" || cr[2][0] != "hard" || cr[2][5] != "+0.175" {
		t.Errorf("compare rows = %v", cr)
	}
	if cr[0][4] != "0.907" || cr[0][5] != "+0.064" || cr[0][6] != "0.845" {
		t.Errorf("compare family row = %v, want tuned micro 0.907, delta +0.064, macro 0.845", cr[0])
	}
	if got := text(cmp, "mcnemar-line"); got != "McNemar: 19 discordant items · p ≈ 0.48" {
		t.Errorf("McNemar line = %q", got)
	}
	if !alertShown(cmp, "weak-alert") {
		t.Error("19 discordant items must raise the weak-test warning")
	}
	run.Data = map[string]any{"mcnemar": map[string]any{"p": 0.01, "discordant": float64(120)}}
	cmp.Refill(run, scores, -1)
	if alertShown(cmp, "weak-alert") {
		t.Error("120 discordant items still raise the weak-test warning")
	}
}

// Adopt is offered only while the run waits in adopting AND every checklist
// item passes; Next arm and Withdraw are offered while it waits there; each
// raises the state it targets.
func TestAdopting_DecisionsFollowTheChecklist(t *testing.T) {
	light(t)
	pass := runsfeed.Run{
		StateName: "adopting", MinClassAccuracy: 0.8, WorstClass: s("modality-must"), WorstClassAccuracy: f(0.91),
		TunedScore: f(0.95),
		Data: map[string]any{
			"mcnemar":    map[string]any{"adopt": true},
			"provenance": map[string]any{"stamped": float64(10), "rows": float64(10)},
		},
	}
	c := NewTrainingAdopting()
	var raised []string
	c.SetOnTransition(func(target string) { raised = append(raised, target) })

	c.Refill(pass, nil, -1)
	for _, id := range []string{"adopt", "next-arm", "withdraw-adopting"} {
		if !shown(c, id) {
			t.Errorf("a passing run in adopting hides %s", id)
		}
	}
	if alertShown(c, "adopt-fail") {
		t.Error("a passing run shows the adopt-failure alert")
	}
	for id, want := range map[string]string{"adopt": "done", "next-arm": "training", "withdraw-adopting": "withdrawn"} {
		buttonByID(c, id).TriggerClick()
		if got := raised[len(raised)-1]; got != want {
			t.Errorf("%s raised %q, want %q", id, got, want)
		}
	}

	blocked := pass
	blocked.WorstClassAccuracy = f(0.69)
	c.Refill(blocked, nil, -1)
	if shown(c, "adopt") {
		t.Error("Adopt shows although a class grades under the floor")
	}
	if !shown(c, "next-arm") || !shown(c, "withdraw-adopting") {
		t.Error("Next arm and Withdraw must stay offered when adoption is blocked")
	}
	if !alertShown(c, "adopt-fail") || text(c, "adopt-fail") == "" {
		t.Error("a blocked run must say what blocks it")
	}

	elsewhere := pass
	elsewhere.StateName = "comparing"
	c.Refill(elsewhere, nil, -1)
	for _, id := range []string{"adopt", "next-arm", "withdraw-adopting"} {
		if shown(c, id) {
			t.Errorf("%s shows for a run not in adopting; the edge could not act", id)
		}
	}
	c.Refill(runsfeed.Run{StateName: "adopting"}, nil, -1)
	if shown(c, "adopt") {
		t.Error("an unmeasured run is offered adoption")
	}
}

// Accept spec and Withdraw show only while the run is in spec, and Accept
// raises planning.
func TestSpec_AcceptOnlyInSpec(t *testing.T) {
	light(t)
	c := NewTrainingSpec()
	var raised []string
	c.SetOnTransition(func(target string) { raised = append(raised, target) })
	c.Refill(runsfeed.Run{StateName: "spec", Dataset: "train_v4.jsonl"}, nil, -1)
	if !shown(c, "accept-spec") || !shown(c, "withdraw-spec") {
		t.Fatal("a run in spec hides its decisions")
	}
	// The base note stands alone once the dataset file is counted.
	c.SetCorpus(runsfeed.Corpus{TrainOK: true})
	const designed = "No automation runs before a human accepts this spec."
	if got := text(c, "spec-note"); got != designed {
		t.Errorf("spec note paints %q", got)
	}
	// An empty grid says why: the file is not on disk.
	c.SetCorpus(runsfeed.Corpus{})
	if got := text(c, "spec-note"); got != designed+" The dataset file is not on disk, so there are no strata to count." {
		t.Errorf("spec note with no file paints %q", got)
	}
	gen := NewTrainingGenerating()
	if got := text(gen, "generating-note"); got == "" {
		t.Errorf("generating note paints %q", got)
	}
	buttonByID(c, "accept-spec").TriggerClick()
	buttonByID(c, "withdraw-spec").TriggerClick()
	if len(raised) != 2 || raised[0] != "planning" || raised[1] != "withdrawn" {
		t.Errorf("decisions raised %v, want [planning withdrawn]", raised)
	}
	c.Refill(runsfeed.Run{StateName: "planning", Dataset: "train_v4.jsonl"}, nil, -1)
	if shown(c, "accept-spec") || shown(c, "withdraw-spec") {
		t.Error("decisions show for a run past spec")
	}
}

// The spec, planning, generating and holdout grids page the page's corpus
// source, the generating note names the strata the holdout cannot score, and
// the holdout floor and ceiling
// narrow the holdout grid (and only that one) to the strata between them.
func TestCorpusCards_CountsAndFilters(t *testing.T) {
	light(t)
	run := runsfeed.Run{StateName: "holdout", Dataset: "train_v4.jsonl"}
	src := runsfeed.NewCorpusSource()

	spec := NewTrainingSpec()
	spec.SetGrid(src)
	spec.Refill(run, nil, -1)
	spec.SetCorpus(runsfeed.Corpus{})
	src.Set(runsfeed.Corpus{}, nil)
	if r := rows(spec, "spec-grid"); len(r) != 0 {
		t.Errorf("spec grid with no file = %v, want no rows", r)
	}

	// A run with files: the grids fill from the same counts, keyed by
	// family, domain and stratum.
	train := func(stratum string, n int) trainingdata.StratumCount {
		return trainingdata.StratumCount{Family: "f", Domain: "d", Stratum: stratum, N: n, Disagree: -1}
	}
	corpus := runsfeed.Corpus{
		Train:   []trainingdata.StratumCount{train("a", 118), train("b", 40), train("c", 300)},
		Holdout: []trainingdata.StratumCount{train("a", 30), train("b", 0)},
		TrainOK: true, HoldoutOK: true,
	}
	src.Set(corpus, nil)
	spec.SetCorpus(corpus)
	if got := gridKeys(spec, "spec-grid"); !sameKeys(got, []string{"f"}) {
		t.Fatalf("spec grid = %v, want the one family", got)
	}
	expand(spec, "spec-grid", "f")
	expand(spec, "spec-grid", "f/d")
	if got := gridKeys(spec, "spec-grid"); !sameKeys(got, []string{"f", "f/d", "f/d/a", "f/d/b", "f/d/c"}) {
		t.Errorf("spec grid expanded = %v", got)
	}
	if r := rows(spec, "spec-grid"); r[0][1] != "458" || r[2][1] != "118" || r[2][2] != "30" {
		t.Errorf("spec rows = %v, want the family's 458 train rows and stratum a at 118 / 30", r)
	}
	if got := text(spec, "spec-note"); got != "No automation runs before a human accepts this spec." {
		t.Errorf("spec note with the file on disk = %q", got)
	}

	plan := NewTrainingPlanning()
	plan.SetGrid(src)
	plan.Refill(run, nil, -1)
	if got := gridKeys(plan, "plan-table"); !sameKeys(got, []string{"f"}) {
		t.Errorf("plan grid = %v", got)
	}
	if got := text(plan, "plan-caps"); got != "Quota "+runsfeed.Absent+" train / "+runsfeed.Absent+" holdout per stratum · GPU-hours cap "+runsfeed.Absent {
		t.Errorf("plan caps chip = %q", got)
	}
	gen := NewTrainingGenerating()
	gen.SetGrid(src)
	gen.Refill(run, nil, -1)
	gen.SetCorpus(corpus)
	if got := gridKeys(gen, "coverage-table"); !sameKeys(got, []string{"f"}) {
		t.Errorf("coverage grid = %v, want the one family", got)
	}
	// b has a holdout entry of 0 rows and c none at all: neither can be
	// scored. Both train, so neither is a fault in the training set.
	if got := text(gen, "generating-note"); !strings.HasSuffix(got, " 2 with no holdout rows: f/b, f/c.") {
		t.Errorf("generating note = %q, want it naming the unscorable strata", got)
	}

	hold := NewTrainingHoldout()
	hold.SetGrid(src)
	hold.Refill(run, nil, -1)
	hold.SetCorpus(corpus)
	if got := text(hold, "holdout-split"); got != "Train 458 · Holdout 30 · Strata covered 1 of 3" {
		t.Errorf("holdout chip = %q", got)
	}
	expand(hold, "strata-table", "f")
	expand(hold, "strata-table", "f/d")
	if got := gridKeys(hold, "strata-table"); len(got) != 5 {
		t.Fatalf("holdout grid = %v, want the family, its domain and all 3 strata", got)
	}
	floor := core.FindByID(hold, "strata-floor").(*inputs.NumberInput)
	ceiling := core.FindByID(hold, "strata-ceiling").(*inputs.NumberInput)
	floor.SetValue(100)
	ceiling.SetValue(200)
	expand(hold, "strata-table", "f")
	expand(hold, "strata-table", "f/d")
	if got := gridKeys(hold, "strata-table"); !sameKeys(got, []string{"f", "f/d", "f/d/a"}) {
		t.Errorf("strata between 100 and 200 = %v, want only a", got)
	}
	if r := rows(hold, "strata-table"); r[0][1] != "118" {
		t.Errorf("the family rolls up over the strata that remain: %v", r[0])
	}
	// The bounds are the holdout card's own: the spec grid still lists all.
	expand(spec, "spec-grid", "f/d")
	if got := gridKeys(spec, "spec-grid"); len(got) != 5 {
		t.Errorf("spec grid narrowed by the holdout card's bounds: %v", got)
	}
	if !alertShown(hold, "train-mix-alert") {
		t.Error("a 118/40/300 train mix must raise the train-mix warning")
	}
	hold.SetCorpus(runsfeed.Corpus{})
	if text(hold, "holdout-split") != runsfeed.Absent {
		t.Errorf("holdout chip with no files = %q, want %q", text(hold, "holdout-split"), runsfeed.Absent)
	}
}

// Every grid card binds the page's corpus source through SetGrid: its Tree
// has a Source, a family row expands to its domains, and a domain to its
// strata.
func TestGridCards_BindTheCorpusSource(t *testing.T) {
	light(t)
	corpus := runsfeed.Corpus{
		Train: []trainingdata.StratumCount{
			{Family: "claim", Domain: "glimmer", Stratum: "a", N: 5},
			{Family: "claim", Domain: "omni", Stratum: "a", N: 7},
			{Family: "triage", Domain: "mci", Stratum: "b", N: 9},
		},
		TrainOK: true,
	}
	src := runsfeed.NewCorpusSource()
	src.Set(corpus, nil)
	run := runsfeed.Run{StateName: "withdrawn", Data: map[string]any{}}
	spec, plan, hold, base, cmp := NewTrainingSpec(), NewTrainingPlanning(), NewTrainingHoldout(), NewTrainingBaseline(), NewTrainingComparing()
	spec.SetGrid(src)
	plan.SetGrid(src)
	hold.SetGrid(src)
	base.SetGrid(src)
	cmp.SetGrid(src)
	for _, g := range []struct {
		name, tree string
		card       stepCard
	}{
		{"spec", "spec-grid", spec},
		{"planning", "plan-table", plan},
		{"holdout", "strata-table", hold},
		{"baseline", "baseline-table", base},
		{"comparing", "compare-table", cmp},
	} {
		g.card.Refill(run, nil, -1)
		tree := treeByID(g.card, g.tree)
		if tree == nil || tree.Source() == nil {
			t.Errorf("%s: the grid has no source after SetGrid", g.name)
			continue
		}
		if cols := tree.Columns(); len(cols) != 7 || cols[6].Title != "Macro" {
			t.Errorf("%s: columns = %v, want the source's seven", g.name, cols)
		}
		if got := gridKeys(g.card, g.tree); !sameKeys(got, []string{"claim", "triage"}) {
			t.Errorf("%s: root rows = %v", g.name, got)
		}
		expand(g.card, g.tree, "claim")
		if got := gridKeys(g.card, g.tree); !sameKeys(got, []string{"claim", "claim/glimmer", "claim/omni", "triage"}) {
			t.Errorf("%s: a family row did not expand to its domains: %v", g.name, got)
		}
		expand(g.card, g.tree, "claim/omni")
		if got := gridKeys(g.card, g.tree); !sameKeys(got, []string{"claim", "claim/glimmer", "claim/omni", "claim/omni/a", "triage"}) {
			t.Errorf("%s: a domain row did not expand to its strata: %v", g.name, got)
		}
	}
}

// The misfits step counts the open Labels queue by family and stratum; its
// queue link shows only while the shell has given it a route.
func TestMisfits_CellsAndLink(t *testing.T) {
	light(t)
	c := NewTrainingMisfits()
	c.Refill(runsfeed.Run{StateName: "misfits"}, nil, -1)
	if r := rows(c, "misfits-table"); len(r) != 1 {
		t.Errorf("misfits with the queue unread = %v, want one note row", r)
	}
	c.SetCells([]runsfeed.MisfitCell{{Family: "claim-compare", Stratum: "negation", Rows: 62}, {Family: "claim-compare", Stratum: "denied", Rows: 12}})
	c.Refill(runsfeed.Run{StateName: "misfits"}, nil, 74)
	r := rows(c, "misfits-table")
	if len(r) != 3 || r[0][2] != "62" || r[2][0] != "All strata" || r[2][2] != "74" {
		t.Errorf("misfit rows = %v, want two cells and a total of 74", r)
	}
	if r[0][3] != runsfeed.Absent || r[0][4] != runsfeed.Absent {
		t.Errorf("relabelled/carve-out = %v, want em dashes (no source records them)", r[0][3:])
	}
	if shown(c, "labels-queue-link") {
		t.Error("the Labels queue link shows with no route")
	}
	opened := 0
	c.SetOnOpenLabelsQueue(func() { opened++ })
	if !shown(c, "labels-queue-link") {
		t.Fatal("the Labels queue link stays hidden with a route set")
	}
	linkByID(c, "labels-queue-link").OnClick(&core.MouseEvent{Button: core.MouseButtonLeft})
	if opened != 1 {
		t.Errorf("the link opened the queue %d times, want 1", opened)
	}
}

// The training step names the job from the ticket and the GPU queue; Pause
// and Resume stay hidden (the queue has no pause route); the progress bar
// needs a recorded step and total.
func TestTraining_JobProgressAndHiddenPauseResume(t *testing.T) {
	light(t)
	c := NewTrainingTraining()
	run := runsfeed.Run{StateName: "training", JobKey: "ck-v4"}
	c.Refill(run, nil, -1)
	if got := text(c, "job-chips"); got != "job ck-v4" {
		t.Errorf("job chip = %q, want job ck-v4", got)
	}
	for _, id := range []string{"pause", "resume", "train-progress", "training-wait", "training-queue-link"} {
		if shown(c, id) {
			t.Errorf("%s shows with nothing to act on", id)
		}
	}
	c.SetJob(runsfeed.Job{State: "running", Card: 0, Elapsed: 102 * time.Minute})
	if got := text(c, "job-chips"); got != "job ck-v4 · card 0 · running 1h 42m" {
		t.Errorf("running job chip = %q", got)
	}
	c.SetJob(runsfeed.Job{State: "queued", Position: 2, Total: 3})
	if got := text(c, "training-wait"); got != "Waiting for the card: place 2 of 3 in the queue." || !shown(c, "training-wait") {
		t.Errorf("queued wait = %q shown=%v", got, shown(c, "training-wait"))
	}
	run.Data = map[string]any{"training": map[string]any{"step": float64(50), "steps": float64(200), "epoch": float64(1), "epochs": float64(3), "loss": 0.412}}
	c.Refill(run, nil, -1)
	bar := core.FindByID(c, "train-progress").(*inputs.ProgressBar)
	if !shown(c, "train-progress") || bar.Value != 0.25 {
		t.Errorf("progress shown=%v value=%v, want 0.25", shown(c, "train-progress"), bar.Value)
	}
	if got := text(c, "job-chips"); got != "job ck-v4 · epoch 1 of 3 · loss 0.412" {
		t.Errorf("job chip with progress = %q", got)
	}
	if shown(c, "pause") || shown(c, "resume") {
		t.Error("Pause/Resume show with no route to pause a queue job")
	}
	c.SetOnOpenGPUQueue(func() {})
	if !shown(c, "training-queue-link") {
		t.Error("the GPU queue link stays hidden with a route set")
	}
}

// The budget bands, the mining parking note, the done summary and the
// withdrawn reason read from the ticket; absent facts read as dashes or say so.
func TestSmallCards_BudgetMiningDoneWithdrawn(t *testing.T) {
	light(t)
	b := NewTrainingBudget()
	b.Refill(runsfeed.Run{StateName: "budget"}, nil, -1)
	if got := text(b, "budget-chips"); got != runsfeed.Absent {
		t.Errorf("budget chip with nothing recorded = %q", got)
	}
	b.Refill(runsfeed.Run{StateName: "budget", Data: map[string]any{"budget": map[string]any{"separating": float64(19), "unmatched": float64(2)}}}, nil, -1)
	if got := text(b, "budget-chips"); got != "separating 19 · unmatched 2 · weak" {
		t.Errorf("budget chip = %q", got)
	}

	m := NewTrainingMining()
	m.Refill(runsfeed.Run{StateName: "misfits"}, nil, -1)
	if !shown(m, "mining-unreached") {
		t.Error("a run past mining reads reached; the ticket does not say it took the route")
	}
	m.Refill(runsfeed.Run{StateName: "mining"}, nil, -1)
	if !shown(m, "mining-empty") || shown(m, "mining-unreached") {
		t.Error("a run parked in mining does not show the pilot note")
	}

	d := NewTrainingDone()
	d.Refill(runsfeed.Run{StateName: "done", OutDir: "train/out/sft_v5", TunedScore: f(0.874), WorstClass: s("modality-must"), WorstClassAccuracy: f(0.91)}, nil, -1)
	if got := text(d, "done-summary"); got != "model train/out/sft_v5 · tuned mean score 0.874 · worst modality-must 0.910" {
		t.Errorf("done summary = %q", got)
	}
	d.Refill(runsfeed.Run{StateName: "done"}, nil, -1)
	if got := text(d, "done-summary"); got != "model "+runsfeed.Absent {
		t.Errorf("done summary with nothing recorded = %q", got)
	}

	w := NewTrainingWithdrawn()
	w.Refill(runsfeed.Run{StateName: "withdrawn", Data: map[string]any{"withdrawn": map[string]any{"reason": "coverage never reached"}}}, nil, -1)
	if got := text(w, "withdrawn-reason"); got != "coverage never reached" {
		t.Errorf("withdrawn reason = %q", got)
	}
	w.Refill(runsfeed.Run{StateName: "withdrawn"}, nil, -1)
	if got := text(w, "withdrawn-reason"); got != "No reason was recorded for this withdrawal." {
		t.Errorf("withdrawn with no reason = %q", got)
	}
	w.Refill(runsfeed.Run{StateName: "comparing"}, nil, -1)
	if !shown(w, "withdrawn-unreached") {
		t.Error("a run that is not withdrawn reads the withdrawn step as reached")
	}
}

// Once a model has scored, the holdout counts come from the scored cells;
// with no file on disk the scored strata still have rows, with the train count
// an em dash. A stratum is keyed by family, so two families that share a
// stratum name stay two rows.
func TestHoldout_ScoredCellsAreTheCountWhenNoFileIsOnDisk(t *testing.T) {
	light(t)
	c := NewTrainingHoldout()
	src := runsfeed.NewCorpusSource()
	c.SetGrid(src)
	scores := []runsfeed.Score{
		scoreOf("claim", "easy", runsfeed.SideBase, 100, 97),
		scoreOf("claim", "hard", runsfeed.SideBase, 40, 21),
		scoreOf("triage", "hard", runsfeed.SideBase, 10, 5),
		scoreOf("claim", "easy", runsfeed.SideTuned, 100, 99),
	}
	src.Set(runsfeed.Corpus{}, scores)
	c.Refill(runsfeed.Run{StateName: "baseline"}, scores, -1)
	expand(c, "strata-table", "claim")
	r := rows(c, "strata-table")
	if len(r) != 4 || r[0][0] != "claim" || r[0][1] != runsfeed.Absent || r[0][2] != "140" ||
		r[1][0] != "easy" || r[1][2] != "100" || r[2][0] != "hard" || r[2][2] != "40" || r[3][0] != "triage" || r[3][2] != "10" {
		t.Errorf("grid from scores = %v, want claim (140) over easy (100) and hard (40), then triage (10), train counts as dashes", r)
	}
	if got := text(c, "holdout-split"); got != runsfeed.Absent {
		t.Errorf("holdout chip with no dataset file = %q, want %q", got, runsfeed.Absent)
	}
}

const budgetBetweenBands = "Between the two bands: the budget stage decides between training and mining."

func budgetBetweenBandsRun() runsfeed.Run {
	return runsfeed.Run{StateName: "budget", Data: map[string]any{"budget": map[string]any{"separating": float64(50)}}}
}

// The route sentence is long and arrives at runtime, so the label must wrap.
func TestBudgetRouteLabelWraps(t *testing.T) {
	light(t)
	b := NewTrainingBudget()
	l := labelByID(b, "budget-route")
	if l == nil || !l.Wrap {
		t.Fatal("budget-route must wrap: its runtime sentence clips otherwise")
	}
	b.Refill(budgetBetweenBandsRun(), nil, -1)
	if got := text(b, "budget-route"); got != budgetBetweenBands {
		t.Errorf("budget route = %q, want %q", got, budgetBetweenBands)
	}
}

// Narrower than the sentence's natural width it does not fit on one line; the
// label must not end up a single-line box narrower than its text (the
// predicate pagecheck.CheckTextTruncation applies).
func TestBudgetRouteFitsAtPageWidth(t *testing.T) {
	light(t)
	b := NewTrainingBudget()
	b.Refill(budgetBetweenBandsRun(), nil, -1)
	l := labelByID(b, "budget-route")
	nat := l.Measure(render.Constraints{MaxW: 1 << 20, MaxH: 1 << 20})
	// The stepper hands a card about 600px at 1000x700, which this sentence
	// fits in; 300 forces the narrower-than-natural case the predicate guards.
	const w = 300
	if nat.W <= w {
		t.Fatalf("sentence is %dpx on one line; the test needs a narrower width than %d", nat.W, w)
	}
	size := b.Measure(render.Constraints{MaxW: w, MaxH: 4000})
	b.Layout(render.Rect{W: w, H: size.H})
	box := l.Bounds()
	if box.IsEmpty() {
		t.Fatal("budget-route was not laid out")
	}
	if nat.W > box.W && box.H < nat.H*2 {
		t.Errorf("budget-route needs %dpx but its box is %dx%d: the text clips instead of wrapping", nat.W, box.W, box.H)
	}
}
