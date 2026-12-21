package goread

import (
	"bytes"
	"go/ast"
	gofmt "go/format"
	"go/printer"
	"go/token"
	"strings"

	"example.com/garnish/app/models"
	"example.com/garnish/app/sourcetrip"
)

// syntheticSetters are the SetterCall names goread invents for statements
// whose source shape is not a plain setter (AddTab, Add, ApplyVariant, …).
// They have no `v.Name(…)` spelling to carry, so a drop of one is never
// written back verbatim.
var syntheticSetters = map[string]bool{
	"VariantName": true, "addButton": true, "AllowNone": true, "menuBarTitle": true,
	"addTabLabel": true, "stepLabel": true, "stepKey": true, "stepCompleted": true,
	"cardIndex": true, "addTabSpacer": true, "sectionPriority": true,
	"sectionCollapse": true, "addTabAction": true, "addTabMenuAction": true,
	"shellArea": true, "pageTitle": true, "pageIcon": true, "pageBadge": true,
}

// splitCarried matches drops back to the SetterCalls they came from (see
// findDropped) without rendering them. A setter with no catalog field is
// carried, never discarded — but the carried strings name the source's
// locals, and the names the emitter will declare them under are only known
// once the document is built, so decodeBuild stashes the calls here and
// renders them at the end (see renderCarriedCalls). The statements stay in
// the drops list as well (except after-build calls, see
// withoutAfterBuildCalls) — "not modelled" is still what --explain and the
// staged-page gate must report; what changed is that the save no longer loses
// them. Synthetic setters (no `v.Name(…)` spelling) and unprintable values
// are not carried.
//
// after is the source offset of the root's first AddChild, or -1. A carried
// call that sits after it is returned in trailing rather than carried: it ran
// once the children existed (`t.wire()`, a hand-written `page.bindData()`
// that resolves children by id), so the emitter must write it after them too
// — see TrailingCallsKey. Only the root passes an offset.
func splitCarried(setters []sourcetrip.SetterCall, drops []sourcetrip.Drop, after int) (carried, trailing []sourcetrip.SetterCall) {
	for _, d := range drops {
		s, ok := findDropped(setters, d)
		if !ok {
			continue
		}
		if after >= 0 && s.Pos.Offset > after {
			trailing = append(trailing, s)
			continue
		}
		carried = append(carried, s)
	}
	return carried, trailing
}

// isAfterBuildCall reports whether s is a zero-argument method call, the
// shape of an after-build call (page.bindData(), t.wire()).
func isAfterBuildCall(s sourcetrip.SetterCall) bool {
	return !s.IsAssign && len(s.Args) == 0
}

// withoutAfterBuildCalls returns drops without the receiver's after-build
// calls: a drop whose statement (findDropped) sits after offset `after`
// (the root's first AddChild) and is a zero-argument call. Such a call is
// modelled: it rides TrailingCallsKey and is written back after the
// children, so it is not a drop. after < 0 returns drops unchanged.
func withoutAfterBuildCalls(drops []sourcetrip.Drop, setters []sourcetrip.SetterCall, after int) []sourcetrip.Drop {
	if after < 0 {
		return drops
	}
	kept := drops[:0:0]
	for _, d := range drops {
		s, ok := findDropped(setters, d)
		if ok && isAfterBuildCall(s) && s.Pos.Offset > after {
			continue
		}
		kept = append(kept, d)
	}
	return kept
}

// renderCarriedCalls renders the SetterCalls splitCarried stashed, with every
// Build local rewritten to the identifier the emitter will declare it under
// (names: source local -> emitted local, from models.NewVarNamer over the
// document, with the receiver's own rename as one entry). An argument that
// mentions the receiver is rewritten the same way, so the carried text still
// names the receiver after the rename. Locals that are not nodes (a member
// alias) have no entry and are left as written. Unprintable values are not
// carried.
func renderCarriedCalls(fset *token.FileSet, builders map[string]*nodeBuilder, nodes map[string]*models.NodeJSON, order []string, names map[string]string) {
	for _, v := range order {
		b := builders[v]
		n := nodes[v]
		if b == nil || n == nil || (len(b.carriedCalls) == 0 && len(b.trailingCalls) == 0) {
			continue
		}
		if n.Props == nil {
			n.Props = map[string]interface{}{}
		}
		for _, s := range b.carriedCalls {
			text, ok := renderCarried(fset, s, names)
			if !ok {
				continue
			}
			n.Props["opaqueCalls"] = appendPropStrings(n.Props["opaqueCalls"], text)
		}
		for _, s := range b.trailingCalls {
			text, ok := renderCarried(fset, s, names)
			if !ok {
				continue
			}
			n.Props[sourcetrip.TrailingCallsKey] = appendPropStrings(n.Props[sourcetrip.TrailingCallsKey], text)
		}
	}
}

// appendPropStrings appends one carried "Method(arg, …)" / "Field = value"
// line to a props entry that already holds that shape, tolerating the two
// slice shapes the round-trip produces.
func appendPropStrings(raw interface{}, text string) []interface{} {
	switch t := raw.(type) {
	case []interface{}:
		return append(t, text)
	case []string:
		out := make([]interface{}, 0, len(t)+1)
		for _, s := range t {
			out = append(out, s)
		}
		return append(out, text)
	default:
		return []interface{}{text}
	}
}

func findDropped(setters []sourcetrip.SetterCall, d sourcetrip.Drop) (sourcetrip.SetterCall, bool) {
	for _, s := range setters {
		// A Subscribe* call is wiring, not a setter: it belongs to the wire
		// model (the Connect tab), so an unmodelled one stays a reported drop
		// rather than riding along as opaque text.
		if s.Pos != d.Pos || syntheticSetters[s.Name] || strings.Contains(s.Name, ":") || strings.HasPrefix(s.Name, "Subscribe") {
			continue
		}
		shape := s.Name + "(…)"
		if s.IsAssign {
			shape = s.Name + " = …"
		}
		if shape == d.Stmt {
			return s, true
		}
	}
	return sourcetrip.SetterCall{}, false
}

func renderCarried(fset *token.FileSet, s sourcetrip.SetterCall, names map[string]string) (string, bool) {
	args := make([]string, 0, len(s.Args))
	for _, a := range s.Args {
		var buf bytes.Buffer
		if err := printer.Fprint(&buf, fset, renameIdent(a, names)); err != nil {
			return "", false
		}
		args = append(args, buf.String())
	}
	if s.IsAssign {
		if len(args) != 1 {
			return "", false
		}
		return s.Name + " = " + args[0], true
	}
	return s.Name + "(" + strings.Join(args, ", ") + ")", true
}

// recvRename names Build's locals as the source spells them and as the
// emitter will spell them. Text goread keeps verbatim — an opaque child's
// call, the calls made on it, an expression-valued size call — is rendered
// with the source names renamed, so a carried `newStrip(c.ID() + ".strip")`
// still names the receiver after the emitter renames `c` to `chat`. Without
// the rename the re-emitted Build refers to a receiver that no longer exists.
//
// src/dst name the receiver (dst is models.ReceiverVarName of the root type)
// for the call sites that only the receiver can appear in. names, when
// non-nil, maps every Build local to the identifier the emitter will declare
// it under (models.NewVarNamer over the document, with the receiver's own
// rename as one entry) and replaces src/dst; it is what carried setter text
// renders with once the document exists.
type recvRename struct {
	src, dst string
	names    map[string]string
}

// renamedIdent records one identifier spelling so render can restore it.
type renamedIdent struct {
	id   *ast.Ident
	orig string
}

// lookup resolves one local to its emitted spelling.
func (r recvRename) lookup(name string) (string, bool) {
	if r.names != nil {
		to, ok := r.names[name]
		return to, ok
	}
	if r.src != "" && name == r.src {
		return r.dst, r.src != r.dst
	}
	return "", false
}

// render prints n with every identifier that names a Build local spelled as
// the emitter will spell it. Selector field names and composite-literal keys
// are not references to a local and keep their spelling, and a function
// literal whose parameters shadow a local is left alone. format selects
// go/format.Node (the opaque call key's spelling) over go/printer. The AST is
// renamed in place for the print and restored before return.
func (r recvRename) render(fset *token.FileSet, n ast.Node, format bool) (string, error) {
	var renamed []renamedIdent
	skip := map[*ast.Ident]bool{}
	ast.Inspect(n, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.SelectorExpr:
			skip[n.Sel] = true
		case *ast.KeyValueExpr:
			if k, ok := n.Key.(*ast.Ident); ok {
				skip[k] = true
			}
		case *ast.FuncLit:
			for _, f := range n.Type.Params.List {
				for _, nm := range f.Names {
					if _, ok := r.lookup(nm.Name); ok {
						return false
					}
				}
			}
		case *ast.Ident:
			if to, ok := r.lookup(n.Name); ok && !skip[n] {
				renamed = append(renamed, renamedIdent{n, n.Name})
				n.Name = to
			}
		}
		return true
	})
	defer func() {
		for _, rn := range renamed {
			rn.id.Name = rn.orig
		}
	}()
	var buf bytes.Buffer
	var err error
	if format {
		err = gofmt.Node(&buf, fset, n)
	} else {
		err = printer.Fprint(&buf, fset, n)
	}
	return buf.String(), err
}

// renameIdent returns e with every identifier that names maps replaced by its
// mapping — the carried-text half of the emitter's local rename (see
// models.NewVarNamer). Selector field names and composite-literal keys are not
// references to a local and keep their spelling, and a function literal whose
// parameters shadow a mapped name keeps that name inside its body. The input
// tree is never mutated: every rewritten spine is a fresh clone. Nodes the
// walk does not cover are returned unchanged — carried text is never rewritten
// into a shape the parser did not already accept.
func renameIdent(e ast.Expr, names map[string]string) ast.Expr {
	if len(names) == 0 || e == nil {
		return e
	}
	switch v := e.(type) {
	case *ast.Ident:
		if to, ok := names[v.Name]; ok {
			cp := *v
			cp.Name = to
			return &cp
		}
		return e
	case *ast.SelectorExpr:
		cp := *v
		cp.X = renameIdent(v.X, names)
		return &cp
	case *ast.CallExpr:
		cp := *v
		cp.Fun = renameIdent(v.Fun, names)
		cp.Args = renameExprList(v.Args, names)
		return &cp
	case *ast.StarExpr:
		cp := *v
		cp.X = renameIdent(v.X, names)
		return &cp
	case *ast.UnaryExpr:
		cp := *v
		cp.X = renameIdent(v.X, names)
		return &cp
	case *ast.BinaryExpr:
		cp := *v
		cp.X = renameIdent(v.X, names)
		cp.Y = renameIdent(v.Y, names)
		return &cp
	case *ast.ParenExpr:
		cp := *v
		cp.X = renameIdent(v.X, names)
		return &cp
	case *ast.IndexExpr:
		cp := *v
		cp.X = renameIdent(v.X, names)
		cp.Index = renameIdent(v.Index, names)
		return &cp
	case *ast.IndexListExpr:
		cp := *v
		cp.X = renameIdent(v.X, names)
		cp.Indices = renameExprList(v.Indices, names)
		return &cp
	case *ast.SliceExpr:
		cp := *v
		cp.X = renameIdent(v.X, names)
		if v.Low != nil {
			cp.Low = renameIdent(v.Low, names)
		}
		if v.High != nil {
			cp.High = renameIdent(v.High, names)
		}
		if v.Max != nil {
			cp.Max = renameIdent(v.Max, names)
		}
		return &cp
	case *ast.TypeAssertExpr:
		cp := *v
		cp.X = renameIdent(v.X, names)
		return &cp
	case *ast.CompositeLit:
		cp := *v
		// The literal's type names a package, never a Build local; only the
		// element values can reference one (keys name fields).
		cp.Elts = renameExprList(v.Elts, names)
		return &cp
	case *ast.KeyValueExpr:
		cp := *v
		cp.Value = renameIdent(v.Value, names)
		return &cp
	case *ast.FuncLit:
		cp := *v
		sub := names
		if shadowed := funcLitParams(v.Type, names); len(shadowed) > 0 {
			sub = withoutNames(names, shadowed)
		}
		if v.Body != nil {
			cp.Body = renameBlock(v.Body, sub)
		}
		return &cp
	}
	return e
}

// renameExprList renames a list of argument or element expressions.
func renameExprList(list []ast.Expr, names map[string]string) []ast.Expr {
	if list == nil {
		return nil
	}
	out := make([]ast.Expr, len(list))
	for i, x := range list {
		out[i] = renameIdent(x, names)
	}
	return out
}

// funcLitParams returns the function type's parameter names that shadow a
// mapped Build local.
func funcLitParams(ft *ast.FuncType, names map[string]string) map[string]bool {
	var out map[string]bool
	if ft == nil || ft.Params == nil {
		return nil
	}
	for _, f := range ft.Params.List {
		for _, nm := range f.Names {
			if _, ok := names[nm.Name]; ok {
				if out == nil {
					out = map[string]bool{}
				}
				out[nm.Name] = true
			}
		}
	}
	return out
}

// withoutNames returns names minus the shadowed entries.
func withoutNames(names map[string]string, skip map[string]bool) map[string]string {
	sub := make(map[string]string, len(names))
	for k, v := range names {
		if !skip[k] {
			sub[k] = v
		}
	}
	return sub
}

// renameBlock renames the statements of a function-literal body.
func renameBlock(b *ast.BlockStmt, names map[string]string) *ast.BlockStmt {
	if b == nil {
		return nil
	}
	cp := *b
	cp.List = make([]ast.Stmt, len(b.List))
	for i, s := range b.List {
		cp.List[i] = renameStmt(s, names)
	}
	return &cp
}

// renameStmt renames the local references of one function-literal body
// statement. A `:=` left-hand side declares its identifiers, so only the
// right-hand side is renamed; every other position references its locals.
func renameStmt(s ast.Stmt, names map[string]string) ast.Stmt {
	if len(names) == 0 || s == nil {
		return s
	}
	switch v := s.(type) {
	case *ast.ExprStmt:
		cp := *v
		cp.X = renameIdent(v.X, names)
		return &cp
	case *ast.AssignStmt:
		cp := *v
		if v.Tok == token.DEFINE {
			cp.Rhs = renameExprList(v.Rhs, names)
			return &cp
		}
		cp.Lhs = renameExprList(v.Lhs, names)
		cp.Rhs = renameExprList(v.Rhs, names)
		return &cp
	case *ast.ReturnStmt:
		cp := *v
		cp.Results = renameExprList(v.Results, names)
		return &cp
	case *ast.IncDecStmt:
		cp := *v
		cp.X = renameIdent(v.X, names)
		return &cp
	case *ast.SendStmt:
		cp := *v
		cp.Chan = renameIdent(v.Chan, names)
		cp.Value = renameIdent(v.Value, names)
		return &cp
	case *ast.IfStmt:
		cp := *v
		if v.Init != nil {
			cp.Init = renameStmt(v.Init, names)
		}
		cp.Cond = renameIdent(v.Cond, names)
		cp.Body = renameBlock(v.Body, names)
		switch e := v.Else.(type) {
		case *ast.BlockStmt:
			cp.Else = renameBlock(e, names)
		case *ast.IfStmt:
			cp.Else = renameStmt(e, names)
		}
		return &cp
	case *ast.BlockStmt:
		return renameBlock(v, names)
	case *ast.GoStmt:
		cp := *v
		if c, ok := renameIdent(v.Call, names).(*ast.CallExpr); ok {
			cp.Call = c
		}
		return &cp
	case *ast.DeferStmt:
		cp := *v
		if c, ok := renameIdent(v.Call, names).(*ast.CallExpr); ok {
			cp.Call = c
		}
		return &cp
	}
	return s
}

// dropGeneratedBindCalls removes the root's carried `bindData()`,
// `bindRecords()` and `bindConditions()` calls when this file declares the
// generated method of that name. The emitter writes a generated method's call
// itself (// Data section), so carrying it as well would call the method
// twice; a method that is hand-written, or lives in a sibling file, has no
// generated twin, and its call is authored text.
func dropGeneratedBindCalls(doc *models.Document, generated map[string]bool) {
	for _, key := range []string{"opaqueCalls", sourcetrip.TrailingCallsKey} {
		raw, ok := doc.Root.Props[key].([]interface{})
		if !ok {
			continue
		}
		kept := raw[:0:0]
		for _, r := range raw {
			c, _ := r.(string)
			name := strings.TrimSuffix(c, "()")
			if name != c && generated[name] {
				continue
			}
			kept = append(kept, r)
		}
		if len(kept) == 0 {
			delete(doc.Root.Props, key)
			continue
		}
		doc.Root.Props[key] = kept
	}
}
