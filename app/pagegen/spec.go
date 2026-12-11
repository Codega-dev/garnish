package pagegen

import (
	"fmt"
	"strings"
)

// PageSpec is the layer-1 ↔ layer-2 wire format: an abstract description of an
// application's data and pages, emitted by a design-stage model. It is
// deliberately ignorant of both the omni DSL and the glimmer catalog — entities
// carry SQL-flavoured types, layout blocks carry primitive names — so layer 1
// never has to be taught our concrete grammars.
//
// PageSpec and everything under it is pure data: it round-trips through JSON
// and carries no behaviour.
type PageSpec struct {
	// Name is the application's name. Advisory; it does not reach the DSL.
	Name string `json:"name,omitempty"`
	// Entities are the persisted shapes. They become one omni DSL block each.
	Entities []EntitySpec `json:"entities,omitempty"`
	// Pages are the screens. Each becomes one models.Document.
	Pages []PageLayout `json:"pages,omitempty"`
}

// EntityKind is the closed set of persisted shapes, one per omni DSL block
// keyword. Unlike Block.Primitive — which is open on purpose — this vocabulary
// is small, stable, and mapped 1:1, so a closed set costs layer 1 nothing.
type EntityKind string

const (
	// EntityTable is an ordinary row-oriented table.
	EntityTable EntityKind = "table"
	// EntitySeries is a time-series hypertable: one timestamptz time anchor
	// plus measurement columns.
	EntitySeries EntityKind = "series"
	// EntityFile is a file block: rows are handles onto objects in a storage
	// backend.
	EntityFile EntityKind = "file"
	// EntityTicket is a typed ticket kind: a 1:1 extension of the shared
	// Tickets anchor row.
	EntityTicket EntityKind = "ticket"
	// EntityRPC is a source that is not a table: the reply of a reverse-RPC
	// handler (mci's gpu.queue), pushed into the page by its host. It has no
	// schema block, no query and no Dataset — the page gets typed setters
	// instead (see pushSource).
	EntityRPC EntityKind = "rpc"
)

// EntitySpec is one persisted shape. Name and field names are advisory
// spellings: pagegen normalises them to valid DSL identifiers and records the
// mapping it chose, so callers never have to guess what a spec name became.
type EntitySpec struct {
	Kind EntityKind `json:"kind"`
	Name string     `json:"name"`
	// Doc is a human description of the entity. Advisory.
	Doc    string      `json:"doc,omitempty"`
	Fields []FieldSpec `json:"fields,omitempty"`
}

// FieldSpec is one column of an EntitySpec, described the way a model that
// knows SQL would describe it. SQLType is free-form ("varchar(255)", "boolean",
// "numeric(12,2)", "enum(draft,sent)"); pagegen maps it onto the DSL's base
// types.
type FieldSpec struct {
	Name     string `json:"name"`
	SQLType  string `json:"sqlType"`
	Nullable bool   `json:"nullable,omitempty"`
	PK       bool   `json:"pk,omitempty"`
	Unique   bool   `json:"unique,omitempty"`
	// Ref is a foreign-key target written "Table.field" or just "Table"
	// (which targets that table's primary key).
	Ref string `json:"ref,omitempty"`
	// Default is the column default as SQL text ("now()", "draft", "0").
	// pagegen quotes it when the target type needs quoting.
	Default string `json:"default,omitempty"`
	Doc     string `json:"doc,omitempty"`
}

// PageLayout is one screen. It says what the screen is in one of three ways,
// and they are tried in that order: a Root block tree spelled out in full, a
// Template named from the library, or a Describe line that retrieval resolves
// to a template.
//
// The three exist so that a design model is not forced to re-derive an
// arrangement the library already holds. Spelling out a master-detail tree
// correctly — the split that fills, the pane that takes half, the detail that
// follows the table's selection — is the part a model gets wrong; naming
// "list-detail" is the part it gets right. Describe is the weakest form and the
// one a layer-1 model reaches for most naturally, which is why it resolves to
// the same templates the designer's picker offers rather than to a separate
// vocabulary.
type PageLayout struct {
	Name string `json:"name"`
	Root Block  `json:"root"`
	// Template names a registered page template to expand into Root. When set,
	// any Root spelled out alongside it is ignored, and the fact is reported as
	// a Gap rather than silently resolved one way.
	Template string `json:"template,omitempty"`
	// Describe is a natural-language description of the wanted page — the same
	// sentence a person would type into the designer's picker. It is used only
	// when Template is empty, and resolves through the same retrieval.
	Describe string `json:"describe,omitempty"`
	// Bind maps each of the template's slot names to an entity in the spec.
	// A slot left unbound keeps the template's placeholder, so the page still
	// renders; that substitution is reported as a Gap.
	Bind map[string]string `json:"bind,omitempty"`
	// FromDesign marks a layout translated from a finished design's anatomy
	// (TranslateAnatomy sets it). Such a layout resolves through
	// resolveDesignPage: every block's id prop is the emitted widget id,
	// verbatim — the design's row id is the join key design_verify and the
	// handover use, so no page prefix may sit on it — and the root block is a
	// real widget the receiver holds as its single child, not the receiver's
	// own configuration.
	FromDesign bool `json:"fromDesign,omitempty"`
	// Card marks a layout that is emitted as its own cards/<stem>.glimmer.go
	// in package cards, for another layout's block to construct by name.
	Card bool `json:"card,omitempty"`
}

// UsesTemplate reports whether the layout defers its arrangement to the
// template library rather than spelling it out.
func (p PageLayout) UsesTemplate() bool {
	return strings.TrimSpace(p.Template) != "" || strings.TrimSpace(p.Describe) != ""
}

// Block is one node of a page's abstract layout tree.
//
// Primitive is an OPEN string, not an enum. It is resolved by dispatch: a
// composite keyword (which expands to a subtree and may fan out over an
// entity's fields), else a glimmer catalog widget name matched permissively
// (exact, then alias, then nearest spelling), else a Gap. Keeping it open means
// layer 1 may name any widget the catalog grows without pagegen being taught
// about it.
type Block struct {
	Primitive string `json:"primitive"`
	// Entity names the EntitySpec this block reads, for data-bound blocks.
	Entity string `json:"entity,omitempty"`
	// Fields lists which entity fields to surface, for blocks that fan out
	// over columns (tables, forms, detail views). Empty means "all".
	Fields []string `json:"fields,omitempty"`
	// Props are free-form abstract hints (title text, variant intent). They
	// are matched against the resolved widget's field specs, not trusted.
	Props map[string]any `json:"props,omitempty"`
	// Source is the design's cite for a bound block, "dataset.field" (the
	// field half may be a dotted path into a structured reply). The
	// resolver ignores it; the binding rung and the push setters read it.
	Source string `json:"source,omitempty"`
	// Cardinality is the design's "one" or "list" for a bound block: whether
	// the region shows a single record or many.
	Cardinality string  `json:"cardinality,omitempty"`
	Children    []Block `json:"children,omitempty"`
}

// GapKind classifies why a deterministic mapper could not fully honour a spec.
// The kind tells the next rung of the ladder which question to ask.
type GapKind string

const (
	// GapUnknownType — a FieldSpec.SQLType matched no DSL base type.
	GapUnknownType GapKind = "unknown-type"
	// GapUnknownKind — an EntitySpec.Kind was not one of the four block
	// keywords.
	GapUnknownKind GapKind = "unknown-entity-kind"
	// GapUnknownWidget — a Block.Primitive matched no composite and no
	// catalog widget.
	GapUnknownWidget GapKind = "unknown-widget"
	// GapUnresolvedRef — a FieldSpec.Ref named a table or column that the
	// spec does not define.
	GapUnresolvedRef GapKind = "unresolved-ref"
	// GapAmbiguous — several candidates were equally good and pagegen picked
	// one; Candidates lists the alternatives.
	GapAmbiguous GapKind = "ambiguous"
	// GapDropped — part of the spec was discarded because keeping it would
	// have produced an invalid schema or document.
	GapDropped GapKind = "dropped"
	// GapSynthesized — pagegen invented something the spec omitted but the
	// grammar requires (a primary key, a ticket anchor, file plumbing).
	GapSynthesized GapKind = "synthesized"
	// GapUnboundField — a bound widget's column could not be matched to a
	// field of the live schema.
	GapUnboundField GapKind = "unbound-field"
	// GapUnknownTemplate — a PageLayout named a template the library does not
	// hold, or described one that retrieval could not match. Candidates carries
	// the closest templates, so the next rung picks from real IDs instead of
	// inventing another name.
	GapUnknownTemplate GapKind = "unknown-template"
	// GapBindingQuestion — a region looks bindable but cites no resolvable
	// source (or cites several equally well). Where names the region,
	// Candidates carries the closed set when there is one (an entity's
	// fields, the matching sources), Context says what the builder kept
	// meanwhile — always the static region, untouched. Produced by
	// ProposeBindings (bindings.go), the build side's "ask, else leave it
	// alone" rung.
	GapBindingQuestion GapKind = "binding-question"
	// GapPageCheck — a page-structure rule fired on the emitted page (it
	// clips, nests redundantly, leaves a row of columns unsized…). Context
	// carries "<rule>: <message>", and the message names the offending widget
	// by ID. The page still parses, renders and ships — this is the composition
	// question a model rung answers, not a broken artifact.
	GapPageCheck GapKind = "pagecheck"
)

// Gap is one thing a deterministic mapper could not decide by itself. It is the
// hand-off to the model rungs of the repair ladder: Where locates it in the
// spec, Kind says what sort of question it is, Candidates carries the closed
// set to choose from when there is one, and Context explains what pagegen did
// in the meantime.
//
// A Gap is never fatal. Every Gap ships alongside a best-effort result that
// still parses and still renders.
type Gap struct {
	// Where is a spec path, e.g. "Invoices.total" or "page Dashboard / Chart".
	Where string  `json:"where"`
	Kind  GapKind `json:"kind"`
	// Candidates is the closed set a model should choose from; nil when the
	// question is open-ended.
	Candidates []string `json:"candidates,omitempty"`
	// Context describes the fallback pagegen applied, so a caller that
	// ignores the gap still knows what it got.
	Context string `json:"context,omitempty"`
}

func (g Gap) String() string {
	if len(g.Candidates) == 0 {
		return fmt.Sprintf("%s [%s]: %s", g.Where, g.Kind, g.Context)
	}
	return fmt.Sprintf("%s [%s]: %s (candidates: %v)", g.Where, g.Kind, g.Context, g.Candidates)
}
