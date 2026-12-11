// Package modelemit serialises models.Table values into Go source files
// under <projectDir>/models/. Each Table becomes one struct in one file
// using the widgets.Field[T] reactive primitive, e.g.:
//
//	type User struct {
//	    Name  widgets.Field[string] `validate:""`
//	    Email widgets.Field[string] `validate:"email"`
//	}
//
// The struct decl is owned by the designer — fields, types, and the
// `validate` tag are overwritten on every save. Everything else in the
// file (package comments, hand-written methods, additional types,
// user-added imports) is preserved verbatim. This mirrors the splice
// pattern used by internal/project/gowrite for *.glimmer.go files.
package modelemit

import (
	"bytes"
	"errors"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"example.com/garnish/app/models"
)

// WidgetsImportPath is the import that generated model files use to refer
// to widgets.Field[T]. Exposed so tests and modelread can stay in sync.
// The type itself lives in the top-level field package (field.Field[T]);
// widgets.Field is a generic alias kept so already-generated projects keep
// compiling.
const WidgetsImportPath = "example.com/garnish/widgets"

// SaveAll writes one models/<lowercaseName>.go per Table in doc into dir.
// Existing files are spliced in place so user-written content is
// preserved. Returns the absolute paths of files written.
//
// Tables whose Name isn't a valid Go identifier are skipped silently —
// the designer will warn separately. SaveAll never deletes files; if the
// user renamed a Table, the old file becomes orphaned and must be cleaned
// up by hand.
func SaveAll(dir string, doc *models.Document) ([]string, error) {
	if doc == nil {
		return nil, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("modelemit: mkdir %s: %w", dir, err)
	}
	var written []string
	for _, t := range doc.Tables {
		if !isValidIdent(t.Name) {
			continue
		}
		path := filepath.Join(dir, strings.ToLower(t.Name)+".go")
		existing, readErr := os.ReadFile(path)
		if readErr != nil && !errors.Is(readErr, fs.ErrNotExist) {
			return written, fmt.Errorf("modelemit: read %s: %w", path, readErr)
		}
		out, err := EmitTable(t, existing)
		if err != nil {
			return written, fmt.Errorf("modelemit: emit %s: %w", t.Name, err)
		}
		if err := writeAtomic(path, out); err != nil {
			return written, err
		}
		written = append(written, path)
	}
	return written, nil
}

// EmitTable splices t's struct into existingSrc and returns gofmt'd
// output. When existingSrc is nil/empty a complete fresh file is
// produced; otherwise the existing struct decl matching t.Name is
// replaced (or appended if absent) and the widgets import is added if
// missing. Calling EmitTable twice with identical inputs produces
// byte-identical output.
func EmitTable(t models.Table, existingSrc []byte) ([]byte, error) {
	if !isValidIdent(t.Name) {
		return nil, fmt.Errorf("modelemit: invalid table name %q", t.Name)
	}
	if len(bytes.TrimSpace(existingSrc)) == 0 {
		return emitFresh(t)
	}
	return splice(t, existingSrc)
}

// emitFresh produces a new model file containing the package clause,
// imports, the struct, the lifecycle Change struct, the publisher var
// block, and (when subscribers exist) an init() with their registrations
// plus a handler stub per subscriber.
func emitFresh(t models.Table) ([]byte, error) {
	var src bytes.Buffer
	src.WriteString("// Package models contains code-generated table models for the project.\n")
	src.WriteString("// Each struct's fields are owned by the designer (the UML diagram); other\n")
	src.WriteString("// declarations and comments in these files are preserved across saves.\n")
	src.WriteString("package models\n\n")
	src.WriteString("import (\n")
	// Only pull in the widgets import when the struct actually emits a
	// widgets.Field[T] line — otherwise the resulting file is a compile
	// error ("imported and not used") on tables that haven't grown
	// fields yet in the UML designer.
	if tableHasEmittableFields(t) {
		fmt.Fprintf(&src, "\t%q\n", WidgetsImportPath)
	}
	fmt.Fprintf(&src, "\t%q\n", CoreImportPath)
	src.WriteString(")\n\n")

	src.WriteString(emitStructDecl(t))
	src.WriteString("\n")
	src.WriteString(emitChangeStruct(t))
	src.WriteString("\n")
	src.WriteString(emitPublishersBlock(t))

	if init := emitInitFunc(t); init != "" {
		src.WriteString("\n")
		src.WriteString(init)
		for _, s := range validSubscribers(t) {
			src.WriteString("\n")
			src.WriteString(emitHandlerStub(t, s))
		}
	}

	out, err := format.Source(src.Bytes())
	if err != nil {
		return src.Bytes(), fmt.Errorf("modelemit: gofmt fresh: %w", err)
	}
	return out, nil
}

// splice replaces each designer-owned block in oldSrc:
//   - the struct decl matching t.Name
//   - the <Type>Change struct
//   - the publisher var(...) block (matched by spec name)
//   - the init() function
//
// Handler stubs are emitted only for subscribers whose handler function
// doesn't already exist in the file. Everything else (user-written
// methods, package comments, additional types, user-added imports) is
// preserved verbatim.
func splice(t models.Table, oldSrc []byte) ([]byte, error) {
	// Verify oldSrc parses before mutating; per-helper splice steps each
	// re-parse because byte offsets shift after a replacement.
	if _, err := parser.ParseFile(token.NewFileSet(), "", oldSrc, parser.ParseComments); err != nil {
		return nil, fmt.Errorf("parse existing: %w", err)
	}

	spliced := append([]byte(nil), oldSrc...)

	// Replace or append the struct decl.
	spliced, err := replaceOrAppendDecl(spliced, t.Name, emitStructDecl(t), findStructDecl)
	if err != nil {
		return nil, err
	}

	// Change struct — designer-owned.
	spliced, err = replaceOrAppendDecl(spliced, changeStructName(t), emitChangeStruct(t), findStructDecl)
	if err != nil {
		return nil, err
	}

	// Publisher var block — matched by any of the three publisher names.
	spliced, err = replacePublisherBlock(spliced, t)
	if err != nil {
		return nil, err
	}

	// init() — replace, append, or remove based on whether t has subscribers.
	spliced, err = replaceOrRemoveInit(spliced, t)
	if err != nil {
		return nil, err
	}

	// Handler stubs — append only those whose function name isn't already
	// declared in the file.
	spliced, err = appendMissingHandlerStubs(spliced, t)
	if err != nil {
		return nil, err
	}

	// Widgets import is only needed when the struct still emits a
	// widgets.Field[T] line. When all fields have been removed from the
	// UML designer the import would otherwise sit unused and break the
	// build.
	var withImports []byte
	if tableHasEmittableFields(t) {
		withImports, err = ensureWidgetsImport(spliced)
	} else {
		withImports, err = removeNamedImport(spliced, WidgetsImportPath)
	}
	if err != nil {
		return nil, err
	}
	withImports, err = ensureCoreImport(withImports)
	if err != nil {
		return nil, err
	}

	out, err := format.Source(withImports)
	if err != nil {
		return withImports, fmt.Errorf("gofmt spliced: %w", err)
	}
	return out, nil
}

// replaceOrAppendDecl replaces the GenDecl matching name found via finder,
// or appends newDecl at the end of the file when none exists.
func replaceOrAppendDecl(
	src []byte, name, newDecl string,
	finder func(*ast.File, string) *ast.GenDecl,
) ([]byte, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", src, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("parse: %w", err)
	}
	decl := finder(file, name)
	if decl != nil {
		startPos := decl.Pos()
		if decl.Doc != nil {
			startPos = decl.Doc.Pos()
		}
		startOff := fset.Position(startPos).Offset
		endOff := fset.Position(decl.End()).Offset
		var buf bytes.Buffer
		buf.Write(src[:startOff])
		buf.WriteString(strings.TrimRight(newDecl, "\n"))
		buf.Write(src[endOff:])
		return buf.Bytes(), nil
	}
	out := append(append([]byte(nil), bytes.TrimRight(src, "\n")...), '\n', '\n')
	out = append(out, []byte(newDecl)...)
	return out, nil
}

// replacePublisherBlock finds the var(...) block declaring any of t's
// publisher names and replaces it with a freshly emitted block. Appends
// when absent.
func replacePublisherBlock(src []byte, t models.Table) ([]byte, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", src, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("parse for var block: %w", err)
	}
	ins, upd, del := publisherNames(t)
	pubNames := map[string]bool{ins: true, upd: true, del: true}
	for _, d := range file.Decls {
		gd, ok := d.(*ast.GenDecl)
		if !ok || gd.Tok != token.VAR {
			continue
		}
		match := false
		for _, spec := range gd.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for _, n := range vs.Names {
				if pubNames[n.Name] {
					match = true
					break
				}
			}
			if match {
				break
			}
		}
		if !match {
			continue
		}
		startPos := gd.Pos()
		if gd.Doc != nil {
			startPos = gd.Doc.Pos()
		}
		startOff := fset.Position(startPos).Offset
		endOff := fset.Position(gd.End()).Offset
		var buf bytes.Buffer
		buf.Write(src[:startOff])
		buf.WriteString(strings.TrimRight(emitPublishersBlock(t), "\n"))
		buf.Write(src[endOff:])
		return buf.Bytes(), nil
	}
	out := append(append([]byte(nil), bytes.TrimRight(src, "\n")...), '\n', '\n')
	out = append(out, []byte(emitPublishersBlock(t))...)
	return out, nil
}

// replaceOrRemoveInit replaces the existing init() function with a fresh
// emission. When t has no valid subscribers and an existing init() is
// present, the init() is removed entirely (subscribers are designer-owned).
// When t has subscribers and no init() exists, one is appended.
func replaceOrRemoveInit(src []byte, t models.Table) ([]byte, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", src, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("parse for init: %w", err)
	}
	decl := findFuncDeclByName(file, "init")
	newInit := emitInitFunc(t)

	if decl != nil {
		startPos := decl.Pos()
		if decl.Doc != nil {
			startPos = decl.Doc.Pos()
		}
		startOff := fset.Position(startPos).Offset
		endOff := fset.Position(decl.End()).Offset
		var buf bytes.Buffer
		buf.Write(src[:startOff])
		if newInit != "" {
			buf.WriteString(strings.TrimRight(newInit, "\n"))
		} else {
			// Strip the init() entirely. Trim any trailing blank line that
			// would otherwise be left dangling.
			tail := src[endOff:]
			tail = bytes.TrimLeft(tail, "\n")
			buf.Write(tail)
			return buf.Bytes(), nil
		}
		buf.Write(src[endOff:])
		return buf.Bytes(), nil
	}

	if newInit == "" {
		return src, nil
	}
	out := append(append([]byte(nil), bytes.TrimRight(src, "\n")...), '\n', '\n')
	out = append(out, []byte(newInit)...)
	return out, nil
}

// appendMissingHandlerStubs adds a handler stub for each subscriber whose
// function name isn't already declared in the file. Existing user-written
// handlers are never modified.
func appendMissingHandlerStubs(src []byte, t models.Table) ([]byte, error) {
	subs := validSubscribers(t)
	if len(subs) == 0 {
		return src, nil
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", src, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("parse for stubs: %w", err)
	}
	have := map[string]bool{}
	for _, d := range file.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || fn.Name == nil {
			continue
		}
		have[fn.Name.Name] = true
	}
	out := bytes.TrimRight(src, "\n")
	added := false
	for _, s := range subs {
		if have[s.Name] {
			continue
		}
		out = append(out, '\n', '\n')
		out = append(out, []byte(emitHandlerStub(t, s))...)
		added = true
	}
	if !added {
		return src, nil
	}
	return out, nil
}

// findFuncDeclByName returns the top-level FuncDecl with the given name
// (no receiver), or nil.
func findFuncDeclByName(file *ast.File, name string) *ast.FuncDecl {
	for _, d := range file.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || fn.Name == nil {
			continue
		}
		if fn.Name.Name == name {
			return fn
		}
	}
	return nil
}

// ensureCoreImport mirrors ensureWidgetsImport for the core package.
func ensureCoreImport(src []byte) ([]byte, error) {
	return ensureNamedImport(src, CoreImportPath)
}

// emitStructDecl returns the source text of t's struct decl (with doc
// comment, no trailing blank line). Field order matches t.Fields.
func emitStructDecl(t models.Table) string {
	var b strings.Builder
	fmt.Fprintf(&b, "// %s is the generated table model. Edit fields via the UML diagram —\n", t.Name)
	b.WriteString("// the struct's field list is owned by the designer and is overwritten on\n")
	b.WriteString("// every save. Methods, additional types, and other code in this file are\n")
	b.WriteString("// preserved across designer saves.\n")
	fmt.Fprintf(&b, "type %s struct {\n", t.Name)
	for _, f := range t.Fields {
		if !isValidIdent(f.Name) {
			continue
		}
		fieldType := strings.TrimSpace(f.Type)
		if fieldType == "" {
			fieldType = "string"
		}
		fmt.Fprintf(&b, "\t%s widgets.Field[%s] `%s`\n", f.Name, fieldType, fieldTags(f))
	}
	b.WriteString("}\n")
	return b.String()
}

// fieldTags assembles the struct-tag string for one field. `validate` is
// always emitted (even when empty) so existing files keep the same shape;
// the garnish-owned attributes (`enum`, `check`, `desc`) are appended only
// when they carry content.
func fieldTags(f models.TableField) string {
	var b strings.Builder
	fmt.Fprintf(&b, "validate:%q", f.Validators)
	if len(f.EnumValues) > 0 {
		fmt.Fprintf(&b, " enum:%q", strings.Join(f.EnumValues, ","))
	}
	if chk := strings.TrimSpace(f.Check); chk != "" {
		fmt.Fprintf(&b, " check:%q", chk)
	}
	if desc := strings.TrimSpace(f.Description); desc != "" {
		fmt.Fprintf(&b, " desc:%q", desc)
	}
	return b.String()
}

// findStructDecl returns the first top-level GenDecl whose first spec is
// a TypeSpec of struct kind matching name. Methods are FuncDecls and
// always skipped.
func findStructDecl(file *ast.File, name string) *ast.GenDecl {
	for _, d := range file.Decls {
		gd, ok := d.(*ast.GenDecl)
		if !ok || gd.Tok != token.TYPE || len(gd.Specs) == 0 {
			continue
		}
		ts, ok := gd.Specs[0].(*ast.TypeSpec)
		if !ok || ts.Name == nil || ts.Name.Name != name {
			continue
		}
		if _, ok := ts.Type.(*ast.StructType); !ok {
			continue
		}
		return gd
	}
	return nil
}

// ensureWidgetsImport adds WidgetsImportPath to src if it isn't already
// imported. Thin wrapper around ensureNamedImport.
func ensureWidgetsImport(src []byte) ([]byte, error) {
	return ensureNamedImport(src, WidgetsImportPath)
}

// tableHasEmittableFields reports whether emitStructDecl would write at
// least one `widgets.Field[T]` line for t. Used to decide whether the
// widgets import is needed — keeps modelemit's import set in sync with
// what the struct body actually contains, so removing the last field
// also removes the (now-unused) import.
func tableHasEmittableFields(t models.Table) bool {
	for _, f := range t.Fields {
		if isValidIdent(f.Name) {
			return true
		}
	}
	return false
}

// removeNamedImport drops importPath from src's import set if present
// and gofmts the result. No-op when the import isn't there. Mirrors
// ensureNamedImport's parse-and-patch shape so both directions stay
// reversible without touching unrelated imports.
func removeNamedImport(src []byte, importPath string) ([]byte, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", src, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("parse for import removal: %w", err)
	}
	for _, d := range file.Decls {
		gd, ok := d.(*ast.GenDecl)
		if !ok || gd.Tok != token.IMPORT {
			continue
		}
		for _, spec := range gd.Specs {
			imp, ok := spec.(*ast.ImportSpec)
			if !ok {
				continue
			}
			path, err := strconv.Unquote(imp.Path.Value)
			if err != nil || path != importPath {
				continue
			}
			// Strip the whole spec line. Position info ranges from spec.Pos
			// (or its doc comment) to end of line.
			startPos := imp.Pos()
			if imp.Doc != nil {
				startPos = imp.Doc.Pos()
			}
			startOff := fset.Position(startPos).Offset
			endOff := fset.Position(imp.End()).Offset
			// Extend to swallow the trailing newline and any leading
			// indentation on the spec's line so we don't leave a blank
			// hole inside the import block.
			for startOff > 0 && (src[startOff-1] == ' ' || src[startOff-1] == '\t') {
				startOff--
			}
			if endOff < len(src) && src[endOff] == '\n' {
				endOff++
			}
			var buf bytes.Buffer
			buf.Write(src[:startOff])
			buf.Write(src[endOff:])
			return format.Source(buf.Bytes())
		}
	}
	return src, nil
}

// ensureNamedImport adds importPath to src if it isn't already imported.
// Other imports (user-added) are left alone. Mirrors the approach in
// gowrite.ensureImports.
func ensureNamedImport(src []byte, importPath string) ([]byte, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", src, parser.ParseComments|parser.ImportsOnly)
	if err != nil {
		return nil, fmt.Errorf("parse for imports: %w", err)
	}
	for _, imp := range file.Imports {
		if path, err := strconv.Unquote(imp.Path.Value); err == nil && path == importPath {
			return src, nil
		}
	}
	if block := findImportBlock(file); block != nil {
		insertOff := fset.Position(block.End()).Offset - 1 // before ')'
		var buf bytes.Buffer
		buf.Write(src[:insertOff])
		fmt.Fprintf(&buf, "\t%q\n", importPath)
		buf.Write(src[insertOff:])
		return buf.Bytes(), nil
	}
	// Either no imports yet or only line-form. Insert a fresh block right
	// after the package clause.
	pkgEnd := fset.Position(file.Name.End()).Offset
	rest := src[pkgEnd:]
	nl := bytes.IndexByte(rest, '\n')
	if nl < 0 {
		nl = len(rest) - 1
	}
	insertOff := pkgEnd + nl + 1
	var buf bytes.Buffer
	buf.Write(src[:insertOff])
	fmt.Fprintf(&buf, "\nimport %q\n", importPath)
	buf.Write(src[insertOff:])
	return buf.Bytes(), nil
}

func findImportBlock(file *ast.File) *ast.GenDecl {
	for _, d := range file.Decls {
		gd, ok := d.(*ast.GenDecl)
		if !ok || gd.Tok != token.IMPORT {
			continue
		}
		if gd.Lparen != token.NoPos {
			return gd
		}
	}
	return nil
}

// writeAtomic writes data to path via a temp file + rename, so a partial
// write never leaves a corrupt model file behind.
func writeAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".modelemit-*")
	if err != nil {
		return fmt.Errorf("modelemit: tempfile: %w", err)
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpPath)
		return fmt.Errorf("modelemit: write %s: %w", path, err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("modelemit: close %s: %w", path, err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("modelemit: rename %s: %w", path, err)
	}
	return nil
}

// isValidIdent reports whether s is a valid Go identifier and starts with
// an uppercase letter (since model types are exported).
func isValidIdent(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if i == 0 {
			if !(r >= 'A' && r <= 'Z') {
				return false
			}
			continue
		}
		if !(r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')) {
			return false
		}
	}
	return true
}
