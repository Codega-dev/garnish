package conformance

import (
	"reflect"
	"strings"
	"testing"
)

// TestCompareAdvisory pins the ratchet comparison on fixtures: an equal
// population passes quietly, a group counted past its entry (or with no
// entry at all) fails naming the rule and the key, a fallen group fails
// telling the reader to lower the entry, and a baseline entry naming a rule
// that does not exist fails.
func TestCompareAdvisory(t *testing.T) {
	t.Parallel()
	t.Run("equal passes", func(t *testing.T) {
		found := map[string]map[string]int{"gofmt": {"garnish/pages/a.go": 2}}
		baseline := map[string]map[string]int{"gofmt": {"garnish/pages/a.go": 2}}
		problems, notes := compareAdvisory(found, baseline)
		if len(problems) != 0 || len(notes) != 0 {
			t.Errorf("equal: want no problems or notes, got %v / %v", problems, notes)
		}
	})
	t.Run("one over fails naming rule and key", func(t *testing.T) {
		found := map[string]map[string]int{"gofmt": {"garnish/pages/a.go": 3}}
		baseline := map[string]map[string]int{"gofmt": {"garnish/pages/a.go": 2}}
		problems, notes := compareAdvisory(found, baseline)
		if len(problems) != 1 {
			t.Fatalf("one over: want 1 problem, got %v", problems)
		}
		if got := problems[0]; !strings.Contains(got, "gofmt") || !strings.Contains(got, "garnish/pages/a.go") {
			t.Errorf("problem must name the rule and the key, got %q", got)
		}
		if len(notes) != 0 {
			t.Errorf("one over: want no notes, got %v", notes)
		}
	})
	t.Run("unlisted key fails", func(t *testing.T) {
		found := map[string]map[string]int{"gofmt": {"garnish/pages/new.go": 1}}
		baseline := map[string]map[string]int{"gofmt": {}}
		problems, _ := compareAdvisory(found, baseline)
		if len(problems) != 1 {
			t.Fatalf("unlisted key: want 1 problem, got %v", problems)
		}
		if got := problems[0]; !strings.Contains(got, "garnish/pages/new.go") {
			t.Errorf("problem must name the key, got %q", got)
		}
	})
	t.Run("unlisted rule fails", func(t *testing.T) {
		found := map[string]map[string]int{"gofmt": {"garnish/pages/new.go": 1}}
		problems, _ := compareAdvisory(found, map[string]map[string]int{})
		if len(problems) != 1 {
			t.Fatalf("unlisted rule: want 1 problem, got %v", problems)
		}
	})
	t.Run("fallen count fails to lower the entry", func(t *testing.T) {
		found := map[string]map[string]int{"gofmt": {"garnish/pages/a.go": 1}}
		baseline := map[string]map[string]int{"gofmt": {"garnish/pages/a.go": 2}}
		problems, notes := compareAdvisory(found, baseline)
		if len(notes) != 0 {
			t.Errorf("fallen: want no notes, got %v", notes)
		}
		if len(problems) != 1 || !strings.Contains(problems[0], "lower the entry") {
			t.Errorf("fallen: want 1 problem to lower the entry, got %v", problems)
		}
	})
	t.Run("vanished group fails to lower the entry", func(t *testing.T) {
		baseline := map[string]map[string]int{"gofmt": {"garnish/pages/a.go": 2}}
		problems, notes := compareAdvisory(map[string]map[string]int{}, baseline)
		if len(notes) != 0 {
			t.Errorf("vanished: want no notes, got %v", notes)
		}
		if len(problems) != 1 || !strings.Contains(problems[0], "garnish/pages/a.go") {
			t.Errorf("vanished: want 1 problem naming the key, got %v", problems)
		}
	})
	t.Run("baseline rule that does not exist fails", func(t *testing.T) {
		baseline := map[string]map[string]int{"no-such-rule": {"garnish/pages/a.go": 1}}
		problems, notes := compareAdvisory(map[string]map[string]int{}, baseline)
		if len(problems) != 1 {
			t.Fatalf("unknown rule: want 1 problem, got %v", problems)
		}
		if got := problems[0]; !strings.Contains(got, "no-such-rule") {
			t.Errorf("problem must name the rule, got %q", got)
		}
		if len(notes) != 0 {
			t.Errorf("unknown rule: want no fallen notes, got %v", notes)
		}
	})
}

// TestCollectAdvisorySkipsOwnCeiling pins the collector the ratchet test
// shares: findings from the rules that carry their own ceiling never reach
// the baseline comparison, whatever their count. Blocking findings are not
// counted either, and keys follow the baseline form (repo-relative slash
// paths, verbatim for non-absolute files). Tracked reference screens are
// ordinary files now, so their advisory findings count like any other.
func TestCollectAdvisorySkipsOwnCeiling(t *testing.T) {
	t.Parallel()
	findings := []Finding{
		{File: "/repo/garnish/pages/a.go", Rule: "gofmt", Severity: Advisory},
		{File: "garnish/pages/b.go", Rule: "gofmt", Severity: Advisory},
		{File: "/repo/garnish/pages/c.go", Rule: "named-spacing", Severity: Advisory},
		{File: "/repo/garnish/pages/d.go", Rule: "raw-type", Severity: Advisory},
		{File: "/repo/glimmer/inputs/e.go", Rule: "wire-config", Severity: Advisory},
		{File: "/repo/garnish/pages/f.go", Rule: "hand-wiring", Severity: Advisory},
		{File: "/repo/garnish/pages/g.go", Rule: "hand-wiring", Severity: Advisory},
		{File: "/repo/garnish/cards/refscreens/h.go", Rule: "gofmt", Severity: Advisory},
		{File: "/repo/garnish/pages/i.go", Rule: "gofmt", Severity: Blocking},
	}
	want := map[string]map[string]int{
		"gofmt": {"garnish/pages/a.go": 1, "garnish/pages/b.go": 1, "garnish/cards/refscreens/h.go": 1},
	}
	if got := collectAdvisory(findings, "/repo"); !reflect.DeepEqual(got, want) {
		t.Errorf("collectAdvisory = %v, want %v", got, want)
	}
}

// TestAdvisoryKeyNormalisesWorktree pins the checkout-independent key form:
// an executor worktree named garnish-plan-task-* keys identically to the
// owner checkout named garnish, so one baseline holds everywhere.
func TestAdvisoryKeyNormalisesWorktree(t *testing.T) {
	t.Parallel()
	f := Finding{File: "/repo/garnish-plan-task-fb2acde5-125/pages/a.go", Rule: "gofmt", Severity: Advisory}
	if got := advisoryKey(f, "/repo"); got != "garnish/pages/a.go" {
		t.Errorf("advisoryKey worktree = %q, want %q", got, "garnish/pages/a.go")
	}
	f = Finding{File: "/repo/garnish/pages/a.go", Rule: "gofmt", Severity: Advisory}
	if got := advisoryKey(f, "/repo"); got != "garnish/pages/a.go" {
		t.Errorf("advisoryKey checkout = %q, want %q", got, "garnish/pages/a.go")
	}
}
