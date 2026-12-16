package trainingdata

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Every table entry names files that exist in the checked-in corpus or is
// explicitly dynamic — a dataset that points nowhere is a dead combo
// option. The corpus fixtures live in testdata/ (tiny stand-ins for the
// multi-megabyte mci/train vintages, which are untracked build artifacts,
// not commits); the test stages them into a temp dir preserving the
// test-cases entry's parent-relative path, then points CorpusDir at it.
func TestDatasetsResolve(t *testing.T) {
	tmp := t.TempDir()
	corpus := filepath.Join(tmp, "corpus")
	if err := os.MkdirAll(corpus, 0o755); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir("testdata")
	if err != nil {
		t.Fatalf("read fixtures: %v", err)
	}
	for _, e := range entries {
		raw, err := os.ReadFile(filepath.Join("testdata", e.Name()))
		if err != nil {
			t.Fatalf("read fixture %s: %v", e.Name(), err)
		}
		// testgen-ledger.jsonl is addressed as ../testgen-ledger.jsonl
		// (the ledger lives beside train/, not in it).
		dst := filepath.Join(corpus, e.Name())
		if e.Name() == "testgen-ledger.jsonl" {
			dst = filepath.Join(tmp, e.Name())
		}
		if err := os.WriteFile(dst, raw, 0o644); err != nil {
			t.Fatalf("stage fixture %s: %v", e.Name(), err)
		}
	}
	dir := CorpusDir(corpus)
	if _, err := os.Stat(dir); err != nil {
		t.Skipf("corpus dir %s absent", dir)
	}
	for _, d := range Datasets() {
		if d.Name == "" {
			t.Errorf("dataset with empty name: %+v", d)
		}
		if d.Dynamic {
			continue
		}
		if d.TrainFile == "" && d.HoldoutFile == "" {
			t.Errorf("dataset %q names no files", d.Name)
		}
		for _, f := range []string{d.TrainFile, d.HoldoutFile} {
			if f == "" {
				continue
			}
			if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
				t.Errorf("dataset %q references missing file %s", d.Name, f)
			}
		}
	}
}

// TestCorpusDirOverrideWins: a non-empty override (the settings file's
// corpusDir) is returned as given, without searching for a sibling checkout.
func TestCorpusDirOverrideWins(t *testing.T) {
	if got := CorpusDir("/some/dir"); got != "/some/dir" {
		t.Errorf("CorpusDir(%q) = %q, want the override unchanged", "/some/dir", got)
	}
}

// ActiveDatasets hides deprecated vintages from the GUI while history
// keeps resolving: six use-named entries, none flagged.
func TestActiveDatasets(t *testing.T) {
	got := ActiveDatasets()
	if len(got) != 6 {
		t.Fatalf("active datasets = %d, want 6 use-named", len(got))
	}
	for _, d := range got {
		if d.Deprecated {
			t.Errorf("deprecated %q leaks into the GUI list", d.Name)
		}
		if d.Model == "" || d.Description == "" {
			t.Errorf("dataset %q needs Model + Description for the page labels", d.Name)
		}
	}
	names := map[string]bool{}
	for _, d := range Datasets() {
		names[d.Name] = true
	}
	for _, want := range []string{"widget-generator", "triage-classifier", "review", "claimlets", "test-cases", "seeds"} {
		if !names[want] {
			t.Errorf("use-named dataset %q missing from table", want)
		}
	}
}

// CountFile streams rows without materializing: stratum keys, agreement
// signal, and malformed-line tolerance, all from inline fixtures.
func TestCountFile(t *testing.T) {
	dir := t.TempDir()
	content := "{\"widget\":\"a\",\"lens\":\"x\",\"oracle_agree\":true}\n" +
		"{\"widget\":\"a\",\"lens\":\"x\",\"oracle_agree\":false}\n" +
		"{\"stratum\":\"intent-hi\",\"foo\":1}\n" +
		"not json\n" +
		"\n" +
		"{\"plain\":true}\n"
	path := filepath.Join(dir, "sample.jsonl")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	total, byStratum, err := CountFile(path)
	if err != nil {
		t.Fatalf("CountFile: %v", err)
	}
	if total != 4 {
		t.Errorf("total = %d, want 4 (malformed + blank skipped)", total)
	}
	got := map[string]StratumCount{}
	for _, s := range byStratum {
		got[s.Stratum] = s
	}
	if s := got["a × x"]; s.N != 2 || s.Disagree != 1 {
		t.Errorf("a × x = %+v, want N=2 Disagree=1", s)
	}
	if s := got["intent-hi"]; s.N != 1 || s.Disagree != -1 {
		t.Errorf("intent-hi = %+v, want N=1 Disagree=-1 (no signal)", s)
	}
	if s := got["all"]; s.N != 1 || s.Disagree != -1 {
		t.Errorf("all = %+v, want N=1 Disagree=-1", s)
	}
}

// CountFile keys rows by (family, domain, stratum): a combined file whose
// strata repeat across families keeps them apart, the same stratum in two
// domains counts twice, and the review widget x lens fallback carries no
// family.
func TestCountFile_FullKey(t *testing.T) {
	dir := t.TempDir()
	lines := []string{
		`{"family":"triage","domain":"mci","stratum":"widget"}`,
		`{"family":"claim-compare","domain":"glimmer","stratum":"verbatim"}`,
		`{"family":"claim-compare","domain":"omni","stratum":"verbatim"}`,
		`{"family":"claim-compare","domain":"omni","stratum":"verbatim"}`,
		`{"family":"triage","stratum":"widget"}`,
		`{"family":"review","widget":"a","lens":"x"}`,
	}
	content := strings.Join(lines, "\n") + "\n"
	path := filepath.Join(dir, "combined.jsonl")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	total, got, err := CountFile(path)
	if err != nil || total != 6 {
		t.Fatalf("CountFile = %d, %v", total, err)
	}
	type key struct{ f, d, s string }
	want := []struct {
		k key
		n int
	}{
		{key{"", "", "a × x"}, 1}, // the fallback keeps Family empty
		{key{"claim-compare", "glimmer", "verbatim"}, 1},
		{key{"claim-compare", "omni", "verbatim"}, 2},
		{key{"triage", "", "widget"}, 1}, // a row without a domain is its own cell
		{key{"triage", "mci", "widget"}, 1},
	}
	if len(got) != len(want) {
		t.Fatalf("cells = %+v, want %d", got, len(want))
	}
	for i, w := range want {
		if g := (key{got[i].Family, got[i].Domain, got[i].Stratum}); g != w.k || got[i].N != w.n {
			t.Errorf("cell %d = %+v n=%d, want %+v n=%d", i, g, got[i].N, w.k, w.n)
		}
	}
}

// DistinctValues collects the sorted distinct string values of one key:
// present strings only — missing, empty, non-string, malformed, and
// blank lines contribute nothing, and a missing file errors.
func TestDistinctValues(t *testing.T) {
	dir := t.TempDir()
	content := "{\"domain\":\"mci\",\"stratum\":\"a\"}\n" +
		"{\"domain\":\"docs\",\"stratum\":\"b\"}\n" +
		"{\"domain\":\"mci\"}\n" +
		"{\"domain\":\"\"}\n" +
		"{\"domain\":7}\n" +
		"not json\n" +
		"\n" +
		"{\"plain\":true}\n"
	path := filepath.Join(dir, "sample.jsonl")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := DistinctValues(path, "domain")
	if err != nil {
		t.Fatalf("DistinctValues: %v", err)
	}
	if len(got) != 2 || got[0] != "docs" || got[1] != "mci" {
		t.Errorf("domains = %q, want [docs mci]", got)
	}
	if _, err := DistinctValues(filepath.Join(dir, "absent.jsonl"), "domain"); err == nil {
		t.Error("missing file reads no error")
	}
}

// EvalFile reads summary blocks tolerantly: missing files error (caller
// skips), summary-less files yield no rows, never a crash.
func TestEvalFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "eval_x.json")
	body := `{"summary":{"base":{"n":25,"compile":0,"mean_score":0.0},"tuned":{"n":25,"compile":22,"mean_score":0.88}}}`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	rows, err := EvalFile(path)
	if err != nil {
		t.Fatalf("EvalFile: %v", err)
	}
	if len(rows) != 2 || rows[0].Model != "base" || rows[1].Model != "tuned" {
		t.Fatalf("rows = %+v, want base+tuned", rows)
	}
	if rows[1].Compile != 22 || rows[1].MeanScore != 0.88 {
		t.Errorf("tuned = %+v, want Compile=22 MeanScore=0.88", rows[1])
	}
	if _, err := EvalFile(filepath.Join(dir, "missing.json")); err == nil {
		t.Errorf("missing file should error")
	}
	nosum := filepath.Join(dir, "nosum.json")
	if err := os.WriteFile(nosum, []byte(`{"detail":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if rows, err := EvalFile(nosum); err != nil || len(rows) != 0 {
		t.Errorf("summary-less file = %v,%v, want no rows no error", rows, err)
	}
}

// Subsets offers only available subsets (no dead controls), always ending
// in misfits (tickets may still read empty).
func TestSubsets(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "train.jsonl"), []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	d := Dataset{Name: "x", TrainFile: "train.jsonl", HoldoutFile: "holdout.jsonl"}
	got := Subsets(dir, d)
	if len(got) != 2 || got[0] != SubsetTraining || got[1] != SubsetMisfits {
		t.Errorf("Subsets = %v, want [training misfits] (holdout absent)", got)
	}
}

// StrataFile counts both sides independently: a missing holdout degrades
// that column, never the train side.
func TestStrataFile(t *testing.T) {
	dir := t.TempDir()
	rows := "{}\n" + "{\"stratum\":\"a\"}\n" + "{\"stratum\":\"a\",\"oracle_agree\":false}\n"
	if err := os.WriteFile(filepath.Join(dir, "train.jsonl"), []byte(rows), 0o644); err != nil {
		t.Fatal(err)
	}
	train, hold, trainOK, holdOK := StrataFile(dir, "train.jsonl", "holdout.jsonl")
	if !trainOK || holdOK {
		t.Fatalf("ok = %v/%v, want true/false", trainOK, holdOK)
	}
	if len(train) != 2 || len(hold) != 0 {
		t.Fatalf("counts = %+v / %+v", train, hold)
	}
	if train[0].Stratum != "a" || train[0].N != 2 || train[0].Disagree != 1 {
		t.Errorf("stratum a = %+v", train[0])
	}
	if train, _, trainOK, _ := StrataFile("", "", ""); trainOK || len(train) != 0 {
		t.Errorf("empty dir reads ok: %+v %v", train, trainOK)
	}
}
