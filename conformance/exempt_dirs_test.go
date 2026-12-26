package conformance

import (
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// trackedRepoGoFiles returns the repo-relative slash paths of every Go file
// git tracks under root, or skips when git is unavailable (as the page-check
// changed-file tier does).
func trackedRepoGoFiles(t *testing.T, root string) []string {
	t.Helper()
	out, err := exec.Command("git", "-C", root, "ls-files", "--", "*.go").Output()
	if err != nil {
		t.Skipf("git is not available (%v) — skipping the tracked-directory check", err)
	}
	var rels []string
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			rels = append(rels, filepath.ToSlash(line))
		}
	}
	return rels
}

// underExemptDir reports whether rel is inside the exempt directory key, by
// repo-relative prefix or by directory base name for the generic skip names.
func underExemptDir(rel, key string) bool {
	if rel == key || strings.HasPrefix(rel, key+"/") {
		return true
	}
	if strings.ContainsAny(key, "/:.") && key != ".git" {
		return false
	}
	for _, seg := range strings.Split(rel, "/") {
		if seg == key {
			return true
		}
	}
	return false
}

// TestNoExemptTrackedDirectory keeps the scan-exemption table honest about
// git: a directory skipped on the ground that it is never committed cannot
// hold tracked Go files. If tracked Go files live in an exempt directory, the
// directory must have an explicit entry in exemptDirectoryReasons whose reason
// says what it is and why it is out of scope — a reason that calls it
// "untracked" fails here. This is the check that would have caught
// cards/refscreens/ being exempted as never-committed scratch while all 53 of its
// Go files were committed: they are now scanned like any other tracked Go code
// (the cards/refscreens exemption was removed), and the remaining exempt
// directories each carry an explicit non-untracked reason.
func TestNoExemptTrackedDirectory(t *testing.T) {
	t.Parallel()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Dir(cwd)
	tracked := trackedRepoGoFiles(t, root)

	// Every directory the suite skips somewhere in the code: walkFiles skips
	// testdata; pkgDocSkip skips cmd, docs, web, reports, research_notes,
	// .git and colon dirs; the scan-completeness walk skips
	// .git, testdata, docs, cmd, conformance, design-bundle, research_notes,
	// reports and web; the glyph gate skips docs, testdata, cmd, conformance,
	// design-bundle, research_notes, reports, web, .git and "C:"; the legacy
	// token check skips .git and node_modules.
	candidates := map[string]bool{
		".git":           true,
		"C:":             true,
		"cmd":            true,
		"conformance":    true,
		"design-bundle":  true,
		"docs":           true,
		"node_modules":   true,
		"reports":        true,
		"research_notes": true,
		"testdata":       true,
		"web":            true,
	}
	for key := range exemptDirectoryReasons {
		candidates[key] = true
	}

	// Reasons must never call a directory untracked: a tracked directory is
	// not untracked scratch, whatever the exemption.
	for _, key := range exemptDirectoryKeys() {
		reason, ok := exemptDirectoryReasons[key]
		if !ok || strings.TrimSpace(reason) == "" {
			t.Errorf("exempt directory %q has no reason", key)
			continue
		}
		if strings.Contains(strings.ToLower(reason), "untracked") {
			t.Errorf("exempt directory %q says %q — a directory with tracked Go files must not claim it is untracked", key, reason)
		}
	}

	keys := make([]string, 0, len(candidates))
	for key := range candidates {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		trackedUnder := 0
		for _, rel := range tracked {
			if underExemptDir(rel, key) {
				trackedUnder++
			}
		}
		if trackedUnder == 0 {
			continue // an empty directory may be exempt without a tracked reason
		}
		reason, ok := exemptDirectoryReasons[key]
		if !ok {
			t.Errorf("exempt directory %q holds %d tracked Go file(s) but has no explicit entry in exemptDirectoryReasons — add one saying what the directory is and why it is out of scope", key, trackedUnder)
			continue
		}
		if strings.Contains(strings.ToLower(reason), "untracked") {
			t.Errorf("exempt directory %q holds %d tracked Go file(s) but its reason calls it untracked: %q", key, trackedUnder, reason)
		}
	}
}
