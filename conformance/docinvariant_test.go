package conformance

import (
	"path/filepath"
	"strings"
	"testing"
)

// docGoWithInvariant is a well-formed package doc, so a fixture that is testing
// the type half is not also failing the package half.
const docGoWithInvariant = `// Package fixture is a fixture.
//
// **invariant:** nothing escapes.
package fixture
`

func TestDocInvariant_StatefulTypesNeedOne(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Framework, map[string]string{
		"doc.go": docGoWithInvariant,
		"types.go": `package fixture

// Hidden holds state a caller cannot see.
type Hidden struct {
	Name string
	seq  int
}

// Embeds carries someone else's state along with it.
type Embeds struct {
	Hidden
}

// Behaviour is an interface.
type Behaviour interface{ Do() }

// Plain is pure data.
type Plain struct {
	Name string
	Size int
}

// Sound holds state and says what is true of it.
//
// **invariant:** seq only ever increases.
type Sound struct {
	Name string
	seq  int
}

// unexportedStateful is not part of the API.
type unexportedStateful struct{ seq int }
`,
	})

	got := byRule(CheckDocInvariants(cfg), ruleDocInvariant)
	flagged := map[string]bool{}
	for _, f := range got {
		for _, name := range []string{"Hidden", "Embeds", "Behaviour", "Plain", "Sound", "unexportedStateful"} {
			if strings.Contains(f.Message, " "+name+" ") {
				flagged[name] = true
			}
		}
		if f.Severity != Blocking {
			t.Errorf("doc-invariant must be blocking, got %v", f.Severity)
		}
		if f.Line == 0 {
			t.Errorf("finding must point at the type declaration: %+v", f)
		}
	}
	for _, want := range []string{"Hidden", "Embeds", "Behaviour"} {
		if !flagged[want] {
			t.Errorf("%s is stateful and undocumented — it must be flagged; got %v", want, got)
		}
	}
	for _, unwanted := range []string{"Plain", "Sound", "unexportedStateful"} {
		if flagged[unwanted] {
			t.Errorf("%s must not be flagged; got %v", unwanted, got)
		}
	}
	if len(got) != 3 {
		t.Errorf("findings = %d, want exactly the three stateful undocumented types: %v", len(got), got)
	}
}

func TestDocInvariant_PackageComment(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		docGo  string
		wantHi bool
	}{
		{"missing keyword", "// Package fixture is a fixture.\npackage fixture\n", true},
		{"has keyword", docGoWithInvariant, false},
		{
			// The escape phrase contains the keyword, so it passes by
			// construction — saying "none" is a decision, an empty doc is not.
			"escape phrase",
			"// Package fixture is a fixture.\n//\n// **invariant:** none — see individual exported symbols.\npackage fixture\n",
			false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := fixtureRoot(t, Framework, map[string]string{"doc.go": tc.docGo})
			got := findingsIn(byRule(CheckDocInvariants(cfg), ruleDocInvariant), "doc.go")
			if tc.wantHi && len(got) == 0 {
				t.Errorf("a package comment without %s must be flagged", keywordInvariant)
			}
			if !tc.wantHi && len(got) != 0 {
				t.Errorf("unexpected findings: %v", got)
			}
		})
	}
}

func TestDocInvariant_MissingDocGoIsFlagged(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Framework, map[string]string{
		"widget.go": "package fixture\n\n// Thing is stateful.\n//\n// **invariant:** always.\ntype Thing struct{ n int }\n",
	})
	got := byRule(CheckDocInvariants(cfg), ruleDocInvariant)
	if len(got) != 1 || !strings.Contains(got[0].Message, "no doc.go") {
		t.Fatalf("a package with no doc.go must be flagged once, got %v", got)
	}
	// The finding has to land on a real file, or a developer cannot jump to it.
	if filepath.Base(got[0].File) != "widget.go" {
		t.Errorf("finding should point at a file of the package, got %q", got[0].File)
	}
}

// The rule is Framework-tier: garnish's own packages compose glimmer widgets
// rather than define its contracts, and glimmer's TestDocConformance still
// guards the glimmer packages garnish never scans.
func TestDocInvariant_ConsumerTierIsNotScanned(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		"widget.go": "package fixture\n\n// Thing is stateful and undocumented.\ntype Thing struct{ n int }\n",
	}
	if got := byRule(CheckDocInvariants(fixtureRoot(t, Consumer, files)), ruleDocInvariant); len(got) != 0 {
		t.Errorf("consumer-tier source must not be scanned, got %v", got)
	}
	if got := byRule(CheckDocInvariants(fixtureRoot(t, Framework, files)), ruleDocInvariant); len(got) == 0 {
		t.Error("the same source at framework tier must be flagged (otherwise this test proves nothing)")
	}
}

func TestDocInvariant_ExemptionSuppressesAFile(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Framework, map[string]string{
		"doc.go":    docGoWithInvariant,
		"legacy.go": "package fixture\n\n// Thing is stateful and undocumented.\ntype Thing struct{ n int }\n",
	})
	if got := byRule(CheckDocInvariants(cfg), ruleDocInvariant); len(got) != 1 {
		t.Fatalf("want the one undocumented type, got %v", got)
	}
	cfg.Exemptions = map[string][]string{ruleDocInvariant: {"legacy.go"}}
	if got := byRule(CheckDocInvariants(cfg), ruleDocInvariant); len(got) != 0 {
		t.Errorf("an exempted file must be skipped, got %v", got)
	}
}
