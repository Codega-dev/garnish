package pagetemplates

import "example.com/garnish/app/pagegen"

// The built-in templates: the arrangements a new page actually starts from,
// not a demonstration of the block vocabulary.
//
// The set is deliberately spread across the three things a page can be about —
// a collection you browse (table, list-detail, filtered-list, nav-shell,
// tabbed), a record you edit (record-form, list-form, settings), and an
// overview you scan (dashboard, report) — because that is the distinction a
// person makes before they know what widgets they want, and it is the one a
// description most reliably carries.
//
// Placeholder entities are deliberately generic ("Items", not "Invoices"): the
// thumbnail and the freshly created page should read as a shape to fill in,
// not as someone else's data model.
func init() {
	Register(dataTable())
	Register(listDetail())
	Register(listForm())
	Register(filteredList())
	Register(navShell())
	Register(tabbedCollections())
	Register(recordForm())
	Register(settings())
	Register(dashboard())
	Register(report())
}

// sampleItems is the stand-in collection every rows slot renders before it is
// bound. Four columns keeps a thumbnail legible — a Tree column squeezed below
// its minimum is dropped from the layout entirely, so wide placeholders make
// for misleading cards.
func sampleItems(name, doc string) pagegen.EntitySpec {
	return pagegen.EntitySpec{
		Kind: pagegen.EntityTable,
		Name: name,
		Doc:  doc,
		Fields: []pagegen.FieldSpec{
			{Name: "id", SQLType: "uuid", PK: true},
			{Name: "name", SQLType: "varchar(120)"},
			{Name: "status", SQLType: "enum(open,active,done)"},
			{Name: "updated", SQLType: "timestamptz"},
		},
	}
}

// listDetail is the master-detail page: a collection on the left, the selected
// row's fields on the right. Both halves read the same slot, which is what
// lets the binder scope the detail pane by the table's selection instead of
// asking for the data twice.
func listDetail() Template {
	return Template{
		ID:      "list-detail",
		Name:    "List + detail",
		Desc:    "A table of records beside a detail pane showing the selected row.",
		Tags:    []string{"table", "master-detail", "browse", "crud", "split view"},
		Curated: true,
		Slots: []Slot{{
			Name: "items",
			Kind: SlotRows,
			Doc:  "the collection listed on the left; the detail pane follows its selection",
			Placeholder: sampleItems("Items",
				"the collection this page browses"),
		}},
		Layout: pagegen.PageLayout{
			Root: pagegen.Block{
				Primitive: "page",
				Children: []pagegen.Block{
					{
						Primitive: "actions",
						Props:     map[string]any{"actions": []string{"New", "Delete"}},
					},
					{
						Primitive: "row",
						// The split is the page's content region: it takes the
						// height the toolbar above it does not, so the table
						// fills the window instead of floating in empty space.
						Props: map[string]any{"fill": "both"},
						Children: []pagegen.Block{
							{Primitive: "table", Entity: SlotRef("items")},
							{
								// The pane sits on its own surface, and takes
								// half the split — without a width of its own
								// it collapses to its captions and reads as a
								// stray column rather than the other half.
								Primitive: "card",
								// The heading rides the card, not the detail
								// block: the scaffold composites are the ones
								// that turn a title into a Label.
								Props: map[string]any{"fill": "both", "Headline": "Details"},
								Children: []pagegen.Block{{
									Primitive: "detail",
									Entity:    SlotRef("items"),
								}},
							},
						},
					},
				},
			},
		},
	}
}

// recordForm is the edit page: one input per field, typed from the entity, and
// the Save/Cancel row the form composite supplies itself.
func recordForm() Template {
	return Template{
		ID:      "record-form",
		Name:    "Record form",
		Desc:    "A form that edits one record, with an input per field and Save and Cancel.",
		Tags:    []string{"form", "edit", "create", "record", "inputs", "crud"},
		Curated: true,
		Slots: []Slot{{
			Name: "record",
			Kind: SlotRecord,
			Doc:  "the record this form edits",
			Placeholder: pagegen.EntitySpec{
				Kind: pagegen.EntityTable,
				Name: "Record",
				Doc:  "the record this page edits",
				Fields: []pagegen.FieldSpec{
					{Name: "id", SQLType: "uuid", PK: true},
					{Name: "name", SQLType: "varchar(120)"},
					{Name: "status", SQLType: "enum(draft,active,archived)"},
					{Name: "quantity", SQLType: "int"},
					{Name: "active", SQLType: "boolean"},
					{Name: "notes", SQLType: "text"},
				},
			},
		}},
		Layout: pagegen.PageLayout{
			Root: pagegen.Block{
				Primitive: "page",
				Children: []pagegen.Block{{
					Primitive: "form",
					Entity:    SlotRef("record"),
					Props:     map[string]any{"title": "Details"},
				}},
			},
		},
	}
}

// dashboard is the overview page: a row of summary cards above the collection
// they summarise. The card figures start as placeholder text — binding a
// widget to an aggregate is the ordinary per-widget flow, not something the
// template can decide for the user.
func dashboard() Template {
	return Template{
		ID:   "dashboard",
		Name: "Dashboard",
		// Written in the words someone uses when they ask for this page, not
		// the words that describe its construction: retrieval matches against
		// this text, and "a row of summary cards" is a thing nobody types.
		Desc: "Key figures at a glance in a row of summary cards, above the records behind them.",
		Tags: []string{"dashboard", "overview", "summary", "metrics", "totals", "counts",
			"key figures", "statistics", "at a glance", "cards", "table"},
		Curated: true,
		Slots: []Slot{{
			Name: "items",
			Kind: SlotRows,
			Doc:  "the collection the table lists and the cards summarise",
			Placeholder: sampleItems("Items",
				"the collection this page summarises"),
		}},
		Layout: pagegen.PageLayout{
			Root: pagegen.Block{
				Primitive: "page",
				Children: []pagegen.Block{
					{
						Primitive: "row",
						Children: []pagegen.Block{
							statCard("Total", "128"),
							statCard("Active", "34"),
							statCard("Done", "94"),
						},
					},
					{Primitive: "table", Entity: SlotRef("items")},
				},
			},
		},
	}
}

// statCard is a caption over a figure on a filled surface. The cards share the
// width evenly rather than bunching at the left, which is what makes the row
// read as a summary band instead of three stray labels. The caption reads
// Overline and the figure Display Small (the big-dashboard-number role), the
// same pair the page generator's stat strip uses.
func statCard(caption, figure string) pagegen.Block {
	return pagegen.Block{
		Primitive: "card",
		Props:     map[string]any{"fill": "horizontal"},
		Children: []pagegen.Block{
			{Primitive: "Label", Props: map[string]any{"Text": caption, "Typography": "UITextStyleOverline"}},
			{Primitive: "Label", Props: map[string]any{"Text": figure, "Typography": "UITextStyleDisplaySmall"}},
		},
	}
}
