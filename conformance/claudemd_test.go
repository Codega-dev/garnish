package conformance

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var claudeMdListItem = regexp.MustCompile(`^\s*([-*+]|\d+\.)\s`)

// TestClaudeMdIsAPointer keeps CLAUDE.md only a pointer to docs/kb/index.md:
// the rules live in the knowledge base, and this test stops the file from
// growing a rule list again.
func TestClaudeMdIsAPointer(t *testing.T) {
	t.Parallel()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Dir(cwd)
	raw, err := os.ReadFile(filepath.Join(root, "CLAUDE.md"))
	if err != nil {
		t.Fatalf("CLAUDE.md must exist at the repo root: %v", err)
	}
	text := string(raw)

	lines := strings.Split(text, "\n")
	count := 0
	for _, line := range lines {
		if strings.TrimSpace(line) != "" {
			count++
		}
	}
	if count > 15 {
		t.Errorf("CLAUDE.md has %d non-blank lines; at most %d are allowed", count, 15)
	}

	if !strings.Contains(text, "docs/kb/index.md") {
		t.Error("CLAUDE.md must point at docs/kb/index.md")
	}

	for _, m := range backtickedToken.FindAllStringSubmatch(text, -1) {
		tok := m[1]
		if strings.ContainsAny(tok, " \t") {
			continue
		}
		if strings.Contains(tok, "/") || strings.HasSuffix(tok, ".md") {
			if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(tok))); err != nil {
				t.Errorf("CLAUDE.md names %q, which does not exist relative to the repo root", tok)
			}
		}
	}

	h1, h2 := 0, 0
	for _, line := range lines {
		if claudeMdListItem.MatchString(line) {
			t.Errorf("CLAUDE.md holds no lists; rules belong in docs/kb: %q", line)
		}
		if strings.HasPrefix(line, "# ") {
			h1++
		}
		if strings.HasPrefix(line, "## ") {
			h2++
		}
	}
	if h1 > 1 {
		t.Errorf("CLAUDE.md has %d \"# \" headings; at most 1", h1)
	}
	if h2 > 1 {
		t.Errorf("CLAUDE.md has %d \"## \" headings; at most 1", h2)
	}
}
