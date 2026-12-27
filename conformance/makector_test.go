package conformance

import (
	"testing"
)

func TestCheckMakeConstructor(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Framework, map[string]string{
		"bad.go":     "package w\n\nfunc MakeChip() *Chip { return nil }\n\ntype Chip struct{}\n",
		"lower.go":   "package w\n\nfunc makeRow() {}\n",
		"method.go":  "package w\n\ntype C struct{}\n\nfunc (c *C) MakeThing() {}\n",
		"maker.go":   "package w\n\nfunc Maker() {}\n",
		"new.go":     "package w\n\nfunc NewChip(id string) *Chip { return nil }\n\ntype Chip struct{}\n",
		"ignore.go":  "package w\n\n// conformance:ignore make-constructor -- a fixture exception\nfunc MakeIgnored() {}\n",
		"trail.go":   "package w\n\nfunc MakeTrailing() {} // conformance:ignore make-constructor -- a fixture exception\n",
		"exempt.go":  "package w\n\nfunc MakeExempt() {}\n",
		"generic.go": "package w\n\nfunc MakeBox[T any]() *T { return nil }\n",
	})
	cfg.Exemptions = map[string][]string{ruleMakeConstructor: {"exempt.go"}}

	got := CheckMakeConstructor(cfg)
	if n := len(byRule(findingsIn(got, "bad.go"), ruleMakeConstructor)); n != 1 {
		t.Errorf("bad.go: want 1 make-constructor finding, got %d: %+v", n, got)
	}
	if n := len(byRule(findingsIn(got, "generic.go"), ruleMakeConstructor)); n != 1 {
		t.Errorf("generic.go: a generic Make* constructor must flag too, got %d: %+v", n, got)
	}
	for _, name := range []string{"lower.go", "method.go", "maker.go", "new.go", "ignore.go", "trail.go", "exempt.go"} {
		if n := len(findingsIn(got, name)); n != 0 {
			t.Errorf("%s: want 0, got %d: %+v", name, n, findingsIn(got, name))
		}
	}
	if len(got) > 0 && got[0].Severity != Blocking {
		t.Errorf("make-constructor findings must be Blocking, got %v", got[0].Severity)
	}

	for _, r := range Rules() {
		if r.Name != ruleMakeConstructor {
			continue
		}
		if r.Severity != Blocking {
			t.Errorf("make-constructor registered %v, want Blocking", r.Severity)
		}
		if r.RLWeight != 0.10 {
			t.Errorf("make-constructor RLWeight = %v, want 0.10", r.RLWeight)
		}
	}
}

// TestMakeConstructorMutantsSkipped mirrors TestMutantFilesSkippedByAllRules:
// the defect carrier (*_mut*.go) is never read, while identical content under
// a normal name is flagged.
func TestMakeConstructorMutantsSkipped(t *testing.T) {
	t.Parallel()
	body := "package w\n\nfunc MakeChip() *Chip { return nil }\n\ntype Chip struct{}\n"
	cfg := fixtureRoot(t, Framework, map[string]string{
		"chip_mut_grey.go": body,
		"chip.go":          body,
	})
	all := RunAll(cfg)
	if got := findingsIn(all, "chip_mut_grey.go"); len(got) > 0 {
		t.Errorf("mutant file read by %d finding(s), first: %+v", len(got), got[0])
	}
	if got := byRule(findingsIn(all, "chip.go"), ruleMakeConstructor); len(got) == 0 {
		t.Error("control file chip.go was not flagged — the skip hides too much")
	}
}
