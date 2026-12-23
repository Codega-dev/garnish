package canvasedit

import (
	"fmt"
	"sort"
	"strings"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/propvalue"
	"example.com/garnish/app/widgetschema"
	glimcat "github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/datetime"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

type ApplyOptions struct {
	IsDropTarget func(string) bool
	NextID       func(string) string
}

func Check(reg *catalog.Registry, doc *models.Document, edits []Edit) error {
	if len(edits) == 0 {
		return fmt.Errorf("edit list is empty")
	}
	for i, e := range edits {
		if err := checkEdit(reg, doc, e, i+1); err != nil {
			return err
		}
	}
	return nil
}

func checkEdit(reg *catalog.Registry, doc *models.Document, e Edit, pos int) error {
	switch e.Op {
	case OpInsert:
		if e.Widget == "" {
			return fmt.Errorf("edit %d: missing widget", pos)
		}
		entry := reg.Get(e.Widget)
		if entry == nil {
			return fmt.Errorf("edit %d: unknown widget %q; allowed: %s", pos, e.Widget, join(sortedTypes(reg)))
		}
		base := entry.Type
		if e.Variant != "" {
			if _, ok := glimcat.LookupVariant(base, e.Variant); !ok {
				return fmt.Errorf("edit %d: unknown variant %q for %s; allowed: %s", pos, e.Variant, base, join(sortedVariants(base)))
			}
		}
		for _, fv := range e.Fields {
			if err := checkField(reg, base, fv, pos); err != nil {
				return err
			}
		}
		if e.Parent == "" {
			return fmt.Errorf("edit %d: missing parent", pos)
		}
		if doc.FindByID(e.Parent) == nil {
			return fmt.Errorf("edit %d: unknown parent %q", pos, e.Parent)
		}
	case OpSetVariant:
		if e.Node == "" {
			return fmt.Errorf("edit %d: missing node", pos)
		}
		node := doc.FindByID(e.Node)
		if node == nil {
			return fmt.Errorf("edit %d: unknown node %q", pos, e.Node)
		}
		base := node.Type
		if e.Variant == "" {
			return fmt.Errorf("edit %d: missing variant for %s", pos, base)
		}
		if _, ok := glimcat.LookupVariant(base, e.Variant); !ok {
			return fmt.Errorf("edit %d: unknown variant %q for %s; allowed: %s", pos, e.Variant, base, join(sortedVariants(base)))
		}
	case OpSetField:
		if e.Node == "" {
			return fmt.Errorf("edit %d: missing node", pos)
		}
		node := doc.FindByID(e.Node)
		if node == nil {
			return fmt.Errorf("edit %d: unknown node %q", pos, e.Node)
		}
		base := node.Type
		if e.Field == "" {
			return fmt.Errorf("edit %d: missing field", pos)
		}
		fs, _, ok := fieldByName(reg, base, e.Field)
		if !ok {
			return fmt.Errorf("edit %d: unknown field %q for %s; allowed: %s", pos, e.Field, base, join(sortedFields(reg, base)))
		}
		if _, err := glimcat.DecodeFieldValue(fs, e.Value); err != nil {
			return fmt.Errorf("edit %d: invalid value %q for field %q on %s: %v", pos, e.Value, e.Field, base, err)
		}
	case OpMove:
		if e.Node == "" {
			return fmt.Errorf("edit %d: missing node", pos)
		}
		node := doc.FindByID(e.Node)
		if node == nil {
			return fmt.Errorf("edit %d: unknown node %q", pos, e.Node)
		}
		if e.Node == doc.Root.ID {
			return fmt.Errorf("edit %d: cannot move the root node", pos)
		}
		if e.Parent == "" {
			return fmt.Errorf("edit %d: missing parent", pos)
		}
		if doc.FindByID(e.Parent) == nil {
			return fmt.Errorf("edit %d: unknown parent %q", pos, e.Parent)
		}
		if e.Node == e.Parent || canvasMoveNodeInSubtree(doc, e.Node, e.Parent) {
			return fmt.Errorf("edit %d: cannot move node %q into its own subtree", pos, e.Node)
		}
	case OpDelete:
		if e.Node == "" {
			return fmt.Errorf("edit %d: missing node", pos)
		}
		if e.Node == doc.Root.ID {
			return fmt.Errorf("edit %d: cannot delete the root node", pos)
		}
		if doc.FindByID(e.Node) == nil {
			return fmt.Errorf("edit %d: unknown node %q", pos, e.Node)
		}
	default:
		return fmt.Errorf("edit %d: unknown op %q", pos, e.Op)
	}
	return nil
}

func checkField(reg *catalog.Registry, base string, fv FieldValue, pos int) error {
	fs, _, ok := fieldByName(reg, base, fv.Field)
	if !ok {
		return fmt.Errorf("edit %d: unknown field %q for %s; allowed: %s", pos, fv.Field, base, join(sortedFields(reg, base)))
	}
	if _, err := glimcat.DecodeFieldValue(fs, fv.Value); err != nil {
		return fmt.Errorf("edit %d: invalid value %q for field %q on %s: %v", pos, fv.Value, fv.Field, base, err)
	}
	return nil
}

func Apply(reg *catalog.Registry, doc *models.Document, edits []Edit, opts ...ApplyOptions) (Applied, error) {
	var opt ApplyOptions
	if len(opts) > 0 {
		opt = opts[0]
	}
	if len(edits) == 0 {
		return Applied{}, fmt.Errorf("edit list is empty")
	}
	if err := Check(reg, doc, edits); err != nil {
		return Applied{}, err
	}

	backup := doc.Clone()
	applied := Applied{Nodes: []string{}, Inserted: []string{}}
	changedSet := map[string]bool{}
	addChanged := func(id string) {
		if id == "" || changedSet[id] {
			return
		}
		changedSet[id] = true
		applied.Nodes = append(applied.Nodes, id)
	}
	styleBefore := map[string]map[string]bool{}
	captureStyle := func(node *models.NodeJSON) {
		if node == nil {
			return
		}
		if _, ok := styleBefore[node.ID]; ok {
			return
		}
		styleBefore[node.ID] = styleOwnSet(reg, node)
	}

	restore := func() {
		*doc = *backup
	}

	isDrop := opt.IsDropTarget
	if isDrop == nil {
		isDrop = func(parentID string) bool {
			if parentID == doc.Root.ID {
				return true
			}
			n := doc.FindByID(parentID)
			if n == nil {
				return false
			}
			e := reg.Get(n.Type)
			if e == nil || !e.AcceptsChildren {
				return false
			}
			if n.Type == "Splitter" && len(n.Children) >= 2 {
				return false
			}
			return true
		}
	}
	nextID := opt.NextID
	if nextID == nil {
		nextID = func(typ string) string { return nextNodeID(doc, typ) }
	}

	for i, e := range edits {
		switch e.Op {
		case OpInsert:
			entry := reg.Get(e.Widget)
			if entry == nil {
				restore()
				return Applied{}, fmt.Errorf("edit %d: unknown widget %q", i+1, e.Widget)
			}
			if !isDrop(e.Parent) {
				restore()
				return Applied{}, fmt.Errorf("edit %d: parent %q is not a drop target", i+1, e.Parent)
			}
			props := map[string]interface{}{}
			for k, v := range reg.DefaultProps(e.Widget) {
				props[k] = v
			}
			if e.Variant != "" {
				props["VariantName"] = e.Variant
			}
			for _, fv := range e.Fields {
				fs, _, _ := fieldByName(reg, e.Widget, fv.Field)
				val, _ := glimcat.DecodeFieldValue(fs, fv.Value)
				props[fv.Field] = val
			}
			newID := nextID(e.Widget)
			node := models.NodeJSON{Type: e.Widget, ID: newID, Props: props}
			if !doc.InsertChild(e.Parent, e.Index, node) {
				restore()
				return Applied{}, fmt.Errorf("edit %d: failed to insert %s into %s", i+1, e.Widget, e.Parent)
			}
			styleBefore[newID] = map[string]bool{}
			addChanged(newID)
			applied.Inserted = append(applied.Inserted, newID)

		case OpSetVariant:
			node := doc.FindByID(e.Node)
			captureStyle(node)
			if node.Props == nil {
				node.Props = map[string]interface{}{}
			}
			node.Props["VariantName"] = e.Variant
			addChanged(e.Node)

		case OpSetField:
			node := doc.FindByID(e.Node)
			captureStyle(node)
			fs, _, _ := fieldByName(reg, node.Type, e.Field)
			val, _ := glimcat.DecodeFieldValue(fs, e.Value)
			if node.Props == nil {
				node.Props = map[string]interface{}{}
			}
			node.Props[e.Field] = val
			addChanged(e.Node)

		case OpMove:
			node := doc.FindByID(e.Node)
			captureStyle(node)
			if e.Node == doc.Root.ID {
				restore()
				return Applied{}, fmt.Errorf("edit %d: cannot move the root node", i+1)
			}
			if e.Node == e.Parent || canvasMoveNodeInSubtree(doc, e.Node, e.Parent) {
				restore()
				return Applied{}, fmt.Errorf("edit %d: cannot move node %q into its own subtree", i+1, e.Node)
			}
			if doc.FindByID(e.Parent) == nil {
				restore()
				return Applied{}, fmt.Errorf("edit %d: unknown parent %q", i+1, e.Parent)
			}
			if !isDrop(e.Parent) {
				restore()
				return Applied{}, fmt.Errorf("edit %d: parent %q is not a drop target", i+1, e.Parent)
			}
			snapshot := doc.Clone()
			nodeCopyPtr := snapshot.FindByID(e.Node)
			if nodeCopyPtr == nil {
				restore()
				return Applied{}, fmt.Errorf("edit %d: node %q disappeared", i+1, e.Node)
			}
			nodeCopy := *nodeCopyPtr
			origParentID := canvasDocFindParentID(&doc.Root, e.Node)
			origIndex := -1
			if origParent := doc.FindByID(origParentID); origParent != nil {
				for j := range origParent.Children {
					if origParent.Children[j].ID == e.Node {
						origIndex = j
						break
					}
				}
			}
			doc.RemoveByID(e.Node)
			if !doc.InsertChild(e.Parent, e.Index, nodeCopy) {
				if origIndex >= 0 {
					_ = doc.InsertChild(origParentID, origIndex, nodeCopy)
				}
				restore()
				return Applied{}, fmt.Errorf("edit %d: failed to move %q into %q", i+1, e.Node, e.Parent)
			}
			pruneEmptyStructuralContainersDoc(doc)
			addChanged(e.Node)

		case OpDelete:
			node := doc.FindByID(e.Node)
			captureStyle(node)
			if e.Node == doc.Root.ID {
				restore()
				return Applied{}, fmt.Errorf("edit %d: cannot delete the root node", i+1)
			}
			if doc.FindByID(e.Node) == nil {
				restore()
				return Applied{}, fmt.Errorf("edit %d: unknown node %q", i+1, e.Node)
			}
			deleted := models.SubtreeIDs(node)
			doc.RemoveByID(e.Node)
			doc.PruneRefs(deleted)
			pruneEmptyStructuralContainersDoc(doc)
			addChanged(e.Node)
		}
	}

	for _, id := range applied.Nodes {
		node := doc.FindByID(id)
		if node == nil {
			continue
		}
		NearestVariant(reg, node)
	}

	for _, id := range applied.Nodes {
		node := doc.FindByID(id)
		if node == nil {
			continue
		}
		before := styleBefore[id]
		if before == nil {
			before = map[string]bool{}
		}
		for _, fieldName := range styleFieldNames(reg, node.Type) {
			if _, ok := node.Props[fieldName]; !ok {
				continue
			}
			if before[fieldName] {
				continue
			}
			restore()
			return Applied{}, ErrNeedsVariant{Node: id, Widget: node.Type, Field: fieldName}
		}
	}

	return applied, nil
}

func NearestVariant(reg *catalog.Registry, node *models.NodeJSON) string {
	if node == nil {
		return ""
	}
	base := node.Type
	variants := glimcat.VariantsFor(base)
	current := ""
	if node.Props != nil {
		if v, ok := node.Props["VariantName"].(string); ok {
			current = v
		}
	}
	effective := EffectiveFields(reg, node)

	type candidate struct {
		variant glimcat.Variant
		index   int
	}
	var candidates []candidate
	for i, v := range variants {
		ok := true
		for _, o := range v.FieldOverrides {
			ev, has := effective[o.Field]
			if !has || !equalValue(ev, o.Value) {
				ok = false
				break
			}
		}
		if ok {
			candidates = append(candidates, candidate{variant: v, index: i})
		}
	}
	if len(candidates) == 0 {
		return current
	}
	maxOverrides := -1
	for _, c := range candidates {
		if len(c.variant.FieldOverrides) > maxOverrides {
			maxOverrides = len(c.variant.FieldOverrides)
		}
	}
	var tied []candidate
	for _, c := range candidates {
		if len(c.variant.FieldOverrides) == maxOverrides {
			tied = append(tied, c)
		}
	}
	chosen := tied[0]
	for _, c := range tied {
		if c.variant.Name == current {
			chosen = c
			break
		}
	}
	if node.Props == nil {
		node.Props = map[string]interface{}{}
	}
	node.Props["VariantName"] = chosen.variant.Name
	for _, o := range chosen.variant.FieldOverrides {
		if val, ok := node.Props[o.Field]; ok && equalValue(val, o.Value) {
			delete(node.Props, o.Field)
		}
	}
	return chosen.variant.Name
}

func EffectiveFields(reg *catalog.Registry, node *models.NodeJSON) map[string]any {
	out := map[string]any{}
	if node == nil {
		return out
	}
	base := node.Type
	current := ""
	if node.Props != nil {
		if v, ok := node.Props["VariantName"].(string); ok {
			current = v
		}
	}
	if current != "" {
		if v, ok := glimcat.LookupVariant(base, current); ok {
			for _, o := range v.FieldOverrides {
				out[o.Field] = o.Value
			}
		}
	}
	if node.Props != nil {
		for k, v := range node.Props {
			if k == "VariantName" {
				continue
			}
			if _, _, ok := fieldByName(reg, base, k); ok {
				out[k] = v
			}
		}
	}
	return out
}

func styleOwnSet(reg *catalog.Registry, node *models.NodeJSON) map[string]bool {
	out := map[string]bool{}
	if node == nil || node.Props == nil {
		return out
	}
	for _, name := range styleFieldNames(reg, node.Type) {
		if _, ok := node.Props[name]; ok {
			out[name] = true
		}
	}
	return out
}

func styleFieldNames(reg *catalog.Registry, typ string) []string {
	names := []string{}
	if w, ok := glimcat.Get(typ); ok {
		for _, f := range w.Style {
			names = append(names, f.Name)
		}
		return names
	}
	if e := reg.Get(typ); e != nil {
		// ConfigFields carry no group; cannot identify Style fields.
	}
	return names
}

func fieldByName(reg *catalog.Registry, typ, name string) (glimcat.FieldSpec, string, bool) {
	if w, ok := glimcat.Get(typ); ok {
		if fs, ok := w.LookupField(name); ok {
			return fs, w.Group(name), true
		}
		return glimcat.FieldSpec{}, "", false
	}
	if e := reg.Get(typ); e != nil {
		for _, fs := range e.ConfigFields {
			if fs.Name == name {
				return fs, "", true
			}
		}
	}
	return glimcat.FieldSpec{}, "", false
}

func sortedTypes(reg *catalog.Registry) []string {
	out := append([]string(nil), reg.Types()...)
	sort.Strings(out)
	return out
}

func sortedVariants(base string) []string {
	names := glimcat.Variants(base)
	sort.Strings(names)
	return names
}

func sortedFields(reg *catalog.Registry, typ string) []string {
	names := []string{}
	for _, fs := range declaredFields(reg, typ) {
		names = append(names, fs.Name)
	}
	sort.Strings(names)
	return names
}

func declaredFields(reg *catalog.Registry, typ string) []glimcat.FieldSpec {
	if w, ok := glimcat.Get(typ); ok {
		return w.AllFields()
	}
	if e := reg.Get(typ); e != nil {
		return e.ConfigFields
	}
	return nil
}

func join(names []string) string {
	return strings.Join(names, ", ")
}

func nextNodeID(doc *models.Document, typ string) string {
	seq := 0
	for {
		seq++
		cand := fmt.Sprintf("%s%d", typ, seq)
		if doc.FindByID(cand) == nil {
			return cand
		}
	}
}

func canvasMoveNodeInSubtree(doc *models.Document, ancestorID, queryID string) bool {
	anc := doc.FindByID(ancestorID)
	if anc == nil {
		return false
	}
	return canvasDocHasDescendant(anc, queryID)
}

func canvasDocHasDescendant(n *models.NodeJSON, id string) bool {
	for i := range n.Children {
		if n.Children[i].ID == id {
			return true
		}
		if canvasDocHasDescendant(&n.Children[i], id) {
			return true
		}
	}
	return false
}

func canvasDocFindParentID(node *models.NodeJSON, targetID string) string {
	for i := range node.Children {
		if node.Children[i].ID == targetID {
			return node.ID
		}
		if found := canvasDocFindParentID(&node.Children[i], targetID); found != "" {
			return found
		}
	}
	return ""
}

func pruneEmptyStructuralContainersDoc(doc *models.Document) {
	for {
		victim := ""
		var walk func(*models.NodeJSON)
		walk = func(n *models.NodeJSON) {
			for i := range n.Children {
				ch := &n.Children[i]
				if victim != "" {
					return
				}
				if isStructuralID(ch.ID) && len(ch.Children) == 0 {
					victim = ch.ID
					return
				}
				walk(ch)
			}
		}
		walk(&doc.Root)
		if victim == "" {
			return
		}
		doc.RemoveByID(victim)
	}
}

func isStructuralID(id string) bool {
	return strings.HasPrefix(id, "_")
}

func equalValue(a, b any) bool {
	if propvalue.Equal(a, b) {
		return true
	}
	af, oka := asFloat(a)
	bf, okb := asFloat(b)
	if oka && okb {
		return af == bf
	}
	return equalStructuralValue(a, b)
}

// equalStructuralValue compares the uncomparable catalog value shapes
// propvalue.Equal leaves to its == fallback: slices of typed enums and the
// structs that hold slices or callback functions. It follows reflect.DeepEqual
// for those shapes (nil differs from empty, non-nil funcs are never equal).
func equalStructuralValue(a, b any) bool {
	switch x := a.(type) {
	case []datetime.CalendarView:
		y, ok := b.([]datetime.CalendarView)
		return ok && sameSlice(x, y)
	case []datetime.ClockView:
		y, ok := b.([]datetime.ClockView)
		return ok && sameSlice(x, y)
	case []datetime.DurationUnit:
		y, ok := b.([]datetime.DurationUnit)
		return ok && sameSlice(x, y)
	case datetime.Constraints:
		y, ok := b.(datetime.Constraints)
		return ok && x.Min == y.Min && x.Max == y.Max &&
			x.DisablePast == y.DisablePast && x.DisableFuture == y.DisableFuture &&
			x.ShouldDisableDay == nil && y.ShouldDisableDay == nil &&
			x.ShouldDisableMonth == nil && y.ShouldDisableMonth == nil &&
			x.ShouldDisableYear == nil && y.ShouldDisableYear == nil &&
			x.ShouldDisableTime == nil && y.ShouldDisableTime == nil
	case render.Gradient:
		y, ok := b.(render.Gradient)
		return ok && x.Start == y.Start && x.End == y.End &&
			x.Direction == y.Direction && x.Angle == y.Angle &&
			sameSlice(x.Stops, y.Stops)
	case theme.GradientValue:
		y, ok := b.(theme.GradientValue)
		return ok && x.Angle == y.Angle && sameSlice(x.Stops, y.Stops)
	}
	return false
}

func sameSlice[T comparable](a, b []T) bool {
	if (a == nil) != (b == nil) || len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func asFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case bool:
		return 0, false
	case float32:
		return float64(n), true
	case float64:
		return n, true
	}
	if n, ok := widgetschema.EnumInt(v); ok {
		return float64(n), true
	}
	return 0, false
}
