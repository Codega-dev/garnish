package pages

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/files"
)

// TestExplorerMove_RewritesPackageAcrossDesignDirs reproduces the
// pages/ → cards/ drag that broke the build (mixed `package pages` and
// `package cards` in one directory): the moved .glimmer.go and its companion
// .go must be re-declared into the destination package, with the receiver type
// itself untouched (a move keeps the basename, so no type rename).
func TestExplorerMove_RewritesPackageAcrossDesignDirs(t *testing.T) {
	root := t.TempDir()
	pagesDir := filepath.Join(root, "pages")
	cardsDir := filepath.Join(root, "cards")
	if err := os.MkdirAll(pagesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(cardsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	glimmerPath := filepath.Join(pagesDir, "foo.glimmer.go")
	writeRefFile(t, glimmerPath, "package pages\n\nfunc (f *Foo) Build() {}\n")
	companionPath := filepath.Join(pagesDir, "foo.go")
	writeRefFile(t, companionPath, "package pages\n\ntype Foo struct{}\n\nfunc NewFoo() *Foo { return &Foo{} }\n")
	writeRefFile(t, filepath.Join(cardsDir, "seed.go"), "package cards\n")

	if err := moveExplorerEntries([]files.FileEntry{{Path: glimmerPath}}, cardsDir); err != nil {
		t.Fatalf("move: %v", err)
	}

	movedGlimmer := filepath.Join(cardsDir, "foo.glimmer.go")
	movedCompanion := filepath.Join(cardsDir, "foo.go")
	for _, p := range []string{movedGlimmer, movedCompanion} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("moved file missing on disk: %s (%v)", p, err)
		}
		if got := filePackageClause(t, p); got != "cards" {
			t.Errorf("%s declares package %q, want %q", filepath.Base(p), got, "cards")
		}
	}
	for _, p := range []string{glimmerPath, companionPath} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("source file still on disk after move: %s", p)
		}
	}
	// The type travels unchanged — only the package clause is rewritten.
	for _, tc := range []struct{ path, want string }{
		{movedGlimmer, "func (f *Foo) Build()"},
		{movedCompanion, "type Foo struct"},
		{movedCompanion, "func NewFoo() *Foo"},
	} {
		src, err := os.ReadFile(tc.path)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(src), tc.want) {
			t.Errorf("%s lost %q during the move", filepath.Base(tc.path), tc.want)
		}
	}
	assertUniformPackages(t, cardsDir)
	assertUniformPackages(t, pagesDir)
}

// TestExplorerMove_SamePackageMovePreservesContent covers the common case: a
// move within one package must relocate the pair byte-for-byte (the package
// rewrite is a no-op, and no other line may change).
func TestExplorerMove_SamePackageMovePreservesContent(t *testing.T) {
	root := t.TempDir()
	srcDir := filepath.Join(root, "pages")
	dstDir := filepath.Join(root, "pages", "sub")
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeRefFile(t, filepath.Join(dstDir, "seed.go"), "package pages\n")
	glimmerSrc := "package pages\n\nfunc (f *Bar) Build() {}\n"
	companionSrc := "package pages\n\ntype Bar struct{}\n\nfunc NewBar() *Bar { return &Bar{} }\n"
	writeRefFile(t, filepath.Join(srcDir, "bar.glimmer.go"), glimmerSrc)
	writeRefFile(t, filepath.Join(srcDir, "bar.go"), companionSrc)

	if err := moveExplorerEntries([]files.FileEntry{{Path: filepath.Join(srcDir, "bar.glimmer.go")}}, dstDir); err != nil {
		t.Fatalf("move: %v", err)
	}

	for _, tc := range []struct{ name, want string }{
		{"bar.glimmer.go", glimmerSrc},
		{"bar.go", companionSrc},
	} {
		got, err := os.ReadFile(filepath.Join(dstDir, tc.name))
		if err != nil {
			t.Fatalf("read moved %s: %v", tc.name, err)
		}
		if string(got) != tc.want {
			t.Errorf("moved %s changed content:\n got: %q\nwant: %q", tc.name, got, tc.want)
		}
	}
}

// TestExplorerMove_RefusesOverwrite guards the drop-onto-same-name case: the
// move must fail before anything moves, leaving source and destination intact.
func TestExplorerMove_RefusesOverwrite(t *testing.T) {
	root := t.TempDir()
	pagesDir := filepath.Join(root, "pages")
	cardsDir := filepath.Join(root, "cards")
	if err := os.MkdirAll(pagesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(cardsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeRefFile(t, filepath.Join(pagesDir, "foo.glimmer.go"), "package pages\n\nfunc (f *Foo) Build() {}\n")
	writeRefFile(t, filepath.Join(pagesDir, "foo.go"), "package pages\n\ntype Foo struct{}\n")
	writeRefFile(t, filepath.Join(cardsDir, "foo.glimmer.go"), "package cards\n\nfunc (f *Foo) Build() {}\n")

	if err := moveExplorerEntries([]files.FileEntry{{Path: filepath.Join(pagesDir, "foo.glimmer.go")}}, cardsDir); err == nil {
		t.Fatalf("expected a collision error, got nil")
	}
	if _, err := os.Stat(filepath.Join(pagesDir, "foo.glimmer.go")); err != nil {
		t.Errorf("source disturbed by refused move: %v", err)
	}
	if _, err := os.Stat(filepath.Join(pagesDir, "foo.go")); err != nil {
		t.Errorf("companion disturbed by refused move: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(cardsDir, "foo.glimmer.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "package cards") {
		t.Errorf("destination clobbered by refused move:\n%s", got)
	}
}

// TestDesignDirs_SinglePackagePerDir is the filesystem-level safety net for
// moves that bypass the designer entirely (OS file-manager drags, `mv`):
// every directory directly under widgets/, cards/, or pages/ — top level plus
// one sublevel, matching genprojectwidgets' scan depth — must declare a single
// Go package (plus its optional external <pkg>_test), otherwise the build
// fails with "found packages X and Y in ...".
func TestDesignDirs_SinglePackagePerDir(t *testing.T) {
	root := designDirsRepoRoot(t)
	for _, design := range []string{"widgets", "cards", "pages"} {
		base := filepath.Join(root, design)
		assertUniformPackages(t, base)
		entries, err := os.ReadDir(base)
		if err != nil {
			t.Fatalf("read %s: %v", base, err)
		}
		for _, e := range entries {
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") || strings.HasPrefix(e.Name(), "_") || e.Name() == "testdata" {
				continue
			}
			assertUniformPackages(t, filepath.Join(base, e.Name()))
		}
	}
}

// assertUniformPackages fails the test when dir's .go files declare anything
// other than one package and its optional external test companion.
func assertUniformPackages(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read %s: %v", dir, err)
	}
	pkgs := map[string][]string{}
	fset := token.NewFileSet()
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") {
			continue
		}
		if strings.HasPrefix(e.Name(), ".") || strings.HasPrefix(e.Name(), "_") {
			continue // ignored by the go tool
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, e.Name()), nil, parser.PackageClauseOnly)
		if err != nil || f.Name == nil {
			t.Fatalf("parse package clause of %s: %v", filepath.Join(dir, e.Name()), err)
		}
		pkgs[f.Name.Name] = append(pkgs[f.Name.Name], e.Name())
	}
	if len(pkgs) <= 1 {
		return
	}
	if len(pkgs) == 2 {
		names := make([]string, 0, 2)
		for n := range pkgs {
			names = append(names, n)
		}
		if names[0]+"_test" == names[1] || names[1]+"_test" == names[0] {
			return // base package plus its external test package
		}
	}
	t.Errorf("%s declares %d packages (a move left mixed packages behind): %v", dir, len(pkgs), pkgs)
}

// filePackageClause returns the package clause of the Go file at path.
func filePackageClause(t *testing.T, path string) string {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, parser.PackageClauseOnly)
	if err != nil || f.Name == nil {
		t.Fatalf("parse package clause of %s: %v", path, err)
	}
	return f.Name.Name
}

// designDirsRepoRoot walks up from the test working directory to the checkout
// root (the directory holding go.mod).
func designDirsRepoRoot(t *testing.T) string {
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
			t.Fatalf("could not locate go.mod above the test directory")
		}
		dir = parent
	}
}
