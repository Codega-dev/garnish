package gqlsource

import (
	"context"
	"example.com/garnish/internal/testwait"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// recordWaits swaps optionFetchWait for one that returns at once and records
// each requested wait, so a test sees the backoff without sleeping through it.
func recordWaits(t *testing.T) *[]time.Duration {
	t.Helper()
	var mu sync.Mutex
	waits := []time.Duration{}
	prev := optionFetchWait
	optionFetchWait = func(ctx context.Context, d time.Duration) bool {
		mu.Lock()
		waits = append(waits, d)
		mu.Unlock()
		return ctx.Err() == nil
	}
	t.Cleanup(func() { optionFetchWait = prev })
	return &waits
}

// distinctOK is a GroupedBy answer with one value.
const distinctOK = `{"data":{"usersGroupedBy":[{"key":{"status":"open"}}]}}`

// A 429 is waited out for the server's Retry-After and the fetch is tried
// again, so the picker gets its options instead of staying free text. A 429
// without the header falls back to doubling waits. This is the garnish
// startup case: dozens of option fetches 429'd and each column was left
// empty for the whole session.
func TestOptionFetch_RetriesRateLimitHonouringRetryAfter(t *testing.T) {
	waits := recordWaits(t)
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		switch calls.Add(1) {
		case 1:
			w.Header().Set("Retry-After", "3")
			http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
		case 2, 3:
			http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
		default:
			_, _ = w.Write([]byte(distinctOK))
		}
	}))
	defer srv.Close()

	o := NewColumnOptions(srv.URL, "", nil, map[int]ColumnOptionSpec{
		0: {Kind: OptionsDistinct, Table: "users", Field: "status"},
	})
	o.Prefetch(context.Background())

	if got := o.For(0); len(got) != 1 || got[0].Value != "open" {
		t.Fatalf("For(0) = %+v, want [open] after the 429s were waited out", got)
	}
	want := []time.Duration{3 * time.Second, time.Second, 2 * time.Second}
	if len(*waits) != len(want) {
		t.Fatalf("waits = %v, want %v", *waits, want)
	}
	for i := range want {
		if (*waits)[i] != want[i] {
			t.Errorf("wait %d = %v, want %v", i, (*waits)[i], want[i])
		}
	}
}

// A server that keeps refusing gets optionFetchAttempts tries, then the
// refusal is returned (and the column stays free text); any other error is
// returned at once, never retried.
func TestOptionFetch_GivesUpAfterAttemptsAndNeverRetriesOtherErrors(t *testing.T) {
	recordWaits(t)
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
	}))
	defer srv.Close()
	_, err := optionFetch(context.Background(), func(ctx context.Context) ([]string, error) {
		return FetchDistinct(ctx, nil, srv.URL, "", "users", "status", 10)
	})
	if _, ok := err.(RateLimitedError); !ok {
		t.Fatalf("err = %v, want the last RateLimitedError", err)
	}
	if got := calls.Load(); got != optionFetchAttempts {
		t.Errorf("calls = %d, want %d", got, optionFetchAttempts)
	}

	calls.Store(0)
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		_, _ = w.Write([]byte(`{"errors":[{"message":"no such field"}]}`))
	}))
	defer bad.Close()
	if _, err := optionFetch(context.Background(), func(ctx context.Context) ([]string, error) {
		return FetchDistinct(ctx, nil, bad.URL, "", "users", "status", 10)
	}); err == nil || !strings.Contains(err.Error(), "no such field") {
		t.Fatalf("err = %v, want the GraphQL error", err)
	}
	if got := calls.Load(); got != 1 {
		t.Errorf("a non-429 error was tried %d times, want 1", got)
	}
}

// However many tables warm at once, no more than maxOptionFetches option
// fetches reach the server together: an unbounded burst is what drained
// omni's per-user query budget at startup.
func TestOptionFetch_BoundsConcurrentFetches(t *testing.T) {
	var inFlight, peak atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n := inFlight.Add(1)
		for {
			p := peak.Load()
			if n <= p || peak.CompareAndSwap(p, n) {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
		inFlight.Add(-1)
		_, _ = w.Write([]byte(distinctOK))
	}))
	defer srv.Close()

	specs := map[int]ColumnOptionSpec{}
	for i := 0; i < 4; i++ {
		specs[i] = ColumnOptionSpec{Kind: OptionsDistinct, Table: "users", Field: "status"}
	}
	var wg sync.WaitGroup
	for range 4 {
		o := NewColumnOptions(srv.URL, "", nil, specs)
		wg.Add(1)
		go func() { defer wg.Done(); o.Prefetch(context.Background()) }()
	}
	s := NewDistinctOptionSource(srv.URL, "", nil, "users", []string{"a", "b", "c", "d"})
	s.Start()
	wg.Wait()
	var polled []string
	testwait.UntilDo(t, 5*time.Second, "distinct options to be polled", func() { polled = s.Poll() }, func() bool {
		return len(polled) > 0
	})
	if p := peak.Load(); p > maxOptionFetches {
		t.Errorf("peak concurrent option fetches = %d, want <= %d", p, maxOptionFetches)
	}
}

// PrefetchWhen fetches nothing until ready closes, so a page built at startup
// but never shown costs omni nothing; it returns without fetching when its
// context ends first.
func TestColumnOptions_PrefetchWhenWaitsForReady(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		_, _ = w.Write([]byte(distinctOK))
	}))
	defer srv.Close()
	o := NewColumnOptions(srv.URL, "", nil, map[int]ColumnOptionSpec{
		0: {Kind: OptionsDistinct, Table: "users", Field: "status"},
	})

	ready := make(chan struct{})
	done := make(chan struct{})
	go func() { o.PrefetchWhen(context.Background(), ready); close(done) }()
	testwait.Stays(t, 30*time.Millisecond, "PrefetchWhen not to fetch before ready", func() bool {
		return calls.Load() == 0
	})
	close(ready)
	<-done
	if got := o.For(0); len(got) != 1 {
		t.Fatalf("For(0) = %+v, want the fetched option once ready", got)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	o2 := NewColumnOptions(srv.URL, "", nil, map[int]ColumnOptionSpec{
		0: {Kind: OptionsDistinct, Table: "users", Field: "status"},
	})
	calls.Store(0)
	o2.PrefetchWhen(ctx, make(chan struct{}))
	if calls.Load() != 0 {
		t.Error("PrefetchWhen fetched after its context ended")
	}
}

// A PrefetchWhen still waiting does not keep its ColumnOptions alive: once
// nothing else holds it, the wait ends without fetching. A page built at
// startup and never shown never closes ready, so a wait that held the options
// would hold that page's whole tree for the life of the process.
func TestColumnOptions_PrefetchWhenEndsWhenCollected(t *testing.T) {
	done := make(chan struct{})
	func() {
		o := NewColumnOptions("http://127.0.0.1:65536", "", nil, map[int]ColumnOptionSpec{
			0: {Kind: OptionsDistinct, Table: "users", Field: "status"},
		})
		go func(o *ColumnOptions) { o.PrefetchWhen(context.Background(), make(chan struct{})); close(done) }(o)
	}()
	deadline := time.After(5 * time.Second)
	for {
		runtime.GC()
		select {
		case <-done:
			return
		case <-deadline:
			t.Fatal("PrefetchWhen still waiting after its ColumnOptions became unreachable")
		case <-time.After(20 * time.Millisecond):
		}
	}
}

// Activated is open while the source is dormant and closed once Activate
// runs; an eager source reports itself active from the start.
func TestSource_Activated(t *testing.T) {
	s := New(Config{Query: "persons"})
	ch := s.Activated()
	select {
	case <-ch:
		t.Fatal("Activated closed before Activate")
	default:
	}
	s.Activate()
	select {
	case <-ch:
	case <-time.After(time.Second):
		t.Fatal("Activated not closed by Activate")
	}
	select {
	case <-s.Activated():
	default:
		t.Fatal("Activated after Activate must be closed")
	}

	eager := New(Config{Query: "persons", Eager: true})
	select {
	case <-eager.Activated():
	default:
		t.Fatal("an eager source is active from the start")
	}
}
