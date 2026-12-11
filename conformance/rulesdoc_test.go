package conformance

import (
	"go/ast"
	"go/parser"
	"go/token"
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

func ruleIndexRows(t *testing.T) []IndexRow {
	t.Helper()
	raw, err := os.ReadFile(rulesDocPath(t))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := ParseRuleIndex(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

// rulesWithoutPage lists rules whose row still links a Go source file, and that
// it may only shrink: remove a rule once its page exists.
var rulesWithoutPage = map[string]bool{
	"catalog-drift":          true,
	"child-host-contract":    true,
	"children-draw-pairing":  true,
	"claims-offered-height":  true,
	"clipping":               true,
	"compose-not-repaint":    true,
	"composed-cell":          true,
	"dead-record-scope":      true,
	"field-fuzz":             true,
	"gofmt":                  true,
	"icon-button-content":    true,
	"literal-shape-role":     true,
	"magic-geometry":         true,
	"min-size-floor":         true,
	"no-reflect-method-lookup": true,
	"purity":                 true,
	"raw-color":              true,
	"redundant-chrome":       true,
	"single-active-signal":   true,
	"state-layer-opacity":    true,
	"tab-reinvent":           true,
	"variant-style-field":    true,
}

func TestRuleIndexParses(t *testing.T) {
	rows := ruleIndexRows(t)
	all := AllRuleNames()
	if len(rows) != len(all) {
		t.Errorf("rule index has %d rows, want %d (len(AllRuleNames()))", len(rows), len(all))
	}
	seen := map[string]bool{}
	for _, row := range rows {
		if seen[row.Rule] {
			t.Errorf("rule %q appears twice in rule index", row.Rule)
		}
		seen[row.Rule] = true
	}
	known := map[string]bool{}
	for _, n := range all {
		known[n] = true
		if !seen[n] {
			t.Errorf("rule %q is in AllRuleNames() but has no row in rule index", n)
		}
	}
	for _, row := range rows {
		if !known[row.Rule] {
			t.Errorf("rule index row %q is not in AllRuleNames()", row.Rule)
		}
	}
}

func TestRuleIndexScopeAndCheck(t *testing.T) {
	rows := ruleIndexRows(t)
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	garnishRoot := filepath.Dir(cwd)
	scopeRE := regexp.MustCompile(`^(\*|[a-z][a-z0-9_-]*)(/[a-z0-9_.-]+)*(/\.\.\.)?$`)
	funcsByDir := map[string]map[string]bool{}

	for _, row := range rows {
		if len(row.Scope) == 0 {
			t.Errorf("rule %s: Scope is empty", row.Rule)
		}
		for _, tok := range row.Scope {
			if !scopeRE.MatchString(tok) {
				t.Errorf("rule %s: Scope token %q does not match %s", row.Rule, tok, scopeRE.String())
			}
		}

		i := strings.LastIndex(row.Check, ":")
		if i <= 0 || i == len(row.Check)-1 {
			t.Errorf("rule %s: Check %q must split on last ':' into non-empty dir and function", row.Rule, row.Check)
			continue
		}
		dir, fn := row.Check[:i], row.Check[i+1:]
		if dir == "" || fn == "" {
			t.Errorf("rule %s: Check %q must split on last ':' into non-empty dir and function", row.Rule, row.Check)
			continue
		}
		funcs, ok := funcsByDir[dir]
		if !ok {
			funcs = map[string]bool{}
			dirPath := filepath.Join(garnishRoot, filepath.FromSlash(dir))
			entries, err := os.ReadDir(dirPath)
			if err != nil {
				t.Errorf("rule %s: Check %q: reading dir %s: %v", row.Rule, row.Check, dir, err)
				funcsByDir[dir] = funcs
				continue
			}
			fset := token.NewFileSet()
			for _, e := range entries {
				name := e.Name()
				if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
					continue
				}
				file, err := parser.ParseFile(fset, filepath.Join(dirPath, name), nil, 0)
				if err != nil {
					t.Errorf("rule %s: Check %q: parsing %s: %v", row.Rule, row.Check, filepath.Join(dir, name), err)
					continue
				}
				for _, decl := range file.Decls {
					fd, ok := decl.(*ast.FuncDecl)
					if !ok || fd.Recv != nil || fd.Name == nil {
						continue
					}
					funcs[fd.Name.Name] = true
				}
			}
			funcsByDir[dir] = funcs
		}
		if !funcs[fn] {
			t.Errorf("rule %s: Check %q: no receiver-less func %s found in non-test .go files of %s", row.Rule, row.Check, fn, dir)
		}
	}
}

func TestRuleIndexSeverityMatchesRegistry(t *testing.T) {
	rows := ruleIndexRows(t)
	byName := map[string]IndexRow{}
	for _, row := range rows {
		byName[row.Rule] = row
	}
	for _, r := range Rules() {
		row, ok := byName[r.Name]
		if !ok {
			t.Errorf("rule %s: in Rules() but has no rule index row", r.Name)
			continue
		}
		got := strings.HasPrefix(row.Severity, "Blocking")
		want := r.Severity == Blocking
		if got != want {
			t.Errorf("rule %s: index severity %q blocking=%v, registry severity blocking=%v", r.Name, row.Severity, got, want)
		}
	}
}

func TestRuleIndexPages(t *testing.T) {
	rows := ruleIndexRows(t)
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	garnishRoot := filepath.Dir(cwd)
	rulesDir := filepath.Join(garnishRoot, "docs", "kb", "conformance")
	rulesDirPrefix := rulesDir + string(filepath.Separator)

	rowNames := map[string]bool{}
	for _, row := range rows {
		rowNames[row.Rule] = true
	}

	for _, row := range rows {
		page := row.Page
		hasPage := false
		if strings.HasSuffix(page, ".md") {
			abs := filepath.Clean(filepath.Join(rulesDir, filepath.FromSlash(page)))
			if abs == rulesDir || strings.HasPrefix(abs, rulesDirPrefix) {
				raw, err := os.ReadFile(abs)
				if err == nil && strings.Contains(string(raw), "`"+row.Rule+"`") {
					hasPage = true
				}
			}
		}

		if rulesWithoutPage[row.Rule] {
			if hasPage {
				t.Errorf("rule %s: Page %q exists and names the rule; remove it from rulesWithoutPage", row.Rule, row.Page)
			} else if !strings.HasSuffix(row.Page, ".go") {
				t.Errorf("rule %s: listed in rulesWithoutPage but Page %q does not end in .go", row.Rule, row.Page)
			}
			continue
		}

		if !hasPage {
			t.Errorf("rule %s: Page must be a .md page under docs/kb/conformance/ that exists and names the rule in backticks; got %q", row.Rule, row.Page)
		}
	}

	for name := range rulesWithoutPage {
		if !rowNames[name] {
			t.Errorf("rulesWithoutPage key %q is not a rule index row", name)
		}
	}
}
