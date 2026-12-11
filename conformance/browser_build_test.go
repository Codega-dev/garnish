// Browser-build guards: the designer ships to browsers as a standard-Go
// js/wasm binary (scripts/build-webapp.sh), and nothing else in the
// repository's gates compiles that target — so without these tests a banned
// dependency could silently re-enter the browser binary and bloat it again.
//
// The gate runs `go test -short`, which runs TestBrowserBuildDeps (a `go
// list`, compiling nothing) and skips TestBrowserBuildCompiles (a full type-
// check of everything the browser build links). Run both yourself without
// -short: `go test -run 'TestBrowserBuild' ./conformance/`.
package conformance

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// bannedBrowserDeps maps an import path that must never reach the browser
// build to the reason it is banned.
var bannedBrowserDeps = map[string]string{
	// text/template's template-function calls use reflect.Value.MethodByName
	// and Call, which keep every exported method of every type alive in the
	// linker (about 20 MB of the browser binary). In this tree it can only
	// arrive through the Ebiten replace in go.mod: the Ebiten fork's
	// internal/builtinshader/shader.go must be the committed version that
	// builds the shader source without text/template.
	"text/template": "template function calls use reflect.Value.MethodByName and Call; " +
		"in this tree it can only arrive through the Ebiten replace in go.mod, so the Ebiten fork's " +
		"internal/builtinshader/shader.go must be the committed version that builds the shader source without text/template",
	// html/template embeds text/template's engine, banned for the same reason.
	"html/template": "embeds text/template's engine, whose function calls use reflect.Value.MethodByName and Call",
	// golang.org/x/tools/go/packages drives the `go` command (go list); a
	// browser has no `go` command. It arrives only through the variants
	// save gate's type check (app/models/variantio/check_native.go) and
	// the glimmer Go editor's analyzer importer, both compiled out of the
	// browser build behind `!js`.
	"golang.org/x/tools/go/packages": "runs the `go` command (go list), which a browser does not have",
	// golang.org/x/tools/imports rewrites files on disk; a browser has no
	// local file system. It arrives only through goimports on save
	// (app/models/gowrite/cleanimports.go), compiled out behind `!js`.
	"golang.org/x/tools/imports": "rewrites files on disk, and the browser build has no local file system",
	// golang.org/x/tools/go/analysis is the vet-pass machinery behind the
	// desktop Go editor's diagnostics: reflection-heavy and driven by a
	// `go` toolchain that does not exist in the browser. It arrives only
	// through glimmer's editors/golang native files, compiled out behind
	// `!js`.
	"golang.org/x/tools/go/analysis": "vet passes are reflection-heavy and need a `go` toolchain the browser does not have",
	// go/importer reads compiler export data from disk (via `go list
	// -export` in the analyzer importer); a browser has neither. It
	// arrives only through glimmer's editors/golang native importer,
	// compiled out behind `!js`.
	"go/importer": "reads compiler export data from disk, which a browser does not have",
	// go/types stays only while the tooling above needs it: nothing left
	// in the browser build type-checks Go source.
	"go/types": "only the tooling above needs it; nothing in the browser build type-checks Go source",
	// scenes/all links every widget-shots package (about 1.9 MB) so
	// scenes.Lookup can stage a finding's widget; the browser build leaves it
	// out in pages/bugs_shot_scenes_native.go.
	"github.com/ricochet2200/glimmer/scenes/all": "links every widget-shots package, about 1.9 MB; the browser build leaves it out in pages/bugs_shot_scenes_native.go",
	// net/rpc's server walks reflect.Type.Method over every exported method
	// of a registered type, which turns off dead-method elimination.
	"net/rpc": "its server walks reflect.Type.Method over every exported method, which keeps every exported method of every type alive",
	// golang.org/x/net/html/charset links htmlindex and every CJK encoding
	// table (about 0.78 MB). It came only through oksvg, and glimmer's
	// icons/svg no longer uses it.
	"golang.org/x/net/html/charset": "links htmlindex and every CJK encoding table, about 0.78 MB; it came only through oksvg, and glimmer's icons/svg no longer uses it",
}

// browserModuleRoot walks up from this package's directory to the go.mod
// that roots the module under test.
func browserModuleRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("could not locate go.mod above %s", dir)
		}
		dir = parent
	}
}

// browserModfileFlag returns "-modfile=<absolute go.gate.mod>" when the gate
// left one beside go.mod, and nothing otherwise. The flag goes right after
// the go subcommand, the same placement the gate's runGo uses, and the path
// is absolute for the reason the gate cites. With no gate file nothing is
// passed, so a -modfile a person supplies through GOFLAGS still reaches the
// inner command unchanged.
func browserModfileFlag(t *testing.T, root string) []string {
	t.Helper()
	gate := filepath.Join(root, "go.gate.mod")
	if _, err := os.Stat(gate); err != nil {
		return nil
	}
	abs, err := filepath.Abs(gate)
	if err != nil {
		t.Fatalf("abs of %s: %v", gate, err)
	}
	return []string{"-modfile=" + abs}
}

// browserEnv is the browser build environment: standard Go for js/wasm,
// cgo off.
func browserEnv() []string {
	return append(os.Environ(), "GOOS=js", "GOARCH=wasm", "CGO_ENABLED=0")
}

// TestBrowserBuildDeps lists every package the browser build links and
// fails on any banned one. It compiles nothing, so it runs under -short and
// the gate runs it on every change.
func TestBrowserBuildDeps(t *testing.T) {
	root := browserModuleRoot(t)
	// The -modfile flag goes after the subcommand (go list -modfile=…);
	// before it the go command rejects it and prints its help.
	args := append([]string{"list"}, browserModfileFlag(t, root)...)
	args = append(args, browserTagFlags(t, root)...)
	args = append(args, "-deps", "./cmd/garnish")
	cmd := exec.Command("go", args...)
	cmd.Dir = root
	cmd.Env = browserEnv()
	out, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			t.Fatalf("go list -deps ./cmd/garnish: %v\n%s", err, ee.Stderr)
		}
		t.Fatalf("go list -deps ./cmd/garnish: %v", err)
	}
	var banned []string
	for _, dep := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if reason, ok := bannedBrowserDeps[strings.TrimSpace(dep)]; ok {
			banned = append(banned, dep+": "+reason)
		}
	}
	if len(banned) > 0 {
		t.Errorf("browser build links %d banned package(s):\n%s", len(banned), strings.Join(banned, "\n"))
	}
}

// TestBrowserBuildCompiles type-checks everything the browser build links
// for js/wasm. Skipped under -short; it runs only in a full `go test ./...`.
func TestBrowserBuildCompiles(t *testing.T) {
	if testing.Short() {
		t.Skip("skipped in -short: type-checks the whole browser build")
	}
	root := browserModuleRoot(t)
	// The -modfile flag goes after the subcommand (go vet -modfile=…);
	// before it the go command rejects it and prints its help.
	args := append([]string{"vet"}, browserModfileFlag(t, root)...)
	args = append(args, browserTagFlags(t, root)...)
	args = append(args, "./cmd/garnish")
	cmd := exec.Command("go", args...)
	cmd.Dir = root
	cmd.Env = browserEnv()
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go vet ./cmd/garnish (GOOS=js GOARCH=wasm CGO_ENABLED=0): %v\n%s", err, out)
	}
}
