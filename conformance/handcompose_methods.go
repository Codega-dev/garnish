package conformance

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

// handComposeNoParamCalls are glimmer's child-list mutations that take no
// widget argument, so the parameter-type scan cannot see them. Every other
// attaching method is derived from glimmer's source: an exported method on a
// widget (or layout) whose parameters include a core.Widget or a slice/
// variadic of one, minus handComposeNonComposition below.
var handComposeNoParamCalls = map[string]bool{
	"ClearChildren":  true,
	"DetachChildren": true,
}

// handComposeNonComposition lists the methods that take a widget (or sound
// like child-list operations) but are not composition: they read, measure,
// wire or query an existing widget rather than mounting, replacing or
// removing a child. SetSource is the sanctioned data-row seam; pure setters
// that take no widget are already excluded by the parameter scan.
var handComposeNonComposition = map[string]string{
	"SetSource":          "stamps data rows through a source/template; the sanctioned data seam, not a child mount",
	"SetParent":          "sets a child's back-pointer; AddChild/InsertChild/SetChildren own parenting",
	"SetSelf":            "points a widget at its outer value; identity wiring, not a child slot",
	"SetFocus":           "moves dispatcher focus; does not attach a child",
	"SetSectionPriority": "reorders an existing toolbar section; does not mount or remove it",
	"AttachTo":           "wires a tooltip's hover/focus handlers to its anchor; no child slot",
	"BindContainer":      "tells a grid layout which container owns it; layout attachment, not a child",
	"AddReveal":          "adds a widget to a stage's second-paint list; annotation, not child composition",
	"RevealChild":        "scrolls or reveals an already-attached child; it does not attach one",
	"Showing":            "tells the router which app URL a page now shows; attaches nothing",
	"Measure":            "layout measurement over already-owned children",
	"Arrange":            "layout placement over already-owned children",
	"MinSize":            "layout minimum-size query over already-owned children",
	"Available":          "action registry scope query",
	"CaptureMouse":       "dispatcher pointer capture",
	"DispatchFrame":      "dispatcher frame dispatch",
	"Handle":             "action registry lookup",
	"HandleFallback":     "action registry fallback registration",
	"HandleKey":          "action registry key lookup",
	"Resolve":            "action registry lookup",
	"Run":                "action registry invocation",
	"Seal":               "action registry sealing",
	"HitTestAfter":       "overlay layer hit testing",
	"IsRegistered":       "overlay layer membership query",
	"Mark":               "badge layer annotation",
	"OnMouseDown":        "drag controller pointer handling",
	"OnMouseMove":        "drag controller pointer handling",
	"Open":               "opens a dialog anchored to a host; the host is not a child slot",
	"OpenIn":             "opens a dialog inside a host; does not add a child to the receiver",
	"OpenRef":            "opens a dialog anchored to a host; the host is not a child slot",
	"ShowAnchored":       "shows a menu anchored to a widget; the anchor is not a child",
	"ReleaseMouseFor":    "dispatcher pointer release",
	"RouteUndoKeys":      "editor key routing",
	"SimulateClick":      "dispatcher synthetic input",
	"SimulateKeyDown":    "dispatcher synthetic input",
	"SimulateMouseDown":  "dispatcher synthetic input",
	"SimulateMouseUp":    "dispatcher synthetic input",
	"TargetOf":           "router target lookup",
	"URLOf":              "router URL lookup",
	"TryStart":           "resize handle hit-test",
	"SetCellFor":         "sets a tree cell-renderer callback, not a child",
	"SetSessionFactory":  "sets a chat tab factory callback, not a child",
}

// handComposeCallsCache memoises the derived set per glimmer source root.
var handComposeCallsCache sync.Map // glimmerSrc -> map[string]bool

// handComposeCallsFromSource derives the child-attaching method names from
// glimmer's source at glimmerSrc. It walks the glimmer tree, parses every
// non-test .go file and keeps each exported method whose parameters include
// core.Widget (or a slice/variadic of it), plus the explicit parameterless
// child-list mutations, minus the non-composition list above. A new
// attaching method added to glimmer is therefore covered without editing
// garnish.
func handComposeCallsFromSource(glimmerSrc string) map[string]bool {
	if glimmerSrc == "" {
		return map[string]bool{}
	}
	if cached, ok := handComposeCallsCache.Load(glimmerSrc); ok {
		return cached.(map[string]bool)
	}
	calls := map[string]bool{}
	for name := range handComposeNoParamCalls {
		calls[name] = true
	}
	_ = filepath.WalkDir(glimmerSrc, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "vendor", "testdata", "node_modules", "cmd":
				return filepath.SkipDir
			}
			return nil
		}
		name := d.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return nil
		}
		coreLocals := map[string]bool{}
		inCore := f.Name.Name == "core"
		for _, imp := range f.Imports {
			p, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				continue
			}
			if p == "github.com/ricochet2200/glimmer/core" || strings.HasSuffix(p, "/glimmer/core") {
				local := "core"
				if imp.Name != nil {
					local = imp.Name.Name
				}
				coreLocals[local] = true
			}
		}
		for _, decl := range f.Decls {
			fd, ok := decl.(*ast.FuncDecl)
			if !ok || fd.Recv == nil || fd.Name == nil || !fd.Name.IsExported() {
				continue
			}
			n := fd.Name.Name
			if _, skip := handComposeNonComposition[n]; skip {
				continue
			}
			if handComposeNoParamCalls[n] || fd.Type.Params == nil || takesWidgetParam(fd.Type.Params, coreLocals, inCore) {
				calls[n] = true
			}
		}
		return nil
	})
	// A nil/empty source has no derived set; don't cache an accidental miss
	// against a path that may be created later (tests use temp dirs).
	if len(calls) > len(handComposeNoParamCalls) {
		handComposeCallsCache.Store(glimmerSrc, calls)
	}
	return calls
}

func takesWidgetParam(params *ast.FieldList, coreLocals map[string]bool, inCore bool) bool {
	for _, field := range params.List {
		if isWidgetParamType(field.Type, coreLocals, inCore) {
			return true
		}
	}
	return false
}

func isWidgetParamType(e ast.Expr, coreLocals map[string]bool, inCore bool) bool {
	switch t := e.(type) {
	case *ast.ParenExpr:
		return isWidgetParamType(t.X, coreLocals, inCore)
	case *ast.ArrayType:
		return t.Len == nil && isWidgetParamType(t.Elt, coreLocals, inCore)
	case *ast.Ellipsis:
		return isWidgetParamType(t.Elt, coreLocals, inCore)
	case *ast.Ident:
		return inCore && t.Name == "Widget"
	case *ast.SelectorExpr:
		id, ok := t.X.(*ast.Ident)
		return ok && coreLocals[id.Name] && t.Sel.Name == "Widget"
	}
	return false
}
