package conformance

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// liveBacklogProblems compares every per-file backlog map in this package with
// the live count over the real tree, demanding an exact match: a finding in an
// unlisted file, a count above its entry, a count below its entry (lower the
// entry) and a listed file with no finding all fail. It is the per-file half
// of TestCeilingsEqualCounts.
func liveBacklogProblems(t *testing.T) []string {
	t.Helper()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	garnishRoot := filepath.Dir(cwd)
	glimmerSrc := filepath.Join(garnishRoot, "..", "glimmer")
	cfg := DefaultConfig(glimmerSrc, garnishRoot)

	var problems []string
	compare := func(name string, actual, listed map[string]int) {
		seen := map[string]bool{}
		for key, n := range actual {
			seen[key] = true
			want, ok := listed[key]
			switch {
			case !ok:
				problems = append(problems, fmt.Sprintf("%s: %s has %d finding(s) but no backlog entry — add an exact count or fix the finding", name, key, n))
			case n > want:
				problems = append(problems, fmt.Sprintf("%s: %s count rose %d -> %d — never raise a backlog entry", name, key, want, n))
			case n < want:
				problems = append(problems, fmt.Sprintf("%s: %s count fell %d -> %d — lower the entry to %d", name, key, want, n, n))
			}
		}
		for key, want := range listed {
			if !seen[key] {
				problems = append(problems, fmt.Sprintf("%s: %s is listed (%d) but has no findings — lower or remove the entry", name, key, want))
			}
		}
	}

	// Keys are repo-relative to whichever root holds the file: garnish paths
	// are relative to garnishRoot; glimmer paths are relative to that tree.
	garnishKey := func(file string) string {
		r, err := filepath.Rel(garnishRoot, file)
		if err != nil {
			return file
		}
		return filepath.ToSlash(r)
	}
	treeKey := func(file string) string {
		if r, err := filepath.Rel(garnishRoot, file); err == nil && r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator)) {
			return filepath.ToSlash(r)
		}
		if r, err := filepath.Rel(glimmerSrc, file); err == nil {
			return filepath.ToSlash(r)
		}
		return file
	}

	handWiring := map[string]int{}
	for _, f := range CheckHandWiring(cfg) {
		if f.Rule == ruleHandWiring {
			handWiring[garnishKey(f.File)]++
		}
	}
	compare("handWiringBacklog", handWiring, handWiringBacklog)

	wireConfig := map[string]int{}
	for _, f := range CheckWireConfig(cfg) {
		if f.Rule == ruleWireConfig {
			wireConfig[garnishKey(f.File)]++
		}
	}
	compare("wireConfigBacklog", wireConfig, wireConfigBacklog)

	rawType := map[string]int{}
	for _, f := range CheckRawType(cfg) {
		if f.Rule == ruleRawType {
			rawType[treeKey(f.File)]++
		}
	}
	compare("rawTypeBacklog", rawType, rawTypeBacklog)

	namedSpacing := map[string]int{}
	for _, f := range CheckNamedSpacing(cfg) {
		if f.Rule == ruleNamedSpacing {
			namedSpacing[treeKey(f.File)]++
		}
	}
	compare("namedSpacingBacklog", namedSpacing, namedSpacingBacklog)

	handComposeFindings := map[string]int{}
	for _, f := range CheckHandCompose(cfg) {
		if f.Rule == ruleHandCompose && strings.Contains(f.Message, "hand-built composition: .") {
			handComposeFindings[garnishKey(f.File)]++
		}
	}
	compare("handComposeFindingsBacklog", handComposeFindings, handComposeFindingsBacklog)

	// Dynamic-marker backlog: same scan the backlog test runs, now including
	// cmd/ since the scan roots cover it.
	markers := map[string]int{}
	for _, top := range []string{"cards", "widgets", "pages", "docpage", "wikipage", "chatpanel", "servedhost", "cmd"} {
		root := filepath.Join(garnishRoot, top)
		_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			name := d.Name()
			if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") || strings.HasSuffix(name, ".glimmer.go") {
				return nil
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return nil
			}
			n := 0
			for _, line := range strings.Split(string(raw), "\n") {
				if strings.Contains(line, "hand-compose:") && strings.Contains(line, "dynamic") && handComposeMarkerDate.MatchString(line) {
					n++
				}
			}
			if n > 0 {
				markers[garnishKey(path)] = n
			}
			return nil
		})
	}
	compare("handComposeBacklog", markers, handComposeBacklog)

	// Suppression budgets are exact ceilings too.
	ignores := map[string]int{}
	for rule, n := range countIgnoreDirectives(cfg, "garnish") {
		ignores[rule] = n
	}
	compare("ignoreBudget", ignores, ignoreBudget)

	sort.Strings(problems)
	return problems
}
