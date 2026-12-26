package conformance

import (
	"bytes"
	"go/ast"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const ruleHandCompose = "hand-compose"

// handComposeMarkerDate matches the YYYY-MM-DD a marker must carry.
var handComposeMarkerDate = regexp.MustCompile(`\d{4}-\d{2}-\d{2}`)

// handComposeMarkerKind matches the marker grammar:
// `// hand-compose: dynamic|data|conditional <reason> YYYY-MM-DD`.
// Only dynamic silences the rule: data and conditional markers name a
// fix (stamp the rows through SetSource; declare the structure in
// Build), not an exemption, so they are rejected as blocking findings.
var handComposeMarkerKind = regexp.MustCompile(`hand-compose:\s*(dynamic|data|conditional)\b`)

// handComposeExemptFiles are the whole-file exemptions kept for hand-compose:
// each file's purpose is to build widgets from data at run time, so a
// per-line backlog count would be meaningless there. Every other previously
// path-excluded file (the *_shot.go scenes) is scanned and counted in
// handComposeFindingsBacklog like any other file.
var handComposeExemptFiles = map[string]string{
	"widgets/canvas.go": "the designer canvas itself — the legitimate compositor the hand-drawing exemption already recognises; its drag-preview and document-mount machinery builds widgets from the edited document's data at run time, not from static structure",
}

// handComposeCallSet returns the child-attaching method set for cfg,
// deriving it from the glimmer source root when DefaultConfig or a test
// helper did not already supply it.
func handComposeCallSet(cfg Config) map[string]bool {
	if cfg.CompositionCalls != nil {
		return cfg.CompositionCalls
	}
	for _, root := range cfg.Roots {
		if root.Tier == Framework && root.RepoRoot != "" {
			return handComposeCallsFromSource(root.RepoRoot)
		}
	}
	// No glimmer source to derive from (a hand-built Config with no Framework
	// root and no CompositionCalls): fall back to the three original names plus the
	// parameterless mutations, so the rule never goes silent.
	fallback := map[string]bool{"AddChild": true, "InsertChild": true, "RemoveChild": true}
	for name := range handComposeNoParamCalls {
		fallback[name] = true
	}
	return fallback
}

// handComposeExempt reports whether key is one of the whole-file exemptions.
func handComposeExempt(key string) bool {
	if _, ok := handComposeExemptFiles[key]; ok {
		return true
	}
	for k := range handComposeExemptFiles {
		if strings.HasSuffix(key, "/"+k) {
			return true
		}
	}
	return false
}

// glimmerDeclaredRanges returns the [Pos, End) ranges of the methods a
// .glimmer.go may compose in: Build (the declared tree) and the generated
// bindData. Both must have a receiver; a package-level Build is a helper.
func glimmerDeclaredRanges(file *ast.File) [][2]token.Pos {
	var out [][2]token.Pos
	for _, d := range file.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Recv == nil || fd.Body == nil {
			continue
		}
		if fd.Name.Name == "Build" || fd.Name.Name == "bindData" {
			out = append(out, [2]token.Pos{fd.Pos(), fd.End()})
		}
	}
	return out
}

// inRanges reports whether p lies inside one of ranges.
func inRanges(p token.Pos, ranges [][2]token.Pos) bool {
	for _, r := range ranges {
		if p >= r[0] && p < r[1] {
			return true
		}
	}
	return false
}

// inDeclared is an alias used by CheckGoBuiltCells.
func inDeclared(p token.Pos, ranges [][2]token.Pos) bool {
	return inRanges(p, ranges)
}

// CheckHandCompose flags child-list mutations written by hand in a consumer
// file outside the designer-owned .glimmer.go. Inside a .glimmer.go only
// Build() and the generated bindData may compose; a helper there is as
// invisible to the designer as one in a plain file. A parent.AddChild(...) the
// designer cannot see is a connection the canvas cannot show, edit, or even
// know exists — the page renders, the designer lies. The fix is a declaration:
// move the child into Build() in the .glimmer.go. A genuinely dynamic add
// (late-arriving panels, programmatic mounts) carries
// `// hand-compose: dynamic <reason> YYYY-MM-DD` on its own line or the line
// above; a marker without a date does not silence the rule.
//
// The method set is glimmer's child-attaching API derived from its source:
// every exported method taking core.Widget or a slice of one that mounts,
// replaces or removes a child (AddChild, InsertChild, RemoveChild,
// SetChildren, ClearChildren, DetachChild, DetachChildren, SetContent,
// SetTrailing, AddTab, AddPage, AddAction, Add/AddAt, ...), minus the short
// explicit non-composition list in handcompose_methods.go. SetSource is the
// sanctioned data-row seam and is not composition.
//
// A call whose receiver type-checks as something other than a core.Widget
// (a models.Document edit) is not composition and is not reported; a
// receiver whose type cannot be resolved is. A call whose receiver is rooted
// at a standard-library package (time.Now().Add) is not composition either,
// and that holds even when receiver types cannot be resolved.
//
// Severity: an unmarked composition site in a file with no findings-backlog
// entry, or beyond its entry, is BLOCKING; a listed file's findings within
// its exact entry stay Advisory until the entry is burnt down. The findings
// backlog (handComposeFindingsBacklog) records the sites surfaced when the
// method set widened from three names to glimmer's whole attaching API, and
// fails on an unlisted finding or a stale/too-high entry.
//   - `data` and `conditional` markers are BLOCKING — they name a fix the
//     author has not done (stamp the rows through SetSource with a slice
//     source; declare the structure in Build and toggle with SetVisible).
//   - The dated `dynamic` markers are the exemption: they are counted
//     by conformance/handcompose_backlog.go, a shrink-only file → count
//     map. The count may only fall.
//
// Every consumer file is in scope — cards/ as much as pages/ and widgets/.
// The *_shot.go scene files are counted in the samples backlog too. Only
// widgets/canvas.go stays whole-file exempt (see handComposeExemptFiles):
// it builds the edited document's widgets from runtime data.
func CheckHandCompose(cfg Config) []Finding {
	calls := handComposeCallSet(cfg)
	nonWidget := handComposeNonWidget(collectComposeDirs(cfg), calls)
	return walkFiles(cfg, func(cfg Config, f parsedFile) []Finding {
		if f.Tier != Consumer || cfg.exempt(ruleHandCompose, f.Key) {
			return nil
		}
		if handComposeExempt(f.Key) {
			return nil
		}
		var declared [][2]token.Pos
		if strings.HasSuffix(f.Key, ".glimmer.go") {
			declared = glimmerDeclaredRanges(f.AST)
		}
		silenced := map[int]bool{}
		var out []Finding
		for _, group := range f.AST.Comments {
			for _, c := range group.List {
				kind := handComposeMarkerKind.FindStringSubmatch(c.Text)
				if kind == nil || !handComposeMarkerDate.MatchString(c.Text) {
					continue
				}
				line := f.line(c.Slash)
				// Every grammar marker claims its composition line, so a
				// data/conditional site reports exactly once (as blocking
				// on the marker) instead of twice.
				silenced[line] = true
				if kind[1] == "dynamic" {
					continue
				}
				// A data or conditional marker names a fix, not an
				// exemption — reject it as blocking, wherever it sits.
				fix := "stamp the rows through SetSource with a slice source"
				if kind[1] == "conditional" {
					fix = "declare the structure in Build() and toggle it with SetVisible"
				}
				out = append(out, Finding{
					File: f.Abs, Line: line, Rule: ruleHandCompose, Severity: Blocking,
					Message: "hand-compose: " + kind[1] + " names a fix, not an exemption — " + fix +
						", then drop the marker (only // hand-compose: dynamic <reason> YYYY-MM-DD silences this rule)",
				})
			}
		}
		var unmarked []Finding
		funcs := collectHandComposeFuncs(f.AST)
		var allCalls []*ast.CallExpr
		ast.Inspect(f.AST, func(n ast.Node) bool {
			if c, ok := n.(*ast.CallExpr); ok {
				allCalls = append(allCalls, c)
			}
			return true
		})
		for _, call := range allCalls {
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || !calls[sel.Sel.Name] {
				continue
			}
			if len(declared) > 0 && inRanges(call.Pos(), declared) {
				continue
			}
			line := f.line(sel.Sel.Pos())
			if silenced[line] || silenced[line-1] {
				continue
			}
			if nonWidget[normalizeComposePath(f.Abs)][line] {
				continue
			}
			if stdlibRootedReceiver(sel.X, f.AST.Imports) {
				continue
			}
			if sel.Sel.Name == "AddChild" || sel.Sel.Name == "InsertChild" {
				if fn := enclosingHandComposeFunc(funcs, call); fn != nil && documentDriven(fn, call, f) {
					continue
				}
			}
			unmarked = append(unmarked, Finding{
				File: f.Abs, Line: line, Rule: ruleHandCompose, Severity: Blocking,
				Message: "hand-built composition: ." + sel.Sel.Name + "(…) outside the .glimmer.go is invisible to the designer — declare the child in Build(), or mark a truly dynamic add with // hand-compose: dynamic <reason> YYYY-MM-DD",
			})
		}
		if len(unmarked) > 0 {
			allowance, listed := handComposeFindingsBacklog[f.Key]
			if !listed {
				allowance = 0
			}
			for i := range unmarked {
				if i < allowance {
					unmarked[i].Severity = Advisory
					continue
				}
				unmarked[i].Severity = Blocking
				if listed {
					unmarked[i].Message = handComposeFindingsBacklogPrefix + unmarked[i].Message
				}
			}
		}
		return append(out, unmarked...)
	})
}

// receiverRootIdent returns the root *ast.Ident of expr, stepping through
// CallExpr.Fun, SelectorExpr.X, ParenExpr.X, IndexExpr.X and
// IndexListExpr.X. Any other node means no root identifier.
func receiverRootIdent(expr ast.Expr) *ast.Ident {
	for {
		switch e := expr.(type) {
		case *ast.Ident:
			return e
		case *ast.CallExpr:
			expr = e.Fun
		case *ast.SelectorExpr:
			expr = e.X
		case *ast.ParenExpr:
			expr = e.X
		case *ast.IndexExpr:
			expr = e.X
		case *ast.IndexListExpr:
			expr = e.X
		default:
			return nil
		}
	}
}

// stdlibImportLocalNames returns the set of local names bound by
// standard-library imports in imports. The local name is the explicit import
// name if there is one, otherwise the last element of the import path.
// Blank and dot imports bind no name and are skipped. An import is
// standard library when the first element of its path (the part before the
// first "/") contains no ".".
func stdlibImportLocalNames(imports []*ast.ImportSpec) map[string]bool {
	names := map[string]bool{}
	for _, imp := range imports {
		path := strings.Trim(imp.Path.Value, `"`)
		if first, _, _ := strings.Cut(path, "/"); strings.Contains(first, ".") {
			continue
		}
		if imp.Name != nil {
			if imp.Name.Name == "_" || imp.Name.Name == "." {
				continue
			}
			names[imp.Name.Name] = true
			continue
		}
		names[path[strings.LastIndex(path, "/")+1:]] = true
	}
	return names
}

// stdlibRootedReceiver reports whether the root identifier of expr names a
// standard-library package imported by the file. Such a call (time.Now().Add)
// is not composition, and the check is syntactic, so it holds even when
// receiver types cannot be resolved.
func stdlibRootedReceiver(expr ast.Expr, imports []*ast.ImportSpec) bool {
	root := receiverRootIdent(expr)
	if root == nil {
		return false
	}
	return stdlibImportLocalNames(imports)[root.Name]
}

// collectComposeDirs returns the directories of the Consumer-tier roots'
// .go files that contain one of the derived composition-call names — the
// directories whose method selections the hand-compose narrowing needs
// resolved. The walk mirrors walkFiles' file skips (testdata/, _test.go,
// mutants) plus the skips CheckHandCompose applies before it reads
// nonWidget: names ending in .glimmer.go and a slash-normalised path ending
// in widgets/canvas.go. Dropping them is safe because nonWidget is consulted
// only for scanned files: those files never contribute a finding, so a
// directory whose only composition calls sit in them needs no type check.
// Directories outside a Go module are dropped by load, so a fixture temp dir
// neither consumes the resolver's once nor is recorded.
func collectComposeDirs(cfg Config) []string {
	calls := handComposeCallSet(cfg)
	names := make([]string, 0, len(calls))
	for name := range calls {
		names = append(names, name)
	}
	var dirs []string
	seen := map[string]bool{}
	for _, root := range cfg.Roots {
		if root.Tier != Consumer {
			continue
		}
		_ = filepath.WalkDir(root.Dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if d.Name() == "testdata" {
					return filepath.SkipDir
				}
				return nil
			}
			name := d.Name()
			if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") || isMutantFile(name) {
				return nil
			}
			if strings.HasSuffix(name, ".glimmer.go") || strings.HasSuffix(filepath.ToSlash(path), "widgets/canvas.go") {
				return nil
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return nil
			}
			hit := false
			for _, call := range names {
				if bytes.Contains(src, []byte("."+call+"(")) {
					hit = true
					break
				}
			}
			if !hit {
				return nil
			}
			dir := filepath.Dir(path)
			if !seen[dir] {
				seen[dir] = true
				dirs = append(dirs, dir)
			}
			return nil
		})
	}
	return dirs
}

// collectHandComposeFuncs returns every FuncDecl/FuncLit in f.
func collectHandComposeFuncs(root ast.Node) []ast.Node {
	var out []ast.Node
	ast.Inspect(root, func(n ast.Node) bool {
		switch n.(type) {
		case *ast.FuncDecl, *ast.FuncLit:
			out = append(out, n)
		}
		return true
	})
	return out
}

// enclosingHandComposeFunc returns the innermost function containing call.
func enclosingHandComposeFunc(funcs []ast.Node, call *ast.CallExpr) ast.Node {
	var best ast.Node
	bestSpan := -1
	for _, fn := range funcs {
		if fn.Pos() <= call.Pos() && call.End() <= fn.End() {
			span := int(fn.End() - fn.Pos())
			if best == nil || span < bestSpan {
				best = fn
				bestSpan = span
			}
		}
	}
	return best
}

// isNodeParamType reports whether t is *<alias>.NodeJSON.
func isNodeParamType(t ast.Expr, alias string) bool {
	star, ok := t.(*ast.StarExpr)
	if !ok {
		return false
	}
	sel, ok := star.X.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok || id.Name != alias {
		return false
	}
	return sel.Sel.Name == "NodeJSON"
}

// exprNodeRooted reports whether expr is a node-rooted expression.
func exprNodeRooted(expr ast.Expr, nodeParams map[string]bool, nodeRootedVars map[string]bool) bool {
	switch e := expr.(type) {
	case *ast.Ident:
		return nodeParams[e.Name] || nodeRootedVars[e.Name]
	case *ast.UnaryExpr:
		if e.Op != token.AND {
			return false
		}
		idx, ok := e.X.(*ast.IndexExpr)
		if !ok {
			return false
		}
		sel, ok := idx.X.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Children" {
			return false
		}
		return exprNodeRooted(sel.X, nodeParams, nodeRootedVars)
	case *ast.ParenExpr:
		return exprNodeRooted(e.X, nodeParams, nodeRootedVars)
	}
	return false
}

// documentDriven reports whether an AddChild/InsertChild call is driven by a
// document node received from outside.
func documentDriven(fn ast.Node, call *ast.CallExpr, f parsedFile) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	if sel.Sel.Name != "AddChild" && sel.Sel.Name != "InsertChild" {
		return false
	}
	modelsLocal, ok := importsPkg(f, "example.com/garnish/app/models")
	if !ok {
		return false
	}

	var params *ast.FieldList
	var body *ast.BlockStmt
	switch v := fn.(type) {
	case *ast.FuncDecl:
		if v.Type != nil {
			params = v.Type.Params
		}
		body = v.Body
	case *ast.FuncLit:
		if v.Type != nil {
			params = v.Type.Params
		}
		body = v.Body
	default:
		return false
	}
	if body == nil {
		return false
	}

	nodeParams := map[string]bool{}
	if params != nil {
		for _, field := range params.List {
			if isNodeParamType(field.Type, modelsLocal) {
				for _, name := range field.Names {
					nodeParams[name.Name] = true
				}
			}
		}
	}
	if len(nodeParams) == 0 {
		return false
	}

	assignCount := map[string]int{}
	assignRHS := map[string]ast.Expr{}
	type rangeInfo struct {
		vars []string
		base ast.Expr
	}
	var rangeInfos []rangeInfo

	type assignRec struct {
		names []string
		rhs   []ast.Expr
		pos   token.Pos
	}
	var assignRecs []assignRec

	collect := func(lhs []ast.Expr, rhs []ast.Expr, pos token.Pos) {
		if len(lhs) != len(rhs) {
			return
		}
		names := make([]string, len(lhs))
		for i := range lhs {
			id, ok := lhs[i].(*ast.Ident)
			if !ok || id.Name == "_" {
				names[i] = ""
				continue
			}
			names[i] = id.Name
			assignCount[id.Name]++
			if assignCount[id.Name] == 1 {
				assignRHS[id.Name] = rhs[i]
			}
		}
		assignRecs = append(assignRecs, assignRec{names: names, rhs: rhs, pos: pos})
	}

	ast.Inspect(body, func(n ast.Node) bool {
		switch v := n.(type) {
		case *ast.AssignStmt:
			collect(v.Lhs, v.Rhs, v.Pos())
		case *ast.DeclStmt:
			if gd, ok := v.Decl.(*ast.GenDecl); ok && gd.Tok == token.VAR {
				for _, spec := range gd.Specs {
					vs, ok := spec.(*ast.ValueSpec)
					if !ok {
						continue
					}
					lhs := make([]ast.Expr, len(vs.Names))
					for i, nm := range vs.Names {
						lhs[i] = nm
					}
					rhs := vs.Values
					if len(rhs) > 0 && len(rhs) != len(lhs) {
						padded := make([]ast.Expr, len(lhs))
						for i := range lhs {
							if i < len(rhs) {
								padded[i] = rhs[i]
							} else {
								padded[i] = rhs[len(rhs)-1]
							}
						}
						rhs = padded
					}
					if len(rhs) == len(lhs) {
						collect(lhs, rhs, vs.Pos())
					}
				}
			}
		case *ast.RangeStmt:
			sel, ok := v.X.(*ast.SelectorExpr)
			if ok && sel.Sel.Name == "Children" {
				vars := []string{}
				if v.Key != nil {
					if id, ok := v.Key.(*ast.Ident); ok && id.Name != "_" {
						vars = append(vars, id.Name)
					}
				}
				if v.Value != nil {
					if id, ok := v.Value.(*ast.Ident); ok && id.Name != "_" {
						vars = append(vars, id.Name)
					}
				}
				rangeInfos = append(rangeInfos, rangeInfo{vars: vars, base: sel.X})
			}
		}
		return true
	})

	nodeRootedVars := map[string]bool{}
	changed := true
	for changed {
		changed = false
		for name, rhs := range assignRHS {
			if assignCount[name] != 1 {
				continue
			}
			if nodeRootedVars[name] {
				continue
			}
			if exprNodeRooted(rhs, nodeParams, nodeRootedVars) {
				nodeRootedVars[name] = true
				changed = true
			}
		}
		for _, ri := range rangeInfos {
			if !exprNodeRooted(ri.base, nodeParams, nodeRootedVars) {
				continue
			}
			for _, v := range ri.vars {
				if !nodeRootedVars[v] {
					nodeRootedVars[v] = true
					changed = true
				}
			}
		}
	}

	if len(call.Args) == 0 {
		return false
	}
	childArg := call.Args[0]
	if c, ok := childArg.(*ast.CallExpr); ok {
		for _, arg := range c.Args {
			if exprNodeRooted(arg, nodeParams, nodeRootedVars) {
				return true
			}
		}
		return false
	}
	if id, ok := childArg.(*ast.Ident); ok {
		// Find the nearest assignment defining this ident before the call.
		var chosen *assignRec
		for i := range assignRecs {
			r := &assignRecs[i]
			has := false
			for _, n := range r.names {
				if n == id.Name {
					has = true
					break
				}
			}
			if !has || r.pos > call.Pos() {
				continue
			}
			if chosen == nil || r.pos > chosen.pos {
				chosen = r
			}
		}
		if chosen == nil {
			return false
		}
		for i, n := range chosen.names {
			if n != id.Name {
				continue
			}
			rhs := chosen.rhs[i]
			callExpr, ok := rhs.(*ast.CallExpr)
			if !ok {
				return false
			}
			for _, arg := range callExpr.Args {
				if exprNodeRooted(arg, nodeParams, nodeRootedVars) {
					return true
				}
			}
			return false
		}
		return false
	}
	return false
}
