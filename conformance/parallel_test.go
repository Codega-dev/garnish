package conformance

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"sort"
	"strings"
	"testing"
)

// serialTests lists the top-level tests that must stay serial, with the
// reason. A test is serial only when it breaks the parallel rule: it
// touches a theme, a package-level registry or slot, t.Setenv, os.Chdir
// or a fixed shared path. This list can only shrink.
var serialTests = map[string]string{
	"TestRegisteredRuleWeightComesFromTheRule":             "mutates the package-level registry",
	"TestLiteralWeightWinsOverRegistryWeight":              "mutates the package-level registry",
	"TestPreviewParityNameIsDeclared":                      "reads the package-level registry (rule_weight_test.go stays serial)",
	"TestCheckWireConfig_flagsConstantConfigurationInWire": "mutates the package-level wireConfigBacklog",
	"TestCheckWireConfig_ignoresBehaviourAndOutOfScope":    "mutates the package-level wireConfigBacklog",
	"TestCheckWireConfig_scansRefscreens":                  "mutates the package-level wireConfigBacklog",
	"TestCheckWireConfig_severityFollowsBacklog":           "mutates the package-level wireConfigBacklog",
	"TestCheckHandWiring_BacklogEscalation":                "mutates the package-level handWiringBacklog",
	"TestCheckRawType_escalationFollowsBacklog":            "mutates the package-level rawTypeBacklog",
	"TestCheckGofmtBacklogSuppressesListed":                "mutates the package-level gofmtBacklog",
	"TestCheckGoBuiltCells_hookSeverity":                   "mutates the package-level goBuiltCellHookBacklog",
	"TestCheckGoBuiltCells_cellsShapesStayBlocking":        "mutates the package-level goBuiltCellHookBacklog",
}

// TestConformanceTestsRunInParallel checks that every top-level test in
// this package's *_test.go files calls t.Parallel(), except the ones
// listed in serialTests.
func TestConformanceTestsRunInParallel(t *testing.T) {
	t.Parallel()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read conformance directory: %v", err)
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		if _, err := os.ReadFile(e.Name()); err != nil {
			t.Fatalf("read %s: %v", e.Name(), err)
		}
		names = append(names, e.Name())
	}
	// Per file: every test must call Parallel() or be listed in
	// serialTests. Stale entries are checked once, package-wide.
	for _, name := range names {
		src, _ := os.ReadFile(name)
		for _, p := range checkParallelSource(name, src, serialTests) {
			if strings.HasPrefix(p, "serialTests lists ") {
				continue
			}
			t.Error(p)
		}
	}
	existing := map[string]bool{}
	for _, name := range names {
		src, _ := os.ReadFile(name)
		for _, p := range checkParallelSource(name, src, nil) {
			_ = p
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, name, src, 0)
		if err != nil {
			continue
		}
		for _, d := range f.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && strings.HasPrefix(fn.Name.Name, "Test") {
				existing[fn.Name.Name] = true
			}
		}
	}
	for name := range serialTests {
		if !existing[name] {
			t.Errorf("serialTests lists %s, which does not exist", name)
		}
	}
}

// checkParallelSource reports, for one test file's source, every
// top-level func TestXxx(t *testing.T) that neither calls
// <param>.Parallel() nor is listed in serial, plus every serial entry
// naming a test that does not exist or already calls Parallel().
func checkParallelSource(file string, src []byte, serial map[string]string) []string {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, file, src, 0)
	if err != nil {
		return []string{file + ": parse: " + err.Error()}
	}
	type info struct {
		name     string
		parallel bool
	}
	var tests []info
	seen := map[string]bool{}
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || !strings.HasPrefix(fn.Name.Name, "Test") || fn.Type.Params == nil || len(fn.Type.Params.List) != 1 {
			continue
		}
		param := fn.Type.Params.List[0]
		if param.Type == nil || len(param.Names) != 1 {
			continue
		}
		// Only func TestXxx(t *testing.T): the parameter type must be
		// *testing.T.
		star, ok := param.Type.(*ast.StarExpr)
		if !ok {
			continue
		}
		sel, ok := star.X.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "T" {
			continue
		}
		if ident, ok := sel.X.(*ast.Ident); !ok || ident.Name != "testing" {
			continue
		}
		name := fn.Name.Name
		seen[name] = true
		parallel := false
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Parallel" {
				return true
			}
			if ident, ok := sel.X.(*ast.Ident); ok && ident.Name == param.Names[0].Name {
				parallel = true
			}
			return true
		})
		tests = append(tests, info{name, parallel})
	}
	var problems []string
	for _, tc := range tests {
		if tc.parallel {
			if _, listed := serial[tc.name]; listed {
				problems = append(problems, file+": "+tc.name+" calls Parallel() but is listed in serialTests")
			}
			continue
		}
		if _, listed := serial[tc.name]; !listed {
			problems = append(problems, file+": "+tc.name+" neither calls Parallel() nor is listed in serialTests")
		}
	}
	for name := range serial {
		if !seen[name] {
			problems = append(problems, "serialTests lists "+name+", which does not exist in "+file)
		}
	}
	sort.Strings(problems)
	return problems
}

func TestCheckParallelSourceSelfTest(t *testing.T) {
	t.Parallel()
	src := `package conformance

import "testing"

func TestParallel(t *testing.T) { t.Parallel() }

func TestListedSerial(t *testing.T) {}

func TestUnlistedSerial(t *testing.T) {}
`
	serial := map[string]string{
		"TestListedSerial": "mutates the package-level registry",
		"TestStale":        "mutates the package-level registry",
	}
	got := checkParallelSource("fixture_test.go", []byte(src), serial)
	want := []string{
		"fixture_test.go: TestUnlistedSerial neither calls Parallel() nor is listed in serialTests",
		"serialTests lists TestStale, which does not exist in fixture_test.go",
	}
	if len(got) != len(want) {
		t.Fatalf("checkParallelSource = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("problem %d = %q, want %q", i, got[i], want[i])
		}
	}

	// A listed test that calls Parallel() is reported too.
	got = checkParallelSource("fixture_test.go", []byte(src), map[string]string{
		"TestParallel":       "mutates the package-level registry",
		"TestListedSerial":   "mutates the package-level registry",
		"TestUnlistedSerial": "mutates the package-level registry",
	})
	if len(got) != 1 {
		t.Fatalf("listed parallel test: got %v, want 1 problem", got)
	}
	if !strings.Contains(got[0], "TestParallel") || !strings.Contains(got[0], "calls Parallel() but is listed") {
		t.Errorf("problem %q does not name the listed parallel test", got[0])
	}
}
