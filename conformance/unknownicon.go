package conformance

import (
	"fmt"
	"go/ast"
	"go/token"
	"sort"
	"strings"

	glimcat "github.com/ricochet2200/glimmer/catalog"
	glimmat "github.com/ricochet2200/glimmer/icons/material"
)

const ruleUnknownIcon = "unknown-icon"

// iconRowTypes are the composite literal type names whose Icon element carries
// an icon name: data.Row (the shared row currency between sources and
// row-consuming widgets), inputs.ValueIcon (a cell value's icon override) and
// inputs.TreeNode (a tree row's icon). The gate is the type NAME, not the
// package it comes from: fixtures never compile, only parse, so no import can
// be resolved. A same-named local type would match too, but no local
// Row/ValueIcon/TreeNode in this tree carries an Icon key, so the name gate
// costs nothing and stays readable.
var iconRowTypes = map[string]bool{
	"Row": true, "ValueIcon": true, "TreeNode": true,
}

// iconExtraSetters are the icon-taking methods whose names do not follow from
// an icon field name. The indexed forms (SetTabIcon, SetTabIconByName,
// SetStepIcon) take (idx, name) with the icon last, which is also why the rule
// always reads the last argument.
var iconExtraSetters = map[string]bool{
	"SetStartIcon": true, "SetEndIcon": true,
	"SetLeadingIcon": true, "SetTrailingIcon": true,
	"SetIconName": true,
	"SetTabIcon":  true, "SetTabIconByName": true, "SetStepIcon": true,
}

// CheckUnknownIcon flags an icon name the icon set does not have, in garnish
// (Consumer-tier) files. An icon name is a free string: b.IconName =
// "no_such_icon_xyz" compiles, round-trips byte-identically (the reader
// records no drop for it) and shows the missing-icon glyph. Reference-page
// builders shipped unknown names and found out by looking at a render; the
// set holds about 149 glyphs, so a builder reaching for inbox, reply,
// credit_card or compress is common.
//
// Consumer tier only: glimmer's own sources are TestIconNameConformance's
// (polish2-p2b-icon-name-gate scans glimmer's tree), so every Framework-tier
// file is skipped here and no literal is reported by both.
//
// Three spellings name an icon, and all three are covered:
//
//   - assignment to a catalog FieldIcon field (x.IconName = "lit"), with the
//     field-name set derived from catalog.All() instead of hard-coded, so the
//     rule cannot drift from the widgets;
//   - the icon argument (always the last one) of x.Set<Name>("lit") for the
//     same names, plus the iconExtraSetters above;
//   - the keyed Icon-family element of a Row/ValueIcon/TreeNode composite
//     literal, including the type-elided elements of a slice or map of those.
//
// Only a non-empty string literal is ever flagged: a variable (IconName: name)
// may carry any value at run time, and only a literal can be checked
// statically. The known set is material.Names() read once per run from the
// process-global set, so a host-registered glyph (pages/board.go's
// view_kanban, present in any binary that imports pages) is known wherever the
// host is linked. The finding message's nearest list names up to three set
// members sharing a word or a prefix with the unknown, so the fix has
// somewhere to go without opening the icon set. A host that registers
// project-local icons at startup is what
// `// conformance:ignore unknown-icon <reason>` is for.
func CheckUnknownIcon(cfg Config) []Finding {
	known, knownList := unknownIconKnownSet()
	fields := iconFieldNames()
	setters := iconSetterNames(fields)
	return walkFiles(cfg, func(cfg Config, f parsedFile) []Finding {
		if f.Tier == Framework || cfg.exempt(ruleUnknownIcon, f.Key) {
			return nil
		}
		var out []Finding
		flag := func(pos token.Pos, name string) {
			line := f.line(pos)
			if ignoredOnLine(f, line, ruleUnknownIcon) {
				return
			}
			nearest := "(none)"
			if near := suggestIconNames(name, knownList); len(near) > 0 {
				nearest = strings.Join(near, ", ")
			}
			out = append(out, Finding{
				File: f.Abs, Line: line, Rule: ruleUnknownIcon, Severity: Blocking,
				Message: fmt.Sprintf("unknown icon %q: no such glyph in the icon set, it shows the missing-icon glyph; nearest: %s", name, nearest),
			})
		}
		checkLit := func(e ast.Expr) {
			s, ok := stringLit(e)
			if !ok || s == "" || known[s] {
				return
			}
			flag(e.Pos(), s)
		}
		checkKeys := func(lit *ast.CompositeLit) {
			for _, el := range lit.Elts {
				kv, ok := el.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				key, ok := kv.Key.(*ast.Ident)
				if !ok || !fields[key.Name] {
					continue
				}
				checkLit(kv.Value)
			}
		}
		ast.Inspect(f.AST, func(n ast.Node) bool {
			switch e := n.(type) {
			case *ast.AssignStmt:
				if e.Tok != token.ASSIGN || len(e.Lhs) != 1 || len(e.Rhs) != 1 {
					return true
				}
				sel, ok := e.Lhs[0].(*ast.SelectorExpr)
				if !ok || !fields[sel.Sel.Name] {
					return true
				}
				checkLit(e.Rhs[0])
			case *ast.CallExpr:
				sel, ok := e.Fun.(*ast.SelectorExpr)
				if !ok || !setters[sel.Sel.Name] || len(e.Args) == 0 {
					return true
				}
				checkLit(e.Args[len(e.Args)-1])
			case *ast.CompositeLit:
				if iconRowTypes[compositeIconName(e.Type)] {
					checkKeys(e)
					return true
				}
				if iconRowTypes[compositeElemName(e.Type)] {
					for _, el := range e.Elts {
						v := el
						if kv, ok := el.(*ast.KeyValueExpr); ok {
							v = kv.Value
						}
						child, ok := v.(*ast.CompositeLit)
						if !ok || child.Type != nil {
							continue
						}
						checkKeys(child)
					}
				}
			}
			return true
		})
		return out
	})
}

// unknownIconKnownSet builds the known icon set once per run from the curated
// material set, returning both the membership map and the sorted name list the
// suggestions draw from. material.Names() is already sorted; the sort keeps
// the rule deterministic even if that ever changes.
func unknownIconKnownSet() (map[string]bool, []string) {
	known := map[string]bool{}
	var list []string
	for _, n := range glimmat.Names() {
		if !known[n] {
			known[n] = true
			list = append(list, n)
		}
	}
	sort.Strings(list)
	return known, list
}

// iconFieldNames collects, from every catalog.Widget in catalog.All(), the
// Name of each FieldSpec whose Type is catalog.FieldIcon — today IconName,
// Icon, LeadingIcon, TrailingIcon, EndIcon and EndIconName. Derived at check
// time instead of hard-coded, so a widget that gains or loses an icon field
// moves the rule with it.
func iconFieldNames() map[string]bool {
	out := map[string]bool{}
	for _, w := range glimcat.All() {
		for _, specs := range [][]glimcat.FieldSpec{w.Fields, w.Features, w.Style} {
			for _, fs := range specs {
				if fs.Type == glimcat.FieldIcon {
					out[fs.Name] = true
				}
			}
		}
	}
	return out
}

// iconSetterNames is Set<Name> for every derived icon field name, plus the
// iconExtraSetters whose names do not follow from a field.
func iconSetterNames(fields map[string]bool) map[string]bool {
	out := map[string]bool{}
	for s := range iconExtraSetters {
		out[s] = true
	}
	for name := range fields {
		out["Set"+name] = true
	}
	return out
}

// compositeIconName reports the base type name a composite literal builds:
// inputs.Row names "Row", a bare Row names "Row", and a nil (type-elided)
// element names "". Chained pointers are unwound; anything else names "".
func compositeIconName(t ast.Expr) string {
	switch e := t.(type) {
	case *ast.SelectorExpr:
		return e.Sel.Name
	case *ast.Ident:
		return e.Name
	case *ast.StarExpr:
		return compositeIconName(e.X)
	}
	return ""
}

// compositeElemName names the element type a slice, array or map literal
// holds, so `[]inputs.ValueIcon{{Icon: "x"}}` is caught: the inner literal
// elides its type and can only be read through its parent. Anything else
// names "".
func compositeElemName(t ast.Expr) string {
	switch e := t.(type) {
	case *ast.ArrayType:
		return compositeIconName(e.Elt)
	case *ast.MapType:
		return compositeIconName(e.Value)
	}
	return ""
}

// suggestIconNames returns up to three known icon names nearest to unknown:
// names sharing a whole underscore-separated word first, then names in an
// affix relation (one is a prefix of the other), then names sharing a leading
// run of at least two letters. Sorted by rank then name, so the message — and
// therefore RunAll's file/line/rule ordering — is deterministic across runs.
func suggestIconNames(unknown string, known []string) []string {
	if unknown == "" {
		return nil
	}
	words := map[string]bool{}
	for _, w := range strings.Split(unknown, "_") {
		if w != "" {
			words[w] = true
		}
	}
	type cand struct {
		rank int
		name string
	}
	var out []cand
	for _, k := range known {
		rank := -1
		shared := false
		for _, w := range strings.Split(k, "_") {
			if words[w] {
				shared = true
				break
			}
		}
		switch {
		case shared:
			rank = 0
		case strings.HasPrefix(k, unknown) || strings.HasPrefix(unknown, k):
			rank = 1
		case commonPrefixLen(k, unknown) >= 2:
			rank = 2
		}
		if rank >= 0 {
			out = append(out, cand{rank, k})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].rank != out[j].rank {
			return out[i].rank < out[j].rank
		}
		return out[i].name < out[j].name
	})
	if len(out) > 3 {
		out = out[:3]
	}
	names := make([]string, len(out))
	for i, c := range out {
		names[i] = c.name
	}
	return names
}

// commonPrefixLen is the length of the shared leading run of a and b.
func commonPrefixLen(a, b string) int {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	i := 0
	for i < n && a[i] == b[i] {
		i++
	}
	return i
}
