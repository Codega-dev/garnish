package servedpage

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"strings"

	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// page is a page's file, read.
type page struct {
	root     *core.BaseWidget
	made     map[string]catalog.Widget // what the widgets in it are, by id
	declared map[string]bool           // the ids in the source, also of what was not made
	bindings Bindings
	gaps     []string

	words *Vocabulary
	body  []ast.Stmt        // of Build
	names map[string]string // the variable of a widget, by its id
	cards map[string]string // the card that a widget lies in, by its id
}

// read builds the widgets that source declares. What the vocabulary does not have, or
// what is no declaration, is left out and noted in gaps.
//
// **On error:** source is no Go file with a Build method, its Bindings are not JSON, or
// two widgets have one id, which would have a binding fill the wrong one.
func read(id, source string, words *Vocabulary) (*page, error) {
	f, err := parser.ParseFile(token.NewFileSet(), id+".glimmer.go", source, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	p := &page{root: core.NewBaseWidget(id), made: map[string]catalog.Widget{}, declared: map[string]bool{},
		words: words, names: map[string]string{}, cards: map[string]string{}}
	p.root.SetLayout(layout.NewVerticalLayout(0)) // for a Build that sets none
	if p.bindings, err = parseBindings(f); err != nil {
		return nil, err
	}
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "Build" || fn.Body == nil || fn.Recv == nil || len(fn.Recv.List) != 1 || len(fn.Recv.List[0].Names) != 1 {
			continue
		}
		p.body = fn.Body.List
		b := builder{page: p, vars: map[string]core.Widget{fn.Recv.List[0].Names[0].Name: p.root}}
		for _, stmt := range fn.Body.List {
			b.statement(stmt)
		}
		return p, b.err
	}
	return nil, errors.New("no Build method")
}

// builder carries out the statements of a Build method.
type builder struct {
	*page
	vars map[string]core.Widget // nil for one that could not be made
	err  error
}

func (b *builder) gap(format string, args ...any) { b.page.gap(fmt.Sprintf(format, args...)) }

func (b *builder) statement(stmt ast.Stmt) {
	switch s := stmt.(type) {
	case *ast.AssignStmt:
		if len(s.Lhs) != 1 || len(s.Rhs) != 1 {
			b.gap("a statement with several values")
			return
		}
		if s.Tok == token.DEFINE {
			if name, ok := s.Lhs[0].(*ast.Ident); ok {
				w := b.construct(s.Rhs[0])
				if b.vars[name.Name] = w; w != nil {
					b.names[w.ID()] = name.Name
				}
			}
			return
		}
		if sel, ok := s.Lhs[0].(*ast.SelectorExpr); ok {
			if w := b.widget(sel.X); w != nil {
				b.set(w, sel.Sel.Name, s.Rhs[0])
			}
		}
	case *ast.ExprStmt:
		if call, ok := s.X.(*ast.CallExpr); ok {
			b.call(call)
		}
	default:
		b.gap("a %T in Build", stmt)
	}
}

// widget is the widget a variable has, nil when it could not be made, which is noted
// already.
func (b *builder) widget(e ast.Expr) core.Widget {
	name, ok := e.(*ast.Ident)
	if !ok {
		return nil
	}
	return b.vars[name.Name]
}

// construct makes the widget of a constructor's call.
func (b *builder) construct(e ast.Expr) core.Widget {
	call, ok := e.(*ast.CallExpr)
	if !ok || len(call.Args) == 0 {
		b.gap("a variable that is no widget")
		return nil
	}
	name := dotted(call.Fun)
	id, ok := b.value(call.Args[0]).(string)
	if !ok || id == "" {
		b.gap("%s without an id", name)
		return nil
	}
	if b.declared[id] || id == b.root.ID() {
		b.err = fmt.Errorf("two widgets have the id %q", id)
		return nil
	}
	b.declared[id] = true
	def, ok := b.words.widgets[name]
	if !ok {
		b.gap("%s: this application has no %s", id, name)
		return nil
	}
	make := def.New
	if own := constructors[name]; own != nil {
		make = own
	}
	w := make(id)
	b.made[id] = def
	for i, arg := range call.Args[1:] {
		if fields := constructorFields[name]; i < len(fields) {
			field := fields[i]
			if _, ok := b.property(id, field); !ok && i == 0 && len(def.Inputs) > 0 {
				field = def.Inputs[0].Property // a chip's text is its Label there
			}
			b.set(w, field, arg)
		} else if none, ok := arg.(*ast.Ident); !ok || none.Name != "nil" { // an Editor's flavor: its variant says which
			b.gap("%s: argument %d of %s", id, i+2, name)
		}
	}
	return w
}

// set gives a property of the catalog the value of e.
func (b *builder) set(w core.Widget, property string, e ast.Expr) {
	spec, ok := b.property(w.ID(), property)
	if !ok {
		b.gap("%s: no property %s", w.ID(), property)
		return
	}
	v := b.value(e)
	if v == nil {
		b.gap("%s: the value of %s", w.ID(), property)
		return
	}
	if !assign(spec, w, v) {
		b.gap("%s: %s takes no %v", w.ID(), property, v)
	}
}

// property is a property of the widget id: its own, or one that every widget has.
func (p *page) property(id, name string) (catalog.FieldSpec, bool) {
	if spec, ok := p.made[id].LookupField(name); ok {
		return spec, true
	}
	for _, spec := range catalog.CommonFields() {
		if spec.Name == name {
			return spec, true
		}
	}
	base, _ := catalog.Get("BaseWidget")
	return base.LookupField(name)
}

// assign sets a property, and reports whether it took the value. A literal in a file
// has not always the property's own type: a whole number is a float's too.
func assign(spec catalog.FieldSpec, w core.Widget, v any) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	if n, whole := v.(int); whole {
		switch spec.Default.(type) {
		case float64:
			v = float64(n)
		case theme.DimValue:
			v = theme.DimValue{Literal: n}
		}
	}
	spec.Set(w, v)
	return true
}

// call carries out one of the calls that a page may make on its widgets.
func (b *builder) call(call *ast.CallExpr) {
	if dotted(call.Fun) == "catalog.ApplyVariant" && len(call.Args) == 3 {
		base, _ := b.value(call.Args[1]).(string)
		variant, _ := b.value(call.Args[2]).(string)
		if w := b.widget(call.Args[0]); w != nil {
			if err := catalog.ApplyVariant(w, base, variant); err != nil {
				b.gap("%s: %v", w.ID(), err)
			}
		}
		return
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		b.gap("a call that is of no widget")
		return
	}
	w := b.widget(sel.X)
	if w == nil {
		return
	}
	name := sel.Sel.Name
	if strings.HasPrefix(name, "Subscribe") {
		return // the Wires say what it does
	}
	if tabs, ok := w.(*inputs.TabView); ok && name == "AddTab" && len(call.Args) == 2 {
		label, _ := b.value(call.Args[0]).(string)
		if child := b.widget(call.Args[1]); child != nil && b.fits(w, child) {
			tabs.AddTab(label, child) // hand-compose: dynamic the page comes from the server 2026-12-29
		}
		return
	}
	if name == "AddChild" && len(call.Args) == 1 {
		if child := b.widget(call.Args[0]); child != nil && b.fits(w, child) {
			w.AddChild(child) // hand-compose: dynamic the page comes from the server 2026-12-29
		}
		return
	}
	args := make([]any, len(call.Args))
	for i, a := range call.Args {
		if args[i] = b.value(a); args[i] == nil {
			b.gap("%s: the value in %s", w.ID(), name)
			return
		}
	}
	if arrange(w, name, args) {
		return
	}
	if property, isSetter := strings.CutPrefix(name, "Set"); isSetter && len(call.Args) == 1 {
		b.set(w, property, call.Args[0])
		return
	}
	b.gap("%s: %s", w.ID(), name)
}

// fits reports whether child can go into in, and notes it when not: a widget is in one place
// only, and never in itself, which no layout would come to an end of.
func (b *builder) fits(in, child core.Widget) bool {
	ok := child.Parent() == nil && child.Base() != b.root
	for at := in; ok && at != nil; at = at.Parent() {
		ok = at.Base() != child.Base()
	}
	if !ok {
		b.gap("%s: it is somewhere else already, and cannot be in %s", child.ID(), in.ID())
	}
	return ok
}

// arrange carries out a call about a widget's place, or whether its text can be selected,
// which the catalog does not list.
func arrange(w core.Widget, name string, args []any) bool {
	switch len(args) {
	case 1:
		switch v := args[0].(type) {
		case core.Layout:
			if l, ok := w.(interface{ SetLayout(core.Layout) }); ok && name == "SetLayout" {
				l.SetLayout(v)
				return true
			}
		case core.Align:
			if l, ok := w.(interface{ SetLayoutCrossAlign(core.Align) }); ok && name == "SetLayoutCrossAlign" {
				l.SetLayoutCrossAlign(v)
				return true
			}
		case *render.Style:
			if name == "SetStyle" {
				w.Base().SetStyle(v)
				return true
			}
		case bool:
			if l, ok := w.(interface{ SetSelectable(bool) }); ok && name == "SetSelectable" {
				l.SetSelectable(v)
				return true
			}
		case int:
			if name == "SetGridSpan" {
				w.Base().SetGridSpan(v)
				return true
			}
		}
	case 2:
		h, okH := args[0].(int)
		v, okV := args[1].(int)
		if !okH || !okV {
			return false
		}
		switch name {
		case "SetStretch":
			w.Base().SetStretch(h, v)
		case "SetFixedSize":
			w.Base().SetFixedSize(h, v)
		case "SetMinSize":
			w.Base().SetMinSize(h, v)
		case "SetMaxSize":
			w.Base().SetMaxSize(h, v)
		default:
			return false
		}
		return true
	}
	return false
}

// dotted is "a.b" of a selector, "" of anything else.
func dotted(e ast.Expr) string {
	if sel, ok := e.(*ast.SelectorExpr); ok {
		if pkg, ok := sel.X.(*ast.Ident); ok {
			return pkg.Name + "." + sel.Sel.Name
		}
	}
	return ""
}

// value is what an expression stands for: a literal, a name of the vocabulary, a number
// of spaces of the theme, a layout, a colour by its token, or a style. It is nil for
// anything else.
func (b *builder) value(e ast.Expr) any {
	switch e := e.(type) {
	case *ast.BasicLit:
		return literal(e)
	case *ast.Ident:
		switch e.Name {
		case "true":
			return true
		case "false":
			return false
		}
	case *ast.UnaryExpr:
		switch v := b.value(e.X).(type) {
		case int:
			if e.Op == token.SUB {
				return -v
			}
		case float64:
			if e.Op == token.SUB {
				return -v
			}
		case render.Style:
			if e.Op == token.AND {
				return &v
			}
		}
	case *ast.SelectorExpr:
		return b.words.values[dotted(e)]
	case *ast.CallExpr:
		return b.result(e)
	case *ast.CompositeLit:
		return b.composite(e)
	}
	return nil
}

func literal(e *ast.BasicLit) any {
	switch e.Kind {
	case token.STRING:
		if s, err := strconv.Unquote(e.Value); err == nil {
			return s
		}
	case token.INT:
		if n, err := strconv.Atoi(e.Value); err == nil {
			return n
		}
	case token.FLOAT:
		if n, err := strconv.ParseFloat(e.Value, 64); err == nil {
			return n
		}
	}
	return nil
}

// result is the value of a call: theme.Active().Tokens.Space(n), or a layout.
func (b *builder) result(call *ast.CallExpr) any {
	if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Space" && len(call.Args) == 1 {
		switch n := b.value(call.Args[0]).(type) {
		case int:
			return theme.Active().Tokens.Space(float64(n))
		case float64:
			return theme.Active().Tokens.Space(n)
		}
		return nil
	}
	n := make([]int, len(call.Args))
	for i, a := range call.Args {
		v, ok := b.value(a).(int)
		if !ok || v < 0 {
			return nil // no layout has less than no room
		}
		n[i] = v
	}
	switch name := dotted(call.Fun); {
	case name == "layout.NewVerticalLayout" && len(n) == 1:
		return layout.NewVerticalLayout(n[0])
	case name == "layout.NewHorizontalLayout" && len(n) == 1:
		return layout.NewHorizontalLayout(n[0])
	case name == "layout.NewWrapLayout" && len(n) == 2:
		return layout.NewWrapLayout(n[0], n[1])
	case name == "layout.NewAutoGridLayout" && len(n) == 3:
		return layout.NewAutoGridLayout(n[0], n[1], n[2])
	}
	return nil
}

// composite is a list of texts, a colour, a padding or a style.
func (b *builder) composite(e *ast.CompositeLit) any {
	if list, ok := e.Type.(*ast.ArrayType); ok {
		if of, ok := list.Elt.(*ast.Ident); !ok || of.Name != "string" {
			return nil
		}
		out := []string{}
		for _, el := range e.Elts {
			s, ok := b.value(el).(string)
			if !ok {
				return nil
			}
			out = append(out, s)
		}
		return out
	}
	fields := map[string]any{}
	for _, el := range e.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			return nil
		}
		key, ok := kv.Key.(*ast.Ident)
		if !ok {
			return nil
		}
		if fields[key.Name] = b.value(kv.Value); fields[key.Name] == nil {
			return nil
		}
	}
	take := func(name string, into any) {
		v, there := fields[name]
		if !there {
			return
		}
		switch into := into.(type) {
		case *int:
			*into, there = v.(int)
		case *string:
			*into, there = v.(string)
		case *render.Box:
			*into, there = v.(render.Box)
		}
		if there {
			delete(fields, name)
		}
	}
	var out any
	switch dotted(e.Type) {
	case "theme.ColorValue":
		var token string
		take("Token", &token)
		out = theme.ColorValue{Token: theme.ColorToken(token)}
	case "theme.DimValue":
		var d theme.DimValue
		take("Token", &d.Token)
		take("Literal", &d.Literal)
		out = d
	case "render.Box":
		var box render.Box
		take("Top", &box.Top)
		take("Right", &box.Right)
		take("Bottom", &box.Bottom)
		take("Left", &box.Left)
		out = box
	case "render.Style":
		var s render.Style
		take("Padding", &s.Padding)
		take("Margin", &s.Margin)
		take("BackgroundColorToken", &s.BackgroundColorToken)
		take("TextColorToken", &s.TextColorToken)
		out = s
	}
	if len(fields) > 0 { // one that is not carried over
		return nil
	}
	return out
}
