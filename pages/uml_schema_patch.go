package pages

import (
	"regexp"
	"sort"
	"strings"

	"example.com/garnish/app/models"
	"example.com/garnish/app/models/dslemit"
)

// Text-level schema patching for the UML page.
//
// The draft DSL text is the source of truth (u.draftDSL = server base + local
// delta). The diagram is a
// view parsed from it. To push edits we DON'T re-emit the whole diagram (the
// parse→model→emit round-trip is lossy: it drops ltree, @scoped/@audit, abac,
// etc.). Instead desiredDSL keeps every untouched table's original block text
// verbatim and re-emits only the tables the user actually changed — so an
// unedited schema is byte-stable and a single edit produces a minimal diff.
//
// Caveat: a re-emitted (edited) table is rebuilt from the diagram model, which
// can't represent macros/ltree/abac — those are lost ON THAT TABLE only. The
// Preview dialog surfaces exactly what will change before anything is applied.

// schemaBaseline snapshots a table's schema-relevant shape at import time, so a
// later edit can be detected (position/tenant moves are deliberately excluded).
type schemaBaseline struct {
	fields []models.TableField
	fk     []string // referenced table names, sorted
}

// snapshotBaseline records the imported schema so desiredDSL can tell which
// tables the user later edited. Keyed by table name (== NodeID for imports).
func snapshotBaseline(tables []models.Table, refs []models.Reference) map[string]schemaBaseline {
	nameByNode := map[string]string{}
	for _, t := range tables {
		nameByNode[t.NodeID] = t.Name
	}
	out := make(map[string]schemaBaseline, len(tables))
	for _, t := range tables {
		out[t.Name] = schemaBaseline{
			fields: cloneFields(t.Fields),
			fk:     fkTargets(t.NodeID, refs, nameByNode),
		}
	}
	return out
}

// desiredDSL assembles the DSL to push: the original header, every surviving
// table's block (verbatim when unchanged, re-emitted when edited), and any
// newly-added tables. Returns "" when no schema is loaded.
func (u *Uml) desiredDSL() string {
	if strings.TrimSpace(u.draftDSL) == "" {
		return ""
	}
	header, blocks := splitDSLBlocks(u.draftDSL)

	var out strings.Builder
	out.WriteString(strings.TrimRight(header, "\n"))
	out.WriteByte('\n')

	seen := map[string]bool{}
	for _, blk := range blocks {
		t := u.findDocTable(blk.name)
		if t == nil {
			continue // deleted in the diagram → drop the block
		}
		seen[blk.name] = true
		out.WriteByte('\n')
		// A kind the emitter can't author goes back exactly as it arrived: a
		// `ticket` block re-emitted as a plain `table` reads to the server as
		// "drop the typed kind and the physical <name>_data table under it".
		if u.tableUnchanged(t) || !t.Authored() {
			out.WriteString(blk.text)
			out.WriteByte('\n')
		} else {
			out.Write(dslemit.EmitTableBlock(*t, u.fkTargetsFor(t.NodeID)))
		}
	}
	// Tables the user added that weren't in the server schema.
	for i := range u.doc.Tables {
		t := &u.doc.Tables[i]
		if seen[t.Name] || strings.TrimSpace(t.Name) == "" || !t.Authored() {
			continue
		}
		out.WriteByte('\n')
		out.Write(dslemit.EmitTableBlock(*t, u.fkTargetsFor(t.NodeID)))
	}
	return out.String()
}

// tableUnchanged reports whether t still matches its import-time baseline
// (fields + foreign keys). Unknown tables (added since import) are "changed".
func (u *Uml) tableUnchanged(t *models.Table) bool {
	base, ok := u.baseline[t.Name]
	if !ok {
		return false
	}
	return fieldsEqual(t.Fields, base.fields) && stringsEqual(u.fkTargetsFor(t.NodeID), base.fk)
}

func (u *Uml) findDocTable(name string) *models.Table {
	for i := range u.doc.Tables {
		if u.doc.Tables[i].Name == name {
			return &u.doc.Tables[i]
		}
	}
	return nil
}

func (u *Uml) findDocTableByNode(nodeID string) *models.Table {
	for i := range u.doc.Tables {
		if u.doc.Tables[i].NodeID == nodeID {
			return &u.doc.Tables[i]
		}
	}
	return nil
}

// fkTargetsFor returns the sorted target table names of every reference whose
// source is nodeID — the foreign keys leaving this table.
func (u *Uml) fkTargetsFor(nodeID string) []string {
	var out []string
	for _, r := range u.doc.References {
		if r.FromNodeID != nodeID {
			continue
		}
		if t := u.findDocTableByNode(r.ToNodeID); t != nil {
			out = append(out, t.Name)
		}
	}
	sort.Strings(out)
	return out
}

// fkTargets is the snapshot-time equivalent of fkTargetsFor, resolving over a
// fixed tables/refs pair.
func fkTargets(nodeID string, refs []models.Reference, nameByNode map[string]string) []string {
	var out []string
	for _, r := range refs {
		if r.FromNodeID != nodeID {
			continue
		}
		if name, ok := nameByNode[r.ToNodeID]; ok {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// dslBlock is one top-level `table`/`file` block of a DSL document.
type dslBlock struct {
	name string
	text string
}

// splitDSLBlocks separates a DSL document into the leading header (the
// `# Code generated …` comment and any blank lines) and one entry per
// top-level block, preserving each block's text verbatim. Brace depth is
// tracked per line; the DSL has no braces inside string literals in practice.
func splitDSLBlocks(dsl string) (header string, blocks []dslBlock) {
	lines := strings.Split(dsl, "\n")
	i := 0
	var hb strings.Builder
	for i < len(lines) {
		if _, ok := blockName(lines[i]); ok {
			break
		}
		hb.WriteString(lines[i])
		hb.WriteByte('\n')
		i++
	}
	header = hb.String()

	for i < len(lines) {
		name, ok := blockName(lines[i])
		if !ok {
			i++
			continue
		}
		var bb strings.Builder
		depth := 0
		for i < len(lines) {
			line := lines[i]
			bb.WriteString(line)
			bb.WriteByte('\n')
			depth += strings.Count(line, "{") - strings.Count(line, "}")
			i++
			if depth <= 0 && strings.Contains(line, "}") {
				break
			}
		}
		blocks = append(blocks, dslBlock{name: name, text: strings.TrimRight(bb.String(), "\n")})
	}
	return header, blocks
}

// blockKeywords are the top-level DSL block kinds omni's lexer accepts. Keeping
// this in step with the server matters more than it looks: mergeDraft rebuilds
// the draft from recognised blocks only, so a kind missing here is a kind
// deleted from the text the page pushes back — which the server then plans to
// drop. unknownBlockNames is the tripwire for exactly that.
var blockKeywords = []string{"table", "file", "series", "ticket", "blob"}

// blockName returns the table name if line opens a top-level DSL block
// (`table X {`, `ticket X {`, …), else ok=false.
func blockName(line string) (name string, ok bool) {
	s := strings.TrimSpace(line)
	for _, kw := range blockKeywords {
		if !strings.HasPrefix(s, kw+" ") {
			continue
		}
		rest := strings.TrimSpace(s[len(kw)+1:])
		j := strings.IndexAny(rest, " \t{")
		if j <= 0 {
			return "", false
		}
		return rest[:j], true
	}
	return "", false
}

// blockOpenerRe matches any `<keyword> <Name> {` line, recognised kind or not.
// Field lines don't match: they carry a type and modifiers rather than ending at
// an open brace.
var blockOpenerRe = regexp.MustCompile(`^([A-Za-z_]\w*)\s+([A-Za-z_]\w*)\s*\{\s*$`)

// unknownBlockNames returns the names of top-level blocks whose keyword this
// build doesn't recognise. A non-empty result means splitDSLBlocks silently
// dropped real schema, so any draft assembled from it is missing those blocks
// and must not be pushed — see driftReason.
func unknownBlockNames(dsl string) []string {
	var out []string
	lines := strings.Split(dsl, "\n")
	for i := 0; i < len(lines); {
		m := blockOpenerRe.FindStringSubmatch(strings.TrimSpace(lines[i]))
		if m == nil {
			i++
			continue
		}
		if _, known := blockName(lines[i]); !known {
			out = append(out, m[2])
		}
		// Consume the body either way, so a field inside an unknown block can't
		// be mistaken for another opener.
		depth := 0
		for i < len(lines) {
			line := lines[i]
			depth += strings.Count(line, "{") - strings.Count(line, "}")
			i++
			if depth <= 0 && strings.Contains(line, "}") {
				break
			}
		}
	}
	return out
}

// cloneFields deep-copies a field slice (including each field's EnumValues) so a
// baseline snapshot is immune to later in-place edits of the live model.
func cloneFields(in []models.TableField) []models.TableField {
	out := make([]models.TableField, len(in))
	copy(out, in)
	for i := range out {
		out[i].EnumValues = append([]string(nil), in[i].EnumValues...)
	}
	return out
}

// fieldsEqual compares two field slices for schema equality (order included).
func fieldsEqual(a, b []models.TableField) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Name != b[i].Name ||
			a[i].Type != b[i].Type ||
			a[i].Nullable != b[i].Nullable ||
			a[i].Unique != b[i].Unique ||
			a[i].Filter != b[i].Filter ||
			a[i].Sort != b[i].Sort ||
			a[i].Hidden != b[i].Hidden ||
			a[i].Default != b[i].Default ||
			a[i].Reference != b[i].Reference ||
			a[i].Check != b[i].Check ||
			a[i].Description != b[i].Description ||
			!stringsEqual(a[i].EnumValues, b[i].EnumValues) {
			return false
		}
	}
	return true
}

// stringsEqual compares two string slices element-wise (order included).
func stringsEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
