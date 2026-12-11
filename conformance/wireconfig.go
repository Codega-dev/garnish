package conformance

import (
	"fmt"
	"go/ast"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
)

// This rule guards the configuration-behaviour boundary: a page's constant
// widget configuration belongs in the designer-owned .glimmer.go Build(),
// where the designer can show and edit it (or carry it verbatim and report
// it as a drop). A hand-written wire() that calls cb.SetValue("member")
// configures invisibly — the page behaves, the designer lies. Behaviour and
// state (validators, mutators, call results, run-time variables, handler
// bodies) legitimately live in Go and are never flagged here.

const ruleWireConfig = "wire-config"

// CheckWireConfig flags constant widget configuration set from
// construction-time Go code instead of declared in Build(). Scope is
// Consumer-tier files in a directory that holds at least one .glimmer.go
// (excluding .glimmer.go, *_shot.go and _test.go files themselves).
// Files under cards/refscreens/ (untracked scratch work) are excluded.
//
// Per such directory it reads the Build() receiver type and the declared
// widget ids from each .glimmer.go, finds the construction-time functions in
// each sibling file (New<T> plus the T/*T methods it calls, transitively,
// never descending into a func literal), resolves widget handles there
// exactly as dualCodeSubs does, and flags Set<Name>(constant...) calls and
// <Field> = constant assignments. Subscribe*, SetMinSize, SetMaxSize,
// SetPreferredSize (the recorded carve-out) and SetSource are never flagged,
// nor is any statement with a non-constant argument, nor a line carrying
// // conformance:ignore wire-config.
func CheckWireConfig(cfg Config) []Finding {
	// Pass 1 (shared walk, so unreadable files are still reported under
	// the scan pseudo-rule like every other rule): collect parsed files
	// per directory.
	byDir := map[string][]parsedFile{}
	walkFiles(cfg, func(cfg Config, f parsedFile) []Finding {
		if f.Tier != Consumer || cfg.exempt(ruleWireConfig, f.Key) || isRefscreenKey(f.Key) {
			return nil
		}
		dir := filepath.Dir(f.Abs)
		byDir[dir] = append(byDir[dir], f)
		return nil
	})
	var out []Finding
	for _, files := range byDir {
		out = append(out, checkWireConfigDir(files)...)
	}
	sortFindings(out)
	return out
}

// checkWireConfigDir joins one directory's designer Build() declarations
// against its sibling code files: every constant configuration a
// construction-time function applies to a declared widget id is one finding
// at the code site.
func checkWireConfigDir(files []parsedFile) []Finding {
	var glimmer, siblings []parsedFile
	for _, f := range files {
		base := filepath.Base(f.Abs)
		if strings.HasSuffix(base, ".glimmer.go") {
			glimmer = append(glimmer, f)
			continue
		}
		if strings.HasSuffix(base, "_shot.go") || strings.HasSuffix(base, "_test.go") {
			continue
		}
		siblings = append(siblings, f)
	}
	if len(glimmer) == 0 || len(siblings) == 0 {
		return nil
	}
	types := map[string]bool{}
	ids := map[string]bool{}
	for _, g := range glimmer {
		for _, decl := range g.AST.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Name.Name != "Build" || fn.Recv == nil || fn.Body == nil {
				continue
			}
			if len(fn.Recv.List) > 0 {
				if base := wireConfigRecvBase(fn.Recv.List[0].Type); base != "" {
					types[base] = true
				}
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || !strings.HasPrefix(sel.Sel.Name, "New") || len(call.Args) < 1 {
					return true
				}
				lit, ok := call.Args[0].(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					return true
				}
				id, err := strconv.Unquote(lit.Value)
				if err != nil || id == "" {
					return true
				}
				ids[id] = true
				return true
			})
		}
	}
	if len(types) == 0 || len(ids) == 0 {
		return nil
	}
	// Index the sibling declarations: seeds are New<T>, and the methods
	// are every T/*T method by name.
	methodsByName := map[string][]*ast.FuncDecl{}
	fileOf := map[*ast.FuncDecl]int{}
	var seeds []*ast.FuncDecl
	for i := range siblings {
		for _, decl := range siblings[i].AST.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			fileOf[fn] = i
			if fn.Recv == nil {
				for t := range types {
					if fn.Name.Name == "New"+t {
						seeds = append(seeds, fn)
					}
				}
				continue
			}
			if len(fn.Recv.List) == 0 {
				continue
			}
			if base := wireConfigRecvBase(fn.Recv.List[0].Type); base != "" && types[base] {
				methodsByName[fn.Name.Name] = append(methodsByName[fn.Name.Name], fn)
			}
		}
	}
	if len(seeds) == 0 {
		return nil
	}
	// Transitively add every T/*T method called as <recv>.<method>() from
	// a construction-time function, never descending into a func literal
	// (a closure runs later, as a handler).
	ctor := map[*ast.FuncDecl]bool{}
	queue := append([]*ast.FuncDecl(nil), seeds...)
	for _, s := range seeds {
		ctor[s] = true
	}
	for len(queue) > 0 {
		fn := queue[0]
		queue = queue[1:]
		for _, name := range wireConfigCalledMethods(fn) {
			for _, m := range methodsByName[name] {
				if !ctor[m] {
					ctor[m] = true
					queue = append(queue, m)
				}
			}
		}
	}
	var out []Finding
	for i := range siblings {
		f := siblings[i]
		// Struct fields stored from FindByID resolve across methods (the
		// wireShell pattern: resolved in one, configured in another), so
		// they are collected file-wide, exactly as dualCodeSubs does.
		fields := map[string]string{}
		ast.Inspect(f.AST, func(n ast.Node) bool {
			as, ok := n.(*ast.AssignStmt)
			if !ok {
				return true
			}
			id, ok := dualFindByID(as)
			if !ok {
				return false
			}
			for _, lhs := range as.Lhs {
				if sel, ok := lhs.(*ast.SelectorExpr); ok {
					fields[sel.Sel.Name] = id
				}
			}
			return false
		})
		var fileFindings []Finding
		for _, decl := range f.AST.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil || !ctor[fn] {
				continue
			}
			locals := map[string]string{}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if _, ok := n.(*ast.FuncLit); ok {
					return false
				}
				as, ok := n.(*ast.AssignStmt)
				if !ok {
					return true
				}
				id, ok := dualFindByID(as)
				if !ok {
					return true
				}
				for _, lhs := range as.Lhs {
					if ident, ok := lhs.(*ast.Ident); ok && ident.Name != "_" {
						locals[ident.Name] = id
					}
				}
				return false
			})
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if _, ok := n.(*ast.FuncLit); ok {
					return false
				}
				switch n := n.(type) {
				case *ast.CallExpr:
					sel, ok := n.Fun.(*ast.SelectorExpr)
					if !ok {
						return true
					}
					name := sel.Sel.Name
					if strings.HasPrefix(name, "Subscribe") || name == "SetSource" ||
						name == "SetMinSize" || name == "SetMaxSize" || name == "SetPreferredSize" {
						return true
					}
					if !strings.HasPrefix(name, "Set") || len(name) <= 3 || len(n.Args) == 0 {
						return true
					}
					for _, arg := range n.Args {
						if !wireConfigConst(arg) {
							return true
						}
					}
					id, ok := dualReceiverID(sel.X, locals, fields)
					if !ok || !ids[id] {
						return true
					}
					line := f.line(sel.Sel.Pos())
					if ignoredOnLine(f, line, ruleWireConfig) {
						return true
					}
					fileFindings = append(fileFindings, Finding{
						File: f.Abs, Line: line, Rule: ruleWireConfig, Severity: Advisory,
						Message: fmt.Sprintf("constant configuration in wire() is invisible to the designer: declare `%s.%s(…)` in Build() (it is carried verbatim if the catalog does not model it yet)",
							wireConfigRecvText(sel.X), name),
					})
					return true
				case *ast.AssignStmt:
					if n.Tok != token.ASSIGN || len(n.Lhs) != 1 || len(n.Rhs) != 1 {
						return true
					}
					sel, ok := n.Lhs[0].(*ast.SelectorExpr)
					if !ok || !wireConfigConst(n.Rhs[0]) {
						return true
					}
					id, ok := dualReceiverID(sel.X, locals, fields)
					if !ok || !ids[id] {
						return true
					}
					line := f.line(n.Pos())
					if ignoredOnLine(f, line, ruleWireConfig) {
						return true
					}
					fileFindings = append(fileFindings, Finding{
						File: f.Abs, Line: line, Rule: ruleWireConfig, Severity: Advisory,
						Message: fmt.Sprintf("constant configuration in wire() is invisible to the designer: declare `%s.%s(…)` in Build() (it is carried verbatim if the catalog does not model it yet)",
							wireConfigRecvText(sel.X), sel.Sel.Name),
					})
					return true
				}
				return true
			})
		}
		if ceiling, listed := wireConfigBacklog[f.Key]; !listed || len(fileFindings) > ceiling {
			why := "a file not in wireConfigBacklog may not configure by hand"
			if listed {
				why = fmt.Sprintf("constant configuration rose past this file's wireConfigBacklog count (%d -> %d)", ceiling, len(fileFindings))
			}
			for i := range fileFindings {
				fileFindings[i].Severity = Blocking
				fileFindings[i].Message = "above the wire-config backlog - " + why + " — " + fileFindings[i].Message
			}
		}
		out = append(out, fileFindings...)
	}
	return out
}

// wireConfigRecvBase reports the base type name of a method receiver type,
// unwrapping one pointer level: *T and T both yield T.
func wireConfigRecvBase(e ast.Expr) string {
	if star, ok := e.(*ast.StarExpr); ok {
		e = star.X
	}
	if ident, ok := e.(*ast.Ident); ok {
		return ident.Name
	}
	return ""
}

// wireConfigCalledMethods lists the method names called as
// <recv>.<method>() in fn's body, never descending into a func literal.
func wireConfigCalledMethods(fn *ast.FuncDecl) []string {
	var out []string
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if _, ok := n.(*ast.FuncLit); ok {
			return false
		}
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
			out = append(out, sel.Sel.Name)
		}
		return true
	})
	return out
}

// wireConfigConst reports whether e is a compile-time constant for this
// rule's purposes: a literal, true/false/nil, an exported enum constant
// (pkg.CONST), a literal composite of constants, or a parenthesised or
// negated constant. Anything else — a func literal, a call result, a value
// that refers to the page receiver, a run-time variable — is behaviour or
// state and legitimately lives in Go.
func wireConfigConst(e ast.Expr) bool {
	switch t := e.(type) {
	case *ast.BasicLit:
		return true
	case *ast.Ident:
		return t.Name == "true" || t.Name == "false" || t.Name == "nil"
	case *ast.SelectorExpr:
		if _, ok := t.X.(*ast.Ident); !ok {
			return false
		}
		if t.Sel.Name == "" {
			return false
		}
		c := t.Sel.Name[0]
		return c >= 'A' && c <= 'Z'
	case *ast.CompositeLit:
		for _, el := range t.Elts {
			if kv, ok := el.(*ast.KeyValueExpr); ok {
				if !wireConfigConst(kv.Value) {
					return false
				}
				continue
			}
			if !wireConfigConst(el) {
				return false
			}
		}
		return true
	case *ast.UnaryExpr:
		return wireConfigConst(t.X)
	case *ast.ParenExpr:
		return wireConfigConst(t.X)
	default:
		return false
	}
}

// wireConfigRecvText renders a widget handle for the finding message.
func wireConfigRecvText(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.Ident:
		return t.Name
	case *ast.SelectorExpr:
		return wireConfigRecvText(t.X) + "." + t.Sel.Name
	default:
		return "widget"
	}
}
