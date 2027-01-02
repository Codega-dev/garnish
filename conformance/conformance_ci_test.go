package conformance_test

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"testing"

	goruntime "runtime"

	"example.com/garnish/conformance"
	"example.com/garnish/conformance/runtime"

	// Populate the glimmer catalog registry so the catalog-drift and
	// min-size-floor rules see every widget. This blank import pulls every
	// glimmer widget package into the build via its init() registrations.
	_ "example.com/garnish/app/catalog"
)

// TestConformance runs the full validator suite over the real glimmer + garnish
// widget trees: the base package's static rules plus the runtime subpackage's
// widget-driving rules (purity, field-fuzz, catalog-drift, min-size). Blocking
// findings fail; advisory findings are logged. glimmer source is resolved via
// GLIMMER_SRC (default: sibling ../glimmer).
func TestConformance(t *testing.T) {
	t.Parallel()
	// Reads the real trees and writes nothing; no theme, env or cwd.
	garnishRoot, findings := realTreeCollection(t)

	byRule := map[string][2]int{} // rule -> [blocking, advisory]
	for _, f := range findings {
		c := byRule[f.Rule]
		if f.Severity == conformance.Blocking {
			c[0]++
		} else {
			c[1]++
		}
		byRule[f.Rule] = c
		rel, e := filepath.Rel(filepath.Dir(garnishRoot), f.File)
		if e != nil {
			rel = f.File
		}
		// Only a blocking finding goes to the test log, with the test file's
		// position in front: a gate that compares a run with its base reads
		// such a line as a failure. Advisory findings and the totals are a
		// report (TestAdvisoryFindingsNeverRise holds the advisory ones), so
		// they print plain; a total changes with any finding, also a fixed one.
		line := fmt.Sprintf("[%s] %s — %s:%d: %s", f.Severity, f.Rule, rel, f.Line, f.Message)
		if f.Severity == conformance.Blocking {
			t.Log(line)
		} else if testing.Verbose() {
			fmt.Println(line)
		}
	}

	rules := make([]string, 0, len(byRule))
	for r := range byRule {
		rules = append(rules, r)
	}
	sort.Strings(rules)
	fmt.Println("──── summary ────")
	for _, r := range rules {
		fmt.Printf("  %-22s blocking=%d advisory=%d\n", r, byRule[r][0], byRule[r][1])
	}

	if b := conformance.BlockingFindings(findings); len(b) > 0 {
		fmt.Printf("%d blocking conformance findings (%d advisory total)\n", len(b), len(findings)-len(b))
		t.Error("blocking conformance findings: see the [blocking] lines above")
	}
}

// realTree holds the shared real-tree collection: the garnish root and the
// findings of one collection run, shared by every test that needs them so
// the suite pays for the collection once per process, not once per test.
var realTree struct {
	once        sync.Once
	garnishRoot string
	findings    []conformance.Finding
	runs        int // how many times the collection actually ran
}

// realTreeCollection resolves garnishRoot and glimmerSrc exactly as
// TestConformance does — the parent of the cwd, GLIMMER_SRC defaulting to
// the sibling ../glimmer — then runs runAllConcurrently(conformance.
// DefaultConfig(glimmerSrc, garnishRoot)) at most once per process
// (sync.Once). Every call returns the garnish root and that same findings
// slice; callers treat the slice as read-only. t.Fatal is raised on the
// first call only, if the cwd cannot be read.
func realTreeCollection(t *testing.T) (garnishRoot string, findings []conformance.Finding) {
	realTree.once.Do(func() {
		cwd, err := os.Getwd()
		if err != nil {
			t.Fatal(err)
		}
		realTree.garnishRoot = filepath.Dir(cwd) // .../garnish/conformance -> .../garnish
		glimmerSrc := os.Getenv("GLIMMER_SRC")
		if glimmerSrc == "" {
			glimmerSrc = filepath.Join(realTree.garnishRoot, "..", "glimmer")
		}
		realTree.findings = runAllConcurrently(conformance.DefaultConfig(glimmerSrc, realTree.garnishRoot))
		realTree.runs++
	})
	return realTree.garnishRoot, realTree.findings
}

// TestRealTreeCollectionRunsOnce pins the sharing: however many tests ask
// for the real-tree collection, it runs at most once per process, and
// every caller gets the same findings slice.
func TestRealTreeCollectionRunsOnce(t *testing.T) {
	t.Parallel()
	_, findings1 := realTreeCollection(t)
	_, findings2 := realTreeCollection(t)
	if realTree.runs != 1 {
		t.Errorf("collection ran %d times, want 1", realTree.runs)
	}
	if len(findings1) != len(findings2) {
		t.Errorf("collection returned slices of different lengths: %d and %d", len(findings1), len(findings2))
	}
}

// themeInUse is held by the runtime rules and by each parallel test that reads the
// active theme. The runtime rules draw every widget, and one that paints under a
// theme of its own (theme.With, as a slide does) sets the active theme meanwhile.
var themeInUse sync.Mutex

// runAllConcurrently returns what conformance.RunAll(cfg) followed by
// runtime.RunAll(cfg) returns, with each static rule run by RunAll itself (cfg
// narrowed to that one rule) on its own goroutine. The rules are independent
// scans of the same trees, so they cost about the slowest one rather than their
// sum. The runtime rules come after them, because a static rule may read the
// theme too (see themeInUse). The static findings are re-merged in RunAll's
// order: file, then line, then rule.
func runAllConcurrently(cfg conformance.Config) []conformance.Finding {
	var names []string
	seen := map[string]bool{}
	for _, r := range conformance.Rules() {
		if !seen[r.Name] {
			seen[r.Name] = true
			names = append(names, r.Name)
		}
	}
	parts := make([][]conformance.Finding, len(names))
	var static []conformance.Finding
	var wg sync.WaitGroup
	// Bound the rule goroutines to the number of CPUs: spawning one
	// goroutine per rule (36) plus the runtime rules oversubscribes the
	// parse cache's lock and the file reads, and the collection measured
	// slower with every rule free-running than with a bounded pool.
	pool := make(chan struct{}, goruntime.NumCPU())
	for i, name := range names {
		one := cfg
		one.Enabled = map[string]bool{}
		for _, other := range names {
			one.Enabled[other] = false
		}
		delete(one.Enabled, name)
		if on, ok := cfg.Enabled[name]; ok {
			one.Enabled[name] = on
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			pool <- struct{}{}
			defer func() { <-pool }()
			parts[i] = conformance.RunAll(one)
		}()
	}
	wg.Wait()
	themeInUse.Lock()
	defer themeInUse.Unlock()
	rt := runtime.RunAll(cfg)
	for _, p := range parts {
		static = append(static, p...)
	}
	sort.SliceStable(static, func(i, j int) bool {
		if static[i].File != static[j].File {
			return static[i].File < static[j].File
		}
		if static[i].Line != static[j].Line {
			return static[i].Line < static[j].Line
		}
		return static[i].Rule < static[j].Rule
	})
	return append(static, rt...)
}
