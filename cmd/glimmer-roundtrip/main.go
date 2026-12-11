// Command glimmer-roundtrip checks that a .glimmer.go file survives a
// parse/re-emit cycle byte-for-byte.
//
// Why this exists: goread does a best-effort parse. A setter it cannot model
// is reported as a drop and carried verbatim (props["opaqueCalls"]) so a
// designer save keeps it, but a statement of any other shape that the grammar
// does not cover would still compile, render correctly, and then vanish the
// next time the designer saves the file. Round-tripping is the only thing that
// surfaces it. TestDesignerSaveLosesNothing (gate_test.go) is the CI form of
// that check for every .glimmer.go in garnish and in the glimmer module: the
// re-emit is a fixed point and loses no Build statement or data declaration.
//
// Drift means the file on disk is not what the designer would write for the
// same widget tree. Lines reported as "-" (present on disk, absent from the
// re-emit) are the dangerous ones — those are the edits that would be lost.
//
// Usage:
//
//	glimmer-roundtrip [-w] [-q] [--explain] <file-or-dir>...
//
// Directories are walked for *.glimmer.go, so this doubles as a repo-wide
// gate:
//
//	glimmer-roundtrip ./widgets ./pages
//
// --explain lists what the parse skipped per file (unknown setters,
// unreadable values, unmodelled or unresolved wires) with file:line and
// reason, and exits 0 unless a file fails to parse. It answers "what would
// a designer save delete?" without diffing a re-emit. After the drop list it
// also prints "rewrite would lose: N item(s)" when the re-emit would delete
// content the drop list does not name — the complete answer to "what would
// -w delete".
//
// -w rewrites a drifted file in canonical form, but it refuses a rewrite
// that would delete something the file's author wrote: when the re-emit
// drops a Build statement, a data declaration, or an authored Build comment
// the comparison understands, check prints "REFUSED <path>" with the lost
// items and leaves the file byte-identical instead of writing. A lossless
// drift is rewritten exactly as before. There is deliberately no --force
// flag: a rewrite that loses content is a reader or emitter bug to fix, not
// an operation to allow.
//
// Exit codes are split, because the two failures mean different things and a
// script wants to react differently: 1 is drift (the file is not what the
// designer would write — the backlog case), 3 is a file that would not parse or
// re-emit at all (the file left the grammar goread accepts, which no rewrite
// can repair), and 2 is a usage or filesystem error. A run with both reports 3,
// the harder failure. The same parse→build→diff walk runs in Go CI as
// TestGlimmerFilesRoundTrip in conformance/, so this command is the
// interactive/one-file surface rather than the gate.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/app/sourcetrip"

	// Imported for its init(), which populates projectwidgets.Builders with
	// the page widgets (NewUml, NewThemePage, …). Without it, any .glimmer.go
	// referencing a page widget fails to parse with "no catalog entry
	// registered for constructor".
	_ "example.com/garnish/pages"
)

const glimmerSuffix = ".glimmer.go"

// maxDiffLines caps each side of a drift report; a full re-emit diff of a big
// page is not readable and the first divergence is what matters.
const maxDiffLines = 40

var errDrift = errors.New("not canonical — re-run with -w to rewrite")

// errLoss refuses a rewrite that would delete something the author wrote. A
// rewrite that loses content is a reader or emitter bug to fix, not an
// operation to allow, so there is deliberately no --force flag.
var errLoss = errors.New("not rewritten: would lose content; keep the file as written and report the reader gap")

// Exit codes. Drift and a broken file are reported apart so a caller can tell
// "the designer would write this differently" (rewritable) from "goread cannot
// read this at all" (not rewritable, and a rewrite would destroy it).
const (
	exitDrift  = 1
	exitUsage  = 2
	exitBroken = 3
)

func main() {
	write := flag.Bool("w", false, "rewrite drifted files in canonical form instead of reporting (refuses when the rewrite would delete content)")
	quiet := flag.Bool("q", false, "suppress output for files that are already canonical")
	explain := flag.Bool("explain", false, "list what the parse skipped per file (file:line reason stmt) instead of diffing")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "usage: glimmer-roundtrip [-w] [-q] [--explain] <file-or-dir>...\n\n")
		fmt.Fprintf(os.Stderr, "Parses each .glimmer.go file and re-emits it, reporting any difference.\n")
		flag.PrintDefaults()
	}
	flag.Parse()

	if flag.NArg() == 0 {
		flag.Usage()
		os.Exit(exitUsage)
	}

	files, err := collect(flag.Args())
	if err != nil {
		fmt.Fprintf(os.Stderr, "glimmer-roundtrip: %v\n", err)
		os.Exit(exitUsage)
	}
	if len(files) == 0 {
		fmt.Fprintf(os.Stderr, "glimmer-roundtrip: no %s files found\n", glimmerSuffix)
		os.Exit(exitUsage)
	}

	// Project widgets must be registered before any parse: saved pages
	// reference widgets.New<Name>() and goread needs the catalog entry to
	// exist first, or the constructor won't resolve.
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)

	drifted, broken := 0, 0
	for _, f := range files {
		if *explain {
			if err := explainFile(f, reg); err != nil {
				fmt.Fprintf(os.Stderr, "%s: %v\n", f, err)
				broken++
			}
			continue
		}
		err := check(f, reg, *write, *quiet)
		switch {
		case err == nil:
		case errors.Is(err, errDrift):
			fmt.Fprintf(os.Stderr, "%s: %v\n", f, err)
			drifted++
		case errors.Is(err, errLoss):
			fmt.Fprintf(os.Stderr, "%s: %v\n", f, err)
			broken++
		default:
			fmt.Fprintf(os.Stderr, "%s: %v\n", f, err)
			broken++
		}
	}
	if broken > 0 {
		fmt.Fprintf(os.Stderr, "\n%d of %d file(s) could not be read back (%d also drifted)\n", broken, len(files), drifted)
		os.Exit(exitBroken)
	}
	if drifted > 0 {
		fmt.Fprintf(os.Stderr, "\n%d of %d file(s) drifted\n", drifted, len(files))
		os.Exit(exitDrift)
	}
}

func check(path string, reg *catalog.Registry, write, quiet bool) error {
	onDisk, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	doc, err := goread.Parse(path, reg)
	if err != nil {
		// A parse error means the file left the grammar goread accepts —
		// typically control flow or a local variable inside Build().
		return fmt.Errorf("parse: %w", err)
	}

	// A value the writer cannot write (an unknown colour token, an enum
	// spelling no option names) makes the designer refuse the save rather
	// than delete the statement, so there is no canonical form to compare or
	// write: the file is lossy by definition. -w refuses it, and a plain check
	// lists what a save would refuse, so the fix has somewhere to go.
	if bad := gowrite.InvalidValues(reg, doc); len(bad) > 0 {
		if write {
			fmt.Printf("REFUSED %s: a rewrite would delete %d thing(s) the designer cannot model:\n", path, len(bad))
		} else {
			fmt.Printf("INVALID %s: a designer save refuses %d value(s) it cannot write:\n", path, len(bad))
		}
		for _, l := range capLosses(invalidValueLosses(bad), 8) {
			fmt.Printf("  %s\n", l)
		}
		return errLoss
	}

	canonical, err := gowrite.Build(path, doc, reg, gowrite.PackageNameFor(path))
	if err != nil {
		return fmt.Errorf("re-emit: %w", err)
	}

	if bytes.Equal(onDisk, canonical) {
		if !quiet {
			fmt.Printf("ok     %s\n", path)
		}
		return nil
	}

	if write {
		lost, err := losses(path, onDisk, canonical)
		if err != nil {
			return fmt.Errorf("lossless check: %w", err)
		}
		if len(lost) > 0 {
			fmt.Printf("REFUSED %s: a rewrite would delete %d thing(s) the designer cannot model:\n", path, len(lost))
			for _, l := range capLosses(lost, 8) {
				fmt.Printf("  %s\n", l)
			}
			return errLoss
		}
		if err := os.WriteFile(path, canonical, 0o644); err != nil {
			return err
		}
		fmt.Printf("wrote  %s\n", path)
		return nil
	}

	fmt.Printf("DRIFT  %s\n", path)
	printDiff(onDisk, canonical)
	return errDrift
}

// capLosses caps a refusal listing at n items with a "... and N more" tail.
func capLosses(s []string, n int) []string {
	if len(s) <= n {
		return s
	}
	return append(s[:n:n], fmt.Sprintf("... and %d more", len(s)-n))
}

// diffContext is how many unchanged lines to show around each change.
const diffContext = 3

type diffOp struct {
	kind byte // ' ' unchanged, '-' on disk only, '+' re-emit only
	line string
}

// printDiff prints a unified-style line diff: "-" is the file on disk, "+" is
// what the designer would write. A plain common-prefix/suffix trim is not good
// enough here — a single inserted import near the top would otherwise report
// the whole rest of the file as changed.
func printDiff(oldB, newB []byte) {
	o := strings.Split(string(oldB), "\n")
	n := strings.Split(string(newB), "\n")

	ops := diffLines(o, n)

	show := make([]bool, len(ops))
	changed := false
	for i, op := range ops {
		if op.kind == ' ' {
			continue
		}
		changed = true
		for k := i - diffContext; k <= i+diffContext; k++ {
			if k >= 0 && k < len(ops) {
				show[k] = true
			}
		}
	}
	if !changed {
		return
	}

	printed, oldLine, gap := 0, 0, false
	for i, op := range ops {
		if op.kind != '+' {
			oldLine++
		}
		if !show[i] {
			gap = true
			continue
		}
		if gap {
			fmt.Printf("       @@ line %d @@\n", oldLine)
			gap = false
		}
		if printed >= maxDiffLines {
			fmt.Printf("       ... diff truncated\n")
			break
		}
		fmt.Printf("       %c %s\n", op.kind, op.line)
		printed++
	}
	fmt.Println()
}

// diffLines is a standard LCS diff. The files here are a few hundred lines, so
// the O(n*m) table is cheap; oversized inputs fall back to a blunt replace.
func diffLines(o, n []string) []diffOp {
	lo, ln := len(o), len(n)
	if lo*ln > 4_000_000 {
		ops := make([]diffOp, 0, lo+ln)
		for _, l := range o {
			ops = append(ops, diffOp{'-', l})
		}
		for _, l := range n {
			ops = append(ops, diffOp{'+', l})
		}
		return ops
	}

	dp := make([][]int, lo+1)
	for i := range dp {
		dp[i] = make([]int, ln+1)
	}
	for i := lo - 1; i >= 0; i-- {
		for j := ln - 1; j >= 0; j-- {
			switch {
			case o[i] == n[j]:
				dp[i][j] = dp[i+1][j+1] + 1
			case dp[i+1][j] >= dp[i][j+1]:
				dp[i][j] = dp[i+1][j]
			default:
				dp[i][j] = dp[i][j+1]
			}
		}
	}

	var ops []diffOp
	i, j := 0, 0
	for i < lo && j < ln {
		switch {
		case o[i] == n[j]:
			ops = append(ops, diffOp{' ', o[i]})
			i++
			j++
		case dp[i+1][j] >= dp[i][j+1]:
			ops = append(ops, diffOp{'-', o[i]})
			i++
		default:
			ops = append(ops, diffOp{'+', n[j]})
			j++
		}
	}
	for ; i < lo; i++ {
		ops = append(ops, diffOp{'-', o[i]})
	}
	for ; j < ln; j++ {
		ops = append(ops, diffOp{'+', n[j]})
	}
	return ops
}

// explainFile prints what the parse skipped in path — one line per drop —
// and reports whether the file parses at all. A file with drops but no
// parse error is the dangerous steady state: it compiles, renders, and a
// designer save would delete the listed statements.
func explainFile(path string, reg *catalog.Registry) error {
	drops, err := explainDrops(path, reg)
	if err != nil {
		return err
	}
	if len(drops) == 0 {
		if lost, err := rewriteLosses(path, reg); err == nil && len(lost) > 0 {
			fmt.Printf("rewrite would lose: %d item(s)\n", len(lost))
			return nil
		}
		fmt.Printf("ok     %s (nothing skipped)\n", path)
		return nil
	}
	for _, d := range drops {
		fmt.Printf("%s:%d: %s %s\n", path, d.Pos.Line, d.Reason, d.Stmt)
	}
	if lost, err := rewriteLosses(path, reg); err == nil && len(lost) > 0 {
		fmt.Printf("rewrite would lose: %d item(s)\n", len(lost))
	}
	return nil
}

// explainDrops returns what the parse skipped in path, in source order.
func explainDrops(path string, reg *catalog.Registry) ([]sourcetrip.Drop, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	_, drops, err := goread.ParseSourceWithDrops(path, src, reg)
	if err != nil {
		return nil, fmt.Errorf("parse: %w", err)
	}
	return drops, nil
}

func collect(args []string) ([]string, error) {
	var out []string
	for _, a := range args {
		info, err := os.Stat(a)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			out = append(out, a)
			continue
		}
		err = filepath.WalkDir(a, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.IsDir() && strings.HasSuffix(p, glimmerSuffix) {
				out = append(out, p)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}
