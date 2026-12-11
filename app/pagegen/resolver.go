package pagegen

import (
	"fmt"
	"sort"
	"strings"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/widgetschema"
	glimcat "github.com/ricochet2200/glimmer/catalog"
)

// Resolver maps a page's abstract layout tree onto a concrete widget document.
//
// Resolution is a dispatch over Block.Primitive, in three rungs: a composite
// keyword expands to a subtree (and may fan out over an entity's fields); any
// other name is matched against the catalog (exact, then alias, then nearest
// spelling); a name that matches nothing becomes a plain container plus a Gap,
// so the block's children still reach the page.
//
// **invariant:** every node in a resolved document has a non-empty ID that is
// unique within the document, and a Type the supplied registry can resolve —
// gowrite and the materialiser both assume it.
// **invariant:** resolution never drops a block's children. A block whose
// primitive is unresolvable, or whose widget cannot take children, still
// contributes its children to the nearest ancestor that can hold them.
type Resolver struct {
	reg      *catalog.Registry
	entities map[string]EntitySpec
	// widgetNames is the catalog's vocabulary, sorted — the candidate list a
	// model rung picks from when a primitive matches nothing.
	widgetNames []string
	// placeholders are entity names that stand in for data nothing has been
	// bound to yet — a template slot's sample rows. Blocks reading one resolve
	// normally, because an unbound page still has to render; the bindables they
	// produce are marked so the binder does not go looking for a table.
	placeholders map[string]bool
}

// NewResolver returns a Resolver over reg and the spec's entities. entities may
// be nil for pages with no data blocks.
func NewResolver(reg *catalog.Registry, entities []EntitySpec) *Resolver {
	r := &Resolver{reg: reg, entities: map[string]EntitySpec{}, placeholders: map[string]bool{}}
	for _, e := range entities {
		r.entities[foldKey(e.Name)] = e
	}
	for _, w := range glimcat.All() {
		if w.Overlay || w.Name == "BaseWidget" {
			continue
		}
		r.widgetNames = append(r.widgetNames, w.Name)
	}
	sort.Strings(r.widgetNames)
	return r
}

// MarkPlaceholders records which of the resolver's entities are template
// placeholders rather than real data. Both callers that instantiate a template
// — the designer's picker and Generate's template expansion — use it, so that
// "this widget shows sample rows" is one fact recorded in one place instead of
// two heads each inferring it.
func (r *Resolver) MarkPlaceholders(entities []EntitySpec) {
	for _, e := range entities {
		r.placeholders[foldKey(e.Name)] = true
	}
}

// Page is one resolved screen: the document to emit, the identity gowrite and
// goread agree on, and the data blocks the binder still has to wire.
//
// **invariant:** FileName and TypeName agree — models.DeriveReceiverTypeName
// (FileName) == TypeName — because goread finds the Build method by deriving
// the receiver type from the file name.
type Page struct {
	// Name is the spec's page name, unchanged.
	Name string
	// TypeName is the Go receiver type of the generated Build method.
	TypeName string
	// FileName is the .glimmer.go file name the document must be written to.
	FileName string
	Document *models.Document
	// Bindables are the data-bound nodes, in document order. The binder turns
	// each into a models.Dataset; until then the widgets render unbound.
	Bindables []Bindable
}

// BindScope says how a bound node consumes rows.
type BindScope string

const (
	// BindRows — the node renders many rows (a table, tree, or list).
	BindRows BindScope = "rows"
	// BindRecord — the node renders one record across several child widgets
	// (a form or detail view).
	BindRecord BindScope = "record"
)

// Bindable is one node the resolver built for data it cannot yet reach: the
// widget exists and its columns are laid out, but nothing is queried until the
// binder introspects the applied schema.
type Bindable struct {
	NodeID string
	Scope  BindScope
	// Entity is the spec entity name the block named.
	Entity string
	// Fields are the spec field names surfaced, in column order.
	Fields []string
	// FieldTargets are the node IDs that display each field, index-aligned
	// with Fields. Populated for BindRecord scopes (a form's inputs) and
	// for item-template rows scopes; nil for BindRows column widgets,
	// where the widget owns its own cells.
	FieldTargets []string
	// Item marks a BindRows scope delivered as per-row template stamping
	// rather than a column widget: the node is a container whose first
	// authored child is the item template, and the binder emits ItemBindings
	// instead of Columns. Set by the repeater composite and by entity-bound
	// child-accepting widgets.
	Item bool
	// Placeholder marks a node reading a template slot's sample entity rather
	// than anything in the schema. The binder skips it — there is no table to
	// query — and it is what both heads read to mean "this still needs data":
	// the designer turns it into a wizard step, a layer-1 caller sees it as the
	// slot it left unbound.
	Placeholder bool
}

// ResolvePage turns one abstract page into a document. It never fails: an
// unresolvable primitive costs a Gap, not the page.
func (r *Resolver) ResolvePage(page PageLayout) (*Page, []Gap) {
	name := page.Name
	if strings.TrimSpace(name) == "" {
		name = "Page"
	}
	// The file stem is the single source of truth for the page's identity, and
	// the type name is derived from it rather than computed alongside it.
	//
	// They used to be worked out independently — pascalIdent(name) and
	// snakeIdent(name) — which quietly disagreed whenever the two functions
	// repaired a name differently. A page called "123" became type "T123" in a
	// file named "f_123.glimmer.go", and goread, which finds Build() by deriving
	// the receiver from the file name, went looking for "F123" and reported the
	// page as having no Build method at all. Deriving one from the other makes
	// the Page invariant true by construction instead of by coincidence.
	stem := pageStem(name)
	typeName := models.DeriveReceiverTypeName(stem + ".glimmer.go")
	pb := &pageBuilder{
		res:      r,
		ids:      takenRootIDs(name, typeName),
		typeName: typeName,
		prefix:   slug(name),
	}

	doc := models.New()
	// The spec's root block configures the receiver itself: gowrite emits the
	// root node's props as setters on the receiver, not as a nested widget.
	pb.applyRootBlock(&doc.Root, page.Root, name)
	doc.Root.Children = pb.resolveChildren(page.Root.Children, name)

	return &Page{
		Name:      page.Name,
		TypeName:  typeName,
		FileName:  stem + ".glimmer.go",
		Document:  doc,
		Bindables: pb.bindables,
	}, pb.gaps
}

// PageStem is the exported form of pageStem, for callers that write the file
// themselves and must land on the same name the resolver chose.
//
// A caller that derives its own path from the user's raw text will disagree with
// the document it is writing — the receiver type comes from the stem, so a page
// saved as "type.glimmer.go" holding a "TypePage" receiver reads back as having
// no Build method. It also passes a text field straight to filepath.Join, which
// is how "../elsewhere" becomes a write outside the chosen directory.
//
// It is idempotent: PageStem(PageStem(x)) == PageStem(x).
func PageStem(name string) string { return pageStem(name) }

// pageStem turns a page name typed by a person into a file stem that yields a
// legal, non-colliding Go file.
//
// Three things go wrong with a raw name, and all three reach here from a text
// field in the new-page dialog:
//
//   - Nothing survives normalisation. "é", "🙂", "--" all reduce to "", which
//     produced a file literally called ".glimmer.go" — a dotfile with no stem,
//     whose receiver goread derives as "Root".
//   - The stem is a Go keyword. gowrite names the receiver variable after the
//     type, so a page called "type" emitted `func (type *Type) Build()`, which
//     is not Go.
//   - The stem shadows an import the emitted file uses. A page called "layout"
//     gave a receiver variable named `layout`, and every `layout.NewVertical…`
//     call in its own Build method then resolved against the receiver.
//
// Each is a file the designer writes and then cannot open, reported as a parse
// error far from the name that caused it.
func pageStem(name string) string {
	stem := snakeIdent(name)
	if stem == "" {
		return "page"
	}
	if reservedStem(stem) {
		// Suffix rather than prefix: "type_page" still sorts and reads as the
		// page the author named.
		return stem + "_page"
	}
	return stem
}

// goKeywords cannot appear as an identifier at all.
var goKeywords = map[string]bool{
	"break": true, "case": true, "chan": true, "const": true, "continue": true,
	"default": true, "defer": true, "else": true, "fallthrough": true, "for": true,
	"func": true, "go": true, "goto": true, "if": true, "import": true,
	"interface": true, "map": true, "package": true, "range": true, "return": true,
	"select": true, "struct": true, "switch": true, "type": true, "var": true,
}

// alwaysImported are qualifiers gowrite emits into essentially every page.
// A receiver named after one of them shadows the package inside the very method
// that calls it.
var alwaysImported = []string{"layout", "theme", "catalog", "core", "models", "data", "render"}

// reservedStem reports whether a file stem would produce a receiver variable
// that is illegal or that shadows a package the emitted file imports.
func reservedStem(stem string) bool {
	if goKeywords[stem] {
		return true
	}
	for _, q := range alwaysImported {
		if stem == q {
			return true
		}
	}
	// Widget packages are imported only when a page uses one, but which widgets
	// a page ends up with is not known here — and being wrong in the safe
	// direction only costs a "_page" suffix on a page someone named "inputs".
	for _, w := range glimcat.All() {
		if w.Qualifier != "" && stem == w.Qualifier {
			return true
		}
	}
	return false
}

// pageBuilder carries the per-page state resolution accumulates: the gaps, the
// IDs handed out so far, and the bindables discovered along the way.
type pageBuilder struct {
	res      *Resolver
	ids      map[string]bool
	typeName string
	// prefix is the page's slug, prepended to every node id.
	prefix    string
	gaps      []Gap
	bindables []Bindable
}

func (p *pageBuilder) gap(where string, kind GapKind, context string, candidates ...string) {
	p.gaps = append(p.gaps, Gap{Where: where, Kind: kind, Candidates: candidates, Context: context})
}

// bind records a data-bound node. Every composite that produces one goes
// through here so the placeholder mark is derived from the entity rather than
// remembered by each composite in turn — a composite that forgot it would hand
// the binder an entity with no table behind it.
func (p *pageBuilder) bind(b Bindable) {
	b.Placeholder = p.res.placeholders[foldKey(b.Entity)]
	p.bindables = append(p.bindables, b)
}

// id returns a document-unique ID derived from hint, prefixed with the page's
// own name the way hand-written pages spell their widget ids ("groups-alert").
// The prefix also keeps a bare hint like "layout" or "core" from producing a
// local variable that shadows an import qualifier in the emitted file.
// takenRootIDs is the set of node ids a page's children may not take, seeded
// before any child is resolved.
//
// "root" is the document root's own id. The other two are the page itself: the
// emitted file declares the receiver as a variable named after the type, and
// goread reads that variable as a widget, so a child whose id normalises to the
// same name reads back as a second widget with the same identity. A page named
// "Reports" holding a button labelled "Reports" produced exactly that — the
// child took the bare page slug (id() skips the prefix when the id already IS
// the prefix, to avoid "reports-reports"), and the emitted file no longer read
// back at all. Generate then returned an error for a spec that is not even
// unusual, which the package promises never to do.
func takenRootIDs(name, typeName string) map[string]bool {
	taken := map[string]bool{"root": true}
	if s := slug(name); s != "" {
		taken[s] = true
	}
	if v := slug(models.ReceiverVarName(typeName)); v != "" {
		taken[v] = true
	}
	return taken
}

func (p *pageBuilder) id(hint string) string {
	base := slug(hint)
	if base == "" {
		base = "node"
	}
	if p.prefix != "" && base != p.prefix && !strings.HasPrefix(base, p.prefix+"-") {
		base = p.prefix + "-" + base
	}
	id := base
	for n := 2; p.ids[id]; n++ {
		id = fmt.Sprintf("%s-%d", base, n)
	}
	p.ids[id] = true
	return id
}

// applyRootBlock configures the document root from the page's root block. The
// root is always a layout host, whatever the spec called it, because the
// receiver has to arrange the page's children.
func (p *pageBuilder) applyRootBlock(root *models.NodeJSON, b Block, where string) {
	root.Props["layout"] = "Vertical"
	root.Props["spacing"] = 8
	if key := compositeKey(b.Primitive); key != "" && key != "page" && key != "section" && key != "card" {
		// A root that names something other than a page scaffold still gets a
		// container — a receiver is not a widget instance — but the intent is
		// worth reporting rather than silently flattening.
		p.gap(where, GapDropped,
			fmt.Sprintf("page root %q is the receiver widget, which is always a layout container; its own primitive was ignored", b.Primitive))
	}
	if b.Primitive != "" && compositeKey(b.Primitive) == "" {
		if _, _, ok := p.res.lookupWidget(b.Primitive); ok {
			p.gap(where, GapDropped,
				fmt.Sprintf("page root %q is the receiver widget, which is always a layout container; its own primitive was ignored", b.Primitive))
		}
	}
	if dir, ok := stringProp(b.Props, "layout", "direction", "orientation"); ok {
		root.Props["layout"] = layoutKind(dir)
	}
}

// resolveChildren resolves a block list, flattening any child the resolver had
// to hoist (a widget that cannot hold children still contributes them here).
func (p *pageBuilder) resolveChildren(blocks []Block, where string) []models.NodeJSON {
	var out []models.NodeJSON
	for _, b := range blocks {
		out = append(out, p.resolveBlock(b, where)...)
	}
	return out
}

// resolveBlock is the dispatch: composite keyword, then catalog widget, then a
// container-plus-Gap fallback.
func (p *pageBuilder) resolveBlock(b Block, parentWhere string) []models.NodeJSON {
	where := parentWhere + " / " + primitiveLabel(b)

	// A fill request describes how the resolved node sits in its parent's
	// layout, not what the widget is, so it is applied here rather than by each
	// composite in turn — and applyProps skips it for the same reason.
	nodes := p.dispatchBlock(b, where)
	if h := fillHints(b.Props); h != nil && len(nodes) > 0 {
		setHints(&nodes[0], h)
	}
	return nodes
}

// dispatchBlock is resolveBlock's three-rung lookup, split out so the fill
// hint applies to whatever rung answered.
func (p *pageBuilder) dispatchBlock(b Block, where string) []models.NodeJSON {
	// A panel-kit part routes first: flow-strip and stat-strip have no
	// widget counterpart, so their shape comes from the part, not the
	// primitive. Other parts fall through — their widget shapes already
	// map. The part key itself is routing metadata, stripped before any
	// rung so it never gaps as an unknown field.
	if part, ok := panelPartProp(b.Props); ok {
		cp := b
		cp.Props = filteredBlockProps(b, "part")
		if key, ok := partComposites[part]; ok {
			return composites[key](p, cp, where)
		}
		b = cp
	}
	if key := compositeKey(b.Primitive); key != "" {
		return composites[key](p, b, where)
	}

	typeName, distance, ok := p.res.lookupWidget(b.Primitive)
	if !ok {
		p.gap(where, GapUnknownWidget,
			fmt.Sprintf("primitive %q matched no composite and no catalog widget; emitted as a plain container so its children survive", b.Primitive),
			p.res.widgetNames...)
		return []models.NodeJSON{p.container(b, where, "Vertical")}
	}
	if distance > 0 {
		p.gap(where, GapAmbiguous,
			fmt.Sprintf("primitive %q is not a catalog name; resolved to the nearest match %q", b.Primitive, typeName),
			typeName)
	}
	return p.widget(typeName, b, where)
}

// setHints merges size hints into a node, keeping any the composite set for
// itself — a Tree already asks to stretch both ways, and a block that asks to
// fill one axis should not silently clear the other.
func setHints(node *models.NodeJSON, h map[string]any) {
	if node.Props == nil {
		node.Props = map[string]interface{}{}
	}
	merged, _ := node.Props["hints"].(map[string]interface{})
	if merged == nil {
		merged = map[string]interface{}{}
	}
	for k, v := range h {
		merged[k] = v
	}
	node.Props["hints"] = merged
}

// widget builds one catalog-backed node: registry defaults first, then the
// block's own props, then children. It returns the node followed by any
// children the widget could not hold, which the caller places beside it.
func (p *pageBuilder) widget(typeName string, b Block, where string) []models.NodeJSON {
	node := models.NodeJSON{
		Type:  typeName,
		ID:    p.id(idHint(b, typeName)),
		Props: map[string]interface{}{},
	}
	for k, v := range p.res.reg.DefaultProps(typeName) {
		node.Props[k] = v
	}
	p.applyProps(&node, b.Props, where)

	if len(b.Children) == 0 {
		return []models.NodeJSON{node}
	}
	entry := p.res.reg.Get(typeName)
	kids := p.resolveChildren(b.Children, where)
	if entry != nil && entry.AcceptsChildren {
		node.Children = append(node.Children, kids...)
		// A child-accepting widget over an entity is a one-per-row template,
		// not a record: wrap it in a stamping container and bind that, so a
		// card-like widget over Objectives stamps one per objective. Fields
		// no descendant names are reported, not guessed.
		if strings.TrimSpace(b.Entity) != "" {
			if entity, fields, ok := p.entityFields(b, where); ok {
				wrap := models.NodeJSON{
					Type: "Container",
					ID:   p.id(idHint(b, "repeater")),
					Props: map[string]interface{}{
						"layout":  "Vertical",
						"spacing": 8,
					},
				}
				wrap.Children = append(wrap.Children, node)
				bind := Bindable{NodeID: wrap.ID, Scope: BindRows, Entity: entity.Name, Item: true}
				for _, f := range fields {
					target := matchTemplateTarget(node.Children, f.Name)
					if target == "" {
						p.gap(where+"."+f.Name, GapUnboundField,
							fmt.Sprintf("%s template names no widget for field %q; the field was dropped", typeName, f.Name))
						continue
					}
					bind.Fields = append(bind.Fields, f.Name)
					bind.FieldTargets = append(bind.FieldTargets, target)
				}
				p.bind(bind)
				return []models.NodeJSON{wrap}
			}
		}
		return []models.NodeJSON{node}
	}
	// Hoisting beats dropping: the children were part of the design, and a
	// sibling placement still shows them.
	p.gap(where, GapDropped,
		fmt.Sprintf("%s cannot contain children; the block's %d children were placed beside it instead", typeName, len(kids)))
	return append([]models.NodeJSON{node}, kids...)
}

// container builds a plain layout container — the structural scaffold every
// composite that is "just an arrangement" reduces to.

// matchTemplateTarget finds the template descendant whose id names a field —
// the deterministic stand-in for the designer's field→widget mapping. Labels
// the default template emits are id'd "<field>-value", so they always match;
// authored templates match when their ids name their fields. First match in
// tree order wins; "" means nothing names it.
func matchTemplateTarget(kids []models.NodeJSON, field string) string {
	want := strings.ToLower(slug(field))
	if want == "" {
		return ""
	}
	var best string
	var walk func(nodes []models.NodeJSON)
	walk = func(nodes []models.NodeJSON) {
		for i := range nodes {
			if best != "" {
				return
			}
			if strings.Contains(strings.ToLower(nodes[i].ID), want) {
				best = nodes[i].ID
				return
			}
			walk(nodes[i].Children)
		}
	}
	walk(kids)
	return best
}

func (p *pageBuilder) container(b Block, where, direction string) models.NodeJSON {
	node := models.NodeJSON{
		Type: "Container",
		ID:   p.id(idHint(b, direction+"-group")),
		Props: map[string]interface{}{
			"layout":  direction,
			"spacing": 8,
		},
	}
	if dir, ok := stringProp(b.Props, "layout", "direction", "orientation"); ok {
		node.Props["layout"] = layoutKind(dir)
	}
	if title, ok := stringProp(b.Props, "title", "heading", "label"); ok && title != "" {
		node.Children = append(node.Children, models.NodeJSON{
			Type:  "Label",
			ID:    p.id(slug(title) + "-heading"),
			Props: map[string]interface{}{"Text": title},
		})
	}
	node.Children = append(node.Children, p.resolveChildren(b.Children, where)...)
	return node
}

// fillHints reads a scaffold's request to grow into its parent's spare space.
//
// A row widget stretches on its own (treeComposite), but a scaffold wrapping
// one does not, and a stretchy child inside a non-stretchy parent still ends up
// at its natural height. Without a way to say which section is the one that
// grows, every multi-section page renders as a band of content above empty
// space.
func fillHints(props map[string]any) map[string]any {
	raw, ok := anyProp(props, "fill", "stretch", "grow", "expand")
	if !ok {
		return nil
	}
	axis := "both"
	switch v := raw.(type) {
	case bool:
		if !v {
			return nil
		}
	case string:
		axis = foldKey(v)
	default:
		return nil
	}
	switch axis {
	case "both", "true", "yes", "1", "":
		return map[string]any{"stretchH": 1, "stretchV": 1}
	case "vertical", "v", "height", "y":
		return map[string]any{"stretchV": 1}
	case "horizontal", "h", "width", "x":
		return map[string]any{"stretchH": 1}
	}
	return nil
}

// applyProps copies a block's abstract prop hints onto a node, matching each
// key against the widget's own field names. A key that matches nothing is
// reported rather than passed through — an unrecognised prop would vanish
// silently at emit time.
func (p *pageBuilder) applyProps(node *models.NodeJSON, props map[string]any, where string) {
	if len(props) == 0 {
		return
	}
	fields := p.res.fieldNames(node.Type)
	variants := catalog.Variants(baseName(node.Type))

	keys := make([]string, 0, len(props))
	for k := range props {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	for _, k := range keys {
		v := props[k]
		switch foldKey(k) {
		case "id":
			// Identity, not a widget field: idHint already consumed it
			// for the node ID. Reporting it here would gap every
			// template child that names its bound field.
			continue
		case "variant", "variantname":
			p.applyVariant(node, v, variants, where)
			continue
		case "layout", "direction", "orientation":
			if s, ok := v.(string); ok && p.isLayoutHost(node.Type) {
				node.Props["layout"] = layoutKind(s)
				continue
			}
		case "spacing":
			if p.isLayoutHost(node.Type) {
				node.Props["spacing"] = v
				continue
			}
		case "fill", "stretch", "grow", "expand":
			// resolveBlock turned layout verbs into size hints on the
			// resolved node; reporting one as an unknown prop here would
			// be a false gap. But "fill" is ALSO a color field (Badge,
			// Card, Container style slots): a value fillHints does not
			// read as an axis ("Primary", "token:Theme/…") is the field,
			// not the verb — fall through to field matching. An axis word
			// ("both", "vertical", "horizontal") is the verb resolveBlock
			// already applied; matching it onto the colour field too
			// would hand the writer a "colour" named "both", which a
			// save refuses (sourcetrip.InvalidValues).
			if foldKey(k) == "fill" {
				if _, isBool := v.(bool); !isBool && fillHints(map[string]any{"fill": v}) == nil {
					break
				}
			}
			continue
		}
		if match, ok := foldMatch(k, fields); ok {
			// An enum field takes one of its option constants; a spec names
			// the option by its catalog label ("Scroll" for OverflowScroll).
			// The emitter writes only a constant, and a save refuses any other
			// spelling (sourcetrip.InvalidValues), so the label is translated
			// here — or, naming no option, reported like any unusable hint.
			if s, isStr := v.(string); isStr {
				if opts := p.res.enumOptions(node.Type, match); len(opts) > 0 {
					if name, ok := enumOptionForHint(s, opts); ok {
						node.Props[match] = name
					} else {
						p.gap(where, GapDropped,
							fmt.Sprintf("%s.%s has no option %q; the hint was dropped", node.Type, match, s), opts...)
					}
					continue
				}
			}
			node.Props[match] = v
			continue
		}
		// A selection is a list of option indices ("selected": [1]); the
		// widgets that carry one (Checkbox, SelectableList) keep it as
		// map[int]bool, which no catalog field names — so it is normalized
		// here rather than matched. A Segmented ButtonGroup is single-select:
		// its selection is the Active index. A scalar "selected"
		// (ComboBox.Selected int) is NOT hijacked: it falls through to normal
		// field matching below.
		if foldKey(k) == "selected" {
			if idx, ok := selectedIndices(v); ok {
				if node.Type == "ButtonGroup" && len(idx) > 0 {
					node.Props["Active"] = idx[0]
				} else {
					node.Props["Selected"] = idx
				}
				continue
			}
		}
		// A design model names the visible string "title", "label", "value",
		// "text", "caption" or "content" almost interchangeably; the catalog
		// calls it Text, Label, Message (Snackbar) or Body (Alert). foldMatch
		// above only fires on exact names, so without this a button's "Submit"
		// or a field's "Hello world" is dropped as a Gap while the widget
		// survives without its content. The order is load-bearing: Text is the
		// displayed string on Button, Label and TextInput alike; Message and
		// Body only where the widget has them instead.
		if isVisibleStringHint(k) {
			if match, ok := firstFoldMatch(fields, "Text", "Label", "Message", "Body"); ok {
				node.Props[match] = v
				continue
			}
		}
		p.gap(where, GapDropped,
			fmt.Sprintf("%s has no field %q; the hint was dropped", node.Type, k), fields...)
	}
}

// applyVariant honours either spelling of a variant hint. A widget's styling
// can be named two ways — the registered variant ("Icon") or the typed enum
// constant the widget's own Variant field takes ("ButtonIcon") — and a design
// model has no reason to know which. The registered variant wins when both
// resolve, because it carries structural overrides as well as styling.
func (p *pageBuilder) applyVariant(node *models.NodeJSON, v any, variants []string, where string) {
	name, _ := v.(string)
	if name == "" {
		return
	}
	if match, ok := foldMatch(name, variants); ok {
		node.Props["VariantName"] = match
		return
	}
	// "ButtonIcon" is the enum spelling of the "Icon" variant.
	if trimmed := strings.TrimPrefix(foldKey(name), foldKey(baseName(node.Type))); trimmed != foldKey(name) {
		if match, ok := foldMatch(trimmed, variants); ok {
			node.Props["VariantName"] = match
			return
		}
	}
	if match, ok := foldMatch(name, p.res.enumOptions(node.Type, "Variant")); ok {
		node.Props["Variant"] = match
		return
	}
	p.gap(where, GapAmbiguous,
		fmt.Sprintf("%s has no variant %q; the widget kept its default styling", node.Type, name),
		variants...)
}

// enumOptionForHint resolves a spec's spelling of an enum option to the
// option's constant name: the constant itself (case and punctuation folded);
// else the catalog label, which is the constant less the prefix every option
// shares ("Scroll" → OverflowScroll, "Read only" → DrawOverlayReadOnly,
// "Large" → ButtonSizeLarge, not ButtonSizeExtraLarge); else the one option
// the label ends. A label that ends two options and is no option's label is
// ambiguous and resolves to neither.
func enumOptionForHint(hint string, opts []string) (string, bool) {
	if match, ok := foldMatch(hint, opts); ok {
		return match, true
	}
	h := foldKey(hint)
	if h == "" {
		return "", false
	}
	if cut := sharedWordPrefix(opts); cut > 0 {
		for _, o := range opts {
			if foldKey(o[cut:]) == h {
				return o, true
			}
		}
	}
	found := ""
	for _, o := range opts {
		if strings.HasSuffix(foldKey(o), h) {
			if found != "" {
				return "", false
			}
			found = o
		}
	}
	return found, found != ""
}

// sharedWordPrefix is the length of the longest prefix every option shares
// that ends at a word boundary (the next byte opens a capitalised word), or 0
// when there is fewer than two options or no such prefix.
func sharedWordPrefix(opts []string) int {
	if len(opts) < 2 {
		return 0
	}
	n := len(opts[0])
	for _, o := range opts[1:] {
		i := 0
		for i < n && i < len(o) && o[i] == opts[0][i] {
			i++
		}
		n = i
	}
	for ; n > 0; n-- {
		boundary := true
		for _, o := range opts {
			if n >= len(o) || o[n] < 'A' || o[n] > 'Z' {
				boundary = false
				break
			}
		}
		if boundary {
			return n
		}
	}
	return 0
}

// enumOptions returns the constant names a widget's enum field accepts, so a
// spec hint can be checked against them before it is emitted as an identifier.
func (r *Resolver) enumOptions(typeName, field string) []string {
	entry := r.reg.Get(typeName)
	if entry == nil {
		return nil
	}
	key := entry.GoType
	if key == "" && entry.Qualifier != "" {
		key = "*" + entry.Qualifier + "." + entry.Type
	}
	schema, ok := widgetschema.WidgetRegistry[key]
	if !ok {
		return nil
	}
	for _, f := range schema.ConfigFields {
		if f.Name != field {
			continue
		}
		out := make([]string, 0, len(f.EnumOptions))
		for _, o := range f.EnumOptions {
			out = append(out, o.Name)
		}
		return out
	}
	return nil
}

func (p *pageBuilder) isLayoutHost(typeName string) bool {
	entry := p.res.reg.Get(typeName)
	return entry != nil && entry.AcceptsChildren
}

// fieldNames returns the designer-editable field names of a widget type, so a
// prop hint can be matched against something authoritative rather than guessed.
func (r *Resolver) fieldNames(typeName string) []string {
	entry := r.reg.Get(typeName)
	if entry == nil {
		return nil
	}
	seen := map[string]bool{}
	var names []string
	add := func(n string) {
		if n == "" || seen[n] {
			return
		}
		seen[n] = true
		names = append(names, n)
	}
	// The curated list and the generated schema disagree on purpose: curation
	// is what a designer surface should offer, while the schema is everything
	// the emitter can actually write. A spec hint may legitimately name either
	// — a Label's Text is a constructor argument, so it is in the schema but
	// not in the curated inspector list.
	for _, f := range entry.ConfigFields {
		add(f.Name)
	}
	key := entry.GoType
	if key == "" && entry.Qualifier != "" {
		key = "*" + entry.Qualifier + "." + entry.Type
	}
	if schema, ok := widgetschema.WidgetRegistry[key]; ok {
		for _, f := range schema.ConfigFields {
			add(f.Name)
		}
	}
	sort.Strings(names)
	return names
}

// lookupWidget resolves a primitive to a catalog type name: exact (via the
// registry, which also maps legacy type names), then case-insensitive,
// then nearest spelling. distance is 0 for an exact or case-fold hit and
// >0 when the name had to be repaired.
func (r *Resolver) lookupWidget(name string) (string, int, bool) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", 0, false
	}
	if e := r.reg.Get(name); e != nil {
		return e.Type, 0, true
	}
	folded := foldKey(name)
	for _, w := range glimcat.All() {
		if foldKey(w.Name) == folded {
			return w.Name, 0, true
		}
	}
	// Nearest spelling, but only for names close enough that the match is
	// obvious — "Buttn" should resolve, "Widget" should not.
	best, bestDist := "", 1<<30
	for _, w := range glimcat.All() {
		d := editDistance(folded, foldKey(w.Name))
		if d < bestDist || (d == bestDist && w.Name < best) {
			best, bestDist = w.Name, d
		}
	}
	if best != "" && bestDist <= maxNameDistance(folded) {
		return best, bestDist, true
	}
	return "", 0, false
}

// maxNameDistance is the edit budget for a nearest-spelling match: one edit for
// short names, two for longer ones. Wider than that and the "repair" is really
// a guess, which belongs to a model rung, not this one.
func maxNameDistance(name string) int {
	if len(name) >= 8 {
		return 2
	}
	if len(name) >= 4 {
		return 1
	}
	return 0
}

func editDistance(a, b string) int {
	if a == b {
		return 0
	}
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, min(cur[j-1]+1, prev[j-1]+cost))
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}

// baseName strips a project-widget qualifier so variant lookup keys on the
// catalog base ("Tree", "Button").
func baseName(typeName string) string {
	if i := strings.LastIndex(typeName, "."); i >= 0 {
		return typeName[i+1:]
	}
	return typeName
}

// foldMatch finds the candidate that equals s ignoring case and separators.
func foldMatch(s string, candidates []string) (string, bool) {
	f := foldKey(s)
	for _, c := range candidates {
		if foldKey(c) == f {
			return c, true
		}
	}
	return "", false
}

// selectedIndices normalizes a "selected" hint into a sorted,
// de-duplicated list of option indices. Accepts the shapes a design
// model (or JSON) produces: []int, []float64, []any of either.
func selectedIndices(v any) ([]int, bool) {
	var out []int
	switch t := v.(type) {
	case []int:
		out = append([]int{}, t...)
	case []float64:
		for _, f := range t {
			out = append(out, int(f))
		}
	case []any:
		for _, e := range t {
			switch n := e.(type) {
			case int:
				out = append(out, n)
			case int64:
				out = append(out, int(n))
			case float64:
				out = append(out, int(n))
			default:
				return nil, false
			}
		}
	default:
		return nil, false
	}
	seen := map[int]bool{}
	uniq := out[:0]
	for _, n := range out {
		if n < 0 || seen[n] {
			continue
		}
		seen[n] = true
		uniq = append(uniq, n)
	}
	sort.Ints(uniq)
	return uniq, true
}

// isVisibleStringHint reports whether k is one of the names a design model
// reaches for when it means "the string the user sees".
func isVisibleStringHint(k string) bool {
	switch foldKey(k) {
	case "title", "label", "caption", "text", "value", "content":
		return true
	}
	return false
}

// firstFoldMatch returns the first wanted name present in fields,
// compared case-insensitively.
func firstFoldMatch(fields []string, wants ...string) (string, bool) {
	for _, w := range wants {
		if match, ok := foldMatch(w, fields); ok {
			return match, true
		}
	}
	return "", false
}

// foldKey normalises a name for comparison: lower-cased, with separators
// removed, so "detail view", "DetailView", and "detail_view" all agree.
func foldKey(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// slug turns a label into an ID fragment: lower-cased, hyphen-separated.
func slug(s string) string {
	words := splitWords(s)
	for i, w := range words {
		words[i] = strings.ToLower(w)
	}
	return strings.Join(words, "-")
}

// humanize turns a field name into a column heading or input label.
func humanize(s string) string {
	words := splitWords(s)
	if len(words) == 0 {
		return s
	}
	for i, w := range words {
		if i == 0 {
			words[i] = strings.ToUpper(w[:1]) + strings.ToLower(w[1:])
			continue
		}
		words[i] = strings.ToLower(w)
	}
	return strings.Join(words, " ")
}

// stringProp reads the first of keys present in props as a string.
func stringProp(props map[string]any, keys ...string) (string, bool) {
	for _, k := range keys {
		for pk, pv := range props {
			if foldKey(pk) != foldKey(k) {
				continue
			}
			if s, ok := pv.(string); ok {
				return s, true
			}
		}
	}
	return "", false
}

// anyProp reads the first of keys present in props, whatever its type.
func anyProp(props map[string]any, keys ...string) (any, bool) {
	for _, k := range keys {
		for pk, pv := range props {
			if foldKey(pk) == foldKey(k) {
				return pv, true
			}
		}
	}
	return nil, false
}

// stringsProp reads the first of keys present in props as a string list,
// accepting both []string and the []any a JSON decode produces.
func stringsProp(props map[string]any, keys ...string) ([]string, bool) {
	for _, k := range keys {
		for pk, pv := range props {
			if foldKey(pk) != foldKey(k) {
				continue
			}
			switch v := pv.(type) {
			case []string:
				return v, true
			case []any:
				out := make([]string, 0, len(v))
				for _, e := range v {
					if s, ok := e.(string); ok {
						out = append(out, s)
					}
				}
				return out, true
			case string:
				return []string{v}, true
			}
		}
	}
	return nil, false
}

// layoutKind maps a direction hint onto the layout names sourcetrip accepts.
func layoutKind(s string) string {
	switch foldKey(s) {
	case "horizontal", "row", "h", "inline":
		return "Horizontal"
	case "grid":
		return "Grid"
	case "wrap", "flow":
		return "Wrap"
	default:
		return "Vertical"
	}
}

// primitiveLabel is the human-facing name of a block in a Gap's Where path.
func primitiveLabel(b Block) string {
	if b.Primitive == "" {
		return "(unnamed block)"
	}
	if b.Entity != "" {
		return b.Primitive + "(" + b.Entity + ")"
	}
	return b.Primitive
}

// idHint picks the most descriptive source for a node's ID.
func idHint(b Block, fallback string) string {
	if title, ok := stringProp(b.Props, "id"); ok && title != "" {
		return title
	}
	if b.Entity != "" {
		return b.Entity + "-" + fallback
	}
	if title, ok := stringProp(b.Props, "title", "heading", "label", "text"); ok && title != "" {
		return title
	}
	return fallback
}
