package conformance

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// rulesDocPath resolves docs/kb/conformance/rules.md from the garnish root,
// the same way TestConformance derives it: the test binary runs with the
// package directory as its working directory.
func rulesDocPath(t *testing.T) string {
	t.Helper()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(filepath.Dir(cwd), "docs", "kb", "conformance", "rules.md")
}

// rulesDocIndexSection returns the lines of the "## Rule index" section: from
// its heading (exclusive) to the next "## " heading or the end of the file.
func rulesDocIndexSection(t *testing.T, doc string) []string {
	t.Helper()
	var out []string
	in := false
	for _, line := range strings.Split(doc, "\n") {
		trimmed := strings.TrimRight(line, " \t\r")
		if trimmed == "## Rule index" {
			in = true
			continue
		}
		if in && strings.HasPrefix(trimmed, "## ") {
			break
		}
		if in {
			out = append(out, line)
		}
	}
	if !in {
		t.Fatal("docs/kb/conformance/rules.md has no \"## Rule index\" section")
	}
	return out
}

var backtickedToken = regexp.MustCompile("`([^`]+)`")

// ruleNameToken reports whether tok has the shape of a rule name: lower-case
// with at least one hyphen (e.g. `hand-wiring`, not `Build` or `Space`).
func ruleNameToken(tok string) bool {
	if tok == "" {
		return false
	}
	hyphen := false
	for _, r := range tok {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
		case r == '-':
			hyphen = true
		default:
			return false
		}
	}
	return hyphen && tok[0] >= 'a' && tok[0] <= 'z'
}

// TestRulesDocListsEveryRule keeps docs/kb/conformance/rules.md true: every
// name in AllRuleNames() must appear as `name` inside the "## Rule index"
// section, and every backticked hyphenated lower-case token in that section's
// first column must name a registered rule (a rename or a new rule without a
// row fails here, not in review).
func TestRulesDocListsEveryRule(t *testing.T) {
	raw, err := os.ReadFile(rulesDocPath(t))
	if err != nil {
		t.Fatal(err)
	}
	section := strings.Join(rulesDocIndexSection(t, string(raw)), "\n")

	known := map[string]bool{}
	for _, n := range AllRuleNames() {
		known[n] = true
		if !strings.Contains(section, "`"+n+"`") {
			t.Errorf("rule %q is in AllRuleNames() but has no `name` row in the ## Rule index section of docs/kb/conformance/rules.md", n)
		}
	}

	for _, line := range strings.Split(section, "\n") {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "|") {
			continue
		}
		cells := strings.Split(trimmed, "|")
		if len(cells) < 2 {
			continue
		}
		for _, m := range backtickedToken.FindAllStringSubmatch(cells[1], -1) {
			tok := m[1]
			if ruleNameToken(tok) && !known[tok] {
				t.Errorf("## Rule index first column names unknown rule %q — add it to Rules(), RuntimeRuleNames or PageRuleNames, or fix the row", tok)
			}
		}
	}
}

var (
	fencedBlock = regexp.MustCompile("(?s)```.*?```")
	inlineCode  = regexp.MustCompile("`[^`]*`")
	mdLink      = regexp.MustCompile(`\[[^\]]*\]\(([^)]+)\)`)
)

// TestRulesDocLinksResolve checks every relative link in
// docs/kb/conformance/rules.md that points at a file under docs/kb/:
// resolved against the page's directory, the target must exist. Links to
// source files outside docs/kb/, absolute links, anchors and external URLs
// are not page references and are skipped.
func TestRulesDocLinksResolve(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	garnishRoot := filepath.Dir(cwd)
	page := filepath.Join(garnishRoot, "docs", "kb", "conformance", "rules.md")
	raw, err := os.ReadFile(page)
	if err != nil {
		t.Fatal(err)
	}
	doc := fencedBlock.ReplaceAllString(string(raw), "")
	doc = inlineCode.ReplaceAllString(doc, "")
	kb := filepath.Join(garnishRoot, "docs", "kb") + string(filepath.Separator)

	for _, m := range mdLink.FindAllStringSubmatch(doc, -1) {
		dest := m[1]
		if dest == "" || strings.HasPrefix(dest, "http://") || strings.HasPrefix(dest, "https://") ||
			strings.HasPrefix(dest, "mailto:") || strings.HasPrefix(dest, "#") || strings.HasPrefix(dest, "/") {
			continue
		}
		if i := strings.Index(dest, "#"); i >= 0 {
			dest = dest[:i]
		}
		if dest == "" {
			continue
		}
		abs := filepath.Clean(filepath.Join(filepath.Dir(page), dest))
		if !strings.HasPrefix(abs, kb) {
			continue
		}
		if _, err := os.Stat(abs); err != nil {
			rel, _ := filepath.Rel(garnishRoot, abs)
			t.Errorf("rules.md links %q, but %s does not exist", dest, rel)
		}
	}
}

// TestRuleIndexBacklog checks one direction of the Backlog column in
// docs/kb/conformance/rules.md: a non-page rule that this package's
// RuleBacklog lists entries for must say `listed` in the index.
func TestRuleIndexBacklog(t *testing.T) {
	raw, err := os.ReadFile(rulesDocPath(t))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := ParseRuleIndex(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	page := map[string]bool{}
	for _, name := range PageRuleNames() {
		page[name] = true
	}
	for _, row := range rows {
		if page[row.Rule] {
			continue
		}
		if m := RuleBacklog(row.Rule); m > 0 && row.Backlog != "listed" {
			t.Errorf("rule %s: index says %s, backlogs list %d entries; write listed", row.Rule, row.Backlog, m)
		}
	}
}
