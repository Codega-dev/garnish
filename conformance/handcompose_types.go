//go:build !js

package conformance

import (
	"go/ast"
	"go/types"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"golang.org/x/tools/go/packages"
)

// composeReceiverTypes caches, per source file, the lines whose
// composition call (AddChild / InsertChild / RemoveChild) has a receiver
// whose type resolved and is known not to implement glimmer's core.Widget:
// a call on a models.Document is a model edit, not widget composition, and
// CheckHandCompose does not report it. Keyed by the file's absolute path,
// then by line.
//
// The resolver runs the `go` command through golang.org/x/tools/go/packages,
// which a browser has no `go` command for — so this file is compiled out of
// the browser build behind `!js` (like app/models/variantio/check_native.go),
// and conformance/handcompose_types_js.go stubs the lookup as always empty
// there: every call stays flagged, the rule's safe direction.
//
// **invariant:** a call is recorded non-widget only when its receiver's
// type resolved without error and does not implement core.Widget; any
// doubt leaves it flagged.
type composeReceiverTypes struct {
	once      sync.Once
	nonWidget map[string]map[int]bool
}

// load resolves the receiver types of the composition calls under dirs,
// once per process: the first non-empty set of directories is resolved and
// later calls reuse its result. It reports whether at least one dir was
// inside a Go module. Directories outside a Go module can never be
// type-checked and are dropped before the once: when every dir is dropped,
// load returns false without consuming the once, without touching the
// cache and without recording anything, and the caller returns nil — an
// unresolvable set (a fixture temp dir) neither consumes the once nor is
// recorded, and its files stay flagged. Load errors are ignored: the files
// of a package that failed to load stay flagged.
func (c *composeReceiverTypes) load(dirs []string, calls map[string]bool) bool {
	var moduleDirs []string
	for _, dir := range dirs {
		dir = normalizeComposePath(dir)
		if composeModuleRoot(dir) != "" {
			moduleDirs = append(moduleDirs, dir)
		}
	}
	if len(moduleDirs) == 0 {
		return false
	}
	c.once.Do(func() {
		if resolved := resolveComposeReceiverTypes(moduleDirs, calls); resolved != nil {
			c.nonWidget = resolved
		}
	})
	return true
}

// handComposeNonWidget returns the composition call sites under dirs whose
// receiver type-checked as something other than a glimmer core.Widget (a
// model edit, not widget composition), resolving them once per process.
// A nil result means nothing was recorded: every call stays flagged. When
// no dir is inside a Go module, load drops the whole set and this returns
// nil without touching the cache — the cache may then be written
// concurrently by a real-tree load, and reading it on that path would be a
// data race. When at least one dir is in a module, the nonWidget field is
// read only after once.Do has returned.
func handComposeNonWidget(dirs []string, calls map[string]bool) map[string]map[int]bool {
	if !handComposeTypes.load(dirs, calls) {
		return nil
	}
	return handComposeTypes.nonWidget
}

// handComposeTypes is the process-wide receiver-type cache CheckHandCompose
// consults before walking.
var handComposeTypes composeReceiverTypes

// resolveComposeReceiverTypes type-checks the packages under dirs — one
// packages.Load rooted at the module root of dirs[0], each dir as a
// "./rel" pattern — and returns the composition call sites (AddChild /
// InsertChild / RemoveChild on a selector) whose receiver's type resolved
// and is known not to implement glimmer's core.Widget, neither the type
// nor a pointer to it. An interface-typed receiver stays flagged: its
// dynamic value is unknown and may be a widget (a narrow slot interface
// such as interface{ AddChild(core.Widget) } is satisfied by widgets), so
// only a resolved concrete type is known not to be one. Load errors are
// ignored: the files of a package that failed to load stay flagged.
func resolveComposeReceiverTypes(dirs []string, calls map[string]bool) map[string]map[int]bool {
	root := composeModuleRoot(dirs[0])
	if root == "" {
		return nil
	}
	var patterns []string
	for _, dir := range dirs {
		rel, err := filepath.Rel(root, dir)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue // not under dirs[0]'s module: cannot be patterned
		}
		if rel == "." {
			patterns = append(patterns, "./...")
			continue
		}
		patterns = append(patterns, "./"+filepath.ToSlash(rel))
	}
	if len(patterns) == 0 {
		return nil
	}
	pkgs, err := packages.Load(&packages.Config{
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedSyntax |
			packages.NeedTypes | packages.NeedTypesInfo | packages.NeedImports,
		Dir:        root,
		Tests:      false,
		BuildFlags: []string{"-tags=shots"},
	}, patterns...)
	if err != nil {
		return nil
	}
	widget := composeWidgetType(pkgs)
	if widget == nil {
		return nil
	}
	out := map[string]map[int]bool{}
	for _, pkg := range pkgs {
		if pkg.TypesInfo == nil {
			continue
		}
		for _, file := range pkg.Syntax {
			ast.Inspect(file, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || !calls[sel.Sel.Name] {
					return true
				}
				name := sel.Sel.Name
				// Resolve the selected method to its signature: an attaching
				// method's parameters include core.Widget (or a slice of it);
				// a same-named method on another receiver (time.Time.Add,
				// FileExplorer.SetRoot(string), Button.SetActions(reg)) is not
				// composition and must not be reported. When the selection
				// cannot be resolved, keep the call flagged (safe direction).
				var fn *types.Func
				if selection, ok := pkg.TypesInfo.Selections[sel]; ok {
					fn, _ = selection.Obj().(*types.Func)
				} else if obj, ok := pkg.TypesInfo.Uses[sel.Sel]; ok {
					fn, _ = obj.(*types.Func)
				}
				if fn == nil {
					return true
				}
				if composeMethodSignature(fn, name, widget) {
					return true
				}
				pos := pkg.Fset.Position(sel.Sel.Pos())
				key := normalizeComposePath(pos.Filename)
				if out[key] == nil {
					out[key] = map[int]bool{}
				}
				out[key][pos.Line] = true
				return true
			})
		}
	}
	return out
}

// composeMethodSignature reports whether fn's parameters include glimmer's
// core.Widget (or a slice/variadic of it), which is what makes a same-named
// method a child-attaching call. ClearChildren/DetachChildren take no widget
// and are accepted by name.
func composeMethodSignature(fn *types.Func, name string, widget types.Type) bool {
	if handComposeNoParamCalls[name] {
		return true
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok {
		return false
	}
	for i := 0; i < sig.Params().Len(); i++ {
		t := sig.Params().At(i).Type()
		if types.Identical(t, widget) {
			return true
		}
		if sl, ok := t.(*types.Slice); ok && types.Identical(sl.Elem(), widget) {
			return true
		}
	}
	return false
}

// composeWidgetType finds glimmer's core.Widget type among the loaded
// packages' type graphs, searching recursively through pkg.Types.Imports().
func composeWidgetType(pkgs []*packages.Package) types.Type {
	var find func(pkg *types.Package, seen map[string]bool) types.Type
	find = func(pkg *types.Package, seen map[string]bool) types.Type {
		if pkg == nil {
			return nil
		}
		path := pkg.Path()
		if seen[path] {
			return nil
		}
		seen[path] = true
		if path == "github.com/ricochet2200/glimmer/core" {
			obj := pkg.Scope().Lookup("Widget")
			if obj == nil {
				return nil
			}
			return obj.Type()
		}
		for _, imp := range pkg.Imports() {
			if found := find(imp, seen); found != nil {
				return found
			}
		}
		return nil
	}
	for _, pkg := range pkgs {
		if pkg.Types == nil {
			continue
		}
		if found := find(pkg.Types, map[string]bool{}); found != nil {
			return found
		}
	}
	return nil
}

// normalizeComposePath returns the one form both sides of the nonWidget
// lookup use: a cleaned, absolute, symlink-resolved path. The resolver keys
// by packages' pos.Filename (absolute, from the module root) while
// CheckHandCompose looks up parsedFile.Abs, the WalkDir path built from
// cfg.Roots — a relative or ".."-carrying garnishRoot makes those differ, so
// a recorded non-widget call (Notice.SetBody(string)) stayed flagged. EvalSymlinks
// also folds a root reached through a symlink. A path that cannot be made
// absolute or resolved falls back to its cleaned form.
func normalizeComposePath(p string) string {
	if !filepath.IsAbs(p) {
		if abs, err := filepath.Abs(p); err == nil {
			p = abs
		}
	}
	if resolved, err := filepath.EvalSymlinks(p); err == nil {
		p = resolved
	}
	return filepath.Clean(p)
}

// composeModuleRoot walks up from dir to the go.mod that roots its module,
// returning "" when there is none.
func composeModuleRoot(dir string) string {
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}
