package pagetemplates

import "example.com/garnish/app/pagegen"

// The collection templates: pages whose subject is many records. They differ in
// how the collection is reached — straight, beside its detail, beside its
// editor, narrowed by filters, split across tabs, or hung off a nav rail — which
// is the choice a person is actually making when they pick one.

// dataTable is the plainest of them and the one most new pages want: a toolbar
// and the collection, filling the window.
func dataTable() Template {
	return Template{
		ID:      "data-table",
		Name:    "Data table",
		Desc:    "A searchable table of records filling the page, with a toolbar above it.",
		Tags:    []string{"table", "grid", "list", "records", "crud", "browse", "search", "toolbar"},
		Curated: true,
		Slots: []Slot{{
			Name:        "items",
			Kind:        SlotRows,
			Doc:         "the collection the table lists",
			Placeholder: sampleItems("Items", "the collection this page lists"),
		}},
		Layout: pagegen.PageLayout{
			Root: pagegen.Block{
				Primitive: "page",
				Children: []pagegen.Block{
					{
						Primitive: "row",
						Children: []pagegen.Block{
							{
								Primitive: "TextInput",
								Props: map[string]any{
									"Placeholder": "Search",
									// The search field takes the width the
									// buttons leave, which is what makes the
									// toolbar read as one band.
									"fill": "horizontal",
								},
							},
							{
								Primitive: "actions",
								Props:     map[string]any{"actions": []string{"New", "Delete"}},
							},
						},
					},
					{Primitive: "table", Entity: SlotRef("items")},
				},
			},
		},
	}
}

// listForm is list-detail's editable sibling. The distinction is the whole
// point of having both: a detail pane reads, a form writes, and which one a
// page needs is decided before any widget is placed.
func listForm() Template {
	return Template{
		ID:      "list-form",
		Name:    "List + editor",
		Desc:    "A list of records beside a form that edits the selected one.",
		Tags:    []string{"list", "form", "edit", "master-detail", "split view", "crud", "editor", "inline edit"},
		Curated: true,
		Slots: []Slot{{
			Name:        "items",
			Kind:        SlotRows,
			Doc:         "the collection listed on the left; the editor follows its selection",
			Placeholder: sampleItems("Items", "the collection this page edits"),
		}},
		Layout: pagegen.PageLayout{
			Root: pagegen.Block{
				Primitive: "page",
				Children: []pagegen.Block{{
					Primitive: "row",
					Props:     map[string]any{"fill": "both"},
					Children: []pagegen.Block{
						{Primitive: "list", Entity: SlotRef("items")},
						{
							Primitive: "card",
							Props:     map[string]any{"fill": "both", "Headline": "Edit"},
							Children: []pagegen.Block{{
								Primitive: "form",
								Entity:    SlotRef("items"),
							}},
						},
					},
				}},
			},
		},
	}
}

// filteredList is the browse page for a collection too large to scan: the
// filters are a standing panel rather than a menu, because a page whose job is
// narrowing should show what it is narrowed by.
func filteredList() Template {
	return Template{
		ID:   "filtered-list",
		Name: "Filters + results",
		Desc: "A filter panel beside a table of matching records.",
		Tags: []string{"filter", "search", "facets", "results", "table", "browse", "query",
			"sidebar", "refine"},
		Curated: true,
		Slots: []Slot{{
			Name:        "results",
			Kind:        SlotRows,
			Doc:         "the collection the filters narrow",
			Placeholder: sampleItems("Results", "the collection this page searches"),
		}},
		Layout: pagegen.PageLayout{
			Root: pagegen.Block{
				Primitive: "page",
				Children: []pagegen.Block{{
					Primitive: "row",
					Props:     map[string]any{"fill": "both"},
					Children: []pagegen.Block{
						{
							Primitive: "card",
							Props:     map[string]any{"Headline": "Filters", "fill": "vertical"},
							Children: []pagegen.Block{
								{Primitive: "TextInput", Props: map[string]any{"Label": "Search"}},
								{Primitive: "ComboBox", Props: map[string]any{
									"Label":   "Status",
									"Options": []any{"Any", "Open", "Active", "Done"},
								}},
								{Primitive: "actions", Props: map[string]any{
									"actions": []string{"Apply", "Reset"},
								}},
							},
						},
						{
							Primitive: "section",
							Props:     map[string]any{"fill": "both"},
							Children: []pagegen.Block{{
								Primitive: "table",
								Entity:    SlotRef("results"),
							}},
						},
					},
				}},
			},
		},
	}
}

// navShell is the whole-application frame rather than one screen: a rail of
// destinations beside the content area. It is the template a first page wants,
// which is why the rail's destinations are spelled out as ordinary labels for
// the author to rename rather than derived from anything.
func navShell() Template {
	return Template{
		ID:   "nav-shell",
		Name: "Nav + content",
		Desc: "A navigation rail beside a content area holding a table of records.",
		Tags: []string{"navigation", "nav rail", "sidebar", "shell", "app frame", "menu",
			"destinations", "layout"},
		Curated: true,
		Slots: []Slot{{
			Name:        "items",
			Kind:        SlotRows,
			Doc:         "the collection shown in the content area",
			Placeholder: sampleItems("Items", "the collection the content area shows"),
		}},
		Layout: pagegen.PageLayout{
			Root: pagegen.Block{
				Primitive: "page",
				Children: []pagegen.Block{{
					Primitive: "row",
					Props:     map[string]any{"fill": "both"},
					Children: []pagegen.Block{
						{
							Primitive: "nav",
							Props: map[string]any{
								"items": []string{"Overview", "Records", "Reports", "Settings"},
								"fill":  "vertical",
							},
						},
						{
							Primitive: "section",
							Props:     map[string]any{"fill": "both", "title": "Records"},
							Children: []pagegen.Block{{
								Primitive: "table",
								Entity:    SlotRef("items"),
							}},
						},
					},
				}},
			},
		},
	}
}

// tabbedCollections is the only built-in with two data slots, and it earns its
// place partly for that: a template with one slot never exercises the question
// "which collection is this step about", and both the binding wizard and a
// layer-1 caller's Bind map need that question to be asked at least once.
func tabbedCollections() Template {
	return Template{
		ID:   "tabbed",
		Name: "Tabbed collections",
		Desc: "Two collections side by side in tabs, each a table of its own records.",
		Tags: []string{"tabs", "tabbed", "sections", "two collections", "table", "switch",
			"workspace", "grouped"},
		Curated: true,
		Slots: []Slot{
			{
				Name:        "primary",
				Kind:        SlotRows,
				Doc:         "the collection behind the first tab",
				Placeholder: sampleItems("Items", "the collection behind the first tab"),
			},
			{
				Name:        "secondary",
				Kind:        SlotRows,
				Doc:         "the collection behind the second tab",
				Placeholder: sampleItems("Related", "the collection behind the second tab"),
			},
		},
		Layout: pagegen.PageLayout{
			Root: pagegen.Block{
				Primitive: "page",
				Children: []pagegen.Block{{
					Primitive: "tabs",
					Props: map[string]any{
						"tabs": []string{"Items", "Related"},
						"fill": "both",
					},
					Children: []pagegen.Block{
						{Primitive: "table", Entity: SlotRef("primary")},
						{Primitive: "table", Entity: SlotRef("secondary")},
					},
				}},
			},
		},
	}
}
