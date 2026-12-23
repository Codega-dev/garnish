package conformance

import (
	"bytes"
	"go/format"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const ruleGofmt = "gofmt"

// gofmtBacklog is the exact list of tracked Go files gofmt is allowed to
// leave unformatted because this task may not change them: packages being
// removed separately. The list is exact in both directions — an unformatted
// file under one of those paths that is not listed fails, and a listed file
// that is clean (or gone) fails as stale. It is empty: every listed path is
// currently gofmt-clean, and every file the task may change is formatted.
//
// Never add a file outside gofmtOffLimitsPaths.
var gofmtBacklog = map[string]bool{}

// gofmtOffLimitsPaths are the source paths this task may not change (the
// packages that are being removed separately). Only unformatted files under
// these paths could live in gofmtBacklog.
var gofmtOffLimitsPaths = []string{
	"app/supervise/",
	"app/fixgraft/",
	"app/fixshadow/",
	"app/fixset/",
	"app/mutantoverlay/",
	"internal/fixshadow/",
	"pages/review_mutants.go",
}

// underGofmtOffLimits reports whether repo-relative slash path rel is one of
// the paths this task may not change.
func underGofmtOffLimits(rel string) bool {
	for _, p := range gofmtOffLimitsPaths {
		if strings.HasSuffix(p, "/") {
			if strings.HasPrefix(rel, p) {
				return true
			}
		} else if rel == p {
			return true
		}
	}
	return false
}

// CheckGofmt flags every tracked Go file in the configuration's repository
// roots that is not gofmt-clean, test files and files outside the scan roots
// included. It is Blocking: the tree is clean (or the few unformattable files
// are listed with their exact paths in gofmtBacklog). Parse failures are
// already reported by the scanner, so a format error here is ignored.
//
// Files are enumerated from git's tracked list when the repo root is a git
// checkout (including files the scan roots do not cover), falling back to a
// walk of the repo root for fixture trees without git.
func CheckGofmt(cfg Config) []Finding {
	var out []Finding
	seenAbs := map[string]bool{}
	filesByRepo := map[string][]string{}
	for _, root := range cfg.Roots {
		repoRoot := root.RepoRoot
		if repoRoot == "" {
			repoRoot = root.Dir
		}
		files, ok := filesByRepo[repoRoot]
		if !ok {
			files = repoGoFiles(repoRoot)
			filesByRepo[repoRoot] = files
		}
		for _, abs := range files {
			if seenAbs[abs] {
				continue
			}
			seenAbs[abs] = true
			rel, err := filepath.Rel(repoRoot, abs)
			if err != nil {
				continue
			}
			key := filepath.ToSlash(rel)
			if cfg.exempt(ruleGofmt, key) || gofmtBacklog[key] {
				continue
			}
			src, err := os.ReadFile(abs)
			if err != nil {
				continue
			}
			formatted, err := format.Source(src)
			if err != nil {
				continue
			}
			if !bytes.Equal(formatted, src) {
				out = append(out, Finding{
					File: abs, Line: 1, Rule: ruleGofmt, Severity: Blocking,
					Message: "not gofmt-clean — run gofmt -w",
				})
			}
		}
	}
	return out
}

// repoGoFiles returns every Go file under repoRoot: git's tracked list when
// git knows the directory, otherwise every .go file the walk finds (fixture
// trees). Test files and testdata are included.
func repoGoFiles(repoRoot string) []string {
	if out, err := exec.Command("git", "-C", repoRoot, "ls-files", "-z", "--", "*.go").Output(); err == nil {
		var files []string
		for _, rel := range strings.Split(string(out), "\x00") {
			if rel == "" {
				continue
			}
			abs := filepath.Join(repoRoot, filepath.FromSlash(rel))
			if _, err := os.Stat(abs); err == nil {
				files = append(files, abs)
			}
		}
		return files
	}
	var files []string
	_ = filepath.WalkDir(repoRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			// A hidden directory is not source: .git, or scratch such as
			// tmp/.work that git would have ignored had it been readable.
			if path != repoRoot && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(d.Name(), ".go") {
			files = append(files, path)
		}
		return nil
	})
	return files
}
