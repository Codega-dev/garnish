package pages

import (
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// The -short tier's budget of full-shell builds, as
// shellsPerRailPage*railPages + shellsFixed. Each rail page costs about two
// builds under -short: the size sweep, which also runs the revisit check on
// its shared shell, and the freed sweep, which also runs the paint-and-disk
// check. The -run subset (TestPageOpen_LaysOutAtEverySize plus
// TestShell_IsFreedWhenItsTestEnds) measured 37 builds for 17 rail pages on
// the TestMain stderr line `pages: 37 full shell builds under -short (rail
// pages: 17)`; 37/17 is 2.18 builds per rail page, and ceil(2.18*1.15) = 3 is
// shellsPerRailPage. A full -short run measured 90 builds for the same 17
// rail pages on the same stderr line (79 before the voice control's tests,
// which build a shell each); ceil((90-3*17)*1.15) = ceil(44.85) = 45 was
// shellsFixed. The top bar's caption lifecycle test (TestTopBarCaption)
// adds one booted shell — its Undo watch needs the designer and the canvas
// a boot opens — and the run then measured 97; ceil((97-3*17)*1.15) =
// ceil(52.9) = 53 is shellsFixed. 3*17 + 53 = 104 budgets the measured 97
// with about 15% headroom on each constant. The tests of projects on the server
// (server_project_test.go, server_project_edits_test.go) need shells of their own, which
// pose as the browser build, where every sign-in builds one more. That is allowed 12, and
// 53 + 12 = 65 is shellsFixed; the tests that found place in one shell since
// (TestInOneShell) make up for the rest. The fixed part is the shared
// booted shell plus the shells the other tests build, one or a few each.
const (
	shellsPerRailPage = 3
	shellsFixed       = 65
)

// shellBudgetVerdict reports why builds full-shell builds break the -short
// budget for a rail of railPages pages, or "" when they do not. The full tier
// has no budget.
func shellBudgetVerdict(builds int64, railPages int, short bool) string {
	return shellBudgetVerdictN(builds, railPages, short, 1)
}

// shellBudgetVerdictN is shellBudgetVerdict for a run that repeats the suite
// count times (-count=N), which builds N times as many shells.
func shellBudgetVerdictN(builds int64, railPages int, short bool, count int) string {
	if !short {
		return ""
	}
	if count < 1 {
		count = 1
	}
	budget := int64(count) * int64(shellsPerRailPage*railPages+shellsFixed)
	if builds <= budget {
		return ""
	}
	return fmt.Sprintf("pages built %d full shells under -short, over the budget of %d (%d per rail page x %d rail pages + %d fixed, x%d runs). "+
		"A new per-rail-page sweep must share a shell across its checks, or move the repeat behind testing.Short() with a named -short stand-in; see \"Two test tiers\" in docs/kb/conventions.md",
		builds, budget, shellsPerRailPage, railPages, shellsFixed, count)
}

// testCount reads -test.count, the number of times the suite runs.
func testCount() int {
	f := flag.Lookup("test.count")
	if f == nil {
		return 1
	}
	n, err := strconv.Atoi(f.Value.String())
	if err != nil || n < 1 {
		return 1
	}
	return n
}

// TestMain disables the real sign-in flow for the whole package before any
// test runs: a click on a sign-in button would otherwise open the system
// browser at the configured omni server (the auth gate tests point it at the
// live dev server, localhost:8080). The stub never completes, which is what
// the real flow does too until a person finishes signing in. Tests that need
// to see the flow start install a recorder with recordLogins.
//
// After a passing -short run it also enforces the shell-build budget: the
// count is an upper bound, so a -run subset passes, and -count=N is held to N
// times the budget.
func TestMain(m *testing.M) {
	beginLogin = func(string, string, func(string, error)) {}
	code := m.Run()
	removeFixtures()
	if code == 0 {
		builds := shellBuilds.Load()
		if testing.Verbose() && testing.Short() {
			fmt.Fprintf(os.Stderr, "pages: %d full shell builds under -short (rail pages: %d)\n", builds, len(railIDs))
		}
		if v := shellBudgetVerdictN(builds, len(railIDs), testing.Short(), testCount()); v != "" {
			fmt.Fprintln(os.Stderr, "FAIL: "+v)
			code = 1
		}
	}
	os.Exit(code)
}

// A shell build is the most expensive thing a pages test does, so the -short
// tier counts them (shellBuilds, in testhelpers_test.go). A construction that
// skips the counting helpers is invisible to that count, so every reference to
// the shell constructors outside testhelpers_test.go fails here. It rejects any
// reference, not only a call, since a function value would get around the
// counter just as well. It mirrors TestGateCallsGoThroughTheCounter in
// app/pagetemplates.
func TestShellBuildsGoThroughTheCounter(t *testing.T) {
	files, err := filepath.Glob("*_test.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("no test files found (err=%v); the check would prove nothing", err)
	}
	constructors := map[string]bool{"NewMainPage": true, "NewMainPageWithProject": true, "newMainPage": true}
	fset := token.NewFileSet()
	for _, name := range files {
		if name == "testhelpers_test.go" {
			continue
		}
		file, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && constructors[id.Name] {
				t.Errorf("%s:%d references %s directly; build shells with newTestShell or newTestShellWithProject so the -short budget counts them",
					name, fset.Position(id.Pos()).Line, id.Name)
			}
			return true
		})
	}
}

// TestShellBudgetVerdict: the verdict is empty within the budget and off
// -short, and over it names the count, the budget and the two remedies.
func TestShellBudgetVerdict(t *testing.T) {
	const rail = 17
	budget := int64(shellsPerRailPage*rail + shellsFixed)
	tests := []struct {
		name   string
		builds int64
		short  bool
		count  int
		want   []string // substrings of the verdict; none means empty
	}{
		{name: "under budget", builds: budget - 20, short: true},
		{name: "at budget", builds: budget, short: true},
		{name: "over budget", builds: budget + 1, short: true,
			want: []string{strconv.FormatInt(budget+1, 10), strconv.FormatInt(budget, 10), "share", "testing.Short()"}},
		{name: "full tier is not budgeted", builds: 10 * budget, short: false},
		{name: "count scales the budget", builds: 3 * budget, short: true, count: 3},
		{name: "over a scaled budget", builds: 3*budget + 1, short: true, count: 3,
			want: []string{strconv.FormatInt(3*budget+1, 10), strconv.FormatInt(3*budget, 10)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := shellBudgetVerdictN(tt.builds, rail, tt.short, max(tt.count, 1))
			if tt.count <= 1 {
				if one := shellBudgetVerdict(tt.builds, rail, tt.short); one != got {
					t.Errorf("shellBudgetVerdict = %q, want %q", one, got)
				}
			}
			if len(tt.want) == 0 {
				if got != "" {
					t.Errorf("verdict = %q, want none", got)
				}
				return
			}
			for _, w := range tt.want {
				if !strings.Contains(got, w) {
					t.Errorf("verdict %q does not mention %q", got, w)
				}
			}
		})
	}
}

// TestRailPageIDsBuildsOneShell: the rail's page list is derived from a live
// shell, and four sweeps ask for it. It must cost one shell for the whole
// process, however many asks.
func TestRailPageIDsBuildsOneShell(t *testing.T) {
	before := shellBuilds.Load()
	first := railPageIDs(t)
	second := railPageIDs(t)
	if built := shellBuilds.Load() - before; built > 1 {
		t.Errorf("two railPageIDs calls built %d shells, want at most 1", built)
	}
	if len(first) == 0 {
		t.Fatal("railPageIDs returned no pages")
	}
	if !reflect.DeepEqual(first, second) {
		t.Errorf("railPageIDs differs between calls: %v then %v", first, second)
	}
}

// TestBootedShellIsBuiltOnceAndUnmounted: the shared booted shell and the
// rail's page list cost one shell together for the whole process, every
// caller gets the same shell, and it is handed out unmounted, with its
// presence probe stopped.
func TestBootedShellIsBuiltOnceAndUnmounted(t *testing.T) {
	before := shellBuilds.Load()
	first := bootedShell(t)
	second := bootedShell(t)
	railPageIDs(t)
	if built := shellBuilds.Load() - before; built > 1 {
		t.Errorf("two bootedShell calls and a railPageIDs call built %d shells, want at most 1", built)
	}
	if first != second {
		t.Error("bootedShell returned two different shells")
	}
	if presenceLoopRunning(first) {
		t.Error("the shared booted shell still runs its presence probe: it was not unmounted")
	}
}
