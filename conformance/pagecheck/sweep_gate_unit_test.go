package pagecheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCompareToBacklogEqualPasses pins the happy path: found counts identical
// to the backlog, for files present on disk, yield neither problems nor
// notes.
func TestCompareToBacklogEqualPasses(t *testing.T) {
	found := map[string]map[string]int{
		"pages/a.glimmer.go": {"clipping": 1},
	}
	backlog := map[string]map[string]int{
		"pages/a.glimmer.go": {"clipping": 1},
	}
	existing := map[string]bool{"pages/a.glimmer.go": true}
	problems, notes := CompareToBacklog(found, backlog, existing)
	if len(problems) != 0 {
		t.Errorf("equal counts must pass, got problems=%v", problems)
	}
	if len(notes) != 0 {
		t.Errorf("equal counts must not note, got notes=%v", notes)
	}
}

// TestCompareToBacklogOverFails pins the shrink-only contract: a count above
// its entry fails, naming the file and the rule.
func TestCompareToBacklogOverFails(t *testing.T) {
	found := map[string]map[string]int{
		"pages/a.glimmer.go": {"clipping": 2},
	}
	backlog := map[string]map[string]int{
		"pages/a.glimmer.go": {"clipping": 1},
	}
	existing := map[string]bool{"pages/a.glimmer.go": true}
	problems, _ := CompareToBacklog(found, backlog, existing)
	if len(problems) != 1 {
		t.Fatalf("one risen count must fail once, got %v", problems)
	}
	if !strings.Contains(problems[0], "pages/a.glimmer.go") || !strings.Contains(problems[0], "clipping") {
		t.Errorf("problem must name file and rule, got %q", problems[0])
	}
}

// TestCompareToBacklogUnlistedFails pins that a finding with no backlog entry
// fails, whether the file itself is unlisted or only the rule is, and that a
// listed rule with no finding also fails (exact match).
func TestCompareToBacklogUnlistedFails(t *testing.T) {
	found := map[string]map[string]int{
		"pages/new.glimmer.go": {"clipping": 1},
		"pages/a.glimmer.go":   {"off-grid-spacing": 1},
	}
	backlog := map[string]map[string]int{
		"pages/a.glimmer.go": {"clipping": 1},
	}
	existing := map[string]bool{"pages/new.glimmer.go": true, "pages/a.glimmer.go": true}
	problems, _ := CompareToBacklog(found, backlog, existing)
	if len(problems) != 3 {
		t.Fatalf("unlisted file, unlisted rule and clean listed rule must each fail, got %v", problems)
	}
	joined := strings.Join(problems, "\n")
	if !strings.Contains(joined, "pages/new.glimmer.go") {
		t.Errorf("unlisted file must be named, got %v", problems)
	}
	if !strings.Contains(joined, "off-grid-spacing") {
		t.Errorf("unlisted rule must be named, got %v", problems)
	}
	if !strings.Contains(joined, "pages/a.glimmer.go [clipping]") || !strings.Contains(joined, "delete the entry") {
		t.Errorf("clean listed rule must fail telling to delete the entry, got %v", problems)
	}
}

// TestCompareToBacklogFallenFails pins that a fallen count is a problem
// telling the reader to lower the entry: the backlog is exact.
func TestCompareToBacklogFallenFails(t *testing.T) {
	found := map[string]map[string]int{
		"pages/a.glimmer.go": {"clipping": 1},
	}
	backlog := map[string]map[string]int{
		"pages/a.glimmer.go": {"clipping": 2},
	}
	existing := map[string]bool{"pages/a.glimmer.go": true}
	problems, notes := CompareToBacklog(found, backlog, existing)
	if len(notes) != 0 {
		t.Errorf("fallen count must not note, got notes=%v", notes)
	}
	if len(problems) != 1 {
		t.Fatalf("fallen count must fail once, got problems=%v", problems)
	}
	if !strings.Contains(problems[0], "pages/a.glimmer.go") || !strings.Contains(problems[0], "clipping") || !strings.Contains(problems[0], "lower the entry") {
		t.Errorf("problem must name file, rule and lower the entry, got %q", problems[0])
	}
}

// TestCompareToBacklogVanishedFails pins that a backlog entry for a file that
// no longer exists fails (delete the entry), and a file that still exists
// but has no findings also fails (delete the entry).
func TestCompareToBacklogVanishedFails(t *testing.T) {
	backlog := map[string]map[string]int{
		"pages/gone.glimmer.go":  {"clipping": 1},
		"pages/clean.glimmer.go": {"clipping": 1},
	}
	existing := map[string]bool{"pages/clean.glimmer.go": true}
	problems, notes := CompareToBacklog(nil, backlog, existing)
	joined := strings.Join(problems, "\n")
	if !strings.Contains(joined, "pages/gone.glimmer.go") {
		t.Errorf("vanished backlog file must fail, got problems=%v notes=%v", problems, notes)
	}
	if !strings.Contains(joined, "pages/clean.glimmer.go") {
		t.Errorf("existing file with no findings must fail, got problems=%v notes=%v", problems, notes)
	}
	if len(problems) != 2 {
		t.Errorf("both stale entries must fail, got problems=%v", problems)
	}
	if len(notes) != 0 {
		t.Errorf("no notes remain, got notes=%v", notes)
	}
}

// TestDesignedPageFilesNestedAndTestdata pins the walk: over a temp tree it
// finds a nested a/b/c.glimmer.go and skips directories named testdata.
func TestDesignedPageFilesNestedAndTestdata(t *testing.T) {
	root := t.TempDir()
	nested := filepath.Join(root, "a", "b", "c.glimmer.go")
	if err := os.MkdirAll(filepath.Dir(nested), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(nested, []byte("package a"), 0o644); err != nil {
		t.Fatal(err)
	}
	top := filepath.Join(root, "d.glimmer.go")
	if err := os.WriteFile(top, []byte("package d"), 0o644); err != nil {
		t.Fatal(err)
	}
	skipped := filepath.Join(root, "testdata", "e.glimmer.go")
	if err := os.MkdirAll(filepath.Dir(skipped), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(skipped, []byte("package e"), 0o644); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(root, "f.go")
	if err := os.WriteFile(other, []byte("package f"), 0o644); err != nil {
		t.Fatal(err)
	}

	files := designedPageFiles(t, root)
	set := map[string]bool{}
	for _, f := range files {
		set[f] = true
	}
	if !set[nested] {
		t.Errorf("nested a/b/c.glimmer.go must be found, got %v", files)
	}
	if !set[top] {
		t.Errorf("top-level d.glimmer.go must be found, got %v", files)
	}
	if set[skipped] {
		t.Errorf("testdata/e.glimmer.go must be skipped, got %v", files)
	}
	if set[other] {
		t.Errorf("non-glimmer f.go must be excluded, got %v", files)
	}
	if len(files) != 2 {
		t.Errorf("want exactly 2 files, got %v", files)
	}
}
