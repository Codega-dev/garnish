package conformance

import (
	"fmt"
	"go/ast"
	"strings"

	glimcat "github.com/ricochet2200/glimmer/catalog"
)

const ruleUnknownVariant = "unknown-variant"

// CheckUnknownVariant flags a catalog.ApplyVariant call whose (base, variant)
// pair the registry does not know. ApplyVariant returns an error for an
// unknown base or variant, and every .glimmer.go discards it (the emitted form
// is a bare statement), so the widget keeps its defaults and nothing says so:
// the unknown name survives the round trip untouched and unreported. The fix
// is a correct name (see the message's valid-variant list) or, for a variant
// registered only at run time by the app — a designer-authored custom variant
// the static registry cannot know — a conformance:ignore with the reason.
//
// Only a call whose base and name are both string literals is ever flagged: a
// call with any other argument shape may resolve at run time and is skipped,
// never guessed. Only the glimmer catalog import counts (resolved to its local
// name with importsPkg); a same-named call from another package is not this
// rule's business. The check reads the init-time registry only. Files under
// cards/refscreens/ (untracked owner scratch) are out of scope and never read.
func CheckUnknownVariant(cfg Config) []Finding {
	return walkFiles(cfg, func(cfg Config, f parsedFile) []Finding {
		if cfg.exempt(ruleUnknownVariant, f.Key) {
			return nil
		}
		if isRefscreenKey(f.Key) {
			return nil
		}
		catalogLocal, ok := importsPkg(f, catalogImport)
		if !ok {
			return nil
		}
		var out []Finding
		ast.Inspect(f.AST, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if !isPkgCall(call, catalogLocal, "ApplyVariant") {
				return true
			}
			if len(call.Args) < 3 {
				return true
			}
			base, ok := stringLit(call.Args[1])
			if !ok {
				return true // not a literal: never flagged
			}
			name, ok := stringLit(call.Args[2])
			if !ok {
				return true // not a literal: never flagged
			}
			if _, ok := glimcat.LookupVariant(base, name); ok {
				return true
			}
			line := f.line(call.Pos())
			if ignoredOnLine(f, line, ruleUnknownVariant) {
				return true
			}
			valid := strings.Join(glimcat.Variants(base), ", ")
			if valid == "" {
				valid = "(none registered)"
			}
			out = append(out, Finding{
				File: f.Abs, Line: line, Rule: ruleUnknownVariant, Severity: Blocking,
				Message: fmt.Sprintf("unknown variant %q on base %q: catalog.LookupVariant finds no such variant, so ApplyVariant keeps the widget defaults silently; valid %s variants: %s", name, base, base, valid),
			})
			return true
		})
		return out
	})
}
