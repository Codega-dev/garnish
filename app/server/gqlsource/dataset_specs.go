package gqlsource

import (
	"strings"

	"example.com/garnish/app/models"
	"example.com/garnish/app/server/gql"
)

// SpecsFromDataset derives the per-column filter-option specs for ds — the
// single source of truth shared by the codegen (datasetio emits these) and the
// designer's WYSIWYG preview (which builds a live ColumnOptions from them). An
// enum or relation column comes from its ColumnBinding.FilterSource; any other
// plain scalar column gets a capped DISTINCT lookup against the dataset's query
// field. Columns with no usable option source (id, relationship paths, or a
// dataset with no list query) are omitted, keyed by column index.
func SpecsFromDataset(ds models.Dataset) map[int]ColumnOptionSpec {
	queryField := ""
	if lq, ok := ds.Op.(gql.ListQuery); ok {
		queryField = lq.QueryField()
	}
	out := map[int]ColumnOptionSpec{}
	for i := range ds.Columns {
		c := ds.Columns[i]
		switch {
		case c.FilterSource != nil && c.FilterSource.Kind == "enum":
			out[i] = ColumnOptionSpec{Kind: OptionsEnum, EnumValues: append([]string(nil), c.FilterSource.EnumValues...)}
		case c.FilterSource != nil && c.FilterSource.Kind == "relation":
			out[i] = ColumnOptionSpec{
				Kind:        OptionsRelation,
				Table:       c.FilterSource.Table,
				Field:       c.FilterSource.LabelField,
				Fallback:    c.FilterSource.LabelFallback,
				FilterField: c.FilterSource.OptionFilterField,
				FilterValue: c.FilterSource.OptionFilterValue,
			}
			// With the referencing column known, the filter picks by label
			// from the labels this table actually references.
			if queryField != "" && c.FilterSource.FKField != "" {
				spec := out[i]
				spec.FKTable, spec.FKField = queryField, c.FilterSource.FKField
				out[i] = spec
			}
		case queryField != "" && c.Field != "" && c.Field != "id" && !strings.Contains(c.Field, "."):
			out[i] = ColumnOptionSpec{Kind: OptionsDistinct, Table: queryField, Field: c.Field}
		}
	}
	return out
}
