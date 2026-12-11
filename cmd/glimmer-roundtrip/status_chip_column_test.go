package main

import "testing"

// TestStatusChipColumnRoundTrips: the status_chip_column fixture (ValueStyle,
// ValueIcon Tone, a label-only entry, a Choice Editor and the Data section's
// Values notes) re-emits byte-identically and a designer save loses nothing.
func TestStatusChipColumnRoundTrips(t *testing.T) {
	glimmerDir = glimmerModuleDir(t)
	reg := newRegistry()
	const path = "testdata/lossless/status_chip_column.glimmer.go"
	if err := check(path, reg, false, true); err != nil {
		t.Fatalf("not byte-identical to its re-emission: %v", err)
	}
	if problems, skipped := gateCheck(path, reg); skipped != "" {
		t.Fatalf("goread refuses the fixture: %s", skipped)
	} else {
		for _, p := range problems {
			t.Errorf("a designer save loses content: %s", p)
		}
	}
}
