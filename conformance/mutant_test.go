package conformance

import (
	"testing"
)

// Mutant files (*_mut.go) are temporary defect carriers for live review
// adjudication: the defects inside them are the point, so no rule may read
// them. The control file below carries identical content under a normal name
// and must still be flagged — the skip is the suffix, not leniency.
func TestMutantFilesSkippedByAllRules(t *testing.T) {
	t.Parallel()
	body := "package w\n\nimport \"image/color\"\n\nvar C = color.RGBA{R: 0x11, G: 0x22, B: 0x33, A: 0xff}\n"
	cfg := fixtureRoot(t, Framework, map[string]string{
		"widget_mut_grey.go": body,
		"widget.go":          body,
	})
	all := RunAll(cfg)
	if got := findingsIn(all, "widget_mut_grey.go"); len(got) > 0 {
		t.Errorf("mutant file read by %d finding(s), first: %+v", len(got), got[0])
	}
	if got := byRule(findingsIn(all, "widget.go"), "raw-color"); len(got) == 0 {
		t.Error("control file widget.go was not flagged — the skip hides too much")
	}
}
