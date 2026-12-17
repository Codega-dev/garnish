package pagegen

import (
	"fmt"
	"sort"
	"strings"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
)

// The composite tier is the only enumerated part of the primitive vocabulary.
// A composite earns its place by expanding to a subtree, fanning out over an
// entity's fields, or both — work a design model should not have to spell out
// child by child. Everything else a model might name is looked up in the
// catalog directly, so the surface stays as wide as the catalog is.
//
// Every composite here is realised with catalog widgets; none of them paint.
//
//   - page / section / card — vertical scaffolds; card takes a filled Container.
//   - row — a horizontal scaffold.
//   - actions — a horizontal row of Buttons, one per action label.
//   - toolbar — a real inputs.Toolbar holding every child section the
//     block names (buttons, combos, number inputs, separators, nested
//     groups), never a row of Buttons.
//   - nav — a vertical rail of Nav-variant Buttons.
//   - tabs — a TabView whose children become its tab pages.
//   - dialog — a Dialog surface holding the block's children.
//   - form — an input per entity field, by SQL type, plus a Save/Cancel row.
//     "actions" renames those buttons; an empty "actions" list drops the row,
//     which is what several field groups over one record want.
//   - table / list / tree — the unified Tree widget under its matching
//     variant, with a column per surfaced field.
//   - repeater — a container stamped once per row: its first child is the
//     item template (authored by the block's children, or a default card
//     of per-field labels), and each surfaced field binds to the template
//     descendant whose id names it. The container-data pattern as a
//     primitive.
//   - detail — a read-only caption/value pair per field.
//   - chart — the Chart family, bound as rows; which column drives which
//     channel is the data wizard's choice, not this layer's.
var composites map[string]func(*pageBuilder, Block, string) []models.NodeJSON

// compositeAliases map the other names a design model reasonably reaches for
// onto the composite that implements them.
var compositeAliases = map[string]string{
	"buttonrow":  "actions",
	"navigation": "nav",
	"navrail":    "nav",
	"sidebar":    "nav",
	"tabview":    "tabs",
	"modal":      "dialog",
	"detailview": "detail",
	"record":     "detail",
	"datatable":  "table",
	"grid":       "table",
	"cards":      "repeater",
	"cardlist":   "repeater",
	"container":  "section",
	"column":     "section",
	"stack":      "section",
	"panel":      "card",
	"header":     "row",
	"footer":     "row",
	"chartblock": "chart",
	"graphblock": "chart",
}

func init() {
	// Assigned in init because the entries recurse through resolveBlock, and a
	// composite-literal initialiser cannot reference the map it defines.
	composites = map[string]func(*pageBuilder, Block, string) []models.NodeJSON{
		"alert":       (*pageBuilder).compositeNotice,
		"page":        (*pageBuilder).compositeSection,
		"section":     (*pageBuilder).compositeSection,
		"card":        (*pageBuilder).compositeCard,
		"row":         (*pageBuilder).compositeRow,
		"actions":     (*pageBuilder).compositeActions,
		"toolbar":     (*pageBuilder).compositeToolbar,
		"nav":         (*pageBuilder).compositeNav,
		"tabs":        (*pageBuilder).compositeTabs,
		"dialog":      (*pageBuilder).compositeDialog,
		"form":        (*pageBuilder).compositeForm,
		"table":       (*pageBuilder).compositeTable,
		"list":        (*pageBuilder).compositeList,
		"tree":        (*pageBuilder).compositeTree,
		"repeater":    (*pageBuilder).compositeRepeater,
		"detail":      (*pageBuilder).compositeDetail,
		"chart":       (*pageBuilder).compositeChart,
		"stepper":     (*pageBuilder).compositeStepper,
		"buttongroup": (*pageBuilder).compositeButtonGroup,
		"flowstrip":   (*pageBuilder).compositeFlowstrip,
		"statstrip":   (*pageBuilder).compositeStatstrip,
	}
}

// CompositePrimitives returns the composite keywords, sorted. Layer 1's prompt
// lists these with their expansion semantics; the rest of the vocabulary is
// generated from the catalog.
func CompositePrimitives() []string {
	out := make([]string, 0, len(composites))
	for k := range composites {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// compositeKey resolves a primitive to a composite keyword, or "" when the
// primitive is not a composite.
func compositeKey(primitive string) string {
	k := foldKey(primitive)
	if k == "" {
		return ""
	}
	if alias, ok := compositeAliases[k]; ok {
		k = alias
	}
	if _, ok := composites[k]; ok {
		return k
	}
	return ""
}

func (p *pageBuilder) compositeSection(b Block, where string) []models.NodeJSON {
	return []models.NodeJSON{p.scaffold(b, where, "Vertical")}
}

func (p *pageBuilder) compositeRow(b Block, where string) []models.NodeJSON {
	return []models.NodeJSON{p.scaffold(b, where, "Horizontal")}
}

// scaffold is a plain layout container that keeps what the block said about
// itself: its variant (the same catalog.ApplyVariant every catalog widget
// gets — a name the catalog does not know gaps, it is never dropped), its
// own spacing, and its fixed size. A fixed size lands as a size hint, which
// the emitter writes as a literal SetFixedSize(w, h): the designer's round
// trip drops computed sizes, so the number is emitted as the number. Stretch
// is applied to every composite by resolveBlock and is not repeated here.
func (p *pageBuilder) scaffold(b Block, where, direction string) models.NodeJSON {
	node := p.container(b, where, direction)
	if v, ok := anyProp(b.Props, "variant", "variantname"); ok {
		p.applyVariant(&node, v, catalog.Variants("Container"), where)
	}
	if v, ok := anyProp(b.Props, "spacing"); ok {
		node.Props["spacing"] = v
	}
	if h := sizeHints(b.Props); h != nil {
		setHints(&node, h)
	}
	return node
}

// sizeHints reads a block's fixed-size request (fixedW / fixedH, as
// ParseFields names them) as the hints map the emitter understands. A
// non-positive or non-numeric size is not a request.
func sizeHints(props map[string]any) map[string]any {
	out := map[string]any{}
	for _, k := range []string{FieldFixedW, FieldFixedH} {
		v, ok := anyProp(props, k)
		if !ok {
			continue
		}
		var n int
		switch t := v.(type) {
		case int:
			n = t
		case int64:
			n = int(t)
		case float64:
			n = int(t)
		}
		if n > 0 {
			out[k] = n
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// compositeCard is a real inputs.Card: Headline and Supporting ride the
// card’s own method-backed fields, the variant applies through
// catalog.ApplyVariant, and Button children are declared as the card's
// actions row — emitted as one SetActions call, parsed back into the
// same children. Every other child is body content and emits as
// AddChild (see isCardAction in gowrite).
func (p *pageBuilder) compositeCard(b Block, where string) []models.NodeJSON {
	node := models.NodeJSON{
		Type:  "Card",
		ID:    p.id(idHint(b, "card")),
		Props: map[string]interface{}{},
	}
	p.applyProps(&node, b.Props, where)
	node.Children = append(node.Children, p.resolveChildren(b.Children, where)...)
	for i := range node.Children {
		if node.Children[i].Type == "Button" {
			if node.Children[i].Props == nil {
				node.Children[i].Props = map[string]interface{}{}
			}
			node.Children[i].Props["cardAction"] = true
		}
	}
	return []models.NodeJSON{node}
}

// compositeActions is a button row. Labels come from the block's own hint list;
// a block that lists none still gets the pair every form needs.
func (p *pageBuilder) compositeActions(b Block, where string) []models.NodeJSON {
	node := models.NodeJSON{
		Type: "Container",
		ID:   p.id(idHint(b, "actions")),
		Props: map[string]interface{}{
			"layout":  "Horizontal",
			"spacing": 8,
		},
	}
	labels, ok := stringsProp(b.Props, "actions", "buttons", "items", "labels")
	if !ok || len(labels) == 0 {
		labels = []string{"Save", "Cancel"}
	}
	// A uniform variant ("Text" for dialog footers) applies to every
	// button. Without it the first action is the page's primary one; M3
	// gives exactly one filled button per action group.
	uniformVariant, uniform := stringProp(b.Props, "variant")
	for i, label := range labels {
		btn := models.NodeJSON{
			Type:  "Button",
			ID:    p.id(slug(label) + "-button"),
			Props: map[string]interface{}{"Text": label},
		}
		// The first action is the page's primary one; M3 gives exactly one
		// filled button per action group. Routed through applyVariant so the
		// node carries the unified VariantName the emitter writes as
		// catalog.ApplyVariant — a bare Props["Variant"] emits the legacy enum
		// assignment, which goread converges back to VariantName, and the page
		// would then re-emit differently than it was first written.
		if uniform {
			p.applyVariant(&btn, uniformVariant, buttonVariants(), where)
		} else if i == 0 {
			p.applyVariant(&btn, "ButtonFilled", buttonVariants(), where)
		} else {
			p.applyVariant(&btn, "ButtonText", buttonVariants(), where)
		}
		node.Children = append(node.Children, btn)
	}
	node.Children = append(node.Children, p.resolveChildren(b.Children, where)...)
	return []models.NodeJSON{node}
}

// compositeToolbar is a real inputs.Toolbar: every child block the row
// names becomes a section in order — buttons, combos, number inputs,
// separators, nested groups alike. Nothing is stamped from labels (that
// is the actions composite's job, which keeps its meaning); a child the
// bar cannot hold is hoisted beside it by the widget rung, never
// dropped, and a variant hint applies through the same lookup every
// catalog widget gets.
func (p *pageBuilder) compositeToolbar(b Block, where string) []models.NodeJSON {
	node := models.NodeJSON{
		Type:  "Toolbar",
		ID:    p.id(idHint(b, "toolbar")),
		Props: map[string]interface{}{},
	}
	p.applyProps(&node, b.Props, where)
	node.Children = append(node.Children, p.resolveChildren(b.Children, where)...)
	return []models.NodeJSON{node}
}

// compositeNav is a vertical rail of navigation buttons — the Nav variant is
// the one Button styling built for a persistent destination list.
func (p *pageBuilder) compositeNav(b Block, where string) []models.NodeJSON {
	node := models.NodeJSON{
		Type: "Container",
		ID:   p.id(idHint(b, "nav")),
		Props: map[string]interface{}{
			"layout":  "Vertical",
			"spacing": 4,
		},
	}
	if dir, ok := stringProp(b.Props, "layout", "direction", "orientation"); ok {
		node.Props["layout"] = layoutKind(dir)
	}
	items, ok := stringsProp(b.Props, "items", "destinations", "links", "labels", "pages")
	if !ok || len(items) == 0 {
		p.gap(where, GapDropped,
			"nav block lists no destinations; an empty rail was emitted", "items", "destinations")
	}
	for _, label := range items {
		btn := models.NodeJSON{
			Type:  "Button",
			ID:    p.id(slug(label) + "-nav"),
			Props: map[string]interface{}{"Text": label},
		}
		p.applyVariant(&btn, "ButtonNav", buttonVariants(), where)
		node.Children = append(node.Children, btn)
	}
	node.Children = append(node.Children, p.resolveChildren(b.Children, where)...)
	return []models.NodeJSON{node}
}

// compositeTabs maps each child block onto one tab page. TabView carries its
// labels as a parallel list on the parent, so the labels and the children have
// to be built together.
func (p *pageBuilder) compositeTabs(b Block, where string) []models.NodeJSON {
	node := models.NodeJSON{
		Type:  "TabView",
		ID:    p.id(idHint(b, "tabs")),
		Props: map[string]interface{}{},
	}
	// A variant hint rides the block — the stepper rail is a TabView
	// variant, not a composite. widget() honours it via applyProps;
	// composites that build their node by hand must do it explicitly,
	// or the hint vanishes without a gap.
	if v, ok := stringProp(b.Props, "variant", "variantname"); ok {
		p.applyVariant(&node, v, catalog.Variants(baseName("TabView")), where)
	}
	labels, _ := stringsProp(b.Props, "tabs", "labels", "titles")
	var kinds []any
	for i, child := range b.Children {
		kids := p.resolveChildren([]Block{child}, where)
		if len(kids) == 0 {
			continue
		}
		page := kids[0]
		if len(kids) > 1 {
			// A tab holds exactly one page; wrap what spilled over.
			page = models.NodeJSON{
				Type:     "Container",
				ID:       p.id("tab-page"),
				Props:    map[string]interface{}{"layout": "Vertical", "spacing": 8},
				Children: kids,
			}
		}
		node.Children = append(node.Children, page)
		if i >= len(labels) {
			labels = append(labels, tabLabel(child, i))
		}
		kinds = append(kinds, "tab")
	}
	if len(node.Children) == 0 {
		p.gap(where, GapDropped, "tabs block has no children; an empty TabView was emitted")
		return []models.NodeJSON{node}
	}
	labelAny := make([]any, 0, len(node.Children))
	for i := range node.Children {
		labelAny = append(labelAny, labels[i])
	}
	node.Props["tabLabels"] = labelAny
	node.Props["tabKinds"] = kinds
	return []models.NodeJSON{node}
}

// tabLabel names an unlabelled tab after whatever the child block is about.
func tabLabel(child Block, i int) string {
	if title, ok := stringProp(child.Props, "title", "heading", "label"); ok && title != "" {
		return title
	}
	if child.Entity != "" {
		return humanize(child.Entity)
	}
	if child.Primitive != "" {
		return humanize(child.Primitive)
	}
	return fmt.Sprintf("Tab %d", i+1)
}

func (p *pageBuilder) compositeDialog(b Block, where string) []models.NodeJSON {
	node := models.NodeJSON{
		Type: "Dialog",
		ID:   p.id(idHint(b, "dialog")),
		Props: map[string]interface{}{
			"layout":  "Vertical",
			"spacing": 8,
		},
	}
	if title, ok := stringProp(b.Props, "title", "heading", "label"); ok {
		node.Props["Title"] = title
	}
	node.Children = p.resolveChildren(b.Children, where)
	return []models.NodeJSON{node}
}

// compositeForm fans an entity out into one input per field, chosen by the
// field's SQL type, and closes with the action row a form needs to be usable.
func (p *pageBuilder) compositeForm(b Block, where string) []models.NodeJSON {
	entity, fields, ok := p.entityFields(b, where)
	node := models.NodeJSON{
		Type: "Container",
		ID:   p.id(idHint(b, "form")),
		Props: map[string]interface{}{
			"layout":  "Vertical",
			"spacing": 8,
		},
	}
	if title, ok := stringProp(b.Props, "title", "heading", "label"); ok && title != "" {
		node.Children = append(node.Children, models.NodeJSON{
			Type: "Label", ID: p.id(slug(title) + "-heading"),
			Props: map[string]interface{}{"Text": title},
		})
	}
	if !ok {
		node.Children = append(node.Children, p.resolveChildren(b.Children, where)...)
		return []models.NodeJSON{node}
	}

	bind := Bindable{NodeID: node.ID, Scope: BindRecord, Entity: entity.Name}
	for _, f := range fields {
		if f.Ref == "" && MapSQLType(f.SQLType).Base == "bool" {
			// A switch rail has no label slot, so the field caption
			// rides a sibling Label — the same pair a designer drops
			// by hand.
			caption := humanize(f.Name)
			node.Children = append(node.Children, models.NodeJSON{
				Type: "Label", ID: p.id(slug(f.Name) + "-label"),
				Props: map[string]interface{}{"Text": caption},
			})
		}
		input := p.formInput(f)
		node.Children = append(node.Children, input)
		bind.Fields = append(bind.Fields, f.Name)
		bind.FieldTargets = append(bind.FieldTargets, input.ID)
	}
	node.Children = append(node.Children, p.resolveChildren(b.Children, where)...)
	// A form carries its own Save/Cancel unless the block says otherwise. Naming
	// the labels lets a caller say "Submit"; naming an empty list suppresses the
	// row, which is what a page of several field groups over ONE record needs —
	// otherwise each group grows its own Save and the page offers three ways to
	// save the same thing.
	if labels, given := stringsProp(b.Props, "actions", "buttons"); !given || len(labels) > 0 {
		if !given {
			labels = []string{"Save", "Cancel"}
		}
		node.Children = append(node.Children,
			p.compositeActions(Block{Props: map[string]any{"actions": labels}}, where)...)
	}
	p.bind(bind)
	return []models.NodeJSON{node}
}

// formInput picks the input widget for one field. The mapping is by SQL type
// because that is all the spec commits to: a bool is a switch-group rail
// (a Switch-variant ButtonGroup with Off/On members, Off selected until the
// record loads — the caption rides a sibling Label since a rail has no label
// slot), an enum is a ComboBox over its own values, a foreign key is a
// ComboBox the binder fills, and everything else is a text or number field.
func (p *pageBuilder) formInput(f FieldSpec) models.NodeJSON {
	label := humanize(f.Name)
	id := p.id(slug(f.Name) + "-input")
	t := MapSQLType(f.SQLType)

	switch {
	case f.Ref != "":
		return models.NodeJSON{Type: "ComboBox", ID: id, Props: map[string]interface{}{"Label": label}}
	case t.Base == "bool":
		return models.NodeJSON{Type: "ButtonGroup", ID: id, Props: map[string]interface{}{
			"VariantName": "Switch",
			"members": []any{
				map[string]any{"Label": "Off"},
				map[string]any{"Label": "On"},
			},
		}}
	case t.Base == "enum":
		opts := make([]any, 0, len(t.EnumValues))
		for _, v := range t.EnumValues {
			opts = append(opts, humanize(v))
		}
		return models.NodeJSON{Type: "ComboBox", ID: id, Props: map[string]interface{}{
			"Label": label, "Options": opts,
		}}
	case t.Base == "int" || t.Base == "decimal":
		return models.NodeJSON{Type: "NumberInput", ID: id, Props: map[string]interface{}{"Label": label}}
	default:
		return models.NodeJSON{Type: "TextInput", ID: id, Props: map[string]interface{}{"Label": label}}
	}
}

func (p *pageBuilder) compositeTable(b Block, where string) []models.NodeJSON {
	return p.treeComposite(b, where, "Table", "table")
}

func (p *pageBuilder) compositeList(b Block, where string) []models.NodeJSON {
	return p.treeComposite(b, where, "List", "list")
}

func (p *pageBuilder) compositeTree(b Block, where string) []models.NodeJSON {
	return p.treeComposite(b, where, "Tree", "tree")
}

// treeComposite builds the one widget that serves all three row-oriented
// shapes. The variant is what makes it a table, a list, or a hierarchy — it
// carries the structural overrides (header, hierarchy suppression) that used to
// be set field by field.
func (p *pageBuilder) treeComposite(b Block, where, variant, hint string) []models.NodeJSON {
	node := models.NodeJSON{
		Type: "Tree",
		ID:   p.id(idHint(b, hint)),
		Props: map[string]interface{}{
			"VariantName": variant,
			// A row widget is the page's content: it should take the space
			// the scaffolds above it do not.
			"hints": map[string]interface{}{"stretchH": 1, "stretchV": 1},
		},
	}
	p.applyProps(&node, filteredBlockProps(b, "rows", "columns"), where)

	if titles := columnTitles(b.Props); len(titles) > 0 {
		return p.designTree(node, b, where, titles)
	}

	if strings.TrimSpace(b.Entity) == "" && len(b.Fields) > 0 {
		// Static headers: the spec names columns with nowhere to bind
		// them (readout tables like trial balances). Emit the headers so
		// the table keeps its shape. Static rows ride the block's own
		// "Rows" list; without either, say rows need an entity — a
		// headless table with no columns at all would read as a bug.
		columns := make([]any, 0, len(b.Fields))
		for _, name := range b.Fields {
			columns = append(columns, map[string]any{
				"Title":     humanize(name),
				"Resizable": true,
				"Sortable":  true,
			})
		}
		node.Props["Columns"] = columns
		if rows, ok := staticTreeRows(blockProp(b.Props, "rows"), where, p); ok && len(rows) > 0 {
			node.Props["Rows"] = rows
			return []models.NodeJSON{node}
		}
		p.gap(where, GapUnboundField,
			"table names columns but no entity; headers were emitted statically with no rows query",
			p.res.entityNames()...)
		return []models.NodeJSON{node}
	}
	entity, fields, ok := p.entityFields(b, where)
	if !ok {
		return []models.NodeJSON{node}
	}
	columns := make([]any, 0, len(fields))
	bind := Bindable{NodeID: node.ID, Scope: BindRows, Entity: entity.Name}
	for _, f := range fields {
		col := map[string]any{
			"Title":     humanize(f.Name),
			"Resizable": true,
			"Sortable":  true,
		}
		if numericBase(MapSQLType(f.SQLType).Base) {
			col["ValueKind"] = "number"
		}
		columns = append(columns, col)
		bind.Fields = append(bind.Fields, f.Name)
	}
	node.Props["Columns"] = columns
	p.bind(bind)
	return []models.NodeJSON{node}
}

// columnTitles reads the exact header titles a design's table names, carried
// under the block's "columns" prop. Empty titles are not headers.
func columnTitles(props map[string]any) []string {
	var out []string
	for _, t := range asAnySlice(blockProp(props, "columns")) {
		if s, ok := t.(string); ok && strings.TrimSpace(s) != "" {
			out = append(out, s)
		}
	}
	return out
}

// designTree finishes a table whose headers the design wrote. The titles are
// emitted exactly as drawn and nothing from a bound entity adds to or renames
// them — the entity supplies rows, not headers. A table with no entity keeps
// its headers statically (and its "Rows" if it carries any). A table over an
// entity binds only when every title names one of its fields: the widget's
// columns and the dataset's are index-aligned by contract, so a title with no
// field behind it cannot be bound without guessing, and the table stays
// unbound instead, and each stray title gaps. A push source (rpc) has no table
// to bind or to match against; its host fills the rows.
func (p *pageBuilder) designTree(node models.NodeJSON, b Block, where string, titles []string) []models.NodeJSON {
	columns := make([]any, 0, len(titles))
	for _, t := range titles {
		columns = append(columns, map[string]any{"Title": t, "Resizable": true})
	}
	node.Props["Columns"] = columns

	if strings.TrimSpace(b.Entity) == "" {
		if rows, ok := staticTreeRows(blockProp(b.Props, "rows"), where, p); ok && len(rows) > 0 {
			node.Props["Rows"] = rows
			return []models.NodeJSON{node}
		}
		p.gap(where, GapUnboundField,
			"table names columns but no entity; headers were emitted statically with no rows query",
			p.res.entityNames()...)
		return []models.NodeJSON{node}
	}
	entity, ok := p.res.entities[foldKey(b.Entity)]
	if !ok {
		p.gap(where, GapUnboundField,
			fmt.Sprintf("entity %q is not in the spec; the table keeps its headers and no query", b.Entity),
			p.res.entityNames()...)
		return []models.NodeJSON{node}
	}
	if entity.Kind == EntityRPC {
		return []models.NodeJSON{node}
	}
	fields := make([]string, 0, len(titles))
	var strays []string
	for _, t := range titles {
		if name, found := entityFieldForTitle(entity, t); found {
			fields = append(fields, name)
		} else {
			strays = append(strays, t)
		}
	}
	if len(strays) > 0 {
		id, _ := stringProp(b.Props, "id")
		for _, t := range strays {
			p.gap(where, GapDropped,
				fmt.Sprintf("table %q lists column %q, which matches no field of entity %q; the design's titles are kept and the table is left unbound",
					id, t, entity.Name))
		}
		return []models.NodeJSON{node}
	}
	p.bind(Bindable{NodeID: node.ID, Scope: BindRows, Entity: entity.Name, Fields: fields})
	return []models.NodeJSON{node}
}

// entityFieldForTitle finds the field a column title names: the field's name,
// or its humanized form, ignoring case and separators.
func entityFieldForTitle(e EntitySpec, title string) (string, bool) {
	want := foldKey(title)
	for _, f := range e.Fields {
		if foldKey(f.Name) == want || foldKey(humanize(f.Name)) == want {
			return f.Name, true
		}
	}
	return "", false
}

// emptyValue is what a detail row shows before a binding fills it.
const emptyValue = "—"

// filteredBlockProps copies a block's props minus the structural keys a
// composite consumes itself (steps, rows, frames): they are shape, not
// widget fields, and reaching applyProps they would gap as unknown.
func filteredBlockProps(b Block, structural ...string) map[string]any {
	out := map[string]any{}
outer:
	for k, v := range b.Props {
		for _, s := range structural {
			if foldKey(k) == foldKey(s) {
				continue outer
			}
		}
		out[k] = v
	}
	return out
}

// blockProp reads the first block prop matching key case-insensitively.
func blockProp(props map[string]any, key string) any {
	for k, v := range props {
		if foldKey(k) == foldKey(key) {
			return v
		}
	}
	return nil
}

// staticTreeRows normalizes a Table block's "Rows" list into the TreeNode
// map shape sourcetrip round-trips (Label + Texts per row). Entries with
// neither are dropped with an honest gap; a present-but-empty list is
// not an error, it just leaves the headers-only path to report rows.
func staticTreeRows(raw any, where string, p *pageBuilder) ([]any, bool) {
	if raw == nil {
		return nil, false
	}
	list, ok := raw.([]any)
	if !ok {
		if ml, ok := raw.([]map[string]any); ok {
			list = make([]any, len(ml))
			for i, m := range ml {
				list[i] = m
			}
		} else {
			p.gap(where, GapDropped, "table rows are not a list; the table kept its headers with no rows")
			return nil, false
		}
	}
	var out []any
	dropped := 0
	for _, e := range list {
		m, ok := e.(map[string]any)
		if !ok {
			dropped++
			continue
		}
		row := map[string]any{}
		if s, ok := m["Label"].(string); ok && s != "" {
			row["Label"] = s
		}
		if texts := stringListProp(m["Texts"]); len(texts) > 0 {
			row["Texts"] = texts
		}
		if len(row) == 0 {
			dropped++
			continue
		}
		out = append(out, row)
	}
	if dropped > 0 {
		p.gap(where, GapDropped,
			fmt.Sprintf("table dropped %d row(s) with neither Label nor Texts", dropped))
	}
	return out, true
}

// stringListProp normalizes a string list in its JSON and Go spellings.
func stringListProp(raw any) []any {
	var out []any
	switch t := raw.(type) {
	case []string:
		for _, s := range t {
			out = append(out, s)
		}
	case []any:
		for _, e := range t {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
	}
	return out
}

// staticChartFrames normalizes a Chart block's "Frames" list into the
// canonical literal shape the emitter writes as data.NewFrame calls:
// [{Name, Columns: [{Name, Kind: string|number, Values: [...]}]}].
// Column kind is inferred from the values; a column with no inferable
// kind is dropped with an honest gap, and a frame left with none is
// dropped whole. A present-but-empty list is not an error.
func staticChartFrames(raw any, where string, p *pageBuilder) ([]any, bool) {
	if raw == nil {
		return nil, false
	}
	list, ok := raw.([]any)
	if !ok {
		p.gap(where, GapDropped, "chart frames are not a list; the chart kept no static data")
		return nil, false
	}
	var out []any
	for _, e := range list {
		m, ok := e.(map[string]any)
		if !ok {
			p.gap(where, GapDropped, "chart dropped a frame that is not an object")
			continue
		}
		name, _ := m["Name"].(string)
		cols, _ := m["Columns"].([]any)
		var canon []any
		for _, c := range cols {
			cm, ok := c.(map[string]any)
			if !ok {
				continue
			}
			cname, _ := cm["Name"].(string)
			kind, vals := inferChartColumn(cm["Values"])
			if kind == "" || cname == "" {
				p.gap(where, GapDropped,
					fmt.Sprintf("chart dropped column %q with no inferable kind (want all strings or all numbers)", cname))
				continue
			}
			canon = append(canon, map[string]any{"Name": cname, "Kind": kind, "Values": vals})
		}
		if len(canon) == 0 {
			p.gap(where, GapDropped,
				fmt.Sprintf("chart dropped frame %q with no usable columns", name))
			continue
		}
		out = append(out, map[string]any{"Name": name, "Columns": canon})
	}
	return out, true
}

// inferChartColumn infers a frame column's kind from its values: all
// strings or all numbers (ints, int64s and floats alike — JSON only
// has the one number). Values normalize to []any of strings or
// float64s, the shapes the emitter writes.
func inferChartColumn(raw any) (string, []any) {
	var vals []any
	switch t := raw.(type) {
	case []string:
		for _, s := range t {
			vals = append(vals, s)
		}
	case []any:
		for _, e := range t {
			switch n := e.(type) {
			case string:
				vals = append(vals, n)
			case int:
				vals = append(vals, float64(n))
			case int64:
				vals = append(vals, float64(n))
			case float64:
				vals = append(vals, n)
			default:
				return "", nil
			}
		}
	default:
		return "", nil
	}
	if len(vals) == 0 {
		return "", nil
	}
	if _, ok := vals[0].(string); ok {
		for _, v := range vals[1:] {
			if _, ok := v.(string); !ok {
				return "", nil
			}
		}
		return "string", vals
	}
	for _, v := range vals[1:] {
		if _, ok := v.(float64); !ok {
			return "", nil
		}
	}
	return "number", vals
}

// compositeRepeater builds a container stamped once per entity row — the
// container-data pattern as a primitive. The block's children are the item
// template; without children a default template of per-field labels is
// emitted so the repeater still binds. A title prop becomes a heading
// sibling, never the template: the runtime stamps the container's first
// authored child, so a heading inside would be cloned once per row.
func (p *pageBuilder) compositeRepeater(b Block, where string) []models.NodeJSON {
	node := models.NodeJSON{
		Type: "Container",
		ID:   p.id(idHint(b, "repeater")),
		Props: map[string]interface{}{
			"layout":  "Vertical",
			"spacing": 8,
		},
	}
	if dir, ok := stringProp(b.Props, "layout", "direction", "orientation"); ok {
		node.Props["layout"] = layoutKind(dir)
	}
	// A title would GapDropped as a container prop and, worse, would become
	// the stamped template if kept as a child — so it is filtered from the
	// props and emitted as a heading sibling instead.
	rest := map[string]any{}
	for k, v := range b.Props {
		switch foldKey(k) {
		case "title", "heading", "label":
		default:
			rest[k] = v
		}
	}
	p.applyProps(&node, rest, where)

	var head []models.NodeJSON
	if title, ok := stringProp(b.Props, "title", "heading", "label"); ok && title != "" {
		head = append(head, models.NodeJSON{
			Type: "Label", ID: p.id(slug(title) + "-heading"),
			Props: map[string]interface{}{"Text": title},
		})
	}

	entity, fields, ok := p.entityFields(b, where)
	if !ok {
		node.Children = append(node.Children, p.resolveChildren(b.Children, where)...)
		return append(head, node)
	}
	kids := p.resolveChildren(b.Children, where)
	if len(kids) == 0 {
		kids = []models.NodeJSON{p.defaultItemTemplate(b, fields)}
	}
	node.Children = append(node.Children, kids...)

	bind := Bindable{NodeID: node.ID, Scope: BindRows, Entity: entity.Name, Item: true}
	for _, f := range fields {
		target := matchTemplateTarget(kids, f.Name)
		if target == "" {
			p.gap(where+"."+f.Name, GapUnboundField,
				fmt.Sprintf("repeater template names no widget for field %q; the field was dropped", f.Name))
			continue
		}
		bind.Fields = append(bind.Fields, f.Name)
		bind.FieldTargets = append(bind.FieldTargets, target)
	}
	p.bind(bind)
	return append(head, node)
}

// defaultItemTemplate is the repeater's item when the block authors none:
// one label per surfaced field, id'd so the template matcher always finds
// them. Labels show the empty value until the binding fills them.
func (p *pageBuilder) defaultItemTemplate(b Block, fields []FieldSpec) models.NodeJSON {
	tmpl := models.NodeJSON{
		Type: "Container",
		ID:   p.id(idHint(b, "item")),
		Props: map[string]interface{}{
			"layout":  "Vertical",
			"spacing": 4,
		},
	}
	for _, f := range fields {
		tmpl.Children = append(tmpl.Children, models.NodeJSON{
			Type: "Label", ID: p.id(slug(f.Name) + "-value"),
			Props: map[string]interface{}{"Text": emptyValue},
		})
	}
	return tmpl
}

// compositeDetail lays one record out as caption/value pairs. It is the
// read-only counterpart of a form, and binds the same way.
func (p *pageBuilder) compositeDetail(b Block, where string) []models.NodeJSON {
	node := models.NodeJSON{
		Type: "Container",
		ID:   p.id(idHint(b, "detail")),
		Props: map[string]interface{}{
			"layout":  "Vertical",
			"spacing": 4,
		},
	}
	entity, fields, ok := p.entityFields(b, where)
	if !ok {
		node.Children = p.resolveChildren(b.Children, where)
		return []models.NodeJSON{node}
	}
	bind := Bindable{NodeID: node.ID, Scope: BindRecord, Entity: entity.Name}
	for _, f := range fields {
		valueID := p.id(slug(f.Name) + "-value")
		node.Children = append(node.Children, models.NodeJSON{
			Type: "Container",
			ID:   p.id(slug(f.Name) + "-field"),
			Props: map[string]interface{}{
				"layout":  "Horizontal",
				"spacing": 8,
			},
			Children: []models.NodeJSON{
				{Type: "Label", ID: p.id(slug(f.Name) + "-caption"),
					Props: map[string]interface{}{"Text": humanize(f.Name)}},
				// An em dash, not an empty string: until the binder reaches
				// this field the row would otherwise be a caption beside
				// nothing, which reads as a broken layout rather than as a
				// value yet to arrive. The binding overwrites it.
				{Type: "Label", ID: valueID, Props: map[string]interface{}{"Text": emptyValue}},
			},
		})
		bind.Fields = append(bind.Fields, f.Name)
		bind.FieldTargets = append(bind.FieldTargets, valueID)
	}
	node.Children = append(node.Children, p.resolveChildren(b.Children, where)...)
	p.bind(bind)
	return []models.NodeJSON{node}
}

// compositeChart expands to the catalog's Chart family.
//
// A chart consumes many rows the way a table does; what differs is that its
// fields are channels — what drives x, what drives y, what separates series —
// rather than columns. Choosing among them is the data wizard's channel step,
// so the block binds as a rows scope and leaves that choice downstream instead
// of guessing which column is time.
//
// The Chart widget is looked up rather than assumed: charts live in a glimmer
// package the consumer has to import, and a build that left it out should say
// so instead of emitting a node nothing can materialise.
func (p *pageBuilder) compositeChart(b Block, where string) []models.NodeJSON {
	typeName, distance, ok := p.res.lookupWidget("Chart")
	if !ok || distance > 0 {
		p.gap(where, GapUnknownWidget,
			"no chart widget is registered in this build; the block was emitted as an empty container — "+
				"import glimmer's charts package, or re-specify the block as a table",
			"Table", "List")
		return []models.NodeJSON{p.container(b, where, "Vertical")}
	}

	node := models.NodeJSON{
		Type:  typeName,
		ID:    p.id(idHint(b, "chart")),
		Props: map[string]interface{}{},
	}
	for k, v := range p.res.reg.DefaultProps(typeName) {
		node.Props[k] = v
	}
	// A plot is the content of whatever holds it: left at its natural size it
	// reads as a thumbnail floating in the section.
	node.Props["hints"] = map[string]interface{}{"stretchH": 1, "stretchV": 1}
	p.applyProps(&node, filteredBlockProps(b, "frames"), where)

	// Static frames: literal series data for readout charts (a bar chart
	// over fixed categories). No entity, no query, no gap — the values
	// are right there in the spec. Naming an entity too is contradictory;
	// the literals win and the entity is reported, never silently kept.
	if frames, ok := staticChartFrames(blockProp(b.Props, "frames"), where, p); ok && len(frames) > 0 {
		node.Props["Frames"] = frames
		if strings.TrimSpace(b.Entity) != "" {
			p.gap(where, GapDropped,
				fmt.Sprintf("chart has static frames and names entity %q; the frames win and the entity was dropped", b.Entity))
		}
		return []models.NodeJSON{node}
	}

	entity, fields, ok := p.entityFields(b, where)
	if !ok {
		return []models.NodeJSON{node}
	}
	bind := Bindable{NodeID: node.ID, Scope: BindRows, Entity: entity.Name}
	for _, f := range fields {
		bind.Fields = append(bind.Fields, f.Name)
	}
	p.bind(bind)
	return []models.NodeJSON{node}
}

// entityFields resolves a data block's entity and the fields it surfaces.
// Fields listed by the block win; an empty list means "everything worth
// showing", which excludes the plumbing a user never reads.
func (p *pageBuilder) entityFields(b Block, where string) (EntitySpec, []FieldSpec, bool) {
	if strings.TrimSpace(b.Entity) == "" {
		p.gap(where, GapUnboundField,
			"data block names no entity; the widget was emitted without columns or a query",
			p.res.entityNames()...)
		return EntitySpec{}, nil, false
	}
	entity, ok := p.res.entities[foldKey(b.Entity)]
	if !ok {
		p.gap(where, GapUnboundField,
			fmt.Sprintf("entity %q is not in the spec; the widget was emitted without columns or a query", b.Entity),
			p.res.entityNames()...)
		return EntitySpec{}, nil, false
	}

	if len(b.Fields) == 0 {
		var out []FieldSpec
		for _, f := range entity.Fields {
			if isPlumbingField(f) {
				continue
			}
			out = append(out, f)
		}
		if len(out) == 0 {
			p.gap(where, GapUnboundField,
				fmt.Sprintf("entity %q has no displayable fields; the widget was emitted without columns", entity.Name))
			return entity, nil, false
		}
		return entity, out, true
	}

	var out []FieldSpec
	for _, want := range b.Fields {
		found := false
		for _, f := range entity.Fields {
			if foldKey(f.Name) == foldKey(want) {
				out = append(out, f)
				found = true
				break
			}
		}
		if !found {
			p.gap(where+" / "+want, GapUnboundField,
				fmt.Sprintf("%s has no field %q; the column was dropped", entity.Name, want),
				fieldNamesOf(entity)...)
		}
	}
	if len(out) == 0 {
		return entity, nil, false
	}
	return entity, out, true
}

// isPlumbingField reports whether a field is machinery rather than content: a
// surrogate key or the storage columns a file block carries. A page that lists
// every column of every row is worse than one that lists the readable ones.
func isPlumbingField(f FieldSpec) bool {
	switch foldKey(f.Name) {
	case "id", "storagekey", "confirmedat", "createdat", "updatedat":
		return true
	}
	return f.PK
}

// compositeStepper is a labeled-step rail. Step labels ride the block's own
// "steps" list (like Tabs' "tabs"), pairing positionally with children; a
// label without a child gets an empty content host so every step exists.
// Step state (active, completed) has no field vocabulary — a spec that
// needs it says so in prose, not props.
func (p *pageBuilder) compositeStepper(b Block, where string) []models.NodeJSON {
	node := models.NodeJSON{
		Type:  "Stepper",
		ID:    p.id(idHint(b, "stepper")),
		Props: map[string]interface{}{},
	}
	rest := map[string]any{}
	for k, v := range b.Props {
		switch foldKey(k) {
		case "steps", "labels", "titles", "completed":
		default:
			rest[k] = v
		}
	}
	p.applyProps(&node, rest, where)
	labels, _ := stringsProp(b.Props, "steps", "labels", "titles")
	kids := p.resolveChildren(b.Children, where)
	for i := range kids {
		kids[i] = p.stepContent(kids[i])
	}
	for len(kids) < len(labels) {
		kids = append(kids, models.NodeJSON{
			Type:  "Container",
			ID:    p.id("step-page"),
			Props: map[string]interface{}{"layout": "Vertical", "spacing": 8},
		})
	}
	// Completion state rides the same per-child channel as the label:
	// "completed": [0] stamps the first step done.
	completed := map[int]bool{}
	if idx, ok := selectedIndices(b.Props["completed"]); ok {
		for _, n := range idx {
			completed[n] = true
		}
	}
	for i := range kids {
		label := fmt.Sprintf("Step %d", i+1)
		if i < len(labels) && labels[i] != "" {
			label = labels[i]
		}
		if kids[i].Props == nil {
			kids[i].Props = map[string]interface{}{}
		}
		kids[i].Props["stepLabel"] = label
		if completed[i] {
			kids[i].Props["stepCompleted"] = true
		}
	}
	node.Children = kids
	return []models.NodeJSON{node}
}

// stepContent is what a Stepper holds for a child. A step's label and
// completion travel with its child node, and the reader restores them only
// for a catalog widget: a project widget (a card built into its own file) is
// opaque to it, so the label would be lost on the first save. Such a child
// sits inside a plain container that carries the step; every other child is
// the step as it is.
func (p *pageBuilder) stepContent(kid models.NodeJSON) models.NodeJSON {
	e := p.res.reg.Get(kid.Type)
	if e == nil || !projectPackages[e.Qualifier] {
		return kid
	}
	return models.NodeJSON{
		Type:     "Container",
		ID:       p.id(kid.ID + "-step"),
		Props:    map[string]interface{}{"layout": "Vertical", "spacing": 0},
		Children: []models.NodeJSON{kid},
	}
}

// compositeButtonGroup is a member-stamped rail. Members ride the block's
// own "members" list (plain labels, or {Label, Icon, OnClick} maps);
// "switchon" drives switch-group rails imperatively (see NewSwitchGroup:
// SetSwitchOn picks a segment rather than stamping members).
func (p *pageBuilder) compositeButtonGroup(b Block, where string) []models.NodeJSON {
	node := models.NodeJSON{
		Type:  "ButtonGroup",
		ID:    p.id(idHint(b, "buttongroup")),
		Props: map[string]interface{}{},
	}
	p.applyProps(&node, filteredBlockProps(b, "members", "switchon"), where)
	if members := buttonGroupMemberMaps(b); len(members) > 0 {
		node.Props["members"] = members
	}
	if sw, ok := switchOnProp(b.Props); ok {
		node.Props["SwitchOn"] = sw
	}
	node.Children = append(node.Children, p.resolveChildren(b.Children, where)...)
	return []models.NodeJSON{node}
}

// buttonGroupMemberMaps normalizes a ButtonGroup block's "members" list
// into the [{Label, ...}] member maps the emitter stamps as AddButton
// calls. Plain strings become label-only members.
func buttonGroupMemberMaps(b Block) []any {
	var out []any
	for _, e := range asAnySlice(blockProp(b.Props, "members")) {
		switch m := e.(type) {
		case string:
			if m != "" {
				out = append(out, map[string]any{"Label": m})
			}
		case map[string]any:
			if label, _ := m["Label"].(string); label != "" {
				out = append(out, m)
			}
		}
	}
	return out
}

// switchOnProp reads a switch-group rest state ("switchon": true picks
// the on segment). Present-and-bool only; anything else leaves the rail
// at whatever its members select.
func switchOnProp(props map[string]any) (bool, bool) {
	for k, v := range props {
		if foldKey(k) == "switchon" {
			if b, ok := v.(bool); ok {
				return b, true
			}
			return false, false
		}
	}
	return false, false
}

// asAnySlice normalizes the list shapes a block prop takes ([]any from
// JSON, []string / []map from Go-authored specs) into []any.
func asAnySlice(raw any) []any {
	switch t := raw.(type) {
	case []any:
		return t
	case []string:
		out := make([]any, len(t))
		for i, s := range t {
			out[i] = s
		}
		return out
	case []map[string]any:
		out := make([]any, len(t))
		for i, m := range t {
			out[i] = m
		}
		return out
	}
	return nil
}

// panelKitParts mirrors mci's PanelKit names (mci/internal/designsvc,
// brief.go): the closed part vocabulary a design round tags rows with.
// The builder verifies the hint against the rows' shape and falls back
// to recognition when it is absent — validation of the values themselves
// stays on the design side.
var panelKitParts = []string{
	"lede", "prose", "flow-strip", "stat-strip", "table", "chart",
	"callout", "contract-box", "state-matrix",
}

// partComposites routes the parts with no widget counterpart to the
// composite that shapes them. Keys are folded (separators stripped), so
// "flow-strip" and "flowstrip" agree. Every other part falls through to
// normal dispatch: lede/prose are Labels, callout is a notice,
// contract-box a Container, state-matrix and table Tables, chart a Chart.
var partComposites = map[string]string{
	"flowstrip": "flowstrip",
	"statstrip": "statstrip",
}

// panelPartProp reads a block's panel-kit part hint, returning false for
// absent, non-string, or unknown values. Unknown values dispatch normally
// without a gap — the design side owns the vocabulary.
func panelPartProp(props map[string]any) (string, bool) {
	for k, v := range props {
		if foldKey(k) != "part" {
			continue
		}
		s, ok := v.(string)
		if !ok || s == "" {
			return "", false
		}
		f := foldKey(s)
		for _, p := range panelKitParts {
			if foldKey(p) == f {
				return f, true
			}
		}
		return "", false
	}
	return "", false
}

// compositeFlowstrip is a panel-kit flow strip: step boxes joined by
// arrows, each box selectable (never one image). Children resolve
// normally; a non-Container child gets a Filled box so every step is a
// selectable surface, and "steps" labels pad bare text steps the way Tabs
// pad tab labels. Boxes and arrows emit as ordinary AddChild children,
// so the strip round-trips without special calls.
func (p *pageBuilder) compositeFlowstrip(b Block, where string) []models.NodeJSON {
	node := models.NodeJSON{
		Type:  "Container",
		ID:    p.id(idHint(b, "flow")),
		Props: map[string]interface{}{"layout": "Horizontal", "spacing": 8},
	}
	kids := p.resolveChildren(b.Children, where)
	if labels, ok := stringPropList(b.Props, "steps", "labels"); ok {
		for len(kids) < len(labels) {
			kids = append(kids, p.resolveBlock(Block{
				Primitive: "Label",
				Props:     map[string]any{"Text": labels[len(kids)]},
			}, where)...)
		}
	}
	var out []models.NodeJSON
	for i, kid := range kids {
		if i > 0 {
			out = append(out, models.NodeJSON{
				Type:  "Label",
				ID:    p.id("arrow"),
				Props: map[string]interface{}{"Text": "→"},
			})
		}
		if kid.Type == "Container" {
			out = append(out, kid)
			continue
		}
		boxID := kid.ID + "-box"
		if kid.ID == "" {
			boxID = p.id("step-box")
		}
		out = append(out, models.NodeJSON{
			Type:     "Container",
			ID:       boxID,
			Props:    map[string]interface{}{"layout": "Vertical", "spacing": 8, "VariantName": "Filled"},
			Children: []models.NodeJSON{kid},
		})
	}
	node.Children = out
	return []models.NodeJSON{node}
}

// compositeStatstrip is a panel-kit stat strip: three to five figures in
// a horizontal row, each a caption over a value (a settings value shown
// as a fact reads the same way). Stats ride the block's own "stats" list
// ([{value, caption}]); captions render Overline, values Display (the
// big-dashboard-number role).
// NOTE: brief panels set figures in mono, but Label has no Mono
// typography option in glimmer yet — values render in the Display role's
// own face until that lands (glimmer follow-up, not a gap: the content is
// all here).
func (p *pageBuilder) compositeStatstrip(b Block, where string) []models.NodeJSON {
	node := models.NodeJSON{
		Type:  "Container",
		ID:    p.id(idHint(b, "stats")),
		Props: map[string]interface{}{"layout": "Horizontal", "spacing": 8},
	}
	for _, s := range statList(b) {
		name := s.caption
		if name == "" {
			name = s.value
		}
		cellID := p.id(slug(name) + "-stat")
		node.Children = append(node.Children, models.NodeJSON{
			Type:  "Container",
			ID:    cellID,
			Props: map[string]interface{}{"layout": "Vertical", "spacing": 8},
			Children: []models.NodeJSON{
				{Type: "Label", ID: cellID + "-caption",
					Props: map[string]interface{}{"Text": s.caption, "Typography": "UITextStyleOverline"}},
				{Type: "Label", ID: cellID + "-value",
					Props: map[string]interface{}{"Text": s.value, "Typography": "UITextStyleDisplaySmall"}},
			},
		})
	}
	node.Children = append(node.Children, p.resolveChildren(b.Children, where)...)
	return []models.NodeJSON{node}
}

// panelStat is one figure in a stat strip.
type panelStat struct {
	value   string
	caption string
}

// statList reads a stat-strip block's "stats" list ([{value, caption}]).
// Entries with neither are dropped; an empty or absent list yields none.
func statList(b Block) []panelStat {
	var out []panelStat
	for _, e := range asAnySlice(blockProp(b.Props, "stats")) {
		m, ok := e.(map[string]any)
		if !ok {
			if s, ok := e.(string); ok && s != "" {
				out = append(out, panelStat{value: s})
			}
			continue
		}
		var st panelStat
		if v, ok := m["value"].(string); ok {
			st.value = v
		} else if v, ok := m["Value"].(string); ok {
			st.value = v
		}
		if c, ok := m["caption"].(string); ok {
			st.caption = c
		} else if c, ok := m["Caption"].(string); ok {
			st.caption = c
		}
		if st.value == "" && st.caption == "" {
			continue
		}
		out = append(out, st)
	}
	return out
}

// stringPropList reads the first of keys present as a string list.
func stringPropList(props map[string]any, keys ...string) ([]string, bool) {
	for _, k := range keys {
		for pk, pv := range props {
			if foldKey(pk) != foldKey(k) {
				continue
			}
			var out []string
			switch t := pv.(type) {
			case []string:
				return t, true
			case []any:
				for _, e := range t {
					if s, ok := e.(string); ok {
						out = append(out, s)
					}
				}
				return out, true
			}
		}
	}
	return nil, false
}

// buttonVariants is the registered variant vocabulary of Button, which the
// composites style their own buttons from (rather than from a spec hint).
func buttonVariants() []string { return catalog.Variants("Button") }

func fieldNamesOf(e EntitySpec) []string {
	out := make([]string, 0, len(e.Fields))
	for _, f := range e.Fields {
		out = append(out, f.Name)
	}
	return out
}

func (r *Resolver) entityNames() []string {
	out := make([]string, 0, len(r.entities))
	for _, e := range r.entities {
		out = append(out, e.Name)
	}
	sort.Strings(out)
	return out
}
