package conformance

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// browserGraph is the shared, once-per-process result of the js/wasm
// package-graph load behind TestBrowserBuildDeps and
// TestBrowserBuildNoEmbeddedFonts. Both tests used to start their own
// `go list -deps ./cmd/garnish`; the load runs once now, in the
// background from TestMain, and both read the decoded packages.
var browserGraph struct {
	once   sync.Once
	pkgs   []browserPackage
	err    error
	stderr string
}

// startBrowserGraph kicks the shared browser package-graph load. Safe to
// call from TestMain's background goroutine: it returns immediately and
// the load completes in the background.
func startBrowserGraph() {
	browserGraph.once.Do(loadBrowserGraph)
}

// browserPackages returns the shared decoded `go list -json -deps
// ./cmd/garnish` result (GOOS=js GOARCH=wasm CGO_ENABLED=0, with the
// modfile and tag flags), or fails the test with the load's error and
// stderr.
func browserPackages(t *testing.T) []browserPackage {
	t.Helper()
	browserGraph.once.Do(loadBrowserGraph)
	if browserGraph.err != nil {
		t.Fatalf("go list -json -deps ./cmd/garnish: %v\n%s", browserGraph.err, browserGraph.stderr)
	}
	return browserGraph.pkgs
}

// loadBrowserGraph runs `go list -json -deps ./cmd/garnish` once and
// decodes every package object into browserGraph.
func loadBrowserGraph() {
	root, err := findModuleRoot()
	if err != nil {
		browserGraph.err = err
		return
	}
	args := []string{"list"}
	args = append(args, modfileFlag(root)...)
	tags, err := tagFlags(root)
	if err != nil {
		browserGraph.err = err
		return
	}
	args = append(args, tags...)
	args = append(args, "-json", "-deps", "./cmd/garnish")
	cmd := exec.Command("go", args...)
	cmd.Dir = root
	cmd.Env = browserEnv()
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		browserGraph.err = err
		browserGraph.stderr = stderr.String()
		return
	}
	dec := json.NewDecoder(&stdout)
	for dec.More() {
		var p browserPackage
		if err := dec.Decode(&p); err != nil {
			browserGraph.err = err
			browserGraph.stderr = stderr.String()
			return
		}
		browserGraph.pkgs = append(browserGraph.pkgs, p)
	}
}

// findModuleRoot walks up from the current directory to the go.mod that
// roots the module under test, without a *testing.T.
func findModuleRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errNoModuleRoot
		}
		dir = parent
	}
}

var errNoModuleRoot = errors.New("could not locate go.mod above the working directory")

// modfileFlag returns "-modfile=<absolute go.gate.mod>" when the gate
// left one beside go.mod, and nothing otherwise.
func modfileFlag(root string) []string {
	gate := filepath.Join(root, "go.gate.mod")
	if _, err := os.Stat(gate); err != nil {
		return nil
	}
	abs, err := filepath.Abs(gate)
	if err != nil {
		return nil
	}
	return []string{"-modfile=" + abs}
}

// goFlags parses scripts/webapp.goflags exactly as build-webapp.sh does.
func goFlags(root string) ([]string, error) {
	f, err := os.Open(filepath.Join(root, "scripts", "webapp.goflags"))
	if err != nil {
		return nil, err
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
		return nil, err
	}
	return flags, nil
}

// tagFlags returns the -tags= argument of webapp.goflags.
func tagFlags(root string) ([]string, error) {
	flags, err := goFlags(root)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, fl := range flags {
		if strings.HasPrefix(fl, "-tags=") {
			out = append(out, fl)
		}
	}
	return out, nil
}
