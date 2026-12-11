package conformance

import (
	"fmt"
	"go/ast"
	"go/token"
	"sort"
	"strconv"
	"strings"
)

const ruleNamedSpacing = "named-spacing"

// gapRoleFor units 1-3 names the gap role a bare unit count means: dense
// stacks and inline items (1), the standard stack (2), thread and column
// breathing room (3).
func gapRoleFor(units int) (string, bool) {
	switch units {
	case 1:
		return "GapUnitTight", true
	case 2:
		return "GapUnitDefault", true
	case 3:
		return "GapUnitLoose", true
	}
	return "", false
}

// insetRoleFor units 2, 3, 4 and 6 names the inset role a bare unit count
// means: compact surfaces (2), panels and field padding (3), the default
// container padding (4), dialog padding (6). A 1-unit inset has no role —
// it stays Space(1) — and anything else is not a role value.
func insetRoleFor(units int) (string, bool) {
	switch units {
	case 2:
		return "InsetUnitSm", true
	case 3:
		return "InsetUnitMd", true
	case 4:
		return "InsetUnitLg", true
	case 6:
		return "InsetUnitXL", true
	}
	return "", false
}

// CheckNamedSpacing flags a bare unit count written where a named spacing
// role belongs: Space(<int>) in a layout gap argument or assigned to a
// Gap/*Gap field with units 1, 2 or 3, or in a render.Box side or assigned
// to Padding with units 2, 3, 4 or 6. The role table lives in glimmer's
// theme package next to IconUnit* and RowUnit*; Go writes
// tk.Space(theme.InsetUnitSm), a .glimmer.go file
// theme.Active().Tokens.Space(theme.InsetUnitSm). A bare count hides the
// job the spacing does — a 4px toolbar gap is GapUnitTight, a 4px inset is
// InsetUnitSm — so the finding names the role the count means.
//
// Only integer literals are read: a float (Space(1.5)) is not a whole
// multiple of the base and therefore not a role value. Space(0) is the
// no-spacing sentinel and Space(1) in a Box side has no role (a plain unit
// count stays for geometry private to the widget), so neither flags.
//
// Severity split (the hand-compose backlog pattern): findings in a file
// absent from namedSpacingBacklog, or beyond its entry, are BLOCKING — new
// code names its roles from the start. Findings in a listed file at or
// under its count stay ADVISORY — that file is pre-existing bare-count
// debt being migrated. A file leaves the map by naming its roles. Never
// add an entry.
//
// Scope is .go and .glimmer.go files of every scanned root except
// cards/refscreens/ (untracked scratch work). Generated .glimmer.go files
// stay in scope here — unlike custom-spacing's literals, a bare count in
// generated output is still a role the generator should have named — but a
// finding carrying `// conformance:ignore named-spacing <reason>` on its
// own line or the line above is skipped, and a file in the rule's
// exemption set is skipped wholesale.
func CheckNamedSpacing(cfg Config) []Finding {
	return walkFiles(cfg, func(cfg Config, f parsedFile) []Finding {
		if !strings.HasSuffix(f.Key, ".go") {
			return nil
		}
		if cfg.exempt(ruleNamedSpacing, f.Key) {
			return nil
		}
		if isRefscreenKey(f.Key) {
			return nil
		}
		var flagged []Finding
		layoutLocal, hasLayout := importsPkg(f, layoutImport)
		renderLocal, hasRender := importsPkg(f, renderImport)
		ast.Inspect(f.AST, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.CallExpr:
				if !hasLayout {
					return true
				}
				flagged = append(flagged, checkNamedGapArg(f, node, layoutLocal)...)
			case *ast.CompositeLit:
				flagged = append(flagged, checkNamedBoxFields(f, node, hasRender, renderLocal)...)
				flagged = append(flagged, checkNamedKeyedGap(f, node)...)
				flagged = append(flagged, checkNamedKeyedPadding(f, node)...)
			case *ast.AssignStmt:
				if node.Tok != token.ASSIGN {
					return true
				}
				flagged = append(flagged, checkNamedFieldAssign(f, node)...)
			}
			return true
		})
		if ceiling, listed := namedSpacingBacklog[f.Key]; !listed || len(flagged) > ceiling {
			why := "a file not in namedSpacingBacklog may not use bare unit counts where a role belongs"
			if listed {
				why = fmt.Sprintf("bare unit counts rose past this file's namedSpacingBacklog count (%d -> %d)", ceiling, len(flagged))
			}
			for i := range flagged {
				flagged[i].Severity = Blocking
				flagged[i].Message = "above the named-spacing backlog - " + why + " — " + flagged[i].Message
			}
		}
		return flagged
	})
}

// spaceCallUnits reads a `*.Space(<int>)` call — any receiver, one integer
// argument — as its unit count. Anything else (a role constant, a float, a
// variable, another arity) is already named or not a count.
func spaceCallUnits(e ast.Expr) (int, bool) {
	call, ok := e.(*ast.CallExpr)
	if !ok {
		return 0, false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Space" {
		return 0, false
	}
	if len(call.Args) != 1 {
		return 0, false
	}
	lit, ok := call.Args[0].(*ast.BasicLit)
	if !ok || lit.Kind != token.INT {
		return 0, false
	}
	n, err := strconv.Atoi(lit.Value)
	if err != nil {
		return 0, false
	}
	return n, true
}

// namedSpacingFinding stamps one bare-count finding, honouring the
// line-level directive.
func namedSpacingFinding(f parsedFile, line int, message string) []Finding {
	if ignoredOnLine(f, line, ruleNamedSpacing) {
		return nil
	}
	return []Finding{{
		File: f.Abs, Line: line, Rule: ruleNamedSpacing, Severity: Advisory,
		Message: message,
	}}
}

// checkNamedGapArg flags a bare-count gap in a layout constructor's gap
// argument: the layoutGapArgs positions whose units are a gap role (1-3).
// Any other integer there (a Fixed size, a column count in another
// position) is not a role value.
func checkNamedGapArg(f parsedFile, call *ast.CallExpr, layoutLocal string) []Finding {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	pkg, ok := sel.X.(*ast.Ident)
	if !ok || pkg.Name != layoutLocal {
		return nil
	}
	idxs, ok := layoutGapArgs[sel.Sel.Name]
	if !ok {
		return nil
	}
	var out []Finding
	for _, idx := range idxs {
		if idx >= len(call.Args) {
			continue
		}
		units, ok := spaceCallUnits(call.Args[idx])
		if !ok {
			continue
		}
		role, ok := gapRoleFor(units)
		if !ok {
			continue
		}
		line := f.line(call.Args[idx].Pos())
		out = append(out, namedSpacingFinding(f, line, fmt.Sprintf(
			"named spacing: Space(%d) gap passed to layout.%s is the %s role — "+
				"write tk.Space(theme.%s) so the gap names its job",
			units, sel.Sel.Name, role, role))...)
	}
	return out
}

// isGapField reports whether name is a gap field: Gap itself or anything
// ending in Gap (ColGap, RowGap, …).
func isGapField(name string) bool {
	return name == "Gap" || strings.HasSuffix(name, "Gap")
}

// checkNamedFieldAssign flags `*.Gap = Space(<role>)` and
// `*.Padding = Space(<role>)`: a bare count assigned to a gap field with
// gap-role units (1-3) or to Padding with inset-role units (2, 3, 4, 6).
func checkNamedFieldAssign(f parsedFile, assign *ast.AssignStmt) []Finding {
	var out []Finding
	for i, lhs := range assign.Lhs {
		sel, ok := lhs.(*ast.SelectorExpr)
		if !ok {
			continue
		}
		rhs := assignRHS(assign, i)
		if rhs == nil {
			continue
		}
		units, ok := spaceCallUnits(rhs)
		if !ok {
			continue
		}
		switch {
		case isGapField(sel.Sel.Name):
			role, ok := gapRoleFor(units)
			if !ok {
				continue
			}
			out = append(out, namedSpacingFinding(f, f.line(rhs.Pos()), fmt.Sprintf(
				"named spacing: Space(%d) assigned to %s is the %s role — "+
					"write tk.Space(theme.%s) so the gap names its job",
				units, sel.Sel.Name, role, role))...)
		case sel.Sel.Name == "Padding":
			role, ok := insetRoleFor(units)
			if !ok {
				continue
			}
			out = append(out, namedSpacingFinding(f, f.line(rhs.Pos()), fmt.Sprintf(
				"named spacing: Space(%d) assigned to Padding is the %s role — "+
					"write tk.Space(theme.%s) so the inset names its job",
				units, role, role))...)
		}
	}
	return out
}

// checkNamedKeyedGap flags `Gap: Space(<role>)` and `*Gap: Space(<role>)`
// keyed fields with gap-role units (1-3): the composite-literal form of
// the gap assignment.
func checkNamedKeyedGap(f parsedFile, cl *ast.CompositeLit) []Finding {
	var out []Finding
	for _, el := range cl.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		k, ok := kv.Key.(*ast.Ident)
		if !ok || !isGapField(k.Name) {
			continue
		}
		units, ok := spaceCallUnits(kv.Value)
		if !ok {
			continue
		}
		role, ok := gapRoleFor(units)
		if !ok {
			continue
		}
		out = append(out, namedSpacingFinding(f, f.line(kv.Value.Pos()), fmt.Sprintf(
			"named spacing: Space(%d) for %s is the %s role — "+
				"write tk.Space(theme.%s) so the gap names its job",
			units, k.Name, role, role))...)
	}
	return out
}

// checkNamedKeyedPadding flags `Padding: Space(<role>)` keyed fields with
// inset-role units (2, 3, 4, 6): the composite-literal form of the Padding
// assignment.
func checkNamedKeyedPadding(f parsedFile, cl *ast.CompositeLit) []Finding {
	var out []Finding
	for _, el := range cl.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		k, ok := kv.Key.(*ast.Ident)
		if !ok || k.Name != "Padding" {
			continue
		}
		units, ok := spaceCallUnits(kv.Value)
		if !ok {
			continue
		}
		role, ok := insetRoleFor(units)
		if !ok {
			continue
		}
		out = append(out, namedSpacingFinding(f, f.line(kv.Value.Pos()), fmt.Sprintf(
			"named spacing: Space(%d) for Padding is the %s role — "+
				"write tk.Space(theme.%s) so the inset names its job",
			units, role, role))...)
	}
	return out
}

// checkNamedBoxFields flags a bare-count side in a render.Box composite
// literal with inset-role units (2, 3, 4, 6): both the keyed
// (Left: Space(2)) and positional forms. Space(1) has no inset role and
// Space(0) is the no-spacing sentinel, so neither flags. The type must be
// the file's render.Box (not a same-named local), resolved through the
// file's render import like the custom-spacing literal check.
func checkNamedBoxFields(f parsedFile, cl *ast.CompositeLit, hasRender bool, renderLocal string) []Finding {
	if !hasRender {
		return nil
	}
	sel, ok := cl.Type.(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	x, ok := sel.X.(*ast.Ident)
	if !ok || x.Name != renderLocal || sel.Sel.Name != "Box" {
		return nil
	}
	var out []Finding
	for _, el := range cl.Elts {
		// Support both keyed (Left: Space(2)) and positional
		// (render.Box{Space(2), …}) forms; report the field name when
		// it is keyed.
		kv, isKV := el.(*ast.KeyValueExpr)
		val, field := el, ""
		if isKV {
			val = kv.Value
			if k, ok := kv.Key.(*ast.Ident); ok {
				field = k.Name
			}
		}
		units, ok := spaceCallUnits(val)
		if !ok {
			continue
		}
		role, ok := insetRoleFor(units)
		if !ok {
			continue
		}
		where := "render.Box"
		if field != "" {
			where += "." + field
		}
		out = append(out, namedSpacingFinding(f, f.line(val.Pos()), fmt.Sprintf(
			"named spacing: Space(%d) for %s is the %s role — "+
				"write tk.Space(theme.%s) so the inset names its job",
			units, where, role, role))...)
	}
	return out
}

// namedSpacingBacklogProblems diffs live per-file finding counts against a
// backlog map. The map must match the tree exactly: a file with findings
// and no entry, a count above its entry, an entry above the count, and an
// entry whose file is clean or missing are all problems. Output is sorted
// by file, so repeated runs agree.
func namedSpacingBacklogProblems(counts, backlog map[string]int, fileExists func(string) bool) []string {
	seen := map[string]bool{}
	var keys []string
	for k := range counts {
		if !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}
	for k := range backlog {
		if !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	var out []string
	for _, k := range keys {
		have, want := counts[k], backlog[k]
		_, listed := backlog[k]
		switch {
		case !listed:
			if have > 0 {
				out = append(out, "named-spacing findings in file "+k+" with no entry — fix the sites or, if the file is migrated, it needs no entry because it is clean")
			}
		case !fileExists(k):
			out = append(out, "namedSpacingBacklog entry for "+k+" names a file that is gone — remove the entry")
		case have > want:
			out = append(out, "bare unit counts rose past this file's namedSpacingBacklog count ("+strconv.Itoa(want)+" -> "+strconv.Itoa(have)+") in "+k+" — name the roles")
		case have < want:
			out = append(out, "namedSpacingBacklog entry for "+k+" is above the count ("+strconv.Itoa(want)+" -> "+strconv.Itoa(have)+") — lower the entry (remove it at zero) in the same change as the migration")
		}
	}
	return out
}
