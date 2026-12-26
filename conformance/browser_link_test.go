// The browser link guard: TestBrowserBuildLink links the whole browser
// binary with the flags in scripts/webapp.goflags and fails when a
// reflective method lookup is linked or the binary outgrows the budget in
// scripts/build-webapp.sh. It lives in package conformance beside
// browser_build_test.go because the gate skips packages that import Ebiten
// and this one does not.
package conformance

import (
	"bufio"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// browserGoFlags parses scripts/webapp.goflags exactly as build-webapp.sh
// does: one argument per line, blank and # lines skipped, no splitting.
func browserGoFlags(t *testing.T, root string) []string {
	t.Helper()
	f, err := os.Open(filepath.Join(root, "scripts", "webapp.goflags"))
	if err != nil {
		t.Fatalf("open webapp.goflags: %v", err)
	}
	defer f.Close()
	var flags []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		flags = append(flags, line)
	}
	if err := sc.Err(); err != nil {
		t.Fatalf("read webapp.goflags: %v", err)
	}
	return flags
}

// browserTagFlags returns the -tags= argument of webapp.goflags, so the
// package-graph tests see what the build links.
func browserTagFlags(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	for _, fl := range browserGoFlags(t, root) {
		if strings.HasPrefix(fl, "-tags=") {
			out = append(out, fl)
		}
	}
	return out
}

var budgetLine = regexp.MustCompile(`(?m)^SIZE_BUDGET_BYTES="\$\{SIZE_BUDGET_BYTES:-([0-9]+)\}"$`)

// browserBudget reads SIZE_BUDGET_BYTES from scripts/build-webapp.sh.
func browserBudget(t *testing.T, root string) int64 {
	t.Helper()
	src, err := os.ReadFile(filepath.Join(root, "scripts", "build-webapp.sh"))
	if err != nil {
		t.Fatalf("read build-webapp.sh: %v", err)
	}
	m := budgetLine.FindSubmatch(src)
	if m == nil {
		t.Fatal("SIZE_BUDGET_BYTES line not found in scripts/build-webapp.sh")
	}
	n, err := strconv.ParseInt(string(m[1]), 10, 64)
	if err != nil {
		t.Fatalf("budget: %v", err)
	}
	return n
}

// reflectMethodCallers returns, sorted and de-duplicated, the text before
// " <ReflectMethod> -> " on every line of a -dumpdep listing that has it.
func reflectMethodCallers(r io.Reader) []string {
	const marker = " <ReflectMethod> -> "
	seen := map[string]bool{}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		if before, _, ok := strings.Cut(sc.Text(), marker); ok {
			seen[before] = true
		}
	}
	out := make([]string, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func TestReflectMethodCallers(t *testing.T) {
	t.Parallel()
	fixture := "main.main <ReflectMethod> -> reflect.Value.MethodByName\n" +
		"main.main <ReflectMethod> -> reflect.Value.Method\n" +
		"main.main -> fmt.Println\n"
	got := reflectMethodCallers(strings.NewReader(fixture))
	if len(got) != 1 || got[0] != "main.main" {
		t.Errorf("got %v, want [main.main]", got)
	}
}

func TestBrowserGoFlags(t *testing.T) {
	t.Parallel()
	flags := browserGoFlags(t, browserModuleRoot(t))
	var trim bool
	var ld, tags []string
	for _, f := range flags {
		switch {
		case f == "-trimpath":
			trim = true
		case strings.HasPrefix(f, "-ldflags="):
			ld = append(ld, f)
		case strings.HasPrefix(f, "-tags="):
			tags = append(tags, f)
		}
	}
	if !trim {
		t.Error("webapp.goflags has no -trimpath")
	}
	if len(ld) != 1 || !strings.Contains(ld[0], "-s") || !strings.Contains(ld[0], "-w") {
		t.Errorf("want exactly one -ldflags= with -s and -w, got %v", ld)
	}
	if len(tags) == 0 || !strings.Contains(strings.Join(tags, " "), "nethttpomithttp2") {
		t.Errorf("want a -tags= with nethttpomithttp2, got %v", tags)
	}
}

// TestBrowserBuildLink links the browser binary with -dumpdep and checks
// the two things nothing else gates: no reflective method lookup, and size
// against the budget. Skipped under -short (it links the whole binary).
func TestBrowserBuildLink(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("skipped in -short: links the whole browser build")
	}
	root := browserModuleRoot(t)
	dir := t.TempDir()
	wasm := filepath.Join(dir, "garnish.wasm")
	depFile := filepath.Join(dir, "dumpdep.txt")

	args := append([]string{"build"}, browserModfileFlag(t, root)...)
	for _, f := range browserGoFlags(t, root) {
		if strings.HasPrefix(f, "-ldflags=") {
			f = "-ldflags=-s -w -dumpdep"
		}
		args = append(args, f)
	}
	args = append(args, "-o", wasm, "./cmd/garnish")
	dep, err := os.Create(depFile)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", args...)
	cmd.Dir = root
	cmd.Env = browserEnv()
	cmd.Stderr = dep
	runErr := cmd.Run()
	dep.Close()
	if runErr != nil {
		b, _ := os.ReadFile(depFile)
		if len(b) > 4000 {
			b = b[len(b)-4000:]
		}
		t.Fatalf("go build (browser): %v\n%s", runErr, b)
	}

	t.Run("no-reflective-method-lookup", func(t *testing.T) {
		f, err := os.Open(depFile)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		callers := reflectMethodCallers(f)
		if len(callers) > 0 {
			t.Errorf("the browser build links %d reflective method lookup caller(s):\n  %s\n"+
				"a reflective method lookup anywhere in the program makes the Go linker keep every exported method "+
				"of every reachable type (it cost about 20 MB before Plan 510); generate a typed call instead "+
				"(see widgetschema Field.CallSetter) or keep the caller out of the browser build behind //go:build !js",
				len(callers), strings.Join(callers, "\n  "))
		}
	})

	t.Run("size-within-budget", func(t *testing.T) {
		fi, err := os.Stat(wasm)
		if err != nil {
			t.Fatal(err)
		}
		size, budget := fi.Size(), browserBudget(t, root)
		pct := float64(size) * 100 / float64(budget)
		head := budget - size
		t.Logf("browser wasm: %d bytes (%.1f MiB), %.1f%% of the %d-byte budget in scripts/build-webapp.sh, %d bytes of headroom",
			size, float64(size)/1048576, pct, budget, head)
		if pct > 95 {
			t.Logf("WARNING: the browser build is above 95%% of its budget; the next growth fails CI")
		}
		if size > budget {
			t.Errorf("browser wasm: %d bytes is %.1f%% of the %d-byte budget in scripts/build-webapp.sh, over by %d bytes; find what grew before raising SIZE_BUDGET_BYTES",
				size, pct, budget, -head)
		}
	})
}
