package conformance

import "testing"

// TestHandComposeNonWidget_nonModuleDirsReturnNil pins the race-free path
// for an unresolvable directory set: a temp dir is outside any Go module,
// so load drops it and handComposeNonWidget must return nil without
// reading the process-wide cache — which a real-tree load (primed at
// process start, see main_test.go) may be writing concurrently. Serial on
// purpose: it must not race the parallel real-tree tests' resolver load.
func TestHandComposeNonWidget_nonModuleDirsReturnNil(t *testing.T) {
	if got := handComposeNonWidget([]string{t.TempDir()}, map[string]bool{"AddChild": true}); got != nil {
		t.Fatalf("handComposeNonWidget(non-module dir) = %v, want nil", got)
	}
}
