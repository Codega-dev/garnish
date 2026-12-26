package conformance

import (
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
)

// TestHandComposeNonWidget_nonModuleDirsReturnNil pins the race-free path
// for an unresolvable directory set: a temp dir is outside any Go module,
// so lookup drops it and handComposeNonWidget must return nil without
// touching the process-wide cache — which a real-tree lookup (primed at
// process start, see main_test.go) may be writing concurrently. Serial on
// purpose: it must not race the parallel real-tree tests' resolver load.
func TestHandComposeNonWidget_nonModuleDirsReturnNil(t *testing.T) {
	if got := handComposeNonWidget([]string{t.TempDir()}, map[string]bool{"AddChild": true}); got != nil {
		t.Fatalf("handComposeNonWidget(non-module dir) = %v, want nil", got)
	}
}

func writeGoModule(t *testing.T, dir string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/test\n\ngo 1.23\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeGoFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

type countingResolver struct {
	mu    sync.Mutex
	calls int
	fn    func(dirs []string, calls map[string]bool) map[string]map[int]bool
}

func (r *countingResolver) resolve(dirs []string, calls map[string]bool) map[string]map[int]bool {
	r.mu.Lock()
	r.calls++
	r.mu.Unlock()
	if r.fn != nil {
		return r.fn(dirs, calls)
	}
	return map[string]map[int]bool{filepath.Join(dirs[0], "x.go"): {1: true}}
}

func (r *countingResolver) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.calls
}

func TestHandComposeNonWidget_reusesCacheForSameKey(t *testing.T) {
	dir := t.TempDir()
	writeGoModule(t, dir)
	writeGoFile(t, dir, "x.go", "package x\n")
	res := &countingResolver{}
	cache := &composeReceiverTypes{resolver: res.resolve}
	calls := map[string]bool{"AddChild": true}
	first, ok := cache.lookup([]string{dir}, calls)
	if !ok || first == nil {
		t.Fatalf("first lookup = (%v, %v), want non-nil, true", first, ok)
	}
	second, ok := cache.lookup([]string{dir}, calls)
	if !ok || second == nil {
		t.Fatalf("second lookup = (%v, %v), want non-nil, true", second, ok)
	}
	if res.count() != 1 {
		t.Fatalf("resolver called %d times, want 1", res.count())
	}
	if len(second) != len(first) {
		t.Fatalf("cached result differs: %v vs %v", second, first)
	}
}

func TestHandComposeNonWidget_reresolvesWhenContentChanges(t *testing.T) {
	dir := t.TempDir()
	writeGoModule(t, dir)
	path := filepath.Join(dir, "x.go")
	writeGoFile(t, dir, "x.go", "package x\n")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	res := &countingResolver{}
	res.fn = func(dirs []string, calls map[string]bool) map[string]map[int]bool {
		// Distinct result per call.
		return map[string]map[int]bool{path: {res.count(): true}}
	}
	cache := &composeReceiverTypes{resolver: res.resolve}
	calls := map[string]bool{"AddChild": true}
	first, _ := cache.lookup([]string{dir}, calls)
	if res.count() != 1 {
		t.Fatalf("resolver called %d times, want 1", res.count())
	}
	// Change one byte, same length.
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	data[len(data)-2] = 'Y' // was '\n'? ensure byte differs: flip last content byte
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	second, _ := cache.lookup([]string{dir}, calls)
	if res.count() != 2 {
		t.Fatalf("resolver called %d times after content change, want 2", res.count())
	}
	if len(second) == 0 || second[path][2] != true {
		t.Fatalf("second result = %v, want entry at line 2", second)
	}
	_ = first
}

func TestHandComposeNonWidget_reresolvesWhenCallsChange(t *testing.T) {
	dir := t.TempDir()
	writeGoModule(t, dir)
	writeGoFile(t, dir, "x.go", "package x\n")
	res := &countingResolver{}
	cache := &composeReceiverTypes{resolver: res.resolve}
	cache.lookup([]string{dir}, map[string]bool{"AddChild": true})
	cache.lookup([]string{dir}, map[string]bool{"AddChild": true, "InsertChild": true})
	if res.count() != 2 {
		t.Fatalf("resolver called %d times, want 2", res.count())
	}
}

func TestHandComposeNonWidget_reresolvesWhenDirsChange(t *testing.T) {
	dir1 := t.TempDir()
	writeGoModule(t, dir1)
	writeGoFile(t, dir1, "x.go", "package x\n")
	dir2 := t.TempDir()
	writeGoModule(t, dir2)
	writeGoFile(t, dir2, "y.go", "package y\n")
	res := &countingResolver{}
	cache := &composeReceiverTypes{resolver: res.resolve}
	cache.lookup([]string{dir1}, map[string]bool{"AddChild": true})
	cache.lookup([]string{dir1, dir2}, map[string]bool{"AddChild": true})
	if res.count() != 2 {
		t.Fatalf("resolver called %d times, want 2", res.count())
	}
}

func TestHandComposeNonWidget_ignoresTestFiles(t *testing.T) {
	dir := t.TempDir()
	writeGoModule(t, dir)
	writeGoFile(t, dir, "x.go", "package x\n")
	writeGoFile(t, dir, "x_test.go", "package x\n")
	res := &countingResolver{}
	cache := &composeReceiverTypes{resolver: res.resolve}
	calls := map[string]bool{"AddChild": true}
	cache.lookup([]string{dir}, calls)
	writeGoFile(t, dir, "x_test.go", "package x\n// changed\n")
	cache.lookup([]string{dir}, calls)
	if res.count() != 1 {
		t.Fatalf("resolver called %d times, want 1 (test file edit ignored)", res.count())
	}
}

func TestHandComposeNonWidget_nilResolveRecordsNothing(t *testing.T) {
	dir := t.TempDir()
	writeGoModule(t, dir)
	writeGoFile(t, dir, "x.go", "package x\n")
	res := &countingResolver{fn: func(dirs []string, calls map[string]bool) map[string]map[int]bool {
		return nil
	}}
	cache := &composeReceiverTypes{resolver: res.resolve}
	got, ok := cache.lookup([]string{dir}, map[string]bool{"AddChild": true})
	if !ok || got != nil {
		t.Fatalf("lookup with nil resolver = (%v, %v), want (nil, true)", got, ok)
	}
}

func TestHandComposeNonWidget_concurrentSameKeyResolvesOnce(t *testing.T) {
	dir := t.TempDir()
	writeGoModule(t, dir)
	writeGoFile(t, dir, "x.go", "package x\n")
	var entered atomic.Int32
	res := &countingResolver{}
	res.fn = func(dirs []string, calls map[string]bool) map[string]map[int]bool {
		// Block until all 8 goroutines have started.
		for entered.Load() < 8 {
			runtime.Gosched()
		}
		return map[string]map[int]bool{filepath.Join(dirs[0], "x.go"): {1: true}}
	}
	cache := &composeReceiverTypes{resolver: res.resolve}
	calls := map[string]bool{"AddChild": true}
	var wg sync.WaitGroup
	results := make([]map[string]map[int]bool, 8)
	for i := range 8 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			entered.Add(1)
			got, _ := cache.lookup([]string{dir}, calls)
			results[i] = got
		}(i)
	}
	wg.Wait()
	if res.count() != 1 {
		t.Fatalf("resolver called %d times, want 1", res.count())
	}
	for i, got := range results {
		if got == nil {
			t.Fatalf("goroutine %d got nil result", i)
		}
	}
}
