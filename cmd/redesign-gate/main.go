// Command redesign-gate is the gate a proposed .glimmer.go redesign must pass
// before it's shown to a human: it verifies (1) the behavioral CONTRACT — every
// required widget id still resolves with the right type, so the sibling .go's
// FindByID wiring stays intact — and (2) the per-page VALIDATORS (pagecheck:
// clipping, widget-overlap, contrast, ragged-width, …), which catch layout
// regressions a contract check can't see (e.g. a control crushed below its min).
//
// It exists because an earlier redesign pass gated only the contract and a
// parse, so a ComboBox collapsing to 9px sailed through; pagecheck flags it.
//
//	redesign-gate -anchors "assistant-chat:ChatTabs,assistant-make-ticket:Button,…" page.glimmer.go
//
// Exit 0 = passes; non-zero = a finding (printed) the loop feeds back to the
// model or surfaces to the human.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/conformance/pagecheck"
)

func main() {
	os.Exit(run(os.Args[1:], os.Args[0], os.Stdout, os.Stderr))
}

func run(args []string, argv0 string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet(argv0, flag.ContinueOnError)
	fs.SetOutput(stderr)
	anchors := fs.String("anchors", "", "comma-separated id:Type the .go binds by FindByID (all must survive)")
	w := fs.Int("w", 520, "page width for the layout pass")
	h := fs.Int("h", 620, "page height for the layout pass")
	if err := fs.Parse(args); err != nil {
		// The FlagSet has already printed the error (or the usage for -h) and
		// the flag list to stderr: exit 0 for -h, 2 for any other parse error.
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() != 1 {
		return fatal(stderr, "usage: redesign-gate -anchors \"id:Type,…\" page.glimmer.go")
	}
	path := fs.Arg(0)

	reg := catalog.New()
	doc, err := goread.ParseLenient(path, reg)
	if err != nil {
		return fatal(stderr, "parse failed: %v", err)
	}

	fail := false

	// 1. Contract — every behavioral anchor resolves with the right type.
	for _, a := range strings.Split(*anchors, ",") {
		a = strings.TrimSpace(a)
		if a == "" {
			continue
		}
		id, typ, ok := strings.Cut(a, ":")
		if !ok {
			return fatal(stderr, "bad -anchors entry %q (want id:Type)", a)
		}
		n := doc.FindByID(id)
		switch {
		case n == nil:
			fmt.Fprintf(stdout, "CONTRACT FAIL: anchor %q missing — .go wiring would break\n", id)
			fail = true
		case n.Type != typ:
			fmt.Fprintf(stdout, "CONTRACT FAIL: anchor %q is %s, want %s\n", id, n.Type, typ)
			fail = true
		}
	}

	// 2. Per-page validators.
	findings, err := pagecheck.CheckGlimmerFile(path, *w, *h)
	if err != nil {
		return fatal(stderr, "pagecheck failed: %v", err)
	}
	for _, f := range findings {
		fmt.Fprintf(stdout, "PAGECHECK %s (%s): %s\n", f.Rule, f.Severity, f.Message)
		fail = true
	}

	if fail {
		fmt.Fprintln(stdout, "GATE: REJECTED")
		return 1
	}
	fmt.Fprintln(stdout, "GATE: PASSED — contract intact, no page findings")
	return 0
}

func fatal(w io.Writer, f string, a ...any) int {
	fmt.Fprintf(w, f+"\n", a...)
	return 2
}
