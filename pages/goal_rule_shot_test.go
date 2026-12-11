//go:build shots

package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/charts"
	"github.com/ricochet2200/glimmer/data"
)

// TestGoalRuleShotBindsTimeField requires the goal-rule shot to bind its x
// as a time field of 2026 dates: Unix-second floats render as Jan 1970.
func TestGoalRuleShotBindsTimeField(t *testing.T) {
	w, ok := GoalRuleShot().(*charts.Chart)
	if !ok {
		t.Fatal("GoalRuleShot did not return a *charts.Chart")
	}
	frames := w.Frames()
	if len(frames) == 0 {
		t.Fatal("goal-rule chart has no frames")
	}
	f, ok := frames[0].Field("time")
	if !ok {
		t.Fatal(`goal-rule frame has no "time" field`)
	}
	if f.Kind != data.KindTime {
		t.Fatalf("time field kind = %v, want time", f.Kind)
	}
	if len(f.Times) == 0 {
		t.Fatal("time field has no values")
	}
	if y := f.Times[0].Year(); y != 2026 {
		t.Fatalf("first time value year = %d, want 2026", y)
	}
}
