package pages

import (
	"context"
	"testing"
	"time"

	"example.com/garnish/app/server/gqlsource"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// Each roster watch runs on a context the page owns: a rebind cancels the
// previous watch, and unmounting the page cancels the last, for both the
// headless and the stamped roster feeds.
func TestPluginWatchesStopOnUnmount(t *testing.T) {
	got := make(chan context.Context, 8)
	old := pluginsWatch
	pluginsWatch = func(ctx context.Context, _ *gqlsource.Source) {
		got <- ctx
		<-ctx.Done()
	}
	t.Cleanup(func() { pluginsWatch = old })
	next := func() context.Context {
		t.Helper()
		select {
		case ctx := <-got:
			return ctx
		case <-time.After(5 * time.Second):
			t.Fatal("no watch started")
			return nil
		}
	}
	done := func(ctx context.Context) bool {
		select {
		case <-ctx.Done():
			return true
		case <-time.After(time.Second):
			return false
		}
	}

	p := NewPlugins()
	p.bindRosterHeadless(false, false)
	first := next()
	if first.Err() != nil {
		t.Fatal("watch context done while the page is mounted")
	}
	p.bindRosterSource(inputs.NewContainer("roster-test"), false, false)
	second := next()
	if !done(first) {
		t.Error("rebinding left the previous watch running")
	}
	if second.Err() != nil {
		t.Fatal("the new watch's context is already done")
	}
	core.FireUnmount(p)
	if !done(second) {
		t.Error("watch context still live after the page was unmounted")
	}
}
