//go:build !go1.26

package main

import (
	"go/ast"
	"go/token"
)

// clearBasicLitPos clears every position field a BasicLit has before Go 1.26.
func clearBasicLitPos(lit *ast.BasicLit) {
	lit.ValuePos = token.NoPos
}

// clearPosExtra handles node types added after Go 1.25; there are none before
// Go 1.26.
func clearPosExtra(node ast.Node) bool {
	return false
}
