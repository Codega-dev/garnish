package themeconfig

import (
	"fmt"
	"go/ast"
	"go/token"
	"image/color"
	"reflect"
	"strconv"
)

// rgbaType is reflect.Type(color.RGBA{}); referenced often enough below to
// cache.
var rgbaType = reflect.TypeOf(color.RGBA{})

// decodeStruct sets the keyed fields of dst from a composite literal of
// the form Type{Field: value, Field: value}. Positional literals are
// rejected — themes are hand-edited and a positional list would silently
// drift if the underlying struct fields are reordered.
func decodeStruct(fset *token.FileSet, lit *ast.CompositeLit, dst reflect.Value) error {
	if dst.Kind() != reflect.Struct {
		return fmt.Errorf("internal: decodeStruct called with non-struct (%s)", dst.Kind())
	}
	for _, elt := range lit.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			return fmt.Errorf("%s: expected Field: value, not a positional element", posOf(fset, elt))
		}
		ident, ok := kv.Key.(*ast.Ident)
		if !ok {
			return fmt.Errorf("%s: field name must be a bare identifier", posOf(fset, kv.Key))
		}
		fv := dst.FieldByName(ident.Name)
		if !fv.IsValid() {
			return fmt.Errorf("%s: unknown field %s on %s", posOf(fset, ident), ident.Name, dst.Type().Name())
		}
		if err := decodeValue(fset, kv.Value, fv); err != nil {
			return fmt.Errorf("%s: %w", ident.Name, err)
		}
	}
	return nil
}

// decodeValue assigns the literal at expr into dst, dispatching on dst's
// reflect.Kind. Unsupported kinds fail loudly.
func decodeValue(fset *token.FileSet, expr ast.Expr, dst reflect.Value) error {
	switch dst.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n, err := decodeInt(fset, expr)
		if err != nil {
			return err
		}
		dst.SetInt(int64(n))
		return nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		n, err := decodeInt(fset, expr)
		if err != nil {
			return err
		}
		if n < 0 {
			return fmt.Errorf("%s: negative value %d in unsigned field", posOf(fset, expr), n)
		}
		dst.SetUint(uint64(n))
		return nil
	case reflect.Float32, reflect.Float64:
		f, err := decodeFloat(fset, expr)
		if err != nil {
			return err
		}
		dst.SetFloat(f)
		return nil
	case reflect.String:
		s, ok := stringLit(expr)
		if !ok {
			return fmt.Errorf("%s: expected string literal", posOf(fset, expr))
		}
		dst.SetString(s)
		return nil
	case reflect.Bool:
		b, err := decodeBool(fset, expr)
		if err != nil {
			return err
		}
		dst.SetBool(b)
		return nil
	case reflect.Struct:
		if dst.Type() == rgbaType {
			c, err := decodeRGBA(fset, expr)
			if err != nil {
				return err
			}
			dst.Set(reflect.ValueOf(c))
			return nil
		}
		// Generic struct (e.g. render.Box): keyed composite literal.
		lit, err := compositeLit(fset, expr)
		if err != nil {
			return err
		}
		return decodeStruct(fset, lit, dst)
	case reflect.Ptr:
		if isNil(expr) {
			dst.Set(reflect.Zero(dst.Type()))
			return nil
		}
		// Allocate and decode the pointee.
		newPtr := reflect.New(dst.Type().Elem())
		// Accept both &T{...} and T{...} when the underlying type is a struct.
		if unary, ok := expr.(*ast.UnaryExpr); ok && unary.Op == token.AND {
			expr = unary.X
		}
		if err := decodeValue(fset, expr, newPtr.Elem()); err != nil {
			return err
		}
		dst.Set(newPtr)
		return nil
	case reflect.Array, reflect.Slice:
		lit, err := compositeLit(fset, expr)
		if err != nil {
			return err
		}
		if dst.Kind() == reflect.Slice {
			out := reflect.MakeSlice(dst.Type(), len(lit.Elts), len(lit.Elts))
			for i, e := range lit.Elts {
				if err := decodeValue(fset, e, out.Index(i)); err != nil {
					return fmt.Errorf("[%d]: %w", i, err)
				}
			}
			dst.Set(out)
			return nil
		}
		// Array: only fill provided positions; rest stay zero.
		if len(lit.Elts) > dst.Len() {
			return fmt.Errorf("%s: %d elements provided for array of length %d", posOf(fset, lit), len(lit.Elts), dst.Len())
		}
		for i, e := range lit.Elts {
			if err := decodeValue(fset, e, dst.Index(i)); err != nil {
				return fmt.Errorf("[%d]: %w", i, err)
			}
		}
		return nil
	}
	return fmt.Errorf("%s: unsupported field kind %s", posOf(fset, expr), dst.Kind())
}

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
	// Keyed (R: 0xff, G: ...): use FieldByName.
	if _, keyed := lit.Elts[0].(*ast.KeyValueExpr); keyed {
		return c, decodeStruct(fset, lit, reflect.ValueOf(&c).Elem())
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

// stripAddr removes a leading & from expr, matching the pointer decoder's
// treatment of &T{...} and T{...} alike.
func stripAddr(expr ast.Expr) ast.Expr {
	if unary, ok := expr.(*ast.UnaryExpr); ok && unary.Op == token.AND {
		return unary.X
	}
	return expr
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

// isNil reports whether expr is the predeclared identifier nil.
func isNil(expr ast.Expr) bool {
	id, ok := expr.(*ast.Ident)
	return ok && id.Name == "nil"
}
