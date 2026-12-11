package pages

import (
	"context"
	"log"
	"sort"
	"strings"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/server/schemaadmin"
)

// schemaColumn is one bindable column of a DSL table: its camelCase GraphQL
// key plus the type metadata the table's column binder needs to offer only
// cell widgets that can render the field. Base is the DSL scalar (text / int /
// bool / timestamptz / enum / …); EnumValues is populated only when
// Base == "enum"; IsFK marks a foreign-key reference column.
type schemaColumn struct {
	Name string
	Base string
	IsFK bool
	// FKTable is the GraphQL query field (lowerCamel table name) this column's
	// foreign key references, or "" when it is not a foreign key. It keys the
	// projectSchemaFields map so the field picker can offer the referenced
	// table's columns as relationship paths.
	FKTable string
	// Nullable mirrors the DSL's `?`. It matters for labelling: a nullable
	// display column can come back empty on any row, so a picker that labels by
	// one needs a second candidate behind it.
	Nullable   bool
	EnumValues []string
}

// projectSchemaFields returns a map from GraphQL query field (lowerCamel table
// name, e.g. "persons") to its bindable columns — camelCase key + type — in name
// order. The schema is the one the omni server is currently serving (its source
// of truth): GET /schema/dsl, then /schema/describe to structure it. Best-effort
// — any config/network/parse failure yields nil (no suggestions shown). The
// argument is unused (the server, not the local tree, is consulted).
func projectSchemaFields(string) map[string][]schemaColumn {
	cfg := appsettings.Load()
	if strings.TrimSpace(cfg.DataToken()) == "" {
		return nil
	}
	client, err := schemaadmin.New(cfg.ServerURL, cfg.DataToken())
	if err != nil {
		return nil
	}
	// Short timeout — this is a best-effort call from UI building code.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	dsl, err := client.CurrentDSL(ctx)
	if err != nil || strings.TrimSpace(dsl) == "" {
		if err != nil {
			log.Printf("garnish: load project schema: %v", err)
		}
		return nil
	}
	resp, err := client.Describe(ctx, dsl)
	if err != nil {
		log.Printf("garnish: describe project schema: %v", err)
		return nil
	}
	return columnsFromDescribe(resp)
}

// projectSchemaColumns is the name-only view of projectSchemaFields, kept for
// the filter Field picker and the (legacy) Display picker, which need just the
// camelCase keys the engine's `<Table>Filter` input accepts.
func projectSchemaColumns(startDir string) map[string][]string {
	fields := projectSchemaFields(startDir)
	if len(fields) == 0 {
		return nil
	}
	out := make(map[string][]string, len(fields))
	for q, cols := range fields {
		out[q] = columnNames(cols)
	}
	return out
}

// columnNames projects schemaColumns to their camelCase keys, in order.
func columnNames(cols []schemaColumn) []string {
	out := make([]string, len(cols))
	for i, c := range cols {
		out[i] = c.Name
	}
	return out
}

// columnsFromDescribe converts a DescribeResponse to the table→schemaColumn map.
func columnsFromDescribe(resp schemaadmin.DescribeResponse) map[string][]schemaColumn {
	out := map[string][]schemaColumn{}
	for _, td := range resp.Tables {
		out[lowerFirst(td.Name)] = bindableColumns(td.Fields)
	}
	return out
}

// bindableColumns returns the camelCase GraphQL keys + type metadata for a
// table's non-hidden columns, in name order.
func bindableColumns(fields []schemaadmin.FieldDesc) []schemaColumn {
	var cols []schemaColumn
	for _, f := range fields {
		if f.Hidden {
			continue
		}
		cols = append(cols, schemaColumn{
			Name:       camelGQL(f.Name),
			Base:       f.Type,
			IsFK:       f.FK != nil,
			FKTable:    fkQueryField(f.FK),
			Nullable:   f.Nullable,
			EnumValues: append([]string(nil), f.EnumValues...),
		})
	}
	sort.Slice(cols, func(i, j int) bool { return cols[i].Name < cols[j].Name })
	return cols
}

// dslBaseToGoType maps a DSL FieldType.Base to the Go scalar string used in
// catalog DisplayTypes, so the column binder can intersect a field's type with
// each cell widget's renderable types.
func dslBaseToGoType(base string) string {
	switch base {
	case "int":
		return "int"
	case "decimal":
		return "float64"
	case "bool":
		return "bool"
	case "date", "time", "timestamptz":
		return "time.Time"
	default: // text, uuid, enum, ltree, jsonb, vector
		return "string"
	}
}

// fkQueryField returns the GraphQL query field (lowerCamel table name) for an
// FK's target table, or "" when the field is not a foreign key. It is the key
// into projectSchemaFields for the referenced table's columns.
func fkQueryField(fk *schemaadmin.FKRef) string {
	if fk == nil {
		return ""
	}
	return lowerFirst(fk.Table)
}

// relationshipName derives omni's nested relationship field from an FK column's
// camelCase GraphQL name by dropping the trailing "Id" (groupRoleId →
// groupRole). That is the field a relationship selection traverses.
func relationshipName(fkColumn string) string {
	return strings.TrimSuffix(fkColumn, "Id")
}

// lowerFirst lower-cases the first rune (table name → query field).
func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	r[0] = []rune(strings.ToLower(string(r[0])))[0]
	return string(r)
}

// camelGQL converts a snake_case DSL column name to the camelCase GraphQL
// filter key, mirroring the engine's fieldGQLName (group_id → groupId).
func camelGQL(snake string) string {
	parts := strings.Split(snake, "_")
	if len(parts) == 1 {
		return parts[0]
	}
	out := parts[0]
	for _, p := range parts[1:] {
		if p == "" {
			continue
		}
		out += strings.ToUpper(p[:1]) + p[1:]
	}
	return out
}
