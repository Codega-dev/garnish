package pages

import (
	"errors"
	"fmt"
	"strings"

	"example.com/garnish/app/canvasedit"
	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/voicecmd"
	"example.com/garnish/widgets"
	glimcat "github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// outlineFullLimit is the largest document Outline renders whole; past it the
// outline narrows to the pointed-at and selected widgets' neighbourhood.
const outlineFullLimit = 400

// outlineDescendantDepth is how many levels below each seed a partial outline
// keeps.
const outlineDescendantDepth = 2

// VoiceSurface is the designer's voicecmd.Surface: the active canvas is the
// surface spoken commands act on. Nil when no canvas is open — a command then
// goes to the chat session instead.
func (d *Designer) VoiceSurface() voicecmd.Surface {
	if d == nil || d.canvas == nil {
		return nil
	}
	return &designerSurface{d: d}
}

// designerSurface is one command's view of the designer. The controller asks
// for the surface once per command, so the targets it resolved (every TargetAt
// and the Selected) accumulate here and the Outline narrows around them.
type designerSurface struct {
	d       *Designer
	targets []voicecmd.Target
}

func (s *designerSurface) remember(t voicecmd.Target) {
	s.targets = append(s.targets, t)
}

// TargetAt converts the window point into the canvas's event space and
// resolves the widget under it plus where an insert at the point would go.
// False when the point is outside the canvas.
func (s *designerSurface) TargetAt(x, y int) (voicecmd.Target, bool) {
	c := s.d.ActiveCanvas()
	if c == nil {
		return voicecmd.Target{}, false
	}
	pt := render.Point{X: x, Y: y}
	if !c.Bounds().ContainsPoint(pt) {
		return voicecmd.Target{}, false
	}
	pos := dispatch.CursorInWidgetSpace(c, render.ScreenPoint{X: x, Y: y})
	id, ok := c.NodeAt(pos)
	if !ok {
		return voicecmd.Target{}, false
	}
	t := s.targetFor(c, id)
	parentID, index, _ := c.ProbeDrop(pos, "")
	t.ParentID, t.ParentType, t.Index = insertSpot(c, parentID, index)
	s.remember(t)
	return t, true
}

// Selected resolves the canvas's current selection the same way TargetAt
// resolves a point: the widget, and the insert position its own slot in the
// document stands for.
func (s *designerSurface) Selected() (voicecmd.Target, bool) {
	c := s.d.ActiveCanvas()
	if c == nil {
		return voicecmd.Target{}, false
	}
	node := c.SelectedNode()
	if node == nil {
		return voicecmd.Target{}, false
	}
	t := s.targetFor(c, node.ID)
	doc := c.Doc()
	if parent, idx := findParent(doc, node.ID); parent != nil {
		t.ParentID, t.ParentType, t.Index = parent.ID, parent.Type, idx
	} else {
		// The document root is selected: an insert goes at the top level.
		t.ParentID, t.ParentType, t.Index = doc.Root.ID, doc.Root.Type, len(doc.Root.Children)
	}
	s.remember(t)
	return t, true
}

// targetFor renders one document node as a Target's widget part.
func (s *designerSurface) targetFor(c *widgets.Canvas, id string) voicecmd.Target {
	t := voicecmd.Target{NodeID: id}
	node := c.Doc().FindByID(id)
	if node == nil {
		return t
	}
	t.Type = node.Type
	t.Variant = currentVariantName(node, catalog.VariantsInfo(node.Type))
	t.Text = nodeText(node)
	return t
}

// Outline renders the page: one line per document node, indented by depth,
// carrying the id, the type, the variant when set and the node's text or
// label field in quotes when it has one. The whole document up to
// outlineFullLimit nodes; past it, the ancestors, siblings and
// outlineDescendantDepth levels of descendants of each target and the
// selection, with a first line saying the outline is partial.
func (s *designerSurface) Outline() string {
	c := s.d.ActiveCanvas()
	if c == nil {
		return ""
	}
	entries := walkDoc(c.Doc())
	var b strings.Builder
	if len(entries) <= outlineFullLimit {
		for _, e := range entries {
			writeOutlineLine(&b, e.node, e.depth)
		}
		return b.String()
	}
	keep := s.outlineKeep(entries)
	kept := 0
	for _, e := range entries {
		if keep[e.node.ID] {
			kept++
			writeOutlineLine(&b, e.node, e.depth)
		}
	}
	head := fmt.Sprintf("Outline is partial: %d of %d nodes — the ancestors, siblings and %d levels of descendants of each pointed-at and selected widget.\n",
		kept, len(entries), outlineDescendantDepth)
	return head + b.String()
}

// outlineKeep is the set of node ids a partial outline shows: each target's
// and the selection's ancestors, siblings and descendants within
// outlineDescendantDepth levels.
func (s *designerSurface) outlineKeep(entries []outlineEntry) map[string]bool {
	parentOf := map[string]string{}
	childrenOf := map[string][]string{}
	for _, e := range entries {
		parentOf[e.node.ID] = e.parent
		if e.parent != "" {
			childrenOf[e.parent] = append(childrenOf[e.parent], e.node.ID)
		}
	}
	seeds := map[string]bool{}
	for _, t := range s.targets {
		if t.NodeID != "" {
			seeds[t.NodeID] = true
		}
	}
	keep := map[string]bool{}
	mark := func(id string) {
		if _, ok := parentOf[id]; ok {
			keep[id] = true
		}
	}
	for seed := range seeds {
		mark(seed)
		for a := parentOf[seed]; a != ""; a = parentOf[a] {
			mark(a)
		}
		for _, sib := range childrenOf[parentOf[seed]] {
			mark(sib)
		}
		for _, ch := range childrenOf[seed] {
			mark(ch)
			if outlineDescendantDepth > 1 {
				for _, gc := range childrenOf[ch] {
					mark(gc)
				}
			}
		}
	}
	return keep
}

// Catalog renders what may be inserted and, for the requested types, every
// declared field with its kind, its enum options and the node's current
// value. One line per insertable palette type: type, description, variant
// names and data field names. Style-group fields are never listed — a spoken
// command reaches a look through a variant, never through raw style.
func (s *designerSurface) Catalog(types []string) string {
	var b strings.Builder
	for _, typ := range s.d.paletteTypes {
		w, ok := glimcat.Get(typ)
		if !ok {
			continue
		}
		fmt.Fprintf(&b, "%s — %s", w.Name, w.Summary)
		if vs := catalog.Variants(typ); len(vs) > 0 {
			fmt.Fprintf(&b, " — variants: %s", strings.Join(vs, ", "))
		}
		if names := fieldNames(w.Fields); len(names) > 0 {
			fmt.Fprintf(&b, " — fields: %s", strings.Join(names, ", "))
		}
		b.WriteString("\n")
	}
	for _, typ := range types {
		w, ok := glimcat.Get(typ)
		if !ok {
			continue
		}
		fmt.Fprintf(&b, "%s:\n", typ)
		node := s.firstNodeOfType(typ)
		for _, f := range w.Fields {
			writeCatalogField(&b, f, node)
		}
		for _, f := range w.Features {
			writeCatalogField(&b, f, node)
		}
	}
	return b.String()
}

// firstNodeOfType is the document's first node of the type, the node whose
// current field values the catalog reports.
func (s *designerSurface) firstNodeOfType(typ string) *models.NodeJSON {
	c := s.d.ActiveCanvas()
	if c == nil {
		return nil
	}
	for _, e := range walkDoc(c.Doc()) {
		if e.node.Type == typ {
			return e.node
		}
	}
	return nil
}

// Apply is the canvas's own edit application: check, apply, rebuild, select,
// record the undo snapshot and fire the mutation hooks.
func (s *designerSurface) Apply(edits []canvasedit.Edit, label string) (canvasedit.Applied, error) {
	c := s.d.ActiveCanvas()
	if c == nil {
		return canvasedit.Applied{}, errors.New("voice: there is no canvas to edit")
	}
	return c.ApplyEdits(edits, label)
}

// OfferVariant selects the node, raises the side panel's Variants tab and
// points the Variants panel at the node's widget and current variant. It
// creates nothing: making the variant is the person's move from there.
func (s *designerSurface) OfferVariant(nodeID string) {
	c := s.d.ActiveCanvas()
	if c == nil {
		return
	}
	node := c.Doc().FindByID(nodeID)
	if node == nil {
		return
	}
	c.SelectNode(nodeID)
	s.showVariantsTab()
	if s.d.variantsPanel == nil {
		return
	}
	infos := catalog.VariantsInfo(node.Type)
	if len(infos) == 0 {
		s.d.variantsPanel.SetBase(node.Type)
		return
	}
	name := currentVariantName(node, infos)
	if name == "" {
		name = infos[0].Name
	}
	s.d.variantsPanel.SetVariant(node.Type, name)
}

// showVariantsTab raises the side panel's Variants tab, found by its header
// button's id so a re-skin that reorders the tabs stays correct.
func (s *designerSurface) showVariantsTab() {
	tabs, _ := core.FindByID(s.d, "canvas-page-side-tabs").(*inputs.TabView)
	if tabs == nil {
		return
	}
	const want = "canvas-page-side-tabs_tab_Variants"
	for i := 0; i < tabs.RailLen(); i++ {
		if btn := tabs.HeaderButton(i); btn != nil && btn.ID() == want {
			tabs.Select(i)
			return
		}
	}
}

// insertSpot resolves a ProbeDrop parent into the Target's insert position,
// falling back to the document root when the probe named none.
func insertSpot(c *widgets.Canvas, parentID string, index int) (string, string, int) {
	doc := c.Doc()
	if parentID == "" {
		parentID = doc.Root.ID
	}
	parentType := ""
	if parent := doc.FindByID(parentID); parent != nil {
		parentType = parent.Type
	}
	return parentID, parentType, index
}

// nodeText is the node's text or label field, quoted in the prompt when set.
func nodeText(node *models.NodeJSON) string {
	if t := readStringProp(node, "Text", ""); t != "" {
		return t
	}
	return readStringProp(node, "Label", "")
}

// findParent locates id's document parent and the id's slot among its
// children. The root has no parent.
func findParent(doc *models.Document, id string) (*models.NodeJSON, int) {
	var walk func(n *models.NodeJSON) (*models.NodeJSON, int)
	walk = func(n *models.NodeJSON) (*models.NodeJSON, int) {
		for i := range n.Children {
			ch := &n.Children[i]
			if ch.ID == id {
				return n, i
			}
			if p, idx := walk(ch); p != nil {
				return p, idx
			}
		}
		return nil, 0
	}
	return walk(&doc.Root)
}

// outlineEntry is one document node in outline order.
type outlineEntry struct {
	node   *models.NodeJSON
	depth  int
	parent string
}

// walkDoc flattens the document in child order, the root first.
func walkDoc(doc *models.Document) []outlineEntry {
	var out []outlineEntry
	var walk func(n *models.NodeJSON, depth int, parent string)
	walk = func(n *models.NodeJSON, depth int, parent string) {
		out = append(out, outlineEntry{node: n, depth: depth, parent: parent})
		for i := range n.Children {
			walk(&n.Children[i], depth+1, n.ID)
		}
	}
	walk(&doc.Root, 0, "")
	return out
}

// writeOutlineLine renders one outline node: id, type, variant when set, and
// the text or label field in quotes when it has one.
func writeOutlineLine(b *strings.Builder, node *models.NodeJSON, depth int) {
	b.WriteString(strings.Repeat("  ", depth))
	fmt.Fprintf(b, "%s (%s", node.ID, node.Type)
	if v := currentVariantName(node, catalog.VariantsInfo(node.Type)); v != "" {
		fmt.Fprintf(b, ", variant %s", v)
	}
	if txt := nodeText(node); txt != "" {
		fmt.Fprintf(b, ", %q", txt)
	}
	b.WriteString(")\n")
}

func fieldNames(specs []glimcat.FieldSpec) []string {
	var out []string
	for _, f := range specs {
		out = append(out, f.Name)
	}
	return out
}

// writeCatalogField renders one requested type's declared field: its name,
// kind, enum options, and the node's current value when a node of the type
// exists.
func writeCatalogField(b *strings.Builder, f glimcat.FieldSpec, node *models.NodeJSON) {
	fmt.Fprintf(b, "  %s (%s)", f.Name, fieldKindName(f.Type))
	if len(f.Options) > 0 {
		var labels []string
		for _, o := range f.Options {
			labels = append(labels, o.Label)
		}
		fmt.Fprintf(b, " — options: %s", strings.Join(labels, ", "))
	}
	if node != nil {
		if v, ok := node.Props[f.Name]; ok {
			fmt.Fprintf(b, " — value: %s", formatFieldValue(v))
		}
	}
	b.WriteString("\n")
}

// fieldKindName names a field's semantic kind the way the prompt describes
// it.
func fieldKindName(t glimcat.FieldType) string {
	switch t {
	case glimcat.FieldString:
		return "string"
	case glimcat.FieldBool:
		return "bool"
	case glimcat.FieldInt:
		return "int"
	case glimcat.FieldFloat:
		return "float"
	case glimcat.FieldColor:
		return "color"
	case glimcat.FieldEnum:
		return "enum"
	case glimcat.FieldFunc:
		return "func"
	case glimcat.FieldDim:
		return "dim"
	case glimcat.FieldIcon:
		return "icon"
	}
	return "string"
}

func formatFieldValue(v any) string {
	if s, ok := v.(string); ok {
		return fmt.Sprintf("%q", s)
	}
	return fmt.Sprintf("%v", v)
}
