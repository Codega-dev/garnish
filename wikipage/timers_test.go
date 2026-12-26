package wikipage

import (
	"testing"
	"time"
)

// after(0, fn) runs on the next Update; after(time.Hour, fn) does not run
// then, and a timer runs exactly once.
func TestAfterTimers(t *testing.T) {
	r := open(t, setup{})
	var zero, hour int
	r.p.after(0, func() { zero++ })
	r.p.after(time.Hour, func() { hour++ })
	r.frame()
	if zero != 1 {
		t.Fatalf("zero-wait timer ran %d times after one Update, want 1", zero)
	}
	if hour != 0 {
		t.Fatalf("hour-wait timer ran %d times after one Update, want 0", hour)
	}
	r.frame()
	if zero != 1 {
		t.Fatalf("zero-wait timer ran %d times after a second Update, want 1", zero)
	}
	if hour != 0 {
		t.Fatalf("hour-wait timer ran %d times after a second Update, want 0", hour)
	}
}
