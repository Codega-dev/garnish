package gqlsource

import (
	"example.com/garnish/internal/testwait"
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
	var changed []string
	testwait.UntilDo(t, 5*time.Second, "both columns to be named", func() { changed = append(changed, s.Poll()...) }, func() bool {
		return len(changed) == 2
	})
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
	var polled []string
	testwait.UntilDo(t, 5*time.Second, "the failed fetch to be polled", func() { polled = s.Poll() }, func() bool {
		return len(polled) > 0
	})
	if _, st := s.Options("plugin"); st != predicate.OptionAbsent {
		t.Errorf("failed status = %v, want Absent", st)
	}
}
