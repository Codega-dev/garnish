package conformance

import (
	"os"
	"strings"
	"testing"
)

// This file is the exploratory half of the suite's own testing. Each rule has
// unit tests for the code it is meant to flag; nothing until now drove all of
// them over source they were not written against, and nothing checked the
// package invariant the doc comment promises:
//
//	every Finding carries a non-empty Rule and a File:Line that points at the
//	offending source
//
// The corpus below is valid Go that no widget author would write on purpose —
// generics, embedded anonymous types, CRLF, a 40 KB line, a raw string full of
// things that look like violations. The assertions are about SHAPE, not
// absence: a line-oriented rule legitimately fires on a comment that mentions
// color.RGBA, and pinning "no findings here" would just freeze today's
// heuristics. What must hold is that every rule survives the input and that
// whatever it reports can be jumped to.

// pathologicalCorpus is source that is legal Go and nothing like a widget.
func pathologicalCorpus() map[string]string {
	return map[string]string{
		"doc.go": "// Package fixture is a fixture.\n//\n// **invariant:** none — see individual exported symbols.\npackage fixture\n",

		// Nothing at all.
		"empty.go": "package fixture\n",

		// Declarations with no bodies to walk.
		"decls.go": "package fixture\n\nconst K = 1\n\nvar V = K\n\ntype Alias = int\n\ntype Named int\n",

		// Type parameters and constraints: a shape the AST walks differently.
		"generics.go": `package fixture

type Number interface{ ~int | ~float64 }

// Box holds one of anything.
//
// **invariant:** the zero Box holds the zero T.
type Box[T Number] struct{ v T }

func Sum[T Number](xs []T) T {
	var total T
	for _, x := range xs {
		total += x
	}
	return total
}
`,

		// Embedded and anonymous types, plus a struct literal nested deeply
		// enough to catch a walker that recurses without a bound.
		"embedded.go": `package fixture

import "sync"

// Guarded embeds a lock.
//
// **invariant:** v is read and written under mu.
type Guarded struct {
	sync.Mutex
	v int
}

type anon = struct{ A struct{ B struct{ C struct{ D int } } } }

var deep = anon{A: struct{ B struct{ C struct{ D int } } }{}}
`,

		// Identifiers and strings outside ASCII.
		"unicode.go": "package fixture\n\n// Café is exported and pure data.\ntype Café struct{ Name string }\n\nvar Ünicode = \"naïve — “quoted” … 🙂\"\n",

		// One very long line. A rule that builds an O(n²) structure per line
		// hangs here rather than failing.
		"longline.go": "package fixture\n\nvar long = \"" + strings.Repeat("x", 40000) + "\"\n",

		// CRLF throughout: the line-oriented rules split on "\n" and would
		// otherwise carry a trailing \r into every match.
		"crlf.go": "package fixture\r\n\r\n// CRLF is pure data.\r\ntype CRLF struct{ N int }\r\n",

		// A raw string and comments that quote the very patterns the rules
		// look for. Whatever the rules decide here, they must not crash and
		// must point somewhere real.
		"lookalike.go": "package fixture\n\n// Historically this drew with color.RGBA{R: 0xFF} and render.DrawArc.\nvar doc = `\ncolor.RGBA{R: 1, G: 2, B: 3, A: 4}\nrender.DrawRoundedFilled(target, 7, 3)\nreflect.TypeOf(x)\n`\n",

		// A build constraint excludes this file from the build but not from
		// the walk, which parses every .go file it finds.
		"tagged.go": "//go:build never\n\npackage fixture\n\n// Tagged is pure data.\ntype Tagged struct{ N int }\n",
	}
}

// TestEveryRuleSurvivesPathologicalSource drives every registered rule over the
// corpus at both tiers and checks the package invariant on everything they
// report.
func TestEveryRuleSurvivesPathologicalSource(t *testing.T) {
	t.Parallel()
	for _, tier := range []Tier{Framework, Consumer} {
		tier := tier
		t.Run(tier.String(), func(t *testing.T) {
			cfg := fixtureRoot(t, tier, pathologicalCorpus())
			total := 0
			for _, rule := range Rules() {
				rule := rule
				t.Run(rule.Name, func(t *testing.T) {
					findings := runRuleSafely(t, cfg, rule)
					total += len(findings)
					for _, f := range findings {
						assertFindingInvariant(t, rule, f)
					}
				})
			}
			// A shape assertion over an empty set passes for free. The corpus
			// deliberately quotes patterns the line-oriented rules match, so
			// something must come back — if nothing does, the walk stopped
			// reaching the fixture and this test is checking nothing.
			if total == 0 {
				t.Error("no rule reported anything on the pathological corpus — the walk is not reaching it, " +
					"so the invariant checks above passed vacuously")
			}
		})
	}
}

// runRuleSafely runs one Check and turns a panic into a failure naming the
// rule, so one brittle rule does not hide the verdict on the other fourteen.
func runRuleSafely(t *testing.T, cfg Config, rule Rule) (findings []Finding) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("rule %q panicked on the pathological corpus: %v", rule.Name, r)
			findings = nil
		}
	}()
	return rule.Check(cfg)
}

// assertFindingInvariant checks the package doc's promise on one finding.
func assertFindingInvariant(t *testing.T, rule Rule, f Finding) {
	t.Helper()
	// "scan" rides on the shared walk, so any rule can emit it for a file it
	// could not read; every other finding must carry its own rule's name.
	if f.Rule != rule.Name && f.Rule != RuleScan {
		t.Errorf("rule %q stamped a finding %q", rule.Name, f.Rule)
	}
	if f.Rule != RuleScan && f.Severity != rule.Severity {
		t.Errorf("rule %q is registered %v but stamped %v on %s:%d",
			rule.Name, rule.Severity, f.Severity, f.File, f.Line)
	}
	if strings.TrimSpace(f.Message) == "" {
		t.Errorf("rule %q reported %s:%d with no message", rule.Name, f.File, f.Line)
	}
	if f.File == "" {
		t.Errorf("rule %q reported a finding with no file: %+v", rule.Name, f)
		return
	}
	if f.Line < 0 {
		t.Errorf("rule %q reported a negative line at %s: %d", rule.Name, f.File, f.Line)
	}
	// A developer has to be able to jump to it, which means the path resolves.
	if _, err := os.Stat(f.File); err != nil {
		t.Errorf("rule %q reported %s, which is not a readable path: %v", rule.Name, f.File, err)
	}
}

// TestUnparseableSourceIsReportedAsScan pins what happens at the bottom: a file
// the walk cannot parse denies every rule its evidence, so it is reported once,
// as blocking, under the scan pseudo-rule — and NOT silently skipped, which
// would let a syntax error hide a raw color from the whole suite.
func TestUnparseableSourceIsReportedAsScan(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Framework, map[string]string{
		"doc.go":    "// Package fixture is a fixture.\n//\n// **invariant:** none — see individual exported symbols.\npackage fixture\n",
		"broken.go": "package fixture\n\nfunc Broken( {\n",
	})

	got := byRule(RunAll(cfg), RuleScan)
	if len(got) == 0 {
		t.Fatal("a file that will not parse must be reported, not skipped")
	}
	for _, f := range got {
		if f.Severity != Blocking {
			t.Errorf("a scan failure must be blocking, got %v", f.Severity)
		}
		if !strings.Contains(f.Message, "parse error") {
			t.Errorf("the scan finding should say what went wrong, got %q", f.Message)
		}
		if !strings.HasSuffix(f.File, "broken.go") {
			t.Errorf("the scan finding must name the file it could not read, got %q", f.File)
		}
	}
	// The rules share one walk, so the same file is reported once per rule that
	// rides it. The count is not pinned — a rule is free to do its own walk —
	// but "reported at all" is the property that matters, and the whole point
	// is that a syntax error cannot make a file silently vanish from the suite.
	if len(got) < 2 {
		t.Errorf("scan findings = %d — an unreadable file should be reported by every rule that "+
			"lost its evidence, not by one", len(got))
	}
}

// TestRunAllIsDeterministic pins the ordering promise RunAll makes. A caller
// diffs one run against the next (mci's sweep does exactly this to decide what
// a fix changed), and map iteration inside any rule would make that diff noise.
func TestRunAllIsDeterministic(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Framework, pathologicalCorpus())
	first := RunAll(cfg)
	for i := 0; i < 3; i++ {
		next := RunAll(cfg)
		if len(next) != len(first) {
			t.Fatalf("run %d produced %d findings, the first produced %d", i+2, len(next), len(first))
		}
		for j := range first {
			if first[j] != next[j] {
				t.Fatalf("run %d differs at finding %d:\n first: %+v\n  next: %+v", i+2, j, first[j], next[j])
			}
		}
	}
}
