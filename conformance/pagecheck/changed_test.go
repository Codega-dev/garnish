package pagecheck

import (
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// changedGlimmerFiles returns the absolute paths of the designed pages git
// reports as modified or untracked: `git status --porcelain=v1 -uall` plus
// `git diff --name-only HEAD`, keeping paths ending in .glimmer.go under
// cards/, chatpanel/, docpage/, pages/, widgets/ or wikipage/ that still exist on disk, sorted. It skips the
// test when git is not available. The -short tiers of the page-check sweeps
// run only these files, so a new page is checked by the loop gate
// (`go test -short ./...`).
func changedGlimmerFiles(t *testing.T) []string {
	t.Helper()
	root := garnishRoot(t)
	statusOut, statusErr := exec.Command("git", "-C", root, "status", "--porcelain=v1", "-uall").Output()
	diffOut, diffErr := exec.Command("git", "-C", root, "diff", "--name-only", "HEAD").Output()
	if statusErr != nil || diffErr != nil {
		t.Skipf("git is not available (status: %v, diff: %v) — skipping changed-files tier", statusErr, diffErr)
	}
	seen := map[string]bool{}
	var rels []string
	add := func(rel string) {
		rel = strings.TrimSpace(strings.Trim(rel, `"`))
		if rel == "" || seen[rel] {
			return
		}
		seen[rel] = true
		slash := filepath.ToSlash(rel)
		if !strings.HasSuffix(slash, ".glimmer.go") {
			return
		}
		if !(strings.HasPrefix(slash, "cards/") || strings.HasPrefix(slash, "chatpanel/") || strings.HasPrefix(slash, "docpage/") || strings.HasPrefix(slash, "pages/") || strings.HasPrefix(slash, "widgets/") || strings.HasPrefix(slash, "wikipage/")) {
			return
		}
		if fi, err := os.Stat(filepath.Join(root, filepath.FromSlash(slash))); err != nil || fi.IsDir() {
			return
		}
		rels = append(rels, slash)
	}
	for _, line := range strings.Split(string(statusOut), "\n") {
		if len(line) < 4 {
			continue
		}
		// Format "XY <path>", or "XY <orig> -> <new>" for renames: the new
		// name is what exists on disk.
		path := strings.TrimSpace(line[3:])
		if i := strings.LastIndex(path, " -> "); i >= 0 {
			path = path[i+len(" -> "):]
		}
		add(path)
	}
	for _, line := range strings.Split(string(diffOut), "\n") {
		add(line)
	}
	sort.Strings(rels)
	out := make([]string, 0, len(rels))
	for _, r := range rels {
		out = append(out, filepath.Join(root, filepath.FromSlash(r)))
	}
	return out
}
