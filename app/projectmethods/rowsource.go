package projectmethods

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// rowSourcePkg is the conventional import name of glimmer's data package. The
// row-source scan matches the return type syntactically (like ScanSignals),
// assuming this import name — the whole codebase imports it as "data".
const rowSourcePkg = "data"

// dataSourcePkg is the conventional import name of glimmer's inputs package,
// home of the Tree-compatible DataSource (data.PagedSource[Row] + Columns()).
const dataSourcePkg = "inputs"

// ScanRowSources reads every non-test .go file directly under dir and collects
// the names of nullary functions and methods whose sole result is a row source
// — inputs.DataSource (drives a Tree or a Container) or the bare
// data.PagedSource[data.Row] (Container only) — the contract a widget's row
// source must satisfy to be offerable as a "Function Call" binding source. The result is
// keyed by the unqualified receiver type name (e.g. "Variants"); package-level
// functions are stored under the empty-string key "". Names are sorted and
// de-duplicated. An empty/missing dir yields an empty map.
//
// Like Scan this is shallow (one directory) and one-shot; the binding dialog
// re-runs it when it opens on a container. Test files are skipped.
func ScanRowSources(dir string) map[string][]string {
	return scanNullaryResults(dir, isPagedRowSource)
}

// ScanPropertySources reads every non-test .go file directly under dir and
// collects the names of nullary functions and methods whose sole result is an
// inputs.PropertySource — the sources a PropertyGrid offers as its "Function
// Call" binding. The result is keyed by the unqualified receiver type name
// (e.g. "Inspector"); package-level functions are stored under the
// empty-string key "". Names are sorted and de-duplicated. An empty/missing dir
// yields an empty map.
//
// Like Scan this is shallow (one directory) and one-shot; the binding dialog
// re-runs it when it opens on a PropertyGrid. Test files are skipped.
func ScanPropertySources(dir string) map[string][]string {
	return scanNullaryResults(dir, func(expr ast.Expr) bool {
		return isSelector(expr, dataSourcePkg, "PropertySource")
	})
}

// scanNullaryResults reads every non-test .go file directly under dir and
// collects the names of nullary functions and methods whose sole result
// satisfies match. The result is keyed by the unqualified receiver type name;
// package-level functions are stored under the empty-string key "". Names are
// sorted and de-duplicated. An empty/missing dir yields an empty map.
func scanNullaryResults(dir string, match func(ast.Expr) bool) map[string][]string {
	if dir == "" {
		return map[string][]string{}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return map[string][]string{}
	}
	fset := token.NewFileSet()
	out := map[string]map[string]struct{}{}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		path := filepath.Join(dir, name)
		src, rerr := os.ReadFile(path)
		if rerr != nil {
			continue
		}
		file, perr := parser.ParseFile(fset, path, src, 0)
		if perr != nil {
			continue
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Name == nil {
				continue
			}
			var recv string
			if fn.Recv != nil {
				recv = receiverTypeName(fn.Recv)
				if recv == "" {
					continue
				}
			}
			if !isNullaryResult(fn.Type, match) {
				continue
			}
			if out[recv] == nil {
				out[recv] = map[string]struct{}{}
			}
			out[recv][fn.Name.Name] = struct{}{}
		}
	}
	res := make(map[string][]string, len(out))
	for recv, names := range out {
		list := make([]string, 0, len(names))
		for n := range names {
			list = append(list, n)
		}
		sort.Strings(list)
		res[recv] = list
	}
	return res
}

// isNullaryResult reports whether ft takes no parameters and has exactly one
// result whose type satisfies match.
func isNullaryResult(ft *ast.FuncType, match func(ast.Expr) bool) bool {
	if ft == nil {
		return false
	}
	if ft.Params != nil && ft.Params.NumFields() != 0 {
		return false
	}
	if ft.Results == nil || ft.Results.NumFields() != 1 {
		return false
	}
	return match(ft.Results.List[0].Type)
}

// FuncColumn is one column a function row-source declares statically, as read
// from a `<Source>Columns` method's `[]inputs.TreeColumn` literal. Name is the
// column Title (the field/label the source renders); Field is the
// data.Row.Record key a picked column binds to ("" for a positional column);
// CellType is the widget it renders the cell with ("" when the literal omits
// it). It is the design-time schema the binding wizard shows for a Function Call
// source, whose real rows and columns only exist once the code runs.
type FuncColumn struct {
	Name     string
	Field    string
	CellType string
	// Kind is the column's declared ValueKind ("bool"/"string"/"number"/…),
	// the wizard's constraint on which cell renderers the field can use.
	Kind string
}

// ScanRowSourceColumns reads every non-test .go file directly under dir and
// collects the static column schema a function row-source declares by naming
// convention: a func/method named `<Source>Columns` (e.g. FieldsSourceColumns
// for the FieldsSource source) whose body is a single `return
// []inputs.TreeColumn{ … }` composite literal. Each element's Title and CellType
// string literals are extracted; anything computed (a call, a variable) is
// skipped — this reads the AST, it never runs the code. The result is keyed
// [receiver][sourceName] (the "Columns" suffix trimmed), mirroring
// ScanRowSources so a discovered source can be joined to its declared columns.
// Package-level funcs land under the empty-string receiver key. Empty/missing
// dir yields an empty map.
func ScanRowSourceColumns(dir string) map[string]map[string][]FuncColumn {
	out := map[string]map[string][]FuncColumn{}
	if dir == "" {
		return out
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return out
	}
	fset := token.NewFileSet()
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		path := filepath.Join(dir, name)
		src, rerr := os.ReadFile(path)
		if rerr != nil {
			continue
		}
		file, perr := parser.ParseFile(fset, path, src, 0)
		if perr != nil {
			continue
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Name == nil {
				continue
			}
			source, ok := strings.CutSuffix(fn.Name.Name, "Columns")
			if !ok || source == "" {
				continue // only `<Source>Columns` decls (not a bare "Columns")
			}
			cols, ok := columnLiteral(fn)
			if !ok {
				continue // body isn't a plain []inputs.TreeColumn literal
			}
			var recv string
			if fn.Recv != nil {
				if recv = receiverTypeName(fn.Recv); recv == "" {
					continue
				}
			}
			if out[recv] == nil {
				out[recv] = map[string][]FuncColumn{}
			}
			out[recv][source] = cols
		}
	}
	return out
}

// columnLiteral extracts the columns from a `<Source>Columns` func whose body is
// exactly `return []inputs.TreeColumn{ {…}, … }`. Returns (cols, true) only when
// the return value is that composite literal; any other body shape yields false
// so a computed Columns() (e.g. `return s.cols`) is ignored rather than
// misread.
func columnLiteral(fn *ast.FuncDecl) ([]FuncColumn, bool) {
	if fn.Body == nil || len(fn.Body.List) != 1 {
		return nil, false
	}
	ret, ok := fn.Body.List[0].(*ast.ReturnStmt)
	if !ok || len(ret.Results) != 1 {
		return nil, false
	}
	lit, ok := ret.Results[0].(*ast.CompositeLit)
	if !ok {
		return nil, false
	}
	at, ok := lit.Type.(*ast.ArrayType)
	if !ok || !isSelector(at.Elt, dataSourcePkg, "TreeColumn") {
		return nil, false
	}
	cols := make([]FuncColumn, 0, len(lit.Elts))
	for _, el := range lit.Elts {
		cl, ok := el.(*ast.CompositeLit)
		if !ok {
			continue
		}
		var c FuncColumn
		for _, f := range cl.Elts {
			kv, ok := f.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			key, ok := kv.Key.(*ast.Ident)
			if !ok {
				continue
			}
			switch key.Name {
			case "Title":
				c.Name = stringLit(kv.Value)
			case "Field":
				c.Field = stringLit(kv.Value)
			case "CellType":
				c.CellType = stringLit(kv.Value)
			case "ValueKind":
				c.Kind = stringLit(kv.Value)
			}
		}
		if c.Name != "" {
			cols = append(cols, c)
		}
	}
	return cols, true
}

// stringLit returns the unquoted value of a string-literal expression, or "" for
// anything else (a constant reference, an expression).
func stringLit(expr ast.Expr) string {
	bl, ok := expr.(*ast.BasicLit)
	if !ok || bl.Kind != token.STRING {
		return ""
	}
	s, err := strconv.Unquote(bl.Value)
	if err != nil {
		return ""
	}
	return s
}

// isPagedRowSource reports whether expr is a row-source result type — either
// inputs.DataSource (the Tree-compatible source: data.PagedSource[Row] plus
// Columns()) or the bare data.PagedSource[data.Row] (a container-only source).
func isPagedRowSource(expr ast.Expr) bool {
	// inputs.DataSource — a plain SelectorExpr.
	if isSelector(expr, dataSourcePkg, "DataSource") {
		return true
	}
	// data.PagedSource[data.Row] — an IndexExpr instantiating the generic.
	idx, ok := expr.(*ast.IndexExpr)
	if !ok {
		return false
	}
	return isSelector(idx.X, rowSourcePkg, "PagedSource") &&
		isSelector(idx.Index, rowSourcePkg, "Row")
}

// isSelector reports whether expr is the qualified identifier `pkg.name`.
func isSelector(expr ast.Expr, pkg, name string) bool {
	sel, ok := expr.(*ast.SelectorExpr)
	if !ok || sel.Sel == nil || sel.Sel.Name != name {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && id.Name == pkg
}
