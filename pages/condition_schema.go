package pages

import (
	"sort"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/predicate"
)

// conditionSchema is the ref provider for an inspector field's conditions,
// scoped by where the field lives:
//
//   - a per-row field (a table's row fill) compares the row: the live table's
//     columns and its state flags (Tree.RowSchema);
//   - a widget-level field compares the page: every other widget's bindable
//     outputs ("<id>.<output>"), and the columns of the record its widget's
//     enclosing record scope shows ("record.<column>").
//
// Anything the provider does not list cannot be picked, and the generated
// bindConditions resolves exactly these refs.
func (d *Designer) conditionSchema(nodeID string, perRow bool) predicate.Schema {
	if d.canvas == nil {
		return nil
	}
	doc := d.canvas.Doc()
	if doc == nil {
		return nil
	}
	if perRow {
		if tt := treeOf(d.liveWidget(nodeID)); tt != nil {
			return tt.RowSchema()
		}
		return nil
	}
	var fields []predicate.Field
	var walk func(n *models.NodeJSON)
	walk = func(n *models.NodeJSON) {
		if n.ID != nodeID && n.ID != doc.Root.ID {
			fields = append(fields, d.widgetOutputFields(n)...)
		}
		for i := range n.Children {
			walk(&n.Children[i])
		}
	}
	walk(&doc.Root)
	sort.SliceStable(fields, func(i, j int) bool { return fields[i].Ref < fields[j].Ref })

	if scope := enclosingRecordScope(doc, nodeID); scope != nil {
		for _, c := range d.schemaColumnsFor(scope.QueryField()) {
			if c.IsFK {
				continue
			}
			f := models.SchemaField{Field: c.Name, Kind: conditionKindFor(c)}
			pf := predicate.Field{
				Ref: models.RecordRefPrefix + c.Name, Label: "record " + humanizeField(c.Name),
				Kind: models.PredicateKind(f.Kind), Group: "Record",
			}
			if f.Kind == models.SchemaKindChoice {
				for _, v := range c.EnumValues {
					pf.Options = append(pf.Options, predicate.Option{Value: v, Label: v})
				}
			}
			fields = append(fields, pf)
		}
	}
	return predicate.SliceSchema(fields)
}

// widgetOutputFields lists one widget's bindable outputs as condition refs.
// A selector's value is a choice over its options, when it has them.
func (d *Designer) widgetOutputFields(n *models.NodeJSON) []predicate.Field {
	e := d.registry.Get(n.Type)
	if e == nil {
		return nil
	}
	var out []predicate.Field
	for _, o := range e.Outputs {
		pf := predicate.Field{
			Ref: n.ID + "." + o.Field, Label: n.ID + " " + o.Field,
			Kind: outputKind(o.Type), Group: "Widgets",
		}
		if cb, ok := d.liveWidget(n.ID).(*inputs.ComboBox); ok && o.Field == "value" {
			if opts := cb.Options(); len(opts) > 0 {
				pf.Kind = predicate.KindChoice
				for _, v := range opts {
					pf.Options = append(pf.Options, predicate.Option{Value: v, Label: v})
				}
			}
		}
		out = append(out, pf)
	}
	return out
}

// outputKind maps a bindable output's Go type to the kind a condition
// compares it as.
func outputKind(goType string) predicate.Kind {
	switch goType {
	case "bool":
		return predicate.KindFlag
	case "int", "int64", "float64", "float32":
		return predicate.KindNumber
	case "time.Time":
		return predicate.KindDate
	}
	return predicate.KindText
}

// liveWidget is the canvas's built widget for a node, nil when absent.
func (d *Designer) liveWidget(id string) core.Widget {
	if d.canvas == nil {
		return nil
	}
	if cn := d.canvas.FindCanvasNode(id); cn != nil {
		return cn.Widget
	}
	return nil
}

func treeOf(w core.Widget) *inputs.Tree {
	switch t := w.(type) {
	case *inputs.Tree:
		return t
	case interface{ Tree() *inputs.Tree }:
		return t.Tree()
	}
	return nil
}
