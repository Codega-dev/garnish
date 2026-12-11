package gqlsource

import (
	"reflect"
	"testing"

	"github.com/ricochet2200/glimmer/inputs"
)

// TestPoll_ResultQueuedDuringPollDoesNotOverwriteOneNotYetDelivered pins that
// Poll hands its queue off whole: a result queued while Poll is delivering
// (here from a done-callback, as a synchronous fetch would; in the app from a
// fetch goroutine) goes into a fresh queue for the next Poll, never into the
// backing array Poll is still walking.
func TestPoll_ResultQueuedDuringPollDoesNotOverwriteOneNotYetDelivered(t *testing.T) {
	s := &Source{}
	var got []string
	deliver := func(name string) func(inputs.Page, error) {
		return func(inputs.Page, error) { got = append(got, name) }
	}
	s.enqueue(func(inputs.Page, error) {
		got = append(got, "a")
		s.enqueue(deliver("x"), inputs.Page{}, nil)
		s.enqueue(deliver("y"), inputs.Page{}, nil)
	}, inputs.Page{}, nil)
	s.enqueue(deliver("b"), inputs.Page{}, nil)
	s.enqueue(deliver("c"), inputs.Page{}, nil)

	s.Poll()
	if want := []string{"a", "b", "c"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("first Poll delivered %v, want %v", got, want)
	}
	got = nil
	s.Poll()
	if want := []string{"x", "y"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("second Poll delivered %v, want %v", got, want)
	}
}
