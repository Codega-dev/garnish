//go:build !js

package projectfs

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestInNode builds this package's tests for the browser and runs them in Node.js on
// web/projectfs.js, with a small IndexedDB of testdata/node.mjs. TestInChromium is the
// same in a real browser.
func TestInNode(t *testing.T) {
	t.Parallel()
	run(t, "node.mjs")
}

// TestInChromium needs PLAYWRIGHT, the folder of an installed Playwright such as
// /some/project/node_modules/playwright. CHROMIUM names a browser other than the one
// that version of Playwright wants.
func TestInChromium(t *testing.T) {
	t.Parallel()
	if os.Getenv("PLAYWRIGHT") == "" {
		t.Skip("PLAYWRIGHT is not set; TestInNode runs the same without a browser")
	}
	run(t, "browser.mjs")
}

// TestPageStartsWithScript holds web/index.html to what the script asks of a page. In
// the wrong order every os call would fail there as if there were no script.
func TestPageStartsWithScript(t *testing.T) {
	t.Parallel()
	page, err := os.ReadFile("../../web/index.html")
	if err != nil {
		t.Fatal(err)
	}
	rest := string(page)
	for _, next := range []string{`<script src="projectfs.js">`, `<script src="wasm_exec.js">`, "Object.assign(go.env, projectfs.env)", "projectfs.ready]", "go.run("} {
		_, after, found := strings.Cut(rest, next)
		if !found {
			t.Fatalf("web/index.html lacks %s, or has it too early", next)
		}
		rest = after
	}
}

func run(t *testing.T, script string) {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	// go test keeps a result until a file that the test itself read has changed.
	for _, inputs := range []string{"*.go", "testdata/*", "../../web/projectfs.js"} {
		names, err := filepath.Glob(inputs)
		if err != nil || len(names) == 0 {
			t.Fatalf("no %s: %v", inputs, err)
		}
		for _, name := range names {
			if _, err := os.ReadFile(name); err != nil {
				t.Fatal(err)
			}
		}
	}
	out, err := exec.Command(node, filepath.Join("testdata", script), program(t), "../../web/projectfs.js", wasmExec(t)).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "=== done") {
		t.Fatalf("%s: %v\n%s", script, err, out)
	}
	t.Logf("%s", out)
}

// program is this package's test program for js/wasm.
func program(t *testing.T) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "test.wasm")
	args := []string{"test", "-c", "-o", out}
	// The gate's own go.mod, as in conformance/browser_build_test.go.
	if gate, err := filepath.Abs("../../go.gate.mod"); err == nil {
		if _, err := os.Stat(gate); err == nil {
			args = append(args, "-modfile="+gate)
		}
	}
	build := exec.Command("go", append(args, ".")...)
	build.Env = append(os.Environ(), "GOOS=js", "GOARCH=wasm", "CGO_ENABLED=0")
	if msg, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build for the browser: %v\n%s", err, msg)
	}
	return out
}

func wasmExec(t *testing.T) string {
	t.Helper()
	root, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(strings.TrimSpace(string(root)), "lib", "wasm", "wasm_exec.js")
}
