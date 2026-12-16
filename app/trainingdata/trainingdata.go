// Package trainingdata is the training page's corpus index: which datasets
// exist, which files back their training/holdout subsets, and how to count
// them. Adding a corpus is one table row in Datasets — never new code.
//
// EXCEPTION, READ BEFORE COPYING: this page is hand-wired (FuncSource-style
// loads in pages/training.go driven by combo subscriptions), NOT a
// configure_data dialog dataset. That is deliberate and NOT the pattern to
// follow. The normal case — a server-backed table with widget-driven
// filters — belongs in the Configure-data wizard as a Dataset with
// RefKindWidget refs (see models.Dataset and datasetio/wire_test.go: the
// wizard subscribes combos and refreshes the binding for you). This page
// cannot use that path for three reasons that must ALL hold before you
// copy this structure: (1) two sources are local JSONL files, which no
// GraphQL Dataset can query; (2) the misfits subset is a live ticket-store
// query (label tickets filed fresh every run), not a file; (3) tree columns
// differ per family (messages vs findings vs tickets), so no single
// ColumnBinding fits. If your source is one server table with fixed
// columns, use the dialog. If it looks like this page, copy the shape
// (finder table + subset availability + per-family builders) and keep this
// notice on the copy.
package trainingdata

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Subsets named by the training page's subset combo. Training and holdout
// read corpus files; misfits read open label tickets (no file — they change
// with every run).
const (
	SubsetTraining = "training"
	SubsetHoldout  = "holdout"
	SubsetMisfits  = "misfits"
)

// Metrics named by the training page's metrics combo.
const (
	MetricsCounts   = "Counts"
	MetricsAccuracy = "Accuracy"
)

// Dataset is one training corpus: its display name, its subset files
// (basenames under the corpus dir; "" when the subset has no file), and
// the key joining its rows to per-run misfit tickets (labelfeed
// TrainingSet; "" matches every open misfit — used only while the
// server-side value is being confirmed).
type Dataset struct {
	Name string
	// Deprecated marks superseded vintages: they resolve (files still on
	// disk, history intact) but ActiveDatasets hides them from the GUI.
	// Rename means flagging here, never renaming files.
	Deprecated  bool
	TrainFile   string
	HoldoutFile string
	// Dynamic marks a dataset with no files (claimlet sets list live).
	Dynamic bool
	// MisfitKey filters open label tickets to this dataset's rows.
	MisfitKey string
	// Family names the use family for the dataset table (claim-compare,
	// widget-gen, triage, …). Rows may carry finer per-row families —
	// minicpm5 mixes claim-compare/claim-select/triage — and
	// messages-only rows carry none, so this is the use-level name,
	// never a claim about every row.
	Family string
	// Accuracy names the accuracy source: "evals" reads eval summaries,
	// "misfit-rate" computes disagree shares from the train file, ""
	// means the family has no accuracy source (honest empty, not zero).
	Accuracy string
	// EvalFiles lists eval summary basenames for Accuracy == "evals".
	EvalFiles []string
	// Model names the best graded model trained for this use: dir, base,
	// training type, and winning numbers — or the honest absence of one.
	Model string
	// Description is a few lines on what the dataset is for, shown on the
	// training page under the dataset picker.
	Description string
}

// Datasets is the corpus table: every training dataset garnish knows,
// current and deprecated. Use-named entries (widget-generator,
// triage-classifier, …) point at the best vintage for that use; superseded
// vintages stay as Deprecated rows so history resolves. New corpora arrive
// as rows here (plus files on disk), never as code paths.
//
// Files deliberately NOT entries: eval prompts (cell_eval, search-eval —
// grading inputs, surfaced through eval summaries instead), build-time
// lakes/gen/data dirs (intermediates, not corpora), verdict/dead files
// (review-decisions, review-dead — adjudication outputs consumed by
// misfit-build, not rows), burn/thin/wishlist seeds (generation inputs
// covered by the seeds entry's description), samples.jsonl (exemplar pool,
// folded into generation).
func Datasets() []Dataset {
	return []Dataset{
		{
			Name: "widget-generator", TrainFile: "train_v4.jsonl", HoldoutFile: "holdout.jsonl",
			MisfitKey: "train", Accuracy: "evals", Family: "widget-gen",
			EvalFiles:   []string{"eval_sft_v4.json", "eval_sft_v3.json", "eval_sft_v2.json", "eval_sft.json", "eval_rft.json"},
			Model:       "sft_v4 · Qwen3.5-2B · sft · 25/25 compile, 1.0 (25-row holdout)",
			Description: "Widget code generation SFT. Latest vintage is train_v4; best graded model sft_v4 trained on the v3 vintage at 1.0 — v4 rows are ungraded until the next eval.",
		},
		{
			Name: "triage-classifier", TrainFile: "minicpm5-train-v2.jsonl", HoldoutFile: "minicpm5-holdout.jsonl",
			MisfitKey: "minicpm5-train", Accuracy: "evals", Family: "triage",
			EvalFiles:   []string{"eval-minicpm5-combined-q4.json"},
			Model:       "sft-minicpm5-combined · openbmb/MiniCPM5-2B · sft · exact 0.786 / intent 0.863",
			Description: "Intent-routing triage classifier. Rows are newest in v2; best graded model trained on v1. sft-lfm2-r2 (LiquidAI/LFM2-1.2B, v2 input) is newer but ungraded.",
		},
		{
			Name: "review", TrainFile: "review-train.jsonl", HoldoutFile: "review-oracle.jsonl",
			MisfitKey: "review-train", Accuracy: "misfit-rate", Family: "review",
			Model:       "none — the queue is adjudicated, not trained; judgments join back through decisions",
			Description: "Human adjudication queue (op × lens strata). No trained artifact by design; misfits are its highest-value rows.",
		},
		{
			Name: "claimlets", Dynamic: true, Accuracy: "", Family: "claim-compare",
			Model:       "encoder arms (frozen/full/u1–u3, 9/10) — reverted, did not beat status quo (7 improved / 1011 regressed); no fine-tune cut",
			Description: "Text-entailment claim pairs (entailment/neutral/contradiction). Training rows live in lakes/claim-compare.* and claim-select.* plus staged C:/tmp/*.class.jsonl (see claimlet/train/runs/ablation/run.json); sets list live on the claimlet server. The one ablation run reverted — status quo kept.",
		},
		{
			Name: "test-cases", TrainFile: "../testgen-ledger.jsonl", HoldoutFile: "",
			Accuracy: "", Family: "test-cases",
			Model:       "none — test rows are never trained on (data-format §1); they grade and seed",
			Description: "Mutation-gated test-generation ledger (105 attempts, 18 kept). MORE WORK NEEDED: widget × test-type corpora don't exist as files yet — this ledger is their seed; cell_eval/search-eval are eval prompts, and claim-select.test-A/B lakes are the closest thing to held-out test splits.",
		},
		{
			Name: "seeds", TrainFile: "harness_seeds.jsonl", HoldoutFile: "",
			Accuracy: "", Family: "seeds",
			Model:       "none — generation inputs, not training rows",
			Description: "Seed tasks anchoring catalog breadth for generation expansion. Open question whether seeds deserve dataset status or fold into generation config.",
		},
		{Name: "widget-gen train.jsonl (deprecated)", Deprecated: true, TrainFile: "train.jsonl"},
		{Name: "widget-gen train_v2.jsonl (deprecated)", Deprecated: true, TrainFile: "train_v2.jsonl"},
		{Name: "minicpm5 train v1 (deprecated)", Deprecated: true, TrainFile: "minicpm5-train.jsonl"},
		{Name: "minicpm5 pilot (deprecated)", Deprecated: true, TrainFile: "minicpm5-pilot-train.jsonl", HoldoutFile: "minicpm5-pilot-holdout.jsonl"},
		{Name: "review queue raw (deprecated)", Deprecated: true, TrainFile: "review.jsonl"},
		{Name: "review labeled raw (deprecated)", Deprecated: true, TrainFile: "review-labeled.jsonl"},
		{Name: "review synth (deprecated)", Deprecated: true, TrainFile: "review-synth.jsonl"},
		{Name: "lfm2 regression probe (deprecated)", Deprecated: true, TrainFile: "review-lfm2-r2.jsonl"},
	}
}

// ActiveDatasets returns the non-deprecated entries in table order — the
// only list the GUI offers. History resolves; the picker doesn't show it.
func ActiveDatasets() []Dataset {
	var out []Dataset
	for _, d := range Datasets() {
		if !d.Deprecated {
			out = append(out, d)
		}
	}
	return out
}

// CorpusDir resolves the corpus checkout: a non-empty override wins (the
// operator's appsettings.Settings.CorpusDir, for nonstandard layouts; the
// caller passes it in), else the sibling mci checkout — searched upward from
// the working directory (the designer runs from the garnish module root;
// tests run deeper), first existing match wins. Empty when no candidate
// exists; callers degrade to dynamic-only datasets and say so.
func CorpusDir(override string) string {
	if override != "" {
		return override
	}
	cwd, err := os.Getwd()
	if err != nil {
		return ""
	}
	dir := cwd
	for range 5 {
		if candidate := filepath.Join(dir, "..", "mci", "train"); dirExists(candidate) {
			return candidate
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
	return ""
}

func dirExists(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && fi.IsDir()
}

// Subsets reports which subsets a dataset can actually show — files present
// on disk for training/holdout, plus misfits always (tickets may still be
// empty, which reads as an empty tree, never an error). No dead controls:
// the page offers exactly this list.
func Subsets(dir string, d Dataset) []string {
	var out []string
	if d.Dynamic {
		out = append(out, SubsetTraining)
	} else {
		if d.TrainFile != "" && fileExists(filepath.Join(dir, d.TrainFile)) {
			out = append(out, SubsetTraining)
		}
		if d.HoldoutFile != "" && fileExists(filepath.Join(dir, d.HoldoutFile)) {
			out = append(out, SubsetHoldout)
		}
	}
	return append(out, SubsetMisfits)
}

func fileExists(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && !fi.IsDir()
}

// StrataFile counts a dataset's train and holdout corpus files into
// per-(family, domain, stratum) tallies: the seam between local files and every consumer
// (console tables, generating fill, micro/macro). Files stream through
// the decoder, never fully materialized; each side reports ok separately
// so a missing holdout degrades that column, never the table. Keep the
// signature replaceable by a served endpoint — training.coverage is a
// pure binning function and cannot read a corpus.
func StrataFile(dir, trainFile, holdoutFile string) (train, hold []StratumCount, trainOK, holdOK bool) {
	if _, counts, err := countOne(dir, trainFile); err == nil {
		train, trainOK = counts, true
	}
	if _, counts, err := countOne(dir, holdoutFile); err == nil {
		hold, holdOK = counts, true
	}
	return train, hold, trainOK, holdOK
}

func countOne(dir, file string) (int, []StratumCount, error) {
	if file == "" || dir == "" {
		return 0, nil, fmt.Errorf("no file")
	}
	return CountFile(filepath.Join(dir, file))
}

// StratumCount is one row of the counts table: a (family, domain, stratum)
// key and its rows. Family and Domain are the row envelope's own values and
// are empty when a row lacks them (rows filed before the envelope carried a
// domain, and review findings, whose stratum is the widget x lens fallback
// and whose Family is always empty).
type StratumCount struct {
	Family  string
	Domain  string
	Stratum string
	N       int
	// Disagree counts rows whose stored label and model prediction differ
	// (review-family oracle_agree == false); -1 when the file carries no
	// agreement signal.
	Disagree int
	// hasSignal tracks whether any row carried oracle_agree (unexported:
	// callers read the normalized Disagree, never this).
	hasSignal bool
}

// countKey is the full key a corpus row is counted under.
type countKey struct{ family, domain, stratum string }

// CountFile streams a JSONL corpus file (never fully materialized — the
// 9MB train files page through the decoder) into per-(family, domain,
// stratum) counts, sorted by family, then domain, then stratum. The family
// and domain are the row's "family" and "domain" fields; the stratum key is
// the row's "stratum" field, else widget×lens (review findings, which carry
// no family), else "all". Disagreement reads "oracle_agree" (review) or
// stays -1.
func CountFile(path string) (total int, byStratum []StratumCount, err error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, nil, err
	}
	defer f.Close()
	counts := map[countKey]*StratumCount{}
	order := []countKey{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1024*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var row map[string]any
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			continue // a malformed line never fails the table
		}
		key := rowKey(row)
		sc, ok := counts[key]
		if !ok {
			sc = &StratumCount{Family: key.family, Domain: key.domain, Stratum: key.stratum, Disagree: 0}
			// Disagree starts at 0 disagreements seen; files without the
			// signal are normalized to -1 below.
			counts[key] = sc
			order = append(order, key)
		}
		sc.N++
		total++
		if v, present := row["oracle_agree"]; present {
			if agree, ok := v.(bool); ok && !agree {
				sc.Disagree++
			}
			sc.hasSignal = true
		}
	}
	if err := sc.Err(); err != nil {
		return 0, nil, err
	}
	out := make([]StratumCount, 0, len(order))
	sort.Slice(order, func(i, j int) bool {
		if order[i].family != order[j].family {
			return order[i].family < order[j].family
		}
		if order[i].domain != order[j].domain {
			return order[i].domain < order[j].domain
		}
		return order[i].stratum < order[j].stratum
	})
	for _, k := range order {
		sc := counts[k]
		if !sc.hasSignal {
			sc.Disagree = -1
		}
		out = append(out, *sc)
	}
	return total, out, nil
}

// rowKey reads a row's full key: its family and domain strings, and its
// stratum — the "stratum" field, else widget×lens for review findings (which
// carry no family), else the undifferentiated bucket.
func rowKey(row map[string]any) countKey {
	family, _ := row["family"].(string)
	domain, _ := row["domain"].(string)
	if s, ok := row["stratum"].(string); ok && s != "" {
		return countKey{family, domain, s}
	}
	w, _ := row["widget"].(string)
	l, _ := row["lens"].(string)
	if w != "" || l != "" {
		return countKey{"", domain, w + " × " + l}
	}
	return countKey{family, domain, "all"}
}

// DistinctValues streams one JSONL corpus file (never fully
// materialized, like CountFile) into the sorted distinct non-empty
// string values of a top-level row key. Missing, empty, and non-string
// values contribute nothing — a file without the key reads as no
// values, never an error.
func DistinctValues(path, key string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	seen := map[string]bool{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1024*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var row map[string]any
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			continue // a malformed line never fails the table
		}
		if v, ok := row[key].(string); ok && strings.TrimSpace(v) != "" {
			seen[v] = true
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(seen))
	for v := range seen {
		out = append(out, v)
	}
	sort.Strings(out)
	return out, nil
}

// EvalSummary is one model row of the accuracy table, parsed tolerantly
// from an eval_*.json summary block (files without one are skipped, never
// fatal — eval formats evolve per campaign).
type EvalSummary struct {
	File      string
	Model     string
	N         int
	Compile   int
	MeanScore float64
	Found     bool
}

// EvalFile parses one eval summary file's base/tuned (or single-model)
// summaries into accuracy rows.
func EvalFile(path string) ([]EvalSummary, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var doc struct {
		Summary map[string]struct {
			N         int     `json:"n"`
			Compile   int     `json:"compile"`
			MeanScore float64 `json:"mean_score"`
		} `json:"summary"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("eval summary %s: %w", filepath.Base(path), err)
	}
	names := make([]string, 0, len(doc.Summary))
	for name := range doc.Summary {
		names = append(names, name)
	}
	sort.Strings(names)
	var out []EvalSummary
	for _, name := range names {
		s := doc.Summary[name]
		out = append(out, EvalSummary{File: filepath.Base(path), Model: name, N: s.N, Compile: s.Compile, MeanScore: s.MeanScore, Found: true})
	}
	return out, nil
}
