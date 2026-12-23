package projectstructs

import (
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"example.com/garnish/app/structtag"
)

// ProjectStruct describes one named struct type discovered in the project's
// Go source. FilePath is the absolute path the declaration was parsed from
// so callers can route updates back through WriteStruct.
type ProjectStruct struct {
	Package  string
	Name     string
	FilePath string
	Fields   []ProjectStructField
}

// ProjectStructField is one exported field of a ProjectStruct, lifted into
// the shape the Data tab edits: a Go type string, a list of validator
// tags, and the column / display picks from the `garnish` struct tag.
//
// Validations comes from the `validate:"..."` tag (go-playground/validator/v10
// syntax: "required", "min=5", "oneof=a b c"); ColumnBind and DisplayBind
// from the `garnish:"column=...,display=..."` tag.
type ProjectStructField struct {
	Name        string
	Type        string
	Validations []string
	ColumnBind  string
	DisplayBind string
}

// Scan walks dir for *.go files and returns every named struct type it
// finds, sorted by name. Test files and hidden directories are skipped.
// The caller scopes the search by choosing dir — the Data tab scans
// only <project>/models so widget structs from pages/ and widgets/
// stay out of the binding picker (those are UI types, not data).
//
// Unreadable / unparseable files are silently skipped so a half-written
// in-flight edit doesn't break the live picker; the next save will
// re-include them. A missing directory yields an empty slice (not an
// error): a brand-new project hasn't created models/ yet and the
// "+ Create new …" flow makes the directory on first write.
func Scan(dir string) []ProjectStruct {
	if dir == "" {
		return nil
	}
	var out []ProjectStruct
	fset := token.NewFileSet()
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			name := d.Name()
			if path != dir && strings.HasPrefix(name, ".") {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		src, rerr := os.ReadFile(path)
		if rerr != nil {
			return nil
		}
		file, perr := parser.ParseFile(fset, path, src, parser.ParseComments)
		if perr != nil || file.Name == nil {
			return nil
		}
		abs, _ := filepath.Abs(path)
		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.TYPE {
				continue
			}
			for _, spec := range gen.Specs {
				ts, ok := spec.(*ast.TypeSpec)
				if !ok || ts.Name == nil {
					continue
				}
				st, ok := ts.Type.(*ast.StructType)
				if !ok || st.Fields == nil {
					continue
				}
				out = append(out, ProjectStruct{
					Package:  file.Name.Name,
					Name:     ts.Name.Name,
					FilePath: abs,
					Fields:   parseFields(fset, st),
				})
			}
		}
		return nil
	})
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Package != out[j].Package {
			return out[i].Package < out[j].Package
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// parseFields collects exported fields of st into ProjectStructFields,
// formatting each field's Type back into Go source so the round-trip
// preserves user-typed spellings ("*color.RGBA", "[]Customer", etc.) and
// splitting the `validate:` and `garnish:` tags for the Data tab.
func parseFields(fset *token.FileSet, st *ast.StructType) []ProjectStructField {
	var out []ProjectStructField
	for _, f := range st.Fields.List {
		// Embedded fields (no Names) are skipped — the Data tab edits
		// named fields only.
		if len(f.Names) == 0 {
			continue
		}
		typeStr := formatType(fset, f.Type)
		var validations []string
		var col, disp string
		if f.Tag != nil {
			raw := strings.Trim(f.Tag.Value, "`")
			if v := structtag.Get(raw, "validate"); v != "" {
				for _, t := range strings.Split(v, ",") {
					t = strings.TrimSpace(t)
					if t != "" {
						validations = append(validations, t)
					}
				}
			}
			if g := structtag.Get(raw, "garnish"); g != "" {
				for _, kv := range strings.Split(g, ",") {
					kv = strings.TrimSpace(kv)
					eq := strings.IndexByte(kv, '=')
					if eq < 0 {
						continue
					}
					key := strings.TrimSpace(kv[:eq])
					val := strings.TrimSpace(kv[eq+1:])
					switch key {
					case "column":
						col = val
					case "display":
						disp = val
					}
				}
			}
		}
		for _, name := range f.Names {
			if !name.IsExported() {
				continue
			}
			out = append(out, ProjectStructField{
				Name:        name.Name,
				Type:        typeStr,
				Validations: validations,
				ColumnBind:  col,
				DisplayBind: disp,
			})
		}
	}
	return out
}

// formatType prints an ast.Expr (a field type) back into Go source so the
// round-trip preserves whatever the user typed — pointer types, slices,
// qualified names, etc. — without garnish having to maintain its own
// type-spelling AST walker.
func formatType(fset *token.FileSet, expr ast.Expr) string {
	var b strings.Builder
	_ = printer.Fprint(&b, fset, expr)
	return b.String()
}
