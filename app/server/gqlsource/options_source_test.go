package gqlsource

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/ricochet2200/glimmer/predicate"
)

// Unknown columns read Absent and Poll is empty: an unstarted source is
// free text everywhere.
func TestDistinctOptionSource_UnstartedIsAbsent(t *testing.T) {
	s := NewDistinctOptionSource("", "", nil, "pluginHealth", []string{"plugin"})
	if _, st := s.Options("plugin"); st != predicate.OptionAbsent {
		t.Errorf("unstarted status = %v, want Absent", st)
	}
	if _, st := s.Options("nope"); st != predicate.OptionAbsent {
		t.Errorf("unknown column status = %v, want Absent", st)
	}
	if got := s.Poll(); len(got) != 0 {
		t.Errorf("unstarted poll = %v, want empty", got)
	}
}

// Start warms every column through GroupedBy: Warming while in flight,
// Ready with value==label options on arrival, named by Poll exactly once.
func TestDistinctOptionSource_StartWarmsThenReady(t *testing.T) {
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		if !strings.Contains(req.Query, "pluginHealthGroupedBy") {
			return `{"errors":[{"message":"unexpected query"}]}`, 200
		}
		return `{"data":{"pluginHealthGroupedBy":[{"key":{"plugin":"git"}},{"key":{"plugin":"wiki"}}]}}`, 200
	})
	s := NewDistinctOptionSource(srv.URL, "", nil, "pluginHealth", []string{"plugin", "metric"})
	s.Start()
	s.Start() // second Start is a no-op, not a second fetch wave
	if _, st := s.Options("plugin"); st != predicate.OptionWarming {
		t.Fatalf("warming status = %v, want Warming", st)
	}
	deadline := time.Now().Add(5 * time.Second)
	var changed []string
	for time.Now().Before(deadline) {
		if changed = s.Poll(); len(changed) == 2 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(changed) != 2 {
		t.Fatalf("poll = %v, want both columns named", changed)
	}
	opts, st := s.Options("plugin")
	if st != predicate.OptionReady {
		t.Fatalf("ready status = %v, want Ready", st)
	}
	if len(opts) != 2 || opts[0] != (predicate.Option{Value: "git", Label: "git"}) {
		t.Errorf("opts = %+v, want value==label options", opts)
	}
	if got := s.Poll(); len(got) != 0 {
		t.Errorf("second poll = %v, want drained", got)
	}
}

// A failed fetch reads Absent: the column stays free text, and the load
// never errors the wizard.
func TestDistinctOptionSource_ErrorFallsBackToFreeText(t *testing.T) {
	srv := gqlServer(t, func(_ *http.Request, _ gqlRequest) (string, int) {
		return `{"errors":[{"message":"boom"}]}`, 200
	})
	s := NewDistinctOptionSource(srv.URL, "", nil, "pluginHealth", []string{"plugin"})
	s.Start()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if len(s.Poll()) > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, st := s.Options("plugin"); st != predicate.OptionAbsent {
		t.Errorf("failed status = %v, want Absent", st)
	}
}
