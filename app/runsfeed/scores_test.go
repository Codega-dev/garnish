package runsfeed

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/gpuqueue"
	"example.com/garnish/app/labelfeed"
	"example.com/garnish/app/trainingdata"
)

// ScoresFor is one query over holdoutScores filtered by the run id, ordered
// family then stratum; both sides come back, side normalised to lower case.
func TestScoresFor_QueryAndDecode(t *testing.T) {
	srv := newFakeServer(t)
	var query string
	var vars map[string]any
	srv.graphql = func(q string, v map[string]any) string {
		query, vars = q, v
		return `{"data":{"holdoutScores":[
			{"family":"triage","domain":"mci","stratum":"b","side":"tuned","n":10,"hits":9,"accuracy":0.9,"compile":null,"meanScore":null},
			{"family":"claim","domain":"glimmer","stratum":"a","side":"tuned","n":20,"hits":19,"accuracy":0.95,"compile":null,"meanScore":null},
			{"family":"claim","domain":"glimmer","stratum":"a","side":"base","n":20,"hits":10,"accuracy":0.5,"compile":18,"meanScore":0.41}
		]}}`
	}
	got, err := srv.feed().ScoresFor(context.Background(), "run-1")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"holdoutScores", "runId: {_eq: $r}", "field: FAMILY, direction: ASC", "field: STRATUM, direction: ASC", "family domain stratum side n hits accuracy compile meanScore"} {
		if !strings.Contains(query, want) {
			t.Errorf("query missing %q:\n%s", want, query)
		}
	}
	if vars["r"] != "run-1" {
		t.Errorf("run variable = %v, want run-1", vars["r"])
	}
	if len(got) != 3 {
		t.Fatalf("scores = %d, want 3", len(got))
	}
	// Sorted family, stratum, then base before tuned.
	order := []string{"claim/a/base", "claim/a/tuned", "triage/b/tuned"}
	for i, s := range got {
		if id := s.Family + "/" + s.Stratum + "/" + s.Side; id != order[i] {
			t.Errorf("score %d = %s, want %s", i, id, order[i])
		}
	}
	if got[0].Domain != "glimmer" || got[2].Domain != "mci" {
		t.Errorf("domains = %q, %q, want glimmer and mci decoded", got[0].Domain, got[2].Domain)
	}
	if got[0].Compile == nil || *got[0].Compile != 18 || got[1].Compile != nil {
		t.Errorf("widget-only columns: base compile=%v tuned compile=%v, want 18 and nil", got[0].Compile, got[1].Compile)
	}
	if s, err := (Feed{}).ScoresFor(context.Background(), "run-1"); s != nil || err != nil {
		t.Errorf("an inert feed returned %v, %v", s, err)
	}
}

func scoreOf(family, stratum, side string, n, hits int) Score {
	return Score{Family: family, Stratum: stratum, Side: side, N: n, Hits: hits, Accuracy: float64(hits) / float64(n)}
}

// Micro weighs rows, macro weighs cells: a model that fails a thin stratum
// hides in the first and shows in the second. A side with no cells reports
// nothing, never zero.
func TestMicroMacroWorst(t *testing.T) {
	scores := []Score{
		scoreOf("f", "big", SideBase, 900, 891), // 0.99
		scoreOf("f", "thin", SideBase, 100, 10), // 0.10
	}
	micro, ok := Micro(scores, SideBase)
	if !ok || micro < 0.90 || micro > 0.91 {
		t.Errorf("micro = %v, %v, want ~0.901", micro, ok)
	}
	macro, ok := Macro(scores, SideBase)
	if !ok || macro < 0.54 || macro > 0.55 {
		t.Errorf("macro = %v, %v, want ~0.545", macro, ok)
	}
	worst, ok := Worst(scores, SideBase)
	if !ok || worst.Stratum != "thin" {
		t.Errorf("worst = %+v, %v, want the thin stratum", worst, ok)
	}
	if _, ok := Micro(scores, SideTuned); ok {
		t.Error("an unscored side reported a micro")
	}
	if rows := OneSide(scores, SideBase); rows[0].Stratum != "thin" {
		t.Errorf("OneSide not worst first: %+v", rows)
	}
}

// Compare joins the sides by cell; Δ exists only where both sides scored it.
func TestCompare_JoinsSidesByCell(t *testing.T) {
	scores := []Score{
		scoreOf("claim", "a", SideBase, 20, 10),
		scoreOf("claim", "a", SideTuned, 20, 19),
		scoreOf("claim", "b", SideBase, 10, 5),
		scoreOf("triage", "c", SideTuned, 8, 8),
	}
	cells := Compare(scores)
	if len(cells) != 3 {
		t.Fatalf("cells = %d, want 3", len(cells))
	}
	a := cells[0]
	if a.Stratum != "a" || a.Delta() == nil || *a.Delta() < 0.44 || *a.Delta() > 0.46 {
		t.Errorf("cell a = %+v delta %v, want +0.45", a, a.Delta())
	}
	if cells[1].Delta() != nil || cells[2].Delta() != nil {
		t.Error("a one-sided cell has a delta")
	}
}

// The adopt checklist reads the run's record: every check fails while its
// value is absent, and all four must pass for the Adopt button.
func TestAdoptChecks(t *testing.T) {
	worst := "modality-must"
	run := Run{MinClassAccuracy: 0.80, WorstClass: &worst, WorstClassAccuracy: f64(0.91), TunedScore: f64(0.95),
		Data: map[string]any{
			"mcnemar":    map[string]any{"adopt": true},
			"provenance": map[string]any{"stamped": float64(100), "rows": float64(100)},
		}}
	checks := AdoptChecks(run)
	if !AdoptReady(checks) || AdoptFailure(checks) != "" {
		t.Errorf("a passing run is not ready: %+v", checks)
	}

	blocked := run
	blocked.WorstClassAccuracy = f64(0.69)
	if f := AdoptFailure(AdoptChecks(blocked)); !strings.Contains(f, "modality-must") || !strings.Contains(f, "0.69") || !strings.Contains(f, "0.80") {
		t.Errorf("worst-class failure = %q, want the class, its value and the floor", f)
	}

	noData := run
	noData.Data = nil
	got := AdoptChecks(noData)
	if AdoptReady(got) {
		t.Error("a run with no McNemar or provenance data reads adoptable")
	}
	if got[2].Value != Absent || got[3].Value != Absent {
		t.Errorf("absent evidence read %q / %q, want em dashes", got[2].Value, got[3].Value)
	}
	if AdoptReady(AdoptChecks(Run{})) {
		t.Error("an unmeasured run reads adoptable")
	}
}

// The budget bands: 80 or more separating rows adequate, fewer than 20 weak.
func TestBudgetOf(t *testing.T) {
	for _, tc := range []struct {
		sep  any
		want string
	}{{float64(80), "adequate"}, {float64(19), "weak"}, {float64(20), "marginal"}, {nil, ""}} {
		data := map[string]any{}
		if tc.sep != nil {
			data["budget"] = map[string]any{"separating": tc.sep}
		}
		b := BudgetOf(Run{Data: data})
		if b.Band != tc.want {
			t.Errorf("separating %v = band %q, want %q", tc.sep, b.Band, tc.want)
		}
		if tc.sep == nil && b.Separating != nil {
			t.Error("an absent budget read as a number")
		}
	}
}

// Captions name the one live fact per step; a step the run has not reached
// reads "not reached", and absent numbers read as an em dash, never zero.
func TestCaptions(t *testing.T) {
	run := Run{StateName: "baseline", Dataset: "train_v4.jsonl",
		Data: map[string]any{"plan": map[string]any{"train_quota": float64(100), "holdout_quota": float64(5)}}}
	got := Captions(run, nil, Corpus{}, -1)
	if got["spec"] != "train_v4.jsonl" || got["planning"] != "quota 100 train / 5 holdout" {
		t.Errorf("reached captions = %q / %q", got["spec"], got["planning"])
	}
	if got["baseline"] != Absent {
		t.Errorf("baseline with no scores = %q, want %q", got["baseline"], Absent)
	}
	if q := Quotas(Run{}); q != Absent+" train / "+Absent+" holdout" {
		t.Errorf("quotas before planning = %q, want dashes", q)
	}
	for _, st := range []string{"budget", "training", "comparing", "adopting", "done", "withdrawn", "mining"} {
		if got[st] != "not reached" {
			t.Errorf("%s = %q, want not reached", st, got[st])
		}
	}
	scores := []Score{scoreOf("f", "a", SideBase, 10, 9), scoreOf("f", "b", SideBase, 10, 5)}
	if c := Captions(run, scores, Corpus{}, -1)["baseline"]; c != "micro 0.700 / macro 0.700" {
		t.Errorf("baseline caption = %q", c)
	}
	score := 0.41
	run.BaselineScore = &score
	if c := Captions(run, nil, Corpus{}, -1)["baseline"]; c != "score 0.410" {
		t.Errorf("baseline with only a recorded score = %q", c)
	}
	misfits := Captions(Run{StateName: "misfits"}, nil, Corpus{}, 154)["misfits"]
	if misfits != "154 open" {
		t.Errorf("misfits caption = %q, want 154 open", misfits)
	}
}

// The open Labels queue groups by family and stratum for the run's dataset
// only; the count is the sum.
func TestMisfitCells(t *testing.T) {
	open := []labelfeed.Label{
		{Family: "claim-compare", Stratum: "negation", TrainingSet: "train_v4.jsonl"},
		{Family: "claim-compare", Stratum: "negation", TrainingSet: "train_v4.jsonl"},
		{Family: "claim-compare", Stratum: "denied", TrainingSet: "train_v4.jsonl"},
		{Family: "claim-compare", Stratum: "negation", TrainingSet: "other.jsonl"},
		{TrainingSet: "train_v4.jsonl"},
	}
	cells := MisfitCells(open, "train_v4.jsonl")
	if OpenCount(cells) != 4 || len(cells) != 3 {
		t.Fatalf("cells = %+v, want 3 cells summing to 4 rows", cells)
	}
	if cells[0].Family != "claim-compare" || cells[0].Stratum != "denied" || cells[2].Family != Absent {
		t.Errorf("cells not sorted / dashed: %+v", cells)
	}
	if OpenCount(MisfitCells(open, "none.jsonl")) != 0 {
		t.Error("another dataset's labels counted")
	}
}

// ReadCorpus counts the run's two files; a missing holdout degrades its
// side only. TrainMixGap is the spread of the train shares.
func TestReadCorpusAndMixGap(t *testing.T) {
	// The corpus dir is <checkout>/train, and a ticket names its files
	// relative to the checkout, the way the driver resolves them.
	dir := filepath.Join(t.TempDir(), "train")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	rows := func(stratum string, n int) string {
		return strings.Repeat(`{"stratum":"`+stratum+`"}`+"\n", n)
	}
	if err := os.WriteFile(filepath.Join(dir, "train.jsonl"), []byte(rows("a", 6)+rows("b", 2)), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "hold.jsonl"), []byte(rows("a", 3)), 0o644); err != nil {
		t.Fatal(err)
	}
	hold := "train/hold.jsonl"
	c := ReadCorpus(dir, Run{Dataset: "train/train.jsonl", Holdout: &hold})
	if !c.TrainOK || !c.HoldoutOK || Total(c.Train) != 8 || len(c.Train) != 2 || Total(c.Holdout) != 3 {
		t.Errorf("checkout-relative corpus = %+v", c)
	}
	// A run filed with a bare name before the convention still reads.
	if c := ReadCorpus(dir, Run{Dataset: "train.jsonl"}); !c.TrainOK || Total(c.Train) != 8 {
		t.Errorf("bare-name corpus = %+v", c)
	}
	gap, ok := TrainMixGap(c.Train)
	if !ok || gap != 50 {
		t.Errorf("mix gap = %v, %v, want 50 points", gap, ok)
	}
	if _, ok := TrainMixGap([]trainingdata.StratumCount{{Stratum: "a", N: 5}}); ok {
		t.Error("a single stratum reported a mix gap")
	}
	if c := ReadCorpus("", Run{Dataset: "train.jsonl"}); c.TrainOK || c.HoldoutOK {
		t.Error("no corpus dir read as available")
	}
	// The New run dialog offers the checkout-relative form, so what it files
	// is what the driver and ReadCorpus read back.
	files := DatasetFiles(dir)
	if len(files) != 2 || files[0] != "train/hold.jsonl" || files[1] != "train/train.jsonl" {
		t.Errorf("DatasetFiles = %v", files)
	}
}

// A job is found by its queue key: running reports the card and elapsed,
// queued its place in drain order.
func TestJobFor(t *testing.T) {
	view := gpuqueue.View{
		Running: []gpuqueue.RunningJob{{Key: "run-a", GPU: 0, ElapsedSec: 90}},
		Queued: []gpuqueue.QueuedJob{
			{Key: "q2", Order: 20}, {Key: "run-b", Order: 10}, {Key: "q3", Order: 30},
		},
	}
	if j := JobFor(view, "run-a"); j.State != "running" || j.Card != 0 || j.Elapsed.Seconds() != 90 {
		t.Errorf("running job = %+v", j)
	}
	if j := JobFor(view, "run-b"); j.State != "queued" || j.Position != 1 || j.Total != 3 {
		t.Errorf("queued job = %+v, want position 1 of 3", j)
	}
	if j := JobFor(view, "ghost"); j.State != "" {
		t.Errorf("unknown key = %+v, want nothing known", j)
	}
	if j := JobFor(view, ""); j.State != "" {
		t.Errorf("empty key = %+v, want nothing known", j)
	}
}

// Holdout rows per stratum come from the base side's cells, keyed by
// family/stratum; a run only the tuned side scored falls back to its cells.
func TestHoldoutByStratum(t *testing.T) {
	scores := []Score{
		scoreOf("f1", "a", SideBase, 10, 5), scoreOf("f2", "a", SideBase, 5, 5), scoreOf("f1", "b", SideBase, 7, 7),
		scoreOf("f1", "a", SideTuned, 99, 99),
	}
	scores[1].Domain, scores[0].Domain = "glimmer", "garnish"
	scores = append(scores, scoreOf("f1", "a", SideBase, 3, 3)) // a second domain of f1/a folds in
	scores[len(scores)-1].Domain = "omni"
	got := HoldoutByStratum(scores)
	if got["f1/a"] != 13 || got["f2/a"] != 5 || got["f1/b"] != 7 || len(got) != 3 {
		t.Errorf("base-side counts = %v, want f1/a=13 (domains folded) f2/a=5 f1/b=7", got)
	}
	tunedOnly := []Score{scoreOf("f1", "a", SideTuned, 12, 6)}
	if got := HoldoutByStratum(tunedOnly); got["f1/a"] != 12 {
		t.Errorf("tuned-only counts = %v, want f1/a=12", got)
	}
	if got := HoldoutByStratum(nil); len(got) != 0 {
		t.Errorf("no scores = %v, want nothing", got)
	}
}

// ByStratum folds a side's counts across domains by (family, stratum); the
// mix gap is read over those folded strata, never per domain.
func TestByStratumAndMixGapFoldDomains(t *testing.T) {
	rows := []trainingdata.StratumCount{
		{Family: "triage", Domain: "mci", Stratum: "a", N: 30, Disagree: -1},
		{Family: "triage", Domain: "glimmer", Stratum: "a", N: 30, Disagree: -1},
		{Family: "claim", Domain: "omni", Stratum: "a", N: 40, Disagree: -1},
	}
	got := ByStratum(rows)
	if len(got) != 2 || got[0].Family != "claim" || got[0].N != 40 || got[1].Family != "triage" || got[1].N != 60 {
		t.Fatalf("ByStratum = %+v, want claim/a=40 then triage/a=60", got)
	}
	if gap, ok := TrainMixGap(rows); !ok || gap < 19.99 || gap > 20.01 {
		t.Errorf("mix gap = %v, %v, want 20 points between 40%% and 60%%", gap, ok)
	}
	if StratumKey("", "a") != "a" || StratumKey("f", "a") != "f/a" {
		t.Error("StratumKey does not join family and stratum")
	}
}
