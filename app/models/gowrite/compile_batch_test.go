package gowrite_test

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/gowrite"
)

// compileCase is one package handed to compileBatch: the files it holds, by
// base name. The package clause inside them is the case's own business.
type compileCase struct {
	name  string
	files map[string][]byte
}

// overlayDir is the module-root directory the batched packages are mapped
// under. It exists only in the go build -overlay: never on disk. Writing the
// packages into the module tree itself raced every test that walks the tree
// (glimmer-roundtrip read a host.glimmer.go this cleanup had just removed)
// and, when a run was killed before cleanup, left a stray package that broke
// go build ./... and go vet ./....
const overlayDir = "zz_typecheck_overlay"

// compileBatch type-checks every case with one go build, in the garnish
// module, against whichever glimmer the module resolves. Each case is its own
// package, so the compiler reports each one's errors under its own import
// path; the result maps a failing case's name to its complaint followed by
// its source. A complaint no case can be named for fails the test outright.
//
// One go command per test rather than one per case: the build's fixed cost
// (loading the module and glimmer's export data) dominates a page's own.
func compileBatch(t *testing.T, cases []compileCase) map[string]string {
	t.Helper()
	root := moduleRoot(t)
	if _, err := os.Stat(filepath.Join(root, overlayDir)); err == nil {
		t.Fatalf("%s exists in the module tree; the overlay package must never be on disk", overlayDir)
	}
	tmp := t.TempDir()
	replace := map[string]string{}
	dirs := map[string]string{} // package dir -> case name
	args := []string{"build", "-overlay", filepath.Join(tmp, "overlay.json")}
	for i, c := range cases {
		dir := caseDir(i, c.name)
		dirs[dir] = c.name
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
	if err := os.WriteFile(filepath.Join(tmp, "overlay.json"), overlay, 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", args...)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err == nil {
		return nil
	}

	// Attribute each line of the complaint to the case whose package it names:
	// a "# <import path>" header, or a file position under the case's dir.
	byCase := map[string]*strings.Builder{}
	current := ""
	var stray strings.Builder
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if hdr, ok := strings.CutPrefix(line, "# "); ok {
			current = dirs[filepath.Base(hdr)]
			if !strings.Contains(hdr, overlayDir) {
				current = ""
			}
		}
		owner := current
		for dir, name := range dirs {
			if strings.Contains(line, overlayDir+"/"+dir+"/") {
				owner = name
			}
		}
		if owner == "" {
			stray.WriteString(line + "\n")
			continue
		}
		if byCase[owner] == nil {
			byCase[owner] = &strings.Builder{}
		}
		byCase[owner].WriteString(line + "\n")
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

var nonIdent = regexp.MustCompile(`[^a-z0-9]+`)

// caseDir is a package directory for case i: an import-path-safe rendering of
// its name, prefixed with its index so two names that normalise alike differ.
func caseDir(i int, name string) string {
	return fmt.Sprintf("c%02d_%s", i, strings.Trim(nonIdent.ReplaceAllString(strings.ToLower(name), "_"), "_"))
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

// emittedCase is src emitted as package pages next to a minimal receiver
// declaration. No goimports pass runs: the emitted import block is all the
// compiler sees.
func emittedCase(name string, src []byte) compileCase {
	recv := "package pages\n\nimport \"github.com/ricochet2200/glimmer/core\"\n\ntype Host struct{ *core.BaseWidget }\n"
	return compileCase{name: name, files: map[string][]byte{"host.go": []byte(recv), "host.glimmer.go": src}}
}

// savedCase writes doc through the designer's save — Save then CleanImports,
// as pages.saveDoc does — into a directory named pkg, and returns the files it
// wrote: the .glimmer.go and the sibling declaring its receiver.
func savedCase(t *testing.T, name string, doc *models.Document, reg *catalog.Registry, pkg, stem string) compileCase {
	t.Helper()
	dir := filepath.Join(t.TempDir(), pkg)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, stem+".glimmer.go")
	if err := gowrite.Save(path, doc, reg); err != nil {
		t.Fatalf("%s: gowrite.Save: %v", name, err)
	}
	if err := gowrite.CleanImports(path); err != nil {
		t.Fatalf("%s: gowrite.CleanImports: %v", name, err)
	}
	sources, _ := filepath.Glob(filepath.Join(dir, "*.go"))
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

// Every import the emitted code needs is written by EmitFile itself: the
// output compiles without a goimports pass. The pages the designer saves with
// conditions on them compile too — these two are the -short stand-ins for the
// compile step of TestConditionPage_SavesCompilesAndReloads and
// TestConditionsPage_SavesCompilesAndReloads, which build their page in the
// full tier only.
//
// Every case is generated first and all of them are type-checked by one go
// build; a failure still names its case and shows its source.
func TestEmitFile_ImportsCompileWithoutGoimports(t *testing.T) {
	type emitted struct {
		name  string
		node  models.NodeJSON
		wants []string
	}
	emits := []emitted{
		{"selection", models.NodeJSON{Type: "SelectableList", ID: "sl", Props: map[string]interface{}{"Mode": "Multi"}},
			[]string{`"github.com/ricochet2200/glimmer/selection"`, "selection.Multi"}},
		{"time", models.NodeJSON{Type: "Calendar", ID: "cal", Props: map[string]interface{}{"opaqueCalls": []interface{}{"SetDisplay(time.Unix(0, 0))"}}},
			[]string{`"time"`, "time.Unix"}},
		{"predicate", models.NodeJSON{Type: "RuleEditor", ID: "re", Props: map[string]interface{}{"opaqueCalls": []interface{}{"SetNode(predicate.Node{})"}}},
			[]string{`"github.com/ricochet2200/glimmer/predicate"`, "predicate.Node"}},
		{"dialogs", models.NodeJSON{Type: "Dialog", ID: "dlg"},
			[]string{`"github.com/ricochet2200/glimmer/dialogs"`, `dialogs.NewDialog("dlg")`}},
		{"goeditor", models.NodeJSON{Type: "GoEditor", ID: "ge"},
			[]string{`"github.com/ricochet2200/glimmer/editors/golang"`, `golang.NewGoEditor("ge")`}},
	}
	var cases []compileCase
	for _, c := range emits {
		doc := models.New()
		doc.AddChild("root", c.node)
		src, err := gowrite.EmitFile(catalog.New(), doc, "pages", "Host")
		if err != nil {
			t.Fatalf("%s: EmitFile: %v", c.name, err)
		}
		for _, w := range c.wants {
			if !strings.Contains(string(src), w) {
				t.Errorf("%s: output lacks %s:\n%s", c.name, w, src)
			}
		}
		if strings.Contains(string(src), "editors.NewGoEditor") {
			t.Errorf("%s: GoEditor must not emit editors.NewGoEditor:\n%s", c.name, src)
		}
		cases = append(cases, emittedCase(c.name, src))
	}
	cond, _, _ := conditionDoc()
	cases = append(cases,
		savedCase(t, "saved condition page", cond, catalog.New(), "condpage", "filters"),
		savedCase(t, "saved conditions page", conditionsDoc(), catalog.New(), "condpage", "board"))

	// A guard on the guard, in the same build: a case that cannot compile
	// must be reported under its own name, with its source, and must not be
	// blamed on its neighbours — or every pass above is vacuous.
	const badName = "known bad"
	cases = append(cases, emittedCase(badName, []byte("package pages\n\nfunc (h *Host) Build() { h.NoSuchMethod() }\n")))

	failed := compileBatch(t, cases)
	msg, ok := failed[badName]
	if !ok {
		t.Fatal("the batched gate accepted a call to a method that does not exist; every case is passing vacuously")
	}
	if !strings.Contains(msg, "NoSuchMethod") || !strings.Contains(msg, "--- host.glimmer.go ---") {
		t.Errorf("a failure must name the error and show the source:\n%s", msg)
	}
	for _, c := range cases[:len(cases)-1] {
		t.Run(c.name, func(t *testing.T) {
			if bad, ok := failed[c.name]; ok {
				t.Errorf("%s does not compile:\n%s", c.name, bad)
			}
		})
	}
}
