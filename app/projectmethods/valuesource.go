package projectmethods

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// valueScalarTypes are the Go types a value function may take and return:
// the same scalars the binding coercers speak, so a scanned function always
// has an emittable call shape.
var valueScalarTypes = map[string]bool{
	"string": true, "int": true, "float64": true, "bool": true,
}

// ValueFunc is one pure value function discovered by source scan: a
// formatted title from columns, a label from an id. Recv is the receiver
// type name ("" for package-level functions); Args and Returns are Go
// scalar type idents.
type ValueFunc struct {
	Recv    string
	Name    string
	Args    []string
	Returns string
}

// ScanValueFuncs reads every non-test .go file directly under dir and
// collects the pure scalar functions — up to 8 scalar params, one scalar
// result — the contract a binding value function must satisfy to be
// offerable in a field/cell mapping. Like ScanRowSources it is shallow and
// one-shot; the binding dialogs re-run it when they open. Unexported
// functions are included: dialogs offer them, emit resolves them in the
// page's own package. Test files are skipped; an empty/missing dir yields
// nothing.
func ScanValueFuncs(dir string) []ValueFunc {
	if dir == "" {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	fset := token.NewFileSet()
	seen := map[string]struct{}{}
	var out []ValueFunc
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
			vf, ok := asValueFunc(fn)
			if !ok {
				continue
			}
			key := vf.Recv + "\x00" + vf.Name
			if _, dup := seen[key]; dup {
				continue
			}
			seen[key] = struct{}{}
			out = append(out, vf)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Recv != out[j].Recv {
			return out[i].Recv < out[j].Recv
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// asValueFunc reads a value-function signature off a declaration: an
// optional simple receiver, all-scalar params (no variadics), one scalar
// result. Anything else is not emittable as a binding call.
func asValueFunc(fn *ast.FuncDecl) (ValueFunc, bool) {
	var vf ValueFunc
	if fn.Recv != nil {
		vf.Recv = receiverTypeName(fn.Recv)
		if vf.Recv == "" {
			return vf, false
		}
	}
	if fn.Type == nil || fn.Type.Params == nil {
		return vf, false
	}
	if len(fn.Type.Params.List) > 8 {
		return vf, false
	}
	for _, field := range fn.Type.Params.List {
		if len(field.Names) == 0 {
			return vf, false
		}
		id, ok := field.Type.(*ast.Ident)
		if !ok || !valueScalarTypes[id.Name] {
			return vf, false
		}
		for range field.Names {
			vf.Args = append(vf.Args, id.Name)
		}
	}
	if fn.Type.Results == nil || len(fn.Type.Results.List) != 1 {
		return vf, false
	}
	res := fn.Type.Results.List[0]
	if len(res.Names) > 1 {
		return vf, false
	}
	rid, ok := res.Type.(*ast.Ident)
	if !ok || !valueScalarTypes[rid.Name] {
		return vf, false
	}
	vf.Name = fn.Name.Name
	vf.Returns = rid.Name
	return vf, true
}
