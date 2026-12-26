package conformance

import (
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestHandComposeNonWidget_nonModuleDirsReturnNil pins the race-free path
// for an unresolvable directory set: a temp dir is outside any Go module,
// so load drops it and handComposeNonWidget must return nil without
// reading or writing the process-wide cache — which a real-tree load
// (primed at process start, see main_test.go) may be writing concurrently.
func TestHandComposeNonWidget_nonModuleDirsReturnNil(t *testing.T) {
	if got := handComposeNonWidget([]string{t.TempDir()}, map[string]bool{"AddChild": true}); got != nil {
		t.Fatalf("handComposeNonWidget(non-module dir) = %v, want nil", got)
	}
}

func composeModuleDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/fixture\n\ngo 1.24\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "fixture.go"), []byte("package fixture\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestComposeReceiverTypes_sameKeyResolvesOnce(t *testing.T) {
	dir := composeModuleDir(t)
	var calls atomic.Int32
	c := &composeReceiverTypes{resolve: func(dirs []string, _ map[string]bool) map[string]map[int]bool {
		calls.Add(1)
		return map[string]map[int]bool{"/x.go": {1: true}}
	}}
	want := map[string]map[int]bool{"/x.go": {1: true}}
	for i := 0; i < 2; i++ {
		got, ok := c.load([]string{dir}, map[string]bool{"AddChild": true})
		if !ok {
			t.Fatalf("call %d: load returned ok=false", i)
		}
		if len(got) != 1 || !got["/x.go"][1] {
			t.Fatalf("call %d: got %v, want %v", i, got, want)
		}
	}
	if n := calls.Load(); n != 1 {
		t.Fatalf("resolver called %d times, want 1", n)
	}
}

func TestComposeReceiverTypes_sourceChangeResolvesAgain(t *testing.T) {
	dir := composeModuleDir(t)
	var calls atomic.Int32
	c := &composeReceiverTypes{resolve: func(dirs []string, _ map[string]bool) map[string]map[int]bool {
		return map[string]map[int]bool{"/x.go": {int(calls.Add(1)): true}}
	}}
	if _, ok := c.load([]string{dir}, nil); !ok {
		t.Fatal("first load returned ok=false")
	}
	if err := os.WriteFile(filepath.Join(dir, "fixture.go"), []byte("package fixture\n// changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Bump mtime as well, so the change is visible even where writes
	// land within the same timestamp granularity.
	now := time.Now().Add(time.Hour)
	if err := os.Chtimes(filepath.Join(dir, "fixture.go"), now, now); err != nil {
		t.Fatal(err)
	}
	got, ok := c.load([]string{dir}, nil)
	if !ok {
		t.Fatal("second load returned ok=false")
	}
	if !got["/x.go"][2] {
		t.Fatalf("after source change got %v, want second resolution with line 2", got)
	}
	if n := calls.Load(); n != 2 {
		t.Fatalf("resolver called %d times, want 2", n)
	}
}

func TestComposeReceiverTypes_dirSetsKeyedSeparately(t *testing.T) {
	a := composeModuleDir(t)
	b := composeModuleDir(t)
	var calls atomic.Int32
	c := &composeReceiverTypes{resolve: func(dirs []string, _ map[string]bool) map[string]map[int]bool {
		calls.Add(1)
		return map[string]map[int]bool{dirs[0]: {1: true}}
	}}
	gotA, ok := c.load([]string{a}, nil)
	if !ok || !gotA[a][1] {
		t.Fatalf("set A: got %v ok=%v", gotA, ok)
	}
	gotB, ok := c.load([]string{b}, nil)
	if !ok || !gotB[b][1] {
		t.Fatalf("set B: got %v ok=%v, want B's result", gotB, ok)
	}
	if n := calls.Load(); n != 2 {
		t.Fatalf("resolver called %d times, want 2", n)
	}
}

func TestComposeReceiverTypes_concurrentSameKeyShareOneRun(t *testing.T) {
	dir := composeModuleDir(t)
	var calls atomic.Int32
	var entered atomic.Int32
	started := make(chan struct{})
	var once sync.Once
	c := &composeReceiverTypes{resolve: func(dirs []string, _ map[string]bool) map[string]map[int]bool {
		calls.Add(1)
		// Block until all goroutines have entered, so a second run
		// would overlap the first if the cache did not share it.
		<-started
		return map[string]map[int]bool{"/x.go": {7: true}}
	}}
	const n = 16
	var wg sync.WaitGroup
	results := make([]map[string]map[int]bool, n)
	for i := range n {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			entered.Add(1)
			got, ok := c.load([]string{dir}, nil)
			if !ok {
				t.Error("load returned ok=false")
				return
			}
			results[i] = got
		}(i)
	}
	// Wait until every goroutine has entered, then release the resolver.
	for entered.Load() < n {
		runtime.Gosched()
	}
	once.Do(func() { close(started) })
	wg.Wait()
	if nCalls := calls.Load(); nCalls != 1 {
		t.Fatalf("resolver called %d times, want exactly 1", nCalls)
	}
	for i, got := range results {
		if !got["/x.go"][7] {
			t.Errorf("caller %d got %v, want shared result", i, got)
		}
	}
}

func TestComposeReceiverTypes_nonModuleDirsSkipResolver(t *testing.T) {
	var calls atomic.Int32
	c := &composeReceiverTypes{resolve: func(dirs []string, _ map[string]bool) map[string]map[int]bool {
		calls.Add(1)
		return map[string]map[int]bool{"/x.go": {1: true}}
	}}
	got, ok := c.load([]string{t.TempDir()}, map[string]bool{"AddChild": true})
	if ok || got != nil {
		t.Fatalf("non-module load = (%v, %v), want (nil, false)", got, ok)
	}
	if n := calls.Load(); n != 0 {
		t.Fatalf("resolver called %d times, want 0", n)
	}
}
