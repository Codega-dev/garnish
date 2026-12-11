package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/app/sourcetrip"
	"example.com/garnish/app/widgetschema"
	"github.com/ricochet2200/glimmer/theme"
)

// losses returns what gateCheck would report as lost content for a rewrite of
// path: the "Build statement lost" and "declaration lost" items, plus the
// lost Build comments the gate compares. onDisk is the file as written and
// canonical is the re-emit -w would write over it. An empty slice means the
// rewrite keeps everything the gate compares.
func losses(path string, onDisk, canonical []byte) ([]string, error) {
	want, err := normalizeSource(path, onDisk, nil)
	if err != nil {
		return nil, fmt.Errorf("normalize original: %w", err)
	}
	// The original's retired segmented widgets are ButtonGroups in the
	// re-emit; their member ids fold on that side too (see foldStmt).
	got, err := normalizeSource(path, canonical, want.segmented)
	if err != nil {
		return nil, fmt.Errorf("normalize re-emit: %w", err)
	}
	var out []string
	for _, m := range missingStmts(want.build, got.build) {
		out = append(out, "Build statement lost: "+m)
	}
	for _, m := range missing(want.decls, got.decls) {
		out = append(out, "declaration lost: "+m)
	}
	out = append(out, missingComments(want.comments, got.comments)...)
	return out, nil
}

// rewriteLosses parses path, re-emits it, and reports what the rewrite would
// delete. It is the --explain companion to losses: explainDrops answers "what
// did the parse skip", rewriteLosses answers "what would -w delete".
func rewriteLosses(path string, reg *catalog.Registry) ([]string, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	doc, err := goread.ParseSource(path, src, reg)
	if err != nil {
		return nil, fmt.Errorf("parse: %w", err)
	}
	// The writer refuses a value it cannot write instead of deleting its
	// statement; each such value is what a rewrite of this file would lose.
	if bad := gowrite.InvalidValues(reg, doc); len(bad) > 0 {
		return invalidValueLosses(bad), nil
	}
	canonical, err := gowrite.Build(path, doc, reg, gowrite.PackageNameFor(path))
	if err != nil {
		return nil, fmt.Errorf("re-emit: %w", err)
	}
	return losses(path, src, canonical)
}

// invalidValueLosses lists the statements a designer save refuses to write,
// one per invalid value, in the shape the save error names them.
func invalidValueLosses(bad []sourcetrip.InvalidValue) []string {
	out := make([]string, len(bad))
	for i, iv := range bad {
		out[i] = "Build statement refused: " + gowrite.DescribeInvalidValue(iv) + " (valid: " + iv.Want + ")"
	}
	return out
}

// normalized is a .glimmer.go file reduced to the facts the gate compares.
type normalized struct {
	// build is one entry per Build statement (more than one when a fold
	// splits a statement, none when it folds a statement away).
	build []buildStmt
	// decls is one string per emitter-owned top-level declaration.
	decls []string
	// comments is the authored Build comment texts in source order.
	comments []string
	// segmented holds the widget keys ($w{…}) the file declares in a retired
	// segmented form (see retiredSegmented).
	segmented map[string]bool
}

// buildStmt is one normalised Build statement. key is the form the gate
// compares, every allowed respelling folded (canonicalStmt, foldStmt); text is
// the statement the key came from as the file spells it, with locals mapped to
// widget ids, which is what a loss reports.
type buildStmt struct {
	key, text string
	// assign marks a plain field assignment (X.F = v), the only statement a
	// repeat of folds away (see dedupeAssigns).
	assign bool
}

// normalizeSource reduces a .glimmer.go file to its comparable facts: one
// buildStmt per Build statement and one string per emitter-owned top-level
// declaration, with the receiver and every Build local replaced by the widget
// id it names, plus the Build comment texts in source order
// (whitespace-normalised, without the emitter's own // Wires and // Data
// markers). members names widgets, besides the file's own retired segmented
// ones, whose AddButton member ids fold (the original's segmented widgets,
// when src is the re-emit).
func normalizeSource(path string, src []byte, members map[string]bool) (normalized, error) {
	var n normalized
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, src, parser.SkipObjectResolution|parser.ParseComments)
	if err != nil {
		return n, err
	}
	pkg := file.Name.Name
	for _, d := range file.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			if d.Name.Name == models.BuildMethodName && d.Recv != nil {
				n.build, n.segmented = normalizeBuild(fset, d, pkg, members)
				n.comments = buildCommentTexts(fset, file, d)
				continue
			}
			if d.Recv != nil && ownedMethod(d.Name.Name) {
				n.decls = append(n.decls, "func "+d.Name.Name+" "+printNode(fset, d.Body))
			}
		case *ast.GenDecl:
			if d.Tok == token.VAR && ownedVar(d) {
				n.decls = append(n.decls, printNode(fset, d))
			}
		}
	}
	return n, nil
}

// buildCommentTexts returns the comment texts inside fn's Build body in source
// order, whitespace-normalised, excluding the comments the emitter writes
// itself (// Wires, // Data) — the same exclusion the reader applies (see
// goread.isEmitterComment), so a re-emit is only expected to keep authored
// text.
func buildCommentTexts(fset *token.FileSet, file *ast.File, fn *ast.FuncDecl) []string {
	if fn.Body == nil {
		return nil
	}
	bodyStart := fset.Position(fn.Body.Lbrace).Offset
	bodyEnd := fset.Position(fn.Body.Rbrace).Offset
	var out []string
	for _, g := range file.Comments {
		start := fset.Position(g.Pos()).Offset
		end := fset.Position(g.End()).Offset
		if start <= bodyStart || end >= bodyEnd {
			continue
		}
		if len(g.List) == 1 {
			text := strings.TrimSpace(g.List[0].Text)
			if text == "// Wires" || text == "// Data" ||
				strings.HasPrefix(text, "// open-dialog wire skipped:") {
				continue
			}
		}
		for _, c := range g.List {
			for _, line := range strings.Split(c.Text, "\n") {
				if line = strings.Join(strings.Fields(line), " "); line != "" {
					out = append(out, line)
				}
			}
		}
	}
	return out
}

func ownedMethod(name string) bool {
	return name == "bindData" || name == "bindRecords" || name == "bindConditions"
}

func ownedVar(gd *ast.GenDecl) bool {
	for _, spec := range gd.Specs {
		vs, ok := spec.(*ast.ValueSpec)
		if !ok {
			return false
		}
		for _, v := range vs.Values {
			cl, ok := v.(*ast.CompositeLit)
			if !ok {
				return false
			}
			sel, ok := cl.Type.(*ast.SelectorExpr)
			if !ok {
				return false
			}
			switch sel.Sel.Name {
			case "Dataset", "RecordBinding", "FieldConditions":
			default:
				return false
			}
		}
	}
	return len(gd.Specs) > 0
}

func printNode(fset *token.FileSet, n ast.Node) string {
	var buf bytes.Buffer
	cfg := printer.Config{Mode: printer.RawFormat, Tabwidth: 1}
	if err := cfg.Fprint(&buf, fset, n); err != nil {
		return "<unprintable>"
	}
	return strings.Join(strings.Fields(buf.String()), " ")
}

// normalizeBuild renders each top-level statement of fn with locals mapped to
// widget ids. The mapping is built from the define statements
// (`x := Ctor("id", …)` -> x is "id"); the receiver maps to "$root". Each
// statement goes through foldStmt before it is compared; a retired segmented
// widget's members compare as one ordered list, and a repeated identical field
// assignment counts once. It returns the statements and the widget keys the
// file declares in a retired segmented form.
func normalizeBuild(fset *token.FileSet, fn *ast.FuncDecl, pkg string, members map[string]bool) ([]buildStmt, map[string]bool) {
	rename := map[string]string{}
	if names := fn.Recv.List[0].Names; len(names) == 1 {
		rename[names[0].Name] = "$root"
	}
	if fn.Body == nil {
		return nil, nil
	}
	// types maps each local to the widget type its constructor builds
	// ("*inputs.ComboBox"), the same "New"+Type rule emitCtor writes.
	types := map[string]string{}
	for _, st := range fn.Body.List {
		as, ok := st.(*ast.AssignStmt)
		if !ok || as.Tok != token.DEFINE || len(as.Lhs) != 1 || len(as.Rhs) != 1 {
			continue
		}
		id, ok := as.Lhs[0].(*ast.Ident)
		call, ok2 := as.Rhs[0].(*ast.CallExpr)
		if !ok || !ok2 || len(call.Args) == 0 {
			continue
		}
		rename[id.Name] = "$w{" + printNode(fset, call.Args[0]) + "}"
		if t := ctorType(call, pkg); t != "" {
			types[id.Name] = t
		}
	}
	// An id expression may itself mention the receiver (recv.ID()+"-x").
	for k, v := range rename {
		for rk, rv := range rename {
			if rv == "$root" {
				v = strings.ReplaceAll(v, rk+".ID()", "$root.ID()")
			}
		}
		rename[k] = v
	}
	widgetKey := func(local string) string { return canonicalStmt(rename[local], pkg) }

	seg := retiredSegmented(fn, types)
	segmented := map[string]bool{}
	for local, w := range seg {
		// The writer emits a retired segmented widget as a ButtonGroup.
		types[local] = "*" + w.qual + ".ButtonGroup"
		segmented[widgetKey(local)] = true
	}
	folds := &stmtFolds{fset: fset, pkg: pkg, types: types, seg: seg, members: map[string]bool{}}
	for k := range segmented {
		folds.members[k] = true
	}
	for k := range members {
		folds.members[k] = true
	}
	folds.widgetKey = widgetKey

	var out []buildStmt
	// lists gathers each member-folded widget's AddButton keys in order.
	lists := map[string]*buildStmt{}
	var listOrder []string
	for _, st := range fn.Body.List {
		text := normalizeStmt(fset, st, rename, pkg)
		for _, f := range folds.foldStmt(st) {
			key := normalizeStmt(fset, f, rename, pkg)
			if split, extra, ok := splitOptionsArg(key); ok {
				// A []string constructor argument of a type CtorFields does
				// not cover (a covered one is already split, its argument at
				// the zero spelling): `x := NewT(id, []string{…})` and
				// `x := NewT(id, nil)` + `x.Options = []string{…}` are one
				// widget; read both as the latter.
				key = split
				out = append(out, buildStmt{key: extra, text: text, assign: true})
			}
			if zeroSize.MatchString(key) || zeroAssign.MatchString(key) {
				// A zero stretch/fixed size, or a field set to its zero value, is
				// a no-op over a zero default and meaningful only over a non-zero
				// one. The latter is kept by the emitter and guarded by the fixed
				// point: goread keeps such a prop, so losing it changes the
				// document.
				continue
			}
			if w, ok := folds.memberCall(f); ok {
				l := lists[w]
				if l == nil {
					l = &buildStmt{text: text}
					lists[w] = l
					listOrder = append(listOrder, w)
				} else {
					l.key += ";"
				}
				l.key += key
				continue
			}
			out = append(out, buildStmt{key: key, text: text, assign: isFieldAssign(f)})
		}
	}
	for _, w := range listOrder {
		out = append(out, *lists[w])
	}
	return dedupeAssigns(out), segmented
}

// isFieldAssign reports whether st is a plain field assignment `x.F = v`.
func isFieldAssign(st ast.Stmt) bool {
	as, ok := st.(*ast.AssignStmt)
	if !ok || as.Tok != token.ASSIGN || len(as.Lhs) != 1 || len(as.Rhs) != 1 {
		return false
	}
	_, ok = as.Lhs[0].(*ast.SelectorExpr)
	return ok
}

// dedupeAssigns keeps the first of each identical plain field assignment: a
// field assigned the same value twice holds that value once, so a restatement
// (a constructor argument and the same value assigned again) is one fact.
// Calls never fold this way: two identical AddChild calls are two children.
func dedupeAssigns(in []buildStmt) []buildStmt {
	seen := map[string]bool{}
	out := in[:0]
	for _, s := range in {
		if s.assign {
			if seen[s.key] {
				continue
			}
			seen[s.key] = true
		}
		out = append(out, s)
	}
	return out
}

// ctorType returns the widget type a constructor call builds, by the rule
// emitCtor writes the call with ("*inputs.ComboBox" for inputs.NewComboBox,
// or for a bare NewComboBox inside package inputs), or "" for a call that is
// not a New<Type> constructor.
func ctorType(call *ast.CallExpr, pkg string) string {
	var q, name string
	switch fn := call.Fun.(type) {
	case *ast.SelectorExpr:
		x, ok := fn.X.(*ast.Ident)
		if !ok {
			return ""
		}
		q, name = x.Name, fn.Sel.Name
	case *ast.Ident:
		q, name = pkg, fn.Name
	default:
		return ""
	}
	base, ok := strings.CutPrefix(name, "New")
	if !ok || base == "" {
		return ""
	}
	return "*" + q + "." + base
}

func normalizeStmt(fset *token.FileSet, st ast.Stmt, rename map[string]string, pkg string) string {
	// Rename on a scratch print: walk the AST, swap identifier names in place
	// (restored afterwards), print, then undo.
	type undo struct {
		id   *ast.Ident
		name string
	}
	var undos []undo
	var restore []func()
	skip := map[*ast.Ident]bool{}
	ast.Inspect(st, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.SelectorExpr:
			skip[n.Sel] = true
		case *ast.KeyValueExpr:
			if k, ok := n.Key.(*ast.Ident); ok {
				skip[k] = true
			}
		case *ast.FuncLit:
			// Closure parameter names are arbitrary: number them.
			i := 0
			for _, f := range n.Type.Params.List {
				for _, nm := range f.Names {
					rename[nm.Name] = "$p" + strconv.Itoa(i)
					i++
				}
				// The names are arbitrary; only the types are compared.
				names := f.Names
				f.Names = nil
				restore = append(restore, func() { f.Names = names })
			}
		}
		return true
	})
	ast.Inspect(st, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		if !ok || skip[id] {
			return true
		}
		if to, ok := rename[id.Name]; ok {
			undos = append(undos, undo{id, id.Name})
			id.Name = to
		}
		return true
	})
	s := printNode(fset, st)
	for _, r := range restore {
		r()
	}
	for i := len(undos) - 1; i >= 0; i-- {
		undos[i].id.Name = undos[i].name
	}
	return canonicalStmt(s, pkg)
}

var zeroAssign = regexp.MustCompile(`^.+\.\w+=(false|0|"")$`)

var zeroSize = regexp.MustCompile(`\.(SetStretch|SetFixedSize)\(0,0\)$`)

var (
	applyVariant = regexp.MustCompile(`catalog\.ApplyVariant\(([^,]+),"(\w+)","(\w+)"\)`)
	setVariant   = regexp.MustCompile(`^(.+?)\.(?:SetVariant\(|Variant=)theme\.(\w+)\)?$`)
	themeSpace   = regexp.MustCompile(`theme\.Active\(\)\.Tokens\.Space\((\d+)\)`)
	// legacyIconSetter matches the retired method forms the reader renames
	// onto real fields (Button.SetStartIcon → IconName,
	// Button.SetEndIcon → EndIconName); the emitter writes the field form.
	legacyIconSetter = regexp.MustCompile(`^(.+?)\.Set(Start|End)Icon\((.*)\)$`)
)

// canonicalStmt folds the spellings the emitter is allowed to change into one
// form: a variant is "variant <widget> <Type><Name>", Space(n) is its pixel
// value, a retired icon setter is its live field form, and a qualifier
// naming the file's own package is dropped. The folds that need to know a
// widget's type, and the one that turns a retired segmented control into the
// ButtonGroup the writer emits, are statement folds: foldStmt, below.
func canonicalStmt(s, pkg string) string {
	s = strings.ReplaceAll(s, " ", "")
	if m := applyVariant.FindStringSubmatch(s); m != nil {
		return "variant " + m[1] + " " + m[2] + m[3]
	}
	if m := setVariant.FindStringSubmatch(s); m != nil {
		return "variant " + m[1] + " " + m[2]
	}
	if m := legacyIconSetter.FindStringSubmatch(s); m != nil {
		field := "EndIconName"
		if m[2] == "Start" {
			field = "IconName"
		}
		return m[1] + "." + field + "=" + m[3]
	}
	unit := theme.Active().Tokens.Space(1)
	s = themeSpace.ReplaceAllStringFunc(s, func(m string) string {
		n, _ := strconv.Atoi(themeSpace.FindStringSubmatch(m)[1])
		return strconv.Itoa(n * unit)
	})
	s = resolveAliases(s, pkg)
	s = strings.ReplaceAll(s, pkg+".", "")
	// gofmt -s spellings: an empty option list is nil, and a TreeColumn
	// literal inside a []TreeColumn needs no type of its own.
	s = strings.ReplaceAll(s, "[]string{}", "nil")
	s = strings.ReplaceAll(strings.ReplaceAll(s, ",}", "}"), ",)", ")")
	s = strings.ReplaceAll(s, "{inputs.TreeColumn{", "{{")
	return strings.ReplaceAll(s, ",inputs.TreeColumn{", ",{")
}

// stmtFolds holds what foldStmt needs to know about one Build body.
type stmtFolds struct {
	fset *token.FileSet
	pkg  string
	// types maps each local to the widget type its constructor builds; a
	// retired segmented widget maps to the ButtonGroup it is written as.
	types map[string]string
	// seg holds the locals declared in a retired segmented form.
	seg map[string]*segmentedWidget
	// members holds the widget keys whose AddButton member ids fold to _.
	members   map[string]bool
	widgetKey func(local string) string
	zeroArgs  map[string][]ast.Expr
}

// foldStmt rewrites one Build statement into the statements the gate compares
// for it: none when it folds away, several when it splits. It folds these
// spellings into one form, each applied to the original and the re-emit alike:
//
//   - A retired segmented control is the ButtonGroup the writer emits. For a
//     widget the file declares as NewToggleButtonGroup, or as a RadioButton
//     wearing the Segmented variant (ApplyVariant or Variant =
//     RadioSegmented), the define is `x := NewButtonGroup(<id>, 0)` plus
//     `variant x ButtonGroupSegmented` (SegmentedMulti for Mode =
//     selection.Multi); the options of the last options source (the
//     constructor or an Options assign: last write wins, as in Go) are one
//     `x.AddButton(_, "<label>")` each; SelectedIndex = n is SetActive(n);
//     Size is SetSize(theme.ButtonSize<S>) (Medium, the zero size, is
//     nothing); a vertical Orientation is Vertical = true; the Segmented
//     marker, Mode Single/None, a horizontal Orientation and a superseded
//     Options assign fold away. Any other line of the widget stays as it is,
//     so it is reported lost (the reader reports it as a drop). This restates
//     goread's migration on purpose: the gate checks the reader, so it must
//     not call it.
//   - Member ids of such a widget fold to _ on both sides (the writer
//     re-derives them), and its members compare as one ordered list (see
//     memberCall), so a doubled or reordered member list is a loss.
//   - Constructor arguments are field values. A define `x := NewT(id, a…)`
//     whose extra arguments carry fields (sourcetrip.CtorFields, the table
//     the writer's emitCtor writes the call from) is the define with those
//     arguments at their zero spelling (widgetschema.CtorExtraArgs) plus one
//     `x.<F> = <arg>` per field whose argument is not zero.
//   - A Checkbox's SetChecked(true) is the writer's Selected spelling,
//     `x.Selected = map[int]bool{0: true}`, and SetChecked(false) is nothing
//     (zero). The writer today re-emits SetChecked(true) itself (Checked is a
//     method-backed field); both spellings fold to the same form.
//   - A value written by name. `x.F = theme.TokenColor(theme.ColorN)` is
//     `x.F = theme.ColorValue{Token: "N"}`, and `x.F = theme.IconN` is the
//     icon's name (namedValueFold).
//   - The setter spelling of a field. `x.Set<F>(v)` is `x.<F> = v` when the
//     reader reads that call into prop F: the generated schema's field F of
//     the widget's type has a CallSetter for field F (the writer's setter
//     spelling, sourcetrip.writesSetter), and the call has one argument.
//
// After the folds, normalizeBuild counts a repeated identical field
// assignment of one widget once (dedupeAssigns): a restated constructor
// argument is one fact. Calls never fold that way.
func (f *stmtFolds) foldStmt(st ast.Stmt) []ast.Stmt {
	var out []ast.Stmt
	for _, s := range f.segmentedFold(st) {
		for _, s := range f.ctorArgFold(s) {
			if s = f.setterFold(s); s != nil {
				out = append(out, f.memberIDFold(namedValueFold(s)))
			}
		}
	}
	return out
}

// segmentedWidget is a local the Build body declares in a retired segmented
// form.
type segmentedWidget struct {
	// qual is the constructor's package ("inputs").
	qual string
	// options is the statement whose options are the members (the define
	// or the last readable Options assign), nil when none is; opts are its
	// options.
	options ast.Stmt
	opts    []string
	multi   bool
}

// retiredSegmented finds the locals fn declares in a retired segmented form:
// NewToggleButtonGroup, or NewRadioButton with the Segmented variant.
func retiredSegmented(fn *ast.FuncDecl, types map[string]string) map[string]*segmentedWidget {
	cand := map[string]*segmentedWidget{}
	retired := map[string]bool{}
	for _, st := range fn.Body.List {
		if local, call, ok := defineCall(st); ok {
			name := ctorName(call)
			toggle := retiredSegmentedCtor(name)
			if !toggle && name != "NewRadioButton" {
				continue
			}
			qual, _, _ := strings.Cut(strings.TrimPrefix(types[local], "*"), ".")
			w := &segmentedWidget{qual: qual}
			if len(call.Args) > 1 {
				if opts, ok := stringSliceLit(call.Args[1]); ok {
					w.options, w.opts = st, opts
				}
			}
			cand[local] = w
			retired[local] = toggle
			continue
		}
		if local, ok := segmentedMarker(st); ok && cand[local] != nil {
			retired[local] = true
			continue
		}
		if local, field, val, ok := fieldAssign(st); ok && cand[local] != nil {
			switch field {
			case "Options":
				if opts, ok := stringSliceLit(val); ok {
					cand[local].options, cand[local].opts = st, opts
				}
			case "Mode":
				if constName(val) == "Multi" {
					cand[local].multi = true
				}
			}
		}
	}
	out := map[string]*segmentedWidget{}
	for local, w := range cand {
		if retired[local] {
			out[local] = w
		}
	}
	return out
}

// retiredSegmentedCtor reports whether name is the retired segmented
// picker's constructor, New<Type> for the one type the catalog still migrates
// as a segmented control by type alone (catalog.MigrateLegacySegmentedProps;
// a RadioButton migrates only with its Segmented variant). The catalog's
// legacy table holds the retired type's name, so this file never spells it:
// conformance's retired-segmented rule allows no other non-test file to.
func retiredSegmentedCtor(name string) bool {
	typ, ok := strings.CutPrefix(name, "New")
	if !ok || typ == "" {
		return false
	}
	_, _, migrates := catalog.MigrateLegacySegmentedProps(typ, map[string]interface{}{})
	return migrates
}

// segmentedMarker reports the local a statement marks as a Segmented
// RadioButton: ApplyVariant(x, "RadioButton", "Segmented") or
// x.Variant = RadioSegmented.
func segmentedMarker(st ast.Stmt) (string, bool) {
	if local, field, val, ok := fieldAssign(st); ok {
		return local, field == "Variant" && constName(val) == "RadioSegmented"
	}
	es, ok := st.(*ast.ExprStmt)
	if !ok {
		return "", false
	}
	call, ok := es.X.(*ast.CallExpr)
	if !ok || len(call.Args) != 3 {
		return "", false
	}
	if sel, ok := call.Fun.(*ast.SelectorExpr); !ok || sel.Sel.Name != "ApplyVariant" {
		return "", false
	}
	x, ok := call.Args[0].(*ast.Ident)
	if !ok {
		return "", false
	}
	typ, ok1 := stringLit(call.Args[1])
	variant, ok2 := stringLit(call.Args[2])
	return x.Name, ok1 && ok2 && typ == "RadioButton" && variant == "Segmented"
}

// segmentedFold is foldStmt's retired-segmented fold (see foldStmt).
func (f *stmtFolds) segmentedFold(st ast.Stmt) []ast.Stmt {
	if local, call, ok := defineCall(st); ok {
		w := f.seg[local]
		if w == nil {
			return []ast.Stmt{st}
		}
		var fun ast.Expr = ast.NewIdent("NewButtonGroup")
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
			fun = &ast.SelectorExpr{X: sel.X, Sel: ast.NewIdent("NewButtonGroup")}
		}
		def := &ast.AssignStmt{
			Lhs: []ast.Expr{ast.NewIdent(local)},
			Tok: token.DEFINE,
			Rhs: []ast.Expr{&ast.CallExpr{Fun: fun, Args: []ast.Expr{call.Args[0], intLit("0")}}},
		}
		variant := "Segmented"
		if w.multi {
			variant = "SegmentedMulti"
		}
		out := []ast.Stmt{def, &ast.ExprStmt{X: &ast.CallExpr{
			Fun:  &ast.SelectorExpr{X: ast.NewIdent("catalog"), Sel: ast.NewIdent("ApplyVariant")},
			Args: []ast.Expr{ast.NewIdent(local), stringExpr("ButtonGroup"), stringExpr(variant)},
		}}}
		if w.options == st {
			out = append(out, addButtons(local, w.opts)...)
		}
		return out
	}
	if local, ok := segmentedMarker(st); ok && f.seg[local] != nil {
		return nil
	}
	local, field, val, ok := fieldAssign(st)
	w := f.seg[local]
	if !ok || w == nil {
		return []ast.Stmt{st}
	}
	switch field {
	case "Options":
		if w.options == st {
			return addButtons(local, w.opts)
		}
		if _, ok := stringSliceLit(val); ok {
			return nil // superseded by a later options source
		}
	case "SelectedIndex":
		if isIntLit(val) {
			return []ast.Stmt{callStmt(local, "SetActive", val)}
		}
	case "Mode":
		switch constName(val) {
		case "Multi", "Single", "None":
			return nil // Multi is the SegmentedMulti variant, on the define
		}
	case "Orientation":
		switch constName(val) {
		case "SelectableOrientationVertical":
			return []ast.Stmt{assignStmt(local, "Vertical", ast.NewIdent("true"))}
		case "SelectableOrientationHorizontal":
			return nil
		}
	case "Size":
		switch size := strings.TrimPrefix(constName(val), "SelectableSize"); size {
		case "Small", "Large":
			return []ast.Stmt{callStmt(local, "SetSize",
				&ast.SelectorExpr{X: ast.NewIdent("theme"), Sel: ast.NewIdent("ButtonSize" + size)})}
		case "Medium":
			return nil // ButtonSizeMedium is the zero ButtonSize
		}
	}
	return []ast.Stmt{st}
}

// ctorArgFold is foldStmt's constructor-argument fold (see foldStmt).
func (f *stmtFolds) ctorArgFold(st ast.Stmt) []ast.Stmt {
	local, call, ok := defineCall(st)
	if !ok {
		return []ast.Stmt{st}
	}
	typ := f.types[local]
	fields := sourcetrip.CtorFields(typ)
	zeros := f.ctorZeroArgs(typ)
	if len(fields) == 0 || len(zeros) != len(fields) || len(call.Args) != 1+len(fields) {
		return []ast.Stmt{st}
	}
	def := &ast.AssignStmt{
		Lhs: []ast.Expr{ast.NewIdent(local)},
		Tok: token.DEFINE,
		Rhs: []ast.Expr{&ast.CallExpr{Fun: call.Fun, Args: append([]ast.Expr{call.Args[0]}, zeros...)}},
	}
	out := []ast.Stmt{def}
	for i, field := range fields {
		arg := call.Args[1+i]
		if canonicalStmt(printNode(f.fset, arg), f.pkg) == canonicalStmt(printNode(f.fset, zeros[i]), f.pkg) {
			continue
		}
		out = append(out, assignStmt(local, field, arg))
	}
	return out
}

// ctorZeroArgs returns the generated zero spelling of typ's constructor
// arguments after the id (widgetschema.CtorExtraArgs), nil when there is none.
func (f *stmtFolds) ctorZeroArgs(typ string) []ast.Expr {
	if f.zeroArgs == nil {
		f.zeroArgs = map[string][]ast.Expr{}
	}
	if z, ok := f.zeroArgs[typ]; ok {
		return z
	}
	var out []ast.Expr
	if extra := widgetschema.CtorExtraArgs[typ]; extra != "" {
		if e, err := parser.ParseExpr("f(" + extra + ")"); err == nil {
			for _, a := range e.(*ast.CallExpr).Args {
				out = append(out, withoutPos(a))
			}
		}
	}
	f.zeroArgs[typ] = out
	return out
}

// setterFold is foldStmt's SetChecked and setter-spelling fold (see
// foldStmt). It returns nil for a statement that folds away.
func (f *stmtFolds) setterFold(st ast.Stmt) ast.Stmt {
	local, method, call, ok := selectorCall(st)
	if !ok || len(call.Args) != 1 {
		return st
	}
	typ := f.types[local]
	if typ == "*inputs.Checkbox" && method == "SetChecked" {
		switch constName(call.Args[0]) {
		case "true":
			return assignStmt(local, "Selected", &ast.CompositeLit{
				Type: &ast.MapType{Key: ast.NewIdent("int"), Value: ast.NewIdent("bool")},
				Elts: []ast.Expr{&ast.KeyValueExpr{Key: intLit("0"), Value: ast.NewIdent("true")}},
			})
		case "false":
			return nil
		}
	}
	field, ok := strings.CutPrefix(method, "Set")
	if !ok || field == "" {
		return st
	}
	for _, sf := range widgetschema.WidgetRegistry[typ].ConfigFields {
		if sf.Name == field && sf.CallSetter != nil {
			return assignStmt(local, field, call.Args[0])
		}
	}
	return st
}

// namedValueFold folds a field's value written by name to the literal the
// writer writes for it: theme.TokenColor(theme.Color<Name>) to
// theme.ColorValue{Token: "<Name>"}, and theme.Icon<Name> to the icon's name.
// A name glimmer does not declare is left as written, so it still compares
// as lost.
func namedValueFold(st ast.Stmt) ast.Stmt {
	// The retired icon setters become their field form later, as text
	// (canonicalStmt), so their argument folds here in the call.
	if local, method, call, ok := selectorCall(st); ok && len(call.Args) == 1 && (method == "SetStartIcon" || method == "SetEndIcon") {
		if name, ok := themeSelector(call.Args[0]); ok {
			if icon, ok := widgetschema.ThemeIconNames[name]; ok {
				return callStmt(local, method, &ast.BasicLit{Kind: token.STRING, Value: strconv.Quote(icon)})
			}
		}
		return st
	}
	local, field, val, ok := fieldAssign(st)
	if !ok {
		return st
	}
	if call, ok := val.(*ast.CallExpr); ok && len(call.Args) == 1 {
		if fn, ok := themeSelector(call.Fun); ok && fn == "TokenColor" {
			if arg, ok := themeSelector(call.Args[0]); ok {
				name, isColor := strings.CutPrefix(arg, "Color")
				if isColor && slices.Contains(theme.AllColorTokens(), theme.ColorToken(name)) {
					return assignStmt(local, field, &ast.CompositeLit{
						Type: &ast.SelectorExpr{X: ast.NewIdent("theme"), Sel: ast.NewIdent("ColorValue")},
						Elts: []ast.Expr{&ast.KeyValueExpr{Key: ast.NewIdent("Token"),
							Value: &ast.BasicLit{Kind: token.STRING, Value: strconv.Quote(name)}}},
					})
				}
			}
		}
		return st
	}
	if name, ok := themeSelector(val); ok {
		if icon, ok := widgetschema.ThemeIconNames[name]; ok {
			return assignStmt(local, field, &ast.BasicLit{Kind: token.STRING, Value: strconv.Quote(icon)})
		}
	}
	return st
}

// themeSelector is the Name of a theme.<Name> expression.
func themeSelector(e ast.Expr) (string, bool) {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return "", false
	}
	pkg, ok := sel.X.(*ast.Ident)
	if !ok || pkg.Name != "theme" {
		return "", false
	}
	return sel.Sel.Name, true
}

// memberIDFold folds a member-folded widget's AddButton member id to _ (see
// foldStmt).
func (f *stmtFolds) memberIDFold(st ast.Stmt) ast.Stmt {
	if _, ok := f.memberCall(st); !ok {
		return st
	}
	local, _, call, _ := selectorCall(st)
	return callStmt(local, "AddButton", ast.NewIdent("_"), call.Args[1])
}

// memberCall reports the widget key of a member-folded widget's
// `x.AddButton(id, label)` call. normalizeBuild joins one widget's member
// calls, in order, into a single compared statement: the members compare as
// a list, so a member the re-emit doubles is a loss and not an extra.
func (f *stmtFolds) memberCall(st ast.Stmt) (string, bool) {
	local, method, call, ok := selectorCall(st)
	if !ok || method != "AddButton" || len(call.Args) != 2 {
		return "", false
	}
	w := f.widgetKey(local)
	return w, f.members[w]
}

// defineCall matches `x := Call(id, …)`.
func defineCall(st ast.Stmt) (string, *ast.CallExpr, bool) {
	as, ok := st.(*ast.AssignStmt)
	if !ok || as.Tok != token.DEFINE || len(as.Lhs) != 1 || len(as.Rhs) != 1 {
		return "", nil, false
	}
	id, ok := as.Lhs[0].(*ast.Ident)
	call, ok2 := as.Rhs[0].(*ast.CallExpr)
	if !ok || !ok2 || len(call.Args) == 0 {
		return "", nil, false
	}
	return id.Name, call, true
}

// fieldAssign matches `x.F = v` on a local x.
func fieldAssign(st ast.Stmt) (local, field string, val ast.Expr, ok bool) {
	as, isAssign := st.(*ast.AssignStmt)
	if !isAssign || as.Tok != token.ASSIGN || len(as.Lhs) != 1 || len(as.Rhs) != 1 {
		return "", "", nil, false
	}
	sel, isSel := as.Lhs[0].(*ast.SelectorExpr)
	if !isSel {
		return "", "", nil, false
	}
	x, isIdent := sel.X.(*ast.Ident)
	if !isIdent {
		return "", "", nil, false
	}
	return x.Name, sel.Sel.Name, as.Rhs[0], true
}

// selectorCall matches the statement `x.M(args…)` on a local x.
func selectorCall(st ast.Stmt) (local, method string, call *ast.CallExpr, ok bool) {
	es, isExpr := st.(*ast.ExprStmt)
	if !isExpr {
		return "", "", nil, false
	}
	call, isCall := es.X.(*ast.CallExpr)
	if !isCall {
		return "", "", nil, false
	}
	sel, isSel := call.Fun.(*ast.SelectorExpr)
	if !isSel {
		return "", "", nil, false
	}
	x, isIdent := sel.X.(*ast.Ident)
	if !isIdent {
		return "", "", nil, false
	}
	return x.Name, sel.Sel.Name, call, true
}

// ctorName returns a call's function name, qualified or not.
func ctorName(call *ast.CallExpr) string {
	switch fn := call.Fun.(type) {
	case *ast.SelectorExpr:
		return fn.Sel.Name
	case *ast.Ident:
		return fn.Name
	}
	return ""
}

// constName returns a constant's bare name: the selector's identifier, or the
// identifier itself when it is spelled unqualified (inside glimmer's own
// package, and for true / false). It returns "" for any other shape.
func constName(e ast.Expr) string {
	switch e := e.(type) {
	case *ast.SelectorExpr:
		return e.Sel.Name
	case *ast.Ident:
		return e.Name
	}
	return ""
}

// stringSliceLit decodes a []string literal of string literals.
func stringSliceLit(e ast.Expr) ([]string, bool) {
	lit, ok := e.(*ast.CompositeLit)
	if !ok {
		return nil, false
	}
	out := []string{}
	for _, el := range lit.Elts {
		s, ok := stringLit(el)
		if !ok {
			return nil, false
		}
		out = append(out, s)
	}
	return out, true
}

// stringLit decodes a string literal.
func stringLit(e ast.Expr) (string, bool) {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	s, err := strconv.Unquote(lit.Value)
	return s, err == nil
}

// isIntLit reports whether e is an int literal, optionally negated.
func isIntLit(e ast.Expr) bool {
	if u, ok := e.(*ast.UnaryExpr); ok && u.Op == token.SUB {
		e = u.X
	}
	lit, ok := e.(*ast.BasicLit)
	return ok && lit.Kind == token.INT
}

// withoutPos rebuilds a literal or identifier without its source position,
// so an expression parsed apart from the file prints like a synthetic one.
func withoutPos(e ast.Expr) ast.Expr {
	switch e := e.(type) {
	case *ast.BasicLit:
		return &ast.BasicLit{Kind: e.Kind, Value: e.Value}
	case *ast.Ident:
		return ast.NewIdent(e.Name)
	}
	return e
}

func intLit(v string) ast.Expr     { return &ast.BasicLit{Kind: token.INT, Value: v} }
func stringExpr(s string) ast.Expr { return &ast.BasicLit{Kind: token.STRING, Value: strconv.Quote(s)} }

// assignStmt builds `local.field = val`.
func assignStmt(local, field string, val ast.Expr) ast.Stmt {
	return &ast.AssignStmt{
		Lhs: []ast.Expr{&ast.SelectorExpr{X: ast.NewIdent(local), Sel: ast.NewIdent(field)}},
		Tok: token.ASSIGN,
		Rhs: []ast.Expr{val},
	}
}

// callStmt builds `local.method(args…)`.
func callStmt(local, method string, args ...ast.Expr) ast.Stmt {
	return &ast.ExprStmt{X: &ast.CallExpr{
		Fun:  &ast.SelectorExpr{X: ast.NewIdent(local), Sel: ast.NewIdent(method)},
		Args: args,
	}}
}

// addButtons builds one `local.AddButton(_, "<label>")` per option.
func addButtons(local string, opts []string) []ast.Stmt {
	var out []ast.Stmt
	for _, o := range opts {
		out = append(out, callStmt(local, "AddButton", ast.NewIdent("_"), stringExpr(o)))
	}
	return out
}

// missingComments reports each authored Build comment absent from the
// re-emit, so the gate notices a save that drops words and not just code.
func missingComments(want, got []string) []string {
	var out []string
	for _, m := range missing(want, got) {
		out = append(out, "a Build() comment is missing from the re-emit: "+m)
	}
	return out
}

// missing returns the members of want absent from got, as a multiset
// difference — order is free, so a re-emit may reorder independent setters.
func missing(want, got []string) []string {
	have := map[string]int{}
	for _, g := range got {
		have[g]++
	}
	var out []string
	for _, w := range want {
		if have[w] > 0 {
			have[w]--
			continue
		}
		if len(w) > 1600 {
			w = w[:160] + "…"
		}
		out = append(out, w)
	}
	return out
}

// missingStmts returns the text of each statement of want whose key is absent
// from got, as a multiset difference like missing: the comparison is on the
// folded key, the report is the statement as the original spells it.
func missingStmts(want, got []buildStmt) []string {
	have := map[string]int{}
	for _, g := range got {
		have[g.key]++
	}
	var out []string
	for _, w := range want {
		if have[w.key] > 0 {
			have[w.key]--
			continue
		}
		text := w.text
		if len(text) > 1600 {
			text = text[:160] + "…"
		}
		out = append(out, text)
	}
	return out
}

var optionsCtor = regexp.MustCompile(`^(.+?):=(\S*?New\w+\(.+,)(\[\]string\{.+\})\)$`)

// splitOptionsArg splits a constructor define whose last argument is a
// non-empty string-slice literal into the define with nil and the equivalent
// Options assignment. It is the fallback for a type CtorFields does not
// cover; foldStmt's constructor-argument fold is the general case of it.
func splitOptionsArg(n string) (define, assign string, ok bool) {
	m := optionsCtor.FindStringSubmatch(n)
	if m == nil {
		return "", "", false
	}
	return m[1] + ":=" + m[2] + "nil)", m[1] + ".Options=" + m[3], true
}

// constAliases maps "<package>.<Name>" to the "<pkg>.<Ident>" it is declared
// as in the glimmer module (`SelectionMulti = selection.Multi` in inputs). It
// is read from source, so it names exactly the aliases that exist.
var (
	constAliases     map[string]string
	constAliasesOnce sync.Once
	glimmerDir       string
	// glimmerDirTried records that the command already attempted the lazy
	// `go list` resolution below, so a failure resolves aliases against an
	// empty table once instead of re-running go list per statement.
	glimmerDirTried bool
)

func loadConstAliases() {
	constAliases = map[string]string{}
	if glimmerDir == "" {
		return
	}
	filepath.WalkDir(glimmerDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if n := d.Name(); n == ".git" || n == "testdata" || n == "cmd" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), p, nil, parser.SkipObjectResolution)
		if err != nil {
			return nil
		}
		for _, decl := range f.Decls {
			gd, ok := decl.(*ast.GenDecl)
			if !ok || (gd.Tok != token.CONST && gd.Tok != token.VAR) {
				continue
			}
			for _, spec := range gd.Specs {
				vs := spec.(*ast.ValueSpec)
				if len(vs.Names) != 1 || len(vs.Values) != 1 {
					continue
				}
				if sel, ok := vs.Values[0].(*ast.SelectorExpr); ok {
					if x, ok := sel.X.(*ast.Ident); ok {
						constAliases[f.Name.Name+"."+vs.Names[0].Name] = x.Name + "." + sel.Sel.Name
					}
				}
			}
		}
		return nil
	})
}

// ensureGlimmerDir resolves the glimmer module path lazily for the command.
// Tests set glimmerDir directly; when it is still empty (the command path),
// one `go list` locates the module. When that fails, aliases resolve against
// an empty table and stderr says so: never fail a write over it.
func ensureGlimmerDir() {
	if glimmerDir != "" || glimmerDirTried {
		return
	}
	glimmerDirTried = true
	out, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "github.com/ricochet2200/glimmer").Output()
	if err != nil {
		fmt.Fprintf(os.Stderr, "glimmer-roundtrip: cannot locate glimmer module (%v); continuing without alias resolution\n", err)
		return
	}
	if dir := strings.TrimSpace(string(out)); dir != "" {
		glimmerDir = dir
	} else {
		fmt.Fprintf(os.Stderr, "glimmer-roundtrip: cannot locate glimmer module (empty dir); continuing without alias resolution\n")
	}
}

var qualifiedIdent = regexp.MustCompile(`\b(?:(\w+)\.)?([A-Z]\w*)\b`)

// resolveAliases rewrites every constant that is an alias of another package's
// constant to its target, so `inputs.SelectionMulti` (or the bare
// `SelectionMulti` inside package inputs) and `selection.Multi` compare equal.
func resolveAliases(s, pkg string) string {
	ensureGlimmerDir()
	constAliasesOnce.Do(loadConstAliases)
	return qualifiedIdent.ReplaceAllStringFunc(s, func(m string) string {
		sub := qualifiedIdent.FindStringSubmatch(m)
		q := sub[1]
		if q == "" {
			q = pkg
		}
		if to, ok := constAliases[q+"."+sub[2]]; ok {
			return to
		}
		return m
	})
}
