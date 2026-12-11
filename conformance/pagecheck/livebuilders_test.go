package pagecheck

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
)

// TestPanelBuildersBuildHeadless checks every bind panel constructor in
// panelBuilders builds headless with a zero BindEnv and lays out.
func TestPanelBuildersBuildHeadless(t *testing.T) {
	names := make([]string, 0, len(panelBuilders))
	for name := range panelBuilders {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		build := panelBuilders[name]
		var w core.Widget
		if !guard(func() { w = build() }) {
			t.Errorf("%s: constructor panics headless", name)
			continue
		}
		if w == nil {
			t.Errorf("%s: constructor returns nil", name)
			continue
		}
		ok := guard(func() { _ = CheckWidget(w, "x", DefaultPageW, DefaultPageH) })
		unmount(w)
		if !ok {
			t.Errorf("%s: CheckWidget panics", name)
		}
	}

	bindCtors := map[string]bool{}
	matches, err := filepath.Glob("../../cards/*.go")
	if err != nil {
		t.Fatalf("glob cards: %v", err)
	}
	for _, path := range matches {
		src, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, src, parser.SkipObjectResolution)
		if err != nil {
			continue
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Name == nil || !strings.HasPrefix(fn.Name.Name, "New") || fn.Recv != nil {
				continue
			}
			if fn.Type == nil || fn.Type.Params == nil || len(fn.Type.Params.List) != 1 {
				continue
			}
			field := fn.Type.Params.List[0]
			isBindEnv := false
			switch typ := field.Type.(type) {
			case *ast.Ident:
				isBindEnv = typ.Name == "BindEnv"
			case *ast.SelectorExpr:
				isBindEnv = typ.Sel != nil && typ.Sel.Name == "BindEnv"
			}
			if isBindEnv {
				bindCtors[fn.Name.Name] = true
			}
		}
	}

	glimmerFiles, err := filepath.Glob("../../cards/*.glimmer.go")
	if err != nil {
		t.Fatalf("glob cards glimmer: %v", err)
	}
	for _, path := range glimmerFiles {
		src, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, src, parser.SkipObjectResolution)
		if err != nil {
			continue
		}
		recv := models.OwnBuildReceiver(file)
		if recv == "" || !strings.HasSuffix(recv, "Panel") {
			continue
		}
		if !bindCtors["New"+recv] {
			continue
		}
		if _, ok := panelBuilders[recv]; !ok {
			t.Errorf("%s: Build receiver %s has a New%s(env BindEnv) constructor but is missing from panelBuilders", filepath.Base(path), recv, recv)
		}
	}
}
