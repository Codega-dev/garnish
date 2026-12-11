package pagetemplates

import (
	"encoding/json"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/app/pagegen"
)

// Parsing is not compiling, and the gap between them is where a whole class of
// bug lives.
//
// pagegen's emit gate proves an emitted page parses and reads back, and a
// separate test proves it parses as Go. Neither type-checks it. A page whose
// receiver variable shadows a package it imports satisfies both and still fails
// to build:
//
//	func (layout *Layout) Build() {
//	    layout.SetLayout(layout.NewVerticalLayout(…))  // resolves to the receiver
//	}
//
// That is a real file the designer writes and then cannot open, and the only
// thing that catches it is a compiler. This file runs one.
//
// Every case a test checks is generated first and then compiled by a single
// go build, one package per case, so a test starts one go command however
// many pages it covers. Building every case is still the slowest thing in the
// package, so the exhaustive tests are full-tier (they self-skip under
// -short); TestCompileGateActuallyRejectsBadCode is their -short stand-in: one
// representative page and one known-bad page through the same batched gate.

// compileCase is one page to compile: the files gowrite.Save wrote for it.
type compileCase struct {
	name  string
	files map[string][]byte
}

// savedPage writes a document through the real save path and returns the
// files it wrote, ready for compileBatch.
//
// gowrite.Save is used rather than pagegen.EmitPage because Save writes the
// pair: the .glimmer.go holding Build(), and the sibling declaring the receiver
// struct it hangs off. Compiling only half would fail on an undefined type and
// prove nothing.
func savedPage(t *testing.T, name string, doc *models.Document, reg *catalog.Registry, stem string) compileCase {
	t.Helper()
	// The package name gowrite derives comes from the directory's base name, so
	// the directory needs one that is a Go identifier — t.TempDir()'s numeric
	// leaf would make it fall back to "main" and fail for want of a main func.
	dir := filepath.Join(t.TempDir(), "pagetc")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("temp dir: %v", err)
	}
	if err := gowrite.Save(filepath.Join(dir, stem+".glimmer.go"), doc, reg); err != nil {
		t.Fatalf("%s: gowrite.Save: %v", name, err)
	}
	sources, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil || len(sources) == 0 {
		t.Fatalf("%s: nothing was written to %s (err=%v)", name, dir, err)
	}
	files := map[string][]byte{}
	for _, s := range sources {
		body, err := os.ReadFile(s)
		if err != nil {
			t.Fatal(err)
		}
		files[filepath.Base(s)] = body
	}
	return compileCase{name: name, files: files}
}

// overlayDir is the module-root directory the batched packages are mapped
// under. It exists only in the go build -overlay, never on disk: a package
// written into the module tree races every test that walks the tree and, if
// a run is killed before cleanup, breaks go build ./....
const overlayDir = "zz_pagetc_overlay"

var nonPathChar = regexp.MustCompile(`[^a-z0-9]+`)

// compileBatch compiles every case with one go build, in the garnish module,
// so the emitted imports resolve against the same glimmer the designer runs.
// Each case is its own package and the compiler reports each one's errors
// under its own import path; the result maps a failing case's name to the
// compiler's complaint followed by the case's source — a compiler error naming
// a temp path is unreadable on its own, and the file is deleted when the test
// ends. A complaint no case can be named for fails the test outright.
func compileBatch(t *testing.T, cases []compileCase) map[string]string {
	t.Helper()
	root := moduleRoot(t)
	if _, err := os.Stat(filepath.Join(root, overlayDir)); err == nil {
		t.Fatalf("%s exists in the module tree; the overlay package must never be on disk", overlayDir)
	}
	tmp := t.TempDir()
	overlayPath := filepath.Join(tmp, "overlay.json")
	replace := map[string]string{}
	owner := map[string]string{} // package dir -> case name
	args := []string{"build", "-overlay", overlayPath}
	for i, c := range cases {
		dir := fmt.Sprintf("c%03d_%s", i, strings.Trim(nonPathChar.ReplaceAllString(strings.ToLower(c.name), "_"), "_"))
		owner[dir] = c.name
		if err := os.MkdirAll(filepath.Join(tmp, dir), 0o755); err != nil {
			t.Fatal(err)
		}
		for name, body := range c.files {
			real := filepath.Join(tmp, dir, name)
			if err := os.WriteFile(real, body, 0o644); err != nil {
				t.Fatal(err)
			}
			replace[filepath.Join(root, overlayDir, dir, name)] = real
		}
		args = append(args, "./"+overlayDir+"/"+dir)
	}
	overlay, err := json.Marshal(map[string]any{"Replace": replace})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(overlayPath, overlay, 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", args...)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err == nil {
		return nil
	}

	// Attribute each line to the case whose package it names: a "# <import
	// path>" header, or a file position under the case's directory.
	byCase := map[string]*strings.Builder{}
	current := ""
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if hdr, ok := strings.CutPrefix(line, "# "); ok {
			current = ""
			if strings.Contains(hdr, overlayDir+"/") {
				current = owner[path.Base(hdr)]
			}
		}
		who := current
		for dir, name := range owner {
			if strings.Contains(line, overlayDir+"/"+dir+"/") {
				who = name
			}
		}
		if who == "" {
			continue
		}
		if byCase[who] == nil {
			byCase[who] = &strings.Builder{}
		}
		byCase[who].WriteString(line + "\n")
	}
	if len(byCase) == 0 {
		t.Fatalf("the batched build failed and named no case: %v\n%s", err, out)
	}
	failed := map[string]string{}
	for _, c := range cases {
		b := byCase[c.name]
		if b == nil {
			continue
		}
		names := make([]string, 0, len(c.files))
		for name := range c.files {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			b.WriteString("--- " + name + " ---\n")
			b.Write(c.files[name])
		}
		failed[c.name] = b.String()
	}
	return failed
}

// moduleRoot returns the garnish module directory (the nearest go.mod above
// the test's working directory).
func moduleRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("no go.mod above the test directory")
		}
		dir = parent
	}
}

// requireBatchCompiles compiles cases in one build and reports each failure
// under the case's own subtest.
func requireBatchCompiles(t *testing.T, what string, cases []compileCase) {
	t.Helper()
	failed := compileBatch(t, cases)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if bad, ok := failed[c.name]; ok {
				t.Errorf("%s %q does not compile:\n%s", what, c.name, bad)
			}
		})
	}
}

func skipUnlessCompilerAvailable(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go toolchain on PATH")
	}
}

// skipCompileInShort makes test full-tier only, naming its -short stand-in.
func skipCompileInShort(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skipf("%s compiles every case and is full-tier only; under -short "+
			"TestCompileGateActuallyRejectsBadCode compiles a representative page "+
			"and a known-bad one through the same batched gate", t.Name())
	}
}

// Every template must produce a page that actually builds. This is the
// strongest statement available about what the picker creates: not that it
// parses, not that it reads back, but that the file the designer writes is one
// the designer can then open.
func TestEveryTemplateCompiles(t *testing.T) {
	skipCompileInShort(t)
	skipUnlessCompilerAvailable(t)

	var cases []compileCase
	for _, tmpl := range All() {
		reg := catalog.New()
		inst, _, err := Instantiate(reg, tmpl, "sample_page")
		if err != nil {
			t.Fatalf("template %q: instantiate: %v", tmpl.ID, err)
		}
		cases = append(cases, savedPage(t, tmpl.ID, inst.Page.Document, reg, "sample_page"))
	}
	requireBatchCompiles(t, "the page emitted by template", cases)
}

// troublesomeNames are the names that used to emit unbuildable files. Each is
// something a person could type into the new-page dialog, and every one of
// them reached the Go emitter before pageStem was introduced.
var troublesomeNames = []string{
	// Shadow a package the emitted file imports. These are the ones a
	// parse-only gate lets through.
	"layout", "theme", "catalog", "core", "inputs",
	// Go keywords: the receiver variable is named after the type.
	"type", "func", "range", "select", "package", "var", "map",
	// Normalise to nothing, or start with a digit.
	"é", "🙂", "--", "123", "123abc",
	// Ordinary, as a control.
	"Customer Edit", "orders",
}

// namedListDetail instantiates list-detail under a page name the way the
// new-page dialog does, and returns the saved files to compile.
func namedListDetail(t *testing.T, tmpl Template, name string) compileCase {
	t.Helper()
	stem := pagegen.PageStem(name)
	reg := catalog.New()
	inst, _, err := Instantiate(reg, tmpl, name)
	if err != nil {
		t.Fatalf("name %q: instantiate: %v", name, err)
	}
	// The document and the file it is written to must agree, or the
	// receiver the sibling declares is not the one Build() hangs off.
	if inst.Page.FileName != stem+".glimmer.go" {
		t.Fatalf("name %q: stem %q but document says %q", name, stem, inst.Page.FileName)
	}
	return savedPage(t, name, inst.Page.Document, reg, stem)
}

// The keyword cases fail to parse, so the parse gate covers them; the qualifier
// cases parse and fail to compile, so only this test covers them.
func TestTroublesomePageNamesCompile(t *testing.T) {
	skipCompileInShort(t)
	skipUnlessCompilerAvailable(t)

	tmpl, ok := Get("list-detail")
	if !ok {
		t.Skip("list-detail not registered")
	}
	// Dedupe by the stem the name resolves to: several of these deliberately
	// collapse onto "page", and compiling it five times proves nothing extra.
	seen := map[string]bool{}
	var cases []compileCase
	for _, name := range troublesomeNames {
		stem := pagegen.PageStem(name)
		if seen[stem] {
			continue
		}
		seen[stem] = true
		cases = append(cases, namedListDetail(t, tmpl, name))
	}
	requireBatchCompiles(t, "a page named", cases)
}

// The picker offers two starting points that are not templates at all. They go
// through the same emitter and the same file naming, so they need the same
// proof — the blank dialog especially, since its root is a different base type.
func TestBlankStartingPointsCompile(t *testing.T) {
	skipCompileInShort(t)
	skipUnlessCompilerAvailable(t)

	cases := []compileCase{
		savedPage(t, "blank", models.New(), catalog.New(), "untitled"),
		savedPage(t, "blank dialog", models.NewDialog(), catalog.New(), "untitled"),
	}
	requireBatchCompiles(t, "the starting point", cases)
}

// A guard on the guard, and the -short stand-in for the tests above.
//
// Those tests would pass vacuously if compileBatch always returned nothing — if
// the toolchain were missing, the arguments were wrong, the working directory
// resolved outside the module, or one case's failure were blamed on another.
// So this builds, in one batch through the same path, a page known to be
// broken in exactly the way the qualifier cases used to be beside a
// representative good one — list-detail named "layout", the qualifier case
// pageStem exists for — and requires the compiler to object to the first, by
// name and with its source, and to accept the second.
func TestCompileGateActuallyRejectsBadCode(t *testing.T) {
	skipUnlessCompilerAvailable(t)

	// A receiver variable shadowing the layout import — the shape a page named
	// "layout" produced before pageStem reserved it. It parses; it must not
	// compile.
	src := `package pagetc

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

type Layout struct{ *core.BaseWidget }

func (layout *Layout) Build() {
	layout.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
}
`
	if err := checkParses(src); err != nil {
		t.Fatalf("the fixture is supposed to parse cleanly: %v", err)
	}
	tmpl, ok := Get("list-detail")
	if !ok {
		t.Fatal("list-detail not registered; the gate has no representative page")
	}
	bad := compileCase{name: "shadowed import", files: map[string][]byte{"shadow.go": []byte(src)}}
	good := namedListDetail(t, tmpl, "layout")

	failed := compileBatch(t, []compileCase{bad, good})
	out, ok := failed[bad.name]
	if !ok {
		t.Fatal("the compile gate accepted a receiver shadowing its own import; " +
			"every other test in this file is passing vacuously")
	}
	if !strings.Contains(out, "NewVerticalLayout") {
		t.Errorf("the compiler objected, but not to the shadowing: %s", out)
	}
	if !strings.Contains(out, "--- shadow.go ---") {
		t.Errorf("a failure must show the case's source: %s", out)
	}
	if msg, ok := failed[good.name]; ok {
		t.Errorf("list-detail named %q does not compile (or was blamed for its neighbour):\n%s", "layout", msg)
	}
}

// checkParses reports whether src is syntactically Go, so the negative fixture
// above can prove it is rejected by the compiler rather than by the parser.
func checkParses(src string) error {
	_, err := parser.ParseFile(token.NewFileSet(), "fixture.go", src, parser.AllErrors)
	return err
}
