package runsfeed

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"example.com/garnish/app/gpuqueue"
	"example.com/garnish/app/labelfeed"
	"example.com/garnish/app/trainingdata"
)

// Policy numbers the page shows: the budget bands the budget stage routes
// on. The per-stratum quotas are not here: they are planning guesses the
// driver writes on the ticket (data.plan.train_quota, holdout_quota), read
// through Quotas.
const (
	// BudgetAdequate separating rows or more is an adequate discriminating
	// budget; fewer than BudgetWeak is weak.
	BudgetAdequate = 80
	BudgetWeak     = 20
	// MeanScoreFloor is the tuned mean score the adopt guard requires
	// (mci vocab guardSFTAdopt: ticket.tunedScore >= 0.85).
	MeanScoreFloor = 0.85
	// WeakDiscordant discordant items or fewer cannot separate two models.
	WeakDiscordant = 20
	// TrainMixGapPoints is the train-mix spread, in percentage points, past
	// which the holdout step warns.
	TrainMixGapPoints = 3.0
)

// The two sides a holdout score is recorded for.
const (
	SideBase  = "base"
	SideTuned = "tuned"
)

// Score is one per-stratum holdout score: a family, domain and stratum
// cell, the model side it grades, and how it did. It is one holdoutScores
// row. Domain is the subject the row's stratum was scored under (glimmer,
// garnish, omni, mci, ...), empty for rows scored before the column
// existed.
//
// **invariant:** Accuracy is hits / n as recorded; a cell with N == 0 never
// reaches a caller as a measured zero (the table cannot hold one: a cell
// exists because rows were scored).
type Score struct {
	Family    string
	Domain    string
	Stratum   string
	Side      string // SideBase | SideTuned
	N         int
	Hits      int
	Accuracy  float64
	Compile   *int     // widget family only
	MeanScore *float64 // widget family only
}

// ScoresFor reads every holdout score of one run, both sides, sorted by
// family then stratum then side. It is one query over holdoutScores
// filtered by runId; an empty run (no scores recorded yet) returns an empty
// slice, which a caller renders as "not reached", never as zeros.
func (f Feed) ScoresFor(ctx context.Context, runID string) ([]Score, error) {
	if f.C == nil || runID == "" {
		return nil, nil
	}
	var resp struct {
		Rows []struct {
			Family    string   `json:"family"`
			Domain    string   `json:"domain"`
			Stratum   string   `json:"stratum"`
			Side      string   `json:"side"`
			N         int      `json:"n"`
			Hits      int      `json:"hits"`
			Accuracy  float64  `json:"accuracy"`
			Compile   *int     `json:"compile"`
			MeanScore *float64 `json:"meanScore"`
		} `json:"holdoutScores"`
	}
	const q = `query($r: UUID!) { holdoutScores(filter: {runId: {_eq: $r}}, orderBy: [{field: FAMILY, direction: ASC}, {field: STRATUM, direction: ASC}], limit: 1000) { family domain stratum side n hits accuracy compile meanScore } }`
	raw, err := f.C.Execute(ctx, q, map[string]any{"r": runID})
	if err != nil {
		return nil, fmt.Errorf("reading holdoutScores: %w", err)
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("decoding holdoutScores: %w", err)
	}
	out := make([]Score, 0, len(resp.Rows))
	for _, r := range resp.Rows {
		out = append(out, Score{
			Family: r.Family, Domain: r.Domain, Stratum: r.Stratum, Side: strings.ToLower(r.Side),
			N: r.N, Hits: r.Hits, Accuracy: r.Accuracy, Compile: r.Compile, MeanScore: r.MeanScore,
		})
	}
	sortScores(out)
	return out, nil
}

// sortScores orders scores family, domain, stratum, side (base before
// tuned).
func sortScores(s []Score) {
	sort.SliceStable(s, func(i, j int) bool {
		if s[i].Family != s[j].Family {
			return s[i].Family < s[j].Family
		}
		if s[i].Domain != s[j].Domain {
			return s[i].Domain < s[j].Domain
		}
		if s[i].Stratum != s[j].Stratum {
			return s[i].Stratum < s[j].Stratum
		}
		return s[i].Side == SideBase && s[j].Side != SideBase
	})
}

// OneSide returns the scores of one side, worst accuracy first (ties by
// family then stratum), the order the baseline table reads in.
func OneSide(scores []Score, side string) []Score {
	var out []Score
	for _, s := range scores {
		if s.Side == side {
			out = append(out, s)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Accuracy != out[j].Accuracy {
			return out[i].Accuracy < out[j].Accuracy
		}
		if out[i].Family != out[j].Family {
			return out[i].Family < out[j].Family
		}
		return out[i].Stratum < out[j].Stratum
	})
	return out
}

// Micro is one side's overall accuracy: total hits over total rows. ok is
// false when the side has no scored rows.
func Micro(scores []Score, side string) (acc float64, ok bool) {
	var hits, n int
	for _, s := range scores {
		if s.Side == side {
			hits += s.Hits
			n += s.N
		}
	}
	if n == 0 {
		return 0, false
	}
	return float64(hits) / float64(n), true
}

// Macro is one side's unweighted mean over its cells' accuracies — the
// number that shows a model failing a thin stratum its micro hides. ok is
// false when the side has no cells.
func Macro(scores []Score, side string) (acc float64, ok bool) {
	var sum float64
	var cells int
	for _, s := range scores {
		if s.Side == side {
			sum += s.Accuracy
			cells++
		}
	}
	if cells == 0 {
		return 0, false
	}
	return sum / float64(cells), true
}

// Worst is one side's lowest-accuracy cell. ok is false when the side has
// no cells.
func Worst(scores []Score, side string) (Score, bool) {
	rows := OneSide(scores, side)
	if len(rows) == 0 {
		return Score{}, false
	}
	return rows[0], true
}

// Cell is one family/stratum cell with both sides joined: the comparing
// table's row.
type Cell struct {
	Family  string
	Stratum string
	N       int
	Base    *float64
	Tuned   *float64
}

// Delta is tuned minus base, nil unless both sides scored the cell.
func (c Cell) Delta() *float64 {
	if c.Base == nil || c.Tuned == nil {
		return nil
	}
	d := *c.Tuned - *c.Base
	return &d
}

// Compare joins the two sides by cell (family and stratum), sorted by
// family then stratum. N is the cell's row count (the tuned side's when
// both scored it).
func Compare(scores []Score) []Cell {
	type key struct{ family, stratum string }
	idx := map[key]*Cell{}
	var order []key
	for _, s := range scores {
		k := key{s.Family, s.Stratum}
		c, ok := idx[k]
		if !ok {
			c = &Cell{Family: s.Family, Stratum: s.Stratum, N: s.N}
			idx[k] = c
			order = append(order, k)
		}
		acc := s.Accuracy
		switch s.Side {
		case SideBase:
			c.Base = &acc
		case SideTuned:
			c.Tuned = &acc
			c.N = s.N
		}
	}
	sort.Slice(order, func(i, j int) bool {
		if order[i].family != order[j].family {
			return order[i].family < order[j].family
		}
		return order[i].stratum < order[j].stratum
	})
	out := make([]Cell, 0, len(order))
	for _, k := range order {
		out = append(out, *idx[k])
	}
	return out
}

// Corpus is a run's per-stratum row counts as the files on disk show them:
// the dataset (train) file and the holdout file. Each side reports ok
// separately so a missing holdout degrades its columns, never the table.
type Corpus struct {
	Train     []trainingdata.StratumCount
	Holdout   []trainingdata.StratumCount
	TrainOK   bool
	HoldoutOK bool
}

// ReadCorpus counts a run's dataset and holdout files. A ticket names them
// relative to the mci checkout ("train/x.jsonl" — the form the driver
// resolves and the New run dialog files); dir is the checkout's corpus dir
// (mci/train), so each name is read against dir's parent, falling back to
// a bare name under dir for runs filed before the convention. An empty dir
// (no corpus checkout) reads as neither side available.
func ReadCorpus(dir string, run Run) Corpus {
	holdout := ""
	if run.Holdout != nil {
		holdout = *run.Holdout
	}
	train, hold, trainOK, holdOK := trainingdata.StrataFile(dir, corpusRel(dir, run.Dataset), corpusRel(dir, holdout))
	return Corpus{Train: train, Holdout: hold, TrainOK: trainOK, HoldoutOK: holdOK}
}

// Total is the summed rows of one side's strata.
func Total(rows []trainingdata.StratumCount) int {
	n := 0
	for _, r := range rows {
		n += r.N
	}
	return n
}

// StratumKey is the key a stratum is reported under: "family/stratum", or
// the bare stratum when the row carries no family. Domains fold into it — a
// stratum is reported across the domains it spans.
func StratumKey(family, stratum string) string {
	if family == "" {
		return stratum
	}
	return family + "/" + stratum
}

// ByStratum folds a corpus side's counts across domains: one entry per
// (family, stratum), N summed, sorted by family then stratum. Disagree is
// summed over the entries that carry the signal and stays -1 when none do.
func ByStratum(rows []trainingdata.StratumCount) []trainingdata.StratumCount {
	idx := map[string]int{}
	var out []trainingdata.StratumCount
	for _, r := range rows {
		k := StratumKey(r.Family, r.Stratum)
		i, ok := idx[k]
		if !ok {
			idx[k] = len(out)
			out = append(out, trainingdata.StratumCount{Family: r.Family, Stratum: r.Stratum, Disagree: -1})
			i = len(out) - 1
		}
		out[i].N += r.N
		if r.Disagree >= 0 {
			if out[i].Disagree < 0 {
				out[i].Disagree = 0
			}
			out[i].Disagree += r.Disagree
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Family != out[j].Family {
			return out[i].Family < out[j].Family
		}
		return out[i].Stratum < out[j].Stratum
	})
	return out
}

// HoldoutByStratum is how many holdout rows each stratum has, keyed by
// StratumKey (family/stratum) and summed over its domains from the scored
// cells: the base side's when it scored, else the tuned side's. It is the
// authoritative holdout count once a model has scored, and the only one a
// run whose holdout file is not on disk has.
func HoldoutByStratum(scores []Score) map[string]int {
	side := SideBase
	if _, ok := Micro(scores, SideBase); !ok {
		side = SideTuned
	}
	out := map[string]int{}
	for _, s := range scores {
		if s.Side == side {
			out[StratumKey(s.Family, s.Stratum)] += s.N
		}
	}
	return out
}

// TrainMixGap is the spread, in percentage points, between the largest and
// smallest stratum's share of the train rows (strata keyed by family and
// stratum, domains folded): the composition check the holdout step runs
// before any model has scored anything. ok is false when there are fewer
// than two strata or no rows.
func TrainMixGap(train []trainingdata.StratumCount) (points float64, ok bool) {
	train = ByStratum(train)
	total := Total(train)
	if len(train) < 2 || total == 0 {
		return 0, false
	}
	lo, hi := 1.0, 0.0
	for _, r := range train {
		share := float64(r.N) / float64(total)
		if share < lo {
			lo = share
		}
		if share > hi {
			hi = share
		}
	}
	return (hi - lo) * 100, true
}

// corpusRel maps a ticket's checkout-relative file name to a name under
// dir: "train/x.jsonl" with dir mci/train is "x.jsonl". A name that is not
// on disk that way (a bare name filed before the convention) passes
// through unchanged.
func corpusRel(dir, file string) string {
	if dir == "" || file == "" || filepath.IsAbs(file) {
		return file
	}
	abs := filepath.Join(filepath.Dir(dir), filepath.FromSlash(file))
	if _, err := os.Stat(abs); err != nil {
		return file
	}
	if rel, err := filepath.Rel(dir, abs); err == nil {
		return rel
	}
	return file
}

// DatasetFiles lists the dataset files a new run can be filed against: the
// .jsonl files directly under the corpus dir, sorted, each named relative
// to the mci checkout ("train/x.jsonl") — the form the driver resolves and
// ReadCorpus reads back. Empty when there is no corpus checkout.
func DatasetFiles(dir string) []string {
	if dir == "" {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".jsonl") {
			out = append(out, filepath.ToSlash(filepath.Join(filepath.Base(dir), e.Name())))
		}
	}
	sort.Strings(out)
	return out
}

// Check is one line of the adopt checklist: what is checked, the value it
// reads, and whether it passes. A check whose value is absent fails — the
// guard never reads an unmeasured number as a pass.
type Check struct {
	Item string
	// Short names the item in a caption too narrow for Item.
	Short string
	Value string
	OK    bool
}

// AdoptChecks evaluates the adopt checklist from the run's record: the
// worst class against the floor filed with the run, the tuned mean score
// against the guard's bar, the paired McNemar verdict, and provenance.
func AdoptChecks(run Run) []Check {
	worst := Check{Item: "Worst class at or above the floor", Short: "worst class", Value: Absent}
	if run.WorstClassAccuracy != nil {
		name := Absent
		if run.WorstClass != nil && *run.WorstClass != "" {
			name = *run.WorstClass
		}
		worst.Value = fmt.Sprintf("%s %.2f against %.2f", name, *run.WorstClassAccuracy, run.MinClassAccuracy)
		worst.OK = *run.WorstClassAccuracy >= run.MinClassAccuracy
	}
	mean := Check{Item: fmt.Sprintf("Mean score at or above %.2f", MeanScoreFloor), Short: "mean score", Value: Absent}
	if run.TunedScore != nil {
		mean.Value = fmt.Sprintf("%.3f", *run.TunedScore)
		mean.OK = *run.TunedScore >= MeanScoreFloor
	}
	mcnemar := Check{Item: "McNemar not significantly worse", Short: "McNemar", Value: Absent}
	if adopt := run.DataBool("mcnemar", "adopt"); adopt != nil {
		mcnemar.OK = *adopt
		mcnemar.Value = "blocked"
		if *adopt {
			mcnemar.Value = "adopt"
		}
	}
	prov := Check{Item: "Provenance complete", Short: "provenance", Value: Absent}
	stamped, rows := run.DataFloat("provenance", "stamped"), run.DataFloat("provenance", "rows")
	if stamped != nil && rows != nil {
		prov.Value = fmt.Sprintf("%d / %d", int(*stamped), int(*rows))
		prov.OK = *rows > 0 && *stamped == *rows
	}
	return []Check{worst, mean, mcnemar, prov}
}

// AdoptReady reports whether every check passes, the condition for showing
// the Adopt button.
func AdoptReady(checks []Check) bool {
	for _, c := range checks {
		if !c.OK {
			return false
		}
	}
	return len(checks) > 0
}

// FirstFailing is the first check that does not pass.
func FirstFailing(checks []Check) (Check, bool) {
	for _, c := range checks {
		if !c.OK {
			return c, true
		}
	}
	return Check{}, false
}

// AdoptFailure names what blocks adoption: the first failing check with its
// value, "" when every check passes.
func AdoptFailure(checks []Check) string {
	if c, ok := FirstFailing(checks); ok {
		return fmt.Sprintf("%s: %s", c.Item, c.Value)
	}
	return ""
}

// Budget is the discriminating budget a run recorded: how many rows
// separate any two models, how many no model separated, and the band the
// separating count falls in.
type Budget struct {
	Separating *int
	Unmatched  *int
	// Band is "adequate" (BudgetAdequate or more), "weak" (fewer than
	// BudgetWeak), "marginal" between, and "" when nothing is recorded.
	Band string
}

// BudgetOf reads the budget from the run's side-channel.
func BudgetOf(run Run) Budget {
	var b Budget
	if v := run.DataFloat("budget", "separating"); v != nil {
		n := int(*v)
		b.Separating = &n
		switch {
		case n >= BudgetAdequate:
			b.Band = "adequate"
		case n < BudgetWeak:
			b.Band = "weak"
		default:
			b.Band = "marginal"
		}
	}
	if v := run.DataFloat("budget", "unmatched"); v != nil {
		n := int(*v)
		b.Unmatched = &n
	}
	return b
}

// Absent is how a number the record does not carry reads: an em dash,
// never a zero.
const Absent = "—"

// Captions returns the rail's second line for every state: the one live
// fact each step names, from the run's columns and data, its scores, the
// corpus counts, and the open Labels count (negative when unknown). A step
// the run has not reached reads "not reached", never a zero.
func Captions(run Run, scores []Score, corpus Corpus, openLabels int) map[string]string {
	out := make(map[string]string, len(RailOrder))
	for _, st := range RailOrder {
		if !run.Reached(st) && run.StateName != st {
			out[st] = "not reached"
			continue
		}
		out[st] = caption(st, run, scores, corpus, openLabels)
	}
	return out
}

func caption(state string, run Run, scores []Score, corpus Corpus, openLabels int) string {
	switch state {
	case "spec":
		if run.Dataset != "" {
			return run.Dataset
		}
		return Absent
	case "planning":
		return "quota " + Quotas(run)
	case "generating":
		if !corpus.TrainOK {
			return Absent
		}
		return fmt.Sprintf("%d rows · %d strata", Total(corpus.Train), len(ByStratum(corpus.Train)))
	case "holdout":
		if !corpus.HoldoutOK {
			return Absent
		}
		covered := 0
		for _, h := range ByStratum(corpus.Holdout) {
			if h.N > 0 {
				covered++
			}
		}
		return fmt.Sprintf("%d · %d of %d strata", Total(corpus.Holdout), covered, len(ByStratum(corpus.Train)))
	case "baseline":
		return microMacro(scores, SideBase, run.BaselineScore)
	case "budget":
		b := BudgetOf(run)
		if b.Separating == nil {
			return Absent
		}
		return fmt.Sprintf("%d separating · %s", *b.Separating, b.Band)
	case "training":
		if run.JobKey == "" {
			return Absent
		}
		return run.JobKey
	case "mining":
		return Absent
	case "misfits":
		switch {
		case openLabels >= 0:
			return fmt.Sprintf("%d open", openLabels)
		case run.MisfitsOpen != nil:
			return fmt.Sprintf("%d open", *run.MisfitsOpen)
		}
		return Absent
	case "comparing":
		return microMacro(scores, SideTuned, run.TunedScore)
	case "adopting":
		if c, ok := FirstFailing(AdoptChecks(run)); ok {
			return "blocked · " + c.Short
		}
		return "ready to adopt"
	case "done":
		if run.OutDir != "" {
			return run.OutDir
		}
		return Absent
	case "withdrawn":
		if r := run.DataString("withdrawn", "reason"); r != "" {
			return r
		}
		return Absent
	}
	return ""
}

// microMacro is the "micro .920 / macro .702" caption of a graded side,
// falling back to the run's recorded mean score when the per-stratum scores
// have not landed.
func microMacro(scores []Score, side string, mean *float64) string {
	micro, ok1 := Micro(scores, side)
	macro, ok2 := Macro(scores, side)
	if ok1 && ok2 {
		return fmt.Sprintf("micro %.3f / macro %.3f", micro, macro)
	}
	if mean != nil {
		return fmt.Sprintf("score %.3f", *mean)
	}
	return Absent
}

// MisfitCell is one family and stratum of the open Labels queue for a run's
// dataset: how many tickets still await a person.
type MisfitCell struct {
	Family  string
	Stratum string
	Rows    int
}

// MisfitCells groups the open Labels tickets whose training set is the
// run's dataset into family and stratum cells, sorted by family then
// stratum. A label with no family or stratum groups under "—". It is the
// misfits step's rows; their sum is the step's open count.
func MisfitCells(open []labelfeed.Label, dataset string) []MisfitCell {
	type key struct{ family, stratum string }
	idx := map[key]*MisfitCell{}
	var order []key
	for _, l := range open {
		if l.TrainingSet != dataset {
			continue
		}
		k := key{orDash(l.Family), orDash(l.Stratum)}
		c, ok := idx[k]
		if !ok {
			c = &MisfitCell{Family: k.family, Stratum: k.stratum}
			idx[k] = c
			order = append(order, k)
		}
		c.Rows++
	}
	sort.Slice(order, func(i, j int) bool {
		if order[i].family != order[j].family {
			return order[i].family < order[j].family
		}
		return order[i].stratum < order[j].stratum
	})
	out := make([]MisfitCell, 0, len(order))
	for _, k := range order {
		out = append(out, *idx[k])
	}
	return out
}

// OpenCount is the summed rows of the misfit cells.
func OpenCount(cells []MisfitCell) int {
	n := 0
	for _, c := range cells {
		n += c.Rows
	}
	return n
}

func orDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return Absent
	}
	return s
}

// Job is where a run's GPU job stands in the queue: not queued (a run in a
// state with no job in flight, or a probe that could not answer), running on
// a card, or waiting for one.
type Job struct {
	// State is "" (nothing known), "running", or "queued".
	State string
	// Card is the running job's GPU index; Elapsed is how long it has run.
	Card    int
	Elapsed time.Duration
	// Position is the 1-based place of a queued job in drain order, of Total
	// queued jobs.
	Position int
	Total    int
}

// JobFor finds a run's job, by its GPU-queue key, in one queue view.
func JobFor(view gpuqueue.View, key string) Job {
	if key == "" {
		return Job{}
	}
	for _, r := range view.Running {
		if r.Key == key {
			return Job{State: "running", Card: r.GPU, Elapsed: time.Duration(r.ElapsedSec * float64(time.Second))}
		}
	}
	queued := append([]gpuqueue.QueuedJob(nil), view.Queued...)
	sort.SliceStable(queued, func(i, j int) bool { return queued[i].Order < queued[j].Order })
	for i, q := range queued {
		if q.Key == key {
			return Job{State: "queued", Position: i + 1, Total: len(queued)}
		}
	}
	return Job{}
}

// HasRuns reports whether any run exists, with one cheap query: the page
// asks it to tell "no runs filed yet" from "the table did not load".
func (f Feed) HasRuns(ctx context.Context) (bool, error) {
	if f.C == nil {
		return false, nil
	}
	var resp struct {
		Rows []struct {
			ID string `json:"id"`
		} `json:"sftTrainings"`
	}
	raw, err := f.C.Execute(ctx, `query { sftTrainings(limit: 1) { id } }`, nil)
	if err != nil {
		return false, fmt.Errorf("reading sftTrainings: %w", err)
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return false, fmt.Errorf("decoding sftTrainings: %w", err)
	}
	return len(resp.Rows) > 0, nil
}

// Quotas renders the run's per-stratum quotas as planning recorded them,
// "<train> train / <holdout> holdout", each an em dash until planning has
// written it. They are guesses, never gates: a stratum below them still
// trains and is still reported.
func Quotas(run Run) string {
	q := func(key string) string {
		if v := run.DataFloat("plan", key); v != nil {
			return fmt.Sprintf("%g", *v)
		}
		return Absent
	}
	return q("train_quota") + " train / " + q("holdout_quota") + " holdout"
}
