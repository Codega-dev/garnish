package fixshadow

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/fixset"

	// Eligible resolves a component path to a catalog widget name, and the
	// catalog is populated by glimmer/inputs' init(). The app links that
	// package as a matter of course; a test binary has to ask for it.
	_ "github.com/ricochet2200/glimmer/inputs"
)

// A fake glimmer/inputs: one widget file the fix patches, one registering file
// that must not survive into the copy, and one ordinary file that must.
const (
	widgetBefore = "package inputs\n\nfunc NewBadge(id string) *Badge { return &Badge{tone: \"Error\"} }\n\ntype Badge struct{ tone string }\n"
	widgetAfter  = "package inputs\n\nfunc NewBadge(id string) *Badge { return &Badge{tone: \"Primary\"} }\n\ntype Badge struct{ tone string }\n"
	registrar    = "package inputs\n\nimport \"github.com/ricochet2200/glimmer/catalog\"\n\nfunc init() { catalog.Register(catalog.Widget{Name: \"Badge\"}) }\n"
	helper       = "package inputs\n\nfunc unrelated() int { return 1 }\n"
)

// newGlimmerRepo builds a repo whose committed glimmer/inputs is the BEFORE
// version, then leaves the AFTER version in the working tree — exactly the state
// fixset.Sync produces once it has applied a fix.
func newGlimmerRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "inputs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, dir, "badge.go", widgetBefore)
	write(t, dir, "catalog_register.go", registrar)
	write(t, dir, "helper.go", helper)
	write(t, dir, "badge_test.go", "package inputs\n")

	for _, args := range [][]string{
		{"init"}, {"config", "user.email", "t@example.com"}, {"config", "user.name", "T"},
		{"add", "."}, {"commit", "-m", "init"},
	} {
		git(t, root, args...)
	}
	write(t, dir, "badge.go", widgetAfter) // the fix, as Sync would have applied it
	return root
}

func git(t *testing.T, root string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func demoFix() fixset.Fix {
	return fixset.Fix{
		BugID: "bug-1", Repo: "glimmer",
		Path:      "inputs/badge.go",
		Component: "glimmer/inputs/badge",
		Summary:   "use Primary",
	}
}

func roots(t *testing.T, glimmer string) map[string]string {
	return map[string]string{"glimmer": glimmer, "garnish": t.TempDir()}
}

// The whole point: the generated copy must be the widget as it was BEFORE the
// fix. If it came out matching the working tree there would be two identical
// widgets and nothing to compare.
func TestGenerate_ShadowIsThePreFixVersion(t *testing.T) {
	glimmer := newGlimmerRepo(t)
	r := roots(t, glimmer)

	shadows, skips, err := Generate(r, r, []fixset.Fix{demoFix()})
	if err != nil {
		t.Fatal(err)
	}
	if len(shadows) != 1 {
		t.Fatalf("expected one shadow, got %d (skips %+v)", len(shadows), skips)
	}

	dir := filepath.Join(r["garnish"], filepath.FromSlash(Dir), slug("bug-1"), "inputs")
	got := read(t, filepath.Join(dir, "badge.go"))
	if !strings.Contains(got, `"Error"`) {
		t.Errorf("shadow badge.go is not the pre-fix version:\n%s", got)
	}
	if strings.Contains(got, `"Primary"`) {
		t.Errorf("shadow badge.go carries the fix — there is nothing to compare:\n%s", got)
	}
}

// catalog.Register panics on a duplicate name, and the shadow shares its process
// with the original — so a copied registering file is a crash at startup, not a
// compile error. This is the one failure the copy MUST prevent.
func TestGenerate_DropsRegisteringFilesButKeepsTheRest(t *testing.T) {
	glimmer := newGlimmerRepo(t)
	r := roots(t, glimmer)
	if _, _, err := Generate(r, r, []fixset.Fix{demoFix()}); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(r["garnish"], filepath.FromSlash(Dir), slug("bug-1"), "inputs")

	if _, err := os.Stat(filepath.Join(dir, "catalog_register.go")); !os.IsNotExist(err) {
		t.Error("a file registering with the catalog survived into the shadow — this panics at startup")
	}
	if _, err := os.Stat(filepath.Join(dir, "helper.go")); err != nil {
		t.Error("an ordinary package file was dropped; the copy must stay complete enough to compile")
	}
	if _, err := os.Stat(filepath.Join(dir, "badge_test.go")); !os.IsNotExist(err) {
		t.Error("a test file was copied into the shadow")
	}
}

// A fix in core/render/theme/layout cannot be shadowed: every other package
// links the original, so the copy would be ignored. Say so rather than emit
// something that silently previews nothing.
func TestEligible_RefusesThePackagesEveryoneLinks(t *testing.T) {
	for _, dir := range []string{"core", "render", "theme", "layout"} {
		f := demoFix()
		f.Path = dir + "/thing.go"
		if _, reason := Eligible(f); reason == "" {
			t.Errorf("%s was accepted for shadowing", dir)
		}
	}
	if _, reason := Eligible(demoFix()); reason != "" {
		t.Errorf("an ordinary widget fix was refused: %s", reason)
	}
}

// A skipped fix must leave nothing behind. An unreferenced package in the tree
// is still compiled by ./..., so it costs build time and can fail, for something
// nothing can use.
func TestGenerate_LeavesNothingBehindForAFixItCannotShadow(t *testing.T) {
	glimmer := newGlimmerRepo(t)
	r := roots(t, glimmer)

	f := demoFix()
	f.Component = "glimmer/inputs/nosuchwidget"

	shadows, skips, err := Generate(r, r, []fixset.Fix{f})
	if err != nil {
		t.Fatal(err)
	}
	if len(shadows) != 0 || len(skips) != 1 {
		t.Fatalf("expected one skip and no shadows, got %d/%d", len(shadows), len(skips))
	}
	if !strings.Contains(skips[0].Reason, "no instant preview") {
		t.Errorf("a skip must say the preview is what's missing, got %q", skips[0].Reason)
	}
	if _, err := os.Stat(filepath.Join(r["garnish"], filepath.FromSlash(Dir), slug(f.BugID))); !os.IsNotExist(err) {
		t.Error("a skipped fix left its copied package in the tree")
	}
}

// Generate owns the copied packages and registry_gen.go, and NOTHING else in
// that directory. registry.go is checked in and is what every untagged build —
// a fresh clone, CI, go test ./... — compiles against. Deleting it emptied the
// package and surfaced three levels away as "build constraints exclude all Go
// files in .../gen", which is not a message that points at this function.
func TestGenerate_NeverDeletesTheCheckedInRegistry(t *testing.T) {
	glimmer := newGlimmerRepo(t)
	r := roots(t, glimmer)
	out := filepath.Join(r["garnish"], filepath.FromSlash(Dir))
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	const committed = "//go:build !fixshadow\n\npackage gen\n"
	write(t, out, "registry.go", committed)

	// Twice: the second run is the one that clears the first run's output.
	for i := 0; i < 2; i++ {
		if _, _, err := Generate(r, r, []fixset.Fix{demoFix()}); err != nil {
			t.Fatal(err)
		}
		if got := read(t, filepath.Join(out, "registry.go")); got != committed {
			t.Fatalf("run %d disturbed the checked-in registry:\n%s", i+1, got)
		}
	}
	// ...while still clearing what it does own.
	stale := filepath.Join(out, shadowDirPrefix+"gone")
	if err := os.MkdirAll(stale, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Generate(r, r, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Error("a previous run's copied package was left behind")
	}
}

// The registry has to compile whether or not anything was generated, or an empty
// queue breaks the build.
func TestGenerate_EmptyQueueStillWritesACompilableRegistry(t *testing.T) {
	r := roots(t, t.TempDir())
	shadows, _, err := Generate(r, r, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(shadows) != 0 {
		t.Fatalf("expected no shadows, got %+v", shadows)
	}
	got := read(t, filepath.Join(r["garnish"], filepath.FromSlash(Dir), "registry_gen.go"))
	for _, want := range []string{"package gen", "var Before = map[string]func(id string) core.Widget{"} {
		if !strings.Contains(got, want) {
			t.Errorf("registry missing %q:\n%s", want, got)
		}
	}
}

// Widgets whose constructor needs more than an id can't be previewed blind. The
// honest outcome is a skip naming the constructor, not a guess.
func TestGenerate_SkipsAWidgetWithNoSimpleConstructor(t *testing.T) {
	glimmer := newGlimmerRepo(t)
	// The shadow is built from the COMMITTED source, so that is where the
	// awkward constructor has to be — changing the working tree would prove
	// nothing.
	dir := filepath.Join(glimmer, "inputs")
	write(t, dir, "badge.go", "package inputs\n\nfunc NewBadge(id string, opts []string) *Badge { return &Badge{} }\n\ntype Badge struct{}\n")
	git(t, glimmer, "commit", "-am", "constructor needs options")

	r := roots(t, glimmer)
	shadows, skips, err := Generate(r, r, []fixset.Fix{demoFix()})
	if err != nil {
		t.Fatal(err)
	}
	if len(shadows) != 0 {
		t.Fatalf("a widget with no New(id) constructor was previewed anyway: %+v", shadows)
	}
	if len(skips) != 1 || !strings.Contains(skips[0].Reason, "constructor") {
		t.Fatalf("expected a skip naming the constructor, got %+v", skips)
	}
}

func read(t *testing.T, p string) string {
	t.Helper()
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// The Frankenstein case, straight from production: a shadow is HEAD's version
// of the fixed file surrounded by WORKING-TREE versions of its siblings, and
// another session's uncommitted sibling edit can reference code the committed
// before-version predates. That shadow once failed the entire GUI build; now
// the gate rebuilds it wholly from HEAD — self-consistent whenever HEAD is —
// and the preview survives, with a note that its siblings lag the live build.
func TestGenerate_RebuildsAShadowFromHEADWhenSiblingsAreMidEdit(t *testing.T) {
	glimmer := newGlimmerRepo(t)
	dir := filepath.Join(glimmer, "inputs")
	write(t, dir, "badge.go", widgetAfter+"\nfunc (b *Badge) Tone() string { return b.tone }\n")
	write(t, dir, "helper.go", "package inputs\n\nfunc unrelated(b *Badge) string { return b.Tone() }\n")

	// The gate needs a module to build in; production always has one, the other
	// fixtures deliberately don't (which is how they opt out of the gate).
	garnish := t.TempDir()
	write(t, garnish, "go.mod", "module example.com/fakegarnish\n\ngo 1.21\n")
	roots := map[string]string{"glimmer": glimmer, "garnish": garnish}

	shadows, skips, err := Generate(roots, roots, []fixset.Fix{demoFix()})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if len(shadows) != 1 {
		t.Fatalf("shadows = %+v, skips = %+v; want the preview recovered from HEAD", shadows, skips)
	}
	noted := false
	for _, s := range skips {
		if s.BugID == "bug-1" && strings.Contains(s.Reason, "built from the last commit") {
			noted = true
		}
	}
	if !noted {
		t.Errorf("the preview silently differs from the live build's siblings — that deserves a line: %+v", skips)
	}
}

// When even HEAD's copy of the package cannot compile, the preview is dropped
// and the build survives — the failure that reached production took the whole
// GUI down instead, with the fixes and without them.
func TestGenerate_DropsAShadowThatDoesNotCompileEvenFromHEAD(t *testing.T) {
	glimmer := newGlimmerRepo(t)
	dir := filepath.Join(glimmer, "inputs")
	// Commit an internally inconsistent package: helper references a method
	// badge.go never defines, at HEAD and in the working tree alike.
	write(t, dir, "helper.go", "package inputs\n\nfunc unrelated(b *Badge) string { return b.Tone() }\n")
	git(t, glimmer, "add", ".")
	git(t, glimmer, "commit", "-m", "broken")
	write(t, dir, "badge.go", widgetAfter)

	garnish := t.TempDir()
	write(t, garnish, "go.mod", "module example.com/fakegarnish\n\ngo 1.21\n")
	roots := map[string]string{"glimmer": glimmer, "garnish": garnish}

	shadows, skips, err := Generate(roots, roots, []fixset.Fix{demoFix()})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if len(shadows) != 0 {
		t.Fatalf("a shadow that cannot compile anywhere was kept: %+v", shadows)
	}
	found := false
	for _, s := range skips {
		if s.BugID == "bug-1" && strings.Contains(s.Reason, "does not compile") {
			found = true
		}
	}
	if !found {
		t.Fatalf("the dropped preview was not explained: %+v", skips)
	}
	if _, err := os.Stat(filepath.Join(garnish, "internal", "fixshadow", "gen", "fix_bug_1")); !os.IsNotExist(err) {
		t.Fatal("the uncompilable shadow directory was left on disk")
	}
	if _, err := os.Stat(filepath.Join(garnish, "internal", "fixshadow", "gen", "registry_gen.go")); err != nil {
		t.Fatalf("no registry written after the gate: %v", err)
	}
}

// A healthy shadow passes the same gate untouched — the gate exists to drop
// the broken, not to make every preview conditional on luck.
func TestGenerate_KeepsACompilingShadowThroughTheGate(t *testing.T) {
	glimmer := newGlimmerRepo(t)
	garnish := t.TempDir()
	write(t, garnish, "go.mod", "module example.com/fakegarnish\n\ngo 1.21\n")
	roots := map[string]string{"glimmer": glimmer, "garnish": garnish}

	shadows, skips, err := Generate(roots, roots, []fixset.Fix{demoFix()})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if len(shadows) != 1 {
		t.Fatalf("shadows = %+v, skips = %+v; want the one healthy shadow kept", shadows, skips)
	}
}
