package runsfeed

import (
	"math"
	"testing"

	"example.com/garnish/app/trainingdata"
	"github.com/ricochet2200/glimmer/data"
)

// page reads one parent's rows from the synchronous source.
func page(t *testing.T, s *CorpusSource, parent string) data.Page[data.Row] {
	t.Helper()
	var got data.Page[data.Row]
	called := false
	s.Page(data.Key(parent), 0, 0, func(p data.Page[data.Row], err error) {
		if err != nil {
			t.Fatalf("Page(%q): %v", parent, err)
		}
		got, called = p, true
	})
	if !called {
		t.Fatalf("Page(%q) did not call done synchronously", parent)
	}
	return got
}

func keys(p data.Page[data.Row]) []string {
	out := make([]string, 0, len(p.Items))
	for _, r := range p.Items {
		out = append(out, string(r.Key))
	}
	return out
}

func eqStrings(a, b []string) bool {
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

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func counts(family, domain string, ns ...int) []trainingdata.StratumCount {
	var out []trainingdata.StratumCount
	for i, n := range ns {
		out = append(out, trainingdata.StratumCount{Family: family, Domain: domain, Stratum: []string{"s1", "s2", "s3"}[i], N: n, Disagree: -1})
	}
	return out
}

func cat(parts ...[]trainingdata.StratumCount) []trainingdata.StratumCount {
	var out []trainingdata.StratumCount
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func dscore(family, domain, stratum, side string, n, hits int) Score {
	s := scoreOf(family, stratum, side, n, hits)
	s.Domain = domain
	return s
}

// fixture is two families x two domains x three strata. Only claim is scored
// (both sides, one of its strata unscored); triage has counts alone. The
// claim scores are deliberately uneven so micro and macro differ.
func fixture() (Corpus, []Score) {
	corpus := Corpus{
		Train: cat(
			counts("claim", "glimmer", 200, 40, 100), counts("claim", "omni", 50, 50, 10),
			counts("triage", "garnish", 7, 8, 9), counts("triage", "mci", 100, 100, 100),
		),
		Holdout: cat(
			counts("claim", "glimmer", 100, 10, 20), counts("claim", "omni", 30, 10, 5),
			counts("triage", "garnish", 3, 3, 3), counts("triage", "mci", 30, 30, 30),
		),
		TrainOK: true, HoldoutOK: true,
	}
	scores := []Score{
		dscore("claim", "glimmer", "s1", SideBase, 100, 90), dscore("claim", "glimmer", "s1", SideTuned, 100, 95),
		dscore("claim", "glimmer", "s2", SideBase, 10, 2), dscore("claim", "glimmer", "s2", SideTuned, 10, 6),
		dscore("claim", "glimmer", "s3", SideBase, 20, 10), dscore("claim", "glimmer", "s3", SideTuned, 20, 16),
		dscore("claim", "omni", "s1", SideBase, 30, 30), dscore("claim", "omni", "s1", SideTuned, 30, 30),
		dscore("claim", "omni", "s2", SideBase, 10, 5), dscore("claim", "omni", "s2", SideTuned, 10, 7),
		// claim/omni/s3 is never scored.
	}
	return corpus, scores
}

func num(t *testing.T, r data.Row, key string) float64 {
	t.Helper()
	v, ok := r.Record[key].(float64)
	if !ok {
		t.Fatalf("row %s has no %q: %v", r.Key, key, r.Record)
	}
	return v
}

// The three page levels: families at the root, a family's domains, a
// domain's strata; a stratum and an unknown key have no children. Every
// level is sorted by name and Total is the level's count.
func TestCorpusSource_ThreePageLevels(t *testing.T) {
	s := NewCorpusSource()
	s.Set(fixture())

	root := page(t, s, "")
	if !eqStrings(keys(root), []string{"claim", "triage"}) || root.Total != 2 {
		t.Fatalf("root = %v total %d, want [claim triage]", keys(root), root.Total)
	}
	for _, r := range root.Items {
		if !r.HasKids || r.Record["level"] != "family" {
			t.Errorf("family row %s: HasKids=%v level=%v", r.Key, r.HasKids, r.Record["level"])
		}
	}
	doms := page(t, s, "claim")
	if !eqStrings(keys(doms), []string{"claim/glimmer", "claim/omni"}) || doms.Total != 2 {
		t.Fatalf("claim domains = %v", keys(doms))
	}
	if !doms.Items[0].HasKids || doms.Items[0].Label != "glimmer" {
		t.Errorf("domain row = %+v", doms.Items[0])
	}
	strata := page(t, s, "claim/glimmer")
	if !eqStrings(keys(strata), []string{"claim/glimmer/s1", "claim/glimmer/s2", "claim/glimmer/s3"}) || strata.Total != 3 {
		t.Fatalf("claim/glimmer strata = %v", keys(strata))
	}
	if strata.Items[0].HasKids || strata.Items[0].Record["level"] != "stratum" || strata.Items[0].Label != "s1" {
		t.Errorf("stratum row = %+v", strata.Items[0])
	}
	for _, parent := range []string{"claim/glimmer/s1", "nope", "claim/nope"} {
		if p := page(t, s, parent); len(p.Items) != 0 || p.Total != 0 {
			t.Errorf("Page(%q) = %v, want empty", parent, keys(p))
		}
	}
	// A window is a window: offset and limit slice the sorted level.
	var win data.Page[data.Row]
	s.Page("claim/glimmer", 1, 1, func(p data.Page[data.Row], _ error) { win = p })
	if len(win.Items) != 1 || win.Items[0].Key != "claim/glimmer/s2" || win.Total != 3 {
		t.Errorf("window = %v total %d", keys(win), win.Total)
	}
}

// Leaves show counts and recorded accuracies; parents sum the counts, take
// the micro accuracy (hits over rows) of the strata under them for Base and
// Tuned, Δ over the strata both sides scored, and the macro (unweighted
// mean) on the tuned side. On this uneven fixture micro and macro differ.
func TestCorpusSource_RollUpArithmetic(t *testing.T) {
	s := NewCorpusSource()
	s.Set(fixture())

	cols := s.Columns()
	want := []string{"Name", "Train", "Holdout", "Base", "Tuned", "Change", "Macro"}
	if len(cols) != len(want) {
		t.Fatalf("columns = %d, want %d", len(cols), len(want))
	}
	for i, w := range want {
		if cols[i].Title != w {
			t.Errorf("column %d = %q, want %q", i, cols[i].Title, w)
		}
	}

	claim := page(t, s, "").Items[0]
	if claim.Record["train"] != 450 || claim.Record["holdout"] != 175 {
		t.Errorf("claim counts = %v / %v, want 450 / 175", claim.Record["train"], claim.Record["holdout"])
	}
	// Base: 137 hits of 170 rows (micro) against the mean of five accuracies
	// (macro); the paired Δ is (154-137)/170.
	if got := num(t, claim, "base"); !near(got, 137.0/170) {
		t.Errorf("claim base micro = %v, want 137/170", got)
	}
	if got := num(t, claim, "tuned"); !near(got, 154.0/170) {
		t.Errorf("claim tuned micro = %v, want 154/170", got)
	}
	if got := num(t, claim, "delta"); !near(got, 17.0/170) {
		t.Errorf("claim delta = %v, want 17/170", got)
	}
	macro := num(t, claim, "macro")
	if !near(macro, (0.95+0.6+0.8+1.0+0.7)/5) {
		t.Errorf("claim macro = %v, want the mean of the five tuned accuracies", macro)
	}
	if near(macro, num(t, claim, "tuned")) {
		t.Error("micro equals macro on a deliberately uneven fixture")
	}
	if claim.Texts[colBase] != "0.806" || claim.Texts[colTuned] != "0.906" || claim.Texts[colDelta] != "+0.100" || claim.Texts[colMacro] != "0.810" {
		t.Errorf("claim texts = %q", claim.Texts)
	}

	glimmer := page(t, s, "claim").Items[0]
	if got := num(t, glimmer, "base"); !near(got, 102.0/130) {
		t.Errorf("claim/glimmer base micro = %v, want 102/130", got)
	}
	if got := num(t, glimmer, "macro"); !near(got, (0.95+0.6+0.8)/3) {
		t.Errorf("claim/glimmer macro = %v", got)
	}

	// A leaf shows its own recorded numbers and no macro.
	s2 := page(t, s, "claim/glimmer").Items[1]
	if s2.Record["train"] != 40 || s2.Record["holdout"] != 10 || !near(num(t, s2, "base"), 0.2) || !near(num(t, s2, "tuned"), 0.6) || !near(num(t, s2, "delta"), 0.4) {
		t.Errorf("leaf claim/glimmer/s2 = %v", s2.Record)
	}
	if s2.Texts[colMacro] != "" || s2.Texts[colTrain] != "40" || s2.Texts[colHoldout] != "10" || s2.Texts[colDelta] != "+0.400" {
		t.Errorf("leaf texts = %q", s2.Texts)
	}

	// An unscored stratum reads dashes, never zeros.
	s3 := page(t, s, "claim/omni").Items[2]
	if s3.Texts[colBase] != Absent || s3.Texts[colTuned] != Absent || s3.Texts[colDelta] != Absent {
		t.Errorf("unscored leaf texts = %q, want dashes", s3.Texts)
	}
	// An unscored family reads dashes on the parents too.
	triage := page(t, s, "").Items[1]
	if triage.Texts[colBase] != Absent || triage.Texts[colMacro] != Absent || triage.Record["train"] != 324 {
		t.Errorf("unscored family = %q %v", triage.Texts, triage.Record)
	}
}

// With only the base side scored the macro reads the base side; a stratum
// scored but absent from the corpus files still appears, with Train and
// Holdout dashes when the files are not on disk.
func TestCorpusSource_ScoresWithoutFiles(t *testing.T) {
	s := NewCorpusSource()
	s.Set(Corpus{}, []Score{
		dscore("claim", "omni", "s1", SideBase, 10, 5),
		dscore("claim", "omni", "s2", SideBase, 30, 30),
	})
	fam := page(t, s, "").Items[0]
	if fam.Texts[colTrain] != Absent {
		t.Errorf("train with no file = %q, want a dash", fam.Texts[colTrain])
	}
	// The holdout count falls back to the scored rows.
	if fam.Record["holdout"] != 40 {
		t.Errorf("holdout = %v, want the scored 40", fam.Record["holdout"])
	}
	if got := num(t, fam, "base"); !near(got, 35.0/40) {
		t.Errorf("base micro = %v, want 35/40", got)
	}
	if got := num(t, fam, "macro"); !near(got, 0.75) {
		t.Errorf("base macro = %v, want (0.5+1)/2", got)
	}
	leaf := page(t, s, "claim/omni").Items[0]
	if leaf.Label != "s1" || leaf.Texts[colTrain] != Absent || leaf.Texts[colTuned] != Absent {
		t.Errorf("score-only leaf = %q", leaf.Texts)
	}
}

// A family none of whose strata carry a domain nests its strata directly;
// another family in the same union keeps its domain level. A score filed
// without a domain joins the one corpus cell sharing its family and stratum.
func TestCorpusSource_SkippedDomainLevel(t *testing.T) {
	s := NewCorpusSource()
	corpus := Corpus{
		Train:   cat(counts("old", "", 5, 7), counts("new", "mci", 3)),
		TrainOK: true,
	}
	scores := []Score{scoreOf("old", "s1", SideBase, 10, 8)} // no domain: joins old//s1
	s.Set(corpus, scores)

	old := page(t, s, "old")
	if !eqStrings(keys(old), []string{"old//s1", "old//s2"}) {
		t.Fatalf("old family children = %v, want its strata directly", keys(old))
	}
	if old.Items[0].HasKids || old.Items[0].Record["level"] != "stratum" {
		t.Errorf("skipped-domain child = %+v", old.Items[0])
	}
	if got := num(t, old.Items[0], "base"); !near(got, 0.8) || old.Items[0].Record["train"] != 5 {
		t.Errorf("domainless score did not join its cell: %v", old.Items[0].Record)
	}
	if p := page(t, s, "old//s1"); len(p.Items) != 0 {
		t.Error("a stratum has children")
	}
	nw := page(t, s, "new")
	if !eqStrings(keys(nw), []string{"new/mci"}) || !nw.Items[0].HasKids {
		t.Errorf("new family children = %v, want its domain", keys(nw))
	}
	if !eqStrings(keys(page(t, s, "new/mci")), []string{"new/mci/s1"}) {
		t.Errorf("new/mci strata = %v", keys(page(t, s, "new/mci")))
	}
	// Exactly one score row total: the join did not leave a second cell.
	fam := page(t, s, "").Items[1]
	if fam.Key != "old" || fam.Record["strata"] != 2 {
		t.Errorf("old family strata = %v, want 2", fam.Record["strata"])
	}
}

// Set replaces the content and publishes exactly one reload.
func TestCorpusSource_SetPublishesOneReload(t *testing.T) {
	s := NewCorpusSource()
	var kinds []data.ChangeKind
	s.Changes().Subscribe(func(c data.Change[data.Row]) { kinds = append(kinds, c.Kind) })
	s.Set(fixture())
	if len(kinds) != 1 || kinds[0] != data.ChangeReload {
		t.Fatalf("changes after one Set = %v, want exactly one reload", kinds)
	}
	s.Set(Corpus{}, nil)
	if len(kinds) != 2 {
		t.Errorf("changes after two Sets = %v", kinds)
	}
	if p := page(t, s, ""); len(p.Items) != 0 || p.Total != 0 {
		t.Errorf("an emptied source still lists %v", keys(p))
	}
}

// A Filtered mirror follows every Set of its source, narrows its own strata
// with SetTrainBounds (rolling the parents up over what remains and dropping
// the parents left empty) and leaves the source itself untouched.
func TestCorpusSource_FilteredMirrorAndBounds(t *testing.T) {
	s := NewCorpusSource()
	s.Set(fixture())
	m := s.Filtered()
	if got := keys(page(t, m, "claim/glimmer")); len(got) != 3 {
		t.Fatalf("a mirror starts with the source's content, got %v", got)
	}

	reloads := 0
	m.Changes().Subscribe(func(c data.Change[data.Row]) { reloads++ })
	m.SetTrainBounds(40, 100)
	if reloads != 1 {
		t.Errorf("SetTrainBounds published %d reloads, want 1", reloads)
	}
	// claim/glimmer keeps s2 (40) and s3 (100); claim/omni keeps s1 (50) and
	// s2 (50); triage/garnish (7, 8, 9) is dropped whole, and with it the
	// domain; triage/mci keeps all three (100).
	if got := keys(page(t, m, "claim/glimmer")); !eqStrings(got, []string{"claim/glimmer/s2", "claim/glimmer/s3"}) {
		t.Errorf("claim/glimmer under 40..100 = %v", got)
	}
	if got := keys(page(t, m, "triage")); !eqStrings(got, []string{"triage/mci"}) {
		t.Errorf("triage domains under 40..100 = %v, want garnish dropped", got)
	}
	claim := page(t, m, "").Items[0]
	if claim.Record["train"] != 40+100+50+50 || claim.Record["strata"] != 4 {
		t.Errorf("claim rolls up %v, want the 4 remaining strata", claim.Record)
	}
	if got := keys(page(t, s, "claim/glimmer")); len(got) != 3 {
		t.Errorf("the source itself was narrowed: %v", got)
	}
	// A later Set reaches the mirror and keeps its bounds.
	s.Set(fixture())
	if got := keys(page(t, m, "claim/glimmer")); len(got) != 2 {
		t.Errorf("after a Set the mirror lists %v, want its bounds kept", got)
	}
	m.SetTrainBounds(1000, 0)
	if p := page(t, m, ""); len(p.Items) != 0 {
		t.Errorf("a floor above every stratum still lists %v", keys(p))
	}
	m.SetTrainBounds(0, 0)
	if got := keys(page(t, m, "claim/glimmer")); len(got) != 3 {
		t.Errorf("clearing the bounds lists %v", got)
	}
}
