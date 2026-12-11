package pages

import (
	"fmt"
	"strings"

	"example.com/garnish/app/server/schemaadmin"
	"github.com/ricochet2200/glimmer/inputs"
)

// applyMessage renders an apply Result: success when the server hot-reloaded,
// warning when the migration ran but the live reload needs a restart.
func applyMessage(res schemaadmin.Result) (string, inputs.NoticeSeverity) {
	if res.NoOp {
		return "Schema already up to date — nothing applied.", inputs.NoticeInfo
	}
	if res.ReloadRequired {
		msg := fmt.Sprintf("Applied %s, but the live reload failed — restart the server to pick them up.", plural(len(res.Steps), "change"))
		if res.ReloadError != "" {
			msg += "\n" + res.ReloadError
		}
		return msg, inputs.NoticeWarning
	}
	if len(res.Steps) == 0 && res.Reloaded {
		// Annotation-only change (sort, filter, hidden, descriptions): no SQL
		// migration ran but the live GQL schema updated.
		return "Annotations updated; the server hot-reloaded the new schema.", inputs.NoticeSuccess
	}
	return fmt.Sprintf("Applied %s; the server hot-reloaded the new schema.", plural(len(res.Steps), "change")), inputs.NoticeSuccess
}

// planDetail renders the migration a plan would run for the Preview/confirm
// dialogs (which scroll), collapsing each created/dropped table's internals into
// a single line. The change count reflects the collapsed view.
func planDetail(res schemaadmin.Result) string {
	lines := collapseSteps(res.Steps)
	head := fmt.Sprintf("%s would run", plural(len(lines), "change"))
	if res.Destructive {
		head += " — includes destructive ops (data loss)"
	}
	return head + ":\n" + strings.Join(lines, "\n")
}

// stepList renders the (collapsed) step list, one bullet per line.
func stepList(steps []schemaadmin.Step) string {
	return strings.Join(collapseSteps(steps), "\n")
}

// collapseSteps turns the server's granular DDL into a reviewable list: a table
// being created or dropped is ONE line ("create table X" / "drop table X"), and
// the per-column / PK / FK / check / index steps that belong to that table are
// folded into it. Other changes (e.g. altering a column on an existing table)
// stay as individual lines. Destructive steps are flagged.
func collapseSteps(steps []schemaadmin.Step) []string {
	created, dropped := map[string]bool{}, map[string]bool{}
	for _, s := range steps {
		if t, ok := after(s.Description, "create table "); ok {
			created[firstToken(t)] = true
		}
		if t, ok := after(s.Description, "drop table "); ok {
			dropped[firstToken(t)] = true
		}
	}
	var out []string
	for _, s := range steps {
		d := s.Description
		if t, ok := after(d, "create table "); ok {
			out = append(out, "• create table "+firstToken(t))
			continue
		}
		if t, ok := after(d, "drop table "); ok {
			out = append(out, "• drop table "+firstToken(t)+" (destructive)")
			continue
		}
		if absorbedByTableOp(d, created, dropped) {
			continue // an internal of a created/dropped table — folded into its line
		}
		mark := ""
		if s.Destructive {
			mark = " (destructive)"
		}
		out = append(out, "• "+d+mark)
	}
	return out
}

// absorbedByTableOp reports whether step d is an internal of a table being
// created or dropped (so it's folded into that table's line). Steps that name
// the table directly (` on T`, `T.col`) match by name; nameless drop-constraint
// steps match by the `<table>_…` constraint-name convention.
func absorbedByTableOp(d string, created, dropped map[string]bool) bool {
	if t := stepTable(d); t != "" && (created[t] || dropped[t]) {
		return true
	}
	if name := dropConstraintName(d); name != "" {
		for t := range created {
			if strings.HasPrefix(name, t+"_") {
				return true
			}
		}
		for t := range dropped {
			if strings.HasPrefix(name, t+"_") {
				return true
			}
		}
	}
	return false
}

// stepTable extracts the table a step targets, or "" when none is named.
func stepTable(d string) string {
	if i := strings.Index(d, " on "); i >= 0 {
		return beforeDot(firstToken(d[i+4:]))
	}
	for _, p := range []string{"add column ", "drop column ", "alter type "} {
		if rest, ok := after(d, p); ok {
			return beforeDot(firstToken(rest))
		}
	}
	return ""
}

// dropConstraintName returns the constraint name of a nameless drop step
// (drop foreign key / index / primary key / check), or "".
func dropConstraintName(d string) string {
	for _, p := range []string{"drop foreign key ", "drop index ", "drop primary key ", "drop check "} {
		if rest, ok := after(d, p); ok {
			return strings.TrimSpace(rest)
		}
	}
	return ""
}

func after(s, prefix string) (string, bool) {
	if strings.HasPrefix(s, prefix) {
		return s[len(prefix):], true
	}
	return "", false
}

func firstToken(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, " \t("); i >= 0 {
		return s[:i]
	}
	return s
}

func beforeDot(s string) string {
	if i := strings.IndexByte(s, '.'); i >= 0 {
		return s[:i]
	}
	return s
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}
