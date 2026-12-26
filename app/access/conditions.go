package access

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/ricochet2200/glimmer/predicate"
)

// ConditionsAllowed reports whether a rule for section/action may carry a
// condition: only the Data section, and only the five row-judged actions.
func ConditionsAllowed(section, action string) bool {
	if section != "Data" {
		return false
	}
	switch action {
	case "write", "delete", "transition", "assign", "change_owner":
		return true
	}
	return false
}

// TableColumn is one column of a table for condition purposes.
type TableColumn struct {
	Name       string
	Type       string
	EnumValues []string
}

// ConditionTable is a table or ticket kind whose columns can be named in a
// condition.
type ConditionTable struct {
	Name    string
	Columns []TableColumn
}

// ConditionSchema builds the ref provider for a table's conditions: one
// field per column (ref row.<stored column name>), plus actor.id and
// actor.kind.
func ConditionSchema(table ConditionTable) predicate.Schema {
	fields := make([]predicate.Field, 0, len(table.Columns)+2)
	for _, c := range table.Columns {
		f := predicate.Field{Ref: "row." + c.Name, Label: plainWords(c.Name), Kind: conditionKind(c)}
		if f.Kind == predicate.KindChoice {
			for _, v := range c.EnumValues {
				f.Options = append(f.Options, predicate.Option{Value: v, Label: v})
			}
		}
		fields = append(fields, f)
	}
	fields = append(fields,
		predicate.Field{Ref: "actor.id", Label: "the person doing it", Kind: predicate.KindText, AsValue: true},
		predicate.Field{Ref: "actor.kind", Label: "their kind of account", Kind: predicate.KindChoice, Options: []predicate.Option{
			{Value: "human", Label: "human"},
			{Value: "plugin", Label: "plugin"},
			{Value: "service", Label: "service"},
		}},
	)
	return predicate.SliceSchema(fields)
}

func plainWords(name string) string { return strings.ReplaceAll(name, "_", " ") }

func conditionKind(c TableColumn) predicate.Kind {
	switch strings.ToLower(c.Type) {
	case "enum":
		return predicate.KindChoice
	case "int", "integer", "int32", "int64", "bigint", "smallint", "decimal", "numeric", "float", "float4", "float8", "double", "real", "money", "currency", "number":
		return predicate.KindNumber
	case "bool", "boolean":
		return predicate.KindFlag
	case "date", "time", "timestamptz", "timestamp":
		return predicate.KindDate
	}
	return predicate.KindText
}

// conditionKey is a stable comparison key for a condition, "" for none.
func conditionKey(n *predicate.Node) string {
	if n == nil {
		return ""
	}
	b, err := json.Marshal(n)
	if err != nil {
		return ""
	}
	return string(b)
}

func conditionEqual(a, b *predicate.Node) bool { return conditionKey(a) == conditionKey(b) }

func cloneNode(n *predicate.Node) *predicate.Node {
	if n == nil {
		return nil
	}
	cp := *n
	if n.Args != nil {
		cp.Args = append([]predicate.Node(nil), n.Args...)
	}
	if n.Arg != nil {
		arg := *n.Arg
		cp.Arg = &arg
	}
	return &cp
}

// SummarizeCondition renders a condition in plain words for a table.
func SummarizeCondition(n *predicate.Node, table ConditionTable) string {
	return summarizeCondition(n, ConditionSchema(table))
}

// summarizeCondition renders a condition in plain words using schema labels.
func summarizeCondition(n *predicate.Node, s predicate.Schema) string {
	if n == nil {
		return ""
	}
	labels := map[string]string{}
	if s != nil {
		for _, f := range s.Fields() {
			if f.Label != "" {
				labels[f.Ref] = f.Label
			}
		}
	}
	name := func(ref string) string {
		if l, ok := labels[ref]; ok {
			return l
		}
		return ref
	}
	var walk func(*predicate.Node) string
	walk = func(e *predicate.Node) string {
		switch e.Op {
		case predicate.OpAnd, predicate.OpOr:
			sep := " and "
			if e.Op == predicate.OpOr {
				sep = " or "
			}
			parts := make([]string, 0, len(e.Args))
			for i := range e.Args {
				parts = append(parts, walk(&e.Args[i]))
			}
			return strings.Join(parts, sep)
		case predicate.OpNot:
			if e.Arg != nil {
				return "not " + walk(e.Arg)
			}
			return "not"
		}
		word := map[string]string{
			predicate.OpEq: "is", predicate.OpNe: "is not",
			predicate.OpGt: "is more than", predicate.OpGte: "is at least",
			predicate.OpLt: "is less than", predicate.OpLte: "is at most",
			predicate.OpIn: "is any of", predicate.OpNotIn: "is none of",
			predicate.OpContains: "contains", predicate.OpEmpty: "is not set", predicate.OpNotEmpty: "is set",
		}[e.Op]
		if word == "" {
			word = e.Op
		}
		out := name(e.Ref) + " " + word
		switch e.Op {
		case predicate.OpEmpty, predicate.OpNotEmpty:
			return out
		}
		if ref, ok := predicate.ValueRef(e.Val); ok {
			out += " " + name(ref)
			return out
		}
		switch v := e.Val.(type) {
		case nil:
		case string:
			out += " " + v
		case []any:
			parts := make([]string, 0, len(v))
			for _, x := range v {
				parts = append(parts, plainValStr(x))
			}
			out += " " + strings.Join(parts, ", ")
		default:
			out += " " + plainValStr(v)
		}
		return out
	}
	return walk(n)
}

func plainValStr(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case json.Number:
		return t.String()
	case float64:
		return fmt.Sprintf("%v", t)
	case int:
		return fmt.Sprintf("%d", t)
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return ""
		}
		return string(b)
	}
}
