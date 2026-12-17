package conformance

import (
	"bytes"
	"fmt"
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

// handComposeCalls are the child-list mutations that belong in the
// designer-owned .glimmer.go Build().
var handComposeCalls = map[string]bool{"AddChild": true, "InsertChild": true, "RemoveChild": true}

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
// above; a marker without a date does not silence the rule. A runtime content
// swap through `SetContent` (`Container.SetContent`, `Card.SetContent` for a
// card body) is the one sanctioned form and is never reported.
//
// A call whose receiver type-checks as something other than a core.Widget
// (a models.Document edit) is not composition and is not reported; a
// receiver whose type cannot be resolved is.
//
// Severity split (the gate is precise where it blocks):
//   - `data` and `conditional` markers are BLOCKING — they name a fix the
//     author has not done (stamp the rows through SetSource with a slice
//     source; declare the structure in Build and toggle with SetVisible).
//   - Unmarked composition is BLOCKING in a file absent from
//     handComposeUnconverted, and in a listed file whose unmarked count rose
//     past its entry: new code composes in a .glimmer.go from the start.
//     Unmarked composition in a listed file at or under its count stays
//     ADVISORY — that file is pre-existing debt being converted.
//   - The remaining `dynamic` markers are counted by
//     conformance/handcompose_backlog.go: a shrink-only file → count map.
//     The count must only fall.
//
// Every consumer file is in scope — cards/ as much as pages/ and widgets/:
// a card is designer-visible UI like any page. Two populations are out of
// scope by path. A *_shot.go file stages bug
// evidence: it builds whichever scene the finding at hand needs, so its tree
// is conditional by construction and there is no static declaration to lift.
// widgets/canvas.go is the designer canvas itself — the legitimate compositor
// the hand-drawing exemption already recognises — whose drag-preview and
// document-mount machinery is dynamic by nature.
func CheckHandCompose(cfg Config) []Finding {
	nonWidget := handComposeNonWidget(collectComposeDirs(cfg))
	return walkFiles(cfg, func(cfg Config, f parsedFile) []Finding {
		if f.Tier != Consumer || cfg.exempt(ruleHandCompose, f.Key) {
			return nil
		}
		if strings.HasSuffix(f.Key, "_shot.go") ||
			strings.HasSuffix(f.Key, "widgets/canvas.go") {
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
			if !ok || !handComposeCalls[sel.Sel.Name] {
				continue
			}
			if len(declared) > 0 && inRanges(call.Pos(), declared) {
				continue
			}
			line := f.line(sel.Sel.Pos())
			if silenced[line] || silenced[line-1] {
				continue
			}
			if nonWidget[f.Abs][line] {
				continue
			}
			if sel.Sel.Name == "AddChild" || sel.Sel.Name == "InsertChild" {
				if fn := enclosingHandComposeFunc(funcs, call); fn != nil && documentDriven(fn, call, f) {
					continue
				}
			}
			unmarked = append(unmarked, Finding{
				File: f.Abs, Line: line, Rule: ruleHandCompose, Severity: Advisory,
				Message: "hand-built composition: ." + sel.Sel.Name + "(…) outside the .glimmer.go is invisible to the designer — declare the child in Build(), or mark a truly dynamic add with // hand-compose: dynamic <reason> YYYY-MM-DD",
			})
		}
		if ceiling, listed := handComposeUnconverted[f.Key]; !listed || len(unmarked) > ceiling {
			why := "a file not in handComposeUnconverted may not compose by hand"
			if listed {
				why = fmt.Sprintf("unmarked composition rose past this file's handComposeUnconverted count (%d -> %d)", ceiling, len(unmarked))
			}
			for i := range unmarked {
				unmarked[i].Severity = Blocking
				unmarked[i].Message = why + " — " + unmarked[i].Message
			}
		}
		return append(out, unmarked...)
	})
}

// collectComposeDirs returns the directories of the Consumer-tier roots'
// .go files that contain one of the three composition-call names — the
// directories whose receiver types the hand-compose narrowing needs
// resolved. The walk mirrors walkFiles' file skips (testdata/, _test.go,
// mutants) plus the path-scope skips CheckHandCompose applies before it
// reads nonWidget — names ending in .glimmer.go, _shot.go, or a
// slash-normalised path ending in widgets/canvas.go. Dropping them is safe
// because nonWidget is consulted only for scanned files: those files never
// contribute a finding, so a directory whose only composition calls sit in
// them needs no type check. Directories outside a Go module are dropped by
// load, so a fixture temp dir neither consumes the resolver's once nor is
// recorded.
func collectComposeDirs(cfg Config) []string {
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
			if strings.HasSuffix(name, ".glimmer.go") || strings.HasSuffix(name, "_shot.go") ||
				strings.HasSuffix(filepath.ToSlash(path), "widgets/canvas.go") {
				return nil
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return nil
			}
			for _, call := range []string{"AddChild", "InsertChild", "RemoveChild"} {
				if !bytes.Contains(src, []byte(call)) {
					continue
				}
				dir := filepath.Dir(path)
				if !seen[dir] {
					seen[dir] = true
					dirs = append(dirs, dir)
				}
				break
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
