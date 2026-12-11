package conformance

import (
	"go/ast"
	"strings"
	"unicode"
	"unicode/utf8"
)

const ruleMakeConstructor = "make-constructor"

// CheckMakeConstructor flags a top-level function declaration whose name
// starts with Make followed by an upper-case letter — a production widget
// constructor that the catalog and runtime rules cannot see, because they
// match New*. Make* belongs to review mutants (files named *_mut*.go, which
// the suite never reads); production widgets construct through New* so the
// catalog and runtime rules see them.
func CheckMakeConstructor(cfg Config) []Finding {
	return walkFiles(cfg, func(cfg Config, f parsedFile) []Finding {
		if cfg.exempt(ruleMakeConstructor, f.Key) {
			return nil
		}
		var out []Finding
		for _, decl := range f.AST.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil {
				continue
			}
			if !isMakeConstructor(fn.Name.Name) {
				continue
			}
			line := f.line(fn.Name.Pos())
			if ignoredOnLine(f, line, ruleMakeConstructor) {
				continue
			}
			out = append(out, Finding{
				File: f.Abs, Line: line, Rule: ruleMakeConstructor, Severity: Blocking,
				Message: "Make* constructors are reserved for review mutants (files named *_mut*.go, which the suite " +
					"never reads); production widgets construct through New* so the catalog and runtime rules see them",
			})
		}
		return out
	})
}

// isMakeConstructor reports whether name is a reserved mutant constructor:
// Make followed by an upper-case letter. Maker (lower-case k), makeRow
// (unexported) and NewChip (New* is the production convention) are not.
func isMakeConstructor(name string) bool {
	rest, ok := strings.CutPrefix(name, "Make")
	if !ok || rest == "" {
		return false
	}
	r, _ := utf8.DecodeRuneInString(rest)
	return unicode.IsUpper(r)
}
