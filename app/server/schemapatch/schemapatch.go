// Package schemapatch edits one schema fragment's DSL text without
// re-emitting it.
//
// The UML page keeps full-diagram text patching (see
// pages/uml_schema_patch.go: a re-emit from the model is lossy — it drops
// ltree, @scoped, abac and the rest), and this package is the same idea one
// table smaller: the designer's Table header edits one column, so the patch
// touches exactly that column's line and nothing else. Every function here
// keeps every other byte intact: an untouched fragment round-trips
// byte-for-byte (see the golden tests).
//
// A block is found by its header line `table <Name> {` at column 0 and its
// closing `}` at column 0. A fragment the scanner cannot read that way is an
// error, and the GUI refuses rather than guesses.
package schemapatch

import (
	"fmt"
	"strings"
)

// AddField inserts a field line into table's block: after the block's last
// field and before its directives (@…). Directives stay last so a new column
// never lands between @scoped and the closing brace. line is the field text
// (indent is normalised to two spaces); its first token must be a valid DSL
// identifier not already present in the block.
func AddField(dsl, table, line string) (string, error) {
	text := strings.TrimSpace(line)
	if text == "" {
		return "", fmt.Errorf("schemapatch: empty field line")
	}
	name, err := fieldName(text)
	if err != nil {
		return "", err
	}
	lines, blk, err := findTable(dsl, table)
	if err != nil {
		return "", err
	}
	for _, ln := range lines[blk.start+1 : blk.end] {
		if firstToken(ln) == name {
			return "", fmt.Errorf("schemapatch: table %q already has field %q", table, name)
		}
	}
	at := blk.end // no field lines (degenerate): ahead of the directives/close
	for i := blk.end - 1; i > blk.start; i-- {
		t := strings.TrimSpace(lines[i])
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		if strings.HasPrefix(t, "@") {
			continue
		}
		at = i + 1 // after the last field line
		break
	}
	out := append([]string(nil), lines[:at]...)
	out = append(out, "  "+text)
	out = append(out, lines[at:]...)
	return strings.Join(out, "\n"), nil
}

// RenameField rewrites the first token of table's field line from old to new
// and records the rename in a `rename <table> { column old new }` block in
// the same fragment — the column-rename directive the server's planner reads
// (a pure column rename plans as one non-destructive op; without the
// directive the same schema plans as drop+add behind the destructive gate).
// When the fragment already holds a rename block for the table the column
// line is appended to it, otherwise a new block is appended to the fragment.
func RenameField(dsl, table, old, new string) (string, error) {
	if !isIdent(old) {
		return "", fmt.Errorf("schemapatch: invalid column name %q", old)
	}
	if !isIdent(new) {
		return "", fmt.Errorf("schemapatch: invalid column name %q", new)
	}
	if old == new {
		return "", fmt.Errorf("schemapatch: rename %q to itself changes nothing", old)
	}
	lines, blk, err := findTable(dsl, table)
	if err != nil {
		return "", err
	}
	done := false
	out := append([]string(nil), lines...)
	for i := blk.start + 1; i < blk.end; i++ {
		if firstToken(out[i]) == old {
			// The line is indented, so the token starts at its first
			// occurrence past the indent — never at offset 0.
			at := strings.Index(out[i], old)
			out[i] = out[i][:at] + new + out[i][at+len(old):]
			done = true
			break
		}
	}
	if !done {
		return "", fmt.Errorf("schemapatch: table %q has no field %q", table, old)
	}
	// A collision with a surviving field would plan as drop+add anyway; refuse.
	count := 0
	for i := blk.start + 1; i < blk.end; i++ {
		if firstToken(out[i]) == new {
			count++
		}
	}
	if count > 1 {
		return "", fmt.Errorf("schemapatch: table %q already has field %q", table, new)
	}
	joined := strings.Join(out, "\n")
	if rb, ok := findRename(joined, table); ok {
		rlines := strings.Split(joined, "\n")
		with := append([]string(nil), rlines[:rb.end]...)
		with = append(with, "  column "+old+" "+new)
		with = append(with, rlines[rb.end:]...)
		return strings.Join(with, "\n"), nil
	}
	return appendBlock(joined, "rename "+table+" {\n  column "+old+" "+new+"\n}"), nil
}

// RemoveField drops table's field line for name. The server plans the drop
// (destructive when rows exist), so the GUI confirms the planned steps before
// applying — this function only edits the text.
func RemoveField(dsl, table, name string) (string, error) {
	if !isIdent(name) {
		return "", fmt.Errorf("schemapatch: invalid column name %q", name)
	}
	lines, blk, err := findTable(dsl, table)
	if err != nil {
		return "", err
	}
	at := -1
	for i := blk.start + 1; i < blk.end; i++ {
		if firstToken(lines[i]) == name {
			at = i
			break
		}
	}
	if at < 0 {
		return "", fmt.Errorf("schemapatch: table %q has no field %q", table, name)
	}
	out := append([]string(nil), lines[:at]...)
	out = append(out, lines[at+1:]...)
	return strings.Join(out, "\n"), nil
}

// AddTable appends a whole table block (header plus fields plus directives)
// to the fragment, separated from the previous content by exactly one blank
// line. block is the canonical scaffold text; it must open with a table
// header at column 0.
func AddTable(dsl, block string) (string, error) {
	text := strings.TrimRight(block, "\n")
	if text == "" {
		return "", fmt.Errorf("schemapatch: empty table block")
	}
	head := strings.SplitN(text, "\n", 2)[0]
	name, ok := tableHeader(head)
	if !ok {
		return "", fmt.Errorf("schemapatch: block does not open with `table <Name> {`: %q", head)
	}
	if _, _, err := findTable(dsl, name); err == nil {
		return "", fmt.Errorf("schemapatch: fragment already has table %q", name)
	}
	return appendBlock(dsl, text), nil
}

// appendBlock adds text after dsl, keeping every existing byte intact and
// separating the new block from the previous content by exactly one blank
// line.
func appendBlock(dsl, text string) string {
	switch {
	case dsl == "":
		return text + "\n"
	case strings.HasSuffix(dsl, "\n\n"):
		return dsl + text + "\n"
	case strings.HasSuffix(dsl, "\n"):
		return dsl + "\n" + text + "\n"
	default:
		return dsl + "\n\n" + text + "\n"
	}
}

// Tables lists the table names the fragment's DSL declares (block headers
// `table <Name> {` at column 0), in order. Lenient where the patchers are
// strict: an unreadable region ends the scan rather than failing it, so one
// odd block can't hide the tables the GUI needs for the reference picker.
// The GUI never patches from this listing — patching still goes through the
// strict findTable path that refuses rather than guesses.
func Tables(dsl string) []string {
	var out []string
	lines := strings.Split(dsl, "\n")
	for i := 0; i < len(lines); {
		name, ok := tableHeader(lines[i])
		if !ok {
			i++
			continue
		}
		out = append(out, name)
		depth := 0
		for i < len(lines) {
			depth += strings.Count(lines[i], "{") - strings.Count(lines[i], "}")
			i++
			if depth <= 0 {
				break
			}
		}
	}
	return out
}

// FieldNames lists table's column names in block order: the first token of
// every field line. Directives, comments and braces carry no name. It is the
// strict findTable view, so an unreadable block is an error.
func FieldNames(dsl, table string) ([]string, error) {
	lines, blk, err := findTable(dsl, table)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, ln := range lines[blk.start+1 : blk.end] {
		if name := firstToken(ln); name != "" {
			out = append(out, name)
		}
	}
	return out, nil
}

// block is a located top-level block: header line index plus closing line
// index in the split lines.
type block struct {
	start int // header line (`table X {` at column 0)
	end   int // closing `}` at column 0
	name  string
}

// findTable locates table's block in dsl. The scan refuses rather than
// guesses: the header must be `table <Name> {` at column 0, the first column-0
// `}` after it closes the block, and every line between must be blank, a
// comment, or indented (a nested column-0 opener means the fragment holds
// something the scanner doesn't model).
func findTable(dsl, table string) (lines []string, blk block, err error) {
	lines = strings.Split(dsl, "\n")
	for i, ln := range lines {
		name, ok := tableHeader(ln)
		if !ok || name != table {
			continue
		}
		for j := i + 1; j < len(lines); j++ {
			inner := lines[j]
			// The close is `}` at column 0 — an indented `}` is a
			// literal the scanner doesn't model, so it fails below.
			if strings.HasPrefix(inner, "}") {
				return lines, block{start: i, end: j, name: name}, nil
			}
			t := strings.TrimSpace(inner)
			if t == "}" {
				// An indented close is a literal the scanner doesn't
				// model — the block structure is ambiguous, so refuse.
				return nil, block{}, fmt.Errorf("schemapatch: table %q block holds a column-0 line the scanner cannot read: %q", table, inner)
			}
			if t == "" || strings.HasPrefix(t, "#") || strings.HasPrefix(inner, " ") || strings.HasPrefix(inner, "\t") {
				continue
			}
			return nil, block{}, fmt.Errorf("schemapatch: table %q block holds a column-0 line the scanner cannot read: %q", table, inner)
		}
		return nil, block{}, fmt.Errorf("schemapatch: table %q is never closed with `}` at column 0", table)
	}
	return nil, block{}, fmt.Errorf("schemapatch: fragment has no `table %s {` block at column 0", table)
}

// tableHeader reports whether line opens a table block at column 0
// (`table <Name> {`), returning the table name.
func tableHeader(line string) (string, bool) {
	if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
		return "", false
	}
	rest, ok := strings.CutPrefix(line, "table ")
	if !ok {
		return "", false
	}
	fields := strings.Fields(rest)
	if len(fields) != 2 || fields[1] != "{" || !isIdent(fields[0]) {
		return "", false
	}
	return fields[0], true
}

// findRename locates the `rename <table> {` block at column 0 in dsl,
// closed by the first column-0 `}` after it.
func findRename(dsl, table string) (block, bool) {
	lines := strings.Split(dsl, "\n")
	for i, ln := range lines {
		if ln != "rename "+table+" {" {
			continue
		}
		for j := i + 1; j < len(lines); j++ {
			if strings.HasPrefix(lines[j], "}") {
				return block{start: i, end: j, name: table}, true
			}
		}
		return block{}, false
	}
	return block{}, false
}

// firstToken is the field line's column name: the first whitespace-separated
// token of the trimmed line, or "" for blank/directive/brace lines. Only a
// field definition line has a bare identifier in first position — directives
// start with @, rename lines with a keyword, the braces are bare.
func firstToken(line string) string {
	t := strings.TrimSpace(line)
	if t == "" || t == "}" || strings.HasPrefix(t, "@") || strings.HasPrefix(t, "#") {
		return ""
	}
	f := strings.Fields(t)
	if len(f) == 0 {
		return ""
	}
	if !isIdent(f[0]) {
		return ""
	}
	return f[0]
}

// fieldName validates a field line's column name: the first token must be a
// valid DSL identifier.
func fieldName(line string) (string, error) {
	name := firstToken(strings.TrimSpace(line))
	if name == "" {
		return "", fmt.Errorf("schemapatch: field line names no column: %q", line)
	}
	return name, nil
}

// isIdent reports whether s is a valid DSL identifier: a letter or
// underscore followed by letters, digits, or underscores. It mirrors the
// rule omni's codegen parser enforces.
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

// ColumnIdent normalises free text typed by a person into the DSL column
// identifier the schema stores — lower_snake_case, stripped of everything
// the identifier grammar rejects. "Order date", "orderDate" and "Order-Date"
// all become "order_date"; a leading digit gains an "f_" prefix; text with
// nothing usable in it becomes "".
//
// This is the ONE normaliser for the header-to-schema flow: the column form
// previews it live (beside the GraphQL field it will become) and the schema
// actions derive the patched name from it, so the preview and the patch can
// never disagree about what the user typed. The word-splitting rule matches
// the schema generator's (pagegen snakeIdent): separators and camelCase
// boundaries, modulo case.
func ColumnIdent(s string) string {
	words := splitWords(s)
	if len(words) == 0 {
		return ""
	}
	for i, w := range words {
		words[i] = strings.ToLower(w)
	}
	out := strings.Join(words, "_")
	if out[0] >= '0' && out[0] <= '9' {
		out = "f_" + out
	}
	return out
}

// TableIdent normalises free text typed by a person into the DSL table
// identifier the schema stores — PascalCase, stripped of everything the
// identifier grammar rejects ("shipment records" → "ShipmentRecords"). It is
// the table twin of ColumnIdent: the new-table action previews and patches
// through this one function, so the two can never disagree.
func TableIdent(s string) string {
	words := splitWords(s)
	if len(words) == 0 {
		return ""
	}
	var sb strings.Builder
	for _, w := range words {
		sb.WriteString(strings.ToUpper(w[:1]) + strings.ToLower(w[1:]))
	}
	out := sb.String()
	if out[0] >= '0' && out[0] <= '9' {
		out = "T" + out
	}
	return out
}

// TableScaffold renders the fixed block a new server table starts from: the
// synthesized id primary key, the group scope every group-fragment table
// carries, and the two directives. The table name is normalised through
// TableIdent; "" is an error.
func TableScaffold(name string) (string, error) {
	table := TableIdent(name)
	if table == "" {
		return "", fmt.Errorf("schemapatch: table name holds nothing usable")
	}
	return "table " + table + " {\n" +
		"  id  uuid  pk  default(gen_random_uuid())\n" +
		"  group_id  uuid  ->Groups.id  filter\n" +
		"  @scoped\n" +
		"  @timestamps\n" +
		"}", nil
}

// splitWords breaks a name on separators and camelCase boundaries,
// discarding every rune the DSL's identifier grammar would reject.
func splitWords(s string) []string {
	var words []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			words = append(words, cur.String())
			cur.Reset()
		}
	}
	runes := []rune(s)
	for i, r := range runes {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			cur.WriteRune(r)
		case r >= 'A' && r <= 'Z':
			prevLower := i > 0 && (runes[i-1] >= 'a' && runes[i-1] <= 'z' || runes[i-1] >= '0' && runes[i-1] <= '9')
			nextLower := i+1 < len(runes) && runes[i+1] >= 'a' && runes[i+1] <= 'z'
			if prevLower || (nextLower && cur.Len() > 0) {
				flush()
			}
			cur.WriteRune(r)
		default:
			flush()
		}
	}
	flush()
	return words
}
