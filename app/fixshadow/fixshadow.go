// Package fixshadow compiles a second, pre-fix copy of a patched widget package
// into the same binary, so the review card can rotate between the old widget and
// the new one instantly instead of rebuilding and relaunching.
//
// The trick is that Go is happy to link two packages with the same package name
// at different import paths. A copy of inputs, with one fix reversed out
// of it, gives a second inputs.Badge that coexists with the shipped one and
// paints what the widget did before. render, core and theme are NOT copied, so
// the shadow reads the same live tokens as everything else on screen.
//
// This is a preview mechanism, not a second application. A shadow widget is
// never registered with the catalog and never bound to the document; it exists
// to be looked at next to the real one.
//
// **invariant:** a generated shadow is the package WITHOUT the fix. The patched
// file is restored from the committed source, so what the shadow paints is what
// the widget did before anyone touched it.
// **invariant:** a generated shadow registers nothing. Files whose init() calls
// catalog.Register are dropped, because catalog.Register panics on a duplicate
// name and the shadow shares its process with the original.
// **invariant:** Generate leaves a compilable Dir even when it produces no
// shadows at all, so a build never depends on whether the queue was empty.
package fixshadow

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"example.com/garnish/app/fixset"
	"example.com/garnish/app/review"
	"example.com/omni/platform"
)

// Dir is where generated shadows live, relative to the garnish checkout root.
// Everything under it is disposable: Generate wipes and rewrites it, and it is
// git-ignored.
const Dir = "internal/fixshadow/gen"

// ImportBase is Dir as an import path.
const ImportBase = "example.com/garnish/" + "internal/fixshadow/gen"

// BuildTag guards the generated registry. Everything Generate writes is
// git-ignored, so an ordinary build — a fresh clone, CI, `go test ./...` —
// must not see it: gen/registry.go supplies an empty map under `!fixshadow`,
// and only a supervised review build passes the tag to pick up the real one.
// Without this, importing the registry from the app would break every build
// that hadn't just run the generator.
const BuildTag = "fixshadow"

// shadowDirPrefix marks a directory as generated. It is what tells Generate
// which subdirectories are its own to delete, and it matches the .gitignore
// entry that keeps them out of version control.
const shadowDirPrefix = "fix_"

// unshadowable are the packages every other package links, so a copy of one
// would be ignored by everything except itself. A fix touching these can only be
// reviewed by rebuilding.
var unshadowable = map[string]bool{
	"core":   true,
	"render": true,
	"theme":  true,
	"layout": true,
	"canvas": true,
}

// Shadow is one generated pre-fix package and the widget to build from it.
type Shadow struct {
	BugID  string
	Widget string // catalog widget name, e.g. "Badge"
	Import string // import path of the generated package
	Pkg    string // package name, e.g. "inputs"
	// Call is the constructor call the registry emits, in terms of the shadow
	// package with an `id string` in scope: "NewBadge(id)", "NewFontCard()",
	// or the generated registrar adapter. See constructorFor.
	Call string
}

// Eligible reports the package directory a fix could be shadowed from, and
// whether shadowing is possible at all. The reason is human-facing: it ends up
// in front of someone wondering why one fix toggles instantly and another asks
// to rebuild.
func Eligible(f fixset.Fix) (pkgDir string, reason string) {
	if f.Path == "" {
		return "", "the fix names no file"
	}
	dir := path.Dir(f.Path)
	if unshadowable[dir] {
		return "", dir + " is linked by every other package, so a second copy would be ignored"
	}
	if _, ok := review.ComponentWidget(f.Component); !ok {
		return "", "component " + f.Component + " names no catalog widget"
	}
	return dir, ""
}

// Generate rewrites Dir to hold one pre-fix package per shadowable fix, plus the
// registry that links them into the binary. Fixes it cannot shadow come back as
// skips with a reason; they are not errors, they simply fall back to a rebuild.
//
// roots are the checkouts the binary is built from — always the developer's
// own trees, since grafts compile fixes over the working copy rather than in
// a side directory. sources names the same checkouts: the shadow's siblings
// must match the build (so they come from the tree), while the pre-fix
// version of the fixed file comes from that tree's HEAD commit, which the
// graft never touches — the before with no patch arithmetic.
//
// Call it before building: the generated registry has to exist before the
// compiler looks for it.
func Generate(roots, sources map[string]string, fixes []fixset.Fix) ([]Shadow, []fixset.Skip, error) {
	garnish, ok := roots["garnish"]
	if !ok {
		return nil, nil, fmt.Errorf("no garnish checkout configured")
	}
	out := filepath.Join(garnish, filepath.FromSlash(Dir))
	if err := os.MkdirAll(out, 0o755); err != nil {
		return nil, nil, err
	}
	// Clear the artefacts of the last run, and ONLY those. Wiping the directory
	// would take registry.go with it — the checked-in empty registry every
	// untagged build compiles against — and leave the package with no files at
	// all, which reads as "build constraints exclude all Go files" three
	// packages downstream.
	if err := clearGenerated(out); err != nil {
		return nil, nil, fmt.Errorf("clearing %s: %w", Dir, err)
	}

	var shadows []Shadow
	var skips []fixset.Skip
	for _, f := range fixes {
		s, reason, err := generateOne(roots, sources, out, f, false)
		if err != nil {
			return nil, nil, err
		}
		if reason != "" {
			// Drop whatever was copied before we knew. An unreferenced package
			// left in the tree still gets compiled by ./... — build time spent,
			// and a chance to fail, for something nothing can use.
			if err := os.RemoveAll(filepath.Join(out, slug(f.BugID))); err != nil {
				return nil, nil, err
			}
			skips = append(skips, fixset.Skip{BugID: f.BugID, Reason: "no instant preview: " + reason})
			continue
		}
		shadows = append(shadows, s)
	}

	// A shadow is HEAD's version of the fixed file surrounded by the working
	// tree's version of its siblings. That mix is sound whenever the tree
	// still builds: the graft lives outside the tree, so siblings match
	// the build by construction and only the fixed file differs. A sibling
	// that moved past what the committed before-version defines still
	// makes a Frankenstein package — one that fails the ENTIRE GUI build,
	// with the fixes and without them, which the supervisor then misreads
	// as "your tree is broken". So every shadow must prove it compiles
	// before the registry references it; one that doesn't loses its
	// preview and says why, and the build proceeds.
	kept, gateSkips := compileGate(roots, sources, garnish, out, shadows, fixes)
	skips = append(skips, gateSkips...)

	if err := writeRegistry(out, kept); err != nil {
		return nil, nil, err
	}
	return kept, skips, nil
}

// GeneratedRegistry is the file Generate writes, beside the checked-in
// registry.go it must never touch.
const GeneratedRegistry = "registry_gen.go"

// clearGenerated removes what a previous Generate left: the copied packages and
// the generated registry. Everything else in the directory is version-controlled
// and is not ours to delete.
func clearGenerated(out string) error {
	if err := os.Remove(filepath.Join(out, GeneratedRegistry)); err != nil && !os.IsNotExist(err) {
		return err
	}
	entries, err := os.ReadDir(out)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), shadowDirPrefix) {
			if err := os.RemoveAll(filepath.Join(out, e.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}

func generateOne(roots, sources map[string]string, out string, f fixset.Fix, fromHEAD bool) (Shadow, string, error) {
	pkgDir, reason := Eligible(f)
	if reason != "" {
		return Shadow{}, reason, nil
	}
	root, ok := roots[f.Repo]
	if !ok {
		return Shadow{}, "no checkout configured for repo " + f.Repo, nil
	}
	// Where the BEFORE comes from, which is never the tree being built.
	source, ok := sources[f.Repo]
	if !ok {
		return Shadow{}, "no source checkout configured for repo " + f.Repo, nil
	}
	widget, _ := review.ComponentWidget(f.Component)

	src := filepath.Join(root, filepath.FromSlash(pkgDir))
	pkgName := path.Base(pkgDir)
	dst := filepath.Join(out, slug(f.BugID), pkgName)
	if fromHEAD {
		// Every file from the last commit: self-consistent whenever HEAD
		// builds, at the cost of siblings possibly lagging the live build.
		// Used as the fallback when the exact mix below doesn't compile.
		if err := copyPackageHEAD(source, pkgDir, dst); err != nil {
			return Shadow{}, "cannot read the committed package: " + err.Error(), nil
		}
	} else {
		if err := copyPackage(src, dst); err != nil {
			return Shadow{}, "", err
		}
		// The before version is the file as the developer's checkout has it
		// committed. The graft never touches HEAD, so the committed blob is
		// the before by construction — no patch arithmetic, and no dependence
		// on what is applied where. (Sibling files come from the working
		// tree, which can run ahead; the compile gate catches that and
		// retries in fromHEAD mode.)
		before, err := gitShow(source, f.Path)
		if err != nil {
			return Shadow{}, "cannot read the committed version of " + f.Path + ": " + err.Error(), nil
		}
		if err := os.WriteFile(filepath.Join(dst, path.Base(f.Path)), before, 0o644); err != nil {
			return Shadow{}, "", err
		}
	}

	call, err := constructorFor(dst, widget)
	if err != nil {
		return Shadow{}, "", err
	}
	if call == "" {
		return Shadow{}, fmt.Sprintf("%s has no constructor to preview %s with — no New%s(id string), no New%s(), and no catalog registrar closure",
			pkgName, widget, widget, widget), nil
	}
	return Shadow{
		BugID:  f.BugID,
		Widget: widget,
		Import: ImportBase + "/" + slug(f.BugID) + "/" + pkgName,
		Pkg:    pkgName,
		Call:   call,
	}, "", nil
}

// constructorFor finds a way to build the shadow widget and returns the call
// expression the registry should emit ("" when there is none). Three forms, in
// order of directness:
//
//	New<X>(id string)   — the plain form, called directly.
//	the registrar's New closure — most real constructors take more than an id
//	    (NewButton(id, text), NewAccordion(id, title)); guessing the extras
//	    blind was the old behavior's gap, and the answer was sitting in the
//	    package the whole time: the catalog registrar's New closure IS a
//	    working func(id string) core.Widget for exactly this widget. It is
//	    extracted into a generated adapter before the registrar is dropped.
//	New<X>()            — garnish project widgets (NewFontCard()).
//
// Whatever the form, registrar files are dropped afterwards — a shadow that
// registers panics the catalog on the duplicate name.
func constructorFor(dst, widget string) (string, error) {
	call := ""
	switch {
	case packageContains(dst, "func New"+widget+"(id string)"):
		call = "New" + widget + "(id)"
	default:
		wrote, err := writeRegistrarAdapter(dst, widget)
		if err != nil {
			return "", err
		}
		switch {
		case wrote:
			call = adapterName + "(id)"
		case packageContains(dst, "func New"+widget+"()"):
			call = "New" + widget + "()"
		}
	}
	if err := dropRegistrars(dst); err != nil {
		return "", err
	}
	return call, nil
}

// compileGate returns the shadows that compile, in their exact form when
// possible and rebuilt wholly from HEAD when not, removing what still fails
// and explaining each loss as a skip.
//
// The fast path is one aggregate build of the whole gen tree — when every
// shadow is healthy (the common case) that costs a single go invocation whose
// object cache the GUI build about to happen reuses anyway. Only on failure
// does it bisect per shadow.
//
// The HEAD retry is what keeps instant previews alive while another session
// edits the same packages: the exact shadow (working-tree siblings around the
// committed fixed file) is the truest "before", but a sibling mid-edit can
// reference code the committed file predates. The whole package as of HEAD is
// self-consistent whenever HEAD builds — its siblings merely lag the live
// build, which is a footnote against losing the swap entirely.
//
// A garnish root with no go.mod (test fixtures) skips the gate: there is
// nothing to build with, and the GUI build is the final judge regardless.
func compileGate(roots, sources map[string]string, garnishRoot, out string, shadows []Shadow, fixes []fixset.Fix) ([]Shadow, []fixset.Skip) {
	if len(shadows) == 0 {
		return shadows, nil
	}
	if _, err := os.Stat(filepath.Join(garnishRoot, "go.mod")); err != nil {
		return shadows, nil
	}
	if goBuildDir(garnishRoot, "./"+Dir+"/...") == nil {
		return shadows, nil
	}

	fixByID := map[string]fixset.Fix{}
	for _, f := range fixes {
		fixByID[f.BugID] = f
	}

	var kept []Shadow
	var skips []fixset.Skip
	for _, s := range shadows {
		pattern := "./" + Dir + "/" + slug(s.BugID) + "/..."
		err := goBuildDir(garnishRoot, pattern)
		if err == nil {
			kept = append(kept, s)
			continue
		}

		// Retry from HEAD before giving up.
		if f, ok := fixByID[s.BugID]; ok {
			if rmErr := os.RemoveAll(filepath.Join(out, slug(s.BugID))); rmErr == nil {
				if retried, reason, genErr := generateOne(roots, sources, out, f, true); genErr == nil && reason == "" {
					if goBuildDir(garnishRoot, pattern) == nil {
						kept = append(kept, retried)
						skips = append(skips, fixset.Skip{BugID: s.BugID,
							Reason: "instant preview built from the last commit: a sibling file has uncommitted edits the committed before-version predates"})
						continue
					}
				}
			}
		}

		if rmErr := os.RemoveAll(filepath.Join(out, slug(s.BugID))); rmErr != nil {
			// Leaving the broken package on disk would re-break the build the
			// gate exists to protect; surface it as the skip reason instead.
			err = rmErr
		}
		skips = append(skips, fixset.Skip{BugID: s.BugID,
			Reason: "no instant preview: the pre-fix copy does not compile, from the working tree or from HEAD: " +
				firstLine(err.Error())})
	}
	return kept, skips
}

// goBuildDir builds one package pattern under root, returning the compiler's
// output as the error.
func goBuildDir(root, pattern string) error {
	cmd := exec.Command("go", "build", pattern)
	cmd.Dir = root
	cmd.Env = childGoEnv(root)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%s", strings.TrimSpace(string(out)))
	}
	return nil
}

// childGoEnv returns the environment for a child `go` command run in dir.
//
// The gate builds with GOFLAGS=-modfile=go.gate.mod so the checkout resolves
// its siblings to the plan's worktrees. That flag names a file in the module
// root, so a child build in any other directory (a TempDir fixture with its
// own go.mod) fails with "go: open go.gate.mod: no such file or directory".
// A relative -modfile the child directory does not contain is dropped; the
// fixture has its own module. When the child directory holds the modfile
// (the real checkout under the gate) the flags pass through untouched.
func childGoEnv(dir string) []string {
	env := platform.Environ()
	goflagsIdx := -1
	var flags string
	for i, kv := range env {
		if strings.HasPrefix(kv, "GOFLAGS=") {
			goflagsIdx = i
			flags = strings.TrimPrefix(kv, "GOFLAGS=")
			break
		}
	}
	if goflagsIdx == -1 || strings.TrimSpace(flags) == "" {
		return env
	}
	toks := strings.Fields(flags)
	kept := make([]string, 0, len(toks))
	modfile := ""
	bareModfile := false
	for _, t := range toks {
		switch {
		case bareModfile:
			modfile = t
			bareModfile = false
		case t == "-modfile":
			bareModfile = true
		case strings.HasPrefix(t, "-modfile="):
			modfile = strings.TrimPrefix(t, "-modfile=")
		default:
			kept = append(kept, t)
		}
	}
	if modfile == "" {
		return env
	}
	candidate := modfile
	if !filepath.IsAbs(candidate) {
		candidate = filepath.Join(dir, modfile)
	}
	if st, err := os.Stat(candidate); err == nil && !st.IsDir() &&
		filepath.Clean(filepath.Dir(candidate)) == filepath.Clean(dir) {
		return env
	}
	out := make([]string, 0, len(env))
	for i, kv := range env {
		if i == goflagsIdx {
			if len(kept) == 0 {
				continue
			}
			kv = "GOFLAGS=" + strings.Join(kept, " ")
		}
		out = append(out, kv)
	}
	return out
}

// firstLine trims a multi-line compiler dump to the line a skip report can
// carry.
func firstLine(s string) string {
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") {
			return line
		}
	}
	return s
}

// copyPackage copies a package's .go files, skipping tests. Subdirectories are
// separate packages and are not part of this one, so they are not copied.
func copyPackage(src, dst string) error {
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return fmt.Errorf("reading %s: %w", src, err)
	}
	n := 0
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(src, name))
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dst, name), data, 0o644); err != nil {
			return err
		}
		n++
	}
	if n == 0 {
		return fmt.Errorf("%s holds no non-test Go files", src)
	}
	return nil
}

// adapterName is the exported constructor the registrar adapter file declares.
const adapterName = "FixshadowBefore"

// packageContains reports whether any Go file in dir contains the literal text.
func packageContains(dir, text string) bool {
	want := []byte(text)
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err == nil && bytes.Contains(data, want) {
			return true
		}
	}
	return false
}

// writeRegistrarAdapter finds the widget's `New:` closure in the package's
// catalog registrar and re-emits it as an exported constructor, reporting
// whether it did. The closure is the one construction KNOWN to produce a
// previewable instance — it is what the palette itself builds — so nothing has
// to guess what NewButton's second argument should be.
//
// The generated file carries only the imports the closure body actually
// references (plus core for the signature), because inheriting the registrar's
// import block would leave catalog imported and unused — a compile error in
// the very package the compile gate would then throw away.
func writeRegistrarAdapter(dir, widget string) (bool, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false, err
	}
	for _, e := range entries {
		p := filepath.Join(dir, e.Name())
		data, err := os.ReadFile(p)
		if err != nil {
			return false, err
		}
		if !bytes.Contains(data, []byte("catalog.Register")) {
			continue
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, e.Name(), data, 0)
		if err != nil {
			continue // a registrar that doesn't parse can't be adapted; other forms may still work
		}
		closure := registrarNewClosure(file, widget)
		if closure == nil {
			continue
		}

		var body bytes.Buffer
		if err := printer.Fprint(&body, fset, closure); err != nil {
			return false, err
		}

		var b strings.Builder
		b.WriteString("// Code generated by app/fixshadow. DO NOT EDIT.\n\n")
		fmt.Fprintf(&b, "package %s\n\n", file.Name.Name)
		b.WriteString("import (\n")
		b.WriteString("\tcore \"github.com/ricochet2200/glimmer/core\"\n")
		for _, spec := range importsUsedBy(file, closure) {
			b.WriteString("\t" + spec + "\n")
		}
		b.WriteString(")\n\n")
		fmt.Fprintf(&b, "// %s builds this widget exactly as its catalog registrar does — the\n", adapterName)
		b.WriteString("// only construction known to yield a previewable instance when the plain\n")
		b.WriteString("// constructor needs more than an id.\n")
		fmt.Fprintf(&b, "var %s func(id string) core.Widget = %s\n", adapterName, body.String())

		out := []byte(b.String())
		if formatted, ferr := format.Source(out); ferr == nil {
			out = formatted
		}
		if err := os.WriteFile(filepath.Join(dir, "fixshadow_ctor_gen.go"), out, 0o644); err != nil {
			return false, err
		}
		return true, nil
	}
	return false, nil
}

// registrarNewClosure returns the FuncLit assigned to New in the
// catalog.Widget literal whose Name is widget, or nil.
func registrarNewClosure(file *ast.File, widget string) *ast.FuncLit {
	var found *ast.FuncLit
	ast.Inspect(file, func(n ast.Node) bool {
		if found != nil {
			return false
		}
		lit, ok := n.(*ast.CompositeLit)
		if !ok {
			return true
		}
		var isWidget bool
		var closure *ast.FuncLit
		for _, el := range lit.Elts {
			kv, ok := el.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			key, ok := kv.Key.(*ast.Ident)
			if !ok {
				continue
			}
			switch key.Name {
			case "Name":
				if s, ok := kv.Value.(*ast.BasicLit); ok && s.Value == `"`+widget+`"` {
					isWidget = true
				}
			case "New":
				if fl, ok := kv.Value.(*ast.FuncLit); ok {
					closure = fl
				}
			}
		}
		if isWidget && closure != nil {
			found = closure
			return false
		}
		return true
	})
	return found
}

// importsUsedBy returns the file's import specs (rendered) whose package name
// the closure body references through a selector — theme in
// `NewButtonGroup(id, theme.ButtonFilled)`. core is excluded; the adapter
// always imports it under its own name.
func importsUsedBy(file *ast.File, closure *ast.FuncLit) []string {
	used := map[string]bool{}
	ast.Inspect(closure, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if id, ok := sel.X.(*ast.Ident); ok {
				used[id.Name] = true
			}
		}
		return true
	})

	var out []string
	for _, imp := range file.Imports {
		pathValue := strings.Trim(imp.Path.Value, `"`)
		name := path.Base(pathValue)
		if imp.Name != nil {
			name = imp.Name.Name
		}
		if !used[name] || pathValue == "github.com/ricochet2200/glimmer/core" {
			continue
		}
		if imp.Name != nil {
			out = append(out, imp.Name.Name+" "+imp.Path.Value)
		} else {
			out = append(out, imp.Path.Value)
		}
	}
	return out
}

// copyPackageHEAD writes the package's committed (HEAD) Go files into dst —
// the whole package as of the last commit, not a working-tree mix.
func copyPackageHEAD(root, pkgDir, dst string) error {
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	// The trailing slash matters: without it ls-tree returns the tree entry
	// itself ("inputs") rather than the files inside it, and the copy
	// silently writes nothing.
	cmd := exec.Command("git", "ls-tree", "--name-only", "HEAD", "--", pkgDir+"/")
	cmd.Dir = root
	listing, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("git ls-tree %s: %w", pkgDir, err)
	}
	n := 0
	for _, rel := range strings.Fields(string(listing)) {
		name := path.Base(rel)
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		data, err := gitShow(root, rel)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dst, name), data, 0o644); err != nil {
			return err
		}
		n++
	}
	if n == 0 {
		return fmt.Errorf("%s holds no non-test Go files at HEAD", pkgDir)
	}
	return nil
}

// registrarInit matches a file that registers with the catalog from an init().
// Detected rather than listed by name: the set of registering files is a glimmer
// detail that will drift, and a missed one is a panic at startup, not a compile
// error.
var registrarInit = regexp.MustCompile(`(?m)^func init\(\)`)

func dropRegistrars(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		p := filepath.Join(dir, e.Name())
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if !registrarInit.Match(data) {
			continue
		}
		if !bytes.Contains(data, []byte("catalog.Register")) {
			continue
		}
		if err := os.Remove(p); err != nil {
			return err
		}
	}
	return nil
}

func gitShow(root, path string) ([]byte, error) {
	cmd := exec.Command("git", "show", "HEAD:"+path)
	cmd.Dir = root
	var out, errBuf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errBuf
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errBuf.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("%s", msg)
	}
	return out.Bytes(), nil
}

var unsafeChars = regexp.MustCompile(`[^a-z0-9]+`)

// slug turns a bug id into something usable as a Go directory and import path
// element. A leading letter is forced because an import path element starting
// with a digit is legal but reads as a mistake.
func slug(id string) string {
	s := unsafeChars.ReplaceAllString(strings.ToLower(id), "_")
	s = strings.Trim(s, "_")
	if s == "" {
		return strings.TrimSuffix(shadowDirPrefix, "_")
	}
	return shadowDirPrefix + s
}

// writeRegistry emits the map the app reads to build a pre-fix widget. It is
// always written, even empty: the package has to compile either way.
func writeRegistry(out string, shadows []Shadow) error {
	var b strings.Builder
	b.WriteString("// Code generated by app/fixshadow. DO NOT EDIT.\n\n")
	// Behind a build tag, and never committed. This file imports the copied
	// packages, which are git-ignored — so without the tag an ordinary
	// `go build ./...` or a fresh clone would fail on imports that aren't there.
	// registry.go carries the empty map for every build that isn't a review run.
	b.WriteString("//go:build " + BuildTag + "\n\n")
	b.WriteString("// Package gen links one pre-fix copy of a widget package per queued fix, so\n")
	b.WriteString("// the review card can show the old widget beside the new one without a rebuild.\n")
	b.WriteString("package gen\n\n")
	b.WriteString("import (\n\t\"github.com/ricochet2200/glimmer/core\"\n")
	for i, s := range shadows {
		fmt.Fprintf(&b, "\tshadow%d %q\n", i, s.Import)
	}
	b.WriteString(")\n\n")
	b.WriteString("// Before maps a bug id to a constructor for that widget as it was BEFORE the\n")
	b.WriteString("// fix. A bug with no entry has no instant preview and needs a rebuild to\n")
	b.WriteString("// compare — see fixshadow.Eligible for why.\n")
	b.WriteString("var Before = map[string]func(id string) core.Widget{\n")
	for i, s := range shadows {
		fmt.Fprintf(&b, "\t%q: func(id string) core.Widget { _ = id; return shadow%d.%s },\n", s.BugID, i, s.Call)
	}
	b.WriteString("}\n")
	return os.WriteFile(filepath.Join(out, GeneratedRegistry), []byte(b.String()), 0o644)
}
