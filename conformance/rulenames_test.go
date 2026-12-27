package conformance

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// TestRLWeightsCoverEveryRule is the bijection the weight map lost when it
// leaned on a "*" fallback: eight rules — including every advisory heuristic
// documented as excluded from the reward — silently inherited 0.10 by being
// absent. A missing weight is now a test failure rather than a wrong number, in
// both directions: a rule with no entry, and an entry naming no rule (a rule
// renamed or deleted, its weight left behind to look meaningful).
func TestRLWeightsCoverEveryRule(t *testing.T) {
	t.Parallel()
	weights := DefaultRLWeights()

	if _, ok := weights["*"]; ok {
		t.Error(`the "*" wildcard is gone: with every rule named, a fallback can only re-hide the next omission`)
	}

	rules := AllRuleNames()
	known := map[string]bool{}
	for _, r := range rules {
		known[r] = true
		if _, ok := weights[r]; !ok {
			t.Errorf("rule %q has no weight — decide whether it belongs in the reward and say so, "+
				"even if the answer is 0.0", r)
		}
	}
	var orphans []string
	for name := range weights {
		if !known[name] {
			orphans = append(orphans, name)
		}
	}
	sort.Strings(orphans)
	for _, name := range orphans {
		t.Errorf("weight %q names no registered rule — remove it (rules: %v)", name, rules)
	}

	for name, w := range weights {
		if w < 0 || w > 1 {
			t.Errorf("weight %q = %v, outside [0,1]", name, w)
		}
	}
}

// TestRuleNamesAreDeclaredOnce keeps AllRuleNames honest against the source: a
// rule name constant that never reaches it would leave the weight bijection
// passing while the rule itself scored by omission. The static rules announce
// themselves through ruleTable(); the runtime and pagecheck names are only
// constants here, so nothing but this scan can notice a new one.
func TestRuleNamesAreDeclaredOnce(t *testing.T) {
	t.Parallel()
	known := map[string]bool{}
	for _, n := range AllRuleNames() {
		known[n] = true
	}

	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, ".", func(fi fs.FileInfo) bool {
		return !strings.HasSuffix(fi.Name(), "_test.go")
	}, 0)
	if err != nil {
		t.Fatalf("parse own source: %v", err)
	}
	for _, pkg := range pkgs {
		for path, file := range pkg.Files {
			for _, decl := range file.Decls {
				gd, ok := decl.(*ast.GenDecl)
				if !ok || gd.Tok != token.CONST {
					continue
				}
				for _, spec := range gd.Specs {
					vs, ok := spec.(*ast.ValueSpec)
					if !ok {
						continue
					}
					for i, name := range vs.Names {
						if !isRuleConstName(name.Name) || i >= len(vs.Values) {
							continue
						}
						lit, ok := vs.Values[i].(*ast.BasicLit)
						if !ok || lit.Kind != token.STRING {
							continue
						}
						value, err := strconv.Unquote(lit.Value)
						if err != nil || known[value] {
							continue
						}
						t.Errorf("%s: %s = %q is a rule name AllRuleNames() does not list — "+
							"add it to ruleTable (conformance/rules_table.go), RuntimeRuleNames or PageRuleNames",
							path, name.Name, value)
					}
				}
			}
		}
	}
}

// isRuleConstName matches the package's rule-name constant convention:
// ruleRawColor, RuleClipping, RuleScan. keywordInvariant and the like do not
// match, and neither does a bare "rule" or "Rules".
func isRuleConstName(name string) bool {
	rest, ok := strings.CutPrefix(name, "rule")
	if !ok {
		if rest, ok = strings.CutPrefix(name, "Rule"); !ok {
			return false
		}
	}
	return rest != "" && rest[0] >= 'A' && rest[0] <= 'Z'
}
