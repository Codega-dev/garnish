package pagegen

import (
	"fmt"
	"go/format"
	"go/parser"
	"go/token"
	"sort"
	"strconv"
	"strings"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/sourcetrip"
	"github.com/ricochet2200/glimmer/core"
)

// Options configures one Generate run: how the deployment-specific parts of a
// schema are filled in, which Go package the pages belong to, and — when the
// schema has already been applied — what the server says it looks like.
type Options struct {
	Schema SchemaOptions
	// Package is the Go package the emitted pages declare. Default "pages".
	Package string
	// Live is the applied schema to bind against. Leave it zero to bind
	// against the schema Generate itself produced, which is what a greenfield
	// run does before anything has been applied.
	Live LiveSchema
	// Templates is the page-template library a PageLayout's Template or
	// Describe is expanded against. Leave it nil and a layout that asks for a
	// template gets a Gap instead — never a silently empty page.
	Templates TemplateLibrary
}

// Result is one generated application: the schema to apply and the pages to
// write, each already proved to read back, re-emit identically, and render.
//
// **invariant:** every GeneratedPage's Source is the output of emitting its
// Page, and has passed the goread + byte-re-emit + headless-render gate. What
// follows Build() when the layout binds a push source (the record type and its
// setters, pushSource) is appended after the gate and parsed as Go, not read
// back; goread ignores code outside Build.
// **invariant:** the page-structure rules have run over every GeneratedPage,
// and everything they found is in the []Gap returned alongside the Result — a
// generated page is never held to a lower bar than a hand-authored one.
// **invariant:** the emitted id is the anatomy id. A layout built from a design
// (PageLayout.FromDesign) emits each block's id prop verbatim — no page prefix,
// no renumbering — so the row id a design names is the id the handover, the
// designer and design_verify find the widget under. An id that cannot be
// emitted as written (not a normalised id, or one the receiver owns) arrives as
// a Gap that says what it became.
type Result struct {
	Schema Schema
	// Pages are the pages to write, then the cards split out of them: a card
	// entry's FileName sits under cards/ and its source is in package cards.
	Pages []GeneratedPage
}

// GeneratedPage pairs a resolved page with the file to write for it.
type GeneratedPage struct {
	Page *Page
	// Source is the .glimmer.go file content; write it to Page.FileName.
	Source []byte
}

// Generate runs the whole deterministic layer: entities become schema DSL,
// pages become documents, data blocks become queries, and every document is
// emitted and proved.
//
// It returns an error only when something structural fails — invalid generated
// DSL, or a document that will not read back or render. Everything the spec
// left ambiguous comes back as gaps alongside a complete, working result, which
// is what lets a caller decide whether to ship it, ask a model, or ask the user.
//
// Two kinds of layout are not plain pages. A layout built from a design
// (FromDesign) keeps its ids and its root widget, and a Card layout is emitted
// to cards/ for the other layouts to construct: every layout can name a card by
// its type name, because Generate registers each card as a project widget in
// the registry the layout resolves against. Entities of kind rpc are not
// tables: they reach no schema, no query and no Dataset, and the layouts that
// bind them get typed setters instead (appendPush).
func Generate(spec PageSpec, opts Options) (*Result, []Gap, error) {
	if opts.Package == "" {
		opts.Package = "pages"
	}

	tables, rpc := splitPushEntities(spec.Entities)
	schema, gaps := GenerateSchema(tables, opts.Schema)
	if err := schema.Validate(); err != nil {
		return nil, gaps, err
	}

	live := opts.Live
	if len(live.Tables) == 0 {
		// Nothing applied yet: describe what we just generated, so the binder
		// still knows which columns are hidden or sortable.
		var err error
		if live, err = LiveSchemaFromDSL("pagegen.dsl", schema.DSL); err != nil {
			return nil, gaps, err
		}
	}
	binder := Binder{Schema: schema, Live: live}

	cards := cardTypes(spec.Pages)

	result := &Result{Schema: schema}
	for _, layout := range spec.Pages {
		// A layout may name a template instead of spelling its tree out. The
		// expansion runs here, before resolution, so a templated page and a
		// hand-specified one are the same thing by the time anything downstream
		// sees them — which is what keeps the designer's picker and a layer-1
		// model on one code path rather than two that drift.
		layout, placeholders, expandGaps := expandLayout(layout, spec.Entities, opts.Templates)
		gaps = append(gaps, expandGaps...)

		// Placeholders render but are not persisted: they stand in for slots
		// nothing was bound to, so they reach the resolver and never the schema.
		entities := spec.Entities
		if len(placeholders) > 0 {
			entities = append(append([]EntitySpec(nil), entities...), placeholders...)
		}

		// A fresh registry per page mirrors how goread reads one file at a
		// time: the receiver type it registers belongs to that page alone.
		reg := catalog.New()
		registerCards(reg, cards, layout)
		res := NewResolver(reg, entities)
		res.MarkPlaceholders(placeholders)
		var page *Page
		var pageGaps []Gap
		if layout.FromDesign {
			page, pageGaps = res.resolveDesignPage(layout)
		} else {
			page, pageGaps = res.ResolvePage(layout)
		}
		gaps = append(gaps, pageGaps...)

		// A push source has no table behind it, so its regions are not
		// bindables: the binder would only report each one as having no
		// generated table.
		page.Bindables = withoutPush(page.Bindables, rpc)
		if layout.FromDesign {
			page.Bindables = withoutCharts(page)
		}
		titles := columnSnapshot(page)
		gaps = append(gaps, binder.BindPage(page)...)
		restoreColumns(page, titles)

		pkg := opts.Package
		if layout.Card {
			pkg = "cards"
		}
		src, emitGaps, err := EmitPage(reg, page, pkg)
		if err != nil {
			return nil, gaps, fmt.Errorf("page %q: %w", layout.Name, err)
		}
		gaps = append(gaps, emitGaps...)

		if regions := pushRegions(layout.Root, rpc); len(regions) > 0 {
			var pushGaps []Gap
			src, pushGaps, err = appendPush(reg, page, pkg, src, regions)
			if err != nil {
				return nil, gaps, fmt.Errorf("page %q: %w", layout.Name, err)
			}
			gaps = append(gaps, pushGaps...)
		}
		result.Pages = append(result.Pages, GeneratedPage{Page: page, Source: src})
	}
	return result, gaps, nil
}

// splitPushEntities separates the entities that become schema from the push
// sources (kind rpc), which become setters.
func splitPushEntities(entities []EntitySpec) (tables []EntitySpec, rpc map[string]EntitySpec) {
	rpc = map[string]EntitySpec{}
	for _, e := range entities {
		if e.Kind == EntityRPC {
			rpc[foldKey(e.Name)] = e
			continue
		}
		tables = append(tables, e)
	}
	return tables, rpc
}

// withoutPush drops the bindables that read a push source.
func withoutPush(binds []Bindable, rpc map[string]EntitySpec) []Bindable {
	if len(rpc) == 0 {
		return binds
	}
	out := binds[:0:0]
	for _, b := range binds {
		if _, push := rpc[foldKey(b.Entity)]; !push {
			out = append(out, b)
		}
	}
	return out
}

// withoutCharts drops the chart bindables of a page built from a design. A
// chart's channels (which column is x, which is y, which separates series) are
// the data wizard's choice, and the writer emits no query for a chart bound to
// plain columns — it would drop the dataset and still write the data imports,
// a page its own gate refuses. The binding rung records the cite in the ledger
// instead, like every binding the build proposes but does not apply.
func withoutCharts(page *Page) []Bindable {
	out := page.Bindables[:0:0]
	for _, b := range page.Bindables {
		if n := page.Document.FindByID(b.NodeID); n != nil && n.Type == "Chart" {
			continue
		}
		out = append(out, b)
	}
	return out
}

// columnSnapshot records the headers of every table the binder is about to
// bind. The binder rebuilds a bound table's columns from the entity's field
// names, which would rename a design's headers ("Created At") to its own
// humanized spelling; restoreColumns puts the design's back.
func columnSnapshot(page *Page) map[string][]any {
	snap := map[string][]any{}
	for _, b := range page.Bindables {
		if b.Scope != BindRows || b.Item {
			continue
		}
		if node := page.Document.FindByID(b.NodeID); node != nil {
			if cols, ok := node.Props["Columns"].([]any); ok {
				snap[b.NodeID] = append([]any(nil), cols...)
			}
		}
	}
	return snap
}

// restoreColumns re-applies the snapshotted headers where the binder kept the
// column count — the binder only rewrites a table that is bound, and it keeps
// exactly the columns that survived, so an equal count means a one-to-one
// rebuild. A bound table that lost a column keeps the binder's list: the
// dataset's columns are aligned to that one.
func restoreColumns(page *Page, snap map[string][]any) {
	ids := make([]string, 0, len(snap))
	for id := range snap {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		node := page.Document.FindByID(id)
		if node == nil {
			continue
		}
		if cols, ok := node.Props["Columns"].([]any); ok && len(cols) == len(snap[id]) {
			node.Props["Columns"] = snap[id]
		}
	}
}

// resolveDesignPage resolves a layout built from a design. It differs from
// ResolvePage in the two places the design is the authority:
//
//   - ids. Every node id is the design's row id, verbatim: the page carries no
//     id prefix, and the receiver reserves only "root" and its own variable
//     name. An id that cannot be emitted as written — it is not a normalised
//     id (slug would rewrite it), or it is one the receiver already owns —
//     still resolves, and arrives as a Gap that names the id it became.
//   - the root. The root row is a real widget with its own layout, added as the
//     receiver's single child, so a verifier walking parents finds the whole
//     chain. The receiver itself only hosts it.
//
// Like ResolvePage it never fails.
func (r *Resolver) resolveDesignPage(page PageLayout) (*Page, []Gap) {
	name := page.Name
	if strings.TrimSpace(name) == "" {
		name = "Page"
	}
	stem := pageStem(name)
	typeName := models.DeriveReceiverTypeName(stem + ".glimmer.go")
	// Two ids belong to the receiver: "root", the document root's own, and the
	// receiver's variable name, which goread reads as a widget — a child whose
	// Go local is that same name reads back as a second widget with the same
	// identity (a page called Runs holding a row "runs" does not read back).
	// Only a single-word type can meet a normalised id there: a camel-cased
	// receiver ("gpuRuleForm") is never a slug.
	pb := &pageBuilder{
		res:      r,
		ids:      map[string]bool{"root": true, models.ReceiverVarName(typeName): true},
		typeName: typeName,
	}
	doc := models.New()
	doc.Root.Props["layout"] = "Vertical"
	doc.Root.Props["spacing"] = 0
	pb.checkDesignIDs(page.Root, name)
	root, held := detachOrientations(page.Root, map[string]string{})
	doc.Root.Children = pb.resolveBlock(root, name)
	pb.attachOrientations(doc, held, name)

	fileName := stem + ".glimmer.go"
	if page.Card {
		fileName = "cards/" + fileName
	}
	return &Page{
		Name:      page.Name,
		TypeName:  typeName,
		FileName:  fileName,
		Document:  doc,
		Bindables: pb.bindables,
	}, pb.gaps
}

// detachOrientations lifts a Splitter's orientation constant out of its block
// props, on a copy, and returns it keyed by the splitter's id. A prop named
// Orientation reaches applyProps, which reads it as the layout direction of a
// container (the splitter holds children) and drops the constant; the writer
// wants it as the constructor's argument, on the node under that name. The
// caller's blocks are not touched.
func detachOrientations(b Block, held map[string]string) (Block, map[string]string) {
	out := b
	if baseWidgetName(b.Primitive) == "Splitter" {
		if v, ok := stringProp(b.Props, "Orientation"); ok && strings.HasPrefix(v, "Splitter") {
			if id, ok := stringProp(b.Props, "id"); ok && id != "" {
				held[id] = v
				props := make(map[string]any, len(b.Props))
				for k, pv := range b.Props {
					if foldKey(k) != "orientation" {
						props[k] = pv
					}
				}
				out.Props = props
			}
		}
	}
	if len(b.Children) > 0 {
		out.Children = make([]Block, len(b.Children))
		for i, c := range b.Children {
			out.Children[i], held = detachOrientations(c, held)
		}
	}
	return out, held
}

// attachOrientations sets each held orientation on the node it was lifted
// for, found by id; a splitter the build no longer has under that id gaps.
func (p *pageBuilder) attachOrientations(doc *models.Document, held map[string]string, where string) {
	ids := make([]string, 0, len(held))
	for id := range held {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		node := doc.FindByID(slug(id))
		if node == nil || node.Type != "Splitter" {
			p.gap(where+" / "+id, GapDropped, fmt.Sprintf("splitter %q is not in the built page; its orientation %s was not applied", id, held[id]))
			continue
		}
		node.Props["Orientation"] = held[id]
	}
}

// checkDesignIDs reports the ids a design layout cannot keep as written. The
// resolver still emits something for each (slug normalises, the id set
// de-duplicates); this says what, so an id is never changed silently.
func (p *pageBuilder) checkDesignIDs(b Block, where string) {
	recv := models.ReceiverVarName(p.typeName)
	walkBlocks(b, func(blk Block, _ string) {
		id, ok := stringProp(blk.Props, "id")
		if !ok || id == "" {
			return
		}
		switch {
		case slug(id) != id:
			p.gap(where+" / "+id, GapAmbiguous,
				fmt.Sprintf("id %q is not a normalised widget id; it is emitted as %q", id, slug(id)))
		case id == "root":
			p.gap(where+" / "+id, GapAmbiguous,
				fmt.Sprintf("id %q belongs to the page's root; it is emitted as %q", id, id+"-2"))
		case id == recv:
			p.gap(where+" / "+id, GapAmbiguous,
				fmt.Sprintf("id %q is the page receiver's own name, which the reader takes for a widget; it is emitted as %q", id, id+"-2"))
		}
	})
}

// cardTypes lists, for every Card layout in the spec, the type name other
// layouts construct it by. The type is derived from the layout name exactly as
// ResolvePage derives a page's receiver, so the constructor a page calls and
// the type the card's own Build() is declared on cannot disagree.
func cardTypes(layouts []PageLayout) []string {
	var out []string
	for _, l := range layouts {
		if l.Card {
			out = append(out, cardTypeName(l))
		}
	}
	return out
}

func cardTypeName(l PageLayout) string {
	name := l.Name
	if strings.TrimSpace(name) == "" {
		name = "Page"
	}
	return models.DeriveReceiverTypeName(pageStem(name) + ".glimmer.go")
}

// registerCards makes every card in the spec resolvable by type name in reg,
// except the layout's own — a card's file defines that type, it does not
// construct it. A card is a project widget: the registry entry lets the
// resolver place it, and the sourcetrip registration lets the emitter write
// cards.NewX(id) for it and the render gate stand a box in for it (the real
// widget is hand-written beside the card's Build, and does not exist yet when
// the build runs). A type another registration already owns is left alone.
func registerCards(reg *catalog.Registry, cards []string, self PageLayout) {
	own := ""
	if self.Card {
		own = cardTypeName(self)
	}
	for _, typeName := range cards {
		if typeName == own || reg.Get(typeName) != nil {
			continue
		}
		reg.Register(&catalog.Entry{
			Type:        typeName,
			Description: "Card split out of a design — see cards/" + snakeIdent(typeName) + ".glimmer.go.",
			Constructor: "New" + typeName,
			Qualifier:   "cards",
			GoType:      "*cards." + typeName,
		})
		if sourcetrip.IsProjectWidget(typeName) {
			continue
		}
		typeName := typeName
		sourcetrip.RegisterProjectWidget(typeName, sourcetrip.ProjectWidget{
			Qualifier: "cards",
			Build:     func(id string) core.Widget { return core.NewBaseWidget(id) },
			EmitGoCall: func(varName, id, targetPkg string) string {
				ctor := "cards.New" + typeName
				if targetPkg == "cards" {
					ctor = "New" + typeName
				}
				return varName + " := " + ctor + "(" + strconv.Quote(id) + ")"
			},
		})
	}
}

// pushRegion is one bound block of a layout whose source is a push source.
type pushRegion struct {
	id, source, cardinality string
	entity                  EntitySpec
	// columns are the design's column titles for a row-shaped region.
	columns []string
}

// pushRegions lists, in tree order, every block that names an id and reads a
// push source — one setter each.
func pushRegions(root Block, rpc map[string]EntitySpec) []pushRegion {
	if len(rpc) == 0 {
		return nil
	}
	var out []pushRegion
	walkBlocks(root, func(b Block, _ string) {
		e, push := rpc[foldKey(b.Entity)]
		if !push {
			return
		}
		id, ok := stringProp(b.Props, "id")
		if !ok || id == "" {
			return
		}
		out = append(out, pushRegion{id: id, source: b.Source, cardinality: b.Cardinality, entity: e, columns: b.Fields})
	})
	return out
}

// appendPush adds, after the gated source, what a layout needs to receive a
// push source: one record type per source (its fields, in the design's order,
// typed from the dataset) and one setter per bound region. The setters are the
// seam the host fills: each finds its widget by id and takes the typed value;
// what the widget shows of it is the person's to write, the same hand-off the
// binding ledger records. Nothing here queries anything.
func appendPush(reg *catalog.Registry, page *Page, pkg string, src []byte, regions []pushRegion) ([]byte, []Gap, error) {
	recv := models.ReceiverVarName(page.TypeName)
	var gaps []Gap
	var b strings.Builder
	b.WriteString("\n// Push scope — the sources below are not omni tables, so no Dataset or query\n")
	b.WriteString("// is generated. The host pushes each reply through these setters.\n")

	declared := map[string]bool{}
	for _, r := range regions {
		rec := recordTypeName(page.TypeName, r.entity.Name)
		if declared[rec] {
			continue
		}
		declared[rec] = true
		fmt.Fprintf(&b, "\n// %s is one record of the push source %s, fields in the design's order.\n", rec, r.entity.Name)
		fmt.Fprintf(&b, "type %s struct {\n", rec)
		for _, f := range recordFields(r.entity) {
			fmt.Fprintf(&b, "\t%s %s\n", f.goName, f.goType)
		}
		b.WriteString("}\n")
	}

	var imports []string

	for _, r := range regions {
		node := page.Document.FindByID(r.id)
		if node == nil {
			gaps = append(gaps, Gap{Where: "page " + page.Name + " / " + r.id, Kind: GapUnboundField,
				Context: fmt.Sprintf("push region %q is not in the built page; no setter was written", r.id)})
			continue
		}
		rec := recordTypeName(page.TypeName, r.entity.Name)
		param := rec
		if strings.EqualFold(r.cardinality, "list") {
			param = "[]" + rec
		}
		widgetType, qual, base := "", "", ""
		if entry := reg.Get(node.Type); entry != nil && entry.Qualifier != "" {
			base = entry.Type
			if entry.Qualifier == pkg {
				widgetType = "*" + entry.Type
			} else {
				qual = entry.Qualifier + "."
				widgetType = "*" + qual + entry.Type
			}
		}
		cite := strings.TrimSpace(r.source)
		if cite == "" {
			cite = r.entity.Name
		}
		fmt.Fprintf(&b, "\n// %s receives what %s shows from %s (rpc source %s).\n", setterName(r.id), r.id, cite, r.entity.Name)
		fmt.Fprintf(&b, "func (%s *%s) %s(v %s) {\n", recv, page.TypeName, setterName(r.id), param)
		if widgetType != "" {
			fmt.Fprintf(&b, "\tw, _ := core.FindByID(%s, %q).(%s)\n", recv, r.id, widgetType)
		} else {
			fmt.Fprintf(&b, "\tw := core.FindByID(%s, %q)\n", recv, r.id)
		}
		b.WriteString("\tif w == nil {\n\t\treturn\n\t}\n")
		if widgetType == "" {
			b.WriteString("\t// TODO(binding): show v in w.\n\t_ = v\n}\n")
			continue
		}
		body, uses := pushBody(r, base, qual)
		if body == "" {
			b.WriteString("\t// TODO(binding): show v in w.\n\t_ = v\n}\n")
			continue
		}
		b.WriteString(body)
		b.WriteString("}\n")
		imports = append(imports, uses...)
	}

	out := append(append([]byte(nil), src...), b.String()...)
	out, err := addImports(out, append([]string{"github.com/ricochet2200/glimmer/core"}, imports...)...)
	if err != nil {
		return src, gaps, fmt.Errorf("pagegen: push setters for %s: %w", page.FileName, err)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), page.FileName, out, parser.AllErrors); err != nil {
		return src, gaps, fmt.Errorf("pagegen: push setters for %s do not parse: %w", page.FileName, err)
	}
	return out, gaps, nil
}

// recordField is one field of a push record type: its Go name (deduplicated
// in the design's order) and Go type.
type recordField struct {
	name, goName, goType string
}

// recordFields names a push source's record fields the one way both the
// record type and the setter bodies read them.
func recordFields(e EntitySpec) []recordField {
	var out []recordField
	used := map[string]bool{}
	for _, f := range e.Fields {
		name := pascalIdent(f.Name)
		if name == "" {
			continue
		}
		for n := 2; used[name]; n++ {
			name = fmt.Sprintf("%s%d", pascalIdent(f.Name), n)
		}
		used[name] = true
		out = append(out, recordField{name: f.Name, goName: name, goType: recordGoType(f.SQLType)})
	}
	return out
}

// fieldNamed finds a record field by its dataset name or Go name, folded.
func fieldNamed(fields []recordField, name string) (recordField, bool) {
	k := foldKey(name)
	if k == "" {
		return recordField{}, false
	}
	for _, f := range fields {
		if foldKey(f.name) == k || foldKey(f.goName) == k {
			return f, true
		}
	}
	return recordField{}, false
}

// citedField is the record field a region's source path names by its last
// segment ("gpuQueue.pausedCount" → pausedCount); ok is false when the path
// names no single field (a bare source, or a joined cite like "a + .b").
func citedField(r pushRegion, fields []recordField) (recordField, bool) {
	cite := strings.TrimSpace(r.source)
	if cite == "" || strings.ContainsAny(cite, "+/ ") {
		return recordField{}, false
	}
	parts := strings.Split(cite, ".")
	return fieldNamed(fields, parts[len(parts)-1])
}

// textOf renders one record field as the string a widget shows, and the
// import that rendering needs ("" when none).
func textOf(expr string, f recordField) (string, string) {
	switch f.goType {
	case "string":
		return expr, ""
	case "int":
		return "strconv.Itoa(" + expr + ")", "strconv"
	case "float64":
		return "strconv.FormatFloat(" + expr + ", 'g', -1, 64)", "strconv"
	case "bool":
		return "strconv.FormatBool(" + expr + ")", "strconv"
	}
	return "fmt.Sprint(" + expr + ")", "fmt"
}

// textWidgets are the widgets whose shown string is SetText: Label and the
// widgets built on it (Link, Button, and Chip, which is a Button).
var textWidgets = map[string]bool{"Label": true, "Link": true, "Button": true, "Chip": true}

// pushBody writes the common setter bodies, after the widget lookup: a text
// widget shows the cited field of one record; a ComboBox offers the cited
// field of every record; a Tree lists one row per record when every column
// title names a record field (column 0 the row label). Anything else is the
// person's to write and returns "", which keeps the TODO. base is the
// widget's catalog type, qual its package qualifier ("inputs." or "").
func pushBody(r pushRegion, base, qual string) (string, []string) {
	fields := recordFields(r.entity)
	list := strings.EqualFold(r.cardinality, "list")
	var b strings.Builder
	var uses []string
	use := func(imp string) {
		if imp != "" {
			uses = append(uses, imp)
		}
	}
	switch {
	case !list && textWidgets[base]:
		f, ok := citedField(r, fields)
		if !ok {
			return "", nil
		}
		text, imp := textOf("v."+f.goName, f)
		use(imp)
		fmt.Fprintf(&b, "\tw.SetText(%s)\n", text)
	case list && base == "ComboBox":
		f, ok := citedField(r, fields)
		if !ok {
			return "", nil
		}
		text, imp := textOf("rec."+f.goName, f)
		use(imp)
		b.WriteString("\topts := make([]string, 0, len(v))\n")
		fmt.Fprintf(&b, "\tfor _, rec := range v {\n\t\topts = append(opts, %s)\n\t}\n", text)
		b.WriteString("\tw.SetOptions(opts)\n")
	case list && base == "Tree" && len(r.columns) > 0:
		cols := make([]recordField, len(r.columns))
		for i, c := range r.columns {
			f, ok := fieldNamed(fields, c)
			if !ok {
				return "", nil
			}
			cols[i] = f
		}
		fmt.Fprintf(&b, "\troot := &%sTreeNode{Expanded: true}\n", qual)
		b.WriteString("\tfor _, rec := range v {\n")
		label, imp := textOf("rec."+cols[0].goName, cols[0])
		use(imp)
		texts := []string{`""`}
		for _, c := range cols[1:] {
			t, imp := textOf("rec."+c.goName, c)
			use(imp)
			texts = append(texts, t)
		}
		fmt.Fprintf(&b, "\t\troot.Children = append(root.Children, &%sTreeNode{Label: %s, Texts: []string{%s}})\n",
			qual, label, strings.Join(texts, ", "))
		b.WriteString("\t}\n\tw.SetRoot(root)\n")
	default:
		return "", nil
	}
	return b.String(), uses
}

// setterName is the method a push region's host calls: Set + the region id in
// Go's spelling ("gpu-tree" → SetGpuTree).
func setterName(id string) string {
	name := pascalIdent(id)
	if name == "" {
		name = "Region"
	}
	return "Set" + name
}

// recordTypeName names a push source's record type. It carries the page's type
// so two files of one package (every card is in package cards) never declare
// the same name.
func recordTypeName(pageType, entity string) string {
	return pageType + pascalIdent(entity) + "Record"
}

// recordGoType maps a dataset field's SQL type onto the Go type a pushed
// record carries it as. Times stay text: a reply carries them as strings, and
// parsing is the host's call.
func recordGoType(sqlType string) string {
	switch MapSQLType(sqlType).Base {
	case "int":
		return "int"
	case "decimal":
		return "float64"
	case "bool":
		return "bool"
	case "jsonb", "vector", "ltree":
		return "any"
	}
	return "string"
}

// addImports inserts the import paths a file lacks into its import block and
// re-formats it, so the block stays sorted.
func addImports(src []byte, paths ...string) ([]byte, error) {
	text := string(src)
	var missing []string
	for _, p := range paths {
		if !strings.Contains(text, strconv.Quote(p)) {
			missing = append(missing, p)
		}
	}
	if len(missing) == 0 {
		return src, nil
	}
	i := strings.Index(text, "import (\n")
	if i < 0 {
		return nil, fmt.Errorf("no import block to extend")
	}
	at := i + len("import (\n")
	var ins strings.Builder
	for _, p := range missing {
		ins.WriteString("\t" + strconv.Quote(p) + "\n")
	}
	return format.Source([]byte(text[:at] + ins.String() + text[at:]))
}
