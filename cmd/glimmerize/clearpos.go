package main

import (
	"go/ast"
	"go/token"
)

// clearPos zeroes every token.Pos in the subtree so go/printer emits it with
// default (compact) spacing instead of honouring stale positions carried over
// from the source AST after our identifier rewrites. Only nodes visited by
// ast.Inspect are cleared, so positions ast.Inspect does not reach remain as
// they were.
func clearPos(n ast.Node) {
	ast.Inspect(n, func(node ast.Node) bool {
		if node == nil {
			return false
		}
		switch x := node.(type) {
		case *ast.Comment:
			if x == nil {
				return false
			}
			x.Slash = token.NoPos
		case *ast.FieldList:
			if x == nil {
				return false
			}
			x.Opening, x.Closing = token.NoPos, token.NoPos
		case *ast.BadExpr:
			if x == nil {
				return false
			}
			x.From, x.To = token.NoPos, token.NoPos
		case *ast.Ident:
			if x == nil {
				return false
			}
			x.NamePos = token.NoPos
		case *ast.Ellipsis:
			if x == nil {
				return false
			}
			x.Ellipsis = token.NoPos
		case *ast.BasicLit:
			if x == nil {
				return false
			}
			clearBasicLitPos(x)
		case *ast.CompositeLit:
			if x == nil {
				return false
			}
			x.Lbrace, x.Rbrace = token.NoPos, token.NoPos
		case *ast.ParenExpr:
			if x == nil {
				return false
			}
			x.Lparen, x.Rparen = token.NoPos, token.NoPos
		case *ast.IndexExpr:
			if x == nil {
				return false
			}
			x.Lbrack, x.Rbrack = token.NoPos, token.NoPos
		case *ast.IndexListExpr:
			if x == nil {
				return false
			}
			x.Lbrack, x.Rbrack = token.NoPos, token.NoPos
		case *ast.SliceExpr:
			if x == nil {
				return false
			}
			x.Lbrack, x.Rbrack = token.NoPos, token.NoPos
		case *ast.TypeAssertExpr:
			if x == nil {
				return false
			}
			x.Lparen, x.Rparen = token.NoPos, token.NoPos
		case *ast.CallExpr:
			if x == nil {
				return false
			}
			x.Lparen, x.Ellipsis, x.Rparen = token.NoPos, token.NoPos, token.NoPos
		case *ast.StarExpr:
			if x == nil {
				return false
			}
			x.Star = token.NoPos
		case *ast.UnaryExpr:
			if x == nil {
				return false
			}
			x.OpPos = token.NoPos
		case *ast.BinaryExpr:
			if x == nil {
				return false
			}
			x.OpPos = token.NoPos
		case *ast.KeyValueExpr:
			if x == nil {
				return false
			}
			x.Colon = token.NoPos
		case *ast.ArrayType:
			if x == nil {
				return false
			}
			x.Lbrack = token.NoPos
		case *ast.StructType:
			if x == nil {
				return false
			}
			x.Struct = token.NoPos
		case *ast.FuncType:
			if x == nil {
				return false
			}
			x.Func = token.NoPos
		case *ast.InterfaceType:
			if x == nil {
				return false
			}
			x.Interface = token.NoPos
		case *ast.MapType:
			if x == nil {
				return false
			}
			x.Map = token.NoPos
		case *ast.ChanType:
			if x == nil {
				return false
			}
			x.Begin, x.Arrow = token.NoPos, token.NoPos
		case *ast.BadStmt:
			if x == nil {
				return false
			}
			x.From, x.To = token.NoPos, token.NoPos
		case *ast.EmptyStmt:
			if x == nil {
				return false
			}
			x.Semicolon = token.NoPos
		case *ast.LabeledStmt:
			if x == nil {
				return false
			}
			x.Colon = token.NoPos
		case *ast.SendStmt:
			if x == nil {
				return false
			}
			x.Arrow = token.NoPos
		case *ast.IncDecStmt:
			if x == nil {
				return false
			}
			x.TokPos = token.NoPos
		case *ast.AssignStmt:
			if x == nil {
				return false
			}
			x.TokPos = token.NoPos
		case *ast.GoStmt:
			if x == nil {
				return false
			}
			x.Go = token.NoPos
		case *ast.DeferStmt:
			if x == nil {
				return false
			}
			x.Defer = token.NoPos
		case *ast.ReturnStmt:
			if x == nil {
				return false
			}
			x.Return = token.NoPos
		case *ast.BranchStmt:
			if x == nil {
				return false
			}
			x.TokPos = token.NoPos
		case *ast.BlockStmt:
			if x == nil {
				return false
			}
			x.Lbrace, x.Rbrace = token.NoPos, token.NoPos
		case *ast.IfStmt:
			if x == nil {
				return false
			}
			x.If = token.NoPos
		case *ast.CaseClause:
			if x == nil {
				return false
			}
			x.Case, x.Colon = token.NoPos, token.NoPos
		case *ast.SwitchStmt:
			if x == nil {
				return false
			}
			x.Switch = token.NoPos
		case *ast.TypeSwitchStmt:
			if x == nil {
				return false
			}
			x.Switch = token.NoPos
		case *ast.CommClause:
			if x == nil {
				return false
			}
			x.Case, x.Colon = token.NoPos, token.NoPos
		case *ast.SelectStmt:
			if x == nil {
				return false
			}
			x.Select = token.NoPos
		case *ast.ForStmt:
			if x == nil {
				return false
			}
			x.For = token.NoPos
		case *ast.RangeStmt:
			if x == nil {
				return false
			}
			x.For, x.TokPos, x.Range = token.NoPos, token.NoPos, token.NoPos
		case *ast.ImportSpec:
			if x == nil {
				return false
			}
			x.EndPos = token.NoPos
		case *ast.TypeSpec:
			if x == nil {
				return false
			}
			x.Assign = token.NoPos
		case *ast.BadDecl:
			if x == nil {
				return false
			}
			x.From, x.To = token.NoPos, token.NoPos
		case *ast.GenDecl:
			if x == nil {
				return false
			}
			x.TokPos, x.Lparen, x.Rparen = token.NoPos, token.NoPos, token.NoPos
		case *ast.File:
			if x == nil {
				return false
			}
			x.Package, x.FileStart, x.FileEnd = token.NoPos, token.NoPos, token.NoPos
		default:
			// Node types added after Go 1.25 are handled in clearPosExtra;
			// stop the walk for them because ast.Walk does not know them and
			// its default branch panics.
			if clearPosExtra(node) {
				return false
			}
		}
		return true
	})
}
