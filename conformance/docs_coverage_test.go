package conformance

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// toolPageExclusions lists cmd/ directories that intentionally have no page
// under docs/kb/tools/, with a reason. Empty today: every cmd/ tool has a page.
var toolPageExclusions = map[string]string{}

// TestEveryToolHasAPage checks that each directory under cmd/ either has a
// page under docs/kb/tools/ or an entry in toolPageExclusions with a reason.
func TestEveryToolHasAPage(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Dir(cwd)
	cmdDir := filepath.Join(root, "cmd")
	entries, err := os.ReadDir(cmdDir)
	if err != nil {
		t.Fatal(err)
	}
	var tools []string
	for _, e := range entries {
		if e.IsDir() {
			tools = append(tools, e.Name())
		}
	}
	sort.Strings(tools)

	for _, tool := range tools {
		if reason, ok := toolPageExclusions[tool]; ok {
			if strings.TrimSpace(reason) == "" {
				t.Errorf("tool %q excluded without a reason", tool)
			}
			continue
		}
		page := filepath.Join(root, "docs", "kb", "tools", tool+".md")
		if _, err := os.Stat(page); err != nil {
			t.Errorf("cmd/%s has no page at docs/kb/tools/%s.md", tool, tool)
		}
	}
}

// registeredApplicationPages is the list of application pages the shell
// registers (derived from pages/main_page.glimmer.go's AddPage calls), mapped
// to their spec slug under docs/kb/pages/.
var registeredApplicationPages = []string{
	"designer",
	"designs",
	"uml",
	"files",
	"settings",
	"theme",
	"wiki",
	"tickets",
	"board",
	"plugins",
	"objectives",
	"training",
	"gpu-queue",
	"models",
	"workflow",
	"templates",
	"data-browser",
}

// TestEveryPageHasASpec checks that each registered application page has a
// spec under docs/kb/pages/.
func TestEveryPageHasASpec(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Dir(cwd)
	for _, name := range registeredApplicationPages {
		page := filepath.Join(root, "docs", "kb", "pages", name+".md")
		if _, err := os.Stat(page); err != nil {
			t.Errorf("registered page %q has no spec at docs/kb/pages/%s.md", name, name)
		}
	}
}

// TestPlansCarryAStatus checks that every plan document under docs/plans/
// carries a Status: line near the top.
func TestPlansCarryAStatus(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Dir(cwd)
	plansDir := filepath.Join(root, "docs", "plans")
	entries, err := os.ReadDir(plansDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(plansDir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(string(raw), "\n")
		found := false
		for i, line := range lines {
			if i > 12 {
				break
			}
			if strings.HasPrefix(strings.TrimSpace(line), "Status:") {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("docs/plans/%s has no Status: line near the top", e.Name())
		}
	}
}
