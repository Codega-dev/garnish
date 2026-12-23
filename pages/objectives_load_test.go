package pages

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/server/gqlsource"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// objectivesRows renders rows [from, to) of the fake objectives table as the
// GraphQL list reply.
func objectivesRows(from, to int) string {
	var rows []string
	for i := from; i < to; i++ {
		rows = append(rows, fmt.Sprintf(`{"id":"o%03d","title":"Objective %03d","state":{"name":"active"}}`, i, i))
	}
	return `{"data":{"objectives":[` + strings.Join(rows, ",") + `]}}`
}

// objectivesPump drives the page's host the way the window does, one frame
// per call, until cond holds or the deadline passes.
func objectivesPump(t *testing.T, page *Objectives, what string, cond func() bool) {
	t.Helper()
	host := page.cardsHost()
	deadline := time.Now().Add(10 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		host.Update()
		time.Sleep(2 * time.Millisecond)
	}
}

// TestObjectivesShowsLoadError: a failed load shows the declared error state
// and not the empty state, Retry loads again, and a successful load hides the
// error.
func TestObjectivesShowsLoadError(t *testing.T) {
	var fail atomic.Bool
	fail.Store(true)
	gql := newFakeGQL(t, func(gqlReq) string {
		if fail.Load() {
			return `{"errors":[{"message":"boom"}]}`
		}
		return objectivesRows(0, 2)
	})
	seedTestSettings(t, appsettings.Settings{ServerURL: gql.srv.URL + "/query", APIKey: "viewer-token"})
	page := unmountAtEnd(t, NewObjectives())
	page.watch = func(ctx context.Context, _ *gqlsource.Source) { <-ctx.Done() }

	errBox, _ := core.FindByID(page, "ObjectivesError").(*inputs.Container)
	empty, _ := core.FindByID(page, "ObjectivesEmpty").(*inputs.Card)
	retry, _ := core.FindByID(page, "ObjectivesRetry").(*inputs.Button)
	if errBox == nil || empty == nil || retry == nil {
		t.Fatal("error state, empty state or Retry button missing from Build")
	}
	if errBox.IsVisible() || empty.IsVisible() {
		t.Fatal("error or empty state visible before any load finished")
	}

	core.FireAppear(page)
	if empty.IsVisible() {
		t.Fatal("empty state visible while the first load is in flight")
	}
	objectivesPump(t, page, "the error state", errBox.IsVisible)
	if empty.IsVisible() {
		t.Error("empty state visible after a failed load")
	}
	if page.cardsHost().IsVisible() {
		t.Error("card host visible after a failed load")
	}

	fail.Store(false)
	before := gql.count()
	retry.TriggerClick()
	objectivesPump(t, page, "two cards after Retry", func() bool { return len(page.cardsHost().Children()) == 2 })
	if gql.count() <= before {
		t.Error("Retry did not query the server again")
	}
	if errBox.IsVisible() {
		t.Error("error state still visible after a successful load")
	}
	if empty.IsVisible() {
		t.Error("empty state visible with two cards")
	}
}

// TestObjectivesLoadsEveryPageAndFollowsChanges: 250 objectives arrive over
// three pages of 100, a change event refreshes the cards, and unmounting
// cancels the watch context and stops polling.
func TestObjectivesLoadsEveryPageAndFollowsChanges(t *testing.T) {
	var total atomic.Int64
	total.Store(250)
	var mu sync.Mutex
	var offsets []int
	gql := newFakeGQL(t, func(r gqlReq) string {
		if lim, _ := r.Variables["limit"].(float64); lim != objectivesPageSize || !strings.Contains(r.Query, "objectives") {
			return `{"data":{}}`
		}
		off, _ := r.Variables["offset"].(float64)
		mu.Lock()
		offsets = append(offsets, int(off))
		mu.Unlock()
		to := int(off) + objectivesPageSize
		if n := int(total.Load()); to > n {
			to = n
		}
		if int(off) >= to {
			return objectivesRows(0, 0)
		}
		return objectivesRows(int(off), to)
	})
	seedTestSettings(t, appsettings.Settings{ServerURL: gql.srv.URL + "/query", APIKey: "viewer-token"})
	page := NewObjectives()
	unmounted := false
	t.Cleanup(func() {
		if !unmounted {
			core.FireUnmount(page)
		}
	})

	type started struct {
		ctx context.Context
		src *gqlsource.Source
	}
	watching := make(chan started, 1)
	page.watch = func(ctx context.Context, src *gqlsource.Source) {
		watching <- started{ctx, src}
		<-ctx.Done()
	}
	host := page.cardsHost()
	cards := func() int { return len(host.Children()) }

	core.FireAppear(page)
	objectivesPump(t, page, "250 cards", func() bool { return cards() == 250 })
	mu.Lock()
	got := append([]int(nil), offsets...)
	mu.Unlock()
	if len(got) != 3 || got[0] != 0 || got[1] != 100 || got[2] != 200 {
		t.Fatalf("page offsets requested = %v, want [0 100 200]", got)
	}
	var w started
	select {
	case w = <-watching:
	case <-time.After(5 * time.Second):
		t.Fatal("the watch never started")
	}
	if w.ctx.Err() != nil {
		t.Fatal("watch context cancelled while the page is mounted")
	}

	// A burst of changes refreshes once and picks up the new row.
	total.Store(251)
	for i := 0; i < 5; i++ {
		w.src.Changes().Publish(inputs.Change{Kind: inputs.ChangeReload})
	}
	objectivesPump(t, page, "251 cards after a change", func() bool { return cards() == 251 })
	mu.Lock()
	n := len(offsets)
	mu.Unlock()
	// 3 pages for the first load, 3 for the refresh; the burst added no more.
	time.Sleep(50 * time.Millisecond)
	host.Update()
	mu.Lock()
	after := len(offsets)
	mu.Unlock()
	if n != 6 || after != 6 {
		t.Errorf("page requests after one change burst = %d then %d, want 6 (one refresh)", n, after)
	}

	core.FireUnmount(page)
	unmounted = true
	select {
	case <-w.ctx.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("watch context not cancelled after unmount")
	}
	if host.OnUpdate != nil {
		t.Error("host still polls after unmount")
	}
	w.src.Changes().Publish(inputs.Change{Kind: inputs.ChangeReload})
	host.Update()
	time.Sleep(50 * time.Millisecond)
	mu.Lock()
	final := len(offsets)
	mu.Unlock()
	if final != 6 {
		t.Errorf("a change after unmount fetched again: %d requests, want 6", final)
	}
}
