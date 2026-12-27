package conformance

import (
	"strings"
	"testing"
)

// exemptedFixture is a Framework-tier fixture with one file that trips
// doc-invariant (an exported stateful type with no invariant line) and one that
// does not. doc-invariant is used rather than a line-oriented rule because its
// trigger is unambiguous: the keyword is either in the doc comment or it isn't.
func exemptedFixture(t *testing.T, offenderIsFixed bool) Config {
	t.Helper()
	offender := "package fixture\n\n// Thing is stateful and says nothing about itself.\ntype Thing struct{ n int }\n"
	if offenderIsFixed {
		offender = "package fixture\n\n// Thing is stateful.\n//\n// **invariant:** n only grows.\ntype Thing struct{ n int }\n"
	}
	return fixtureRoot(t, Framework, map[string]string{
		"doc.go":    docGoWithInvariant,
		"legacy.go": offender,
	})
}

func TestStaleExemptions_LiveEntryIsKept(t *testing.T) {
	t.Parallel()
	cfg := exemptedFixture(t, false)
	cfg.Exemptions = map[string][]string{ruleDocInvariant: {"legacy.go"}}

	if got := StaleExemptions(cfg); len(got) != 0 {
		t.Errorf("an exemption that still suppresses a finding must be kept, got %v", got)
	}
}

func TestStaleExemptions_FixedFileIsReported(t *testing.T) {
	t.Parallel()
	cfg := exemptedFixture(t, true)
	cfg.Exemptions = map[string][]string{ruleDocInvariant: {"legacy.go"}}

	got := StaleExemptions(cfg)
	if len(got) != 1 {
		t.Fatalf("a file that now passes must be reported once, got %v", got)
	}
	if !strings.Contains(got[0], "legacy.go") || !strings.Contains(got[0], ruleDocInvariant) {
		t.Errorf("the report must name the rule and the entry, got %q", got[0])
	}
}

func TestStaleExemptions_MissingPathIsReported(t *testing.T) {
	t.Parallel()
	cfg := exemptedFixture(t, false)
	cfg.Exemptions = map[string][]string{ruleDocInvariant: {"legacy.go", "deleted.go"}}

	got := StaleExemptions(cfg)
	if len(got) != 1 {
		t.Fatalf("want exactly the vanished path reported, got %v", got)
	}
	if !strings.Contains(got[0], "deleted.go") || !strings.Contains(got[0], "no longer exists") {
		t.Errorf("the report must say the file is gone, got %q", got[0])
	}
}

// A missing path is reported instead of, not as well as, "the rule no longer
// fires" — a file that does not exist trivially produces no finding, and saying
// both would make the real reason harder to read.
func TestStaleExemptions_MissingPathIsNotAlsoReportedAsPassing(t *testing.T) {
	t.Parallel()
	cfg := exemptedFixture(t, false)
	cfg.Exemptions = map[string][]string{ruleDocInvariant: {"deleted.go"}}

	got := StaleExemptions(cfg)
	if len(got) != 1 {
		t.Fatalf("want one report, got %v", got)
	}
	if strings.Contains(got[0], "no longer fires") {
		t.Errorf("a vanished file should be reported as vanished, not as fixed: %q", got[0])
	}
}

// Keys that are not file paths — a widget Name, or child-host-contract's
// "<pkg dir>#<Type>" — must not be tested against the filesystem, or every one
// of them would report as a missing file.
func TestStaleExemptions_NonPathKeysAreNotStatted(t *testing.T) {
	t.Parallel()
	cfg := exemptedFixture(t, false)
	for _, key := range []string{"Spacer", "inputs#Dialog"} {
		if msg := missingPath(cfg, ruleDocInvariant, key); msg != "" {
			t.Errorf("key %q is not a path and must be left to its own check, got %q", key, msg)
		}
	}
	if msg := missingPath(cfg, ruleDocInvariant, "nowhere/at/all.go"); msg == "" {
		t.Error("a path key that does not exist must still be reported (otherwise this test proves nothing)")
	}
}

// WithoutOneExemption hands out a config, not a view onto this one: the hygiene
// check calls it once per entry against the same cfg, so a version that mutated
// in place would drop every entry it had already tested and credit the rest
// with each other's findings.
func TestWithoutOneExemption_DoesNotMutateTheOriginal(t *testing.T) {
	t.Parallel()
	cfg := Config{Exemptions: map[string][]string{
		ruleRawColor:     {"a.go", "b.go"},
		ruleDocInvariant: {"c.go"},
	}}

	next := cfg.WithoutOneExemption(ruleRawColor, "a.go")

	if got := cfg.Exemptions[ruleRawColor]; len(got) != 2 {
		t.Errorf("the receiver's list was mutated: %v", got)
	}
	if !cfg.exempt(ruleRawColor, "a.go") {
		t.Error("the receiver no longer exempts a.go")
	}
	if next.exempt(ruleRawColor, "a.go") {
		t.Error("the copy still exempts the dropped key")
	}
	if !next.exempt(ruleRawColor, "b.go") || !next.exempt(ruleDocInvariant, "c.go") {
		t.Error("the copy dropped more than the one key it was asked to")
	}
}

func TestWithoutExemptions_ExcusesNothing(t *testing.T) {
	t.Parallel()
	cfg := Config{Exemptions: map[string][]string{ruleRawColor: {"a.go"}}}
	if cfg.WithoutExemptions().exempt(ruleRawColor, "a.go") {
		t.Error("WithoutExemptions must excuse nothing")
	}
	if !cfg.exempt(ruleRawColor, "a.go") {
		t.Error("WithoutExemptions must not mutate the receiver")
	}
}

// TestDefaultExemptionKeysHaveTheRightShape is the cheap structural half of the
// hygiene check — it runs under -short, where the leave-one-out sweep does not.
//
// It is the class of error that put "Table" and "List" on the clipping list:
// those are Tree *variants*, never catalog entries, so the two entries excused
// nothing for as long as they sat there. A widget Name in a path-keyed list, or
// a path in a Name-keyed list, is the same mistake in the other direction.
func TestDefaultExemptionKeysHaveTheRightShape(t *testing.T) {
	t.Parallel()
	nameKeyed := map[string]bool{}
	for _, r := range NameKeyedRules() {
		nameKeyed[r] = true
	}
	for rule, keys := range defaultExemptions() {
		for _, key := range keys {
			switch {
			case nameKeyed[rule]:
				if strings.ContainsAny(key, "/\\") || strings.HasSuffix(key, ".go") {
					t.Errorf("%s is keyed by widget Name, but %q is a path", rule, key)
				}
			case rule == ruleChildHost:
				if !strings.Contains(key, "#") {
					t.Errorf("%s is keyed by \"<pkg dir>#<Type>\", got %q", rule, key)
				}
			default:
				if !strings.HasSuffix(key, ".go") {
					t.Errorf("%s is keyed by repo-relative path, but %q is not a .go file", rule, key)
				}
				if strings.Contains(key, "\\") {
					t.Errorf("%s key %q uses a backslash — exemption keys are forward-slash form", rule, key)
				}
			}
		}
	}
}
