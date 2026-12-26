package conformance

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// gateIndexRow is one row of the "## Gate index" table in
// docs/kb/conformance/rules.md.
type gateIndexRow struct {
	Name string
	Test string
	What string
}

var gateIndexTestToken = regexp.MustCompile("`([^`]+)`")

var errGateIndex = errors.New("malformed Gate index table")

// parseGateIndex reads the first markdown table after the "## Gate index"
// heading. Columns are found by header name (Gate, Test, What); the Gate cell
// is the plain name, and the Test cell must hold one backticked test name.
func parseGateIndex(doc string) ([]gateIndexRow, error) {
	lines := strings.Split(doc, "\n")
	start := -1
	for i, line := range lines {
		if strings.TrimRight(line, " \t\r") == "## Gate index" {
			start = i
			break
		}
	}
	if start == -1 {
		return nil, os.ErrNotExist
	}
	table := -1
	for i := start + 1; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if strings.HasPrefix(trimmed, "## ") {
			break
		}
		if strings.HasPrefix(trimmed, "|") {
			table = i
			break
		}
	}
	if table == -1 {
		return nil, os.ErrNotExist
	}
	header := rulesIndexSplitRow(lines[table])
	col := map[string]int{}
	for i, name := range header {
		if _, dup := col[name]; !dup {
			col[name] = i
		}
	}
	for _, name := range []string{"Gate", "Test", "What it holds"} {
		if _, ok := col[name]; !ok {
			return nil, os.ErrNotExist
		}
	}
	var rows []gateIndexRow
	for i := table + 1; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if !strings.HasPrefix(line, "|") {
			break
		}
		cells := rulesIndexSplitRow(line)
		if rulesIndexSeparator(cells) {
			continue
		}
		if len(cells) < len(header) {
			return nil, errGateIndex
		}
		m := gateIndexTestToken.FindStringSubmatch(cells[col["Test"]])
		if m == nil {
			return nil, errGateIndex
		}
		rows = append(rows, gateIndexRow{
			Name: strings.TrimSpace(cells[col["Gate"]]),
			Test: m[1],
			What: strings.TrimSpace(cells[col["What it holds"]]),
		})
	}
	return rows, nil
}

// testFuncExists reports whether pkgDir (relative to the garnish root) has a
// top-level test function of the given name.
func testFuncExists(t *testing.T, root, pkgDir, name string) bool {
	t.Helper()
	dir := filepath.Join(root, filepath.FromSlash(pkgDir))
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	fset := token.NewFileSet()
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, e.Name()), nil, 0)
		if err != nil {
			continue
		}
		for _, d := range f.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name.Name == name {
				return true
			}
		}
	}
	return false
}

// TestRulesDocListsEveryGate compares the Gate index in
// docs/kb/conformance/rules.md with the gate registry (Gates()): every
// registered gate needs one plain-named row naming its test, every row must
// name a registered gate with the registry's test, and every named test must
// exist in its package. It also requires any top-level gate-like test in this
// package's root (TestEvery*, TestNo*, TestRulesDoc*, TestRuleIndex*,
// TestConformance, TestAdvisory*, TestExemptions*, TestCeilings*, TestGofmt*,
// TestGlimmer*, TestRoundTrip*, TestBrowser*, TestGarnishGlyph*, TestDocs*,
// TestClaudeMd*, TestRLWeights*, TestRuleNames*, TestRuleTableOrder) to be
// registered, so a new gate cannot be left out of the registry or the index.
func TestRulesDocListsEveryGate(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile(rulesDocPath(t))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := parseGateIndex(string(raw))
	if err != nil {
		t.Fatalf("docs/kb/conformance/rules.md: no parsable ## Gate index table: %v", err)
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Dir(cwd)

	byName := map[string]Gate{}
	for _, g := range Gates() {
		if strings.TrimSpace(g.Name) == "" || strings.HasPrefix(g.Name, "`") {
			t.Errorf("gate %q: name must be a plain name", g.Name)
		}
		if _, dup := byName[g.Name]; dup {
			t.Errorf("gate %q registered twice", g.Name)
		}
		byName[g.Name] = g
		if !testFuncExists(t, root, g.Pkg, g.Test) {
			t.Errorf("gate %q names test %s, which does not exist in %s", g.Name, g.Test, g.Pkg)
		}
	}
	seen := map[string]bool{}
	for _, row := range rows {
		g, ok := byName[row.Name]
		if !ok {
			t.Errorf("Gate index row %q names no registered gate — add it to Gates() or remove the row", row.Name)
			continue
		}
		if seen[row.Name] {
			t.Errorf("Gate index names %q twice", row.Name)
		}
		seen[row.Name] = true
		if row.Test != g.Test {
			t.Errorf("Gate index row %q names test %s, registry says %s", row.Name, row.Test, g.Test)
		}
		if strings.TrimSpace(row.What) == "" {
			t.Errorf("Gate index row %q has an empty What cell", row.Name)
		}
	}
	for _, g := range Gates() {
		if !seen[g.Name] {
			t.Errorf("gate %q is in Gates() but has no row in the ## Gate index of docs/kb/conformance/rules.md", g.Name)
		}
	}

	// Gate-like top-level tests in this package must be registered: a new gate
	// added under the suite's naming conventions cannot slip in unregistered.
	registeredTests := map[string]bool{}
	for _, g := range Gates() {
		registeredTests[g.Test] = true
	}
	gatePrefixes := []string{
		"TestEvery", "TestNo", "TestRulesDocListsEveryRule", "TestRulesDocListsEveryGate",
		"TestRulesDocLinksResolve", "TestRuleIndex", "TestConformance",
		"TestAdvisoryFindingsNeverRise", "TestExemptionsAreNotStale", "TestCeilingsEqualCounts",
		"TestGofmtBacklogExact", "TestGlimmerFilesRoundTrip", "TestRoundTripFixedSet",
		"TestBrowserBuild", "TestReflectMethodCallers", "TestBrowserGoFlags",
		"TestGarnishGlyphConformance", "TestGarnishGlyphBacklogEntriesAreLive",
		"TestDocsLinksResolve", "TestDocsPathsExist", "TestClaudeMdIsAPointer",
		"TestRLWeightsCoverEveryRule", "TestRuleNamesAreDeclaredOnce", "TestRuleTableOrder",
		"TestFrameworkDiscipline",
	}
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	var unregistered []string
	fset := token.NewFileSet()
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, e.Name(), nil, 0)
		if err != nil {
			continue
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || !strings.HasPrefix(fn.Name.Name, "Test") {
				continue
			}
			isGateLike := false
			for _, p := range gatePrefixes {
				// Short prefixes are families; longer names are exact gates so a
				// self-test such as TestDocsLinksResolveSelfTest does not count.
				if (p == "TestEvery" || p == "TestNo") && strings.HasPrefix(fn.Name.Name, p) {
					isGateLike = true
					break
				}
				if fn.Name.Name == p {
					isGateLike = true
					break
				}
			}
			if isGateLike && !registeredTests[fn.Name.Name] {
				unregistered = append(unregistered, fn.Name.Name)
			}
		}
	}
	sort.Strings(unregistered)
	for _, name := range unregistered {
		t.Errorf("gate-like test %s is not in Gates() — register it and add its row to the Gate index", name)
	}
}
