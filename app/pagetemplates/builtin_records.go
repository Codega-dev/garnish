package pagetemplates

import "example.com/garnish/app/pagegen"

// settings is a record page whose fields are grouped rather than listed. It
// reads the same slot from two blocks, each naming its own subset of fields —
// which is how a template says "these belong together" without the binding step
// having to ask twice.
func settings() Template {
	return Template{
		ID:   "settings",
		Name: "Settings",
		Desc: "A settings page whose fields are grouped into titled sections.",
		Tags: []string{"settings", "preferences", "options", "configuration", "profile",
			"account", "form", "sections", "groups"},
		Curated: true,
		Slots: []Slot{{
			Name: "settings",
			Kind: SlotRecord,
			Doc:  "the record holding the settings this page edits",
			Placeholder: pagegen.EntitySpec{
				Kind: pagegen.EntityTable,
				Name: "Settings",
				Doc:  "the settings this page edits",
				Fields: []pagegen.FieldSpec{
					{Name: "id", SQLType: "uuid", PK: true},
					{Name: "display_name", SQLType: "varchar(120)"},
					{Name: "email", SQLType: "varchar(255)"},
					{Name: "theme", SQLType: "enum(system,light,dark)"},
					{Name: "notify_email", SQLType: "boolean"},
					{Name: "notify_digest", SQLType: "boolean"},
					{Name: "retention_days", SQLType: "int"},
				},
			},
		}},
		Layout: pagegen.PageLayout{
			Root: pagegen.Block{
				Primitive: "page",
				Children: []pagegen.Block{
					{
						Primitive: "card",
						Props:     map[string]any{"Headline": "Profile", "fill": "horizontal"},
						Children: []pagegen.Block{{
							Primitive: "form",
							Entity:    SlotRef("settings"),
							Fields:    []string{"display_name", "email", "theme"},
							// The groups edit one record, so they share one
							// Save at the foot of the page rather than each
							// growing its own and offering three ways to save
							// the same thing.
							Props: map[string]any{"actions": []string{}},
						}},
					},
					{
						Primitive: "card",
						Props:     map[string]any{"Headline": "Notifications", "fill": "horizontal"},
						Children: []pagegen.Block{{
							Primitive: "form",
							Entity:    SlotRef("settings"),
							Fields:    []string{"notify_email", "notify_digest", "retention_days"},
							Props:     map[string]any{"actions": []string{}},
						}},
					},
					{
						Primitive: "actions",
						Props:     map[string]any{"actions": []string{"Save", "Cancel"}},
					},
				},
			},
		},
	}
}

// report is the overview page for something measured over time. Its slot is a
// series rather than a table because that is what a chart actually consumes,
// and because saying so up front is what lets the binding step offer time
// columns instead of asking which of seven varchars is the x axis.
func report() Template {
	return Template{
		ID:   "report",
		Name: "Chart + table",
		Desc: "A chart of measurements over time above the readings it plots.",
		Tags: []string{"chart", "graph", "plot", "report", "trend", "time series", "analytics",
			"metrics", "history", "line chart"},
		Curated: true,
		Slots: []Slot{{
			Name: "series",
			Kind: SlotRows,
			Doc:  "the measurements the chart plots and the table lists",
			Placeholder: pagegen.EntitySpec{
				Kind: pagegen.EntitySeries,
				Name: "Readings",
				Doc:  "the measurements this page reports on",
				Fields: []pagegen.FieldSpec{
					{Name: "time", SQLType: "timestamptz"},
					{Name: "value", SQLType: "numeric(12,2)"},
					{Name: "series", SQLType: "varchar(60)"},
				},
			},
		}},
		Layout: pagegen.PageLayout{
			Root: pagegen.Block{
				Primitive: "page",
				Children: []pagegen.Block{
					{
						Primitive: "actions",
						Props:     map[string]any{"actions": []string{"Export", "Refresh"}},
					},
					{
						Primitive: "card",
						Props:     map[string]any{"Headline": "Trend", "fill": "both"},
						Children: []pagegen.Block{{
							Primitive: "chart",
							Entity:    SlotRef("series"),
						}},
					},
					{Primitive: "table", Entity: SlotRef("series")},
				},
			},
		},
	}
}
