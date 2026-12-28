// Command glimmer-compare checks a built .glimmer.go file against an
// approved draft of the same screen: for every widget the approved file
// declares with an id, it reports whether the built file still has a
// widget with that id, of the same type, under the same parent. It
// builds without cgo, like cmd/page-render, so mci can run it at the
// end of an Epic and a person can run it by hand:
//
//	CGO_ENABLED=0 go build ./cmd/glimmer-compare
//	glimmer-compare [-json] approved.glimmer.go built.glimmer.go
//
// Exit code 0 when every approved widget matches (extra widgets in the
// built file never fail); 1 when a widget is missing, of another type,
// or under another parent; 2 when a file cannot be read or repeats an
// id.
//
// **invariant:** the comparison is over widget ids, catalog types and
// parent ids only: text, variants, field values, sibling order, wires
// and data never change the result, and extra widgets never fail it.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/projectwidgets"
)

// fatalExit2 prints one line naming the file and the reason, and exits 2.
// Read and duplicate-id failures are both step-2 failures of the command.
func fatalExit2(path, reason string) {
	fmt.Fprintf(os.Stderr, "%s: %s\n", path, reason)
	os.Exit(2)
}

func main() {
	jsonOut := flag.Bool("json", false, "print one JSON object instead of text lines")
	flag.Parse()
	if flag.NArg() != 2 {
		fmt.Fprintln(os.Stderr, "usage: glimmer-compare [-json] <approved.glimmer.go> <built.glimmer.go>")
		os.Exit(2)
	}
	approvedPath, builtPath := flag.Arg(0), flag.Arg(1)

	// Each file gets a fresh registry so goread can register the file's
	// own receiver root type without leaking across files, with project
	// widgets resolved the way the live app resolves them (see
	// conformance/pagecheck.CheckGlimmerFileParity). RegisterAll is
	// cgo-free, so the tool stays headless.
	reg := func() *catalog.Registry {
		r := catalog.New()
		projectwidgets.RegisterAll(r)
		return r
	}

	approved, err := readFile(approvedPath, reg())
	if err != nil {
		fatalExit2(approvedPath, err.Error())
	}
	built, err := readFile(builtPath, reg())
	if err != nil {
		fatalExit2(builtPath, err.Error())
	}

	res := Compare(approved, built, reg())
	if *jsonOut {
		if err := json.NewEncoder(os.Stdout).Encode(res.JSON()); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
	} else {
		for _, line := range res.Lines() {
			fmt.Println(line)
		}
	}
	if res.Failed() {
		os.Exit(1)
	}
}

// readFile parses one .glimmer.go file and checks it for duplicated
// widget ids. A file that cannot be read, or in which two widgets
// share an id, is an exit-2 failure.
func readFile(path string, reg *catalog.Registry) (*models.Document, error) {
	doc, err := goread.Parse(path, reg)
	if err != nil {
		return nil, err
	}
	if dup := duplicateID(doc); dup != "" {
		return nil, fmt.Errorf("duplicate widget id %q", dup)
	}
	return doc, nil
}

// duplicateID returns the first id that appears twice in the document
// tree, in document order, or "" when every id is unique. Widgets
// without an id are not comparable and cannot duplicate.
func duplicateID(doc *models.Document) string {
	seen := map[string]bool{}
	var dup string
	walk(&doc.Root, "", true, func(n *models.NodeJSON, _ string, _ bool) {
		if dup != "" {
			return
		}
		if n.ID == "" {
			return
		}
		if seen[n.ID] {
			dup = n.ID
			return
		}
		seen[n.ID] = true
	})
	return dup
}

// walk visits every node of the tree in document order, reporting each
// node with the id of the widget it is added to. The root itself is
// reported with isRoot true and parent ""; its children report parent
// "" too — the two roots of the two files count as the same parent
// whatever their ids or types.
func walk(n *models.NodeJSON, parentID string, isRoot bool, fn func(*models.NodeJSON, string, bool)) {
	fn(n, parentID, isRoot)
	childParent := n.ID
	if isRoot {
		childParent = ""
	}
	for i := range n.Children {
		walk(&n.Children[i], childParent, false, fn)
	}
}

// canonicalType resolves a node's declared type through the catalog,
// so two spellings of one widget (a shape constructor's base type, a
// legacy alias) count as the same type. A type the catalog does not
// know keeps its declared spelling.
func canonicalType(reg *catalog.Registry, typ string) string {
	if e := reg.Get(typ); e != nil {
		return e.Type
	}
	return typ
}

// widget is one comparable widget of a document: an id, a canonical
// type, and the id of the widget it is added to ("" for a child of the
// root).
type widget struct {
	ID     string
	Type   string
	Parent string
}

// index flattens a document into its id-bearing widgets, keyed by id.
// The root is excluded: it is not a comparable widget of the screen,
// only the common parent of the top-level ones.
func index(doc *models.Document, reg *catalog.Registry) (map[string]widget, int) {
	out := map[string]widget{}
	noID := 0
	walk(&doc.Root, "", true, func(n *models.NodeJSON, parent string, isRoot bool) {
		if isRoot {
			return
		}
		if n.ID == "" {
			noID++
			return
		}
		out[n.ID] = widget{ID: n.ID, Type: canonicalType(reg, n.Type), Parent: parent}
	})
	return out, noID
}

// Finding kinds, in the order findings are reported.
const (
	KindMissing = "missing"
	KindType    = "type"
	KindParent  = "parent"
	KindExtra   = "extra"
)

// Finding is one difference between the approved and built files.
type Finding struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
	// Type is the widget's type: the approved type for a missing
	// widget, the built type for a type finding, the built type for an
	// extra widget.
	Type string `json:"type,omitempty"`
	// ApprovedType is set on type findings only.
	ApprovedType string `json:"approvedType,omitempty"`
	// Parent is the parent id the finding is about: the approved
	// parent for missing and parent findings, the built parent for
	// extra widgets.
	Parent string `json:"parent,omitempty"`
	// BuiltParent is set on parent findings only.
	BuiltParent string `json:"builtParent,omitempty"`
}

// Result is the outcome of comparing an approved file with a built
// file.
type Result struct {
	Approved     int
	Matched      int
	Uncomparable int
	Findings     []Finding
}

// Failed reports whether any finding fails the command: missing, type
// and parent findings fail; extra widgets never do.
func (r Result) Failed() bool {
	for _, f := range r.Findings {
		if f.Kind != KindExtra {
			return true
		}
	}
	return false
}

// Compare checks every id-bearing widget of approved against built.
// Widgets of approved with no id are counted as uncomparable and fail
// nothing. Findings are ordered missing, type, parent, extra, each
// group in document order.
func Compare(approved, built *models.Document, reg *catalog.Registry) Result {
	a, aNoID := index(approved, reg)
	b, _ := index(built, reg)

	res := Result{Approved: len(a), Uncomparable: aNoID}
	var missing, typ, parent, extra []Finding

	// Approved widgets, in document order.
	walk(&approved.Root, "", true, func(n *models.NodeJSON, p string, isRoot bool) {
		if isRoot || n.ID == "" {
			return
		}
		want := a[n.ID]
		got, ok := b[n.ID]
		switch {
		case !ok:
			missing = append(missing, Finding{Kind: KindMissing, ID: n.ID, Type: want.Type, Parent: want.Parent})
		case got.Type != want.Type:
			typ = append(typ, Finding{Kind: KindType, ID: n.ID, Type: got.Type, ApprovedType: want.Type})
		case got.Parent != want.Parent:
			parent = append(parent, Finding{Kind: KindParent, ID: n.ID, Parent: want.Parent, BuiltParent: got.Parent})
		default:
			res.Matched++
		}
	})
	// Built widgets whose id the approved file does not have.
	walk(&built.Root, "", true, func(n *models.NodeJSON, p string, isRoot bool) {
		if isRoot || n.ID == "" {
			return
		}
		if _, ok := a[n.ID]; !ok {
			got := b[n.ID]
			extra = append(extra, Finding{Kind: KindExtra, ID: n.ID, Type: got.Type, Parent: got.Parent})
		}
	})
	res.Findings = append(res.Findings, missing...)
	res.Findings = append(res.Findings, typ...)
	res.Findings = append(res.Findings, parent...)
	res.Findings = append(res.Findings, extra...)
	return res
}

// Lines renders the text output: one line per finding, then the
// summary line.
func (r Result) Lines() []string {
	lines := make([]string, 0, len(r.Findings)+1)
	for _, f := range r.Findings {
		switch f.Kind {
		case KindMissing:
			lines = append(lines, fmt.Sprintf("missing: %s (%s, in %s)", f.ID, f.Type, f.Parent))
		case KindType:
			lines = append(lines, fmt.Sprintf("type: %s is %s, approved as %s", f.ID, f.Type, f.ApprovedType))
		case KindParent:
			lines = append(lines, fmt.Sprintf("parent: %s is in %s, approved in %s", f.ID, f.BuiltParent, f.Parent))
		case KindExtra:
			lines = append(lines, fmt.Sprintf("extra: %s (%s, in %s)", f.ID, f.Type, f.Parent))
		}
	}
	lines = append(lines, fmt.Sprintf("%d of %d approved widgets match; %d extra", r.Matched, r.Approved, countKind(r.Findings, KindExtra)))
	return lines
}

func countKind(findings []Finding, kind string) int {
	n := 0
	for _, f := range findings {
		if f.Kind == kind {
			n++
		}
	}
	return n
}

// JSON is the -json output: one object with the counts and the
// findings grouped by kind.
func (r Result) JSON() map[string]interface{} {
	out := map[string]interface{}{
		"approved":     r.Approved,
		"matched":      r.Matched,
		"uncomparable": r.Uncomparable,
		"missing":      group(r.Findings, KindMissing),
		"type":         group(r.Findings, KindType),
		"parent":       group(r.Findings, KindParent),
		"extra":        group(r.Findings, KindExtra),
	}
	return out
}

func group(findings []Finding, kind string) []Finding {
	out := []Finding{}
	for _, f := range findings {
		if f.Kind == kind {
			out = append(out, f)
		}
	}
	return out
}
