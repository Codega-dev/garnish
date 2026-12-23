//go:build go1.26

package main

import (
	"go/ast"
	"go/token"
)

// clearBasicLitPos clears both position fields of a BasicLit, including
// ValueEnd added in Go 1.26.
func clearBasicLitPos(lit *ast.BasicLit) {
	lit.ValuePos, lit.ValueEnd = token.NoPos, token.NoPos
}

// clearPosExtra clears position fields of node types added after Go 1.25 and
// reports whether node was one of them.
func clearPosExtra(node ast.Node) bool {
	d, ok := node.(*ast.Directive)
	if !ok {
		return false
	}
	if d != nil {
		d.Slash, d.ArgsPos = token.NoPos, token.NoPos
	}
	return true
}
