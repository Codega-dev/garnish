package servedpage

import (
	"go/ast"
	"slices"

	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
)

// about is the variable that a statement of Build is about, and the one that it puts into
// it, "" when it puts none.
func about(stmt ast.Stmt) (name, child string) {
	ident := func(e ast.Expr) string {
		if id, ok := e.(*ast.Ident); ok {
			return id.Name
		}
		return ""
	}
	switch s := stmt.(type) {
	case *ast.AssignStmt:
		if len(s.Lhs) != 1 {
			return "", ""
		}
		if sel, ok := s.Lhs[0].(*ast.SelectorExpr); ok {
			return ident(sel.X), ""
		}
		return ident(s.Lhs[0]), ""
	case *ast.ExprStmt:
		call, ok := s.X.(*ast.CallExpr)
		if !ok {
			return "", ""
		}
		if dotted(call.Fun) == "catalog.ApplyVariant" && len(call.Args) > 0 {
			return ident(call.Args[0]), ""
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return "", ""
		}
		if n := len(call.Args); n > 0 && (sel.Sel.Name == "AddChild" || sel.Sel.Name == "AddTab") {
			child = ident(call.Args[n-1])
		}
		return ident(sel.X), child
	}
	return "", ""
}

// inside are the variables of the widget id and of all that lies in it.
func (p *page) inside(id string) map[string]bool {
	in := map[string]bool{p.names[id]: true}
	for grown := true; grown; {
		grown = false
		for _, stmt := range p.body {
			if name, child := about(stmt); child != "" && in[name] && !in[child] {
				in[child], grown = true, true
			}
		}
	}
	return in
}

// markCards notes what lies in the cards of the lists, the innermost card of each widget.
func (p *page) markCards() {
	var ids []string
	for _, l := range p.bindings.Lists {
		if l.Card != "" && p.names[l.Card] != "" {
			ids = append(ids, l.Card)
		}
	}
	size := func(id string) int { return len(p.inside(id)) }
	slices.SortStableFunc(ids, func(a, b string) int { return size(b) - size(a) })
	for _, card := range ids {
		in := p.inside(card)
		for id, name := range p.names {
			if in[name] {
				p.cards[id] = card
			}
		}
	}
}

// card makes the widget id with all that lies in it once more, nil when the application
// lacks it. Its parts have the ids of the page.
func (p *page) card(id string) core.Widget {
	again := *p
	again.declared, again.made, again.names, again.gaps = map[string]bool{}, map[string]catalog.Widget{}, map[string]string{}, nil
	b := builder{page: &again, vars: map[string]core.Widget{}}
	in := p.inside(id)
	for _, stmt := range p.body {
		if name, _ := about(stmt); in[name] {
			b.statement(stmt)
		}
	}
	return b.vars[p.names[id]]
}
