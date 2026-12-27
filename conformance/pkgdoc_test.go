package conformance

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// garnishRootForPkgDoc resolves the garnish repo root the same way
// TestConformance does: the test working directory is the conformance
// package directory, so its parent is the repo root.
func garnishRootForPkgDoc(t *testing.T) string {
	t.Helper()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Dir(cwd)
}

// pkgDocSkip reports whether a repo-relative slash path is out of scope for
// the package-docs gate (step 1). Binaries state their invariants in main.go,
// not doc.go; generated and vendored trees are not garnish packages; the
// stray colon directories are not packages either. cards/refscreens is tracked
// reference material with its own doc.go per package, so it is scanned here.
func pkgDocSkip(rel string) bool {
	if rel == "cmd" || strings.HasPrefix(rel, "cmd/") {
		return true
	}
	for _, top := range []string{"docs", "web", "reports", "research_notes"} {
		if rel == top || strings.HasPrefix(rel, top+"/") {
			return true
		}
	}
	for _, seg := range strings.Split(rel, "/") {
		if seg == ".git" || seg == "testdata" || strings.Contains(seg, ":") {
			return true
		}
	}
	return false
}

// missingPackageDocs returns the repo-relative slash paths of package
// directories under root that fail the doc-invariant convention: every
// directory holding at least one non-test .go file must hold a doc.go whose
// parsed package comment contains the **invariant:** line. Directories for
// which skip reports true are not examined. The result is sorted.
func missingPackageDocs(root string, skip func(rel string) bool) ([]string, error) {
	var missing []string
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if !d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return nil
		}
		if rel == "." {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if skip != nil && skip(rel) {
			return filepath.SkipDir
		}
		entries, err := os.ReadDir(path)
		if err != nil {
			return nil
		}
		hasGo := false
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".go") && !strings.HasSuffix(e.Name(), "_test.go") {
				hasGo = true
				break
			}
		}
		if !hasGo {
			return nil
		}
		docPath := filepath.Join(path, "doc.go")
		if _, err := os.Stat(docPath); err != nil {
			missing = append(missing, rel)
			return nil
		}
		f, err := parser.ParseFile(fset, docPath, nil, parser.ParseComments)
		if err != nil || f.Doc == nil || !strings.Contains(f.Doc.Text(), keywordInvariant) {
			missing = append(missing, rel)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(missing)
	return missing, nil
}

// cmdMissingInvariants returns the repo-relative slash paths of cmd/<name>
// directories under root whose non-test files carry no **invariant:** line in
// any package comment or any func main comment. The result is sorted.
func cmdMissingInvariants(root string) ([]string, error) {
	cmdRoot := filepath.Join(root, "cmd")
	entries, err := os.ReadDir(cmdRoot)
	if err != nil {
		return nil, err
	}
	fset := token.NewFileSet()
	var missing []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(cmdRoot, e.Name())
		files, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			continue
		}
		var sources []string
		for _, f := range files {
			if !strings.HasSuffix(f, "_test.go") {
				sources = append(sources, f)
			}
		}
		if len(sources) == 0 {
			continue
		}
		found := false
		for _, src := range sources {
			pf, err := parser.ParseFile(fset, src, nil, parser.ParseComments)
			if err != nil {
				continue
			}
			if pf.Doc != nil && strings.Contains(pf.Doc.Text(), keywordInvariant) {
				found = true
				break
			}
			for _, decl := range pf.Decls {
				fd, ok := decl.(*ast.FuncDecl)
				if !ok || fd.Name.Name != "main" || fd.Recv != nil {
					continue
				}
				if fd.Doc != nil && strings.Contains(fd.Doc.Text(), keywordInvariant) {
					found = true
					break
				}
			}
			if found {
				break
			}
		}
		if !found {
			missing = append(missing, "cmd/"+e.Name())
		}
	}
	sort.Strings(missing)
	return missing, nil
}

// stalePkgDocEntries returns the sorted backlog keys that no longer fail:
// the package now passes, or the directory no longer exists. Both cases mean
// the entry must be deleted.
func stalePkgDocEntries(missing []string, backlog map[string]string) []string {
	bad := map[string]bool{}
	for _, m := range missing {
		bad[m] = true
	}
	var stale []string
	for key := range backlog {
		if !bad[key] {
			stale = append(stale, key)
		}
	}
	sort.Strings(stale)
	return stale
}

// TestEveryGarnishPackageHasADocInvariant holds every garnish package to the
// CLAUDE.md convention glimmer requires of its own code: a doc.go whose
// package comment carries an **invariant:** line. Pre-existing violators are
// listed in pkgDocBacklog; the list is shrink-only, so an unlisted failure
// and a stale listing both fail the test.
func TestEveryGarnishPackageHasADocInvariant(t *testing.T) {
	t.Parallel()
	root := garnishRootForPkgDoc(t)
	missing, err := missingPackageDocs(root, pkgDocSkip)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range missing {
		if _, ok := pkgDocBacklog[m]; !ok {
			t.Errorf("%s: no doc.go with an **invariant:** line (CLAUDE.md convention); "+
				"add one, or the phrase `**invariant:** none — see individual exported symbols.` "+
				"when there honestly is none", m)
		}
	}
	for _, s := range stalePkgDocEntries(missing, pkgDocBacklog) {
		t.Errorf("pkgDocBacklog lists %q, but it now passes (or no longer exists) — remove it", s)
	}
}

// TestEveryCmdPackageStatesAnInvariant holds every cmd/<name>/ binary to the
// conventions.md rule that a whole-program invariant belongs in main.go: the
// non-test files must carry **invariant:** in a package comment or a func
// main comment. Pre-existing violators are listed in cmdInvariantBacklog;
// the list is shrink-only, so an unlisted failure and a stale listing both
// fail the test.
func TestEveryCmdPackageStatesAnInvariant(t *testing.T) {
	t.Parallel()
	root := garnishRootForPkgDoc(t)
	missing, err := cmdMissingInvariants(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range missing {
		if _, ok := cmdInvariantBacklog[m]; !ok {
			t.Errorf("%s: no **invariant:** line in a package comment or func main comment "+
				"(conventions.md: a binary states its invariants in cmd/<binary>/main.go); "+
				"add one, or the phrase `**invariant:** none — see individual exported symbols.` "+
				"when there honestly is none", m)
		}
	}
	for _, s := range stalePkgDocEntries(missing, cmdInvariantBacklog) {
		t.Errorf("cmdInvariantBacklog lists %q, but it now passes (or no longer exists) — remove it", s)
	}
}
