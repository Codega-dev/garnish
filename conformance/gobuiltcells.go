package conformance

import (
	"go/ast"
	"go/token"
	"path/filepath"
	"strings"
	"unicode"
)

const ruleGoBuiltCells = "go-built-cells"

// goBuiltCellsWidgetPkgs are the glimmer widget packages whose New*
// constructors the rule reads on the right-hand side of a field assignment.
// Resolved to the file's local import names with importsPkg, so an aliased
// import still matches and a same-named local package never does.
var goBuiltCellsWidgetPkgs = []string{
	"inputs", "menus", "dialogs", "datetime", "charts",
	"editors", "files", "graphs", "uml", "dock",
}

// CheckGoBuiltCells flags widgets built in Go behind a data binding — a row's
// Cells, or a widget-valued field of a designer widget — in a consumer file
// outside the designer-owned .glimmer.go. None of it is visible to the
// designer: the page renders, the canvas lies. The fix is a declaration:
// declare the cell as a column CellTemplate (a catalog widget bound to row
// fields) or a stamped container template; a truly custom cell carries
// `// conformance:ignore go-built-cells <reason>` on its own line or the line
// above.
//
// Tracked reference screens under cards/refscreens/ are scanned like any other
// Consumer code.
//
// Six shapes are flagged, all in a non-shot, non-test Consumer file
// whose directory holds at least one .glimmer.go: inside a .glimmer.go only
// Build() and the generated bindData are exempt, since a helper there is as
// invisible to the designer as one in a plain file:
//
//   - a keyed element `Cells: <expr>` in any composite literal, where <expr>
//     is not the identifier nil;
//   - an assignment `<x>.Cells = <expr>` where <expr> is not nil (an
//     `append(...)` right-hand side counts — it still lands in Cells);
//   - an assignment `<x>.<Field> = <pkg>.New<Name>(...)` where <pkg> is the
//     file's local name for a glimmer widget package and <Field> is any
//     exported field (the StartAdornment shape);
//   - an assignment `<x>.CellFor = <expr>` or `<x>.CellFromType = <expr>`
//     where <expr> is not nil: a cell-builder callback handed to a Tree
//     in Go, building every cell behind a binding;
//   - a call `<x>.SetCellFor(<arg>)` where <arg> is not nil: the same
//     callback through the Tree's setter.
//
// Constructor calls alone are deliberately not the signal: hundreds of
// New* calls sit in directories holding a .glimmer.go, almost all inside
// functions the page genuinely needs. The signal is where the widget lands.
//
// Severity: the three Cells shapes are always BLOCKING. A cell-builder
// finding within its file's goBuiltCellHookBacklog entry is Advisory;
// one in a file with no entry, or past its entry, is BLOCKING with a
// prefix saying the backlog may not grow. The backlog records only the
// pre-existing hook sites; new code declares its cells up front.
func CheckGoBuiltCells(cfg Config) []Finding {
	return walkFiles(cfg, func(cfg Config, f parsedFile) []Finding {
		if f.Tier != Consumer || cfg.exempt(ruleGoBuiltCells, f.Key) {
			return nil
		}
		if strings.HasSuffix(f.Key, "_shot.go") ||
			strings.HasSuffix(f.Key, "_test.go") {
			return nil
		}
		var declared [][2]token.Pos
		if strings.HasSuffix(f.Key, ".glimmer.go") {
			declared = glimmerDeclaredRanges(f.AST)
		}
		if !dirHoldsGlimmerFile(f.Abs) {
			return nil
		}
		locals := map[string]bool{}
		for _, pkg := range goBuiltCellsWidgetPkgs {
			if local, ok := importsPkg(f, "github.com/ricochet2200/glimmer/"+pkg); ok {
				locals[local] = true
			}
		}
		inDeclared := func(p token.Pos) bool { return inRanges(p, declared) }
		var flagged []Finding
		var hooks []Finding
		addHook := func(line int, msg string) {
			if ignoredOnLine(f, line, ruleGoBuiltCells) {
				return
			}
			hooks = append(hooks, Finding{
				File: f.Abs, Line: line, Rule: ruleGoBuiltCells, Severity: Blocking,
				Message: msg,
			})
		}
		ast.Inspect(f.AST, func(n ast.Node) bool {
			if n != nil && inDeclared(n.Pos()) {
				return false
			}
			switch node := n.(type) {
			case *ast.CallExpr:
				sel, ok := node.Fun.(*ast.SelectorExpr)
				if !ok || sel.Sel.Name != "SetCellFor" || len(node.Args) == 0 || isNilIdent(node.Args[0]) {
					return true
				}
				addHook(f.line(sel.Sel.Pos()), goBuiltCellsHookMessage)
			case *ast.CompositeLit:
				for _, el := range node.Elts {
					kv, ok := el.(*ast.KeyValueExpr)
					if !ok {
						continue
					}
					key, ok := kv.Key.(*ast.Ident)
					if !ok || key.Name != "Cells" {
						continue
					}
					if isNilIdent(kv.Value) {
						continue
					}
					line := f.line(kv.Key.Pos())
					if ignoredOnLine(f, line, ruleGoBuiltCells) {
						continue
					}
					flagged = append(flagged, Finding{
						File: f.Abs, Line: line, Rule: ruleGoBuiltCells, Severity: Blocking,
						Message: goBuiltCellsMessage,
					})
				}
			case *ast.AssignStmt:
				if node.Tok != token.ASSIGN {
					return true
				}
				for i, lhs := range node.Lhs {
					sel, ok := lhs.(*ast.SelectorExpr)
					if !ok {
						continue
					}
					rhs := assignRHS(node, i)
					if rhs == nil || isNilIdent(rhs) {
						continue
					}
					line := f.line(sel.Sel.Pos())
					switch {
					case sel.Sel.Name == "CellFor" || sel.Sel.Name == "CellFromType":
						addHook(line, goBuiltCellsHookMessage)
					case sel.Sel.Name == "Cells":
						if ignoredOnLine(f, line, ruleGoBuiltCells) {
							continue
						}
						flagged = append(flagged, Finding{
							File: f.Abs, Line: line, Rule: ruleGoBuiltCells, Severity: Blocking,
							Message: goBuiltCellsMessage,
						})
					case isExportedField(sel.Sel.Name) && isWidgetConstructor(rhs, locals):
						if ignoredOnLine(f, line, ruleGoBuiltCells) {
							continue
						}
						flagged = append(flagged, Finding{
							File: f.Abs, Line: line, Rule: ruleGoBuiltCells, Severity: Blocking,
							Message: goBuiltCellsMessage,
						})
					}
				}
			}
			return true
		})
		allowance, listed := goBuiltCellHookBacklog[f.Key]
		if !listed {
			allowance = 0
		}
		for i := range hooks {
			if i < allowance {
				hooks[i].Severity = Advisory
				continue
			}
			hooks[i].Severity = Blocking
			if listed {
				hooks[i].Message = goBuiltCellHookBacklogPrefix + hooks[i].Message
			}
		}
		return append(flagged, hooks...)
	})
}

// goBuiltCellHookBacklogPrefix stamps the escalation: a cell-builder
// finding in a file with a backlog entry, past that entry, is blocking.
const goBuiltCellHookBacklogPrefix = "above the go-built-cells hook backlog (the backlog may not grow; declare the column's cell as a CellTemplate in the glimmer file) - "

// goBuiltCellsMessage is the fix text every go-built-cells finding carries.
// It points at CellTemplate (the declarative cell mechanism) and names the
// ignore-directive escape hatch for a truly custom cell.
const goBuiltCellsMessage = "widgets built in Go behind a binding are invisible to the designer: declare the cell as a column CellTemplate (a catalog widget bound to row fields) or a stamped container template; mark a truly custom cell with `// conformance:ignore go-built-cells <reason>`"

// goBuiltCellsHookMessage is the fix text for the cell-builder shapes: a
// callback handed to a Tree in Go builds every cell behind a binding, so the
// fix is to declare the column's cell as a CellTemplate in the glimmer file.
const goBuiltCellsHookMessage = "a cell-builder callback handed to a Tree in Go builds every cell behind a binding and is invisible to the designer: declare the column's cell as a CellTemplate in the glimmer file; mark a truly custom cell with `// conformance:ignore go-built-cells <reason>`"

// dirHoldsGlimmerFile reports whether dir (the file's own directory) holds at
// least one designer-owned .glimmer.go: only then is the plain .go file a
// companion the scope reads. Directories with no .glimmer.go stage
// programmatic UI by design and stay out of scope.
func dirHoldsGlimmerFile(abs string) bool {
	matches, err := filepath.Glob(filepath.Join(filepath.Dir(abs), "*.glimmer.go"))
	return err == nil && len(matches) > 0
}

// isNilIdent reports whether e is the identifier nil: the one Cells value
// that builds nothing and is never flagged.
func isNilIdent(e ast.Expr) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == "nil"
}

// assignRHS returns the right-hand side that feeds Lhs[i]: the i-th element
// when the sides line up, otherwise the single shared right-hand side (as in
// `a, b.Cells = f()`).
func assignRHS(node *ast.AssignStmt, i int) ast.Expr {
	if len(node.Rhs) == len(node.Lhs) {
		return node.Rhs[i]
	}
	if len(node.Rhs) == 1 {
		return node.Rhs[0]
	}
	return nil
}

// isExportedField reports whether name is an exported Go field: the
// widget-valued fields of designer widgets (StartAdornment, …) the rule
// reads. Unexported receivers keep their own state and are never flagged.
func isExportedField(name string) bool {
	if name == "" {
		return false
	}
	return unicode.IsUpper(rune(name[0]))
}

// isWidgetConstructor reports whether e is a `<pkg>.New<Name>(...)` call
// where <pkg> is one of the file's local names for a glimmer widget package
// and <Name> starts with an upper-case letter: a catalog widget constructor,
// not a same-named helper from another package.
func isWidgetConstructor(e ast.Expr, locals map[string]bool) bool {
	call, ok := e.(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok || !locals[id.Name] {
		return false
	}
	return strings.HasPrefix(sel.Sel.Name, "New") && isExportedField(strings.TrimPrefix(sel.Sel.Name, "New"))
}
