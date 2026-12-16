// Command glimmerize lifts a widget's hand-written Go composition into a
// designer-owned .glimmer.go Build() method, and rewrites the source methods
// that built the tree to bind by id instead. It is the migration tool for
// widgets that (as model-generated code often does) compose their child tree
// imperatively in Go rather than declaring it in a .glimmer.go — the split the
// designer, gowrite/goread, and the data-binding wizard all assume.
//
// It stands on the existing round-trip: the extracted composition is assembled
// into a synthetic Build(), parsed with goread (which recovers every widget and
// its props from the construction literals — no reflection), and re-emitted with
// gowrite. glimmerize's own work is (1) finding the composition statements and
// normalizing them into a form goread accepts (inline helper locals; rewrite
// field-stored widgets to locals; unify the receiver), and (2) rewriting each
// composition method to look its widgets up by id and keep only the behaviour.
//
// Scope: it lifts the straightforward composition idiom — `v := pkg.NewX(id,…)`
// / `recv.field = pkg.NewX(id,…)`, `v.SetXxx(…)`, `parent.AddChild(child)` — and
// keeps everything else (Subscribe*, control flow, data calls) as behaviour. A
// method whose composition is entangled with control flow is lifted but its
// rewrite is flagged for review rather than silently transformed.
//
// Output goes to -out (a scratch dir) by default; it never overwrites the real
// files unless -w is given.
//
// --check verifies an EXISTING .glimmer.go instead of lifting: it runs the
// designer-open parse, the save round-trip, the would-be-lost-on-save
// comparison, and the wire-coverage check, reporting findings without writing
// anything. It answers "is this file still honest?" after hand edits.
//
// Self-composing widgets: when the constructor (New<Type>) calls a plain-.go
// method that both builds the tree and runs behaviour (AuthPage.build),
// glimmerize lifts the tree into the .glimmer.go Build(), moves
// the leftover behaviour into a wire method, and rewrites the constructor to
// call Build() then that wire method. (A method a Wire()-style dispatcher calls
// — not the constructor — stays a normal behaviour method; that's the Assistant
// case.)
//
// What it refuses (cleanly, rather than emitting broken output):
//   - Dynamic composition — a method that builds widgets with computed ids
//     (a data-driven rebuild loop, e.g. `ID()+"-pill-"+strconv.Itoa(idx)`).
//     There is no static tree to declare; reported as "no composition methods".
package main

import (
	"bytes"
	"flag"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/app/sourcetrip"
	// Blank import so pages' init registers cross-page constructors
	// (NewThemePage inside project_dialog's Build, etc.) — without it the
	// check flags what the designer resolves fine.
	_ "example.com/garnish/pages"
	"golang.org/x/tools/go/ast/astutil"
	"golang.org/x/tools/imports"
)

func main() {
	dir := flag.String("dir", "", "package directory containing the widget (e.g. ../garnish/pages)")
	typeName := flag.String("type", "", "widget receiver type (e.g. Assistant)")
	out := flag.String("out", "", "output directory for the rewritten files (default: <dir>/glimmerize-out)")
	write := flag.Bool("w", false, "write in place instead of -out (DANGEROUS; off by default)")
	check := flag.Bool("check", false, "verify the existing .glimmer.go instead of lifting: designer-open parse, save round-trip, would-be-lost statements, wire coverage; never writes")
	debug := flag.Bool("debug", false, "print the synthesized Build's field-local renames to stderr")
	flag.Parse()
	if *dir == "" || *typeName == "" {
		fatal("usage: glimmerize -dir <pkgdir> -type <Type> [-out dir | -w] | glimmerize --check -dir <pkgdir> -type <Type>")
	}
	g, err := newLifter(*dir, *typeName)
	if err != nil {
		fatal("%v", err)
	}
	g.debug = *debug
	if *check {
		if findings := g.check(); len(findings) > 0 {
			for _, f := range findings {
				fmt.Printf("  ⚠ %s\n", f)
			}
			fatal("%d finding(s) in %s's .glimmer.go", len(findings), *typeName)
		}
		fmt.Printf("ok  %s's .glimmer.go opens, round-trips, and is fully wired\n", *typeName)
		return
	}
	if err := g.run(*out, *write); err != nil {
		fatal("%v", err)
	}
}

// lifter holds the parsed package and the catalog.
type lifter struct {
	dir      string
	typeName string
	recvVar  string // the receiver var glimmerize uses in the emitted Build
	fset     *token.FileSet
	files    map[string]*ast.File // path -> AST
	reg      *catalog.Registry
	pkg      string
	resolved map[string]string // widget id -> canonical type goread resolved (NewTable -> "Tree")
	debug    bool              // print the synthesized Build's field-local renames to stderr (-debug)
}

func newLifter(dir, typeName string) (*lifter, error) {
	fset := token.NewFileSet()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	files := map[string]*ast.File{}
	pkg := ""
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		p := filepath.Join(dir, e.Name())
		src, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		f, err := parser.ParseFile(fset, p, src, parser.ParseComments)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", p, err)
		}
		files[p] = f
		pkg = f.Name.Name
	}
	// Project-widget constructors (NewThemePage inside project_dialog's
	// Build, etc.) resolve through the generated dispatch table, exactly as
	// the designer does — a bare catalog would flag every composite page.
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	return &lifter{
		dir: dir, typeName: typeName, recvVar: models.ReceiverVarName(typeName),
		fset: fset, files: files, reg: reg, pkg: pkg,
	}, nil
}

// compMethod is a method that builds part of the tree.
type compMethod struct {
	path    string
	decl    *ast.FuncDecl
	recv    string              // its receiver var name
	comp    []ast.Stmt          // composition statements, in order
	behav   []ast.Stmt          // behaviour statements, in order
	fields  []fieldW            // field-stored widgets it constructed
	helpers map[string]ast.Expr // non-widget locals feeding composition (inlined)
	hasCtrl bool                // composition entangled with control flow (flag rewrite)
	isCtor  bool                // the composition lives in New<Type> itself (per-use composite)
	demoted []ast.Stmt          // comp statements the round-trip dropped; re-run after the binds
	order   token.Pos           // source position, for ordering methods
}

type fieldW struct {
	field string // recv.<field>
	local string // normalized local var
	id    string
	typ   string // qualified, e.g. *inputs.TextInput
}

// relocation is the plan for a self-composing widget: the constructor calls a
// plain-.go method that built the whole tree (AuthPage.build).
// The tree lifts into the .glimmer.go Build(); the entry method's leftover
// behaviour moves to a wire method the rewritten constructor calls after Build().
type relocation struct {
	entryName string        // comp method the constructor calls ("Build" or "build")
	entryPath string        // file the entry method lives in
	wireName  string        // behaviour method name (entryName reused; fresh if entry is "Build")
	ctorPath  string        // file New<Type> lives in
	ctorDecl  *ast.FuncDecl // the constructor
}

// touches reports whether path holds the entry method or the constructor, so the
// rewrite visits it even when fileHasCompMethod (which skips Build) would not.
func (r *relocation) touches(path string) bool {
	return r != nil && (path == r.entryPath || path == r.ctorPath)
}

func (g *lifter) constructor() (*ast.FuncDecl, string) {
	name := "New" + g.typeName
	for path, f := range g.files {
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && fd.Recv == nil && fd.Name.Name == name {
				return fd, path
			}
		}
	}
	return nil, ""
}

// planRelocation returns a relocation when New<Type> calls a plain-.go
// composition method (the tree-building entry point), or nil when the tree
// already lives in a .glimmer.go Build the constructor calls (Assistant).
func (g *lifter) planRelocation(methods []compMethod) *relocation {
	ctor, ctorPath := g.constructor()
	if ctor == nil {
		return nil
	}
	comp := map[string]string{} // lifted comp method name -> its file
	for _, m := range methods {
		comp[m.decl.Name.Name] = m.path
	}
	entryName, entryPath := "", ""
	ast.Inspect(ctor.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if _, ok := sel.X.(*ast.Ident); !ok {
			return true
		}
		if p, ok := comp[sel.Sel.Name]; ok {
			entryName, entryPath = sel.Sel.Name, p
		}
		return true
	})
	if entryName == "" || strings.HasSuffix(entryPath, ".glimmer.go") {
		return nil
	}
	wireName := entryName
	if wireName == "Build" {
		wireName = g.freeMethodName("wire", "populate", "wireTree", "buildBehaviour")
	}
	return &relocation{entryName: entryName, entryPath: entryPath, wireName: wireName, ctorPath: ctorPath, ctorDecl: ctor}
}

// freeMethodName returns the first candidate that isn't already a method of the
// target type.
func (g *lifter) freeMethodName(candidates ...string) string {
	taken := map[string]bool{}
	for _, f := range g.files {
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && g.recvType(fd) == g.typeName {
				taken[fd.Name.Name] = true
			}
		}
	}
	for _, c := range candidates {
		if !taken[c] {
			return c
		}
	}
	return candidates[len(candidates)-1] + "X"
}

func (g *lifter) methodByName(methods []compMethod, name string) (compMethod, bool) {
	for _, m := range methods {
		if m.decl.Name.Name == name {
			return m, true
		}
	}
	return compMethod{}, false
}

func (g *lifter) run(outDir string, write bool) error {
	methods := g.collectMethods()
	if len(methods) == 0 {
		return fmt.Errorf("no composition methods found for type %s", g.typeName)
	}

	// Self-composing widget: the constructor calls a plain-.go composition method
	// that built the whole tree (AuthPage.build). Lifting the
	// tree into the .glimmer.go Build() would otherwise either duplicate Build()
	// or strand the tree uncreated, so the entry method's leftover behaviour
	// moves to a wire method the rewritten constructor calls right after Build().
	// (A method a Wire()-style dispatcher calls — not the constructor — stays a
	// normal behaviour method; that's the Assistant case, reloc == nil.)
	reloc := g.planRelocation(methods)

	// Build first (it seeds the root layout), then the rest in source order.
	sort.Slice(methods, func(i, j int) bool {
		bi, bj := methods[i].decl.Name.Name == "Build", methods[j].decl.Name.Name == "Build"
		if bi != bj {
			return bi
		}
		return methods[i].order < methods[j].order
	})

	synth, err := g.synthBuild(methods)
	if err != nil {
		return fmt.Errorf("assembling synthetic Build: %w", err)
	}
	// Parse against the SAME canonical path gowrite writes to, so goread derives
	// the receiver type from the same filename (snake_case — the convention
	// DeriveReceiverTypeName reverses). Deriving from a one-token lowercased name
	// would look for "Authpage" and never match "AuthPage".
	glimPath := g.findGlimmerPath()
	doc, err := goread.ParseSource(glimPath, []byte(synth), g.reg)
	if err != nil {
		return fmt.Errorf("goread could not parse the lifted Build (a composition form is unsupported):\n%w\n---\n%s", err, synth)
	}
	// goread may normalize a constructor to a different canonical type (NewTable
	// -> Tree + Variant TreeTable); the FindByID rebinds must assert the RESOLVED
	// type, not the constructor name, or they fail to compile / panic at runtime.
	g.resolved = map[string]string{}
	var walk func(n *models.NodeJSON)
	walk = func(n *models.NodeJSON) {
		g.resolved[n.ID] = n.Type
		for i := range n.Children {
			walk(&n.Children[i])
		}
	}
	walk(&doc.Root)

	// Emit the canonical .glimmer.go via gowrite, splicing into the existing one.
	newGlimmer, err := gowrite.Build(glimPath, doc, g.reg, g.pkg)
	if err != nil {
		return fmt.Errorf("gowrite: %w", err)
	}

	// Verify the lift: any composition statement whose effect did NOT survive
	// the goread→gowrite round-trip (a setter goread has no prop for — SetFlat,
	// an icon passed as a theme constant, …) is DEMOTED back to behaviour so the
	// rewritten .go still runs it. Silent prop loss is the one failure mode a
	// migration tool must not have.
	demoted := g.demoteLost(methods, newGlimmer)
	for _, d := range demoted {
		fmt.Printf("  ⚠ kept in .go (does not round-trip): %s\n", d)
	}

	if outDir == "" {
		outDir = filepath.Join(g.dir, "glimmerize-out")
	}
	if !write {
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return err
		}
	}

	// Rewrite each composition method's source in its owning file.
	rewritten := map[string][]byte{}
	for path, f := range g.files {
		if !g.fileHasCompMethod(path, methods) && !reloc.touches(path) {
			continue
		}
		src, err := g.rewriteFile(path, f, methods, reloc)
		if err != nil {
			return err
		}
		rewritten[path] = src
	}

	// Report + write.
	fmt.Printf("glimmerize %s (%s)\n", g.typeName, g.dir)
	fmt.Printf("  lifted %d composition method(s): %s\n", len(methods), methodNames(methods))
	dumpTree(&doc.Root, 1)
	if reloc != nil {
		fmt.Printf("  relocated %s.%s()'s behaviour to %s() (constructor now calls Build() then %s())\n",
			g.typeName, reloc.entryName, reloc.wireName, reloc.wireName)
	}
	for _, m := range methods {
		if m.hasCtrl {
			fmt.Printf("  ⚠ %s: composition entangled with control flow — review its rewritten body\n", m.decl.Name.Name)
		}
	}

	target := func(orig string) string {
		if write {
			return orig
		}
		return filepath.Join(outDir, filepath.Base(orig))
	}
	if err := writeOut(target(glimPath), newGlimmer); err != nil {
		return err
	}
	fmt.Printf("  wrote %s\n", target(glimPath))
	for path, src := range rewritten {
		if err := writeOut(target(path), src); err != nil {
			return err
		}
		fmt.Printf("  wrote %s\n", target(path))
	}
	return nil
}

// check verifies an existing .glimmer.go without writing anything:
// designer-open parse, save round-trip, would-be-lost statements, and wire
// coverage. It returns each finding as a human-readable line; empty means
// the file opens, round-trips, and is fully wired.
func (g *lifter) check() []string {
	var findings []string
	glimPath := g.findGlimmerPath()
	src, err := os.ReadFile(glimPath)
	if err != nil {
		return []string{fmt.Sprintf("no %s.glimmer.go for type %s; run without --check to lift it", snakeCase(g.typeName), g.typeName)}
	}
	// 1. Designer-open parity: the exact parse the designer runs.
	doc, err := goread.ParseSource(glimPath, src, g.reg)
	if err != nil {
		return []string{fmt.Sprintf("designer open fails: %v", err)}
	}
	// 2. Save stability: emit, then re-parse the emission.
	out, err := gowrite.Build(glimPath, doc, g.reg, g.pkg)
	if err != nil {
		return []string{fmt.Sprintf("save emit fails: %v", err)}
	}
	if _, err := goread.ParseSource(glimPath, out, g.reg); err != nil {
		findings = append(findings, fmt.Sprintf("emitted source does not re-parse (save would corrupt): %v", err))
	}
	// 3. Would-be-lost statements: reuse the lift's own comparison by
	// presenting the current Build body as the composition to verify.
	build := g.checkBuildDecl(glimPath)
	if build == nil {
		findings = append(findings, "no func (recv *<Type>) Build() at file scope")
		return findings
	}
	recv := build.Recv.List[0].Names[0].Name
	m := compMethod{decl: build, recv: recv, comp: build.Body.List}
	for _, lost := range g.demoteLost([]compMethod{m}, out) {
		findings = append(findings, fmt.Sprintf("lost on designer save (move to wire()/Go): %s", lost))
	}
	// 4. Wire coverage: Build-declared ids resolved via FindByID in Go.
	declared := map[string]bool{}
	for _, st := range build.Body.List {
		as, ok := st.(*ast.AssignStmt)
		if !ok || len(as.Lhs) != 1 || len(as.Rhs) != 1 {
			continue
		}
		ce, ok := as.Rhs[0].(*ast.CallExpr)
		if !ok {
			continue
		}
		if id, ok := ctorID(ce); ok {
			declared[checkCanonID(id)] = true
		}
	}
	rebound := map[string]bool{}
	for path, f := range g.files {
		if strings.HasSuffix(path, ".glimmer.go") || strings.HasSuffix(path, "_test.go") {
			continue
		}
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil || g.recvType(fd) != g.typeName {
				continue
			}
			recv := fd.Recv.List[0].Names[0].Name
			ast.Inspect(fd.Body, func(x ast.Node) bool {
				as, ok := x.(*ast.AssignStmt)
				if !ok || len(as.Lhs) != 1 || len(as.Rhs) != 1 {
					return true
				}
				dest, ok := as.Lhs[0].(*ast.SelectorExpr)
				if !ok {
					return true
				}
				if base, ok := dest.X.(*ast.Ident); !ok || base.Name != recv {
					return true
				}
				rhs := as.Rhs[0]
				if ta, ok := rhs.(*ast.TypeAssertExpr); ok {
					rhs = ta.X
				}
				ce, ok := rhs.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := ce.Fun.(*ast.SelectorExpr)
				if !ok || sel.Sel.Name != "FindByID" || len(ce.Args) != 2 {
					return true
				}
				// The lookup must run against the receiver's own subtree;
				// any other first arg is a different widget's business.
				host, ok := ce.Args[0].(*ast.Ident)
				if !ok || host.Name != recv {
					return true
				}
				if sfx, ok := checkIDSuffix(ce.Args[1]); ok {
					rebound[sfx] = true
				}
				return true
			})
		}
	}
	for id := range rebound {
		if !declared[id] {
			findings = append(findings, fmt.Sprintf("wire resolves %q with no Build declaration (stale rebind — panics at runtime)", id))
		}
	}
	return findings
}

// checkBuildDecl finds the .glimmer.go Build method for the lifter's type.
func (g *lifter) checkBuildDecl(glimPath string) *ast.FuncDecl {
	f, ok := g.files[glimPath]
	if !ok {
		return nil
	}
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Recv == nil || fd.Name.Name != "Build" || fd.Body == nil {
			continue
		}
		if g.recvType(fd) == g.typeName {
			return fd
		}
	}
	return nil
}

// checkCanonID normalizes a ctorID result for comparison: IDPrefix ids keep
// their placeholder, literal ids compare literally.
func checkCanonID(id string) string {
	return id
}

// checkIDSuffix extracts an id suffix in canonical form: a string literal
// stands alone, while an id-prefix concatenation (ident or recv.ID() plus
// literal) resolves to the IDPrefix placeholder — mirroring ctorID.
func checkIDSuffix(e ast.Expr) (string, bool) {
	if lit, ok := e.(*ast.BasicLit); ok {
		s, err := strconv.Unquote(lit.Value)
		if err != nil {
			return "", false
		}
		return s, true
	}
	if be, ok := e.(*ast.BinaryExpr); ok && be.Op == token.ADD {
		lit, ok := be.Y.(*ast.BasicLit)
		if !ok {
			return "", false
		}
		suffix, err := strconv.Unquote(lit.Value)
		if err != nil {
			return "", false
		}
		return sourcetrip.IDPrefix + suffix, true
	}
	return "", false
}

// collectMethods walks every method of the target type and splits the
// composition-bearing ones into comp/behaviour statements.
func (g *lifter) collectMethods() []compMethod {
	var out []compMethod
	for path, f := range g.files {
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			var m compMethod
			switch {
			case fd.Recv != nil && g.recvType(fd) == g.typeName:
				m = g.classify(path, fd, fd.Recv.List[0].Names[0].Name)
			case fd.Recv == nil && g.isCtor(fd):
				// A per-use composite (NewColorPair(id, …)) composes its fixed
				// tree inside the constructor; classify it with the ctor's local
				// (`c := &ColorPair{…}`) standing in for the receiver.
				local, ok := ctorLocal(fd, g.typeName)
				if !ok {
					continue
				}
				m = g.classify(path, fd, local)
				m.isCtor = true
			default:
				continue
			}
			if len(m.comp) == 0 {
				continue
			}
			out = append(out, m)
		}
	}
	return out
}

// isCtor reports whether fd is this type's constructor: a receiver-less func
// named New<Type> / new<Type> returning *<Type>.
func (g *lifter) isCtor(fd *ast.FuncDecl) bool {
	n := fd.Name.Name
	if n != "New"+g.typeName && n != "new"+strings.ToUpper(g.typeName[:1])+g.typeName[1:] && n != "new"+g.typeName {
		return false
	}
	return fd.Type.Results != nil && len(fd.Type.Results.List) == 1
}

// ctorLocal finds the constructor's own instance local: the var assigned from
// `&<Type>{…}` (`c := &ColorPair{…}`).
func ctorLocal(fd *ast.FuncDecl, typeName string) (string, bool) {
	for _, st := range fd.Body.List {
		as, ok := st.(*ast.AssignStmt)
		if !ok || len(as.Lhs) != 1 || len(as.Rhs) != 1 {
			continue
		}
		un, ok := as.Rhs[0].(*ast.UnaryExpr)
		if !ok || un.Op != token.AND {
			continue
		}
		cl, ok := un.X.(*ast.CompositeLit)
		if !ok {
			continue
		}
		if id, ok := cl.Type.(*ast.Ident); ok && id.Name == typeName {
			if lhs, ok := as.Lhs[0].(*ast.Ident); ok {
				return lhs.Name, true
			}
		}
	}
	return "", false
}

// classify splits a method's statements into composition vs behaviour, aware of
// which widgets are actually BUILT in the method (so a Set*/AddChild on a mere
// parameter — e.g. wireSession's chat — is not mistaken for composition).
func (g *lifter) classify(path string, fd *ast.FuncDecl, recv string) compMethod {
	m := compMethod{path: path, decl: fd, recv: recv, helpers: map[string]ast.Expr{}, order: fd.Pos()}

	// Pass 1: widgets built here (local var or receiver field ← constructor).
	built := map[string]bool{}
	builtField := map[string]bool{}
	for _, st := range fd.Body.List {
		as, ok := st.(*ast.AssignStmt)
		if !ok || len(as.Rhs) != 1 || len(as.Lhs) != 1 {
			continue
		}
		typ, pkg, ok := g.widgetCtor(as.Rhs[0])
		if !ok {
			continue
		}
		id, _ := ctorID(as.Rhs[0])
		switch lhs := as.Lhs[0].(type) {
		case *ast.Ident:
			built[lhs.Name] = true
		case *ast.SelectorExpr:
			if x, ok := lhs.X.(*ast.Ident); ok && x.Name == recv && id != "" {
				builtField[lhs.Sel.Name] = true
				m.fields = append(m.fields, fieldW{field: lhs.Sel.Name, local: localFor(lhs.Sel.Name), id: id, typ: "*" + pkg + "." + typ})
			}
		}
	}
	onBuilt := func(e ast.Expr) bool {
		switch x := e.(type) {
		case *ast.Ident:
			return built[x.Name] || x.Name == recv
		case *ast.SelectorExpr:
			if id, ok := x.X.(*ast.Ident); ok && id.Name == recv {
				return builtField[x.Sel.Name]
			}
		}
		return false
	}
	// argsStatic reports whether every argument is a literal, a theme/token
	// expression, or another built widget — i.e. something a .glimmer.go can
	// state. An arg that reads a receiver field the .glimmer.go can't see
	// (c.SetMinSize(c.w, c.h) in a constructor) keeps the call as behaviour.
	argsStatic := func(args []ast.Expr) bool {
		for _, a := range args {
			static := true
			ast.Inspect(a, func(n ast.Node) bool {
				if sel, ok := n.(*ast.SelectorExpr); ok {
					if x, ok := sel.X.(*ast.Ident); ok && x.Name == recv && !builtField[sel.Sel.Name] {
						static = false
						return false
					}
				}
				return true
			})
			if !static {
				return false
			}
		}
		return true
	}
	isComp := func(st ast.Stmt) bool {
		switch s := st.(type) {
		case *ast.AssignStmt:
			if len(s.Rhs) == 1 {
				if _, _, ok := g.widgetCtor(s.Rhs[0]); ok {
					return true
				}
			}
		case *ast.ExprStmt:
			if call, ok := s.X.(*ast.CallExpr); ok {
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
					n := sel.Sel.Name
					if n == "AddChild" && onBuilt(sel.X) {
						return true
					}
					// SetSelf is constructor scaffolding, and SetVisible does not
					// round-trip through goread (visibility isn't a persisted prop) —
					// both stay behaviour so neither is lost in the lift.
					if n == "SetSelf" || n == "SetVisible" {
						return false
					}
					if strings.HasPrefix(n, "Set") && !strings.HasPrefix(n, "SetOn") && onBuilt(sel.X) && argsStatic(call.Args) {
						return true
					}
				}
			}
		}
		return false
	}

	// Pass 2: split.
	for _, st := range fd.Body.List {
		if isComp(st) {
			m.comp = append(m.comp, st)
		} else {
			m.behav = append(m.behav, st)
		}
	}

	// A composition method must attach a built widget to the receiver's tree;
	// otherwise it's not building the tree at all (drop it).
	attaches := false
	for _, st := range m.comp {
		if es, ok := st.(*ast.ExprStmt); ok {
			if call, ok := es.X.(*ast.CallExpr); ok {
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "AddChild" {
					attaches = true
				}
			}
		}
	}
	if !attaches {
		return compMethod{path: path, decl: fd, recv: recv, helpers: map[string]ast.Expr{}, order: fd.Pos()}
	}

	// A static Build needs every widget to carry a LITERAL id. A method that
	// constructs widgets with computed ids (`ID()+"-pill-"+strconv.Itoa(idx)`)
	// is dynamic, per-item composition — a data-driven rebuild loop, not a
	// declared tree — and cannot be lifted. Refuse it wholesale rather than
	// emit a Build referencing loop-local vars that don't exist at file scope.
	for _, st := range m.comp {
		as, ok := st.(*ast.AssignStmt)
		if !ok || len(as.Rhs) != 1 {
			continue
		}
		if _, _, isW := g.widgetCtor(as.Rhs[0]); !isW {
			continue
		}
		if _, litID := ctorID(as.Rhs[0]); !litID {
			return compMethod{path: path, decl: fd, recv: recv, helpers: map[string]ast.Expr{}, order: fd.Pos()}
		}
	}

	// Helper locals (`id := nonWidgetExpr`) referenced by composition are
	// inlined into the Build and pulled out of behaviour.
	compRefs := idsUsed(m.comp)
	var keptBehav []ast.Stmt
	for _, st := range m.behav {
		if as, ok := st.(*ast.AssignStmt); ok && as.Tok == token.DEFINE && len(as.Lhs) == 1 && len(as.Rhs) == 1 {
			// The receiver's own instance init (`c := &ColorPair{…}` in a
			// constructor) is never a helper — it must stay in the ctor as-is.
			if id, ok := as.Lhs[0].(*ast.Ident); ok && compRefs[id.Name] && id.Name != recv {
				if _, _, isW := g.widgetCtor(as.Rhs[0]); !isW {
					m.helpers[id.Name] = as.Rhs[0]
					continue // drop the helper assign from behaviour
				}
			}
		}
		keptBehav = append(keptBehav, st)
	}
	m.behav = keptBehav

	// Control-flow entangled with composition → flag the rewrite for review.
	for _, st := range fd.Body.List {
		if hasControlFlow(st) {
			m.hasCtrl = true
			break
		}
	}
	return m
}

// idsUsed returns the set of identifier names referenced anywhere in stmts.
func idsUsed(stmts []ast.Stmt) map[string]bool {
	out := map[string]bool{}
	for _, st := range stmts {
		ast.Inspect(st, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok {
				out[id.Name] = true
			}
			return true
		})
	}
	return out
}

// widgetCtor returns (TypeName, pkgName, true) if e is pkg.New<Type>(...) with
// Type a catalog widget.
func (g *lifter) widgetCtor(e ast.Expr) (string, string, bool) {
	call, ok := e.(*ast.CallExpr)
	if !ok {
		return "", "", false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || !strings.HasPrefix(sel.Sel.Name, "New") {
		return "", "", false
	}
	pkg, ok := sel.X.(*ast.Ident)
	if !ok {
		return "", "", false
	}
	typ := strings.TrimPrefix(sel.Sel.Name, "New")
	if g.reg.Get(typ) == nil {
		return "", "", false
	}
	return typ, pkg.Name, true
}

// ---- synthetic Build assembly ----

func (g *lifter) synthBuild(methods []compMethod) (string, error) {
	// Gather field-local renames across all methods.
	fieldLocal := map[string]string{} // field name -> local
	for _, m := range methods {
		for _, fw := range m.fields {
			fieldLocal[fw.field] = fw.local
		}
	}
	if g.debug {
		fmt.Fprintf(os.Stderr, "DEBUG fieldLocal=%v\n", fieldLocal)
	}
	var body []ast.Stmt
	for _, m := range methods {
		for _, st := range m.comp {
			ns := g.normalizeStmt(st, m.recv, fieldLocal, m.helpers)
			clearPos(ns) // stale positions on mutated nodes make the printer break selectors across lines
			body = append(body, ns)
		}
	}
	// Print as a Build method.
	var buf bytes.Buffer
	buf.WriteString("package " + g.pkg + "\n\n")
	buf.WriteString(g.importBlock())
	fmt.Fprintf(&buf, "func (%s *%s) Build() {\n", g.recvVar, g.typeName)
	pcfg := &printer.Config{Mode: printer.UseSpaces | printer.TabIndent, Tabwidth: 8}
	for _, st := range body {
		buf.WriteString("\t")
		if err := pcfg.Fprint(&buf, g.fset, st); err != nil {
			return "", err
		}
		buf.WriteString("\n")
	}
	buf.WriteString("}\n")
	formatted, err := format.Source(buf.Bytes())
	if err != nil {
		fmt.Fprintf(os.Stderr, "glimmerize: format.Source failed (%v); using raw print\n", err)
		return buf.String(), nil // return unformatted; goread only needs parse
	}
	return string(formatted), nil
}

// normalizeStmt clones st and rewrites: methodRecv->g.recvVar, recv.field->local,
// helper idents->their expr.
func (g *lifter) normalizeStmt(st ast.Stmt, methodRecv string, fieldLocal map[string]string, helpers map[string]ast.Expr) ast.Stmt {
	// Pre-order: rewrite recv.field selectors BEFORE their child recv ident is
	// visited (else the recv rename would break the field-selector match).
	out := astutil.Apply(st, func(c *astutil.Cursor) bool {
		switch n := c.Node().(type) {
		case *ast.SelectorExpr:
			// recv.field -> local
			if x, ok := n.X.(*ast.Ident); ok && x.Name == methodRecv {
				if local, ok := fieldLocal[n.Sel.Name]; ok {
					c.Replace(ast.NewIdent(local))
					return false
				}
			}
		case *ast.Ident:
			if n.Name == methodRecv && methodRecv != g.recvVar {
				c.Replace(ast.NewIdent(g.recvVar))
				return false
			}
			if expr, ok := helpers[n.Name]; ok {
				c.Replace(expr)
				return false
			}
		}
		return true
	}, nil)
	// Convert a field-assign `recv.field = ctor` to `local := ctor`.
	if as, ok := out.(*ast.AssignStmt); ok && len(as.Lhs) == 1 {
		if id, ok := as.Lhs[0].(*ast.Ident); ok {
			_ = id // already a local (field was rewritten to ident above)
			as.Tok = token.DEFINE
		}
	}
	return out.(ast.Stmt)
}

func (g *lifter) importBlock() string {
	// A superset is fine; goread ignores imports it doesn't need and format
	// trims. Pull the union of import specs from the source files.
	seen := map[string]bool{}
	var b strings.Builder
	b.WriteString("import (\n")
	for _, f := range g.files {
		for _, imp := range f.Imports {
			p := imp.Path.Value
			if strings.Contains(p, "github.com/ricochet2200/glimmer/") && !seen[p] {
				seen[p] = true
				b.WriteString("\t" + p + "\n")
			}
		}
	}
	b.WriteString(")\n\n")
	return b.String()
}

// ---- source rewrite (Phase B) ----

func (g *lifter) rewriteFile(path string, f *ast.File, methods []compMethod, reloc *relocation) ([]byte, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	// Splice bottom-up to keep byte offsets valid.
	type span struct {
		start, end int
		text       string
	}
	var spans []span

	// (1) Non-Build composition methods → FindByID + behaviour, body-spliced in
	// place. Build is replaced by gowrite in the .glimmer.go, never rewritten
	// here — unless it's the relocation entry, handled by (2).
	for _, m := range methods {
		if m.path != path || m.decl.Name.Name == "Build" {
			continue
		}
		spans = append(spans, span{
			start: g.fset.Position(m.decl.Body.Lbrace).Offset,
			end:   g.fset.Position(m.decl.Body.Rbrace).Offset + 1,
			text:  g.rewriteMethodBody(m),
		})
	}

	// (2) Relocation: rename a hand-written Build to the wire method, and make
	// the constructor call Build() (the lifted tree) before the behaviour.
	if reloc != nil {
		if reloc.entryName == "Build" && reloc.entryPath == path {
			if m, ok := g.methodByName(methods, "Build"); ok {
				start := g.fset.Position(m.decl.Pos()).Offset
				if m.decl.Doc != nil {
					start = g.fset.Position(m.decl.Doc.Pos()).Offset
				}
				spans = append(spans, span{
					start: start,
					end:   g.fset.Position(m.decl.Body.Rbrace).Offset + 1,
					text:  g.wireMethodDecl(m, reloc.wireName),
				})
			}
		}
		if reloc.ctorPath == path {
			if s, e, recv, ok := ctorCallSpan(g.fset, reloc); ok {
				spans = append(spans, span{start: s, end: e,
					text: fmt.Sprintf("%s.Build()\n\t%s.%s()", recv, recv, reloc.wireName)})
			}
		}
	}

	if len(spans) == 0 {
		return src, nil
	}
	sort.Slice(spans, func(i, j int) bool { return spans[i].start > spans[j].start })
	out := append([]byte{}, src...)
	for _, s := range spans {
		out = append(out[:s.start], append([]byte(s.text), out[s.end:]...)...)
	}
	// goimports: the lifted composition took layout/theme/etc. with it, so the
	// rewritten source usually has imports to drop (and none to add).
	formatted, err := imports.Process(path, out, nil)
	if err != nil {
		return out, nil
	}
	return formatted, nil
}

// wireMethodDecl renders the full wire-method declaration that receives a
// relocated Build's behaviour.
func (g *lifter) wireMethodDecl(m compMethod, wireName string) string {
	doc := fmt.Sprintf(""+
		"// %s binds the widgets Build() declares and runs the behaviour lifted out\n"+
		"// of the original Build() (data population, subscriptions). New%s calls it\n"+
		"// right after Build().\n", wireName, g.typeName)
	return doc + fmt.Sprintf("func (%s *%s) %s() %s", m.recv, g.typeName, wireName, g.rewriteMethodBody(m))
}

// ctorCallSpan finds the constructor's call to the entry method
// (recv.entryName()) and returns its byte span plus the receiver var, so the
// call can be replaced with recv.Build(); recv.wire().
func ctorCallSpan(fset *token.FileSet, reloc *relocation) (start, end int, recv string, ok bool) {
	for _, st := range reloc.ctorDecl.Body.List {
		es, isES := st.(*ast.ExprStmt)
		if !isES {
			continue
		}
		call, isCall := es.X.(*ast.CallExpr)
		if !isCall {
			continue
		}
		sel, isSel := call.Fun.(*ast.SelectorExpr)
		if !isSel || sel.Sel.Name != reloc.entryName {
			continue
		}
		id, isID := sel.X.(*ast.Ident)
		if !isID {
			continue
		}
		return fset.Position(call.Pos()).Offset, fset.Position(call.End()).Offset, id.Name, true
	}
	return 0, 0, "", false
}

// requalify swaps the type in a qualified pointer type ("*inputs.Table") for the
// canonical type goread resolved for that id ("Tree"), keeping the package. The
// FindByID assertion must name the widget's real runtime type — a constructor
// whose name differs from its return type (NewTable -> *Tree) would otherwise
// emit an assertion that doesn't compile.
func (g *lifter) requalify(origQual, id string) string {
	rt, ok := g.resolved[id]
	if !ok || rt == "" {
		return origQual
	}
	if i := strings.LastIndex(origQual, "."); i >= 0 {
		return origQual[:i+1] + rt
	}
	return origQual
}

// rewriteMethodBody produces the FindByID + behaviour body for a comp method.
func (g *lifter) rewriteMethodBody(m compMethod) string {
	// Which widgets does the behaviour reference (by local var or field)?
	// Only a BARE identifier is a local-var reference; the Sel of `c.swatch`
	// is a field, not a local named swatch — counting it would emit a spurious
	// (unused, uncompilable) local bind next to the field bind.
	refs := map[string]bool{}
	for _, st := range m.behav {
		fieldSels := map[*ast.Ident]bool{}
		ast.Inspect(st, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok {
				fieldSels[sel.Sel] = true
				if x, ok := sel.X.(*ast.Ident); ok && x.Name == m.recv {
					refs["field:"+sel.Sel.Name] = true
				}
			}
			return true
		})
		ast.Inspect(st, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && !fieldSels[id] {
				refs[id.Name] = true
			}
			return true
		})
	}
	// Collect id + type for every widget this method constructed, and the
	// compensators for dynamic ctor args: an extra constructor argument that
	// isn't a literal (NewComboBox(id, operatorOptions) — a package var) can't
	// be stated in the .glimmer.go, so goread lifts it as empty and the rewrite
	// must restore it through the widget's setter or the control renders bare.
	type bind struct{ lhs, id, typ string }
	var binds []bind
	var compensators []string
	seen := map[string]bool{}
	forceBind := map[string]bool{}
	for _, st := range m.comp {
		as, ok := st.(*ast.AssignStmt)
		if !ok || len(as.Rhs) != 1 {
			continue
		}
		typ, pkg, ok := g.widgetCtor(as.Rhs[0])
		if !ok {
			continue
		}
		id, _ := ctorID(as.Rhs[0])
		if id == "" {
			continue
		}
		qual := g.requalify("*"+pkg+"."+typ, id)
		if lhs, ok := as.Lhs[0].(*ast.Ident); ok { // local widget referenced by behaviour
			if refs[lhs.Name] && !seen[lhs.Name] {
				binds = append(binds, bind{lhs.Name, id, qual})
				seen[lhs.Name] = true
			}
		}
		if setter, argSrc, ok := g.dynamicCtorArg(as.Rhs[0]); ok {
			var target string
			// A field-stored widget already gets a field rebind — hang the
			// setter on that instead of forcing a redundant local.
			for _, fw := range m.fields {
				if fw.id == id {
					target = m.recv + "." + fw.field
					break
				}
			}
			if target == "" {
				switch lhs := as.Lhs[0].(type) {
				case *ast.Ident:
					target = lhs.Name
					if !seen[lhs.Name] { // ensure a bind exists to hang the setter on
						binds = append(binds, bind{lhs.Name, id, qual})
						seen[lhs.Name] = true
						forceBind[lhs.Name] = true
					}
				case *ast.SelectorExpr:
					if x, ok := lhs.X.(*ast.Ident); ok && x.Name == m.recv {
						target = m.recv + "." + lhs.Sel.Name
					}
				}
			}
			if target != "" {
				compensators = append(compensators, target+"."+setter+"("+argSrc+")")
			}
		}
	}
	_ = forceBind
	var b strings.Builder
	b.WriteString("{\n")
	if m.hasCtrl {
		b.WriteString("\t// glimmerize: composition removed; control flow preserved — review (e.g. hide, don't skip, when a feature is unavailable).\n")
	}
	pcfg := &printer.Config{Mode: printer.UseSpaces | printer.TabIndent, Tabwidth: 8}
	printStmt := func(st ast.Stmt) {
		var sb bytes.Buffer
		_ = pcfg.Fprint(&sb, g.fset, st)
		b.WriteString("\t" + sb.String() + "\n")
	}
	binder := func() {
		// Re-bind field-stored widgets this method built — other methods read
		// the fields, so they must be populated even if this method's behaviour
		// doesn't reference them.
		for _, fw := range m.fields {
			fmt.Fprintf(&b, "\t%s.%s = core.FindByID(%s, %s).(%s)\n", m.recv, fw.field, m.recv, findByIDArg(m.recv, fw.id), g.requalify(fw.typ, fw.id))
		}
		for _, bd := range binds {
			fmt.Fprintf(&b, "\t%s := core.FindByID(%s, %s).(%s)\n", bd.lhs, m.recv, findByIDArg(m.recv, bd.id), bd.typ)
		}
	}
	emitCompensators := func() {
		if len(compensators) == 0 {
			return
		}
		b.WriteString("\t// glimmerize: dynamic constructor args restored via setters (not stateable in a .glimmer.go).\n")
		for _, c := range compensators {
			b.WriteString("\t" + c + "\n")
		}
	}
	behav := m.behav
	if m.isCtor {
		// Constructor: the instance init (`c := &T{…}`) and c.SetSelf(c) must run
		// first, then c.Build() creates the lifted tree, then the binds and the
		// rest of the behaviour. Emit up to and including SetSelf, then Build.
		cut := 0
		for i, st := range behav {
			if es, ok := st.(*ast.ExprStmt); ok {
				if call, ok := es.X.(*ast.CallExpr); ok {
					if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "SetSelf" {
						cut = i + 1
						break
					}
				}
			}
		}
		if cut == 0 { // no SetSelf: Build right after the instance init
			for i, st := range behav {
				if as, ok := st.(*ast.AssignStmt); ok {
					if lhs, ok := as.Lhs[0].(*ast.Ident); ok && lhs.Name == m.recv {
						cut = i + 1
						break
					}
				}
			}
		}
		for _, st := range behav[:cut] {
			printStmt(st)
		}
		fmt.Fprintf(&b, "\t%s.Build()\n", m.recv)
		behav = behav[cut:]
	}
	binder()
	emitCompensators()
	if len(m.demoted) > 0 {
		b.WriteString("\t// glimmerize: these setters don't round-trip through the .glimmer.go — kept here.\n")
		// The statements were normalized field→local for the synthetic Build;
		// back in the .go the widgets live on the receiver again, so rename
		// every field-local ident to its recv.<field> selector. (The demoted
		// ASTs are dead to every other consumer at this point — safe to mutate.)
		localField := map[string]string{}
		for _, fw := range m.fields {
			localField[fw.local] = fw.field
		}
		for _, st := range m.demoted {
			ns := astutil.Apply(st, func(c *astutil.Cursor) bool {
				if id, ok := c.Node().(*ast.Ident); ok {
					if f, isField := localField[id.Name]; isField {
						if _, parentIsSel := c.Parent().(*ast.SelectorExpr); !parentIsSel || c.Name() == "X" {
							c.Replace(&ast.SelectorExpr{X: ast.NewIdent(m.recv), Sel: ast.NewIdent(f)})
						}
					}
				}
				return true
			}, nil)
			printStmt(ns.(ast.Stmt))
		}
	}
	for _, st := range behav {
		printStmt(st)
	}
	b.WriteString("}")
	return b.String()
}

// ctorCompensators maps a constructor whose extra argument feeds mutable state
// to the setter that restores it: arg index -> setter name. Grown as lifts hit
// new constructors; a ctor absent here with a dynamic extra arg silently lifts
// empty, so prefer adding an entry over hand-fixing output.
var ctorCompensators = map[string]map[int]string{
	"NewComboBox": {1: "SetOptions"},
}

// dynamicCtorArg reports the compensating setter call for e (a widget ctor
// call) when one of its registered extra args is dynamic — anything but a
// basic literal or a composite literal of basic literals, both of which goread
// round-trips already.
func (g *lifter) dynamicCtorArg(e ast.Expr) (setter, argSrc string, ok bool) {
	call, isCall := e.(*ast.CallExpr)
	if !isCall {
		return "", "", false
	}
	sel, isSel := call.Fun.(*ast.SelectorExpr)
	if !isSel {
		return "", "", false
	}
	slots, has := ctorCompensators[sel.Sel.Name]
	if !has {
		return "", "", false
	}
	for idx, name := range slots {
		if idx >= len(call.Args) || staticCtorArg(call.Args[idx]) {
			continue
		}
		var sb bytes.Buffer
		_ = printer.Fprint(&sb, g.fset, call.Args[idx])
		return name, sb.String(), true
	}
	return "", "", false
}

func staticCtorArg(e ast.Expr) bool {
	switch v := e.(type) {
	case *ast.BasicLit:
		return true
	case *ast.CompositeLit:
		for _, el := range v.Elts {
			if _, ok := el.(*ast.BasicLit); !ok {
				return false
			}
		}
		return true
	}
	return false
}

// ---- helpers ----

func (g *lifter) recvType(fd *ast.FuncDecl) string {
	if fd.Recv == nil || len(fd.Recv.List) == 0 {
		return ""
	}
	switch t := fd.Recv.List[0].Type.(type) {
	case *ast.StarExpr:
		if id, ok := t.X.(*ast.Ident); ok {
			return id.Name
		}
	case *ast.Ident:
		return t.Name
	}
	return ""
}

func (g *lifter) findGlimmerPath() string {
	for p := range g.files {
		if strings.HasSuffix(p, ".glimmer.go") && strings.EqualFold(models.DeriveReceiverTypeName(p), g.typeName) {
			return p
		}
	}
	// A .glimmer.go named after its Go file rather than its type
	// (pages/shell_drawer.glimmer.go declaring drawerShell's Build) is found
	// by the Build method it declares. Plan 909's files are named that way,
	// and its tasks edited this tool to find them (2026-12-06).
	var paths []string
	for p := range g.files {
		if strings.HasSuffix(p, ".glimmer.go") {
			paths = append(paths, p)
		}
	}
	sort.Strings(paths)
	for _, p := range paths {
		if g.checkBuildDecl(p) != nil {
			return p
		}
	}
	return filepath.Join(g.dir, snakeCase(g.typeName)+".glimmer.go")
}

// snakeCase converts a CamelCase type name to the snake_case .glimmer.go stem
// the convention uses, chosen so DeriveReceiverTypeName reverses it exactly:
// "AuthPage" -> "auth_page" -> "AuthPage". An underscore precedes every
// interior uppercase rune; acronyms round-trip (uglily) but never mis-derive.
func snakeCase(typeName string) string {
	var b strings.Builder
	for i, r := range typeName {
		if i > 0 && r >= 'A' && r <= 'Z' {
			b.WriteByte('_')
		}
		if r >= 'A' && r <= 'Z' {
			r = r - 'A' + 'a'
		}
		b.WriteRune(r)
	}
	return b.String()
}

func (g *lifter) fileHasCompMethod(path string, methods []compMethod) bool {
	for _, m := range methods {
		if m.path == path && m.decl.Name.Name != "Build" {
			return true // Build-only files (the .glimmer.go) are handled by gowrite
		}
	}
	return false
}

func hasControlFlow(st ast.Stmt) bool {
	switch st.(type) {
	case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.ReturnStmt:
		return true
	}
	return false
}

// ctorID reads a constructor's id: a string literal, or the id-prefix form
// (`id+"-label"` / `recv.ID()+"-label"`) that a per-use composite's children
// carry, returned in the canonical "{ID}-label" shape goread stores (see
// sourcetrip.IDPrefix). An index-driven id (`+strconv.Itoa(i)`) is computed —
// there is no static tree — and stays unsupported.
func ctorID(e ast.Expr) (string, bool) {
	call, ok := e.(*ast.CallExpr)
	if !ok || len(call.Args) == 0 {
		return "", false
	}
	if lit, ok := call.Args[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
		s, err := strconv.Unquote(lit.Value)
		return s, err == nil
	}
	if be, ok := call.Args[0].(*ast.BinaryExpr); ok && be.Op == token.ADD {
		lit, ok := be.Y.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return "", false
		}
		suffix, err := strconv.Unquote(lit.Value)
		if err != nil {
			return "", false
		}
		switch x := be.X.(type) {
		case *ast.Ident:
			return sourcetrip.IDPrefix + suffix, true
		case *ast.CallExpr:
			if sel, ok := x.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "ID" && len(x.Args) == 0 {
				return sourcetrip.IDPrefix + suffix, true
			}
		}
	}
	return "", false
}

// findByIDArg renders the id argument of a FindByID rebind: a literal, or for
// an IDPrefix id the runtime concatenation recv.ID()+"-suffix".
func findByIDArg(recv, id string) string {
	if strings.HasPrefix(id, sourcetrip.IDPrefix) {
		return recv + ".ID()+" + strconv.Quote(strings.TrimPrefix(id, sourcetrip.IDPrefix))
	}
	return strconv.Quote(id)
}

func localFor(field string) string {
	// ticketTitle -> ticketTitle (already a valid local); ensure no clash later.
	return field
}

func methodNames(ms []compMethod) string {
	var n []string
	for _, m := range ms {
		n = append(n, m.decl.Name.Name)
	}
	return strings.Join(n, ", ")
}

func dumpTree(n *models.NodeJSON, d int) {
	fmt.Printf("  %*s%s#%s\n", d*2, "", n.Type, n.ID)
	for i := range n.Children {
		dumpTree(&n.Children[i], d+1)
	}
}

func writeOut(path string, b []byte) error {
	if dir := filepath.Dir(path); dir != "" {
		_ = os.MkdirAll(dir, 0o755)
	}
	return os.WriteFile(path, b, 0o644)
}

// clearPos zeroes every token.Pos in the subtree so go/printer emits it with
// default (compact) spacing instead of honouring stale positions carried over
// from the source AST after our identifier rewrites.
func clearPos(n ast.Node) {
	posType := reflect.TypeOf(token.NoPos)
	ast.Inspect(n, func(node ast.Node) bool {
		if node == nil {
			return false
		}
		v := reflect.ValueOf(node)
		if v.Kind() != reflect.Ptr || v.IsNil() {
			return true
		}
		v = v.Elem()
		if v.Kind() != reflect.Struct {
			return true
		}
		for i := 0; i < v.NumField(); i++ {
			f := v.Field(i)
			if f.Type() == posType && f.CanSet() {
				f.SetInt(0)
			}
		}
		return true
	})
}

func fatal(f string, a ...any) {
	fmt.Fprintf(os.Stderr, f+"\n", a...)
	os.Exit(1)
}

// setterAliases maps a source setter to the forms it legitimately becomes in
// the emitted .glimmer.go — its survival is checked under every alias.
var setterAliases = map[string][]string{
	"SetVariant": {"SetVariant", "ApplyVariant"}, // catalog.ApplyVariant(w, family, name)
}

// demoteLost verifies the lift against the emitted .glimmer.go: every
// composition SETTER statement (v.SetX(...) / recv.SetX(...)) must resurface in
// the emitted Build under its own name or a known alias — goread silently drops
// setters it has no prop mapping for (SetFlat, an icon passed as a theme
// constant), and a migration must not lose behaviour. A lost statement is moved
// back to the method's behaviour list, so the .go rewrite still runs it against
// the FindByID-bound widget. Returns human-readable descriptions of what was
// demoted.
func (g *lifter) demoteLost(methods []compMethod, emitted []byte) []string {
	fset := token.NewFileSet()
	ef, err := parser.ParseFile(fset, "emitted.glimmer.go", emitted, 0)
	if err != nil {
		return nil
	}
	// Map emitted local var -> widget id, and collect per-id surviving call
	// names. The Build receiver maps to the root sentinel "".
	var build *ast.FuncDecl
	for _, d := range ef.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok && fd.Name.Name == "Build" && fd.Recv != nil {
			build = fd
			break
		}
	}
	if build == nil {
		return nil
	}
	recvName := build.Recv.List[0].Names[0].Name
	varID := map[string]string{recvName: ""}
	survived := map[string]map[string]bool{} // id -> call names
	mark := func(id, name string) {
		if survived[id] == nil {
			survived[id] = map[string]bool{}
		}
		survived[id][name] = true
	}
	for _, st := range build.Body.List {
		if as, ok := st.(*ast.AssignStmt); ok && len(as.Lhs) == 1 && len(as.Rhs) == 1 {
			if call, ok := as.Rhs[0].(*ast.CallExpr); ok {
				if id, ok2 := ctorID(call); ok2 {
					if lhs, ok3 := as.Lhs[0].(*ast.Ident); ok3 {
						varID[lhs.Name] = id
					}
				}
			}
		}
		ast.Inspect(st, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if x, ok := sel.X.(*ast.Ident); ok {
				if id, known := varID[x.Name]; known {
					mark(id, sel.Sel.Name)
				}
				// catalog.ApplyVariant(w, family, name) — credit the widget arg.
				if sel.Sel.Name == "ApplyVariant" && len(call.Args) >= 1 {
					if w, ok := call.Args[0].(*ast.Ident); ok {
						if id, known := varID[w.Name]; known {
							mark(id, "ApplyVariant")
						}
					}
				}
			}
			return true
		})
	}

	var demotedDesc []string
	for mi := range methods {
		m := &methods[mi]
		// Var -> id inside THIS method's (normalized) composition.
		localID := map[string]string{m.recv: ""}
		for _, st := range m.comp {
			if as, ok := st.(*ast.AssignStmt); ok && len(as.Lhs) == 1 && len(as.Rhs) == 1 {
				if call, ok := as.Rhs[0].(*ast.CallExpr); ok {
					if id, ok2 := ctorID(call); ok2 {
						if lhs, ok3 := as.Lhs[0].(*ast.Ident); ok3 {
							localID[lhs.Name] = id
						}
					}
				}
			}
		}
		var kept []ast.Stmt
		for _, st := range m.comp {
			es, ok := st.(*ast.ExprStmt)
			if !ok {
				kept = append(kept, st)
				continue
			}
			call, ok := es.X.(*ast.CallExpr)
			if !ok {
				kept = append(kept, st)
				continue
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				kept = append(kept, st)
				continue
			}
			x, ok := sel.X.(*ast.Ident)
			if !ok || sel.Sel.Name == "AddChild" {
				kept = append(kept, st)
				continue
			}
			id, known := localID[x.Name]
			if !known {
				kept = append(kept, st)
				continue
			}
			names := setterAliases[sel.Sel.Name]
			if names == nil {
				names = []string{sel.Sel.Name}
			}
			found := false
			for _, n := range names {
				if survived[id][n] {
					found = true
					break
				}
			}
			if found {
				kept = append(kept, st)
				continue
			}
			// Lost in the round-trip — re-run after the FindByID binds (its
			// widget local only exists from the binds onward).
			m.demoted = append(m.demoted, st)
			var sb bytes.Buffer
			_ = printer.Fprint(&sb, fset, st)
			demotedDesc = append(demotedDesc, m.decl.Name.Name+": "+strings.Join(strings.Fields(sb.String()), " "))
		}
		m.comp = kept
	}
	return demotedDesc
}
