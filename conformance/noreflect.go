package conformance

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const ruleNoReflect = "no-runtime-reflect"

// repoName is the label the rule stamps on its own findings.
const repoName = "garnish"

// noReflectMessage is the message the garnish side of the rule carries. It
// names the means, not the problem, so the finding is actionable on its own.
const noReflectMessage = "do not import reflect: use a type switch, a generated table (see cmd/genwidgetschema) or a typed closure"

// glimmerReflectMessage is the message the framework (glimmer) side carries:
// the reason a framework API may not reach for runtime reflection.
const glimmerReflectMessage = "glimmer runs in the browser as standard Go for js/wasm, where a reflective method lookup defeats the linker's dead-method removal — avoid runtime reflect; use typed closures or codegen"

// CheckNoRuntimeReflect flags any non-test Go file of garnish that imports
// "reflect".
//
// The rule covers all of garnish — every directory of the tree, `app`,
// `cards`, `pages`, `widgets`, `cmd`, `conformance`, `scripts` and whatever is
// added later — found by walking the repository, not by a list of roots. It
// reads a file whatever its build tags are (the walk parses bytes; it never
// loads a package, so a `//go:build js` or `!js` file is read like any other),
// and it skips `.git`, hidden directories and `testdata`, plus the review
// mutants (`*_mut.go`, `*_mut_<op>.go`) and the `_test.go` files the shared
// walk skips. Test files are not checked because they are not shipped: a test
// may compare against `reflect.DeepEqual` to pin a hand-written helper, and
// none of that lands in the binary.
//
// Why not at all: a reflective method lookup anywhere in the program makes the
// Go linker keep every exported method of every type (it cost about 20 MB of
// the browser binary), TinyGo does not implement all of reflect, and a type
// error that reflection would have deferred should show when compiling.
//
// There is no exemption and no backlog for this rule: a garnish file that
// imports reflect is fixed, not excused (see
// docs/kb/conformance/framework-discipline.md).
//
// A Config that is not a plain garnish one still works over its roots: the
// framework (glimmer) run keeps its own message and scope, and a fixture root
// is scanned as it stands. That is what the fixture tests and
// FrameworkWideConfig use.
func CheckNoRuntimeReflect(cfg Config) []Finding {
	if roots, ok := garnishWalkRoots(cfg); ok {
		return walkRepoForReflect(roots)
	}
	return walkFiles(cfg, func(cfg Config, f parsedFile) []Finding {
		var out []Finding
		for _, imp := range f.AST.Imports {
			if strings.Trim(imp.Path.Value, `"`) != "reflect" {
				continue
			}
			out = append(out, Finding{
				File: f.Abs, Line: f.line(imp.Pos()), Rule: ruleNoReflect, Severity: Blocking,
				Message: reflectMessage(f),
			})
		}
		return out
	})
}

// reflectMessage picks the message for a file: the means for garnish, the
// reason for glimmer.
func reflectMessage(f parsedFile) string {
	if f.Repo == repoName || f.Tier == Consumer {
		return noReflectMessage
	}
	return glimmerReflectMessage
}

// garnishWalkRoots returns the garnish root to walk whole, or false when the
// Config is not a plain garnish one.
//
// A plain garnish Config is the CI shape: every root labels garnish, they all
// share one RepoRoot (the garnish repository root), and nothing is exempted.
// The walk then covers the repository rather than the union of the root
// directories, so a directory nobody listed — `scripts`, a new top-level
// package — is covered without a code change. The walk starts at RepoRoot when
// there is one and at the root directories otherwise (a fixture Config points
// both at its temp dir, so the two shapes agree). Anything else (a Config
// carrying exemptions, a mixed-tier run, roots over different repositories)
// keeps the root-based walk.
func garnishWalkRoots(cfg Config) (Root, bool) {
	if len(cfg.Roots) == 0 || len(cfg.Exemptions) != 0 {
		return Root{}, false
	}
	shared := ""
	for i, r := range cfg.Roots {
		if r.Repo != repoName {
			return Root{}, false
		}
		if i == 0 {
			shared = r.RepoRoot
			continue
		}
		if r.RepoRoot != shared {
			return Root{}, false
		}
	}
	dir := shared
	if dir == "" {
		dir = cfg.Roots[0].Dir
	}
	if dir == "" {
		return Root{}, false
	}
	return Root{Dir: dir, RepoRoot: shared, Repo: repoName, Tier: Consumer}, true
}

// walkRepoForReflect parses every non-test Go file under root and returns one
// Blocking finding per "reflect" import, sorted by line.
func walkRepoForReflect(root Root) []Finding {
	dir := root.Dir
	if dir == "" {
		return nil
	}
	var out []Finding
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			name := d.Name()
			if name == "testdata" || strings.HasPrefix(name, ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !scanFileIsGo(d.Name()) {
			return nil
		}
		out = append(out, reflectFindingsIn(path)...)
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Line < out[j].Line })
	return out
}

// reflectFindingsIn reads one file and reports its "reflect" imports. A file
// that cannot be read or parsed is left to the walk's own scan rule: this walk
// reads files, it is not the parse gate.
func reflectFindingsIn(path string) []Finding {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	fset := token.NewFileSet()
	af, err := parser.ParseFile(fset, path, src, parser.ParseComments)
	if err != nil || af == nil {
		return nil
	}
	var out []Finding
	for _, imp := range af.Imports {
		if strings.Trim(imp.Path.Value, `"`) != "reflect" {
			continue
		}
		out = append(out, Finding{
			File: path, Line: fset.Position(imp.Pos()).Line, Rule: ruleNoReflect, Severity: Blocking,
			Message: noReflectMessage,
		})
	}
	return out
}

// scanFileIsGo reports whether name is a source file the repository walk reads:
// a `.go` file that is not a test and not a review mutant. The walk skips the
// same three shapes walkFiles does (hidden directories and `testdata` are
// pruned by the directory walk itself).
func scanFileIsGo(name string) bool {
	return strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go") && !isMutantFile(name)
}
