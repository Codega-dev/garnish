// Package dslimport parses schema DSL into the garnish project domain (Tables +
// References) so the UML page can render its diagram as a VIEW of the schema.
// Import takes DSL text directly (the UML page feeds it the server's canonical
// DSL); ImportDir reads on-disk .dsl files. The diagram is a view only — the
// DSL text remains the source of truth, so this parse is not used to re-emit.
//
// The DSL is the source of truth for table shape; the per-table (X, Y)
// position the user dragged to lives only in the .garnish project file,
// so callers that want to preserve layout should look up the existing
// in-memory table by name and copy its position onto the imported one.
//
// Parsing is delegated to the omni server's /schema/describe endpoint rather
// than running the parser in-process, so garnish carries no compile-time
// dependency on the omni Go packages.
//
// **invariant:** Import skips synthesized columns (`id` PK, the
// @timestamps `created_at` / `updated_at` pair) — they would be re-added
// by dslemit on the next write, and round-tripping them would double them.
// **invariant:** GraphQL-reserved names (Query, Mutation, Subscription,
// Schema, PageInfo, Node) are dropped — the parser would reject them
// anyway. Framework auth tables (Users, Groups, …) are NOT filtered;
// they surface in the diagram alongside user tables.
// **invariant:** every imported table carries the DSL keyword it was declared
// with in Kind, so callers can tell the kinds garnish can author from the kinds
// it can only display (see models.Table.Authored).
package dslimport

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"example.com/garnish/app/models"
	"example.com/garnish/app/server/schemaadmin"
)

// reservedTableNames are GraphQL-reserved names the omni parser would
// reject; if one of these somehow appears in a .dsl file we drop it.
var reservedTableNames = map[string]bool{
	"Query": true, "Mutation": true, "Subscription": true,
	"Schema": true, "PageInfo": true, "Node": true,
}

// Import parses a single schema DSL file via the omni server and returns the
// user-domain tables AND the references between them. filename is used only
// for error messages. A foreign-key column surfaces BOTH as a diagram-level
// models.Reference (for arrows/layout) AND as a TableField with Reference set,
// so dslemit round-trips it back to `<col> <type> ->Target.id` instead of
// dropping the constraint.
func Import(ctx context.Context, client *schemaadmin.Client, filename string, src []byte) ([]models.Table, []models.Reference, error) {
	resp, err := client.Describe(ctx, string(src))
	if err != nil {
		return nil, nil, err
	}
	tables, refs := convertDescribe(resp)
	return tables, refs, nil
}

// ImportDir reads every *.dsl file under dir, concatenates them into one DSL
// stream, and returns the user-table projections plus the references between
// them. The DSL is sent to the omni server's /schema/describe endpoint for
// parsing, which cross-validates foreign keys across all files.
//
// Files are concatenated in sorted order so the parse is deterministic.
// A missing dir returns empty slices and a nil error (a fresh project
// hasn't saved its schema yet).
func ImportDir(ctx context.Context, client *schemaadmin.Client, dir string) ([]models.Table, []models.Reference, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".dsl") {
			continue
		}
		// schema.dsl is the regenerated merged view that omni reads; it
		// always duplicates content from per-table files, so skip it.
		if e.Name() == "schema.dsl" {
			continue
		}
		names = append(names, e.Name())
	}
	sort.Strings(names)

	var combined []byte
	for _, name := range names {
		body, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, nil, err
		}
		combined = append(combined, body...)
		if len(body) > 0 && body[len(body)-1] != '\n' {
			combined = append(combined, '\n')
		}
		combined = append(combined, '\n')
	}
	if len(combined) == 0 {
		return nil, nil, nil
	}
	return Import(ctx, client, filepath.Join(dir, "*.dsl"), combined)
}

func convertDescribe(resp schemaadmin.DescribeResponse) ([]models.Table, []models.Reference) {
	var tables []models.Table
	var refs []models.Reference
	for _, td := range resp.Tables {
		if reservedTableNames[td.Name] {
			continue
		}
		t, tableRefs := convertTable(td)
		tables = append(tables, t)
		refs = append(refs, tableRefs...)
	}
	return tables, refs
}

func convertTable(td schemaadmin.TableDesc) (models.Table, []models.Reference) {
	pt := models.Table{
		NodeID: td.Name,
		Name:   td.Name,
		Kind:   blockKind(td),
	}
	var refs []models.Reference
	for _, f := range td.Fields {
		if isSynthesized(f) {
			continue
		}
		// A foreign key is BOTH a diagram edge (for arrows/layout) AND a real
		// column. Keep the column — with its FK target set on the field — so it
		// round-trips back to `<col> <type> ->Target.id`. Dropping it here was the
		// cause of Preview reporting a spurious "drop foreign key" for every FK.
		if f.FK != nil {
			refs = append(refs, models.Reference{
				FromNodeID: td.Name,
				ToNodeID:   f.FK.Table,
			})
		}
		pt.Fields = append(pt.Fields, convertField(f))
	}
	return pt, refs
}

// blockKind maps the describe response's kind flags onto the DSL keyword the
// block was written with. Carrying it lets callers tell an authored table from
// one the diagram can show but not re-emit — see models.Table.Authored.
func blockKind(td schemaadmin.TableDesc) string {
	switch {
	case td.IsTicket:
		return "ticket"
	case td.IsFile:
		return "file"
	case td.IsSeries:
		return "series"
	}
	return "table"
}

func isSynthesized(f schemaadmin.FieldDesc) bool {
	if f.Name == "id" && f.PK {
		return true
	}
	if f.Type == "timestamptz" && (f.Name == "created_at" || f.Name == "updated_at") {
		return true
	}
	return false
}

func convertField(f schemaadmin.FieldDesc) models.TableField {
	tf := models.TableField{
		Name:        f.Name,
		Type:        goTypeFor(f.Type),
		Nullable:    f.Nullable,
		Unique:      f.Unique,
		Filter:      f.Filterable,
		Sort:        f.Sortable,
		Hidden:      f.Hidden,
		Default:     strings.TrimSpace(f.Default),
		Check:       strings.TrimSpace(f.Check),
		Description: strings.TrimSpace(f.Description),
	}
	if f.Type == "enum" && len(f.EnumValues) > 0 {
		tf.EnumValues = append([]string(nil), f.EnumValues...)
	}
	if f.FK != nil {
		tf.Reference = f.FK.Table // emits ->Target.id; dslemit assumes the .id target
	}
	return tf
}

// goTypeFor maps a DSL base type back to the Go type garnish shows in the
// field grid. Mirrors the original dslimport mapping.
func goTypeFor(base string) string {
	switch base {
	case "text":
		return "string"
	case "int":
		return "int"
	case "decimal":
		return "float64"
	case "bool":
		return "bool"
	case "timestamptz":
		return "time.Time"
	case "uuid":
		return "uuid.UUID"
	case "jsonb":
		return "[]byte"
	case "ltree":
		return "string"
	case "enum":
		return "string"
	}
	return "string"
}
