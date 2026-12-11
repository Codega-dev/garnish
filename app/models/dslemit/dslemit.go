package dslemit

import (
	"fmt"
	"strconv"
	"strings"

	"example.com/garnish/app/models"
)

// IsFrameworkTable reports whether name identifies one of the framework /
// platform tables the server owns (auth, permissions, API keys, and the
// ticketing model). The UML page uses this to mark those tables read-only in
// the diagram, since they're managed by the server rather than authored here.
func IsFrameworkTable(name string) bool {
	return authTableNames[name]
}

// authTableNames are the server-owned framework tables: codegen's
// auth/permission model, the API-key table, and the ticketing framework —
// the Tickets anchor, its cross-cutting tables, the template machinery,
// and the typed ticket kinds (`ticket` DSL blocks: TemplateTickets,
// Components, Requirements, Bugs, Tests, SftTrainings). The ticket kinds
// must stay read-only here: the diagram model has no `ticket` block kind
// yet, so a re-emit would corrupt them into plain `table` blocks.
var authTableNames = map[string]bool{
	"Users": true, "Groups": true, "GroupTemplates": true,
	"GroupTemplateFields": true, "GroupRoles": true,
	"RolePermissions": true, "Memberships": true, "ApiKeys": true,
	"Tickets": true, "TicketTags": true, "TicketTemplates": true,
	"TicketTemplateFields": true, "TicketLinks": true,
	"WorkflowStates": true, "WorkflowTransitions": true,
	"TicketTemplateHistory": true,
	"TemplateTickets":       true,
	"Components":            true,
	"Requirements":          true,
	"Bugs":                  true,
	"Tests":                 true,
	"SftTrainings":          true,
}

// EmitTableBlock emits a single table's DSL block — no file header, no auth
// preamble — faithfully from the model: the synthesized id PK, the fields
// (including each field's FK Reference), foreign keys synthesized from any
// fkTargets NOT already carried by a field Reference, and @timestamps.
//
// Used by the UML page's text-level schema patching: only tables the user
// actually edited are re-emitted, so untouched tables keep their original DSL
// text verbatim (preserving ltree, @scoped, abac and other detail the diagram
// model doesn't capture).
func EmitTableBlock(t models.Table, fkTargets []string) []byte {
	covered := map[string]bool{}
	for _, f := range t.Fields {
		if r := strings.TrimSpace(f.Reference); r != "" {
			covered[r] = true
		}
	}
	var keep []string
	for _, tgt := range fkTargets {
		if !covered[tgt] { // a field already emits ->tgt.id; don't synthesize a duplicate
			keep = append(keep, tgt)
		}
	}
	var b strings.Builder
	writeTable(&b, t, keep)
	return []byte(b.String())
}

// writeTable emits one table block: the synthesized primary key, the user
// fields, the foreign-key columns, and the @timestamps directive.
func writeTable(b *strings.Builder, t models.Table, fkTargets []string) {
	fmt.Fprintf(b, "table %s {\n", t.Name)
	b.WriteString("  id  uuid  pk  default(gen_random_uuid())\n")

	used := map[string]bool{"id": true}
	for _, f := range t.Fields {
		if !isIdent(f.Name) || used[f.Name] {
			continue
		}
		used[f.Name] = true
		line := "  " + f.Name + "  " + dslType(f.Type, f.EnumValues)
		if f.Unique {
			line += "  unique"
		}
		if f.Filter {
			line += "  filter"
		}
		if f.Sort {
			line += "  sort"
		}
		if f.Hidden {
			line += "  hidden"
		}
		if f.Nullable {
			line += "  ?"
		}
		if ref := strings.TrimSpace(f.Reference); isIdent(ref) {
			line += "  ->" + ref + ".id"
		}
		if def := strings.TrimSpace(f.Default); def != "" {
			line += "  default(" + def + ")"
		}
		if chk := strings.TrimSpace(f.Check); chk != "" {
			line += "  check(" + chk + ")"
		}
		if desc := strings.TrimSpace(f.Description); desc != "" {
			line += "  " + strconv.Quote(desc)
		}
		b.WriteString(line + "\n")
	}

	for _, target := range fkTargets {
		col := dedupe(strings.ToLower(target)+"_id", used)
		used[col] = true
		fmt.Fprintf(b, "  %s  uuid  ->%s.id\n", col, target)
	}

	b.WriteString("  @timestamps\n")
	b.WriteString("}\n")
}

// dslType maps a Go type string (from a TableField) to a codegen DSL type.
// A non-empty enumValues slice promotes the column to enum(a,b,c) regardless
// of the underlying Go type — enums live as Go strings but as DSL enums.
// A slice type becomes jsonb; an unrecognised type falls back to text.
func dslType(goType string, enumValues []string) string {
	if len(enumValues) > 0 {
		return "enum(" + strings.Join(enumValues, ",") + ")"
	}
	switch strings.TrimSpace(goType) {
	case "string":
		return "text"
	case "int", "int8", "int16", "int32", "int64",
		"uint", "uint8", "uint16", "uint32", "uint64":
		return "int"
	case "float32", "float64":
		return "decimal"
	case "bool":
		return "bool"
	case "time.Time":
		return "timestamptz"
	case "uuid.UUID":
		return "uuid"
	}
	if strings.HasPrefix(strings.TrimSpace(goType), "[]") {
		return "jsonb"
	}
	return "text"
}

// dedupe returns name, or name with the lowest "_N" suffix not already taken,
// so a synthesized foreign-key column cannot collide with a user field or an
// earlier foreign key.
func dedupe(name string, used map[string]bool) string {
	if !used[name] {
		return name
	}
	for i := 2; ; i++ {
		candidate := fmt.Sprintf("%s_%d", name, i)
		if !used[candidate] {
			return candidate
		}
	}
}

// isIdent reports whether s is a valid DSL identifier: a letter or underscore
// followed by letters, digits, or underscores. It mirrors the rule the
// codegen parser enforces.
func isIdent(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
			continue
		}
		if i > 0 && c >= '0' && c <= '9' {
			continue
		}
		return false
	}
	return true
}
