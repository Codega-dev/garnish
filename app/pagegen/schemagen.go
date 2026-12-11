package pagegen

import (
	"fmt"
	"strconv"
	"strings"

	"example.com/omni/gen/parser"
)

// SchemaOptions carries the values a DSL block needs that a PageSpec cannot
// supply, because they describe the deployment rather than the design: which
// storage backend a file block writes to, and how long a series keeps raw
// rows. The zero value is usable — see defaults.
type SchemaOptions struct {
	// StorageAdapter is the @storage adapter name for file blocks.
	// Default "local".
	StorageAdapter string
	// SeriesRetain is the @retain interval for series blocks, in DSL
	// shorthand ("7d", "1mo", "forever"). Default "forever", which the
	// migration emitter reads as "no retention policy". Empty after
	// defaulting means the directive is omitted entirely.
	SeriesRetain string
}

func (o SchemaOptions) withDefaults() SchemaOptions {
	if o.StorageAdapter == "" {
		o.StorageAdapter = "local"
	}
	if o.SeriesRetain == "" {
		o.SeriesRetain = "forever"
	}
	return o
}

// Schema is the data half of a generated app: omni DSL text plus the mapping
// from the spec's advisory spellings to the identifiers that actually reached
// the DSL. The binder needs that mapping — a spec field "orderDate" becomes the
// column "order_date" and, downstream, the GraphQL field "orderDate" again —
// and callers need it to know which columns pagegen invented.
//
// **invariant:** DSL parses under omni's schema parser whenever the generator
// produced it; every Tables entry names a block that appears in DSL.
// **invariant:** Tables is in emission order, and each TableMapping's Columns
// are in the order they appear inside their block.
type Schema struct {
	DSL    string
	Tables []TableMapping
}

// Validate parses the generated DSL with omni's own parser — the same grammar
// and the same whole-schema checks the server runs at /schema/apply. It is the
// data half's gate: a Schema that fails here must never be applied, and the
// error carries the offending line.
func (s Schema) Validate() error {
	if _, err := parser.Parse("pagegen.dsl", []byte(s.DSL)); err != nil {
		return fmt.Errorf("pagegen: generated DSL is invalid: %w", err)
	}
	return nil
}

// Table returns the mapping for the entity the spec called name (matched on
// either the spec spelling or the emitted DSL name).
func (s Schema) Table(name string) (TableMapping, bool) {
	for _, t := range s.Tables {
		if t.Spec == name || t.Name == name {
			return t, true
		}
	}
	return TableMapping{}, false
}

// TableMapping records what one EntitySpec became.
type TableMapping struct {
	// Spec is the name the spec used; empty when pagegen invented the whole
	// block (the Tickets anchor).
	Spec string
	// Name is the block's DSL name.
	Name string
	Kind EntityKind
	// Columns is every column of the block in declaration order, including
	// ones pagegen injected (those have an empty Spec).
	Columns []ColumnMapping
}

// Column returns the mapping for the field the spec called name.
func (t TableMapping) Column(name string) (ColumnMapping, bool) {
	for _, c := range t.Columns {
		if c.Spec == name || c.Name == name {
			return c, true
		}
	}
	return ColumnMapping{}, false
}

// ColumnMapping records what one FieldSpec became. Spec is empty for columns
// pagegen injected to satisfy the grammar (a primary key, file plumbing, a
// series time anchor).
type ColumnMapping struct {
	Spec string
	Name string
	// Type is the DSL base type ("text", "enum", "timestamptz", …).
	Type string
	// PrimaryKey marks the block's single pk column.
	PrimaryKey bool
}

// ticketAnchor is the table name every ticket block extends. It mirrors
// ir.TicketAnchorTable; pagegen does not import omni's IR, so the constant is
// restated here and the round-trip test pins the two together.
const ticketAnchor = "Tickets"

// dslBaseTypes is the DSL's closed set of non-parameterised base types. It
// doubles as the candidate list on an unknown-type gap.
var dslBaseTypes = []string{
	"uuid", "text", "int", "decimal", "bool", "date", "time",
	"timestamptz", "jsonb", "ltree",
}

// sqlTypeAliases maps the SQL spellings a design model is likely to emit onto
// DSL base types. Lookup happens after lower-casing, whitespace collapsing, and
// stripping a trailing precision/length suffix, so "VARCHAR(255)" and
// "character varying" both land on "varchar".
var sqlTypeAliases = map[string]string{
	// text
	"text": "text", "varchar": "text", "character varying": "text",
	"char": "text", "character": "text", "string": "text", "str": "text",
	"citext": "text", "clob": "text", "longtext": "text", "nvarchar": "text",
	"email": "text", "url": "text", "slug": "text",
	// integral
	"int": "int", "integer": "int", "int2": "int", "int4": "int", "int8": "int",
	"bigint": "int", "smallint": "int", "tinyint": "int", "serial": "int",
	"bigserial": "int", "smallserial": "int", "long": "int",
	// fractional
	"decimal": "decimal", "numeric": "decimal", "money": "decimal",
	"currency": "decimal", "float": "decimal", "float4": "decimal",
	"float8": "decimal", "double": "decimal", "double precision": "decimal",
	"real": "decimal", "number": "decimal",
	// boolean
	"bool": "bool", "boolean": "bool", "bit": "bool",
	// temporal
	"date": "date",
	"time": "time", "timetz": "time", "time without time zone": "time",
	"timestamptz": "timestamptz", "timestamp": "timestamptz",
	"timestamp with time zone": "timestamptz", "datetime": "timestamptz",
	"datetime2": "timestamptz", "instant": "timestamptz",
	"timestamp without time zone": "timestamptz",
	// identity
	"uuid": "uuid", "guid": "uuid", "uniqueidentifier": "uuid",
	// documents
	"jsonb": "jsonb", "json": "jsonb", "object": "jsonb", "map": "jsonb",
	// hierarchy
	"ltree": "ltree", "path": "ltree", "hierarchy": "ltree", "tree": "ltree",
}

// sortableBases are the base types worth exposing an ORDER BY on. jsonb,
// vector, and ltree are excluded: ordering them is meaningless to a page.
var sortableBases = map[string]bool{
	"int": true, "decimal": true, "date": true, "time": true,
	"timestamptz": true, "text": true, "enum": true,
}

// timeAnchorNames are column names that unambiguously mean "this is the time
// axis". Checked before the generic timestamptz fallback so a series with both
// `recorded_at` and `shipped_at` anchors on the former.
var timeAnchorNames = map[string]bool{
	"time": true, "timestamp": true, "ts": true, "at": true,
	"recorded_at": true, "observed_at": true, "occurred_at": true,
	"measured_at": true, "event_time": true, "bucket": true,
}

// GenerateSchema maps a spec's entities onto omni schema DSL text.
//
// It is the deterministic rung of the data half of the ladder: every mapping it
// cannot make with certainty becomes a Gap rather than an error, and the DSL it
// returns is always structurally complete — each block carries the primary key,
// time anchor, storage plumbing, or ticket anchor its kind requires, invented
// if the spec omitted it. The output is designed to survive omni's parser
// unchanged; the round-trip test is the gate.
func GenerateSchema(entities []EntitySpec, opts SchemaOptions) (Schema, []Gap) {
	b := &builder{opts: opts.withDefaults()}
	b.plan(entities)
	b.resolveRefs()
	return b.emit(), b.gaps
}

// builder accumulates the blocks and gaps of one GenerateSchema call.
type builder struct {
	opts   SchemaOptions
	blocks []*block
	gaps   []Gap
}

// block is one DSL block under construction.
type block struct {
	spec       string
	name       string
	kind       EntityKind
	doc        string
	cols       []*column
	directives []string
}

// column is one field line under construction. The modifier flags mirror the
// DSL's field grammar rather than the spec's, because kind rules (a series
// anchor, a file's hidden storage key) set modifiers the spec never mentions.
type column struct {
	spec         string
	name         string
	base         string   // DSL base type
	enumValues   []string // populated when base == "enum"
	vectorDim    int      // populated when base == "vector"
	nullable     bool
	pk           bool
	unique       bool
	filter       bool
	sortable     bool
	hidden       bool
	timeAnchor   bool
	hierarchical bool
	def          string
	refRaw       string // spec spelling, resolved in resolveRefs
	refTable     string
	refField     string
	doc          string
}

// typeToken renders the column's type as the DSL spells it.
func (c *column) typeToken() string {
	switch c.base {
	case "enum":
		return "enum(" + strings.Join(c.enumValues, ",") + ")"
	case "vector":
		return "vector(" + strconv.Itoa(c.vectorDim) + ")"
	default:
		return c.base
	}
}

func (b *builder) gap(where string, kind GapKind, context string, candidates ...string) {
	b.gaps = append(b.gaps, Gap{Where: where, Kind: kind, Candidates: candidates, Context: context})
}

// plan turns entities into blocks, applying the per-kind rules.
func (b *builder) plan(entities []EntitySpec) {
	taken := map[string]bool{}
	var planned []*block
	for _, e := range entities {
		blk := b.planBlock(e, taken)
		if blk == nil {
			continue
		}
		taken[blk.name] = true
		planned = append(planned, blk)
	}

	// A ticket block is an extension of the shared anchor row, so the anchor
	// table must exist in the same schema. Synthesise a minimal one when the
	// spec did not describe it — otherwise every ticket-bearing spec fails to
	// parse for a reason layer 1 was never told about.
	if b.hasKind(planned, EntityTicket) && !taken[ticketAnchor] {
		anchor := b.synthesizeTicketAnchor()
		planned = append([]*block{anchor}, planned...)
		b.gap(ticketAnchor, GapSynthesized,
			"ticket blocks extend a "+ticketAnchor+" anchor row; the spec declared no such entity, so a minimal anchor (id, kind, title) was generated — a live omni deployment already defines a richer anchor and will need reconciling")
	}
	b.blocks = planned

	// Shadow checks need every block's final columns, so they run once
	// planning is done rather than inside planBlock.
	b.dropTicketShadows()
}

func (b *builder) hasKind(blocks []*block, kind EntityKind) bool {
	for _, blk := range blocks {
		if blk.kind == kind {
			return true
		}
	}
	return false
}

func (b *builder) planBlock(e EntitySpec, taken map[string]bool) *block {
	name := pascalIdent(e.Name)
	if name == "" {
		b.gap(e.Name, GapDropped, "entity name is not usable as an identifier; the entity was dropped")
		return nil
	}
	if reservedTableNames[name] {
		renamed := name + "Table"
		b.gap(e.Name, GapDropped, fmt.Sprintf("table name %q is reserved by the GraphQL layer; emitted as %q", name, renamed))
		name = renamed
	}
	if taken[name] {
		b.gap(e.Name, GapDropped, fmt.Sprintf("a second entity normalises to table %q; the later one was dropped", name))
		return nil
	}

	kind := e.Kind
	switch kind {
	case EntityTable, EntitySeries, EntityFile, EntityTicket:
	default:
		b.gap(e.Name, GapUnknownKind,
			fmt.Sprintf("entity kind %q is not a DSL block keyword; emitted as a plain table", e.Kind),
			string(EntityTable), string(EntitySeries), string(EntityFile), string(EntityTicket))
		kind = EntityTable
	}

	blk := &block{spec: e.Name, name: name, kind: kind, doc: oneLine(e.Doc)}
	seen := map[string]bool{}
	for _, f := range e.Fields {
		c := b.planColumn(name, f, seen)
		if c == nil {
			continue
		}
		seen[c.name] = true
		blk.cols = append(blk.cols, c)
	}

	switch kind {
	case EntityTable:
		b.applyPrimaryKey(blk)
		blk.directives = append(blk.directives, "@timestamps")
	case EntityFile:
		b.applyFileRules(blk)
		b.applyPrimaryKey(blk)
	case EntitySeries:
		b.applySeriesRules(blk)
	case EntityTicket:
		b.applyTicketRules(blk)
	}
	return blk
}

func (b *builder) planColumn(table string, f FieldSpec, seen map[string]bool) *column {
	where := table + "." + f.Name
	name := snakeIdent(f.Name)
	if name == "" {
		b.gap(where, GapDropped, "field name is not usable as an identifier; the field was dropped")
		return nil
	}
	if seen[name] {
		b.gap(where, GapDropped, fmt.Sprintf("a second field normalises to column %q; the later one was dropped", name))
		return nil
	}

	if blockKeywords[name] {
		// The lexer classifies a line by its first word, so a column named
		// exactly `table`/`series`/`file`/`ticket` reads as a block header and
		// fails the parse. Any suffix defeats that, since the next character
		// then belongs to the identifier.
		renamed := name + "_"
		b.gap(where, GapDropped,
			fmt.Sprintf("column name %q is a DSL block keyword and would be read as a block header; emitted as %q", name, renamed))
		name = renamed
	}

	c := &column{spec: f.Name, name: name, doc: oneLine(f.Doc)}
	b.applyType(where, c, f.SQLType)

	c.nullable = f.Nullable
	c.pk = f.PK
	c.unique = f.Unique
	c.refRaw = strings.TrimSpace(f.Ref)
	if def := strings.TrimSpace(f.Default); def != "" {
		if balancedParens(def) && !strings.ContainsAny(def, "\"\n") {
			c.def = def
		} else {
			b.gap(where, GapDropped,
				fmt.Sprintf("default %q cannot be written as a default(...) token; the default was dropped", f.Default))
		}
	}
	if c.pk {
		// A primary key is never null, whatever the spec said.
		c.nullable = false
	}
	if c.base == "ltree" {
		c.hierarchical = true
	}
	b.applyQueryability(c)
	return c
}

// applyType maps a spec SQL type onto the DSL's vocabulary, falling back to
// text so an unrecognised type still yields a usable column.
func (b *builder) applyType(where string, c *column, sqlType string) {
	t := MapSQLType(sqlType)
	c.base, c.enumValues, c.vectorDim = t.Base, t.EnumValues, t.VectorDim
	if t.Recognised {
		return
	}
	switch {
	case strings.TrimSpace(sqlType) == "":
		b.gap(where, GapUnknownType, "field declares no SQL type; emitted as text", dslBaseTypes...)
	case t.Base == "jsonb":
		b.gap(where, GapUnknownType, fmt.Sprintf("vector type %q has no positive dimension; emitted as jsonb", sqlType))
	case len(t.EnumValues) == 0 && strings.HasPrefix(strings.ToLower(strings.TrimSpace(sqlType)), "enum("):
		b.gap(where, GapUnknownType, fmt.Sprintf("enum type %q has no usable values; emitted as text", sqlType))
	default:
		b.gap(where, GapUnknownType, fmt.Sprintf("SQL type %q matched no DSL base type; emitted as text", sqlType), dslBaseTypes...)
	}
}

// SQLType is a spec SQL type resolved onto the DSL's vocabulary. Both halves of
// layer 2 read it: schemagen writes the column, and the resolver picks the
// input widget a form should offer for it.
type SQLType struct {
	// Base is a DSL base type, "enum", or "vector". Never empty — an
	// unrecognised spelling resolves to "text".
	Base       string
	EnumValues []string
	VectorDim  int
	// Recognised is false when Base is a fallback rather than a mapping.
	Recognised bool
}

// MapSQLType resolves the SQL spelling a design model emitted onto the DSL's
// type vocabulary. It never fails: an unrecognised type resolves to text with
// Recognised false, because a column whose type we guessed is still far more
// useful than a dropped column.
func MapSQLType(sqlType string) SQLType {
	raw := strings.ToLower(strings.Join(strings.Fields(sqlType), " "))
	switch {
	case raw == "":
		return SQLType{Base: "text"}

	case strings.HasPrefix(raw, "enum("):
		vals := enumValues(raw)
		if len(vals) == 0 {
			return SQLType{Base: "text"}
		}
		return SQLType{Base: "enum", EnumValues: vals, Recognised: true}

	case strings.HasPrefix(raw, "vector("):
		dim, err := strconv.Atoi(strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(raw, "vector("), ")")))
		if err != nil || dim <= 0 {
			return SQLType{Base: "jsonb"}
		}
		return SQLType{Base: "vector", VectorDim: dim, Recognised: true}
	}

	// Strip a length or precision suffix: varchar(255), numeric(12,2).
	if open := strings.IndexByte(raw, '('); open >= 0 {
		raw = strings.TrimSpace(raw[:open])
	}
	if base, ok := sqlTypeAliases[raw]; ok {
		return SQLType{Base: base, Recognised: true}
	}
	return SQLType{Base: "text"}
}

// applyQueryability decides the filter/sort modifiers. A generated page is
// mostly tables and forms, and a column the GraphQL layer cannot filter or
// order by is dead weight there — so everything a page can meaningfully query
// gets both, and only document-shaped or server-managed columns are left bare.
func (b *builder) applyQueryability(c *column) {
	if c.hidden || c.base == "jsonb" || c.base == "vector" {
		return
	}
	c.filter = true
	c.sortable = sortableBases[c.base]
}

// applyPrimaryKey enforces the DSL's exactly-one-pk rule.
func (b *builder) applyPrimaryKey(blk *block) {
	var pks []*column
	for _, c := range blk.cols {
		if c.pk {
			pks = append(pks, c)
		}
	}
	switch {
	case len(pks) == 0:
		id := &column{
			name:   "id",
			base:   "uuid",
			pk:     true,
			filter: true,
			def:    "gen_random_uuid()",
		}
		blk.cols = append([]*column{id}, blk.cols...)
	case len(pks) > 1:
		names := make([]string, 0, len(pks))
		for _, c := range pks {
			names = append(names, c.name)
		}
		for _, c := range pks[1:] {
			c.pk = false
			c.unique = true
		}
		b.gap(blk.name, GapAmbiguous,
			fmt.Sprintf("%d fields are marked pk but a block has exactly one; kept %q and made the rest unique", len(pks), pks[0].name),
			names...)
	}
}

// applySeriesRules pins the block's time anchor: exactly one timestamptz column
// carries `time`, and it is also the block's only primary key (a hypertable
// cannot enforce uniqueness on a non-time column across chunks).
func (b *builder) applySeriesRules(blk *block) {
	var candidates []*column
	for _, c := range blk.cols {
		if c.base == "timestamptz" {
			candidates = append(candidates, c)
		}
	}

	var anchor *column
	switch {
	case len(candidates) == 0:
		anchor = &column{
			name:     "recorded_at",
			base:     "timestamptz",
			filter:   true,
			sortable: true,
		}
		blk.cols = append([]*column{anchor}, blk.cols...)
		b.gap(blk.name, GapSynthesized,
			"series block has no timestamptz field to use as its time axis; a 'recorded_at' anchor was generated")
	default:
		anchor = candidates[0]
		for _, c := range candidates {
			if timeAnchorNames[c.name] || strings.HasSuffix(c.name, "_at") || strings.HasSuffix(c.name, "_time") {
				anchor = c
				break
			}
		}
		if len(candidates) > 1 {
			names := make([]string, 0, len(candidates))
			for _, c := range candidates {
				names = append(names, c.name)
			}
			b.gap(blk.name, GapAmbiguous,
				fmt.Sprintf("series block has %d timestamptz fields; %q was chosen as the time axis", len(candidates), anchor.name),
				names...)
		}
	}

	anchor.timeAnchor = true
	anchor.nullable = false
	anchor.filter = true
	anchor.sortable = true
	for _, c := range blk.cols {
		if c == anchor {
			continue
		}
		if c.pk {
			c.pk = false
			c.unique = true
			b.gap(blk.name+"."+c.name, GapDropped,
				fmt.Sprintf("a series primary key must be its time anchor; %q was made unique instead", c.name))
		}
	}
	anchor.pk = true

	if b.opts.SeriesRetain != "" {
		blk.directives = append(blk.directives, "@retain("+b.opts.SeriesRetain+")")
	}
}

// requiredFileColumns is the plumbing every file block must declare: the engine
// writes the object key, the upload confirmation timestamp, and the verified
// size into these columns by name.
var requiredFileColumns = []struct {
	name     string
	base     string
	nullable bool
	hidden   bool
}{
	{name: "storage_key", base: "text", hidden: true},
	{name: "size_bytes", base: "int"},
	{name: "confirmed_at", base: "timestamptz", nullable: true},
}

func (b *builder) applyFileRules(blk *block) {
	for _, req := range requiredFileColumns {
		existing := blk.column(req.name)
		if existing == nil {
			c := &column{name: req.name, base: req.base, nullable: req.nullable, hidden: req.hidden}
			b.applyQueryability(c)
			blk.cols = append(blk.cols, c)
			continue
		}
		if existing.base != req.base {
			b.gap(blk.name+"."+existing.name, GapDropped,
				fmt.Sprintf("file blocks require %q to be %s; the spec's %s was replaced", req.name, req.base, existing.base))
			existing.base, existing.enumValues, existing.vectorDim = req.base, nil, 0
		}
		existing.nullable = req.nullable
		existing.hidden = req.hidden
		existing.pk = false
		b.applyQueryability(existing)
	}
	blk.directives = append(blk.directives,
		"@storage("+b.opts.StorageAdapter+")")
}

// applyTicketRules strips what the anchor owns. A ticket block's primary key is
// the parser-injected `id`, which doubles as the foreign key to the anchor row,
// so a spec-declared id or pk would collide with it.
func (b *builder) applyTicketRules(blk *block) {
	var kept []*column
	for _, c := range blk.cols {
		if c.name == "id" {
			b.gap(blk.name+"."+c.name, GapDropped,
				"ticket blocks take their id from the "+ticketAnchor+" anchor row; the spec's id field was dropped")
			continue
		}
		if c.pk {
			c.pk = false
			c.unique = true
			b.gap(blk.name+"."+c.name, GapDropped,
				fmt.Sprintf("a ticket block's primary key is the anchor id; %q was made unique instead", c.name))
		}
		kept = append(kept, c)
	}
	blk.cols = kept
}

// dropTicketShadows removes ticket columns that collide with an anchor column.
// The engine serves ticket reads through a flattened anchor⋈extension view, so
// a shadowed name has no unambiguous meaning and the parser rejects it.
func (b *builder) dropTicketShadows() {
	var anchor *block
	for _, blk := range b.blocks {
		if blk.name == ticketAnchor {
			anchor = blk
			break
		}
	}
	if anchor == nil {
		return
	}
	anchorCols := map[string]bool{}
	for _, c := range anchor.cols {
		anchorCols[c.name] = true
	}
	// @timestamps expands into two more anchor columns before the parser runs
	// its shadow check, so they shadow just as hard as a declared column.
	if anchor.hasDirective("@timestamps") {
		anchorCols["created_at"] = true
		anchorCols["updated_at"] = true
	}

	for _, blk := range b.blocks {
		if blk.kind != EntityTicket {
			continue
		}
		var kept []*column
		for _, c := range blk.cols {
			if anchorCols[c.name] {
				b.gap(blk.name+"."+c.name, GapDropped,
					fmt.Sprintf("column %q already exists on the %s anchor and would shadow it in the flattened view; it was dropped", c.name, ticketAnchor))
				continue
			}
			kept = append(kept, c)
		}
		blk.cols = kept
	}
}

func (b *builder) synthesizeTicketAnchor() *block {
	return &block{
		name: ticketAnchor,
		kind: EntityTable,
		doc:  "Shared ticket identity every ticket kind extends.",
		cols: []*column{
			{name: "id", base: "uuid", pk: true, filter: true, def: "gen_random_uuid()"},
			{name: "kind", base: "text", filter: true, sortable: true, def: "'ticket'"},
			{name: "title", base: "text", filter: true, sortable: true},
		},
	}
}

// resolveRefs turns each spec Ref into a `->Table.field` token, pointing it at a
// real column and coercing the referencing column's type to match. A reference
// that cannot be resolved is dropped rather than emitted: an unknown target
// fails the whole parse, and losing one relation is cheaper than losing the
// schema.
func (b *builder) resolveRefs() {
	byName := map[string]*block{}
	for _, blk := range b.blocks {
		byName[strings.ToLower(blk.name)] = blk
		if blk.spec != "" {
			byName[strings.ToLower(blk.spec)] = blk
		}
	}
	tableNames := make([]string, 0, len(b.blocks))
	for _, blk := range b.blocks {
		tableNames = append(tableNames, blk.name)
	}

	for _, blk := range b.blocks {
		for _, c := range blk.cols {
			if c.refRaw == "" {
				continue
			}
			where := blk.name + "." + c.name
			rawTable, rawField := c.refRaw, ""
			if dot := strings.LastIndexByte(c.refRaw, '.'); dot >= 0 {
				rawTable, rawField = c.refRaw[:dot], c.refRaw[dot+1:]
			}
			target := byName[strings.ToLower(rawTable)]
			if target == nil {
				target = byName[strings.ToLower(pascalIdent(rawTable))]
			}
			if target == nil {
				b.gap(where, GapUnresolvedRef,
					fmt.Sprintf("reference %q names no entity in the spec; the foreign key was dropped", c.refRaw),
					tableNames...)
				continue
			}

			pk := target.primaryKey()
			tf := pk
			switch {
			case target.kind == EntityTicket:
				// A ticket kind is addressable only by its anchor id; the
				// parser rejects a foreign key onto any other column.
				if rawField != "" && snakeIdent(rawField) != "id" {
					b.gap(where, GapDropped,
						fmt.Sprintf("ticket kind %q is referenced by its anchor id; %q was replaced with id", target.name, rawField))
				}
				tf = nil // the anchor id is parser-injected, not in cols
			case rawField != "":
				if found := target.column(snakeIdent(rawField)); found != nil {
					tf = found
				} else if pk != nil {
					b.gap(where, GapUnresolvedRef,
						fmt.Sprintf("%s has no column %q; the reference was pointed at its primary key %q instead", target.name, rawField, pk.name),
						target.columnNames()...)
				}
			}

			c.refTable = target.name
			switch {
			case target.kind == EntityTicket:
				c.refField = "id"
				b.coerceRefType(where, c, "uuid")
			case tf != nil:
				c.refField = tf.name
				b.coerceRefType(where, c, tf.base)
			default:
				b.gap(where, GapUnresolvedRef,
					fmt.Sprintf("%s declares no primary key to reference; the foreign key was dropped", target.name))
				c.refTable = ""
			}
		}
	}
}

// coerceRefType forces a foreign key to the base type of what it references —
// omni rejects a mismatch, and the target's type is the one that is certainly
// right.
func (b *builder) coerceRefType(where string, c *column, base string) {
	if c.base == base {
		return
	}
	b.gap(where, GapDropped,
		fmt.Sprintf("foreign key declared %s but references a %s column; the column was coerced to %s", c.base, base, base))
	c.base, c.enumValues, c.vectorDim = base, nil, 0
	b.applyQueryability(c)
}

func (blk *block) column(name string) *column {
	for _, c := range blk.cols {
		if c.name == name {
			return c
		}
	}
	return nil
}

func (blk *block) columnNames() []string {
	names := make([]string, 0, len(blk.cols))
	for _, c := range blk.cols {
		names = append(names, c.name)
	}
	return names
}

func (blk *block) primaryKey() *column {
	for _, c := range blk.cols {
		if c.pk {
			return c
		}
	}
	return nil
}

func (blk *block) hasDirective(name string) bool {
	for _, d := range blk.directives {
		if d == name || strings.HasPrefix(d, name+"(") {
			return true
		}
	}
	return false
}

// emit renders the planned blocks as DSL text, padding the name and type
// columns per block the way the hand-written schemas under omni/schema do.
func (b *builder) emit() Schema {
	var sb strings.Builder
	sb.WriteString("# Code generated by garnish pagegen from a PageSpec. DO NOT EDIT.\n")

	tables := make([]TableMapping, 0, len(b.blocks))
	for _, blk := range b.blocks {
		sb.WriteString("\n")
		if blk.doc != "" {
			sb.WriteString("# " + blk.doc + "\n")
		}
		sb.WriteString(string(blk.kind) + " " + blk.name + " {\n")

		nameW, typeW := 0, 0
		for _, c := range blk.cols {
			nameW = max(nameW, len(c.name))
			typeW = max(typeW, len(c.typeToken()))
		}
		for _, c := range blk.cols {
			sb.WriteString("  " + pad(c.name, nameW) + " " + pad(c.typeToken(), typeW))
			for _, mod := range c.modifiers() {
				sb.WriteString(" " + mod)
			}
			sb.WriteString("\n")
		}
		if len(blk.directives) > 0 {
			sb.WriteString("\n")
			for _, d := range blk.directives {
				sb.WriteString("  " + d + "\n")
			}
		}
		sb.WriteString("}\n")

		tm := TableMapping{Spec: blk.spec, Name: blk.name, Kind: blk.kind}
		for _, c := range blk.cols {
			tm.Columns = append(tm.Columns, ColumnMapping{
				Spec: c.spec, Name: c.name, Type: c.base, PrimaryKey: c.pk,
			})
		}
		// Two columns reach the schema without appearing in the block text:
		// the parser injects a ticket block's pk, and @timestamps expands into
		// created_at/updated_at. The binder can bind either, so both belong in
		// the mapping.
		if blk.kind == EntityTicket {
			tm.Columns = append([]ColumnMapping{{Name: "id", Type: "uuid", PrimaryKey: true}}, tm.Columns...)
		}
		if blk.hasDirective("@timestamps") {
			for _, name := range []string{"created_at", "updated_at"} {
				if blk.column(name) == nil {
					tm.Columns = append(tm.Columns, ColumnMapping{Name: name, Type: "timestamptz"})
				}
			}
		}
		tables = append(tables, tm)
	}
	return Schema{DSL: sb.String(), Tables: tables}
}

// modifiers renders the field line's trailing tokens in a fixed order, so the
// same column always emits the same text.
func (c *column) modifiers() []string {
	var mods []string
	if c.nullable {
		mods = append(mods, "?")
	}
	if c.pk {
		mods = append(mods, "pk")
	}
	if c.refTable != "" {
		mods = append(mods, "->"+c.refTable+"."+c.refField)
	}
	if c.unique {
		mods = append(mods, "unique")
	}
	if c.filter {
		mods = append(mods, "filter")
	}
	if c.sortable {
		mods = append(mods, "sort")
	}
	if c.hidden {
		mods = append(mods, "hidden")
	}
	if c.timeAnchor {
		mods = append(mods, "time")
	}
	if c.hierarchical {
		mods = append(mods, "hierarchical")
	}
	if def := c.defaultToken(); def != "" {
		mods = append(mods, def)
	}
	if c.doc != "" {
		// The DSL's description token is a bare "..." run with no escape
		// syntax — oneLine has already stripped any inner quote.
		mods = append(mods, `"`+c.doc+`"`)
	}
	return mods
}

// defaultToken renders default(...), quoting the value when the column's type
// needs a quoted literal and the spec supplied a bare word.
func (c *column) defaultToken() string {
	v := strings.TrimSpace(c.def)
	if v == "" {
		return ""
	}
	if needsQuotedDefault(c.base, v) {
		v = "'" + strings.ReplaceAll(v, "'", "''") + "'"
	}
	return "default(" + v + ")"
}

// quotedDefaultBases are the types whose literals Postgres wants quoted. int,
// decimal, and bool take bare literals.
var quotedDefaultBases = map[string]bool{
	"text": true, "enum": true, "ltree": true, "uuid": true,
	"date": true, "time": true, "timestamptz": true, "jsonb": true,
}

// bareDefaults are SQL keywords that must stay unquoted whatever the column's
// type is.
var bareDefaults = map[string]bool{
	"null": true, "true": true, "false": true,
	"current_timestamp": true, "current_date": true, "current_time": true,
}

func needsQuotedDefault(base, v string) bool {
	if !quotedDefaultBases[base] {
		return false
	}
	if strings.HasPrefix(v, "'") || strings.HasSuffix(v, ")") {
		// Already a literal, or a function call like now().
		return false
	}
	return !bareDefaults[strings.ToLower(v)]
}

// blockKeywords are the words that open a DSL block. A field line beginning
// with one is lexed as a block header, not a column.
var blockKeywords = map[string]bool{
	"table": true, "series": true, "file": true, "ticket": true,
}

// reservedTableNames mirrors the parser's reserved list: names the GraphQL and
// Relay layers claim for their own types.
var reservedTableNames = map[string]bool{
	"Query": true, "Mutation": true, "Subscription": true,
	"Schema": true, "PageInfo": true, "Node": true,
}

// enumValues extracts and sanitises the values of an `enum(...)` type token.
// Values arrive however the model wrote them ("In Progress", "'draft'") and
// must leave as DSL identifiers.
func enumValues(raw string) []string {
	inner := raw[len("enum("):]
	inner = strings.TrimSuffix(inner, ")")
	var vals []string
	seen := map[string]bool{}
	for _, part := range strings.Split(inner, ",") {
		v := snakeIdent(strings.Trim(strings.TrimSpace(part), "'\""))
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		vals = append(vals, v)
	}
	return vals
}

// snakeIdent normalises a spec field name to a DSL column identifier:
// lower_snake_case, stripped of anything the grammar rejects.
func snakeIdent(s string) string {
	words := splitWords(s)
	if len(words) == 0 {
		return ""
	}
	for i, w := range words {
		words[i] = strings.ToLower(w)
	}
	out := strings.Join(words, "_")
	if out[0] >= '0' && out[0] <= '9' {
		out = "f_" + out
	}
	return out
}

// pascalIdent normalises a spec entity name to a DSL table identifier, matching
// the PascalCase convention omni's own schemas use.
func pascalIdent(s string) string {
	words := splitWords(s)
	if len(words) == 0 {
		return ""
	}
	var sb strings.Builder
	for _, w := range words {
		sb.WriteString(strings.ToUpper(w[:1]) + strings.ToLower(w[1:]))
	}
	out := sb.String()
	if out[0] >= '0' && out[0] <= '9' {
		out = "T" + out
	}
	return out
}

// splitWords breaks a name on separators and camelCase boundaries, discarding
// every rune the DSL's identifier grammar would reject. "orderDate",
// "order date", and "Order-Date" all yield ["order", "Date"] modulo case.
func splitWords(s string) []string {
	var words []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			words = append(words, cur.String())
			cur.Reset()
		}
	}
	runes := []rune(s)
	for i, r := range runes {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			cur.WriteRune(r)
		case r >= 'A' && r <= 'Z':
			// Start a new word at a lower→upper boundary, and at the last
			// capital of a run ("HTTPServer" → "HTTP", "Server").
			prevLower := i > 0 && (runes[i-1] >= 'a' && runes[i-1] <= 'z' || runes[i-1] >= '0' && runes[i-1] <= '9')
			nextLower := i+1 < len(runes) && runes[i+1] >= 'a' && runes[i+1] <= 'z'
			if prevLower || (nextLower && cur.Len() > 0) {
				flush()
			}
			cur.WriteRune(r)
		default:
			flush()
		}
	}
	flush()
	return words
}

// oneLine flattens a doc string so it can ride on a single DSL line, and drops
// the double quotes that would terminate a description token early.
func oneLine(s string) string {
	return strings.TrimSpace(strings.Join(strings.Fields(strings.ReplaceAll(s, `"`, "")), " "))
}

// balancedParens reports whether s can sit inside a default(...) token without
// closing it early. The field tokenizer tracks paren depth, so an unbalanced
// value would swallow — or leak — the rest of the line.
func balancedParens(s string) bool {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth < 0 {
				return false
			}
		}
	}
	return depth == 0
}

func pad(s string, w int) string {
	if len(s) >= w {
		return s
	}
	return s + strings.Repeat(" ", w-len(s))
}
