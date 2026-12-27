package conformance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestSuppressionNamesItsRule pins the strict directive form:
//
//	// conformance:ignore <rule>[,<rule>...] -- <reason>
//
// Only the names before the separator are rule names, so a rule named only in
// the reason silences nothing; `all` is no longer a rule name; and a name the
// suite does not know is a finding (a typo suppresses nothing while reading as
// though it does).
func TestSuppressionNamesItsRule(t *testing.T) {
	t.Parallel()
	t.Run("a rule named only in the reason does not suppress", func(t *testing.T) {
		text := `// conformance:ignore raw-type -- the magic-geometry margin is deliberate`
		if !mentionsRule(text, "raw-type") {
			t.Errorf("the named rule must still suppress: %q", text)
		}
		if mentionsRule(text, "magic-geometry") {
			t.Errorf("a rule named only in the reason must not suppress: %q", text)
		}
	})

	t.Run("all is not a rule", func(t *testing.T) {
		for _, text := range []string{
			`// conformance:ignore all -- everything here is deliberate`,
			`// conformance:ignore all`,
			`// conformance:ignore raw-type,all -- several rules`,
		} {
			if mentionsRule(text, "raw-type") && !strings.Contains(text, "raw-type") {
				t.Errorf("%q: only a named rule may suppress", text)
			}
			if mentionsRule(text, "magic-geometry") {
				t.Errorf("%q: all must not suppress magic-geometry", text)
			}
		}
		if mentionsRule(`// conformance:ignore all -- everything`, "raw-type") {
			t.Errorf("all must not suppress raw-type")
		}
	})

	t.Run("several rules are named before the separator", func(t *testing.T) {
		text := `// conformance:ignore wire-config,raw-type -- both fire on this line`
		if s, ok := parseSuppression(text); !ok || len(s.Rules) != 2 || s.Rules[0] != "wire-config" || s.Rules[1] != "raw-type" {
			t.Fatalf("parseSuppression(%q) = %+v, %v; want rules [wire-config raw-type]", text, s, ok)
		}
		if s, _ := parseSuppression(text); s.Reason != "both fire on this line" {
			t.Errorf("reason = %q, want %q", s.Reason, "both fire on this line")
		}
	})

	t.Run("an unknown rule name is a finding", func(t *testing.T) {
		cfg := fixtureRoot(t, Framework, map[string]string{
			"typo.go":  "package w\n\n// conformance:ignore raw-typ -- a typo silences nothing\nvar x = 1\n",
			"known.go": "package w\n\n// conformance:ignore raw-type -- a real rule\nvar y = 2\n",
		})
		got := findingsIn(CheckSuppressionReason(cfg), "typo.go")
		if len(got) != 1 {
			t.Fatalf("want 1 finding for the unknown rule name, got %d: %+v", len(got), got)
		}
		if !strings.Contains(got[0].Message, `"raw-typ"`) || !strings.Contains(got[0].Message, "raw-type") {
			t.Errorf("the finding must name the unknown rule and suggest the closest one, got %q", got[0].Message)
		}
		if n := len(findingsIn(CheckSuppressionReason(cfg), "known.go")); n != 0 {
			t.Errorf("a known rule with a reason must pass, got %d findings", n)
		}
	})

	t.Run("a missing reason is a finding in garnish", func(t *testing.T) {
		cfg := fixtureRoot(t, Consumer, map[string]string{
			"old.go":  "package w\n\n// conformance:ignore raw-type\nvar x = 1\n",
			"bare.go": "package w\n\n// conformance:ignore raw-type --\nvar y = 2\n",
			"ok.go":   "package w\n\n// conformance:ignore raw-type -- a real reason\nvar z = 3\n",
		})
		got := CheckSuppressionReason(cfg)
		if n := len(findingsIn(got, "old.go")); n != 1 {
			t.Errorf("old form in garnish: want 1 finding, got %d: %+v", n, findingsIn(got, "old.go"))
		}
		if n := len(findingsIn(got, "bare.go")); n != 1 {
			t.Errorf("empty reason: want 1 finding, got %d: %+v", n, findingsIn(got, "bare.go"))
		}
		if n := len(findingsIn(got, "ok.go")); n != 0 {
			t.Errorf("new form with a reason: want no finding, got %+v", findingsIn(got, "ok.go"))
		}
	})

	t.Run("the old form is accepted in glimmer only", func(t *testing.T) {
		cfg := fixtureRoot(t, Framework, map[string]string{
			"old.go": "package w\n\n// conformance:ignore custom-spacing hairline by design\nvar x = 1\n",
		})
		cfg.Roots[0].Repo = "glimmer"
		if got := CheckSuppressionReason(cfg); len(got) != 0 {
			t.Errorf("glimmer's old form is accepted until glimmer's change lands, got %+v", got)
		}
	})
}

// TestIgnoreDirectiveBudget pins the suppression count: garnish source carries
// at most ignoreBudget directives per rule, the count right after Epic 1134.1
// rewrote every directive. A rule counted over its budget fails (fix the
// finding or lower another suppression first); a rule counted under it is a
// note to lower the budget. A budget key naming no rule fails too, so a renamed
// rule cannot leave a ceiling behind that caps nothing.
func TestIgnoreDirectiveBudget(t *testing.T) {
	t.Parallel()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	garnishRoot := filepath.Dir(cwd) // .../garnish/conformance -> .../garnish
	cfg := DefaultConfig(filepath.Join(garnishRoot, "..", "glimmer"), garnishRoot)

	known := map[string]bool{}
	for _, n := range AllRuleNames() {
		known[n] = true
	}
	for rule := range ignoreBudget {
		if !known[rule] {
			t.Errorf("ignoreBudget names rule %q, which no rule declares — remove the entry", rule)
		}
	}

	counts := countIgnoreDirectives(cfg, "garnish")
	for rule, n := range counts {
		budget, capped := ignoreBudget[rule]
		if !capped {
			t.Errorf("%s: %d ignore directive(s) for a rule with no budget entry — add one pinning the count", rule, n)
			continue
		}
		if n > budget {
			t.Errorf("%s: %d ignore directive(s), budget %d — fix the finding instead of suppressing it", rule, n, budget)
		} else if n < budget {
			t.Errorf("%s: %d ignore directive(s), budget %d — lower the budget to %d", rule, n, budget, n)
		}
	}

	t.Run("a directive past the budget is a finding", func(t *testing.T) {
		saved := ignoreBudget
		t.Cleanup(func() { ignoreBudget = saved })
		ignoreBudget = map[string]int{ruleRawType: 1}
		cfg := fixtureRoot(t, Consumer, map[string]string{
			"capped.go": "package w\n\n// conformance:ignore raw-type -- first\nvar a = 1\n" +
				"// conformance:ignore raw-type -- second, over budget\nvar b = 2\n",
		})
		cfg.Roots[0].Repo = "garnish" // the budget counts garnish source
		got := byRule(CheckIgnoreBudget(cfg), ruleIgnoreBudget)
		if len(got) != 1 {
			t.Fatalf("want 1 over-budget finding, got %d: %+v", len(got), got)
		}
		if got[0].Line != 5 {
			t.Errorf("the finding must point at the second directive (line 5), got line %d", got[0].Line)
		}
	})
}
