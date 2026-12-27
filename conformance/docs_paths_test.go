package conformance

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// docsPathFinding is one inline-code span under docs/kb that looks like a
// repository path and names no existing file or directory.
type docsPathFinding struct {
	File string
	Line int
	Path string
}

var (
	docPathSuffix = regexp.MustCompile(`\.(go|md|json|sh|yml)$`)
	// docPathSiblings are the sibling checkouts the knowledge base refers to.
	// Their paths are checked only when that sibling directory exists.
	docPathSiblings = []string{"glimmer", "omni", "mci"}
)

// looksLikeDocRepoPath reports whether an inline-code span looks like a
// repository path: contains "/" and ends in a source/markdown/config suffix
// or "/". Globs, placeholders, fragments and absolute URLs are not literal
// paths and are skipped.
func looksLikeDocRepoPath(tok string) bool {
	if tok == "" || !strings.Contains(tok, "/") {
		return false
	}
	if strings.ContainsAny(tok, " \t*<>#{}`") || strings.Contains(tok, "...") || strings.Contains(tok, "://") {
		return false
	}
	if strings.HasPrefix(tok, "/") {
		return false
	}
	return docPathSuffix.MatchString(tok) || strings.HasSuffix(tok, "/")
}

// resolveDocPath resolves one literal repository path against root. A
// sibling-qualified path (../glimmer/..., glimmer/..., etc.) resolves inside
// the sibling checkout; ok is false when that sibling is absent (the path is
// then skipped). A leading garnish/ is stripped because slash-form finding
// keys name this repository from the directory holding both repos.
func resolveDocPath(root, tok string) (target string, check bool) {
	for _, sib := range docPathSiblings {
		prefixes := []string{"../" + sib + "/", sib + "/"}
		for _, prefix := range prefixes {
			if !strings.HasPrefix(tok, prefix) {
				continue
			}
			dir := filepath.Join(root, "..", sib)
			info, err := os.Stat(dir)
			if err != nil || !info.IsDir() {
				return "", false
			}
			rest := strings.TrimPrefix(tok, prefix)
			return filepath.Join(dir, filepath.FromSlash(rest)), true
		}
	}
	if strings.HasPrefix(tok, "../garnish/") {
		return filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(tok, "../garnish/"))), true
	}
	if strings.HasPrefix(tok, "garnish/") {
		return filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(tok, "garnish/"))), true
	}
	return filepath.Join(root, filepath.FromSlash(tok)), true
}

// scanDocPaths walks docs/kb/**/*.md under root and returns every literal
// repository path in inline code that names no existing file or directory.
func scanDocPaths(root string) ([]docsPathFinding, error) {
	kb := filepath.Join(root, "docs", "kb")
	var findings []docsPathFinding
	err := filepath.WalkDir(kb, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(d.Name(), ".md") {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		for lineNo, line := range stripDocFences(string(raw)) {
			for _, span := range docInlineCodeSpans(line) {
				tok := strings.TrimSpace(span)
				if !looksLikeDocRepoPath(tok) {
					continue
				}
				target, check := resolveDocPath(root, tok)
				if !check {
					continue
				}
				if _, err := os.Stat(target); err != nil {
					findings = append(findings, docsPathFinding{File: rel, Line: lineNo + 1, Path: tok})
				}
			}
		}
		return nil
	})
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	sort.Slice(findings, func(i, j int) bool {
		if findings[i].File != findings[j].File {
			return findings[i].File < findings[j].File
		}
		return findings[i].Line < findings[j].Line
	})
	return findings, nil
}

// TestDocsPathsExist checks every inline-code span under docs/kb that looks
// like a repository path: it must name an existing file or directory. Paths
// into ../glimmer, ../omni or ../mci are checked only when that sibling is
// present. A historical mention may stay only through docsPathAllowlist with
// an explicit reason.
func TestDocsPathsExist(t *testing.T) {
	t.Parallel()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Dir(cwd)
	findings, err := scanDocPaths(root)
	if err != nil {
		t.Fatal(err)
	}
	allowed := map[string]docsPathAllowance{}
	for _, a := range docsPathAllowlist {
		if strings.TrimSpace(a.Reason) == "" {
			t.Errorf("docsPathAllowlist entry %s %q has no reason", a.File, a.Path)
		}
		key := a.File + "\x00" + a.Path
		if _, dup := allowed[key]; dup {
			t.Errorf("docsPathAllowlist lists %s %q twice", a.File, a.Path)
		}
		allowed[key] = a
	}
	used := map[string]bool{}
	for _, f := range findings {
		key := f.File + "\x00" + f.Path
		if _, ok := allowed[key]; ok {
			used[key] = true
			continue
		}
		t.Errorf("%s:%d: `%s` names no file or directory", f.File, f.Line, f.Path)
	}
	for _, a := range docsPathAllowlist {
		if !used[a.File+"\x00"+a.Path] {
			t.Errorf("docsPathAllowlist entry %s %q matches no finding — remove it", a.File, a.Path)
		}
	}
}

// TestDocsPathsExistSelfTest proves the scanner reports a missing path while
// accepting an existing file/directory and skipping a wildcard.
func TestDocsPathsExistSelfTest(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	kb := filepath.Join(root, "docs", "kb")
	if err := os.MkdirAll(filepath.Join(root, "present"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "present", "file.go"), []byte("package present\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(kb, 0o755); err != nil {
		t.Fatal(err)
	}
	page := "# test\n\n" +
		"Missing `absent/file.go`.\n" +
		"Existing `present/file.go`.\n" +
		"Directory `present/`.\n" +
		"Wildcard `present/*.go`.\n" +
		"In code:\n\n```\n`absent/fenced.go`\n```\n"
	if err := os.WriteFile(filepath.Join(kb, "page.md"), []byte(page), 0o644); err != nil {
		t.Fatal(err)
	}
	findings, err := scanDocPaths(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) != 1 || findings[0].Path != "absent/file.go" {
		t.Fatalf("self-test: got %+v, want exactly absent/file.go", findings)
	}
}
