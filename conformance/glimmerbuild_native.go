//go:build !js

package conformance

import (
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/tools/go/packages"
)

type errString string

func (e errString) Error() string { return string(e) }

// discoverGlimmerWidgets type-checks the packages under root (one
// packages.Load per root, default build) and returns every named struct
// type declared in a non-test Go file whose value or pointer implements
// glimmer's core.Widget, along with whether it declares its own Build or
// Draw and whether that Build lives in a .glimmer.go of its own package.
// A package that fails to load fails the check: a type-check error is an
// error return, not silence. testdata directories are excluded by
// packages.Load's own file selection.
func discoverGlimmerWidgets(root string) ([]glimmerWidget, error) {
	var patterns []string
	for _, r := range glimmerBuildRoots {
		patterns = append(patterns, "./"+r+"/...")
	}
	pkgs, err := packages.Load(&packages.Config{
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedSyntax |
			packages.NeedTypes | packages.NeedTypesInfo | packages.NeedImports |
			packages.NeedDeps,
		Dir:        root,
		Tests:      false,
		BuildFlags: []string{"-tags=shots"},
	}, patterns...)
	if err != nil {
		return nil, err
	}
	for _, pkg := range pkgs {
		if len(pkg.Errors) > 0 {
			return nil, pkg.Errors[0]
		}
	}
	var widgetIface *types.Interface
	if t := composeWidgetType(pkgs); t != nil {
		if n, ok := t.(*types.Named); ok {
			widgetIface, _ = n.Underlying().(*types.Interface)
		} else {
			widgetIface, _ = t.(*types.Interface)
		}
	}
	if widgetIface == nil {
		return nil, errNoWidgetType
	}
	var out []glimmerWidget
	for _, pkg := range pkgs {
		if pkg.Types == nil || pkg.TypesInfo == nil {
			continue
		}
		// A declaration counts only when its file is a non-test .go file
		// of this package (packages.Load already excludes test files and
		// testdata from Syntax, but guard anyway).
		declared := map[string]bool{}
		for _, name := range pkg.Types.Scope().Names() {
			obj := pkg.Types.Scope().Lookup(name)
			named, ok := obj.(*types.TypeName)
			if !ok || named.IsAlias() {
				continue
			}
			st, ok := named.Type().(*types.Named)
			if !ok || st.Obj() != named {
				continue
			}
			if _, isStruct := st.Underlying().(*types.Struct); !isStruct {
				continue
			}
			// Value or pointer implements core.Widget?
			if !types.Implements(st, widgetIface) && !types.Implements(types.NewPointer(st), widgetIface) {
				continue
			}
			// Find the declaration position via the type's defining file:
			// use the AST to locate the GenDecl for this name.
			file, line, found := typeDeclPosition(pkg, name)
			if !found {
				continue
			}
			if strings.HasSuffix(file, "_test.go") {
				continue
			}
			if declared[file+":"+name] {
				continue
			}
			declared[file+":"+name] = true
			// Own Build / Draw: methods declared on this type, not inherited.
			hasBuild, buildGlimmer, hasDraw := ownMethods(pkg, st)
			_ = hasBuild
			out = append(out, glimmerWidget{
				Qualified:      pkg.PkgPath + "." + name,
				File:           relToRoot(root, file),
				Line:           line,
				HasOwnBuild:    hasBuild,
				BuildInGlimmer: buildGlimmer,
				HasOwnDraw:     hasDraw,
			})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Qualified != out[j].Qualified {
			return out[i].Qualified < out[j].Qualified
		}
		return out[i].File < out[j].File
	})
	return out, nil
}

var errNoWidgetType = errString("glimmer core.Widget type not found among loaded packages")

// typeDeclPosition returns the absolute file and line of the type
// declaration for name in pkg's syntax, using the package's file set.
func typeDeclPosition(pkg *packages.Package, name string) (string, int, bool) {
	for _, f := range pkg.Syntax {
		for _, d := range f.Decls {
			gd, ok := d.(*ast.GenDecl)
			if !ok || gd.Tok != token.TYPE {
				continue
			}
			for _, spec := range gd.Specs {
				ts, ok := spec.(*ast.TypeSpec)
				if !ok || ts.Name.Name != name {
					continue
				}
				pos := pkg.Fset.Position(ts.Pos())
				return normalizeComposePath(pos.Filename), pos.Line, true
			}
		}
	}
	return "", 0, false
}

// ownMethods reports whether st declares its own Build and Draw methods
// (methods whose receiver is exactly st or *st, not inherited through an
// embedded field) and whether the own Build is declared in a .glimmer.go
// file of st's own package. The declaring file is found by scanning the
// package's syntax for a FuncDecl with that receiver and name.
func ownMethods(pkg *packages.Package, st *types.Named) (hasBuild, buildGlimmer, hasDraw bool) {
	for _, f := range pkg.Syntax {
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Recv == nil || len(fd.Recv.List) == 0 {
				continue
			}
			recvType := fd.Recv.List[0].Type
			if !isReceiverOf(recvType, st) {
				continue
			}
			switch fd.Name.Name {
			case "Build":
				hasBuild = true
				pos := pkg.Fset.Position(fd.Pos())
				if strings.HasSuffix(pos.Filename, ".glimmer.go") {
					buildGlimmer = true
				}
			case "Draw":
				hasDraw = true
			}
		}
	}
	return hasBuild, buildGlimmer, hasDraw
}

// isReceiverOf reports whether an AST receiver expression names st or *st
// in the package's scope (the receiver is a plain Ident or StarExpr of one).
func isReceiverOf(expr ast.Expr, st *types.Named) bool {
	switch t := expr.(type) {
	case *ast.Ident:
		return t.Name == st.Obj().Name()
	case *ast.StarExpr:
		ident, ok := t.X.(*ast.Ident)
		return ok && ident.Name == st.Obj().Name()
	}
	return false
}

// relToRoot converts an absolute path to a repo-relative slash path under
// root; when the path is not under root it returns the cleaned absolute form.
func relToRoot(root, abs string) string {
	if rel, err := filepath.Rel(root, abs); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return filepath.ToSlash(rel)
	}
	return filepath.ToSlash(filepath.Clean(abs))
}
