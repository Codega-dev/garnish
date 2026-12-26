package conformance

import (
	"bytes"
	"go/format"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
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
	"app/mutantoverlay/",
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

// gofmtClean is the process-wide cache of gofmt results keyed by absolute
// path and guarded by the file's bytes: a file is re-formatted only when its
// content changed since the last check, so the collection's CheckGofmt and
// TestGofmtBacklogExact share one format pass per file content. At most one
// entry per path, like the parse cache.
var gofmtClean struct {
	sync.Mutex
	m map[string]*gofmtEntry
}

type gofmtEntry struct {
	done  chan struct{}
	src   []byte
	clean bool
	ok    bool // false when format.Source errored: callers skip such files
	ready bool
}

// gofmtIsClean reports whether src is gofmt-clean, reusing the cached
// result for byte-equal content. ok is false when format.Source could not
// parse src (a syntax-error file); callers skip those files, as they did
// before the cache, instead of reporting them as unformatted.
func gofmtIsClean(path string, src []byte) (clean, ok bool) {
	for {
		gofmtClean.Lock()
		if e, ok := gofmtClean.m[path]; ok {
			if !e.ready {
				done := e.done
				gofmtClean.Unlock()
				<-done
				continue
			}
			if bytes.Equal(e.src, src) {
				clean, ok := e.clean, e.ok
				gofmtClean.Unlock()
				return clean, ok
			}
		}
		e := &gofmtEntry{done: make(chan struct{})}
		if gofmtClean.m == nil {
			gofmtClean.m = map[string]*gofmtEntry{}
		}
		gofmtClean.m[path] = e
		gofmtClean.Unlock()

		formatted, err := format.Source(src)
		ok := err == nil
		clean := ok && bytes.Equal(formatted, src)
		gofmtClean.Lock()
		e.src = src
		e.clean = clean
		e.ok = ok
		e.ready = true
		close(e.done)
		gofmtClean.Unlock()
		return clean, ok
	}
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
			clean, ok := gofmtIsClean(abs, src)
			if !ok {
				continue // parse failure: reported by the scanner, not here
			}
			if !clean {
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
