package themeconfig

import (
	"fmt"
	"go/ast"
	"go/token"
	"image/color"
	"strconv"
)

// compositeLit asserts expr is a composite literal, possibly wrapped in &.
func compositeLit(fset *token.FileSet, expr ast.Expr) (*ast.CompositeLit, error) {
	if unary, ok := expr.(*ast.UnaryExpr); ok && unary.Op == token.AND {
		expr = unary.X
	}
	lit, ok := expr.(*ast.CompositeLit)
	if !ok {
		return nil, fmt.Errorf("%s: expected composite literal", posOf(fset, expr))
	}
	return lit, nil
}

// decodeRGBA reads `color.RGBA{R, G, B, A}` — positional or keyed.
func decodeRGBA(fset *token.FileSet, expr ast.Expr) (color.RGBA, error) {
	lit, err := compositeLit(fset, expr)
	if err != nil {
		return color.RGBA{}, err
	}
	var c color.RGBA
	if len(lit.Elts) == 0 {
		return c, nil
	}
	// Keyed (R: 0xff, G: ...): the generated decoder handles the fields.
	if _, keyed := lit.Elts[0].(*ast.KeyValueExpr); keyed {
		return c, decodeStructRGBA(fset, lit, &c)
	}
	// Positional: must be exactly 4 elements (R, G, B, A).
	if len(lit.Elts) != 4 {
		return c, fmt.Errorf("%s: color.RGBA positional literal needs 4 values (R, G, B, A); got %d",
			posOf(fset, lit), len(lit.Elts))
	}
	fields := []*uint8{&c.R, &c.G, &c.B, &c.A}
	for i, e := range lit.Elts {
		n, err := decodeInt(fset, e)
		if err != nil {
			return c, fmt.Errorf("color.RGBA[%d]: %w", i, err)
		}
		if n < 0 || n > 255 {
			return c, fmt.Errorf("%s: color component %d out of range (0..255)", posOf(fset, e), n)
		}
		*fields[i] = uint8(n)
	}
	return c, nil
}

// decodeInt handles integer literals, including the `-N` unary form.
func decodeInt(fset *token.FileSet, expr ast.Expr) (int, error) {
	if unary, ok := expr.(*ast.UnaryExpr); ok && unary.Op == token.SUB {
		n, err := decodeInt(fset, unary.X)
		return -n, err
	}
	bl, ok := expr.(*ast.BasicLit)
	if !ok || bl.Kind != token.INT {
		return 0, fmt.Errorf("%s: expected integer literal", posOf(fset, expr))
	}
	n, err := strconv.ParseInt(bl.Value, 0, 64)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", posOf(fset, expr), err)
	}
	return int(n), nil
}

// decodeUint handles integer literals for unsigned destinations, rejecting
// negative values.
func decodeUint(fset *token.FileSet, expr ast.Expr) (uint64, error) {
	n, err := decodeInt(fset, expr)
	if err != nil {
		return 0, err
	}
	if n < 0 {
		return 0, fmt.Errorf("%s: negative value %d in unsigned field", posOf(fset, expr), n)
	}
	return uint64(n), nil
}

// decodeString requires a basic string literal.
func decodeString(fset *token.FileSet, expr ast.Expr) (string, error) {
	s, ok := stringLit(expr)
	if !ok {
		return "", fmt.Errorf("%s: expected string literal", posOf(fset, expr))
	}
	return s, nil
}

// decodeFloat accepts INT and FLOAT literals, with optional unary -.
func decodeFloat(fset *token.FileSet, expr ast.Expr) (float64, error) {
	if unary, ok := expr.(*ast.UnaryExpr); ok && unary.Op == token.SUB {
		f, err := decodeFloat(fset, unary.X)
		return -f, err
	}
	bl, ok := expr.(*ast.BasicLit)
	if !ok || (bl.Kind != token.INT && bl.Kind != token.FLOAT) {
		return 0, fmt.Errorf("%s: expected float literal", posOf(fset, expr))
	}
	f, err := strconv.ParseFloat(bl.Value, 64)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", posOf(fset, expr), err)
	}
	return f, nil
}

// decodeBool accepts the predeclared identifiers true / false.
func decodeBool(fset *token.FileSet, expr ast.Expr) (bool, error) {
	ident, ok := expr.(*ast.Ident)
	if !ok {
		return false, fmt.Errorf("%s: expected true or false", posOf(fset, expr))
	}
	switch ident.Name {
	case "true":
		return true, nil
	case "false":
		return false, nil
	}
	return false, fmt.Errorf("%s: expected true or false, got %s", posOf(fset, expr), ident.Name)
}

// stripAddr removes a leading & from expr, matching the pointer decoder's
// treatment of &T{...} and T{...} alike.
func stripAddr(expr ast.Expr) ast.Expr {
	if unary, ok := expr.(*ast.UnaryExpr); ok && unary.Op == token.AND {
		return unary.X
	}
	return expr
}

// isNil reports whether expr is the predeclared identifier nil.
func isNil(expr ast.Expr) bool {
	id, ok := expr.(*ast.Ident)
	return ok && id.Name == "nil"
}
