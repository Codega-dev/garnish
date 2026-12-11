package glimmervariantsrc

import (
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"image/color"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/ricochet2200/glimmer/theme"
)

// Override is one field-override entry, with its value ALREADY rendered as a Go
// expression by the caller (which owns enum / scalar formatting — this package is
// deliberately value-type-agnostic). e.g. {Field: "IconAbove", ValueExpr: "true"}
// or {Field: "Variant", ValueExpr: "theme.TextInputFilled"}.
type Override struct {
	Field     string
	ValueExpr string
}

// DescendantEdit is one descendant-style rule, with values ALREADY rendered
// (same contract as Override). Role/Base travel as plain strings; Overrides
// render exactly like base overrides but resolve against the CHILD base.
type DescendantEdit struct {
	Role      string
	Base      string
	Overrides []Override
}

// StructuralEdit is the COMPLETE desired structural state of one built-in
// variant, to be written into glimmer's <pkg>/variants_builtin.go. It is not a
// delta: Overrides / InspectorFields / Descendants replace whatever the source
// currently has.
// A variant's style is expressed as ordinary field overrides (on the widget's
// theme.ColorValue / theme.DimValue style fields), so it rides Overrides — there
// is no separate style half. Descendant styling rides Descendants the same way.
type StructuralEdit struct {
	Base            string
	Name            string
	Summary         string
	Overrides       []Override
	InspectorFields []string
	Descendants     []DescendantEdit
}

// WriteStructural persists edit into the base's variants_builtin.go in place.
func WriteStructural(edit StructuralEdit) error {
	path, err := structuralPath(edit.Base)
	if err != nil {
		return err
	}
	src, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("glimmervariantsrc: read %s: %w", path, err)
	}
	out, err := RewriteStructural(string(src), edit)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(out), 0o644); err != nil {
		return fmt.Errorf("glimmervariantsrc: write %s: %w", path, err)
	}
	return nil
}

// RewriteStructural returns src with edit's variant registered as a full
// catalog.Variant literal, choosing the least-invasive form (a pure function over
// source text, unit-tested against fixtures):
//
//   - if a full catalog.Variant{Base,Name,…} literal already exists for the
//     variant (CheckboxTask, or one a prior dev edit lifted), its composite is
//     regenerated in place — the wrapping Register* call is preserved;
//   - else if the variant is an entry in a RegisterEnumVariants slice, that entry
//     is removed and a sibling RegisterBuiltinVariant call is inserted right after
//     the RegisterEnumVariants statement (same function → runs after it → wins,
//     regardless of cross-file init order).
//
// The result is gofmt'd. The rest of the file is preserved byte-for-byte (edits
// are position-based text splices, not an AST reprint).
func RewriteStructural(src string, edit StructuralEdit) (string, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "variants_builtin.go", src, parser.ParseComments)
	if err != nil {
		return "", fmt.Errorf("glimmervariantsrc: parse variants_builtin.go: %w", err)
	}
	off := func(p token.Pos) int { return fset.Position(p).Offset }
	lit := variantLiteralText(edit)

	// Case 1: an existing full catalog.Variant{…} literal — regenerate its composite.
	if cl := findVariantLiteral(file, edit.Base, edit.Name); cl != nil {
		src = spliceOne(src, off(cl.Pos()), off(cl.End()), lit)
		return gofmt(src)
	}

	// Case 2: a RegisterEnumVariants entry — remove it and add a sibling call.
	if call, pair := findEnumPair(file, edit.Base, edit.Name); call != nil {
		insertAt := off(call.End())
		newStmt := "\n" + "catalog.RegisterBuiltinVariant(" + lit + ")"
		rmStart := off(pair.Pos())
		rmEnd := includeTrailingComma(src, off(pair.End()))
		// Apply the later splice first so the earlier offsets stay valid.
		src = applySplices(src, []splice{
			{start: insertAt, end: insertAt, text: newStmt},
			{start: rmStart, end: rmEnd, text: ""},
		})
		return gofmt(src)
	}

	return "", fmt.Errorf("glimmervariantsrc: no registration for %s/%s found in source", edit.Base, edit.Name)
}

// variantLiteralText renders a catalog.Variant composite literal from edit,
// emitting only the non-empty halves. gofmt (applied by the caller) aligns it.
func variantLiteralText(edit StructuralEdit) string {
	var b strings.Builder
	b.WriteString("catalog.Variant{\n")
	fmt.Fprintf(&b, "Base: %q,\n", edit.Base)
	fmt.Fprintf(&b, "Name: %q,\n", edit.Name)
	if edit.Summary != "" {
		fmt.Fprintf(&b, "Summary: %q,\n", edit.Summary)
	}
	if len(edit.Overrides) > 0 {
		b.WriteString("FieldOverrides: []catalog.FieldOverride{")
		for i, o := range edit.Overrides {
			if i > 0 {
				b.WriteString(", ")
			}
			fmt.Fprintf(&b, "{Field: %q, Value: %s}", o.Field, o.ValueExpr)
		}
		b.WriteString("},\n")
	}
	if len(edit.InspectorFields) > 0 {
		b.WriteString("InspectorFields: []string{")
		for i, f := range edit.InspectorFields {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(strconv.Quote(f))
		}
		b.WriteString("},\n")
	}
	if len(edit.Descendants) > 0 {
		b.WriteString("Descendants: []catalog.DescendantRule{")
		for i, d := range edit.Descendants {
			if i > 0 {
				b.WriteString(", ")
			}
			fmt.Fprintf(&b, "{Role: %q, Base: %q, Overrides: []catalog.FieldOverride{", d.Role, d.Base)
			for j, o := range d.Overrides {
				if j > 0 {
					b.WriteString(", ")
				}
				fmt.Fprintf(&b, "{Field: %q, Value: %s}", o.Field, o.ValueExpr)
			}
			b.WriteString("}}")
		}
		b.WriteString("},\n")
	}
	b.WriteString("}")
	return b.String()
}

// rgbaText renders an image/color RGBA as "color.RGBA{R:…, G:…, B:…, A:…}".
func rgbaText(c color.RGBA) string {
	return fmt.Sprintf("color.RGBA{R: %d, G: %d, B: %d, A: %d}", c.R, c.G, c.B, c.A)
}

// ColorValueExpr renders cv as a VALUE composite literal (theme.ColorValue{…},
// no leading &) — the form a FieldOverride value expression needs, as opposed to
// the pointer form styleLayerText emits for a StyleLayer slot. Token wins over
// Literal, matching ColorValue.Resolve's precedence, so a token-bound override
// keeps following the theme.
func ColorValueExpr(cv theme.ColorValue) string {
	if cv.Token != "" {
		return fmt.Sprintf("theme.ColorValue{Token: %q}", cv.Token)
	}
	return fmt.Sprintf("theme.ColorValue{Literal: %s}", rgbaText(cv.Literal))
}

// DimValueExpr renders dv as a VALUE composite literal (theme.DimValue{…}) for a
// FieldOverride value expression. Token wins over Literal.
func DimValueExpr(dv theme.DimValue) string {
	if dv.Token != "" {
		return fmt.Sprintf("theme.DimValue{Token: %q}", dv.Token)
	}
	return fmt.Sprintf("theme.DimValue{Literal: %d}", dv.Literal)
}

// SpaceValueExpr renders sv as a VALUE composite literal (theme.SpaceValue{…})
// for a FieldOverride value expression. A raw value emits Px + Raw; otherwise
// the SpacingBase multiple (Units).
func SpaceValueExpr(sv theme.SpaceValue) string {
	if sv.Raw {
		return fmt.Sprintf("theme.SpaceValue{Px: %d, Raw: true}", sv.Px)
	}
	return fmt.Sprintf("theme.SpaceValue{Units: %s}", strconv.FormatFloat(sv.Units, 'g', -1, 64))
}

// findVariantLiteral returns the catalog.Variant composite literal whose Base and
// Name string fields match, or nil. It accepts both the explicit form
// (catalog.RegisterVariant(catalog.Variant{…})) and the type-elided form
// inside a []catalog.Variant slice (ruleeditor densities) — an elided
// literal has no Type to check, so the Base+Name string pair identifies it.
func findVariantLiteral(file *ast.File, base, name string) *ast.CompositeLit {
	var found *ast.CompositeLit
	ast.Inspect(file, func(n ast.Node) bool {
		if found != nil {
			return false
		}
		cl, ok := n.(*ast.CompositeLit)
		if !ok {
			return true
		}
		if cl.Type != nil && !isSelector(cl.Type, "catalog", "Variant") {
			return true
		}
		if stringField(cl, "Base") == base && stringField(cl, "Name") == name {
			found = cl
			return false
		}
		return true
	})
	return found
}

// findEnumPair locates a RegisterEnumVariants(base, …, []catalog.EnumVariant{…})
// call for base and the EnumVariant element whose Name == name. Returns
// (call, pair) or (nil, nil).
func findEnumPair(file *ast.File, base, name string) (*ast.CallExpr, *ast.CompositeLit) {
	var foundCall *ast.CallExpr
	var foundPair *ast.CompositeLit
	ast.Inspect(file, func(n ast.Node) bool {
		if foundPair != nil {
			return false
		}
		call, ok := n.(*ast.CallExpr)
		if !ok || !isSelectorCall(call, "catalog", "RegisterEnumVariants") || len(call.Args) < 3 {
			return true
		}
		if basicString(call.Args[0]) != base {
			return true
		}
		slice, ok := call.Args[2].(*ast.CompositeLit)
		if !ok {
			return true
		}
		for _, el := range slice.Elts {
			pair, ok := el.(*ast.CompositeLit)
			if !ok {
				continue
			}
			if stringField(pair, "Name") == name {
				foundCall, foundPair = call, pair
				return false
			}
		}
		return true
	})
	return foundCall, foundPair
}

// ── small AST/text helpers ───────────────────────────────────────────────────

// includeTrailingComma extends end past a following comma (and it alone), so a
// removed KeyValueExpr doesn't leave a stray `,`. gofmt cleans the residual
// whitespace/newline.
func includeTrailingComma(src string, end int) int {
	for i := end; i < len(src); i++ {
		switch src[i] {
		case ' ', '\t':
			continue
		case ',':
			return i + 1
		default:
			return end
		}
	}
	return end
}

func isSelector(e ast.Expr, pkg, name string) bool {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	x, ok := sel.X.(*ast.Ident)
	return ok && x.Name == pkg && sel.Sel.Name == name
}

func isSelectorCall(call *ast.CallExpr, pkg, name string) bool {
	return isSelector(call.Fun, pkg, name)
}

// stringField returns the unquoted value of a string-literal field named field in
// a keyed composite literal, or "".
func stringField(cl *ast.CompositeLit, field string) string {
	for _, el := range cl.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		if key, ok := kv.Key.(*ast.Ident); ok && key.Name == field {
			return basicString(kv.Value)
		}
	}
	return ""
}

// basicString returns the unquoted value of a string BasicLit, or "".
func basicString(e ast.Expr) string {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return ""
	}
	s, err := strconv.Unquote(lit.Value)
	if err != nil {
		return ""
	}
	return s
}

type splice struct {
	start, end int
	text       string
}

func spliceOne(src string, start, end int, text string) string {
	return src[:start] + text + src[end:]
}

// applySplices applies non-overlapping splices, highest start first so earlier
// offsets remain valid as later regions are rewritten.
func applySplices(src string, ss []splice) string {
	sort.Slice(ss, func(i, j int) bool { return ss[i].start > ss[j].start })
	for _, s := range ss {
		src = src[:s.start] + s.text + src[s.end:]
	}
	return src
}

func gofmt(src string) (string, error) {
	out, err := format.Source([]byte(src))
	if err != nil {
		return "", fmt.Errorf("glimmervariantsrc: gofmt rewritten source: %w", err)
	}
	return string(out), nil
}
