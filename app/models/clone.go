package models

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
)

// Clone returns a deep copy of d. Used by the designer's undo/redo
// history to snapshot the document before each mutation; the snapshot
// must be independent of the live document so subsequent edits don't
// retroactively rewrite past history entries.
//
// Property values inside NodeJSON.Props are kept by value when they're
// scalars or strings; slices and maps inside Props are deep-copied
// recursively so mutations on the live document don't bleed into the
// snapshot. Function values (impossible to deep-copy) round-trip
// identically — none are stored in Props today.
func (d *Document) Clone() *Document {
	if d == nil {
		return nil
	}
	out := &Document{
		Version: d.Version,
		Root:    cloneNode(d.Root),
	}
	out.Wires = append(out.Wires, d.Wires...)
	out.Datasets = append(out.Datasets, cloneDatasets(d.Datasets)...)
	out.RecordBindings = append(out.RecordBindings, cloneRecordBindings(d.RecordBindings)...)
	out.Conditions = cloneConditions(d.Conditions)
	out.Tables = append(out.Tables, cloneTables(d.Tables)...)
	out.Blobs = append(out.Blobs, cloneBlobs(d.Blobs)...)
	out.Files = append(out.Files, cloneFiles(d.Files)...)
	out.Series = append(out.Series, cloneSeries(d.Series)...)
	out.Tenants = append(out.Tenants, d.Tenants...)
	out.References = append(out.References, d.References...)
	if d.ShownGroups != nil {
		out.ShownGroups = append([]string{}, d.ShownGroups...)
	}
	if d.ShownTables != nil {
		out.ShownTables = append([]string{}, d.ShownTables...)
	}
	if d.HiddenGroups != nil {
		out.HiddenGroups = append([]string{}, d.HiddenGroups...)
	}
	if d.Pinned != nil {
		out.Pinned = append([]string{}, d.Pinned...)
	}
	if d.EdgeWaypoints != nil {
		out.EdgeWaypoints = make([]EdgeWaypoints, len(d.EdgeWaypoints))
		for i, w := range d.EdgeWaypoints {
			out.EdgeWaypoints[i] = w
			if w.Points != nil {
				// Keep an empty non-nil list empty: Equal tells nil from empty.
				out.EdgeWaypoints[i].Points = append([]NodePosition{}, w.Points...)
			}
		}
	}
	if d.ThemeIconOverrides != nil {
		out.ThemeIconOverrides = make(map[string]string, len(d.ThemeIconOverrides))
		for k, v := range d.ThemeIconOverrides {
			out.ThemeIconOverrides[k] = v
		}
	}
	out.Variants = append(out.Variants, cloneVariants(d.Variants)...)
	return out
}

// cloneVariants deep-copies the variant list: the FieldOverrides,
// InspectorFields, and Descendants slices are duplicated, so a snapshot —
// or a copy of a shipped built-in — shares no mutable state with the
// source. (A FieldOverride's Value is a value type — scalar, enum, or a
// theme.ColorValue/DimValue — so copying the slice element is a full
// copy; DescendantRule overrides get the same treatment one level down.)
func cloneVariants(in []catalog.Variant) []catalog.Variant {
	if len(in) == 0 {
		return nil
	}
	out := make([]catalog.Variant, len(in))
	for i, v := range in {
		out[i] = v
		out[i].FieldOverrides = append([]catalog.FieldOverride(nil), v.FieldOverrides...)
		out[i].InspectorFields = append([]string(nil), v.InspectorFields...)
		out[i].Descendants = cloneDescendantRules(v.Descendants)
	}
	return out
}

// cloneDescendantRules deep-copies a Descendants list: the rules and each
// rule's Overrides slice. Override Values are value types (see above).
func cloneDescendantRules(in []catalog.DescendantRule) []catalog.DescendantRule {
	if len(in) == 0 {
		return nil
	}
	out := make([]catalog.DescendantRule, len(in))
	for i, d := range in {
		out[i] = d
		out[i].Overrides = append([]catalog.FieldOverride(nil), d.Overrides...)
	}
	return out
}

// CloneNode returns a deep, independent copy of a node and its entire subtree:
// scalar / string Props pass by value while nested maps, slices, and child
// nodes are copied recursively. The copy keeps the original IDs — callers that
// need fresh IDs (e.g. the designer's Duplicate) reassign them afterwards.
func CloneNode(n NodeJSON) NodeJSON { return cloneNode(n) }

func cloneNode(n NodeJSON) NodeJSON {
	out := NodeJSON{
		Type: n.Type,
		ID:   n.ID,
	}
	if n.Props != nil {
		out.Props = make(map[string]interface{}, len(n.Props))
		for k, v := range n.Props {
			out.Props[k] = cloneValue(v)
		}
	}
	if len(n.Children) > 0 {
		out.Children = make([]NodeJSON, len(n.Children))
		for i := range n.Children {
			out.Children[i] = cloneNode(n.Children[i])
		}
	}
	return out
}

// cloneValue duplicates a Props value. Scalars and strings pass through;
// nested maps and slices recurse so mutations on the live tree don't
// bleed into the snapshot.
func cloneValue(v interface{}) interface{} {
	switch x := v.(type) {
	case map[string]interface{}:
		out := make(map[string]interface{}, len(x))
		for k, vv := range x {
			out[k] = cloneValue(vv)
		}
		return out
	case []interface{}:
		out := make([]interface{}, len(x))
		for i, vv := range x {
			out[i] = cloneValue(vv)
		}
		return out
	default:
		return v
	}
}

// cloneRecordBindings deep-copies the record-binding list: the Fields slice is
// duplicated so a snapshot is independent of later edits. Op is an interface
// value copied by value; Key and each field are value structs.
func cloneRecordBindings(in []RecordBinding) []RecordBinding {
	if len(in) == 0 {
		return nil
	}
	out := make([]RecordBinding, len(in))
	for i, rb := range in {
		out[i] = rb
		out[i].Fields = append([]RecordFieldBinding(nil), rb.Fields...)
		for j, f := range rb.Fields {
			if f.Func != nil {
				fn := *f.Func
				fn.Args = append([]string(nil), f.Func.Args...)
				out[i].Fields[j].Func = &fn
			}
		}
	}
	return out
}

// cloneDatasets deep-copies the dataset list: the Filter map, OrderBy slice,
// and Aggregate pointer are duplicated so a snapshot is independent of later
// edits. Op is an interface value (a function-free struct like ops.ListX{})
// copied by value.
func cloneDatasets(in []Dataset) []Dataset {
	if len(in) == 0 {
		return nil
	}
	out := make([]Dataset, len(in))
	for i, ds := range in {
		out[i] = ds
		if ds.Filter != nil {
			out[i].Filter = make(map[string]Ref, len(ds.Filter))
			for k, ref := range ds.Filter {
				out[i].Filter[k] = ref
			}
		}
		out[i].OrderBy = append([]OrderClause(nil), ds.OrderBy...)
		out[i].Columns = append([]ColumnBinding(nil), ds.Columns...)
		for j, c := range ds.Columns {
			if c.FilterSource != nil {
				fs := *c.FilterSource
				fs.EnumValues = append([]string(nil), c.FilterSource.EnumValues...)
				out[i].Columns[j].FilterSource = &fs
			}
			if c.Func != nil {
				fn := *c.Func
				fn.Args = append([]string(nil), c.Func.Args...)
				out[i].Columns[j].Func = &fn
			}
			if c.Values != nil {
				vv := *c.Values
				out[i].Columns[j].Values = &vv
			}
		}
		if ds.Aggregate != nil {
			agg := *ds.Aggregate
			out[i].Aggregate = &agg
		}
		if ds.Board != nil {
			spec := *ds.Board
			out[i].Board = &spec
		}
		if ds.Timeline != nil {
			spec := *ds.Timeline
			spec.Marks = append([]inputs.ValueIcon(nil), ds.Timeline.Marks...)
			out[i].Timeline = &spec
		}
		if ds.Schema != nil {
			out[i].Schema = ds.Schema.clone()
		}
		out[i].BoardLanes = append([]BoardLane(nil), ds.BoardLanes...)
		if ds.GraphLayout != nil {
			out[i].GraphLayout = make(map[string]NodePosition, len(ds.GraphLayout))
			for k, p := range ds.GraphLayout {
				out[i].GraphLayout[k] = p
			}
		}
		if ds.GraphPins != nil {
			pins := *ds.GraphPins
			out[i].GraphPins = &pins
		}
		if ds.UML != nil {
			spec := *ds.UML
			out[i].UML = &spec
		}
		if ds.UMLEdges != nil {
			edge := *ds.UMLEdges
			out[i].UMLEdges = &edge
			if len(ds.UMLEdges.SampleRows) > 0 {
				rows := make([]map[string]any, len(ds.UMLEdges.SampleRows))
				for j, r := range ds.UMLEdges.SampleRows {
					m := make(map[string]any, len(r))
					for k, v := range r {
						m[k] = v
					}
					rows[j] = m
				}
				out[i].UMLEdges.SampleRows = rows
			}
		}
		if ds.UML != nil {
			spec := *ds.UML
			out[i].UML = &spec
		}
		if ds.UMLEdges != nil {
			edge := *ds.UMLEdges
			out[i].UMLEdges = &edge
			if len(ds.UMLEdges.SampleRows) > 0 {
				rows := make([]map[string]any, len(ds.UMLEdges.SampleRows))
				for j, r := range ds.UMLEdges.SampleRows {
					m := make(map[string]any, len(r))
					for k, v := range r {
						m[k] = v
					}
					rows[j] = m
				}
				out[i].UMLEdges.SampleRows = rows
			}
		}
		if ds.Edge != nil {
			edge := *ds.Edge
			out[i].Edge = &edge
			if ds.Edge.Filter != nil {
				out[i].Edge.Filter = make(map[string]Ref, len(ds.Edge.Filter))
				for k, ref := range ds.Edge.Filter {
					out[i].Edge.Filter[k] = ref
				}
			}
			if len(ds.Edge.SampleRows) > 0 {
				rows := make([]map[string]any, len(ds.Edge.SampleRows))
				for j, r := range ds.Edge.SampleRows {
					m := make(map[string]any, len(r))
					for k, v := range r {
						m[k] = v
					}
					rows[j] = m
				}
				out[i].Edge.SampleRows = rows
			}
		}
		if ds.Create != nil {
			cs := CreateSpec{Fields: make(map[string]Ref, len(ds.Create.Fields))}
			for k, ref := range ds.Create.Fields {
				cs.Fields[k] = ref
			}
			out[i].Create = &cs
		}
		out[i].ItemBindings = append([]RecordFieldBinding(nil), ds.ItemBindings...)
		for j, b := range ds.ItemBindings {
			if b.Func != nil {
				fn := *b.Func
				fn.Args = append([]string(nil), b.Func.Args...)
				out[i].ItemBindings[j].Func = &fn
			}
		}
		out[i].ItemWires = append([]ItemWire(nil), ds.ItemWires...)
		for j, w := range ds.ItemWires {
			out[i].ItemWires[j].Args = append([]string(nil), w.Args...)
		}
		if len(ds.SampleRows) > 0 {
			rows := make([]map[string]any, len(ds.SampleRows))
			for j, r := range ds.SampleRows {
				m := make(map[string]any, len(r))
				for k, v := range r {
					m[k] = v
				}
				rows[j] = m
			}
			out[i].SampleRows = rows
		}
	}
	return out
}

func cloneTables(in []Table) []Table {
	if len(in) == 0 {
		return nil
	}
	out := make([]Table, len(in))
	for i, t := range in {
		out[i] = t
		out[i].Fields = append([]TableField(nil), t.Fields...)
		out[i].Functions = cloneFunctions(t.Functions)
		out[i].Subscribers = append([]Subscriber(nil), t.Subscribers...)
	}
	return out
}

func cloneBlobs(in []BlobNode) []BlobNode {
	if len(in) == 0 {
		return nil
	}
	out := make([]BlobNode, len(in))
	for i, b := range in {
		out[i] = b
		out[i].Fields = append([]TableField(nil), b.Fields...)
		out[i].Functions = cloneFunctions(b.Functions)
		out[i].Subscribers = append([]Subscriber(nil), b.Subscribers...)
	}
	return out
}

func cloneFiles(in []File) []File {
	if len(in) == 0 {
		return nil
	}
	out := make([]File, len(in))
	for i, f := range in {
		out[i] = f
		out[i].Fields = append([]TableField(nil), f.Fields...)
	}
	return out
}

func cloneSeries(in []Series) []Series {
	if len(in) == 0 {
		return nil
	}
	out := make([]Series, len(in))
	for i, s := range in {
		out[i] = s
		out[i].Fields = append([]TableField(nil), s.Fields...)
		out[i].Functions = cloneFunctions(s.Functions)
		out[i].Subscribers = append([]Subscriber(nil), s.Subscribers...)
	}
	return out
}

func cloneFunctions(in []Function) []Function {
	if len(in) == 0 {
		return nil
	}
	out := make([]Function, len(in))
	for i, f := range in {
		out[i] = f
		out[i].Params = append([]TableField(nil), f.Params...)
	}
	return out
}
