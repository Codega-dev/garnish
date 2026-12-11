package views

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"strings"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
)

// DocFromGoSource parses a <kind>.glimmer.go view file's bytes into a Doc
// without executing them: layout via goread.ParseSource (the same AST walk
// the designer uses for pages), push-only record scopes and controller
// command wires via the file's Bindings const (JSON inside Go — see
// omni/plugins/search/pages/search.glimmer.go for the contract).
// List datasets (table + columns bound to a Tree target) ride the same
// Bindings const as records and wires, so a served file can carry a list
// the client fetches and renders read-only. Chart bindings (series, funnels)
// ride it too.
//
// A bare same-package constructor the catalog does not know parses as an
// opaque node (sourcetrip.OpaqueType) and is carried in the tree as written;
// only a qualified unknown constructor, or a bare one no sibling file
// declares, fails the parse. Callers reject failures with reasons. Nothing
// here compiles or runs the source.
func DocFromGoSource(filename string, src []byte, reg *catalog.Registry) (*Doc, []string) {
	doc, err := goread.ParseSource(filename, src, reg)
	if err != nil {
		return nil, []string{"unparseable Build(): " + err.Error()}
	}
	bindings, err := extractBindings(src)
	if err != nil {
		return nil, []string{err.Error()}
	}
	out := &Doc{Root: servedRoot(filename, doc.Root, reg)}
	if bindings != nil {
		out.Datasets = bindings.Datasets
		out.Records = bindings.Records
		out.Wires = bindings.Wires
		out.Series = bindings.Series
		out.Funnels = bindings.Funnels
	}
	// AST-decoded method wires (doc.Wires) stay designer-side: served
	// commands resolve through the Bindings const above, whose SenderIDs
	// the file keeps in sync with the Subscribe calls by convention.
	if reasons := ValidateDoc(out); len(reasons) > 0 {
		return nil, reasons
	}
	return out, nil
}

// servedRoot adapts a parsed Build tree to a servable doc root. goread
// roots the tree at the file's hand-written receiver type (a stand-in the
// live designer resolves through the owning package's registration —
// absent here), which the renderer would degrade to a note. When the root
// type is unknown or a root stand-in, wrap the children in a synthetic
// Container carrying the receiver's props (notably its layout) so the
// served tree is real widgets all the way down. A root that resolves to
// a real widget (a file whose receiver is itself a widget) serves as-is.
func servedRoot(filename string, root models.NodeJSON, reg *catalog.Registry) models.NodeJSON {
	if e := reg.Get(root.Type); e != nil && !reg.IsRootStandIn(root.Type) {
		return root
	}
	kind, _ := strings.CutSuffix(filename, ".glimmer.go")
	if kind == "" {
		kind = "view"
	}
	return models.NodeJSON{
		Type:     "Container",
		ID:       kind + "-root",
		Props:    root.Props,
		Children: root.Children,
	}
}

// bindingsFile is the JSON half of a view Go source: the data goread's
// Build walk does not cover — record scopes (push-only with Table "" —
// the host pushes rows — or fetching with a table the host queries),
// list datasets (a table + columns bound to a Tree target),
// command wires, and chart bindings (series + funnels, which name their
// targets/scopes in the tree like everything else).
type bindingsFile struct {
	Datasets []DocDataset `json:"Datasets"`
	Records  []DocRecord  `json:"Records"`
	Wires    []DocWire    `json:"Wires"`
	Series   []DocSeries  `json:"Series"`
	Funnels  []DocFunnel  `json:"Funnels"`
}

// extractBindings finds the file's *Bindings const (any name ending in
// "Bindings") and decodes its string literal as bindings JSON. A missing
// const means layout-only: no records, no wires — valid for a static card.
func extractBindings(src []byte) (*bindingsFile, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "view.glimmer.go", src, 0)
	if err != nil {
		return nil, fmt.Errorf("unparseable Go: %w", err)
	}
	for _, decl := range f.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.CONST {
			continue
		}
		for _, spec := range gd.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for i, name := range vs.Names {
				if len(name.Name) < 8 || name.Name[len(name.Name)-8:] != "Bindings" {
					continue
				}
				if i >= len(vs.Values) {
					continue
				}
				lit, ok := vs.Values[i].(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					continue
				}
				raw, err := strconv.Unquote(lit.Value)
				if err != nil {
					return nil, fmt.Errorf("undecodable Bindings const: %w", err)
				}
				if raw == "" {
					return &bindingsFile{}, nil
				}
				var b bindingsFile
				if err := json.Unmarshal([]byte(raw), &b); err != nil {
					return nil, fmt.Errorf("undecodable Bindings JSON: %w", err)
				}
				return &b, nil
			}
		}
	}
	return &bindingsFile{}, nil
}
