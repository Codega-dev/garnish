package conformance

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
)

// RuleScan is the pseudo-rule the walk reports a file it could not read or
// parse under. It belongs to no Check — every rule's findings ride on the same
// walk, so a file that will not parse denies every rule its evidence at once.
const RuleScan = "scan"

// parsedFile is one widget source file, parsed once and shared across the
// per-file check logic. Src is the raw bytes (for the line-oriented ports);
// AST + Fset are for the structural checks.
type parsedFile struct {
	Abs  string // absolute path
	Key  string // repo-relative slash path (exemption key), e.g. "inputs/chip.go"
	Repo string // "glimmer" | "garnish"
	Tier Tier
	Src  []byte
	Fset *token.FileSet
	AST  *ast.File
}

// line returns the 1-based line number for a token.Pos in this file.
func (f parsedFile) line(pos token.Pos) int { return f.Fset.Position(pos).Line }

// repoRel computes the exemption key for path under root.
func repoRel(root Root, path string) string {
	rel, err := filepath.Rel(root.RepoRoot, path)
	if err != nil {
		return filepath.ToSlash(path)
	}
	return filepath.ToSlash(rel)
}

// parseCache is the process-wide parse cache behind walkFiles. One entry per
// absolute path holds the source bytes it was parsed from and the resulting
// FileSet and AST. An entry is reused only when the bytes read on a later
// walk are byte-equal to the cached ones; a changed file is re-parsed and the
// entry replaced, so at most one entry per path ever exists and memory stays
// bounded by the tree.
//
// Concurrent walks of the same path with the same content parse it only once:
// the first caller (the leader) parses and publishes its result; callers that
// arrive while it is in flight wait on done and receive the leader's result.
// Waiters that read different bytes than the leader's do not share the parse:
// they wait, then parse their own content and replace the entry.
//
// The cached AST, FileSet and Src are read-only: every walkFiles callback
// must treat them as such. Audited when the cache was added, and again on
// the fix-up: all callbacks only read f.AST / f.Fset / f.Src — ast.Inspect
// and range reads, f.line / f.Fset.Position, strings.Split(string(f.Src))
// (a copy), ignoredOnLine reading f.AST.Comments. No callback assigns into
// an AST node, appends to Decls/Imports/Comments, adds a file to the
// FileSet, or writes f.Src; the only assignments in the walkFiles callers
// are into their own local maps/slices. A mutation would corrupt the
// shared parse for every later walk of the same content.
type parseCache struct {
	mu     sync.Mutex
	m      map[string]*parseEntry
	parses atomic.Int64 // actual parser.ParseFile calls through this cache
}

type parseEntry struct {
	done  chan struct{} // closed once the leader's parse has completed
	src   []byte
	fset  *token.FileSet
	af    *ast.File
	err   error
	ready bool // set under mu once done is closed and the fields above are published
}

// parseCount counts actual parser.ParseFile calls made through the cache;
// tests reset it and read it to prove a file parses once per content.
var parseCount atomic.Int64

// parsePathCounts counts parses per path, so a test can assert on its own
// fixture paths without interference from other tests sharing the process.
var parsePathCounts struct {
	sync.Mutex
	m map[string]int
}

func parseCountFor(path string) int {
	parsePathCounts.Lock()
	defer parsePathCounts.Unlock()
	return parsePathCounts.m[path]
}

// parseCacheGlobal is the process-wide cache.
var parseCacheGlobal = parseCache{m: map[string]*parseEntry{}}

// parseFileCached returns the parsed form of src at path, reusing the cached
// parse when the cached source bytes are byte-equal to src. On a parse error
// it returns the error (and the fset, matching parser.ParseFile's behaviour of
// returning a possibly non-nil file with the error). A failed parse is
// retained, keyed by its bytes, so concurrent walkers of the same broken
// content share one parse; a walk with changed bytes never matches, so a
// fixed file is re-parsed.
func (c *parseCache) parseFileCached(path string, src []byte) (*token.FileSet, *ast.File, error) {
	for {
		c.mu.Lock()
		if e, ok := c.m[path]; ok {
			if !e.ready {
				// In flight: wait for the leader, then re-check — the
				// entry may have been replaced by a newer leader.
				done := e.done
				c.mu.Unlock()
				<-done
				continue
			}
			if bytes.Equal(e.src, src) {
				fset, af, err := e.fset, e.af, e.err
				c.mu.Unlock()
				return fset, af, err
			}
			// Cached content differs: fall through and re-parse,
			// replacing the entry below.
		}
		// Become the leader: install an in-flight entry so concurrent
		// callers for this path wait, then parse outside the lock.
		e := &parseEntry{done: make(chan struct{})}
		c.m[path] = e
		c.mu.Unlock()

		fset := token.NewFileSet()
		af, err := parser.ParseFile(fset, path, src, parser.ParseComments)
		parseCount.Add(1)
		c.parses.Add(1)
		parsePathCounts.Lock()
		if parsePathCounts.m == nil {
			parsePathCounts.m = map[string]int{}
		}
		parsePathCounts.m[path]++
		parsePathCounts.Unlock()
		// Publish under the lock, then close: the close's happens-before
		// edge makes the fields visible to waiters.
		c.mu.Lock()
		e.src = src
		e.fset = fset
		e.af = af
		e.err = err
		e.ready = true
		close(e.done)
		c.mu.Unlock()
		return fset, af, err
	}
}

// isMutantFile reports whether name is a review-mutant file:
// <widget>_mut.go or <widget>_mut_<operator>.go.
func isMutantFile(name string) bool {
	base := strings.TrimSuffix(name, ".go")
	return strings.HasSuffix(base, "_mut") || strings.Contains(base, "_mut_")
}

// walkFiles parses every non-test, non-testdata, non-mutant .go file under
// cfg.Roots and calls fn for each. fn returns findings; walkFiles aggregates
// them. Parse and read errors surface as Blocking findings (a file the suite
// cannot read is a problem, not a silent skip).
//
// Each file is read on every walk, but the parse is reused from the
// process-wide parseCache when the newly read bytes are byte-equal to the
// cached ones, so repeated walks over the same tree parse each file once
// per distinct content. The AST, FileSet and Src handed to fn are shared
// with other walks: fn must treat them as read-only.
//
// fn is responsible for exemption filtering (it has cfg + f.Key), so a rule can
// decide whether an exemption suppresses the whole file or just one line.
func walkFiles(cfg Config, fn func(cfg Config, f parsedFile) []Finding) []Finding {
	var out []Finding
	for _, root := range cfg.Roots {
		root := root
		_ = filepath.WalkDir(root.Dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				out = append(out, Finding{File: path, Rule: RuleScan, Severity: Blocking,
					Message: fmt.Sprintf("walk error: %v", err)})
				return nil
			}
			if d.IsDir() {
				if d.Name() == "testdata" {
					return filepath.SkipDir
				}
				return nil
			}
			name := d.Name()
			if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				return nil
			}
			// Review mutants (*_mut.go, *_mut_<op>.go) are temporary, uncommitted
			// defect carriers for live adjudication — never cataloged, never
			// shipped. Their literals are the defect under review, so no rule
			// reads them; same rationale as the _test.go skip above.
			if isMutantFile(name) {
				return nil
			}
			src, err := os.ReadFile(path)
			if err != nil {
				out = append(out, Finding{File: path, Rule: RuleScan, Severity: Blocking,
					Message: fmt.Sprintf("read error: %v", err)})
				return nil
			}
			fset, af, err := parseCacheGlobal.parseFileCached(path, src)
			if err != nil {
				out = append(out, Finding{File: path, Rule: RuleScan, Severity: Blocking,
					Message: fmt.Sprintf("parse error: %v", err)})
				return nil
			}
			out = append(out, fn(cfg, parsedFile{
				Abs: path, Key: repoRel(root, path), Repo: root.Repo,
				Tier: root.Tier, Src: src, Fset: fset, AST: af,
			})...)
			return nil
		})
	}
	return out
}

// lineCheck scans each file line-by-line, calling match per line. It is the
// shared engine for the ported regex rules (B1/B2). A file in the rule's
// exemption set is skipped wholesale (matching glimmer's current behavior).
func lineCheck(cfg Config, rule string, sev Severity, match func(line string) (msg string, hit bool)) []Finding {
	return walkFiles(cfg, func(cfg Config, f parsedFile) []Finding {
		if cfg.exempt(rule, f.Key) {
			return nil
		}
		var out []Finding
		for i, line := range strings.Split(string(f.Src), "\n") {
			if msg, hit := match(line); hit {
				out = append(out, Finding{File: f.Abs, Line: i + 1, Rule: rule, Severity: sev, Message: msg})
			}
		}
		return out
	})
}

// importsPkg reports whether f imports importPath, returning the local name it
// is bound to (the package's default name, or the explicit alias).
func importsPkg(f parsedFile, importPath string) (local string, ok bool) {
	for _, imp := range f.AST.Imports {
		p := strings.Trim(imp.Path.Value, `"`)
		if p != importPath {
			continue
		}
		if imp.Name != nil {
			return imp.Name.Name, true
		}
		// default name = last path element
		seg := p
		if i := strings.LastIndex(seg, "/"); i >= 0 {
			seg = seg[i+1:]
		}
		return seg, true
	}
	return "", false
}

// ignoreDirective is the canonical line-level override a rule finding honors:
//
//	// conformance:ignore <rule>[,<rule>...] -- <reason>
//
// Only the comma-separated names between the directive and the "--" separator
// are rule names; the reason is free text and is never matched, so a reason
// that happens to name another rule silences nothing extra. There is no
// catch-all: a line exempt from several rules names each of them.
//
// A trailing comment suppresses findings on its own line; a standalone comment
// suppresses findings on the next line. File-level exemptions (Config.Exemptions)
// stay the mechanism for pre-existing backlogs; this is the escape hatch for an
// intentionally off-spec line, and the reason travels with the code.
//
// The old form without the separator (the first word is the rule, the rest a
// free-text reason) is still accepted in glimmer source until glimmer's own
// directive change lands; garnish source must use the form above.
// conformance/suppressions.go reports a directive that breaks that.
const ignoreDirective = "conformance:ignore"

// ignoreSeparator ends a directive's rule list and starts its reason.
const ignoreSeparator = "--"

// suppression is one parsed conformance:ignore directive.
type suppression struct {
	Rules  []string // rule names the directive names, in written order
	Reason string   // free text after the separator; never matched as a rule
	// HasReason reports whether the separator was present. Without it the
	// directive is the old form: the first word names the rule and the rest
	// is free text.
	HasReason bool
}

// parseSuppression reads the ignore directive out of a raw comment text,
// reporting false when the comment carries none. Everything after the
// separator is reason text and never a rule name.
func parseSuppression(text string) (suppression, bool) {
	idx := strings.Index(text, ignoreDirective)
	if idx < 0 {
		return suppression{}, false
	}
	rest := text[idx+len(ignoreDirective):]
	head, reason, hasReason := strings.Cut(rest, ignoreSeparator)
	s := suppression{Reason: strings.TrimSpace(reason), HasReason: hasReason}
	if !hasReason {
		if fields := strings.Fields(head); len(fields) > 0 {
			s.Rules = []string{fields[0]}
		}
		return s, true
	}
	for _, part := range strings.Split(head, ",") {
		if name := strings.TrimSpace(part); name != "" {
			s.Rules = append(s.Rules, name)
		}
	}
	return s, true
}

// ignoredOnLine reports whether f carries an ignore directive for rule that
// covers line: a trailing directive on line itself, or a standalone directive
// on the line immediately above.
func ignoredOnLine(f parsedFile, line int, rule string) bool {
	if f.AST == nil || line <= 0 {
		return false
	}
	for _, cg := range f.AST.Comments {
		for _, c := range cg.List {
			if !mentionsRule(c.Text, rule) {
				continue
			}
			start := f.Fset.Position(c.Pos()).Line
			end := f.Fset.Position(c.End()).Line
			if start <= line && line <= end {
				return true // trailing comment on the finding's own line
			}
			if end == line-1 {
				return true // standalone comment on the line above
			}
		}
	}
	return false
}

// mentionsRule reports whether a raw comment text holds an ignore directive
// naming rule. Only the rule list before the separator counts: a rule named in
// the reason does not, and "all" is no longer a rule name.
func mentionsRule(text, rule string) bool {
	s, ok := parseSuppression(text)
	if !ok {
		return false
	}
	for _, name := range s.Rules {
		if name == rule {
			return true
		}
	}
	return false
}
