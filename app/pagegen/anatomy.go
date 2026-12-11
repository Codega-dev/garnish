package pagegen

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"example.com/garnish/app/models"
	glimcat "github.com/ricochet2200/glimmer/catalog"
)

// AnatomyVersion is the envelope/anatomy schema this translator reads —
// the same number mci stamps as designsvc.EnvelopeVersion. Anything else
// is refused outright: a silent reinterpretation of an unknown shape is
// how pixels get guessed.
const AnatomyVersion = 1

// AnatomyDoc mirrors mci's anatomy.json (mci/internal/designsvc0884): the
// machine-readable half of a design round. It is a deliberate mirror, not
// an import — garnish must never depend on mci — so when the design side
// bumps EnvelopeVersion this struct and its translator move with it.
type AnatomyDoc struct {
	Version  int              `json:"version"`
	Kind     string           `json:"kind"`
	Rows     []AnatomyRow     `json:"rows"`
	Datasets []AnatomyDataset `json:"datasets,omitempty"`
}

// AnatomyLayout is a row's arrangement of its children. Gap is a Space
// multiple (tokens only), converted to pixels at translate time.
type AnatomyLayout struct {
	Dir string `json:"dir"`
	Gap int    `json:"gap"`
}

// AnatomyRow mirrors designsvc.AnatomyRow plus the builder-facing keys
// the contract added for design → glimmer: strings, parent, layout and
// props. Every key except n, id and content is optional; absent keys
// degrade to the builder's defaults, never to guesses.
type AnatomyRow struct {
	N           int    `json:"n"`
	ID          string `json:"id"`
	Widget      string `json:"widget"`
	Variant     string `json:"variant,omitempty"`
	Fields      string `json:"fields,omitempty"`
	Content     string `json:"content"`
	Source      string `json:"source,omitempty"`
	Cardinality string `json:"cardinality,omitempty"`
	Stamps      string `json:"stamps,omitempty"`
	Command     string `json:"command,omitempty"`
	Board       string `json:"board,omitempty"`
	New         bool   `json:"new,omitempty"`
	Why         string `json:"why,omitempty"`
	Part        string `json:"part,omitempty"`
	// Stub mirrors designsvc's stub-only marker. The builder has no use for
	// it (a stub still needs its row); it rides along so the mirror stays
	// exact across contract changes.
	Stub bool `json:"stub,omitempty"`

	Text        string   `json:"text,omitempty"`
	Label       string   `json:"label,omitempty"`
	Title       string   `json:"title,omitempty"`
	Body        string   `json:"body,omitempty"`
	Columns     []string `json:"columns,omitempty"`
	Options     []string `json:"options,omitempty"`
	Placeholder string   `json:"placeholder,omitempty"`
	Helper      string   `json:"helper,omitempty"`

	Parent string         `json:"parent,omitempty"`
	Layout *AnatomyLayout `json:"layout,omitempty"`
	Props  map[string]any `json:"props,omitempty"`

	// Card names the file a subtree is split out into: the row and its
	// descendants build as cards/<card>.glimmer.go, and the page constructs
	// that card where the row sat. Optional. The design side passes unknown
	// row keys through as props, so a card named there arrives as
	// props["card"]; the typed field wins when both are present.
	Card string `json:"card,omitempty"`
}

// AnatomyDataset mirrors designsvc.Dataset with typed fields.
type AnatomyDataset struct {
	Name        string         `json:"name"`
	From        string         `json:"from,omitempty"`
	Fields      []AnatomyField `json:"fields,omitempty"`
	Cardinality string         `json:"cardinality,omitempty"`
	// Kind says what the source is: "table" (the default — a new omni table
	// the build creates), "ticket" (a typed ticket kind), "series", "file",
	// or "rpc" (the reply of a reverse-RPC handler, pushed into the page; no
	// table, no query). Optional; the caller's catalog may override it.
	Kind string `json:"kind,omitempty"`
}

// AnatomyField is one dataset field: name plus a closed abstract type
// (text, integer, number, boolean, timestamp, date, time, uuid,
// enum(a,b)) — SQL-flavoured, never omni DSL. The builder maps it onto
// DSL base types deterministically.
type AnatomyField struct {
	Name string `json:"name"`
	Type string `json:"type,omitempty"`
}

// baseWidgetName strips a package qualifier ("inputs.Tree" → "Tree"):
// the primitive matcher is permissive, and qualifiers would only make
// near-misses miss. An empty widget stays empty — the unknown-primitive
// path reports it where the widget would go.
func baseWidgetName(qualified string) string {
	if i := strings.LastIndex(qualified, "."); i >= 0 {
		return qualified[i+1:]
	}
	return qualified
}

// ParseAnatomyDoc parses and version-checks an anatomy.json document.
func ParseAnatomyDoc(data []byte) (*AnatomyDoc, error) {
	var doc AnatomyDoc
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("pagegen: anatomy is not valid JSON: %w", err)
	}
	if doc.Version != AnatomyVersion {
		return nil, fmt.Errorf("pagegen: anatomy version %d, this builder reads version %d", doc.Version, AnatomyVersion)
	}
	return &doc, nil
}

// cardName is the card a row names for itself: the typed key, else the
// props key the design side passes unknown keys through under.
func (r AnatomyRow) cardName() string {
	if c := strings.TrimSpace(r.Card); c != "" {
		return c
	}
	if s, ok := r.Props["card"].(string); ok {
		return strings.TrimSpace(s)
	}
	return ""
}

// AnatomyCard is one subtree a build splits out of its page into
// cards/<Stem>.glimmer.go. design_build and design_verify both read the split
// from here, so the builder and the verifier never disagree about which rows
// moved.
type AnatomyCard struct {
	// Name is the card as the design wrote it: the row's card key, or the
	// row's id when the split came from a board change.
	Name string
	// Stem is the file stem (cards/<Stem>.glimmer.go) and TypeName the
	// receiver type goread derives from it. Both are repaired from Name when
	// Name is not a legal, free stem; Note says how.
	Stem     string
	TypeName string
	Note     string
	// RootID is the row that roots the subtree; Rows lists the subtree's row
	// ids, root first, then in row order. A nested card's rows belong to that
	// card, not to this one.
	RootID string
	Rows   []string
}

// Cards lists the subtrees the anatomy splits out as cards, in row order of
// their roots. A row is a card root when it names a card (card, or
// props["card"]) and has a parent to hang from, or when its board differs
// from its parent's board — the design drew it on its own screen, so it is
// its own file. A row that names a card but has no parent is the root of its
// board's page already; there is nothing to split.
func (d *AnatomyDoc) Cards() []AnatomyCard {
	first := map[string]*AnatomyRow{}
	for i := range d.Rows {
		id := d.Rows[i].ID
		if id == "" {
			continue
		}
		if _, dup := first[id]; !dup {
			first[id] = &d.Rows[i]
		}
	}
	nameOf := map[string]string{}
	var roots []string
	for i := range d.Rows {
		r := &d.Rows[i]
		if r.ID == "" || first[r.ID] != r || strings.TrimSpace(r.Parent) == "" {
			continue
		}
		parent, ok := first[strings.TrimSpace(r.Parent)]
		if !ok {
			continue
		}
		name := r.cardName()
		if name == "" && parent.Board != r.Board {
			name = r.ID
		}
		if name == "" {
			continue
		}
		nameOf[r.ID] = name
		roots = append(roots, r.ID)
	}
	if len(roots) == 0 {
		return nil
	}
	// owner is the nearest card root at or above a row ("" for a row that
	// stays on its board's page). The seen guard keeps a parent cycle from
	// looping; the translator reports the cycle itself.
	owner := func(id string) string {
		seen := map[string]bool{}
		for id != "" && !seen[id] {
			seen[id] = true
			if _, ok := nameOf[id]; ok {
				return id
			}
			r, ok := first[id]
			if !ok {
				return ""
			}
			id = strings.TrimSpace(r.Parent)
		}
		return ""
	}
	members := map[string][]string{}
	for i := range d.Rows {
		r := &d.Rows[i]
		if r.ID == "" || first[r.ID] != r {
			continue
		}
		if o := owner(r.ID); o != "" && r.ID != o {
			members[o] = append(members[o], r.ID)
		}
	}
	used := map[string]bool{}
	out := make([]AnatomyCard, 0, len(roots))
	for _, id := range roots {
		stem, typeName, note := cardIdentity(nameOf[id], used)
		used[stem] = true
		out = append(out, AnatomyCard{
			Name: nameOf[id], Stem: stem, TypeName: typeName, Note: note,
			RootID: id, Rows: append([]string{id}, members[id]...),
		})
	}
	return out
}

// cardIdentity turns a card name into its file stem and receiver type, and
// repairs the three ways a name goes wrong: it normalises to nothing or to a
// reserved word (pageStem's "_page" suffix), it names a catalog widget — the
// page resolves a card by its type name, and the catalog would win — or it is
// already taken by an earlier card.
func cardIdentity(name string, used map[string]bool) (stem, typeName, note string) {
	stem = pageStem(name)
	typeName = models.DeriveReceiverTypeName(stem + ".glimmer.go")
	if clashesWithWidget(typeName) {
		note = fmt.Sprintf("card %q would shadow the catalog widget %s; built as %s_card", name, typeName, stem)
		stem += "_card"
		typeName = models.DeriveReceiverTypeName(stem + ".glimmer.go")
	}
	if used[stem] {
		base := stem
		for n := 2; used[stem]; n++ {
			stem = fmt.Sprintf("%s_%d", base, n)
		}
		typeName = models.DeriveReceiverTypeName(stem + ".glimmer.go")
		note = fmt.Sprintf("card %q repeats an earlier card's file; built as %s", name, stem)
	}
	return stem, typeName, note
}

// clashesWithWidget reports whether a type name would resolve to something
// other than the card: a composite keyword (dispatch tries those first) or a
// catalog widget, folded the way the resolver looks widgets up.
func clashesWithWidget(typeName string) bool {
	if compositeKey(typeName) != "" {
		return true
	}
	want := foldKey(typeName)
	for _, w := range glimcat.All() {
		if foldKey(w.Name) == want {
			return true
		}
	}
	return false
}

// TranslateAnatomy turns a design round's anatomy into a PageSpec: rows
// become blocks nested by parent, strings/props/variants become block
// props, parts route to composites, and datasets become entities. It
// returns gaps for everything the design left for a person (wires,
// untyped fields, unresolvable refs) and an error only when no page
// can be built at all (cyclic parents, unknown kind).
//
// Every layout it returns is built from a design (PageLayout.FromDesign): the
// rows' ids are the widget ids, and the root row is a widget. A subtree the
// anatomy names as a card (AnatomyDoc.Cards) leaves its board's page as a layout
// of its own, with a block that constructs it by type name in its place; the
// page layouts come first, the cards after them.
//
// Card designs become single-card preview pages; widget designs are
// refused with a gap — painted parts need a glimmer author, and a
// builder must say so rather than emit an empty page.
func TranslateAnatomy(doc *AnatomyDoc, pageName string) (PageSpec, []Gap, error) {
	t := &anatomyTranslator{doc: doc, pageName: pageName}
	return t.translate()
}

type anatomyTranslator struct {
	doc      *AnatomyDoc
	pageName string
	gaps     []Gap
}

func (t *anatomyTranslator) gap(where string, kind GapKind, format string, args ...any) {
	t.gaps = append(t.gaps, Gap{Where: where, Kind: kind, Context: fmt.Sprintf(format, args...)})
}

func (t *anatomyTranslator) translate() (PageSpec, []Gap, error) {
	kind := strings.ToLower(strings.TrimSpace(t.doc.Kind))
	switch kind {
	case "page", "card":
		// Card designs preview as one page: the card is stamped per row
		// at runtime, so a static preview binds nothing — row.* sources
		// gap below, honestly.
	case "widget":
		t.gap("anatomy", GapDropped, "widget designs need a glimmer author for painted parts; the builder emits no page")
		return PageSpec{}, t.gaps, nil
	default:
		return PageSpec{}, nil, fmt.Errorf("pagegen: anatomy kind %q, want page, card or widget", t.doc.Kind)
	}

	entities := t.translateDatasets()
	pages := t.translateBoards()
	if len(pages) == 0 {
		return PageSpec{}, t.gaps, fmt.Errorf("pagegen: anatomy names no rows")
	}
	return PageSpec{Name: t.pageName, Entities: entities, Pages: pages}, t.gaps, nil
}

// designFieldType maps a dataset field's abstract type onto the SQL
// flavour EntitySpec speaks. Unknown or empty types default to text
// with an honest gap — the builder maps, it never invents precision.
func (t *anatomyTranslator) designFieldType(where, name, typ string) FieldSpec {
	out := FieldSpec{Name: name}
	switch strings.ToLower(strings.TrimSpace(typ)) {
	case "", "text":
		out.SQLType = "text"
	case "integer":
		out.SQLType = "integer"
	case "number":
		out.SQLType = "numeric"
	case "boolean":
		out.SQLType = "boolean"
	case "timestamp":
		out.SQLType = "timestamptz"
	case "date":
		out.SQLType = "date"
	case "time":
		out.SQLType = "time"
	case "uuid":
		out.SQLType = "uuid"
		out.Unique = true
	default:
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(typ)), "enum(") && strings.HasSuffix(strings.TrimSpace(typ), ")") {
			inner := strings.TrimSpace(typ)[5 : len(strings.TrimSpace(typ))-1]
			out.SQLType = "enum(" + inner + ")"
		} else {
			out.SQLType = "text"
			t.gap(where, GapUnknownType, "dataset field %q has type %q; read as text", name, typ)
		}
	}
	return out
}

func (t *anatomyTranslator) translateDatasets() []EntitySpec {
	var out []EntitySpec
	for _, d := range t.doc.Datasets {
		if strings.TrimSpace(d.Name) == "" {
			t.gap("datasets", GapDropped, "a dataset with no name was dropped")
			continue
		}
		// Entities default to tables unless the design names a kind. A
		// series-needing chart bound to a table still renders — the binder,
		// not the shape, is what the kind tunes.
		kind, ok := datasetKind(d.Kind)
		if !ok {
			t.gap("dataset "+d.Name, GapUnknownKind, "dataset %q has kind %q; read as a table", d.Name, d.Kind)
		}
		e := EntitySpec{Kind: kind, Name: d.Name, Doc: d.From}
		for _, f := range d.Fields {
			e.Fields = append(e.Fields, t.designFieldType("dataset "+d.Name, f.Name, f.Type))
		}
		out = append(out, e)
	}
	return out
}

// datasetKind maps a dataset's kind word onto an EntityKind. Empty means the
// default table; ok is false for a word that names no kind (read as a table).
func datasetKind(word string) (EntityKind, bool) {
	switch strings.ToLower(strings.TrimSpace(word)) {
	case "", "table":
		return EntityTable, true
	case "series":
		return EntitySeries, true
	case "file":
		return EntityFile, true
	case "ticket":
		return EntityTicket, true
	case "rpc":
		return EntityRPC, true
	}
	return EntityTable, false
}

// translateBoards groups rows by board — one screen per board — and builds
// a page per group with its rows nested by parent. A subtree the anatomy
// names as a card (Cards) leaves its board: it becomes a layout of its own,
// and a placeholder block that constructs it by type name takes its place.
// Page layouts come first, cards after them in row order.
func (t *anatomyTranslator) translateBoards() []PageLayout {
	cards := t.doc.Cards()
	cardAt := map[string]AnatomyCard{}
	for _, c := range cards {
		cardAt[c.RootID] = c
		if c.Note != "" {
			t.gap(t.rowWhere("", c.RootID), GapAmbiguous, "%s", c.Note)
		}
	}
	first := map[string]*AnatomyRow{}
	for i := range t.doc.Rows {
		if id := t.doc.Rows[i].ID; id != "" && first[id] == nil {
			first[id] = &t.doc.Rows[i]
		}
	}
	for i := range t.doc.Rows {
		r := &t.doc.Rows[i]
		if _, split := cardAt[r.ID]; !split && first[r.ID] == r && r.cardName() != "" {
			t.gap(t.rowWhere(r.Board, r.ID), GapDropped,
				"row %q names card %q but has no parent to hang it from; it stays on its board's page", r.ID, r.cardName())
		}
	}
	ownerOf := func(id string) string {
		seen := map[string]bool{}
		for id != "" && !seen[id] {
			seen[id] = true
			if _, ok := cardAt[id]; ok {
				return id
			}
			r, ok := first[id]
			if !ok {
				return ""
			}
			id = strings.TrimSpace(r.Parent)
		}
		return ""
	}

	byBoard := map[string][]AnatomyRow{}
	var boards []string
	addBoard := func(b string, r AnatomyRow) {
		if _, ok := byBoard[b]; !ok {
			boards = append(boards, b)
		}
		byBoard[b] = append(byBoard[b], r)
	}
	byCard := map[string][]AnatomyRow{}
	for i := range t.doc.Rows {
		r := t.doc.Rows[i]
		o := ""
		if r.ID != "" && first[r.ID] == &t.doc.Rows[i] {
			o = ownerOf(r.ID)
		}
		switch {
		case o == "":
			addBoard(r.Board, r)
		case r.ID != o:
			byCard[o] = append(byCard[o], r)
		default:
			// The card's root is the root of its own file...
			root := r
			root.Parent = ""
			byCard[o] = append(byCard[o], root)
			// ...and a placeholder stands where it sat in its parent's page.
			parent := first[strings.TrimSpace(r.Parent)]
			ph := t.cardPlaceholder(cardAt[o], r, parent.Board)
			if po := ownerOf(parent.ID); po != "" {
				byCard[po] = append(byCard[po], ph)
			} else {
				addBoard(parent.Board, ph)
			}
		}
	}

	sort.Strings(boards)
	var pages []PageLayout
	for _, b := range boards {
		name := t.pageName
		if len(boards) > 1 && strings.TrimSpace(b) != "" {
			name = t.pageName + "-" + slug(boardStem(b))
		}
		root := t.translateTree(b, byBoard[b])
		if root == nil {
			continue
		}
		pages = append(pages, PageLayout{Name: name, Root: *root, FromDesign: true})
	}
	for _, c := range cards {
		rows := byCard[c.RootID]
		root := t.translateTree(first[c.RootID].Board, rows)
		if root == nil {
			continue
		}
		pages = append(pages, PageLayout{Name: c.Stem, Root: *root, FromDesign: true, Card: true})
	}
	return pages
}

// cardPlaceholder is the row that stands in a page for a card split out of
// it: a block whose primitive is the card's type name (Generate registers the
// card under that name, so it resolves like any widget), id'd for the card
// rather than for the row — the row's own id belongs to the root widget
// inside the card's file, and two widgets must not share an id. The row's
// stretch rides along, since it describes how the card sits in its parent.
func (t *anatomyTranslator) cardPlaceholder(c AnatomyCard, r AnatomyRow, parentBoard string) AnatomyRow {
	props := map[string]any{"id": slug(c.Stem) + "-card"}
	if fp, _ := ParseFields(r.Widget, r.Fields); fp != nil {
		if s, ok := fp[FieldStretch]; ok {
			props[FieldStretch] = s
		}
	}
	return AnatomyRow{
		N: r.N, ID: r.ID, Widget: c.TypeName, Content: "none",
		Parent: r.Parent, Board: parentBoard, Props: props,
	}
}

// boardStem reduces "Main.dc.html" to "Main" for multi-board page names.
func boardStem(board string) string {
	if i := strings.LastIndex(board, "."); i >= 0 {
		board = board[:i]
		if j := strings.LastIndex(board, "."); j >= 0 {
			board = board[:j]
		}
	}
	if strings.TrimSpace(board) == "" {
		return "screen"
	}
	return board
}

// translateTree nests one board's rows by parent id and returns the root
// block. Unresolvable parents attach to the root with a gap; multiple
// roots wrap in a vertical container with a gap; a parent cycle is an
// error — no tree, no page.
func (t *anatomyTranslator) translateTree(board string, rows []AnatomyRow) *Block {
	byID := map[string]*AnatomyRow{}
	for i := range rows {
		if rows[i].ID == "" {
			t.gap(t.boardWhere(board), GapDropped, "a row with no id was dropped")
			continue
		}
		if _, dup := byID[rows[i].ID]; dup {
			t.gap(t.boardWhere(board), GapDropped, "duplicate row id %q; the later row was dropped", rows[i].ID)
			continue
		}
		byID[rows[i].ID] = &rows[i]
	}
	kids := map[string][]string{}
	var roots []string
	for id := range byID {
		p := byID[id].Parent
		if strings.TrimSpace(p) == "" {
			roots = append(roots, id)
			continue
		}
		if _, ok := byID[p]; !ok {
			t.gap(t.rowWhere(board, id), GapUnresolvedRef, "row %q names unknown parent %q; attached to the root", id, p)
			roots = append(roots, id)
			continue
		}
		kids[p] = append(kids[p], id)
	}
	// Deterministic child order: the design's row order, not map order.
	order := map[string]int{}
	for i := range rows {
		if _, ok := byID[rows[i].ID]; ok {
			if _, seen := order[rows[i].ID]; !seen {
				order[rows[i].ID] = len(order)
			}
		}
	}
	for p := range kids {
		ids := kids[p]
		sort.Slice(ids, func(i, j int) bool { return order[ids[i]] < order[ids[j]] })
		kids[p] = ids
	}
	sort.Slice(roots, func(i, j int) bool { return order[roots[i]] < order[roots[j]] })
	if len(roots) == 0 {
		if len(byID) == 0 {
			return nil
		}
		t.gap(t.boardWhere(board), GapDropped, "board has rows but no root; every row names a parent in a loop")
		return nil
	}
	// Cycle check: every row must reach a root by following parents.
	depth := map[string]bool{}
	var visit func(id string, chain map[string]bool) bool
	visit = func(id string, chain map[string]bool) bool {
		if chain[id] {
			return false
		}
		if depth[id] {
			return true
		}
		chain[id] = true
		p := byID[id].Parent
		ok := true
		if strings.TrimSpace(p) != "" {
			if _, known := byID[p]; known {
				ok = visit(p, chain)
			}
		}
		delete(chain, id)
		depth[id] = ok
		return ok
	}
	for id := range byID {
		//nolint:revive // chain map intentionally fresh per root walk
		if !visit(id, map[string]bool{}) {
			t.gap(t.boardWhere(board), GapDropped, "parent links loop; no page can be built")
			return nil
		}
	}
	var build func(id string) Block
	build = func(id string) Block {
		r := byID[id]
		b := t.translateRow(board, r)
		for _, k := range kids[id] {
			c := build(k)
			b.Children = append(b.Children, c)
		}
		return b
	}
	if len(roots) == 1 {
		b := build(roots[0])
		return &b
	}
	t.gap(t.boardWhere(board), GapDropped, "board has %d roots; wrapped in one vertical container", len(roots))
	root := Block{Primitive: "Container", Props: map[string]any{"layout": "Vertical", "spacing": 8}}
	for _, id := range roots {
		c := build(id)
		root.Children = append(root.Children, c)
	}
	return &root
}

func (t *anatomyTranslator) boardWhere(board string) string {
	if strings.TrimSpace(board) == "" {
		return "anatomy"
	}
	return "anatomy/" + board
}

func (t *anatomyTranslator) rowWhere(board, id string) string {
	return t.boardWhere(board) + "/" + id
}

// translateRow maps one anatomy row onto a PageSpec block. Curated
// string keys win over the free-form props map (they passed Validate);
// props fills the rest, so state hints ride along untouched.
func (t *anatomyTranslator) translateRow(board string, r *AnatomyRow) Block {
	where := t.rowWhere(board, r.ID)
	b := Block{Primitive: baseWidgetName(r.Widget), Props: map[string]any{}}
	if strings.TrimSpace(r.Variant) != "" {
		b.Props["Variant"] = r.Variant
	}
	// The design's fields are props, not commentary: what ParseFields
	// understands lands after the variant (so a field refines the
	// variant's look), and what it does not is a gap, never a drop.
	fieldProps, unknownFields := ParseFields(r.Widget, r.Fields)
	for k, v := range fieldProps {
		b.Props[k] = v
	}
	for _, u := range unknownFields {
		t.gap(where, GapDropped, "row %q field %q is outside the builder's field vocabulary; left for a person", r.ID, u)
	}
	t.gapLostStyle(where, r, fieldProps)
	setStr := func(key, v string) {
		if strings.TrimSpace(v) == "" {
			return
		}
		b.Props[key] = v
	}
	setStr("text", r.Text)
	setStr("label", r.Label)
	setStr("title", r.Title)
	setStr("body", r.Body)
	if len(r.Columns) > 0 {
		b.Fields = append([]string{}, r.Columns...)
		if rowShapedWidget(r.Widget) {
			// The design's titles are the table's headers, exactly as
			// written: they ride under their own key so a bound entity can
			// supply data without supplying headers (see treeComposite).
			titles := make([]any, len(r.Columns))
			for i, c := range r.Columns {
				titles[i] = c
			}
			b.Props["columns"] = titles
		}
	}
	if len(r.Options) > 0 {
		opts := make([]any, len(r.Options))
		for i, o := range r.Options {
			opts[i] = o
		}
		b.Props["Options"] = opts
	}
	setStr("placeholder", r.Placeholder)
	// The anatomy says "helper"; the catalog field is HelperText (TextInput,
	// ComboBox, ColorField). Under the design's own word it gapped as a
	// field no widget has.
	setStr("HelperText", r.Helper)
	if strings.TrimSpace(r.Part) != "" {
		b.Props["part"] = r.Part
	}
	if r.Layout != nil {
		// Direction passes through raw; layoutKind normalizes it
		// downstream ("vertical" → Vertical). Spacing rides the
		// theme-following "space:<mult>" string, never pixels.
		if dir := strings.TrimSpace(r.Layout.Dir); dir != "" {
			b.Props["layout"] = dir
		}
		if r.Layout.Gap > 0 {
			b.Props["spacing"] = fmt.Sprintf("space:%d", r.Layout.Gap)
		} else if r.Layout.Gap < 0 {
			t.gap(where, GapDropped, "row %q has a negative layout gap; ignored", r.ID)
		}
	}
	for k, v := range r.Props {
		if _, taken := b.Props[k]; !taken {
			b.Props[k] = v
		}
	}
	// A card name routes the subtree to its own file (Cards); it is not a
	// widget field and would gap as one.
	delete(b.Props, "card")
	// The row id is the construction id by convention: page-render's
	// layout map and design_verify both join a row to its widget through
	// it, so it rides as the id hint every rung consumes. An explicit
	// props id (a page keeping a historical id) wins.
	if _, taken := b.Props["id"]; !taken && strings.TrimSpace(r.ID) != "" {
		b.Props["id"] = r.ID
	}
	if len(b.Props) == 0 {
		b.Props = nil
	}
	t.translateBinding(board, r, &b)
	if strings.TrimSpace(r.Command) != "" {
		t.gap(where, GapDropped, "row %q raises %q; wires are not built, bind the command by hand", r.ID, r.Command)
	}
	if r.New {
		// A NEW row names no buildable widget; the unknown-primitive
		// path below reports it where the widget would go.
		b.Primitive = "NEW " + strings.TrimSpace(r.Widget)
	}
	return b
}

// gapLostStyle reports the rows whose widget name the resolver routes to a
// structural composite rather than the catalog widget: "Container" becomes
// the section scaffold, which applies no style fields. Stretch and fixed
// sizes still land (the resolver applies stretch to whatever node answers,
// the scaffold keeps sizes), so only the fields that are lost are named.
// A "Toolbar" row builds a real inputs.Toolbar through the toolbar
// composite, so its fields ride applyProps like any catalog widget's and
// there is nothing summary to report here.
func (t *anatomyTranslator) gapLostStyle(where string, r *AnatomyRow, fieldProps map[string]any) {
	base := baseWidgetName(strings.TrimSpace(r.Widget))
	var composite string
	switch base {
	case "Container":
		composite = "the section scaffold (a plain layout container)"
	default:
		return
	}
	// The variant half of this loss predates field parsing and is what
	// design_verify reports per row (variant: want X, found none); this
	// gap names the fields, which only became props with ParseFields.
	var lost []string
	keys := make([]string, 0, len(fieldProps))
	for k := range fieldProps {
		// Stretch and fixed sizes land: the scaffold carries them as size
		// hints (compositeSection). Everything else it has no setter for.
		if k == FieldStretch || k == FieldFixedW || k == FieldFixedH {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		lost = append(lost, fmt.Sprintf("%s=%v", k, fieldProps[k]))
	}
	if len(lost) == 0 {
		return
	}
	t.gap(where, GapDropped, "row %q (%s) resolves to %s, so fields %s are not applied; set them by hand", r.ID, r.Widget, composite, strings.Join(lost, ", "))
}

// translateBinding maps a row's bound source onto an entity reference.
// "dataset.field" names the entity and surfaces the field; anything
// else (card "row.field" locals, bare names) has no entity behind it
// and gaps honestly: the widget keeps its shape, rows stay unbound.
//
// A bound row keeps its cite (Source, Cardinality) on the block for the
// binding rung and the push setters. A bound table keeps the design's column
// titles exactly, under the block's "columns" prop; whether they match the
// entity's fields — and so whether the table binds — is decided where the
// entity's kind is known, when the page resolves (designTree), not here: the
// caller's catalog may yet turn the dataset into a push source.
func (t *anatomyTranslator) translateBinding(board string, r *AnatomyRow, b *Block) {
	if strings.ToLower(strings.TrimSpace(r.Content)) != "bound" {
		return
	}
	where := t.rowWhere(board, r.ID)
	ds, _, ok := splitSource(r.Source)
	if !ok {
		t.gap(where, GapUnboundField, "row %q is bound to %q with no dataset behind it; emitted unbound", r.ID, r.Source)
		return
	}
	b.Entity = ds
	b.Fields = nil
	b.Source = strings.TrimSpace(r.Source)
	b.Cardinality = strings.TrimSpace(r.Cardinality)
}

// rowShapedWidget reports whether a row's widget resolves to the row-oriented
// composites (table, list, tree) — the widgets whose columns the design names
// header by header.
func rowShapedWidget(widget string) bool {
	switch compositeKey(baseWidgetName(strings.TrimSpace(widget))) {
	case "table", "list", "tree":
		return true
	}
	return false
}

// splitSource splits "dataset.field" into its halves. ok is false when
// there is no dataset part to bind against.
func splitSource(source string) (ds, field string, ok bool) {
	s := strings.TrimSpace(source)
	i := strings.IndexByte(s, '.')
	if i <= 0 || i == len(s)-1 {
		return "", strings.TrimSpace(s), false
	}
	return strings.TrimSpace(s[:i]), strings.TrimSpace(s[i+1:]), true
}

// CatalogPackage is the glimmer package a catalog widget is constructed from
// ("charts" for Chart, "inputs" for Button), and false for a name the catalog
// does not hold. design_verify matches a row's widget by it, because the
// design spells packages as it likes (inputs.Chart) and the catalog knows
// where the widget really lives.
func CatalogPackage(typeName string) (string, bool) {
	want := foldKey(baseWidgetName(typeName))
	if want == "" {
		return "", false
	}
	for _, w := range glimcat.All() {
		if foldKey(w.Name) == want && w.Qualifier != "" {
			return w.Qualifier, true
		}
	}
	return "", false
}
