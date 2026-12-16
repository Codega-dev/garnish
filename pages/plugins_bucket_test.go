package pages

import (
	"testing"
	"time"

	"github.com/ricochet2200/glimmer/data"
)

// A week at one point a minute is ten thousand points per plugin, which took a
// small server five seconds per chart.
func TestHealthBucketSuitsTheWindow(t *testing.T) {
	now := time.Now()
	for _, c := range []struct{ span, want time.Duration }{
		{time.Hour, time.Minute},
		{24 * time.Hour, 5 * time.Minute},
		{7 * 24 * time.Hour, 15 * time.Minute},
		{30 * 24 * time.Hour, 6 * time.Hour},
		{365 * 24 * time.Hour, 24 * time.Hour},
	} {
		if got := healthBucket(data.Range{Start: now.Add(-c.span), End: now}); got != c.want {
			t.Errorf("window %v: bucket %v, want %v", c.span, got, c.want)
		}
	}
}
