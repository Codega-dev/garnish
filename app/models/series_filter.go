package models

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/ricochet2200/glimmer/charts"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/diagram"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/predicate"
	"github.com/ricochet2200/glimmer/theme"
)

// SeriesFilterCanonical builds the stored filter for one equality slice:
// column is value. Empty halves yield "", which means the whole series
// draws — a half-written predicate must never query for column = "".
func SeriesFilterCanonical(column, value string) string {
	column = strings.TrimSpace(column)
	value = strings.TrimSpace(value)
	if column == "" || value == "" {
		return ""
	}
	return predicate.Node{Op: predicate.OpEq, Ref: column, Val: value}.Canonical()
}

// DecodeSeriesFilter decodes a stored filter without validating shape,
// so a draft tree still reads. Lowering prunes its blank leaves; a tree
// with nothing pruned-to-project yields a nil map. Strict shape validation
// lives where it belongs: the lowering fails closed and validation reports
// it, rather than the read path rejecting what the editor just wrote.
func DecodeSeriesFilter(filter string) (predicate.Node, error) {
	return predicate.Decode(strings.TrimSpace(filter))
}

// SeriesFilterMap lowers a stored filter to the server's <Table>Filter
// shape for a series query. Empty filters, undecodable text and
// inexpressible operators yield nil — the whole series draws — so a
// damaged stored predicate fails open rather than painting an empty
// chart that reads as missing data. Draft leaves prune away, so a
// half-added condition leaves the named ones projecting. Widget-driven
// leaves without a resolver fail the same way; pass one via
// SeriesFilterMapResolved.
func SeriesFilterMap(filter string) map[string]any {
	m, _ := SeriesFilterMapResolved(filter, nil)
	return m
}

// SeriesFilterMapResolved lowers a stored filter with live widget values:
// resolve reads each driven leaf's widget output ("" means missing).
// skip reports a skip-policy empty: suppress the query instead of drawing
// (a blank chart), the chart equivalent of databinding's SkipQuery. A
// drop-policy empty prunes its leaf; a tree pruned to nothing, like any
// inexpressible filter, yields a nil map — the whole series draws.
func SeriesFilterMapResolved(filter string, resolve func(SeriesWidgetRef) any) (map[string]any, bool) {
	if strings.TrimSpace(filter) == "" {
		return nil, false
	}
	n, err := DecodeSeriesFilter(filter)
	if err != nil {
		return nil, false
	}
	if resolve != nil {
		var skip, ok bool
		if n, skip, ok = resolveSeriesTree(n, resolve); skip {
			return nil, true
		} else if !ok {
			return nil, false
		}
	} else if len(SeriesWidgetRefs(filter)) > 0 {
		return nil, false
	}
	m, ok := lowerSeriesNode(n)
	if !ok {
		return nil, false
	}
	return m, false
}

// resolveSeriesTree replaces widget-driven leaves with their live const
// values. A drop-policy empty becomes a blank leaf (the lowering prunes
// it); a skip-policy empty aborts with skip. Only scalar-family operators
// take driven values; presence and set operators with a widget value, and
// a nil resolver, fail the tree.
func resolveSeriesTree(n predicate.Node, resolve func(SeriesWidgetRef) any) (predicate.Node, bool, bool) {
	switch n.Op {
	case predicate.OpAnd, predicate.OpOr:
		args := make([]predicate.Node, 0, len(n.Args))
		for _, a := range n.Args {
			r, skip, ok := resolveSeriesTree(a, resolve)
			if skip {
				return predicate.Node{}, true, true
			}
			if !ok {
				return predicate.Node{}, false, false
			}
			args = append(args, r)
		}
		n.Args = args
		return n, false, true
	case predicate.OpNot:
		if inner, ok := predicate.AsNone(n); ok {
			args := make([]predicate.Node, 0, len(inner))
			for _, a := range inner {
				r, skip, ok := resolveSeriesTree(a, resolve)
				if skip {
					return predicate.Node{}, true, true
				}
				if !ok {
					return predicate.Node{}, false, false
				}
				args = append(args, r)
			}
			return predicate.None(args), false, true
		}
		if n.Arg == nil {
			return predicate.Node{}, false, false
		}
		r, skip, ok := resolveSeriesTree(*n.Arg, resolve)
		if skip {
			return predicate.Node{}, true, true
		}
		if !ok {
			return predicate.Node{}, false, false
		}
		n.Arg = &r
		return n, false, true
	default:
		ref, isRef := ParseSeriesWidgetRef(n.Val)
		if !isRef {
			return n, false, true
		}
		switch n.Op {
		case predicate.OpEq, predicate.OpNe, predicate.OpContains, predicate.OpStartsWith,
			predicate.OpGt, predicate.OpGte, predicate.OpLt, predicate.OpLte,
			predicate.OpBefore, predicate.OpAfter, predicate.OpIn, predicate.OpNotIn:
		default:
			return predicate.Node{}, false, false
		}
		if resolve == nil {
			return predicate.Node{}, false, false
		}
		v, ok := seriesWidgetValue(resolve(ref))
		if !ok || strings.TrimSpace(v) == "" {
			if ref.SkipOnEmpty() {
				return predicate.Node{}, true, true
			}
			return predicate.Node{Op: predicate.OpEq}, false, true
		}
		n.Val = v
		return n, false, true
	}
}

// SeriesWidgetRef names a live widget output as a filter value: the leaf
// compares its column against whatever the widget reads right now, so a
// chart follows a picker or a selection. It rides inside the predicate
// leaf's Val (canonical JSON carries it), keeping one stored shape for
// const and driven values - never a parallel refs map beside the tree.
type SeriesWidgetRef struct {
	Widget string `json:"widget"`
	Field  string `json:"field"`
	// Column names a field of the widget's row for row outputs
	// (selectedRow/activatedRow/actionRow): "Tree1 selectedRow name" reads
	// the name column of the selected row. Empty means the output itself
	// (combo values, row keys).
	Column  string `json:"column,omitempty"`
	OnEmpty string `json:"onEmpty,omitempty"` // "drop" | "skip"; "" means drop
}

// SkipOnEmpty reports whether an empty read suppresses the whole query
// (blank chart) rather than dropping the leaf (whole series).
func (r SeriesWidgetRef) SkipOnEmpty() bool { return r.OnEmpty == "skip" }

// ParseSeriesWidgetRef reads a leaf value as a widget ref: a JSON object
// naming a widget and one of its outputs, optionally one column of a row
// output. Anything else is a const.
func ParseSeriesWidgetRef(v any) (SeriesWidgetRef, bool) {
	widget, field, ok := valueRefShape(v)
	if !ok {
		return SeriesWidgetRef{}, false
	}
	m, _ := v.(map[string]any)
	column, _ := m["column"].(string)
	onEmpty := ""
	if o, _ := m["onEmpty"].(string); o == "skip" || o == "drop" {
		onEmpty = o
	}
	return SeriesWidgetRef{Widget: widget, Field: field, Column: column, OnEmpty: onEmpty}, true
}

// SeriesRefKey names a driven leaf's source for resolve switches: the
// widget and output, plus the row column when one is pinned. The emitted
// resolve closure and this package build it the same way, so labels never
// skew.
func SeriesRefKey(r SeriesWidgetRef) string {
	key := r.Widget + "." + r.Field
	if strings.TrimSpace(r.Column) != "" {
		key += "." + strings.TrimSpace(r.Column)
	}
	return key
}

// SeriesWidgetRefs lists every widget ref a stored filter names, in tree
// order. Emission, validation and rename handling all read from here, so
// a leaf shape change lands in one walker.
func SeriesWidgetRefs(filter string) []SeriesWidgetRef {
	n, err := DecodeSeriesFilter(filter)
	if err != nil {
		return nil
	}
	var out []SeriesWidgetRef
	var walk func(e predicate.Node)
	walk = func(e predicate.Node) {
		switch e.Op {
		case predicate.OpAnd, predicate.OpOr:
			for _, a := range e.Args {
				walk(a)
			}
		case predicate.OpNot:
			if inner, ok := predicate.AsNone(e); ok {
				for _, a := range inner {
					walk(a)
				}
				return
			}
			if e.Arg != nil {
				walk(*e.Arg)
			}
		default:
			if r, ok := ParseSeriesWidgetRef(e.Val); ok {
				out = append(out, r)
			}
		}
	}
	walk(n)
	return out
}

// SeriesEmptyPolicy reports the empty policy of a stored filter's driven
// leaves: "skip" when the first driven leaf says so, else "drop". Const
// filters read "drop" - there is nothing to wait on.
func SeriesEmptyPolicy(filter string) string {
	for _, r := range SeriesWidgetRefs(filter) {
		if r.SkipOnEmpty() {
			return "skip"
		}
		return "drop"
	}
	return "drop"
}

// SetSeriesEmptyPolicy rewrites every driven leaf's empty behavior,
// normalizing anything but "skip" to the drop default (stored as no key,
// like the editor-authored shape). Const leaves pass through untouched.
func SetSeriesEmptyPolicy(filter, policy string) string {
	n, err := DecodeSeriesFilter(filter)
	if err != nil {
		return filter
	}
	stampSeriesEmptyPolicy(&n, policy, true)
	return n.Canonical()
}

// InjectSeriesEmptyPolicy stamps the policy onto a live tree's driven
// leaves lacking one, so newly authored leaves inherit the step's current
// behavior. The editor's node is already a private copy - mutate freely.
func InjectSeriesEmptyPolicy(n predicate.Node, policy string) predicate.Node {
	stampSeriesEmptyPolicy(&n, policy, false)
	return n
}

// stampSeriesEmptyPolicy writes policy into every driven leaf's value:
// always when overwrite is set (the step's policy flip), only into leaves
// lacking a key otherwise (newly authored leaves inheriting the current
// behavior). Anything but "skip" normalizes to the drop default - stored
// as no key, like the editor-authored shape.
func stampSeriesEmptyPolicy(n *predicate.Node, policy string, overwrite bool) {
	if policy != "skip" {
		policy = ""
	}
	var walk func(e *predicate.Node)
	walk = func(e *predicate.Node) {
		switch e.Op {
		case predicate.OpAnd, predicate.OpOr:
			for i := range e.Args {
				walk(&e.Args[i])
			}
		case predicate.OpNot:
			if inner, ok := predicate.AsNone(*e); ok {
				for i := range inner {
					walk(&inner[i])
				}
				return
			}
			if e.Arg != nil {
				walk(e.Arg)
			}
		default:
			m, ok := e.Val.(map[string]any)
			if !ok {
				return
			}
			if _, isRef := ParseSeriesWidgetRef(m); !isRef {
				return
			}
			if _, has := m["onEmpty"]; has && !overwrite {
				return
			}
			if policy == "" {
				delete(m, "onEmpty")
				return
			}
			m["onEmpty"] = policy
		}
	}
	walk(n)
}

// RewriteSeriesWidgetRefs renames driven leaves' widgets after a widget
// rename, returning the filter unchanged when nothing names oldID.
func RewriteSeriesWidgetRefs(filter, oldID, newID string) string {
	n, err := DecodeSeriesFilter(filter)
	if err != nil {
		return filter
	}
	changed := false
	var walk func(e *predicate.Node)
	walk = func(e *predicate.Node) {
		switch e.Op {
		case predicate.OpAnd, predicate.OpOr:
			for i := range e.Args {
				walk(&e.Args[i])
			}
		case predicate.OpNot:
			if inner, ok := predicate.AsNone(*e); ok {
				for i := range inner {
					walk(&inner[i])
				}
				return
			}
			if e.Arg != nil {
				walk(e.Arg)
			}
		default:
			m, ok := e.Val.(map[string]any)
			if !ok {
				return
			}
			w, _ := m["widget"].(string)
			if w == oldID {
				m["widget"] = newID
				changed = true
			}
		}
	}
	walk(&n)
	if !changed {
		return filter
	}
	return n.Canonical()
}

// StripSeriesWidgetRefs drops driven leaves naming deleted widgets,
// pruning groups left empty; "" when nothing projectable remains. Mirrors
// the rows pruneDatasetRefs strip: a query constraint on a gone widget
// goes away rather than failing the page.
func StripSeriesWidgetRefs(filter string, deleted map[string]bool) string {
	if len(deleted) == 0 {
		return filter
	}
	n, err := DecodeSeriesFilter(filter)
	if err != nil {
		return filter
	}
	kept, ok := stripSeriesNode(n, deleted)
	if !ok {
		return ""
	}
	out := kept.Canonical()
	blank := predicate.Node{Op: predicate.OpEq}
	if out == blank.Canonical() {
		return ""
	}
	return out
}

// stripSeriesNode drops widget leaves naming deleted widgets, pruning
// emptied groups. ok=false means nothing projectable remains.
func stripSeriesNode(n predicate.Node, deleted map[string]bool) (predicate.Node, bool) {
	switch n.Op {
	case predicate.OpAnd, predicate.OpOr:
		args := make([]predicate.Node, 0, len(n.Args))
		for _, a := range n.Args {
			if r, ok := stripSeriesNode(a, deleted); ok {
				args = append(args, r)
			}
		}
		if len(args) == 0 {
			return predicate.Node{}, false
		}
		n.Args = args
		return n, true
	case predicate.OpNot:
		if inner, ok := predicate.AsNone(n); ok {
			args := make([]predicate.Node, 0, len(inner))
			for _, a := range inner {
				if r, ok := stripSeriesNode(a, deleted); ok {
					args = append(args, r)
				}
			}
			if len(args) == 0 {
				return predicate.Node{}, false
			}
			return predicate.None(args), true
		}
		if n.Arg == nil {
			return predicate.Node{}, false
		}
		r, ok := stripSeriesNode(*n.Arg, deleted)
		if !ok {
			return predicate.Node{}, false
		}
		n.Arg = &r
		return n, true
	default:
		if w, _, ok := valueRefShape(n.Val); ok && deleted[w] {
			return predicate.Node{}, false
		}
		return n, true
	}
}

// valueRefShape reads a leaf value as a driven widget ref without
// validating policy - the shape check rename/strip need.
func valueRefShape(v any) (widget, field string, ok bool) {
	m, isMap := v.(map[string]any)
	if !isMap {
		return "", "", false
	}
	widget, _ = m["widget"].(string)
	field, _ = m["field"].(string)
	if strings.TrimSpace(widget) == "" || strings.TrimSpace(field) == "" {
		return "", "", false
	}
	return widget, field, true
}

// SingleSeriesSlice reports the column and value when the stored filter
// is exactly one const equality leaf, for readers that only carry a
// single slice (the served bridge, the legacy renderer). Widget-driven
// leaves never read as a slice - they ride the filter expression.
func SingleSeriesSlice(filter string) (column, value string, ok bool) {
	n, err := DecodeSeriesFilter(filter)
	if err != nil || n.Op != predicate.OpEq || strings.TrimSpace(n.Ref) == "" || n.ValRef != "" {
		return "", "", false
	}
	v, ok := seriesScalar(n.Val)
	if !ok || strings.TrimSpace(v) == "" {
		return "", "", false
	}
	return n.Ref, v, true
}

// SummarizeSeriesFilter renders the stored filter as a reading sentence
// ("metric is cpu"), or "" when there is no filter to name.
func SummarizeSeriesFilter(filter string, schema predicate.Schema) string {
	if strings.TrimSpace(filter) == "" {
		return ""
	}
	n, err := DecodeSeriesFilter(filter)
	if err != nil {
		return ""
	}
	if schema == nil {
		return predicate.Summarize(n)
	}
	return predicate.SummarizeWithSchema(n, schema)
}

// lowerSeriesNode renders one predicate node as a server filter fragment.
// Blank leaves (no field, or no operand) prune away — the funnel's own
// rule — so a half-added condition leaves the named ones projecting
// while it is still a draft. Anything inexpressible fails the whole
// lowering to nil: the whole series draws, and validation says so.
func lowerSeriesNode(n predicate.Node) (map[string]any, bool) {
	switch n.Op {
	case predicate.OpAnd, predicate.OpOr:
		key := "_and"
		if n.Op == predicate.OpOr {
			key = "_or"
		}
		parts := make([]any, 0, len(n.Args))
		for _, a := range n.Args {
			if seriesLeafBlank(a) {
				continue
			}
			m, ok := lowerSeriesNode(a)
			if !ok {
				return nil, false
			}
			parts = append(parts, m)
		}
		if len(parts) == 0 {
			return nil, false
		}
		return map[string]any{key: parts}, true
	case predicate.OpNot:
		if inner, ok := predicate.AsNone(n); ok {
			parts := make([]any, 0, len(inner))
			for _, a := range inner {
				if seriesLeafBlank(a) {
					continue
				}
				m, ok := lowerSeriesNode(a)
				if !ok {
					return nil, false
				}
				parts = append(parts, m)
			}
			if len(parts) == 0 {
				return nil, false
			}
			return map[string]any{"_not": map[string]any{"_or": parts}}, true
		}
		if n.Arg == nil {
			return nil, false
		}
		m, ok := lowerSeriesNode(*n.Arg)
		if !ok {
			return nil, false
		}
		return map[string]any{"_not": m}, true
	default:
		return lowerSeriesLeaf(n)
	}
}

// seriesLeafBlank reports whether the node carries no condition: a leaf
// with no field or no operand, or a group holding only such leaves. A
// blank single leaf is the editor's resting state, not a filter.
func seriesLeafBlank(n predicate.Node) bool {
	switch n.Op {
	case predicate.OpAnd, predicate.OpOr:
		if len(n.Args) == 0 {
			return true
		}
		for _, a := range n.Args {
			if !seriesLeafBlank(a) {
				return false
			}
		}
		return true
	case predicate.OpNot:
		if inner, ok := predicate.AsNone(n); ok {
			for _, a := range inner {
				if !seriesLeafBlank(a) {
					return false
				}
			}
			return true
		}
		if n.Arg == nil {
			return true
		}
		return seriesLeafBlank(*n.Arg)
	case predicate.OpEmpty, predicate.OpNotEmpty:
		return strings.TrimSpace(n.Ref) == ""
	case predicate.OpIn, predicate.OpNotIn:
		if strings.TrimSpace(n.Ref) == "" {
			return true
		}
		if n.ValRef != "" {
			return false
		}
		vals, ok := seriesValList(n.Val)
		return !ok || len(vals) == 0
	default:
		if strings.TrimSpace(n.Ref) == "" {
			return true
		}
		if n.ValRef != "" {
			return false
		}
		v, ok := seriesScalar(n.Val)
		return !ok || strings.TrimSpace(v) == ""
	}
}

// lowerSeriesLeaf renders one comparison leaf as {ref: {op: value}}.
// Contains reads as _search, a starts-with as an _ilike prefix, temporal
// before/after as _lt/_gt. (A bound Tree's rules lower separately, against
// the table's introspected schema — gqlsource/pushdown.go.)
func lowerSeriesLeaf(n predicate.Node) (map[string]any, bool) {
	ref := strings.TrimSpace(n.Ref)
	if ref == "" {
		return nil, false
	}
	if n.ValRef != "" {
		return nil, false
	}
	switch n.Op {
	case predicate.OpEmpty:
		return map[string]any{ref: map[string]any{"_is_null": true}}, true
	case predicate.OpNotEmpty:
		return map[string]any{ref: map[string]any{"_is_null": false}}, true
	case predicate.OpIn, predicate.OpNotIn:
		vals, ok := seriesValList(n.Val)
		if !ok || len(vals) == 0 {
			return nil, false
		}
		op := "_in"
		if n.Op == predicate.OpNotIn {
			op = "_nin"
		}
		return map[string]any{ref: map[string]any{op: vals}}, true
	}
	v, ok := seriesScalar(n.Val)
	if !ok || strings.TrimSpace(v) == "" {
		return nil, false
	}
	switch n.Op {
	case predicate.OpEq:
		return map[string]any{ref: map[string]any{"_eq": v}}, true
	case predicate.OpNe:
		return map[string]any{ref: map[string]any{"_neq": v}}, true
	case predicate.OpContains:
		return map[string]any{ref: map[string]any{"_search": v}}, true
	case predicate.OpStartsWith:
		return map[string]any{ref: map[string]any{"_ilike": v + "%"}}, true
	case predicate.OpGt, predicate.OpAfter:
		return map[string]any{ref: map[string]any{"_gt": seriesNumOrString(v)}}, true
	case predicate.OpGte:
		return map[string]any{ref: map[string]any{"_gte": seriesNumOrString(v)}}, true
	case predicate.OpLt, predicate.OpBefore:
		return map[string]any{ref: map[string]any{"_lt": seriesNumOrString(v)}}, true
	case predicate.OpLte:
		return map[string]any{ref: map[string]any{"_lte": seriesNumOrString(v)}}, true
	}
	return nil, false
}

// seriesWidgetValue reads a live widget output as comparison text: JSON
// scalars directly, any other named string-kind value (a Tree's key type,
// a file ref, a theme token) through its text. Anything else fails the leaf.
func seriesWidgetValue(v any) (string, bool) {
	if s, ok := seriesScalar(v); ok {
		return s, true
	}
	switch s := v.(type) {
	case charts.ScatterDrag:
		return string(s), true
	case data.Key:
		return string(s), true
	case diagram.Kind:
		return string(s), true
	case diagram.ParticipantKind:
		return string(s), true
	case diagram.Shape:
		return string(s), true
	case diagram.XYOrientation:
		return string(s), true
	case editors.MetaExportFlag:
		return string(s), true
	case editors.MetaFieldType:
		return string(s), true
	case editors.MetaStandard:
		return string(s), true
	case files.Ref:
		return string(s), true
	case theme.ColorToken:
		return string(s), true
	case theme.DimToken:
		return string(s), true
	}
	return "", false
}

// seriesScalar reads a leaf value as text. Numbers cross as their text
// (comparison operators re-parse them); flags cross as true/false.
func seriesScalar(v any) (string, bool) {
	switch t := v.(type) {
	case nil:
		return "", false
	case string:
		return t, true
	case bool:
		return strconv.FormatBool(t), true
	case json.Number:
		return t.String(), true
	case float64:
		return strconv.FormatFloat(t, 'g', -1, 64), true
	case int:
		return strconv.Itoa(t), true
	default:
		return "", false
	}
}

// seriesValList reads a set-operator value as members, dropping blanks.
func seriesValList(v any) ([]string, bool) {
	switch t := v.(type) {
	case []string:
		return seriesCleanList(t), true
	case []any:
		out := make([]string, 0, len(t))
		for _, x := range t {
			if s, ok := seriesScalar(x); ok && strings.TrimSpace(s) != "" {
				out = append(out, s)
			}
		}
		return out, true
	case string:
		if strings.TrimSpace(t) == "" {
			return nil, false
		}
		return []string{t}, true
	default:
		return nil, false
	}
}

// seriesCleanList drops blank members; an emptied set matches nothing,
// so it fails the lowering rather than clearing the column.
func seriesCleanList(in []string) []string {
	out := make([]string, 0, len(in))
	for _, s := range in {
		if strings.TrimSpace(s) != "" {
			out = append(out, s)
		}
	}
	return out
}

// seriesNumOrString sends a clean number as a float so the engine
// compares numerically, else the raw string.
func seriesNumOrString(v string) any {
	if n, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil {
		return n
	}
	return v
}
