// Package projectmethods scans a single directory's Go source for methods
// declared on a named receiver type and for package-level functions,
// returning each method's name and parameter types. Garnish offers these as
// candidate targets a page's signals can subscribe to: a wire from
// `btn.Clicked` to `people.onAdd` calls a method on the page receiver, and
// the .glimmer.go file's sibling .go files are where those handlers live.
// Both exported and unexported callables are included; package-level
// functions are returned under the empty-string key "".
//
// The scan is shallow (one directory, no recursion) and one-shot — the
// designer re-runs it on canvas-tab change. Test files are skipped.
package projectmethods

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"example.com/garnish/app/catalog"
)

// Scan reads every non-test .go file directly under dir and collects
// methods (exported and unexported) whose receiver is a named type (value or
// pointer) and package-level functions (no receiver). The result is keyed by
// the unqualified receiver type name (e.g. "People"); package-level functions
// are stored under the empty-string key "".
//
// Each entry carries the first sentence of the callable's doc comment (Doc)
// and the basename of its declaring file (File), so a picker can say what a
// handler does and group functions by where they live.
//
// An empty/missing dir yields an empty map.
func Scan(dir string) map[string][]catalog.MethodEntry {
	if dir == "" {
		return map[string][]catalog.MethodEntry{}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return map[string][]catalog.MethodEntry{}
	}
	fset := token.NewFileSet()
	out := map[string]map[string]catalog.MethodEntry{}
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
		file, perr := parser.ParseFile(fset, path, src, parser.ParseComments)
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
			// recv == "" means package-level function; stored under that key.
			if out[recv] == nil {
				out[recv] = map[string]catalog.MethodEntry{}
			}
			out[recv][fn.Name.Name] = catalog.MethodEntry{
				Name:       fn.Name.Name,
				ParamTypes: paramTypes(fn.Type),
				Doc:        firstSentence(fn.Doc.Text()),
				File:       name,
			}
		}
	}
	res := make(map[string][]catalog.MethodEntry, len(out))
	for recv, methods := range out {
		list := make([]catalog.MethodEntry, 0, len(methods))
		for _, m := range methods {
			list = append(list, m)
		}
		sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
		res[recv] = list
	}
	return res
}

// firstSentence flattens a doc comment to its first sentence on one line —
// the synopsis a picker row or tooltip shows. A sentence ends at the first
// period followed by whitespace; a comment with no such period is returned
// whole (whitespace collapsed). Empty in, empty out.
func firstSentence(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	for i := 0; i+1 < len(s); i++ {
		if s[i] == '.' && s[i+1] == ' ' {
			return s[:i+1]
		}
	}
	return s
}

// receiverTypeName returns the unqualified name of a method's receiver
// type, accepting either a value receiver (`(d Designer)`) or a pointer
// receiver (`(d *Designer)`). Returns "" for shapes we don't understand
// (parametric types, etc.).
func receiverTypeName(recv *ast.FieldList) string {
	if recv == nil || len(recv.List) == 0 {
		return ""
	}
	t := recv.List[0].Type
	if star, ok := t.(*ast.StarExpr); ok {
		t = star.X
	}
	if id, ok := t.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}

// paramTypes returns one string per declared parameter, in source order.
// A single field with multiple names (`(a, b int)`) yields one entry per
// name. The vocabulary matches the catalog's: "int", "float64", "string",
// "bool" for the literal-arg cases sigMethodMatch recognises; anything
// else stringifies the AST type (e.g. "*models.Document"), which only
// matches a signal with the exact same param-type string.
func paramTypes(ft *ast.FuncType) []string {
	if ft == nil || ft.Params == nil {
		return nil
	}
	var out []string
	for _, field := range ft.Params.List {
		tn := typeName(field.Type)
		n := len(field.Names)
		if n == 0 {
			n = 1
		}
		for i := 0; i < n; i++ {
			out = append(out, tn)
		}
	}
	return out
}

// typeName stringifies an AST type expression in the same vocabulary
// catalog ParamTypes uses. Falls back to "" for shapes we don't model;
// callers can treat "" as "incompatible with anything" without crashing.
func typeName(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.Ident:
		return t.Name
	case *ast.StarExpr:
		inner := typeName(t.X)
		if inner == "" {
			return ""
		}
		return "*" + inner
	case *ast.SelectorExpr:
		pkg := typeName(t.X)
		if pkg == "" || t.Sel == nil {
			return ""
		}
		return pkg + "." + t.Sel.Name
	case *ast.ArrayType:
		if t.Len != nil {
			return "" // fixed-size arrays not modelled
		}
		elem := typeName(t.Elt)
		if elem == "" {
			return ""
		}
		return "[]" + elem
	}
	return ""
}

// ScanSignals reads every non-test .go file directly under dir and detects
// Subscribe* methods — methods named Subscribe<Name> whose single parameter is
// a function type (fn func() or fn func(T)) and whose sole return is also a
// function type (the unsubscribe handle). This is the core.Publisher[T]
// pattern: things that receive function pointers and store them in a list are
// signals. The result is keyed by the unqualified receiver type name; package-
// level functions are never signals and are not included.
func ScanSignals(dir string) map[string][]catalog.SignalEntry {
	if dir == "" {
		return map[string][]catalog.SignalEntry{}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return map[string][]catalog.SignalEntry{}
	}
	fset := token.NewFileSet()
	out := map[string]map[string]catalog.SignalEntry{}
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
			if !ok || fn.Name == nil || fn.Recv == nil {
				continue
			}
			if !strings.HasPrefix(fn.Name.Name, "Subscribe") {
				continue
			}
			sigName := fn.Name.Name[len("Subscribe"):]
			if sigName == "" {
				continue
			}
			recv := receiverTypeName(fn.Recv)
			if recv == "" {
				continue
			}
			if !isSubscribeSignature(fn.Type) {
				continue
			}
			paramType := subscribePayloadType(fn.Type)
			if out[recv] == nil {
				out[recv] = map[string]catalog.SignalEntry{}
			}
			out[recv][sigName] = catalog.SignalEntry{Name: sigName, ParamType: paramType}
		}
	}
	res := make(map[string][]catalog.SignalEntry, len(out))
	for recv, sigs := range out {
		list := make([]catalog.SignalEntry, 0, len(sigs))
		for _, s := range sigs {
			list = append(list, s)
		}
		sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
		res[recv] = list
	}
	return res
}

// isSubscribeSignature reports whether ft matches the Publisher[T] Subscribe
// pattern: exactly one parameter (a func type) and exactly one result (a func
// type). Both the nullary func() and the typed func(T) variants are accepted.
func isSubscribeSignature(ft *ast.FuncType) bool {
	if ft == nil {
		return false
	}
	if ft.Params == nil || ft.Params.NumFields() != 1 {
		return false
	}
	if _, ok := ft.Params.List[0].Type.(*ast.FuncType); !ok {
		return false
	}
	if ft.Results == nil || ft.Results.NumFields() != 1 {
		return false
	}
	if _, ok := ft.Results.List[0].Type.(*ast.FuncType); !ok {
		return false
	}
	return true
}

// subscribePayloadType extracts the signal's payload type string from a
// Subscribe method. For `fn func(T)` it returns typeName(T); for `fn func()`
// it returns "" (nullary signal). The inner func is expected to have at most
// one parameter; multi-param inner functions return "" (treated as nullary).
func subscribePayloadType(ft *ast.FuncType) string {
	if ft == nil || ft.Params == nil || len(ft.Params.List) == 0 {
		return ""
	}
	inner, ok := ft.Params.List[0].Type.(*ast.FuncType)
	if !ok || inner.Params == nil || inner.Params.NumFields() == 0 {
		return ""
	}
	if inner.Params.NumFields() != 1 {
		return ""
	}
	return typeName(inner.Params.List[0].Type)
}
