package conformance

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestEveryWidgetTypeHasAGlimmerBuild is the real-tree gate for the
// glimmer-build rule: every widget type declared in pages/, cards/,
// chatpanel/, docpage/, wikipage/ or widgets/ has an own Build() in a
// .glimmer.go of its own package, an own Draw, or an entry in
// glimmerBuildExceptions. A package that fails to type-check fails the
// test, it does not pass by silence.
func TestEveryWidgetTypeHasAGlimmerBuild(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "js" {
		t.Skip("glimmer-build discovery type-checks Go source with the go toolchain, unavailable in the browser build")
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Dir(cwd) // .../garnish/conformance -> .../garnish
	types, err := discoverGlimmerWidgets(root)
	if err != nil {
		t.Fatalf("discoverGlimmerWidgets: %v", err)
	}
	for _, problem := range evaluateGlimmerBuilds(types, glimmerBuildExceptions) {
		t.Error(problem)
	}
}

// TestEvaluateGlimmerBuilds covers the cases the evaluator judges, over
// fixtures built from glimmerWidget values directly.
func TestEvaluateGlimmerBuilds(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		types    []glimmerWidget
		excs     map[string]string
		wantFail bool
		contains string
	}{
		{
			name:     "glimmer Build passes",
			types:    []glimmerWidget{{Qualified: "example.com/garnish/pages.Page", File: "pages/page.go", Line: 10, BuildInGlimmer: true}},
			wantFail: false,
		},
		{
			name:     "painter passes",
			types:    []glimmerWidget{{Qualified: "example.com/garnish/widgets.Paint", File: "widgets/paint.go", Line: 5, HasOwnDraw: true}},
			wantFail: false,
		},
		{
			name:     "Build in plain .go file fails",
			types:    []glimmerWidget{{Qualified: "example.com/garnish/pages.Plain", File: "pages/plain.go", Line: 12, HasOwnBuild: true}},
			wantFail: true, contains: "pages/plain.go:12",
		},
		{
			name:     "inherited Build fails",
			types:    []glimmerWidget{{Qualified: "example.com/garnish/cards.Wrapped", File: "cards/wrapped.go", Line: 8}},
			wantFail: true, contains: "cards/wrapped.go:8",
		},
		{
			name:     "listed type passes",
			types:    []glimmerWidget{{Qualified: "example.com/garnish/pages.Debt", File: "pages/debt.go", Line: 3}},
			excs:     map[string]string{"example.com/garnish/pages.Debt": "no glimmer file yet"},
			wantFail: false,
		},
		{
			name:     "stale entry fails",
			types:    []glimmerWidget{{Qualified: "example.com/garnish/pages.Kept", File: "pages/kept.go", Line: 3}},
			excs:     map[string]string{"example.com/garnish/pages.Gone": "no glimmer file yet"},
			wantFail: true, contains: "example.com/garnish/pages.Gone",
		},
		{
			name:     "entry whose type now passes fails",
			types:    []glimmerWidget{{Qualified: "example.com/garnish/pages.Fixed", File: "pages/fixed.go", Line: 3, BuildInGlimmer: true}},
			excs:     map[string]string{"example.com/garnish/pages.Fixed": "no glimmer file yet"},
			wantFail: true, contains: "example.com/garnish/pages.Fixed",
		},
		{
			name:     "empty reason fails",
			types:    []glimmerWidget{{Qualified: "example.com/garnish/pages.Blank", File: "pages/blank.go", Line: 3}},
			excs:     map[string]string{"example.com/garnish/pages.Blank": ""},
			wantFail: true, contains: "example.com/garnish/pages.Blank",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := evaluateGlimmerBuilds(tc.types, tc.excs)
			if tc.wantFail && len(got) == 0 {
				t.Fatalf("want a failure, got none")
			}
			if !tc.wantFail && len(got) != 0 {
				t.Fatalf("want pass, got %v", got)
			}
			if tc.contains != "" && !strings.Contains(strings.Join(got, "\n"), tc.contains) {
				t.Errorf("problems %q do not name %q", got, tc.contains)
			}
		})
	}
}
