// Package modelread parses Go source files under <projectDir>/models/
// back into models.Table values for the UML diagram. It's the reverse
// of modelemit, but lossy by design: only fields whose type is
// widgets.Field[T] surface as table fields. Methods, vars, additional
// types, and user-added non-Field struct fields are ignored — they're
// the user's, not the designer's.
package modelread

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"example.com/garnish/app/models"
	"example.com/garnish/app/structtag"
)

// LoadAll parses every non-test *.go file in dir as a model file and
// returns the Tables it derived. Files that don't parse are skipped with
// a warning written to the returned diagnostics slice — the caller can
// log them but the slice is never an error condition (this is a
// designer-driven path, not a strict compiler).
//
// Returns (tables, diagnostics, err). err is non-nil only for filesystem
// failures (e.g. dir doesn't exist and isn't ENOENT). A missing dir is
// not an error: it returns (nil, nil, nil).
func LoadAll(dir string) ([]models.Table, []string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil, nil
		}
		return nil, nil, fmt.Errorf("modelread: read dir %s: %w", dir, err)
	}
	var tables []models.Table
	var diags []string
	var paths []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		paths = append(paths, filepath.Join(dir, name))
	}
	sort.Strings(paths) // deterministic order across platforms

	for _, path := range paths {
		body, err := os.ReadFile(path)
		if err != nil {
			diags = append(diags, fmt.Sprintf("read %s: %v", path, err))
			continue
		}
		t, ok, err := ParseTable(body)
		if err != nil {
			diags = append(diags, fmt.Sprintf("parse %s: %v", path, err))
			continue
		}
		if !ok {
			continue // file has no recognisable struct — skip silently
		}
		tables = append(tables, t)
	}
	return tables, diags, nil
}

// ParseTable extracts a Table from a single Go source file's bytes. Returns
// (table, true, nil) when a struct is found; (zero, false, nil) when the
// file parses but contains no recognisable model struct; (zero, false,
// err) when parsing fails outright.
//
// Recognition rule: the first top-level `type X struct {...}` decl whose
// name starts with an uppercase letter. Within that struct, every field
// whose type is `widgets.Field[T]` becomes a models.TableField with
// Type=T and Validators=struct tag's `validate` value. Other fields are
// ignored.
func ParseTable(src []byte) (models.Table, bool, error) {
	if len(bytes.TrimSpace(src)) == 0 {
		return models.Table{}, false, nil
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", src, parser.ParseComments)
	if err != nil {
		return models.Table{}, false, err
	}
	for _, d := range file.Decls {
		gd, ok := d.(*ast.GenDecl)
		if !ok || gd.Tok != token.TYPE || len(gd.Specs) == 0 {
			continue
		}
		ts, ok := gd.Specs[0].(*ast.TypeSpec)
		if !ok || ts.Name == nil {
			continue
		}
		st, ok := ts.Type.(*ast.StructType)
		if !ok {
			continue
		}
		if !startsUpper(ts.Name.Name) {
			continue
		}
		t := models.Table{Name: ts.Name.Name}
		if st.Fields != nil {
			for _, f := range st.Fields.List {
				inner, ok := fieldTypeIsWidgetsField(f.Type)
				if !ok {
					continue
				}
				tags := extractTags(f.Tag)
				for _, name := range f.Names {
					tf := models.TableField{
						Name:        name.Name,
						Type:        inner,
						Validators:  tags["validate"],
						Check:       tags["check"],
						Description: tags["desc"],
					}
					if e := tags["enum"]; e != "" {
						tf.EnumValues = strings.Split(e, ",")
					}
					t.Fields = append(t.Fields, tf)
				}
			}
		}
		t.Subscribers = parseSubscribers(file, ts.Name.Name)
		return t, true, nil
	}
	return models.Table{}, false, nil
}

// parseSubscribers walks the file's init() body and extracts subscribers
// from <Type>Inserted/Updated/Deleted.Subscribe(<HandlerName>) call
// expressions. Returns nil when no init() exists or no recognisable
// Subscribe calls are present.
func parseSubscribers(file *ast.File, typeName string) []models.Subscriber {
	insName := typeName + "Inserted"
	updName := typeName + "Updated"
	delName := typeName + "Deleted"
	var initFn *ast.FuncDecl
	for _, d := range file.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || fn.Name == nil {
			continue
		}
		if fn.Name.Name == "init" {
			initFn = fn
			break
		}
	}
	if initFn == nil || initFn.Body == nil {
		return nil
	}
	var subs []models.Subscriber
	for _, stmt := range initFn.Body.List {
		es, ok := stmt.(*ast.ExprStmt)
		if !ok {
			continue
		}
		call, ok := es.X.(*ast.CallExpr)
		if !ok {
			continue
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel == nil || sel.Sel.Name != "Subscribe" {
			continue
		}
		recv, ok := sel.X.(*ast.Ident)
		if !ok {
			continue
		}
		var event string
		switch recv.Name {
		case insName:
			event = "insert"
		case updName:
			event = "update"
		case delName:
			event = "delete"
		default:
			continue
		}
		if len(call.Args) != 1 {
			continue
		}
		argIdent, ok := call.Args[0].(*ast.Ident)
		if !ok {
			continue
		}
		subs = append(subs, models.Subscriber{
			Name:      argIdent.Name,
			EventType: event,
		})
	}
	return subs
}

// fieldTypeIsWidgetsField reports whether expr is `widgets.Field[T]` and
// returns T as a Go-syntax string when so.
func fieldTypeIsWidgetsField(expr ast.Expr) (string, bool) {
	idx, ok := expr.(*ast.IndexExpr)
	if !ok {
		return "", false
	}
	sel, ok := idx.X.(*ast.SelectorExpr)
	if !ok {
		return "", false
	}
	pkgIdent, ok := sel.X.(*ast.Ident)
	if !ok {
		return "", false
	}
	if pkgIdent.Name != "widgets" || sel.Sel == nil || sel.Sel.Name != "Field" {
		return "", false
	}
	return exprToSource(idx.Index), true
}

// exprToSource serialises a small Go type expression back to source
// text. Handles Ident, SelectorExpr (e.g. time.Time), ArrayType (slices),
// StarExpr (pointers), and IndexExpr (single-arg generics) — enough for
// the type strings the designer emits today.
func exprToSource(expr ast.Expr) string {
	switch e := expr.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.SelectorExpr:
		if x, ok := e.X.(*ast.Ident); ok {
			return x.Name + "." + e.Sel.Name
		}
		return exprToSource(e.X) + "." + e.Sel.Name
	case *ast.ArrayType:
		if e.Len == nil {
			return "[]" + exprToSource(e.Elt)
		}
		return "[" + exprToSource(e.Len) + "]" + exprToSource(e.Elt)
	case *ast.StarExpr:
		return "*" + exprToSource(e.X)
	case *ast.IndexExpr:
		return exprToSource(e.X) + "[" + exprToSource(e.Index) + "]"
	}
	return ""
}

// extractTags returns the struct-tag values that modelemit writes for one
// field: validate, enum, check, desc. Missing keys map to "". tag may be
// nil. The map is small and freshly allocated each call — callers don't
// share it.
func extractTags(tag *ast.BasicLit) map[string]string {
	out := map[string]string{"validate": "", "enum": "", "check": "", "desc": ""}
	if tag == nil {
		return out
	}
	raw := tag.Value
	if len(raw) < 2 {
		return out
	}
	if raw[0] == '`' && raw[len(raw)-1] == '`' {
		raw = raw[1 : len(raw)-1]
	}
	for k := range out {
		out[k] = structtag.Get(raw, k)
	}
	return out
}

// startsUpper reports whether s starts with an uppercase ASCII letter.
func startsUpper(s string) bool {
	return len(s) > 0 && s[0] >= 'A' && s[0] <= 'Z'
}
