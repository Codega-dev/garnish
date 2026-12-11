package conformance

import (
	"go/ast"
	"path"
	"sort"
	"strconv"
	"strings"
)

const ruleDndContract = "dnd-contract"
const ruleDndDeadTarget = "dnd-dead-target"

// dndDropMethods are the five methods a DropTarget declares together. A type
// implementing four of the five compiles and is simply never a target — the
// controller never routes to it — so a half-implemented target reads as "the
// drop does nothing" with no error anywhere.
var dndDropMethods = []string{"AcceptedTypes", "OnDragEnter", "OnDragOver", "OnDragLeave", "OnDrop"}

// dndWidgetScope reports whether a scanned root holds reusable widgets the
// contract guards: every glimmer widget package (Framework tier) and
// garnish's own widgets/ package. App compositions (cards/, pages/) wire
// their own drag plumbing through constructors and callbacks rather than the
// catalog widget contract, so they are out of this rule's writ —
// dnd-dead-target below still watches their MIME flow globally.
func dndWidgetScope(root Root) bool {
	if root.Tier == Framework {
		return true
	}
	return strings.HasSuffix(filepathSlash(root.Dir), "/widgets")
}

func filepathSlash(p string) string { return strings.ReplaceAll(p, "\\", "/") }

// CheckDndContract (blocking) flags a widget that half-implements DnD: a type
// declaring any of AcceptedTypes / OnDragEnter / OnDragOver / OnDragLeave /
// OnDrop must declare all five and carry var _ dnd.DropTarget = (*T)(nil); a
// type declaring StartDrag carries the DragSource proof; OnDragHover carries
// the DragHoverObserver proof.
//
// This is the rule for the bug class behind "a dock tab cannot be dragged
// anywhere": DockGroup implemented DropTarget for DockPanelMime while nothing
// produced that payload — a dead drop target — and the four-of-five case is
// worse, compiling while the controller never routes to it. The proof line is
// the machine-checked half: without it a method rename silently drops the
// type out of the contract and only a human reading the method set notices.
//
// Exemption key: the repo-relative file path (e.g.
// "inputs/foo.go"); an exempted file is skipped wholesale.
func CheckDndContract(cfg Config) []Finding {
	type methodDecl struct {
		file string
		line int
	}
	// key: "<pkg dir>#<TypeName>" — methods can spread across files, so the
	// verdict is per type, not per file.
	methods := map[string]map[string]methodDecl{}
	proofs := map[string]map[string]bool{} // key -> interface name -> proved
	files := map[string]bool{}             // keys seen, for exemption filtering

	walkFiles(cfg, func(cfg Config, f parsedFile) []Finding {
		if !dndWidgetScope(rootForFile(cfg, f.Abs)) {
			return nil
		}
		if cfg.exempt(ruleDndContract, f.Key) {
			return nil
		}
		ast.Inspect(f.AST, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncDecl:
				if n.Recv == nil || len(n.Recv.List) != 1 {
					return true
				}
				star, ok := n.Recv.List[0].Type.(*ast.StarExpr)
				if !ok {
					return true
				}
				recv, ok := star.X.(*ast.Ident)
				if !ok {
					return true
				}
				key := path.Dir(f.Key) + "#" + recv.Name
				files[key] = true
				name := n.Name.Name
				if name == "StartDrag" || name == "OnDragHover" || isDndDropMethod(name) {
					if methods[key] == nil {
						methods[key] = map[string]methodDecl{}
					}
					if _, ok := methods[key][name]; !ok {
						methods[key][name] = methodDecl{file: f.Abs, line: f.line(n.Name.Pos())}
					}
				}
			case *ast.GenDecl:
				// var _ dnd.DropTarget = (*T)(nil) — in a lone var or a var
				// block; the type may also ride on the ValueSpec.Type.
				for _, spec := range n.Specs {
					vs, ok := spec.(*ast.ValueSpec)
					if !ok {
						continue
					}
					iface := dndProofInterface(vs)
					if iface == "" {
						continue
					}
					for _, v := range vs.Values {
						if t := dndProofTarget(v); t != "" {
							key := path.Dir(f.Key) + "#" + t
							files[key] = true
							if proofs[key] == nil {
								proofs[key] = map[string]bool{}
							}
							proofs[key][iface] = true
						}
					}
				}
			}
			return true
		})
		return nil
	})

	var keys []string
	for k := range files {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var out []Finding
	for _, key := range keys {
		decls := methods[key]
		if len(decls) == 0 {
			continue
		}
		typeName := key[len(path.Dir(key))+1:]
		// DropTarget completeness: any of the five implies all five.
		var have []string
		for _, m := range dndDropMethods {
			if _, ok := decls[m]; ok {
				have = append(have, m)
			}
		}
		if len(have) > 0 && len(have) < len(dndDropMethods) {
			var missing []string
			for _, m := range dndDropMethods {
				if _, ok := decls[m]; !ok {
					missing = append(missing, m)
				}
			}
			first := decls[have[0]]
			out = append(out, Finding{
				File: first.file, Line: first.line, Rule: ruleDndContract, Severity: Blocking,
				Message: typeName + " declares " + strings.Join(have, "/") + " but not " + strings.Join(missing, "/") +
					" — a type with four of the five DropTarget methods compiles and is simply never a target. " +
					"Declare all five (see dnd.DropTarget) or none",
			})
		}
		needsTarget := len(have) > 0
		needsSource := false
		if _, ok := decls["StartDrag"]; ok {
			needsSource = true
		}
		needsHover := false
		if _, ok := decls["OnDragHover"]; ok {
			needsHover = true
		}
		check := func(iface string, need bool) {
			if !need || proofs[key][iface] {
				return
			}
			// Anchor on a relevant decl: the interface's own method when
			// the type declares it, else any decl the type has.
			anchor := ""
			lines := 0
			for m, d := range decls {
				_ = m
				anchor, lines = d.file, d.line
				break
			}
			out = append(out, Finding{
				File: anchor, Line: lines, Rule: ruleDndContract, Severity: Blocking,
				Message: typeName + " declares the dnd method set but carries no var _ dnd." + iface + " = (*" + typeName + ")(nil)" +
					" proof — without it a rename silently drops the type out of the contract. Add the compile-time proof",
			})
		}
		check("DropTarget", needsTarget)
		check("DragSource", needsSource)
		check("DragHoverObserver", needsHover)
	}
	return out
}

func isDndDropMethod(name string) bool {
	for _, m := range dndDropMethods {
		if name == m {
			return true
		}
	}
	return false
}

// dndProofInterface returns "DropTarget" / "DragSource" / "DragHoverObserver"
// when vs is a var _ dnd.X declaration, else "".
func dndProofInterface(vs *ast.ValueSpec) string {
	if vs.Type != nil {
		if sel, ok := vs.Type.(*ast.SelectorExpr); ok {
			if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "dnd" {
				switch sel.Sel.Name {
				case "DropTarget", "DragSource", "DragHoverObserver":
					return sel.Sel.Name
				}
			}
		}
	}
	// var _ = dnd.DropTarget((*T)(nil)) or elided-type forms: scan values.
	for _, v := range vs.Values {
		if sel := dndValueInterface(v); sel != "" {
			return sel
		}
	}
	return ""
}

// dndValueInterface finds a dnd.X interface reference inside a proof value
// (covers elided-type var blocks where the interface rides on the value).
func dndValueInterface(e ast.Expr) string {
	var found string
	ast.Inspect(e, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "dnd" {
				switch sel.Sel.Name {
				case "DropTarget", "DragSource", "DragHoverObserver":
					found = sel.Sel.Name
					return false
				}
			}
		}
		return true
	})
	return found
}

// dndProofTarget extracts T from (*T)(nil) proof values.
func dndProofTarget(e ast.Expr) string {
	call, ok := e.(*ast.CallExpr)
	if !ok {
		return ""
	}
	fun := call.Fun
	if par, ok := fun.(*ast.ParenExpr); ok {
		fun = par.X
	}
	star, ok := fun.(*ast.StarExpr)
	if !ok {
		return ""
	}
	id, ok := star.X.(*ast.Ident)
	if !ok {
		return ""
	}
	return id.Name
}

// rootForFile returns the Root whose Dir contains abs, or a zero Root.
func rootForFile(cfg Config, abs string) Root {
	best := Root{}
	for _, r := range cfg.Roots {
		if strings.HasPrefix(filepathSlash(abs), filepathSlash(r.Dir)) {
			if len(r.Dir) > len(best.Dir) {
				best = r
			}
		}
	}
	return best
}

// CheckDndDeadTarget (advisory) flags an accepted MIME no drag source
// produces: every MIME literal returned from an AcceptedTypes body (or
// passed to NewDropTarget) must appear in a Payload{Type: …} literal, a
// NewDraggable call, or share a const with one, somewhere in the scanned
// roots. It flags DockPanelMime today when the dock tab drag is unbuilt —
// a drop target nothing can ever drop onto.
//
// Resolution is const-aware: an accepted identifier (PaletteMime) is alive
// when its name appears in a produced expression or its const value appears
// among produced values (FileDropMime shares the "application/x-…" literal
// with the file explorer's own const); a parameterized family
// (OutcomeMimeBase + OutcomeMime(state)) is alive through its shared stem.
// Dynamic acceptances (return d.mimes) are skipped, not flagged.
//
// Exemption key: the repo-relative file path of the AcceptedTypes body.
func CheckDndDeadTarget(cfg Config) []Finding {
	type accept struct {
		file  string
		line  int
		token string // literal value or identifier (possibly pkg-qualified)
	}
	var accepted []accept
	constVals := map[string]string{} // const name -> string value
	constFiles := map[string]string{}
	producedLits := map[string]bool{}
	producedIdents := map[string]bool{}
	producedStems := map[string]bool{}

	walkFiles(cfg, func(cfg Config, f parsedFile) []Finding {
		if cfg.exempt(ruleDndDeadTarget, f.Key) {
			return nil
		}
		ast.Inspect(f.AST, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.GenDecl:
				for _, spec := range n.Specs {
					vs, ok := spec.(*ast.ValueSpec)
					if !ok {
						continue
					}
					for i, name := range vs.Names {
						if i >= len(vs.Values) {
							continue
						}
						lit, ok := vs.Values[i].(*ast.BasicLit)
						if !ok || lit.Kind.String() != "STRING" {
							continue
						}
						v, err := strconv.Unquote(lit.Value)
						if err != nil {
							continue
						}
						constVals[name.Name] = v
						constFiles[name.Name] = f.Key
						// Package-qualified uses (workflowgraph.OutcomeMimeBase)
						// also resolve through the package name: record under
						// both plain and file-scoped keys at match time.
					}
				}
			case *ast.FuncDecl:
				if n.Name.Name != "AcceptedTypes" || n.Body == nil {
					return true
				}
				ast.Inspect(n.Body, func(m ast.Node) bool {
					switch m := m.(type) {
					case *ast.BasicLit:
						if m.Kind.String() == "STRING" {
							if v, err := strconv.Unquote(m.Value); err == nil && looksLikeMime(v) {
								accepted = append(accepted, accept{file: f.Abs, line: f.line(m.Pos()), token: v})
							}
						}
					case *ast.Ident:
						// Bare MIME const (LiveMime). Unexported names
						// (dropMimes, mimes) are the selector tails of
						// instance-state reads (bg.dropMimes) revisited as
						// bare idents by the walk — dynamic, skipped.
						if looksLikeMimeIdent(m.Name) && ast.IsExported(m.Name) {
							accepted = append(accepted, accept{file: f.Abs, line: f.line(m.Pos()), token: m.Name})
						}
					case *ast.SelectorExpr:
						// Qualified MIME const (workflowgraph.OutcomeMimeBase).
						// An unexported selector (bg.dropMimes, d.mimes) is
						// instance state configured by the host, not a MIME
						// carrier — dynamic, skipped rather than flagged.
						if pkg, ok := m.X.(*ast.Ident); ok && looksLikeMimeIdent(m.Sel.Name) && ast.IsExported(m.Sel.Name) {
							accepted = append(accepted, accept{file: f.Abs, line: f.line(m.Pos()), token: pkg.Name + "." + m.Sel.Name})
						}
					case *ast.CallExpr:
						if looksLikeMimeMaker(m) {
							for _, a := range m.Args {
								if lit, ok := a.(*ast.BasicLit); ok && lit.Kind.String() == "STRING" {
									if v, err := strconv.Unquote(lit.Value); err == nil {
										accepted = append(accepted, accept{file: f.Abs, line: f.line(a.Pos()), token: v})
									}
								}
								if id, ok := a.(*ast.Ident); ok {
									accepted = append(accepted, accept{file: f.Abs, line: f.line(a.Pos()), token: id.Name})
								}
							}
						}
					}
					return true
				})
			case *ast.CompositeLit:
				// Payload{Type: …} — the Type field value is the produced MIME.
				for _, el := range n.Elts {
					kv, ok := el.(*ast.KeyValueExpr)
					if !ok {
						continue
					}
					k, ok := kv.Key.(*ast.Ident)
					if !ok || k.Name != "Type" {
						continue
					}
					collectProducedExpr(kv.Value, producedLits, producedIdents, producedStems)
				}
			case *ast.CallExpr:
				if looksLikeMimeMaker(n) {
					for _, a := range n.Args {
						collectProducedExpr(a, producedLits, producedIdents, producedStems)
					}
				}
			}
			return true
		})
		return nil
	})

	// Fold const values into the produced sets: a const the two sides share
	// proves the flow even when the names differ (FileDropMime vs the file
	// explorer's own const, same literal).
	for _, v := range constVals {
		if looksLikeMime(v) {
			producedLits[v] = true
		}
	}

	var out []Finding
	seen := map[string]bool{}
	longestByPos := map[string]string{}
	for _, a := range accepted {
		// The walk visits a selector's Sel as a bare Ident too, recording
		// both "pkg.Name" and "Name" at the same line — keep the qualified
		// (longest) token per line.
		posKey := a.file + ":" + strconv.Itoa(a.line)
		if prev, ok := longestByPos[posKey]; ok && len(prev) >= len(a.token) {
			continue
		}
		longestByPos[posKey] = a.token
		if dndMimeAlive(a.token, constVals, producedLits, producedIdents, producedStems) {
			continue
		}
		if seen[posKey] {
			continue
		}
		seen[posKey] = true
		out = append(out, Finding{
			File: a.file, Line: a.line, Rule: ruleDndDeadTarget, Severity: Advisory,
			Message: "accepted drag MIME " + strconv.Quote(a.token) + " is never produced by any Payload{Type: …}, NewDraggable or shared const in the scanned roots" +
				" — a drop target nothing can drop onto. Implement the missing drag source or remove the type",
		})
	}
	return out
}

// collectProducedExpr records every literal, identifier and stem in a
// produced-MIME expression: string literals, bare and package-qualified
// identifiers, and call names (OutcomeMime(state) proves the OutcomeMime*
// family alive).
func collectProducedExpr(e ast.Expr, lits, idents, stems map[string]bool) {
	ast.Inspect(e, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.BasicLit:
			if n.Kind.String() == "STRING" {
				if v, err := strconv.Unquote(n.Value); err == nil {
					lits[v] = true
				}
			}
		case *ast.Ident:
			idents[n.Name] = true
			stems[dndMimeStem(n.Name)] = true
		case *ast.SelectorExpr:
			if pkg, ok := n.X.(*ast.Ident); ok {
				idents[pkg.Name+"."+n.Sel.Name] = true
				idents[n.Sel.Name] = true
				stems[dndMimeStem(n.Sel.Name)] = true
			}
		case *ast.CallExpr:
			// Recurse into args via the general walk (Inspect continues),
			// but record the callee name as a family stem.
			switch fun := n.Fun.(type) {
			case *ast.Ident:
				stems[dndMimeStem(fun.Name)] = true
			case *ast.SelectorExpr:
				stems[dndMimeStem(fun.Sel.Name)] = true
			}
		}
		return true
	})
}

// dndMimeAlive reports whether an accepted token has a producer.
func dndMimeAlive(token string, constVals map[string]string, lits, idents, stems map[string]bool) bool {
	// Literal acceptance: alive when the literal is produced (or is a
	// const value somewhere — folded into lits by the caller).
	if !isIdentToken(token) {
		return lits[token]
	}
	// Identifier acceptance: alive when the name (or its package-qualified
	// tail) appears in a produced expression…
	short := token
	if i := strings.LastIndex(token, "."); i >= 0 {
		short = token[i+1:]
	}
	if idents[token] || idents[short] {
		return true
	}
	// …when its const value is a produced literal…
	if v, ok := constVals[short]; ok && lits[v] {
		return true
	}
	// …or when its family stem is produced (OutcomeMimeBase vs
	// OutcomeMime(state)).
	if stems[dndMimeStem(short)] {
		return true
	}
	return false
}

// isIdentToken reports whether token is an identifier rather than a MIME
// literal value.
func isIdentToken(token string) bool {
	return !strings.Contains(token, "/")
}

// looksLikeMime reports whether a string literal reads as a drag MIME.
func looksLikeMime(v string) bool {
	return strings.Contains(v, "/") || strings.HasPrefix(v, "application/x-")
}

// looksLikeMimeIdent reports whether an identifier in an AcceptedTypes body
// reads as a MIME carrier (a MIME const or a MIME-ish name), filtering out
// builtins and the slice machinery.
func looksLikeMimeIdent(name string) bool {
	if name == "string" || name == "nil" || name == "true" || name == "false" {
		return false
	}
	l := strings.ToLower(name)
	return strings.Contains(l, "mime") || strings.Contains(l, "mimetype") || strings.Contains(l, "payloadtype")
}

// looksLikeMimeMaker reports whether a call constructs a drop target or a
// draggable for a MIME (NewDropTarget / NewDraggable family).
func looksLikeMimeMaker(call *ast.CallExpr) bool {
	var name string
	switch fun := call.Fun.(type) {
	case *ast.Ident:
		name = fun.Name
	case *ast.SelectorExpr:
		name = fun.Sel.Name
	}
	return name == "NewDropTarget" || name == "NewDraggable"
}

// dndMimeStem normalizes a MIME carrier name to its family stem so a base
// const and its parameterized constructor compare equal: OutcomeMimeBase →
// Outcome, DockPanelMime → DockPanel. Suffixes strip repeatedly (Base then
// Mime) so multi-suffix names collapse to the same stem as the constructor.
func dndMimeStem(name string) string {
	for {
		stripped := name
		for _, suf := range []string{"Base", "Mime", "MIME", "Type", "Mimetype"} {
			if strings.HasSuffix(name, suf) && len(name) > len(suf) {
				stripped = name[:len(name)-len(suf)]
				break
			}
		}
		if stripped == name {
			break
		}
		name = stripped
	}
	return strings.ToLower(name)
}
