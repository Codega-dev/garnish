package pages

import (
	"os"
	"regexp"
	"sort"
	"strings"

	"example.com/garnish/app/appsettings"
)

// Offline schema fallback.
//
// The authoritative schema comes from the omni server (GET /schema/dsl +
// /schema/describe) — see projectSchemaFields. But the designer is commonly
// used while that server is down, and the source/field pickers then dead-end
// with an empty list. When a local schema file is configured
// (appsettings.SchemaPath — the .dsl garnish itself emits), these helpers
// scan it for table and column names so the pickers still populate. It reads
// names only, not types or relations, and the server stays authoritative when
// reachable; a name that drifts from the server is corrected on the next
// connected edit.

var (
	// Every block kind omni queries, not just `table` — a `ticket` or `file`
	// block is as bindable as a plain table, and omitting them here dead-ends
	// the picker on exactly the tables the offline fallback exists to offer.
	dslTableRe = regexp.MustCompile(`(?m)^\s*(?:table|ticket|file|series)\s+(\w+)\s*\{`)
	dslFieldRe = regexp.MustCompile(`^\s*(\w+)\s`)
)

// localSchemaTables returns the GraphQL list-query field names derived from the
// configured local .dsl (each `table Name {` → lowerFirst(Name)), sorted. Nil
// when no schema path is set or the file can't be read.
func localSchemaTables() []string {
	src, ok := readLocalDSL()
	if !ok {
		return nil
	}
	return localSchemaTablesFrom(src)
}

func localSchemaTablesFrom(src string) []string {
	var out []string
	for _, m := range dslTableRe.FindAllStringSubmatch(src, -1) {
		out = append(out, lowerFirst(m[1]))
	}
	sort.Strings(out)
	return out
}

// localSchemaColumns returns the camelCase column names of the table whose
// query field is queryField, scanned from the local .dsl. Nil when the schema
// path is unset/unreadable or the table isn't found. Directive lines (@…) and
// blank/comment lines are skipped; a column's snake_case name is camelCased to
// match the GraphQL field the server exposes.
func localSchemaColumns(queryField string) []string {
	src, ok := readLocalDSL()
	if !ok {
		return nil
	}
	return localSchemaColumnsFrom(src, queryField)
}

func localSchemaColumnsFrom(src, queryField string) []string {
	if queryField == "" {
		return nil
	}
	block, ok := tableBlock(src, queryField)
	if !ok {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	for _, line := range strings.Split(block, "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "@") || strings.HasPrefix(t, "#") {
			continue
		}
		m := dslFieldRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		name := snakeToCamel(m[1])
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	return out
}

// tableBlock returns the body between the braces of the table whose query field
// (lowerFirst of the table name) equals queryField.
func tableBlock(src, queryField string) (string, bool) {
	for _, loc := range dslTableRe.FindAllStringSubmatchIndex(src, -1) {
		name := lowerFirst(src[loc[2]:loc[3]])
		if name != queryField {
			continue
		}
		open := strings.IndexByte(src[loc[1]-1:], '{')
		if open < 0 {
			return "", false
		}
		start := loc[1] - 1 + open + 1
		if close := strings.IndexByte(src[start:], '}'); close >= 0 {
			return src[start : start+close], true
		}
	}
	return "", false
}

func readLocalDSL() (string, bool) {
	path := appsettings.Load().SchemaPath
	if strings.TrimSpace(path) == "" {
		return "", false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	return string(data), true
}

// snakeToCamel turns a snake_case column name into the lowerCamelCase GraphQL
// field the omni server exposes (created_at → createdAt).
func snakeToCamel(s string) string {
	parts := strings.Split(s, "_")
	var b strings.Builder
	for i, p := range parts {
		if p == "" {
			continue
		}
		if i == 0 {
			b.WriteString(p)
			continue
		}
		b.WriteString(strings.ToUpper(p[:1]))
		b.WriteString(p[1:])
	}
	return b.String()
}
