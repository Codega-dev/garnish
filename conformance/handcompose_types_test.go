package conformance

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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

// TestHandComposeNonWidget_reresolvesChangedTree pins that the receiver-type
// cache is keyed by the tree and its source files, not once per process: a
// second module-rooted tree at a different absolute path resolves after the
// first, and a time.Time.Add line added to an already-resolved file resolves
// on the next call. Each tree is a self-contained module that replaces
// glimmer with a tiny temp copy, so the test touches neither the repository's
// tracked tree nor its sibling checkouts.
func TestHandComposeNonWidget_reresolvesChangedTree(t *testing.T) {
	t.Parallel()
	calls := map[string]bool{"Add": true}
	widget := writeComposeWidgetModule(t)

	tree1 := writeComposeModule(t, widget, "example.com/handcomposefixture/one")
	file1 := filepath.Join(tree1, "images.go")
	writeComposeSource(t, file1, composeTreeSource)
	line1 := composeCallLine(t, file1, "time.Now().Add(linkLife)")
	if nw := handComposeNonWidget([]string{tree1}, calls); !nw[file1][line1] {
		t.Fatalf("first tree: time.Time.Add at %s:%d not recorded non-widget", file1, line1)
	}

	tree2 := writeComposeModule(t, widget, "example.com/handcomposefixture/two")
	file2 := filepath.Join(tree2, "images.go")
	writeComposeSource(t, file2, composeTreeSource)
	line2 := composeCallLine(t, file2, "time.Now().Add(linkLife)")
	if nw := handComposeNonWidget([]string{tree2}, calls); !nw[file2][line2] {
		t.Fatalf("second tree at different path: time.Time.Add at %s:%d not recorded non-widget", file2, line2)
	}

	// Add a new time.Time.Add line to the already-resolved tree2 file. Its
	// size (and modtime) changes, so the next call must re-resolve.
	updated := composeTreeSource + `
func linkEndLater() time.Time {
	return time.Now().Add(linkLife)
}
`
	writeComposeSource(t, file2, updated)
	newLine := composeCallLastLine(t, file2, "time.Now().Add(linkLife)")
	if newLine == line2 {
		t.Fatalf("test setup: new time.Time.Add line = %d, want a later line", newLine)
	}
	if nw := handComposeNonWidget([]string{tree2}, calls); !nw[file2][newLine] {
		t.Fatalf("changed tree: new time.Time.Add at %s:%d not recorded non-widget", file2, newLine)
	}
}

const composeTreeSource = `package fixture

import (
	"time"

	"github.com/ricochet2200/glimmer/core"
)

var _ core.Widget

const linkLife = time.Minute

func linkEnd() time.Time {
	return time.Now().Add(linkLife)
}
`

const composeWidgetSource = `package core

type Widget interface {
	Draw()
}
`

// writeComposeWidgetModule writes a minimal module at
// github.com/ricochet2200/glimmer whose core package defines Widget, so
// packages.Load resolves the receiver fixture without any sibling checkout.
func writeComposeWidgetModule(t *testing.T) string {
	t.Helper()
	dir := canonicalTempDir(t)
	writeComposeSource(t, filepath.Join(dir, "go.mod"), "module github.com/ricochet2200/glimmer\n\ngo 1.21\n")
	core := filepath.Join(dir, "core")
	if err := os.MkdirAll(core, 0o755); err != nil {
		t.Fatal(err)
	}
	writeComposeSource(t, filepath.Join(core, "widget.go"), composeWidgetSource)
	return dir
}

// writeComposeModule builds a temp module with the given path that replaces
// glimmer with widget and contains no other dependencies. It writes only
// under t.TempDir().
func writeComposeModule(t *testing.T, widget, modulePath string) string {
	t.Helper()
	dir := canonicalTempDir(t)
	mod := "module " + modulePath + "\n\ngo 1.21\n\n" +
		"require github.com/ricochet2200/glimmer v0.0.0\n\n" +
		"replace github.com/ricochet2200/glimmer => " + filepath.ToSlash(widget) + "\n"
	writeComposeSource(t, filepath.Join(dir, "go.mod"), mod)
	return dir
}

// canonicalTempDir returns a fresh temp directory with symlinks resolved so
// Go's reported source paths match the paths the test looks up.
func canonicalTempDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		return real
	}
	return dir
}

func writeComposeSource(t *testing.T, path, src string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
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
	t.Parallel()
	dir := t.TempDir()
	writeGoModule(t, dir)
	writeGoFile(t, dir, "x.go", "package x\n")
	res := &countingResolver{}
	cache := &composeReceiverTypes{resolve: res.resolve}
	calls := map[string]bool{"AddChild": true}
	first, ok := cache.load([]string{dir}, calls)
	if !ok || first == nil {
		t.Fatalf("first lookup = (%v, %v), want non-nil, true", first, ok)
	}
	second, ok := cache.load([]string{dir}, calls)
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
	t.Parallel()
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
	cache := &composeReceiverTypes{resolve: res.resolve}
	calls := map[string]bool{"AddChild": true}
	first, _ := cache.load([]string{dir}, calls)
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
	// The Epic cache fingerprints by size and mtime, so bump mtime past the
	// original: a same-size edit must still re-resolve.
	now := info.ModTime().Add(time.Hour)
	if err := os.Chtimes(path, now, now); err != nil {
		t.Fatal(err)
	}
	second, _ := cache.load([]string{dir}, calls)
	if res.count() != 2 {
		t.Fatalf("resolver called %d times after content change, want 2", res.count())
	}
	if len(second) == 0 || second[path][2] != true {
		t.Fatalf("second result = %v, want entry at line 2", second)
	}
	_ = first
}

func TestHandComposeNonWidget_reresolvesWhenCallsChange(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeGoModule(t, dir)
	writeGoFile(t, dir, "x.go", "package x\n")
	res := &countingResolver{}
	cache := &composeReceiverTypes{resolve: res.resolve}
	cache.load([]string{dir}, map[string]bool{"AddChild": true})
	cache.load([]string{dir}, map[string]bool{"AddChild": true, "InsertChild": true})
	if res.count() != 2 {
		t.Fatalf("resolver called %d times, want 2", res.count())
	}
}

func TestHandComposeNonWidget_reresolvesWhenDirsChange(t *testing.T) {
	t.Parallel()
	dir1 := t.TempDir()
	writeGoModule(t, dir1)
	writeGoFile(t, dir1, "x.go", "package x\n")
	dir2 := t.TempDir()
	writeGoModule(t, dir2)
	writeGoFile(t, dir2, "y.go", "package y\n")
	res := &countingResolver{}
	cache := &composeReceiverTypes{resolve: res.resolve}
	cache.load([]string{dir1}, map[string]bool{"AddChild": true})
	cache.load([]string{dir1, dir2}, map[string]bool{"AddChild": true})
	if res.count() != 2 {
		t.Fatalf("resolver called %d times, want 2", res.count())
	}
}

func TestHandComposeNonWidget_ignoresTestFiles(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeGoModule(t, dir)
	writeGoFile(t, dir, "x.go", "package x\n")
	writeGoFile(t, dir, "x_test.go", "package x\n")
	res := &countingResolver{}
	cache := &composeReceiverTypes{resolve: res.resolve}
	calls := map[string]bool{"AddChild": true}
	cache.load([]string{dir}, calls)
	writeGoFile(t, dir, "x_test.go", "package x\n// changed\n")
	cache.load([]string{dir}, calls)
	if res.count() != 1 {
		t.Fatalf("resolver called %d times, want 1 (test file edit ignored)", res.count())
	}
}

func TestHandComposeNonWidget_nilResolveRecordsNothing(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeGoModule(t, dir)
	writeGoFile(t, dir, "x.go", "package x\n")
	res := &countingResolver{fn: func(dirs []string, calls map[string]bool) map[string]map[int]bool {
		return nil
	}}
	cache := &composeReceiverTypes{resolve: res.resolve}
	got, ok := cache.load([]string{dir}, map[string]bool{"AddChild": true})
	if !ok || got != nil {
		t.Fatalf("lookup with nil resolver = (%v, %v), want (nil, true)", got, ok)
	}
}

func TestHandComposeNonWidget_concurrentSameKeyResolvesOnce(t *testing.T) {
	t.Parallel()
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
	cache := &composeReceiverTypes{resolve: res.resolve}
	calls := map[string]bool{"AddChild": true}
	var wg sync.WaitGroup
	results := make([]map[string]map[int]bool, 8)
	for i := range 8 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			entered.Add(1)
			got, _ := cache.load([]string{dir}, calls)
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

// composeCallLastLine returns the 1-based line of the last line of path
// containing want.
func composeCallLastLine(t *testing.T, path, want string) int {
	t.Helper()
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	line := 0
	for i, text := range strings.Split(string(src), "\n") {
		if strings.Contains(text, want) {
			line = i + 1
		}
	}
	if line == 0 {
		t.Fatalf("%s: no line contains %q", path, want)
	}
	return line
}
