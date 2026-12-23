// genthemefields reads glimmer's theme.Tokens, render.Style and theme.Theme
// Go types with go/packages and generates the two files theme decoding and
// token listing are driven from:
//
//   - app/themeconfig/fields_gen.go: a typed decoder for every struct a theme
//     file can contain, and the dotted-path resolver for *render.Style
//     pointers inside theme.Theme (arrays with [N] included).
//   - app/themefields/fields_gen.go: the fields of theme.Tokens in declaration
//     order, with their kind (colour, int, float, shape) and typed readers.
//
// Run via go:generate beside each output, or directly from the repository root:
//
//	go run ./cmd/genthemefields
//
// **invariant:** the generated files cover every exported field of
// theme.Tokens, render.Style and theme.Theme; a missing field fails the drift
// test until the generator is rerun.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"go/format"
	"go/types"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/tools/go/packages"
)

const (
	themePkgPath  = "github.com/ricochet2200/glimmer/theme"
	renderPkgPath = "github.com/ricochet2200/glimmer/render"
	colorPkgPath  = "image/color"
)

func main() {
	themeConfigOut := flag.String("themeconfig-out", "app/themeconfig/fields_gen.go", "output file for the themeconfig decoder")
	themeFieldsOut := flag.String("themefields-out", "app/themefields/fields_gen.go", "output file for the themefields token list")
	flag.Parse()

	cfg := &packages.Config{
		Mode: packages.NeedName | packages.NeedTypes | packages.NeedTypesInfo |
			packages.NeedDeps | packages.NeedImports | packages.NeedSyntax,
	}
	loaded, err := packages.Load(cfg, themePkgPath, renderPkgPath)
	if err != nil {
		log.Fatalf("packages.Load: %v", err)
	}
	if packages.PrintErrors(loaded) > 0 {
		log.Fatal("package load errors")
	}
	byPath := map[string]*packages.Package{}
	for _, p := range loaded {
		byPath[p.PkgPath] = p
	}
	themePkg := byPath[themePkgPath]
	renderPkg := byPath[renderPkgPath]
	if themePkg == nil {
		log.Fatalf("could not load %s", themePkgPath)
	}
	if renderPkg == nil {
		log.Fatalf("could not load %s", renderPkgPath)
	}

	tokensNamed := lookupNamedStruct(themePkg, "Tokens")
	if tokensNamed == nil {
		log.Fatalf("%s.Tokens not found", themePkgPath)
	}
	styleNamed := lookupNamedStruct(renderPkg, "Style")
	if styleNamed == nil {
		log.Fatalf("%s.Style not found", renderPkgPath)
	}
	themeNamed := lookupNamedStruct(themePkg, "Theme")
	if themeNamed == nil {
		log.Fatalf("%s.Theme not found", themePkgPath)
	}

	writeGenerated(*themeConfigOut, generateThemeConfig(tokensNamed, styleNamed, themeNamed))
	writeGenerated(*themeFieldsOut, generateThemeFields(themePkg, renderPkg))
}

func writeGenerated(path string, src []byte) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		log.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, src, 0o644); err != nil {
		log.Fatalf("write %s: %v", path, err)
	}
}

func lookupNamedStruct(p *packages.Package, name string) *types.Named {
	obj := p.Types.Scope().Lookup(name)
	if obj == nil {
		return nil
	}
	tn, ok := obj.(*types.TypeName)
	if !ok {
		return nil
	}
	named, ok := types.Unalias(tn.Type()).(*types.Named)
	if !ok {
		return nil
	}
	if _, ok := named.Underlying().(*types.Struct); !ok {
		return nil
	}
	return named
}

// importSet records packages referenced by generated type strings. The
// qualifier is handed to types.TypeString, so the emitted file imports exactly
// the packages its signatures name.
type importSet struct {
	pkgs map[string]string // import path -> package name
}

func newImportSet() *importSet {
	return &importSet{pkgs: map[string]string{}}
}

func (im *importSet) add(p *types.Package) {
	if p == nil {
		return
	}
	im.pkgs[p.Path()] = p.Name()
}

func (im *importSet) qualifier(p *types.Package) string {
	if p == nil {
		return ""
	}
	im.add(p)
	return p.Name()
}

func (im *importSet) typeString(t types.Type) string {
	return types.TypeString(t, im.qualifier)
}

func (im *importSet) ensure(paths ...string) {
	for _, path := range paths {
		if _, ok := im.pkgs[path]; !ok {
			im.pkgs[path] = path[strings.LastIndex(path, "/")+1:]
		}
	}
}

func (im *importSet) format() string {
	paths := make([]string, 0, len(im.pkgs))
	for path := range im.pkgs {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	var b strings.Builder
	b.WriteString("import (\n")
	for _, path := range paths {
		name := im.pkgs[path]
		base := path[strings.LastIndex(path, "/")+1:]
		if name != "" && name != base {
			fmt.Fprintf(&b, "\t%s %q\n", name, path)
		} else {
			fmt.Fprintf(&b, "\t%q\n", path)
		}
	}
	b.WriteString(")\n")
	return b.String()
}

func isNamedType(t types.Type, pkgPath, name string) bool {
	n, ok := types.Unalias(t).(*types.Named)
	if !ok {
		return false
	}
	obj := n.Obj()
	if obj == nil || obj.Name() != name {
		return false
	}
	p := obj.Pkg()
	return p != nil && p.Path() == pkgPath
}

func isRGBA(t types.Type) bool {
	return isNamedType(t, colorPkgPath, "RGBA")
}

func isStylePtr(t types.Type) bool {
	ptr, ok := types.Unalias(t).(*types.Pointer)
	if !ok {
		return false
	}
	return isNamedType(ptr.Elem(), renderPkgPath, "Style")
}

func namedStructOf(t types.Type) *types.Named {
	n, ok := types.Unalias(t).(*types.Named)
	if !ok {
		return nil
	}
	if _, ok := n.Underlying().(*types.Struct); !ok {
		return nil
	}
	return n
}

func typeKey(t types.Type) string {
	return types.TypeString(t, func(p *types.Package) string { return p.Path() })
}

func exportName(s string) string {
	if s == "" {
		return s
	}
	r, size := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[size:]
}

func typeSuffix(t types.Type) string {
	switch tt := t.(type) {
	case *types.Alias:
		if tt.Obj().Pkg() == nil {
			return exportName(tt.Obj().Name())
		}
		return exportName(tt.Obj().Pkg().Name()) + tt.Obj().Name()
	case *types.Named:
		if tt.Obj().Pkg() == nil {
			return exportName(tt.Obj().Name())
		}
		return exportName(tt.Obj().Pkg().Name()) + tt.Obj().Name()
	case *types.Basic:
		return exportName(tt.Name())
	case *types.Pointer:
		return "Ptr" + typeSuffix(tt.Elem())
	case *types.Slice:
		return "Slice" + typeSuffix(tt.Elem())
	case *types.Array:
		return fmt.Sprintf("Array%s%d", typeSuffix(tt.Elem()), tt.Len())
	case *types.Interface:
		return "Interface"
	default:
		return "Value"
	}
}

// unsupportedKind returns the reflect.Kind-style name the old reflection
// decoder reported for a type it could not decode, and whether the type is
// unsupported.
func unsupportedKind(t types.Type) (string, bool) {
	switch u := types.Unalias(t).Underlying().(type) {
	case *types.Interface:
		return "interface", true
	case *types.Map:
		return "map", true
	case *types.Chan:
		return "chan", true
	case *types.Signature:
		return "func", true
	case *types.Basic:
		switch u.Kind() {
		case types.Int, types.Int8, types.Int16, types.Int32, types.Int64,
			types.Uint, types.Uint8, types.Uint16, types.Uint32, types.Uint64,
			types.Float32, types.Float64, types.String, types.Bool:
			return "", false
		default:
			return u.Name(), true
		}
	case *types.Struct, *types.Pointer, *types.Slice, *types.Array:
		return "", false
	default:
		return u.String(), true
	}
}

func formatSource(pkg, header string, body []byte, im *importSet) []byte {
	var full bytes.Buffer
	full.WriteString(header)
	full.WriteString("\n\npackage ")
	full.WriteString(pkg)
	full.WriteString("\n\n")
	full.WriteString(im.format())
	full.WriteString("\n")
	full.Write(body)
	formatted, err := format.Source(full.Bytes())
	if err != nil {
		log.Fatalf("format generated source: %v\n--- source ---\n%s", err, full.String())
	}
	return formatted
}
