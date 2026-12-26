//go:build !js

package conformance

import (
	"crypto/sha256"
	"encoding/hex"
	"go/ast"
	"go/types"
	"os"
	"path/filepath"
	"sort"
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
// The cache is keyed by the sorted module dirs, the sorted call names and
// a fingerprint of the content of every non-test .go file directly in
// those dirs, so a call with a changed key resolves again instead of
// reusing stale line numbers. Only the latest key's result is cached.
// Concurrent callers with the same key share one in-flight resolution.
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
	mu        sync.Mutex
	key       string
	nonWidget map[string]map[int]bool
	// inflight is closed when the current resolution completes; waiters
	// block on it while holding no lock. inflightKey is the key being
	// resolved. resolver is nil for the process-wide cache, which uses
	// resolveComposeReceiverTypes; tests set a per-instance resolver.
	inflight    chan struct{}
	inflightKey string
	resolver    func(dirs []string, calls map[string]bool) map[string]map[int]bool
}

// lookup resolves the receiver types of the composition calls under dirs
// for the given call set, reusing the cached map when the content key is
// unchanged. It reports whether at least one dir was inside a Go module.
// Directories outside a Go module can never be type-checked and are
// dropped first: when every dir is dropped, lookup returns (nil, false)
// without touching the cache. When the resolver returns nil, lookup
// returns nil and nothing is cached, so every call site stays flagged.
// Load errors are ignored: the files of a package that failed to load stay
// flagged.
func (c *composeReceiverTypes) lookup(dirs []string, calls map[string]bool) (map[string]map[int]bool, bool) {
	seen := map[string]bool{}
	var moduleDirs []string
	for _, dir := range dirs {
		dir = normalizeComposePath(dir)
		if seen[dir] || composeModuleRoot(dir) == "" {
			continue
		}
		seen[dir] = true
		moduleDirs = append(moduleDirs, dir)
	}
	if len(moduleDirs) == 0 {
		return nil, false
	}
	sort.Strings(moduleDirs)
	key := composeCacheKey(moduleDirs, calls)
	resolver := c.resolver
	if resolver == nil {
		resolver = resolveComposeReceiverTypes
	}
	for {
		c.mu.Lock()
		if c.key == key {
			result := c.nonWidget
			c.mu.Unlock()
			return result, true
		}
		if c.inflight != nil && c.inflightKey == key {
			wait := c.inflight
			c.mu.Unlock()
			<-wait
			continue
		}
		if c.inflight != nil {
			// A different key is resolving; wait for it, then re-check
			// under the new cache state (our key may now be cached, or
			// we become the resolver).
			wait := c.inflight
			c.mu.Unlock()
			<-wait
			continue
		}
		// Become the resolver for this key.
		done := make(chan struct{})
		c.inflight = done
		c.inflightKey = key
		c.mu.Unlock()
		result := resolver(moduleDirs, calls)
		c.mu.Lock()
		if result != nil {
			c.key = key
			c.nonWidget = result
		} else {
			c.key = ""
			c.nonWidget = nil
		}
		c.inflight = nil
		close(done)
		c.mu.Unlock()
		return result, true
	}
}

// composeCacheKey builds the cache key for moduleDirs and calls: the
// sorted dirs, the sorted names for which calls is true, and a SHA-256
// fingerprint of every regular non-test .go file directly in each dir,
// hashed from its path and full content bytes so a one-byte change (even
// at the same size and mtime) changes the key.
func composeCacheKey(moduleDirs []string, calls map[string]bool) string {
	h := sha256.New()
	for _, dir := range moduleDirs {
		h.Write([]byte(dir))
		h.Write([]byte{0})
	}
	var names []string
	for name, ok := range calls {
		if ok {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		h.Write([]byte(name))
		h.Write([]byte{0})
	}
	for _, dir := range moduleDirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		var files []string
		for _, entry := range entries {
			name := entry.Name()
			if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			if info, err := entry.Info(); err != nil || !info.Mode().IsRegular() {
				continue
			}
			files = append(files, name)
		}
		sort.Strings(files)
		for _, name := range files {
			path := filepath.Join(dir, name)
			data, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			h.Write([]byte(path))
			h.Write([]byte{0})
			h.Write(data)
			h.Write([]byte{0})
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

// handComposeNonWidget returns the composition call sites under dirs whose
// receiver type-checked as something other than a glimmer core.Widget (a
// model edit, not widget composition), using the content-keyed cache: the
// resolved map is reused only while the scanned dirs, the call set and
// the non-test .go file contents are unchanged, and resolved again when
// any of them changes. A nil result means nothing was recorded: every
// call stays flagged. When no dir is inside a Go module, lookup drops the
// whole set and this returns nil without touching the cache.
func handComposeNonWidget(dirs []string, calls map[string]bool) map[string]map[int]bool {
	result, ok := handComposeTypes.lookup(dirs, calls)
	if !ok {
		return nil
	}
	return result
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
