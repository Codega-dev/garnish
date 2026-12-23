package cards

import (
	"context"
	"testing"
	"time"

	"example.com/garnish/app/server/gqlsource"
	"github.com/ricochet2200/glimmer/core"
)

// The panel's live subscription runs on a context the panel owns: unmounting
// the panel ends it, so opening many tickets leaves no subscriptions behind.
func TestTicketRunsWatchStopsOnUnmount(t *testing.T) {
	got := make(chan context.Context, 4)
	old := runsWatch
	runsWatch = func(ctx context.Context, _ *gqlsource.Source) {
		got <- ctx
		<-ctx.Done()
	}
	t.Cleanup(func() { runsWatch = old })

	srv := newRunsServer(t, true, runsJSON)
	p := newTicketRunsPanel("runs", srv.URL, "", nil)
	p.watch = true
	p.SetRecordID("t-1")
	var ctx context.Context
	deadline := time.Now().Add(5 * time.Second)
	for ctx == nil {
		if time.Now().After(deadline) {
			t.Fatal("the panel never started its watch")
		}
		updateAll(p)
		select {
		case ctx = <-got:
		case <-time.After(5 * time.Millisecond):
		}
	}
	if ctx.Err() != nil {
		t.Fatal("watch context already done while the panel is mounted")
	}
	core.FireUnmount(p)
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("watch context still live after the panel was unmounted")
	}
}
