package pages

import (
	"strings"

	"example.com/garnish/app/models"
)

// A foreign-key column holds an id, which is almost never what a column should
// show. What the author wants is a field from the row on the far side of the
// join — "assignee.name", not "assigneeId". This file is the one place that
// derives those relation paths, shared by the canvas column kebab
// (cellFieldOptions) and the Configure-data wizard's Columns step. Two
// independent derivations of "what can this column bind to" drift; one does not.
//
// The path is understood the whole way down: gqlsource.selectionSet expands
// "assignee.name" into a nested GraphQL selection, omni batch-prefetches each
// selected relation (one query, not N+1), and gqlsource.RecordValue reads the
// dotted path back out of the row.

// relationPathFields returns the fields of a foreign key's target table that a
// relation path may display: its plain columns, with the related row's own id
// and its own foreign keys removed. One level deep, no nested ids — a column
// shows a value a person reads, and neither of those is one.
func relationPathFields(related []schemaColumn) []schemaColumn {
	var out []schemaColumn
	for _, rc := range related {
		if rc.Name == "id" || rc.IsFK {
			continue
		}
		out = append(out, rc)
	}
	return out
}

// relationPath is the dotted display path for a joined field: the FK column's
// relationship name plus the field on the far side (assigneeId + name →
// assignee.name).
func relationPath(fkColumn, field string) string {
	return relationshipName(fkColumn) + "." + field
}

// relationSource is the value-picker spec a relation-path column carries. The
// column displays the far-side label but filters and commits the near-side
// foreign key, and both halves matter: the filter funnel pushes `FKField _eq
// <id>` to the server, and an in-cell dropdown commits the id while showing the
// name.
//
// related is the target table's columns, used to pick the label the picker shows
// each row by. Nothing here is guessed by name: a field the schema doesn't
// declare would make the options query fail outright, and a field it declares as
// nullable would label rows blank.
func relationSource(fk schemaColumn, labelField string, related []schemaColumn) *models.ColumnFilterSource {
	return &models.ColumnFilterSource{
		Kind:          "relation",
		Table:         fk.FKTable,
		LabelField:    labelField,
		LabelFallback: relationLabelFallback(related, labelField),
		FKField:       fk.Name,
	}
}

// labelFieldConventions are the column names that conventionally name a row, in
// preference order. They are a RANKING over the fields the schema actually
// declares — never a value written into a query on their own. A table with none
// of them still gets a label from relationLabelFields (its first plain text
// column), and a table with no text at all labels rows by id.
var labelFieldConventions = []string{"name", "title", "label", "displayName", "key", "slug", "email", "path"}

// relationLabelFields ranks a table's columns by how well each names a row: the
// conventional display names it actually declares first, then its remaining
// plain text columns in schema order. Ids, foreign keys and enums are never
// labels — an id doesn't read, and an enum classifies a row rather than naming
// it.
func relationLabelFields(cols []schemaColumn) []string {
	textual := map[string]schemaColumn{}
	var rest []string
	for _, c := range cols {
		if c.Name == "id" || c.IsFK || c.Base == "enum" || dslBaseToGoType(c.Base) != "string" {
			continue
		}
		textual[c.Name] = c
		rest = append(rest, c.Name)
	}
	var out []string
	seen := map[string]bool{}
	for _, want := range labelFieldConventions {
		if _, ok := textual[want]; ok && !seen[want] {
			seen[want] = true
			out = append(out, want)
		}
	}
	for _, name := range rest {
		if !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	return out
}

// relationLabelField is the field a related row is shown by: the best-ranked
// label the table declares, or "" when it declares none (FetchValues then labels
// each row by its id, which is ugly but never an errored query).
func relationLabelField(cols []schemaColumn) string {
	if fields := relationLabelFields(cols); len(fields) > 0 {
		return fields[0]
	}
	return ""
}

// relationLabelFallback is the label to use for a row whose primary label is
// null or empty. It prefers a NON-nullable candidate — the point of a fallback
// is to be there — and takes the next-ranked candidate only if every remaining
// one is nullable too. Empty when the table offers no second candidate.
func relationLabelFallback(cols []schemaColumn, primary string) string {
	nullable := map[string]bool{}
	for _, c := range cols {
		nullable[c.Name] = c.Nullable
	}
	var next string
	for _, f := range relationLabelFields(cols) {
		if f == primary {
			continue
		}
		if !nullable[f] {
			return f
		}
		if next == "" {
			next = f
		}
	}
	return next
}

// relationFilterFields are the columns of a relation's target table that can
// narrow which rows the picker offers: its enum columns. An enum classifies a
// row into one of a fixed, known set, which is exactly what an eligibility rule
// needs — "which of these rows is a person" is answerable from Users.kind and
// from nothing else on the table. Free text and numbers are excluded because
// narrowing by one means authoring a predicate, not picking a class.
func relationFilterFields(related []schemaColumn) []schemaColumn {
	var out []schemaColumn
	for _, rc := range related {
		if rc.Base == "enum" && len(rc.EnumValues) > 0 {
			out = append(out, rc)
		}
	}
	return out
}

// splitRelationPath resolves a dotted field path against a table's columns: the
// foreign-key column its head names, and the field on the far side. A plain
// field — or a head no foreign key in cols owns — reports false.
func splitRelationPath(field string, cols []schemaColumn) (schemaColumn, string, bool) {
	head, tail, ok := strings.Cut(field, ".")
	if !ok {
		return schemaColumn{}, "", false
	}
	for _, c := range cols {
		if c.IsFK && c.FKTable != "" && relationshipName(c.Name) == head {
			return c, tail, true
		}
	}
	return schemaColumn{}, "", false
}
