package conformance

import (
	"go/ast"
	"go/token"
	"path"
	"sort"
	"strings"
)

const ruleDocInvariant = "doc-invariant"

// keywordInvariant is the marker a doc comment must carry. The convention keeps
// one clause per line so the whole codebase's assumptions stay greppable.
const keywordInvariant = "**invariant:**"

// CheckDocInvariants (blocking) enforces CLAUDE.md's doc-comment convention on
// Framework-tier source: every package directory has a doc.go whose package
// comment carries an "**invariant:**" line, and every exported stateful type —
// any interface, and any struct with an unexported or embedded field — carries
// one of its own. Pure-data structs (all fields exported) are exempt: they have
// no hidden assumption to state.
//
// A package with genuinely no package-wide invariant writes the literal escape
// phrase "**invariant:** none — see individual exported symbols.", which
// contains the keyword and so satisfies the check by construction. That is the
// point: saying "none" is a decision someone made, and an empty doc.go is not.
//
// Scope: Framework tier only. The garnish roots are Consumer-tier widget
// packages that compose glimmer rather than define its contracts, and the rule
// would be measuring the wrong thing there. glimmer's own TestDocConformance
// still guards the packages garnish never scans — core, layout, dispatch,
// popup, overlay, motion and the rest of its allowlist — so this rule widens the
// convention's reach (it sees every subpackage under a widget root, which
// glimmer's non-recursive ParseDir does not) without replacing that gate.
func CheckDocInvariants(cfg Config) []Finding {
	pkgs := map[string]*docPkg{}

	out := walkFiles(cfg, func(cfg Config, f parsedFile) []Finding {
		if f.Tier != Framework {
			return nil
		}
		dir := path.Dir(f.Key)
		p := pkgs[dir]
		if p == nil {
			p = &docPkg{dir: dir}
			pkgs[dir] = p
		}
		p.observe(f)

		if cfg.exempt(ruleDocInvariant, f.Key) {
			return nil
		}
		return typeInvariantFindings(f)
	})

	dirs := make([]string, 0, len(pkgs))
	for d := range pkgs {
		dirs = append(dirs, d)
	}
	sort.Strings(dirs)
	for _, d := range dirs {
		out = append(out, pkgs[d].finding(cfg)...)
	}
	return out
}

// docPkg accumulates what the walk saw of one package directory. The package
// comment is a per-directory fact, and walkFiles hands out one file at a time.
type docPkg struct {
	dir string
	// firstFile is the alphabetically first source file, so a directory with no
	// doc.go at all still has somewhere to point the finding.
	firstFile string
	docGoPath string
	docGoKey  string
	docGoOK   bool
}

func (p *docPkg) observe(f parsedFile) {
	if p.firstFile == "" || f.Abs < p.firstFile {
		p.firstFile = f.Abs
	}
	if path.Base(f.Key) != "doc.go" {
		return
	}
	p.docGoPath, p.docGoKey = f.Abs, f.Key
	p.docGoOK = f.AST.Doc != nil && strings.Contains(f.AST.Doc.Text(), keywordInvariant)
}

func (p *docPkg) finding(cfg Config) []Finding {
	if p.docGoPath == "" {
		if cfg.exempt(ruleDocInvariant, p.dir+"/doc.go") {
			return nil
		}
		return []Finding{{
			File: p.firstFile, Line: 0, Rule: ruleDocInvariant, Severity: Blocking,
			Message: "package " + p.dir + " has no doc.go — every package under the convention needs one, " +
				"with a package comment carrying an " + keywordInvariant + " line",
		}}
	}
	if p.docGoOK || cfg.exempt(ruleDocInvariant, p.docGoKey) {
		return nil
	}
	return []Finding{{
		File: p.docGoPath, Line: 1, Rule: ruleDocInvariant, Severity: Blocking,
		Message: "the package comment must contain " + keywordInvariant +
			` — write "**invariant:** none — see individual exported symbols." if the package genuinely has no package-wide invariant`,
	}}
}

// typeInvariantFindings flags every exported stateful type in f whose doc
// comment lacks the keyword.
func typeInvariantFindings(f parsedFile) []Finding {
	var out []Finding
	for _, decl := range f.AST.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.TYPE {
			continue
		}
		for _, spec := range gd.Specs {
			ts, ok := spec.(*ast.TypeSpec)
			if !ok || !ts.Name.IsExported() || !typeNeedsInvariant(ts) {
				continue
			}
			// A single-spec declaration carries its doc on the GenDecl, not on
			// the TypeSpec — `// Foo …\ntype Foo struct{…}` parses that way.
			doc := commentText(ts.Doc)
			if doc == "" && len(gd.Specs) == 1 {
				doc = commentText(gd.Doc)
			}
			if strings.Contains(doc, keywordInvariant) {
				continue
			}
			kind := "struct"
			if _, isIface := ts.Type.(*ast.InterfaceType); isIface {
				kind = "interface"
			}
			out = append(out, Finding{
				File: f.Abs, Line: f.line(ts.Pos()), Rule: ruleDocInvariant, Severity: Blocking,
				Message: "exported " + kind + " " + ts.Name.Name + " needs an " + keywordInvariant +
					" line in its doc comment — state what is true of every instance, so a caller knows what it may rely on",
			})
		}
	}
	return out
}

// typeNeedsInvariant reports whether an exported type requires an invariant
// line. Interfaces always do — they define behaviour, and behaviour is the
// thing an invariant constrains. Structs need one once they hold anything a
// caller cannot see: an unexported field, or an embedded type whose state
// travels with them. A struct whose fields are all exported is pure data; there
// is nothing hidden to promise.
func typeNeedsInvariant(ts *ast.TypeSpec) bool {
	switch t := ts.Type.(type) {
	case *ast.InterfaceType:
		return true
	case *ast.StructType:
		if t.Fields == nil {
			return false
		}
		for _, fld := range t.Fields.List {
			if len(fld.Names) == 0 {
				return true // embedded
			}
			for _, name := range fld.Names {
				if !name.IsExported() {
					return true
				}
			}
		}
		return false
	}
	return false
}

func commentText(cg *ast.CommentGroup) string {
	if cg == nil {
		return ""
	}
	return cg.Text()
}
