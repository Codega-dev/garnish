// Package goread parses a garnish-managed Go source file (the *.glimmer.go
// format) and reconstructs an in-memory models.Document. The reader walks
// the strictly-shaped Build() method emitted by gowrite:
//
//	func (recv *<TypeName>) Build() {
//	    child := pkg.NewX("id")
//	    child.SetSomething(...)
//	    recv.AddChild(child)
//	    recv.SetLayout(...)   // optional root-node setters
//	}
//
// The receiver IS the document root: <recv>.AddChild edges parent under it,
// and <recv>.SetX / <recv>.Base().Hints... set root-node props. There is no
// return value. <TypeName> is models.DeriveReceiverTypeName(filename) — a
// hand-written struct in the file's own package (gowrite scaffolds a stub on
// first save). Anything outside the Build method is ignored — those bytes are
// the user's hand-written content, preserved by gowrite on save.
package goread

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/datasetio"
	"example.com/garnish/app/sourcetrip"
	"github.com/ricochet2200/glimmer/theme"
)

// wireRef maps a local Wire() variable name to its widget ID and catalog type.
type wireRef struct {
	id      string
	typName string // catalog type name, e.g. "Button"
}

// Parse reads path and returns the document encoded in its Build() method.
func Parse(path string, reg *catalog.Registry) (*models.Document, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	return ParseSource(path, src, reg)
}

// ParseSource is Parse against an in-memory buffer (so callers can avoid
// re-reading a file they already have, and so tests don't need disk I/O).
func ParseSource(filename string, src []byte, reg *catalog.Registry) (*models.Document, error) {
	doc, _, err := ParseSourceWithDrops(filename, src, reg)
	return doc, err
}

// ParseLenient is Parse. It remains as an alias for callers that predate the
// single parse path: an unknown same-package constructor is now an opaque node
// in every process (see opaqueCallee), so no headless-only leniency is left.
func ParseLenient(path string, reg *catalog.Registry) (*models.Document, error) {
	return Parse(path, reg)
}

// packageFuncs returns the names of the package-level (receiverless) funcs
// declared in the non-test .go files of dir. Test files are excluded: a
// constructor visible only to tests cannot satisfy a production Build method.
func packageFuncs(dir string) map[string]bool {
	funcs := map[string]bool{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return funcs
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		src, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, src, parser.SkipObjectResolution)
		if err != nil {
			continue
		}
		for _, d := range file.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name != nil {
				funcs[fn.Name.Name] = true
			}
		}
	}
	return funcs
}

// ParseSourceWithDrops is ParseSource plus the Build() statements the parse
// skipped, in source order. A non-empty drops list with a nil error is the
// precise "compiles, renders, vanishes on save" case --explain surfaces: an
// unrecognised setter, an unreadable value, or a wire with no model.
func ParseSourceWithDrops(filename string, src []byte, reg *catalog.Registry) (*models.Document, []sourcetrip.Drop, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filename, src, parser.SkipObjectResolution|parser.ParseComments)
	if err != nil {
		return nil, nil, fmt.Errorf("parse %s: %w", filename, err)
	}
	typeName := models.DeriveReceiverTypeName(filename)
	build, recvVar := findBuildMethod(file, typeName)
	if build == nil {
		// An unexported widget type (filterClauseRow) derives to the exported
		// spelling; accept the lowercase variant so package-internal per-use
		// composites can carry a .glimmer.go too.
		if lower := strings.ToLower(typeName[:1]) + typeName[1:]; lower != typeName {
			if b2, r2 := findBuildMethod(file, lower); b2 != nil {
				typeName, build, recvVar = lower, b2, r2
			}
		}
	}
	if build == nil {
		// A receiver type whose name is not the file-name derivation
		// (access_request.glimmer.go builds an AccessRequestCard): the file's
		// own sole Build() receiver names the document.
		if own := models.OwnBuildReceiver(file); own != "" {
			if b2, r2 := findBuildMethod(file, own); b2 != nil {
				typeName, build, recvVar = own, b2, r2
			}
		}
	}
	if build == nil {
		return nil, nil, fmt.Errorf("%s: no func (recv *%s) %s() at file scope", filename, typeName, models.BuildMethodName)
	}
	// Register (or reuse) the synthesized root entry for this receiver type so
	// the materialise pass and downstream construction have something to key on.
	// The receiver struct's embedded base (read from the sibling <stem>.go)
	// decides whether the root is the default *core.BaseWidget or a rootable
	// base like *dialogs.Dialog (a dialog-authoring page).
	baseKey := detectRootBaseKey(filename, typeName)
	rootEntry := reg.RegisterRootType(typeName, models.PackageImportPath(filename), baseKey)
	// A bare call the catalog does not know is an opaque node when the
	// file's own package declares it; the package scan runs at most once.
	var funcs map[string]bool
	samePkg := func(name string) bool {
		if funcs == nil {
			funcs = packageFuncs(filepath.Dir(filename))
		}
		return funcs[name]
	}
	doc, drops, err := decodeBuild(fset, file.Comments, build, recvVar, rootEntry, reg, samePkg)
	if err != nil {
		return nil, nil, err
	}
	generated, _ := models.BindMethodOwnership(file)
	dropGeneratedBindCalls(doc, generated)
	// Legacy migration: pre-folded files keep their subscriptions in a
	// top-level Wire(root) function. Read those into doc.Wires when Build()
	// itself didn't carry any (the steady-state shape carries them inside
	// Build()).
	if len(doc.Wires) == 0 {
		if wireFn := findWireFunc(file); wireFn != nil {
			wires, err := parseWireFunc(fset, wireFn, reg)
			if err != nil {
				return nil, nil, fmt.Errorf("%s: Wire(): %w", filename, err)
			}
			doc.Wires = wires
		}
	}
	// Datasets persist as package-level `var <Name>Dataset = models.Dataset{…}`
	// declarations alongside Build (see datasetio). Recover them so the data
	// tab reflects on-disk state.
	datasets, err := datasetio.Parse(filename, src)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: datasets: %w", filename, err)
	}
	doc.Datasets = datasets
	// Record bindings persist alongside datasets as package-level
	// `var <Target>Record = models.RecordBinding{…}` declarations.
	records, err := datasetio.ParseRecords(filename, src)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: record bindings: %w", filename, err)
	}
	doc.RecordBindings = records
	// Instance field conditions persist the same way, one
	// `var <Page><Target><Field>Conditions = models.FieldConditions{…}` each.
	conds, err := datasetio.ParseConditions(filename, src)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: field conditions: %w", filename, err)
	}
	doc.Conditions = conds
	return doc, drops, nil
}

func findWireFunc(file *ast.File) *ast.FuncDecl {
	for _, d := range file.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || fn.Name == nil {
			continue
		}
		if fn.Name.Name == "Wire" {
			return fn
		}
	}
	return nil
}

// findBuildMethod returns the `func (recv *<typeName>) Build()` declaration
// and the receiver variable name, or (nil, "") if not found. The receiver
// must be a pointer to typeName; the method must be named models.BuildMethodName.
func findBuildMethod(file *ast.File, typeName string) (*ast.FuncDecl, string) {
	for _, d := range file.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Name == nil || fn.Name.Name != models.BuildMethodName || fn.Recv == nil || len(fn.Recv.List) != 1 {
			continue
		}
		field := fn.Recv.List[0]
		star, ok := field.Type.(*ast.StarExpr)
		if !ok {
			continue
		}
		id, ok := star.X.(*ast.Ident)
		if !ok || id.Name != typeName {
			continue
		}
		recvVar := ""
		if len(field.Names) == 1 {
			recvVar = field.Names[0].Name
		}
		if recvVar == "" || recvVar == "_" {
			recvVar = models.ReceiverVarName(typeName)
		}
		return fn, recvVar
	}
	return nil, ""
}

// nodeBuilder accumulates the constructor + setters for a single variable
// before being handed to sourcetrip.Parse to materialise a NodeJSON.
//
// An *alias builder* (entry == nil, aliasParent != "") is not a node of its
// own: it's the local variable a `b := bg.AddButton("id", "Label")` line
// binds, so a following `b.SetStartIcon(...)` / `b.SubscribeClicked(...)`
// can be folded back into the parent ButtonGroup's member at aliasIdx. The
// materialise pass skips alias builders.
type nodeBuilder struct {
	varName string
	entry   *catalog.Entry
	call    *ast.CallExpr // nil for the synthetic root node
	setters []sourcetrip.SetterCall
	style   map[string]interface{} // style sub-map (built up incrementally)
	// stateStyles holds per-state style sub-maps keyed by their prop name
	// ("normalStyle", "hoverStyle", …) for widgets (Button) that carry more
	// than one render.Style. Decoded from `v.NormalStyle = &render.Style{…}`
	// assignments the same way SetStyle is.
	stateStyles map[string]map[string]interface{}
	pos         token.Position
	isRoot      bool

	// opaque marks a child whose constructor the catalog does not know but the
	// file's own package declares: the node is kept as written (callee, call
	// text, setter and method calls) and never interpreted. callKey is the
	// go/format.Node rendering of the constructor call, with the receiver
	// spelled the way the emitter names it (recvRename).
	opaque  bool
	callee  string
	callKey string

	aliasParent string // non-empty when this var aliases a ButtonGroup member
	aliasIdx    int

	// shapeCtor is set when the source built the node through a shape
	// constructor (NewCircularProgress, NewTable, NewList; see
	// sourcetrip.ShapeCtor). The builder resolves to the base type's entry;
	// the materialise pass sets the field the constructor sets, unless the
	// source sets it too, so the node renders as the shape (a ring, not a
	// linear bar), and records the constructor so a save writes it back.
	shapeCtor sourcetrip.ShapeCtor

	// synthChildren is the queue of NodeJSONs to splice into the parent's
	// Children at materialise time. Populated when goread sees an
	// AddMenuAction call: the call doesn't declare a Container var in the
	// source (the items live inline in a slice literal), so the
	// equivalent Container + Button children have to be synthesised here.
	// Entries appear in declaration order; decodeBuild's materialise loop
	// inserts them at the right rail position.
	synthChildren []models.NodeJSON

	// carriedCalls and trailingCalls stash the SetterCalls sourcetrip could
	// not model (see splitCarried), rendered at the end of decodeBuild with
	// the emitted local names (see renderCarriedCalls) into the node's
	// "opaqueCalls" and TrailingCallsKey props. Stashed rather than rendered
	// on the spot because the emitted names only exist once the document is
	// built.
	carriedCalls  []sourcetrip.SetterCall
	trailingCalls []sourcetrip.SetterCall

	// opaqueCalls keeps size-setter calls whose arguments are not int
	// literals (a Space(n) call, a named constant, an arithmetic
	// expression) — plus every SetMinSize/SetMaxSize call, which has no
	// modelled hints path — as verbatim "Method(arg, …)" suffixes. The
	// materialise pass stores them under the node's "opaqueCalls" prop
	// and gowrite re-emits them in place, so a no-op save changes
	// nothing instead of deleting the call.
	opaqueCalls []string

	// actionChildren names the child vars declared through this
	// builder's SetActions call — a Card's actions row, as opposed to
	// plain AddChild body content. The materialise pass marks those
	// children's props ("cardAction") so gowrite re-emits them as
	// SetActions instead of folding every child into the row.
	actionChildren []string

	// legacyKind is non-zero when this builder's constructor named a
	// retired notice widget (Alert, AlertGroup, Snackbar) — see
	// notice_legacy.go. The materialise pass routes it through
	// migrateLegacyNotice instead of the generic appendParse, since the
	// retired types carry no catalog entry (and so no widgetschema) to
	// parse against any more.
	legacyKind legacyNoticeKind
	// legacyGrouped is set on a legacyAlert builder when it is AddAlert'd
	// into a legacyAlertGroup builder: it materialises as a bare "Notice"
	// child node (the group itself becomes the NotificationList) rather
	// than as its own standalone NotificationList-wrapping-one-Notice.
	legacyGrouped bool

	// legacySegment is set when the builder's constructor named the
	// retired segmented form — NewToggleButtonGroup, remapped to
	// NewButtonGroup in handleDefine — or when a RadioButton builder
	// carries the Segmented variant (detected at materialise time, when
	// its setters have all arrived). The materialise pass rewrites the
	// old setters into ButtonGroup members plus the Segmented variant
	// and the active index (see migrateLegacySegmented) instead of the
	// generic parse.
	legacySegment bool
}

// pendingWire is a wire decoded from Build() that still needs its
// SenderID/ReceiverID resolved. Pass 1 stores var names; resolution after
// materialise swaps them for the actual widget ids.
type pendingWire struct {
	senderVar        string
	receiverVar      string
	signalName       string
	method           string
	args             []models.Arg
	passSignalParam  bool
	signalParamTypes []string
	// senderIsMember marks a wire from a ButtonGroup member
	// (`<group>.Button(i).Subscribe…`): senderVar names the group builder and
	// senderMemberIdx the member. Members are not document nodes, so the
	// sender resolves to the member child id on materialise, not to a node.
	senderIsMember  bool
	senderMemberIdx int
	// openDialog, when set, marks this as an "open dialog" action wire
	// (func(...) { <ctor>().OpenIn(host) }) rather than a method call; it
	// holds the dialog page's project-widget name.
	openDialog string
	// caseValue, when set, is the discriminant literal of a cased wire — the
	// closure opened with `if v.<Field> != <caseValue> { return }`. The field
	// name is not kept: the sender signal's catalog SignalCase declares it,
	// and gowrite re-derives it from there on the next emit.
	caseValue string
	pos       token.Position
}

// decodeBuild walks the Build method body and assembles a *models.Document.
// recvVar is the receiver variable (the document root); rootEntry is the
// synthesized catalog entry for the receiver type. Strategy:
//  1. Pre-seed a nodeBuilder for recvVar (the root) so recv.AddChild edges
//     and recv.SetX setters land on it.
//  2. Pass 1 — visit every statement once, attaching declarations, setters,
//     AddChild edges, and subscribe wires to per-variable nodeBuilders.
//  3. Pass 2 — materialise each builder via sourcetrip.Parse, then wire
//     children together using the AddChild edges and resolve pending wires
//     against the materialised node ids.
func decodeBuild(fset *token.FileSet, comments []*ast.CommentGroup, build *ast.FuncDecl, recvVar string, rootEntry *catalog.Entry, reg *catalog.Registry, samePkg func(string) bool) (*models.Document, []sourcetrip.Drop, error) {
	if build.Body == nil {
		return nil, nil, fmt.Errorf("Build: empty body")
	}
	builders := map[string]*nodeBuilder{}
	order := []string{}
	edges := map[string][]string{} // parent -> children, in insertion order
	skip := map[string]bool{}      // synthesised vars (FilterBar) dropped on read
	var pending []pendingWire

	// Seed the root builder.
	builders[recvVar] = &nodeBuilder{
		varName: recvVar,
		entry:   rootEntry,
		pos:     fset.Position(build.Pos()),
		isRoot:  true,
	}
	order = append(order, recvVar)
	rootVar := recvVar
	rn := recvRename{src: recvVar, dst: models.ReceiverVarName(rootEntry.Type)}
	// firstRootChild is the source offset of the receiver's first AddChild; a
	// carried receiver call after it is a trailing call (TrailingCallsKey).
	firstRootChild := -1
	inlineN := 0

	for _, stmt := range build.Body.List {
		pos := fset.Position(stmt.Pos())
		switch s := stmt.(type) {
		case *ast.AssignStmt:
			if err := handleAssign(fset, s, reg, builders, &order, skip, samePkg, rn); err != nil {
				return nil, nil, errAt(pos, err)
			}
		case *ast.ExprStmt:
			call, ok := s.X.(*ast.CallExpr)
			if !ok {
				return nil, nil, errAt(pos, fmt.Errorf("unsupported statement: expected method call, got %T", s.X))
			}
			// `parent.AddChild(inputs.NewX(...))`: a child built in place.
			// Give it a synthetic variable so it reads as the usual
			// `v := inputs.NewX(...)` plus `parent.AddChild(v)`.
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "AddChild" && len(call.Args) == 1 {
				if inner, isCall := call.Args[0].(*ast.CallExpr); isCall {
					inlineN++
					v := &ast.Ident{Name: fmt.Sprintf("_inline%d", inlineN), NamePos: inner.Pos()}
					as := &ast.AssignStmt{Lhs: []ast.Expr{v}, TokPos: inner.Pos(), Tok: token.DEFINE, Rhs: []ast.Expr{inner}}
					if err := handleAssign(fset, as, reg, builders, &order, skip, samePkg, rn); err != nil {
						return nil, nil, errAt(pos, err)
					}
					call = &ast.CallExpr{Fun: call.Fun, Lparen: call.Lparen, Args: []ast.Expr{v}, Rparen: call.Rparen}
				}
			}
			if firstRootChild < 0 {
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "AddChild" {
					if x, ok := sel.X.(*ast.Ident); ok && x.Name == rootVar {
						firstRootChild = pos.Offset
					}
				}
			}
			if err := handleCallStmt(fset, call, builders, edges, &pending, rn); err != nil {
				return nil, nil, errAt(pos, err)
			}
		default:
			return nil, nil, errAt(pos, fmt.Errorf("unsupported statement %T inside Build", s))
		}
	}

	// legacyGrouped pre-pass: an AddAlert edge from a legacyAlertGroup
	// builder to a legacyAlert builder means that Alert materialises as a
	// bare Notice child, not as its own standalone NotificationList — see
	// notice_legacy.go. Runs after pass 1 (edges are complete) and before
	// materialise (which reads legacyGrouped).
	for pv, pb := range builders {
		if pb.legacyKind != legacyAlertGroup {
			continue
		}
		for _, c := range edges[pv] {
			if cb, ok := builders[c]; ok && cb.legacyKind == legacyAlert {
				cb.legacyGrouped = true
			}
		}
	}

	// Materialise each builder into a NodeJSON keyed by var name.
	nodes := map[string]*models.NodeJSON{}
	var drops []sourcetrip.Drop
	for _, v := range order {
		b := builders[v]
		if b.aliasParent != "" {
			continue // member-alias var: folded into its parent, not a node
		}
		var (
			id                string
			props             map[string]interface{}
			err               error
			dropsBefore       = len(drops)
			migratedSegmented bool
		)
		switch {
		case b.opaque:
			// The var name doubles as the node id: it is unique in Build,
			// and gowrite names the local from the id. The id is the
			// normalised name (catalog.VarName), the one the emitter's local
			// maps back to: it trims a leading "_", so a source local such as
			// "_density" (the glimmer generator's style) is emitted as
			// "density" and would read back as a different id. Taking the
			// normalised form on the first read makes goread∘gowrite a fixed
			// point for such files.
			id = catalog.VarName(b.varName)
			props = map[string]interface{}{
				sourcetrip.OpaqueCalleeKey: b.callee,
				sourcetrip.OpaqueCallKey:   b.callKey,
			}
		case b.isRoot:
			var rd []sourcetrip.Drop
			id, props, rd, err = parseRootNode(b)
			drops = append(drops, rd...)
		case b.legacyKind != legacyNone:
			var synthNotice *models.NodeJSON
			id, props, synthNotice, err = migrateLegacyNotice(b)
			if synthNotice != nil {
				b.synthChildren = append(b.synthChildren, *synthNotice)
				edges[v] = append(edges[v], synthNotice.ID)
			}
		case b.legacySegment || isLegacyRadioSegmented(b):
			// A retired segmented form: the setters below are the
			// ButtonGroup rewrite, so nothing here may ride along
			// verbatim — the old field lines would not compile against
			// ButtonGroup. migratedSegmented marks the node for the
			// carried-call gate and the node-type fixup below.
			id, props, drops, err = appendParseLegacySegment(b, reg, drops)
			migratedSegmented = true
		default:
			id, props, drops, err = appendParse(b.entry.ConstructKey(), b.call, b.setters, drops)
		}
		if err != nil {
			return nil, nil, errAt(b.pos, fmt.Errorf("%s: %w", b.entry.Type, err))
		}
		// A setter sourcetrip could not model is still reported as a drop, but
		// it is also carried verbatim so a save keeps it: see splitCarried.
		// The calls are only stashed here — the strings name the source's
		// locals, and the emitted names are rendered at the end (see
		// renderCarriedCalls), once the document is built. A migrated
		// segmented node is exempt: its rewrite already reported every
		// unmapped setter, and carrying the old lines would re-emit field
		// assignments ButtonGroup does not have.
		if len(drops) > dropsBefore && !b.opaque && b.legacyKind == legacyNone && !migratedSegmented {
			after := -1
			if b.isRoot {
				after = firstRootChild
			}
			carried, trail := splitCarried(b.setters, drops[dropsBefore:], after)
			b.carriedCalls = append(b.carriedCalls, carried...)
			b.trailingCalls = append(b.trailingCalls, trail...)
			drops = append(drops[:dropsBefore], withoutAfterBuildCalls(drops[dropsBefore:], b.setters, after)...)
		}
		if sc := b.shapeCtor; sc.Name != "" {
			if _, has := props[sc.Field]; !has {
				props[sc.Field] = sc.Value // enum option name
			}
			// Recorded only while the field holds the constructor's value, so
			// the emitter writes the constructor exactly when it describes the
			// node and the re-read records it again (the fixed point).
			if v, _ := props[sc.Field].(string); v == sc.Value {
				props[sourcetrip.ShapeCtorKey] = sc.Name
			}
		}
		if len(b.style) > 0 {
			props[sourcetrip.StyleKey] = b.style
		}
		if len(b.opaqueCalls) > 0 {
			cp := make([]interface{}, 0, len(b.opaqueCalls))
			for _, c := range b.opaqueCalls {
				cp = append(cp, c)
			}
			props["opaqueCalls"] = cp
		}
		for key, sm := range b.stateStyles {
			if len(sm) > 0 {
				props[key] = sm
			}
		}
		nodeType := b.entry.Type
		if b.legacyKind == legacyAlert && b.legacyGrouped {
			// AddAlert'd into an AlertGroup: this builder's entry resolved
			// to NotificationList (the ctor-name remap in handleDefine),
			// but migrateLegacyNotice built it a bare Notice's props, so
			// the node itself must be a Notice, not another list.
			nodeType = "Notice"
		}
		if migratedSegmented {
			// A retired segmented form: the props above are the
			// ButtonGroup rewrite, so the node is a ButtonGroup even when
			// the source named a RadioButton (the Segmented RadioButton
			// keeps its entry until seg-retire deletes the variant).
			nodeType = "ButtonGroup"
		}
		if nodeType == "ButtonGroup" {
			// Retired Toolbar-variant migration (plan 38): ButtonGroup
			// renders only Button children, so a group saved under the
			// removed Toolbar variant loads as an inputs.Toolbar with
			// the same children. The ButtonGroup member-button enum
			// (the ctor's 2nd arg) and the retired variant name are
			// meaningless on a Toolbar and would re-emit as an unknown
			// variant, so both are folded away.
			if vn, ok := props["VariantName"].(string); ok && vn == "Toolbar" {
				delete(props, "VariantName")
				delete(props, "Variant")
				nodeType = "Toolbar"
			}
		}
		if nodeType == "Tree" {
			migrateEditableColumns(props)
		}
		nodes[v] = &models.NodeJSON{
			Type:  nodeType,
			ID:    id,
			Props: props,
		}
	}
	// Mark each Card's SetActions children on their own props so the
	// writer re-emits them as the actions row; a plain AddChild stays
	// unmarked and re-emits as AddChild. Runs before the ID check so a
	// marked alias var (a ButtonGroup member, which materialises no node)
	// is simply skipped by the nodes lookup.
	for _, v := range order {
		b := builders[v]
		if b == nil || b.entry == nil || b.entry.Type != "Card" {
			continue
		}
		for _, c := range b.actionChildren {
			if n, ok := nodes[c]; ok && n.Props != nil {
				n.Props["cardAction"] = true
			}
		}
	}
	// Reject duplicate IDs after we have the resolved id from each ParseGo.
	seen := map[string]string{}
	for _, v := range order {
		n := nodes[v]
		if prev, dup := seen[n.ID]; dup {
			return nil, nil, fmt.Errorf("duplicate widget id %q (declared by both %s and %s)", n.ID, prev, v)
		}
		seen[n.ID] = v
	}
	// Register synthesised action-menu Containers (built from
	// AddMenuAction calls) into the regular nodes + edges system so the
	// materialise walk picks them up at the right rail position. The
	// edge insertion already happened at parse time interleaved with
	// AddTab edges, so they end up in declaration order alongside the
	// real tab children. Runs BEFORE the edge-validity check so the
	// synth IDs are registered into nodes before that check looks them
	// up.
	for _, b := range builders {
		for _, synth := range b.synthChildren {
			registerSyntheticSubtree(synth, nodes, edges)
		}
	}
	// Wire children top-down from the root. We can't iterate `edges`
	// directly because map iteration order is unspecified — a parent
	// processed before one of its grandchild edges would snapshot a
	// child whose own Children slice was still nil. Recursive copy from
	// the root guarantees every descendant is fully linked before its
	// parent captures it.
	// Drop edges to synthesised FilterBar vars (emitted above a bound table by
	// gowrite, skipped on read in handleDefine). They never persist as nodes;
	// gowrite re-synthesises them from the dataset on the next write.
	for parent, children := range edges {
		kept := children[:0]
		for _, c := range children {
			if !skip[c] {
				kept = append(kept, c)
			}
		}
		edges[parent] = kept
	}
	for parent := range edges {
		if _, ok := nodes[parent]; !ok {
			return nil, nil, fmt.Errorf("AddChild on unknown widget %q", parent)
		}
	}
	for _, children := range edges {
		for _, c := range children {
			if _, ok := nodes[c]; !ok {
				return nil, nil, fmt.Errorf("AddChild(%s) but %s was not constructed in Build", c, c)
			}
		}
	}
	// Refuse a widget that a designer save would delete: a local constructed
	// in Build() that no edge targets never reaches the document, so the
	// re-emit drops its constructor and setters (and keeps any carried call
	// that names it, which then no longer compiles). Build() declares the
	// static tree; anything else belongs in wire(), which a save leaves
	// exactly as written. Like AddChild(x)-without-x above, this is a loud
	// parse error rather than a silent deletion.
	targeted := map[string]bool{}
	for _, children := range edges {
		for _, c := range children {
			targeted[c] = true
		}
	}
	synthetic := map[string]bool{}
	for _, b := range builders {
		for _, s := range b.synthChildren {
			markSyntheticIDs(s, synthetic)
		}
	}
	for _, v := range order {
		if v == rootVar {
			continue
		}
		b := builders[v]
		if b == nil || b.entry == nil || b.aliasParent != "" || skip[v] || targeted[v] || synthetic[v] {
			continue
		}
		return nil, nil, errAt(b.pos, fmt.Errorf("%s %q is constructed in Build() but never added to the tree: a designer save would delete it and its setters; add it to a parent, or construct it in wire()", b.entry.Type, v))
	}
	// Carried text names the source's locals, but the emitter renames every
	// local from its widget id — so render the stashed calls now that the
	// document exists and every emitted name is known. The temporary root
	// exists only to claim those names in document order; materializeNode
	// below then builds the single real tree with the carried text already
	// in place. Names come from one namer (models.NewVarNamer) shared with
	// gowrite, so carried text names exactly the locals the emitter declares.
	dstRecv := models.ReceiverVarName(rootEntry.Type)
	tmpRoot := materializeNode(rootVar, nodes, edges)
	namer := models.NewVarNamer(&models.Document{Version: models.CurrentVersion, Root: tmpRoot}, dstRecv)
	names := map[string]string{recvVar: dstRecv}
	for _, v := range order {
		if n, ok := nodes[v]; ok {
			if _, dup := names[v]; !dup {
				names[v] = namer.Name(n.ID)
			}
		}
	}
	renderCarriedCalls(fset, builders, nodes, order, names)
	// Comments inside Build() are anchored to the widget their next statement
	// is about (see attachBuildComments), so a save keeps the author's words.
	attachBuildComments(fset, build, comments, nodes, rootVar)
	root := materializeNode(rootVar, nodes, edges)

	doc := &models.Document{
		Version: models.CurrentVersion,
		Root:    root,
	}
	// Resolve pending wires: swap var names for the widget ids materialised
	// from each builder. A wire that names an unknown var was either built
	// outside Build() or aliases a ButtonGroup member — both fall outside
	// the wire model and are skipped (preserved as setters earlier). Skips
	// are drops: the re-emit will not reproduce the subscription.
	for _, pw := range pending {
		w, ok := resolveWire(pw, nodes, builders, reg)
		if !ok {
			target := pw.method
			if target == "" {
				target = pw.openDialog
			}
			drops = append(drops, sourcetrip.Drop{
				Pos:    pw.pos,
				Stmt:   pw.senderVar + ".Subscribe" + pw.signalName + " → " + target,
				Reason: sourcetrip.DropUnresolvedWire,
			})
			continue
		}
		doc.Wires = append(doc.Wires, w)
	}
	return doc, drops, nil
}

// resolveWire turns a pendingWire (carrying local var names) into a
// models.Wire whose Sender/Receiver IDs and Types come from the
// materialised nodes and their catalog entries. Returns (Wire{}, false) when
// either endpoint isn't a materialised node.
func resolveWire(pw pendingWire, nodes map[string]*models.NodeJSON, builders map[string]*nodeBuilder, reg *catalog.Registry) (models.Wire, bool) {
	senderNode, ok := nodes[pw.senderVar]
	if !ok {
		return models.Wire{}, false
	}
	senderID, senderType := senderNode.ID, builders[pw.senderVar].entry.Type
	if pw.senderIsMember {
		// Rail members are not nodes: the sender is the member child id
		// derived from the group, and the signal catalog resolves through
		// the Button entry.
		senderID = sourcetrip.ButtonGroupChildID(senderNode.ID, pw.senderMemberIdx)
		senderType = "Button"
	}
	w := models.Wire{
		SenderID:        senderID,
		SenderType:      senderType,
		SignalName:      pw.signalName,
		Method:          pw.method,
		PassSignalParam: pw.passSignalParam,
		Args:            pw.args,
		OpenDialog:      pw.openDialog,
		Case:            pw.caseValue,
	}
	if len(pw.signalParamTypes) > 1 {
		w.SignalParamTypes = append([]string(nil), pw.signalParamTypes...)
	}
	// Package-level function: empty receiverVar sentinel — no widget receiver.
	if pw.receiverVar != "" {
		receiverNode, ok := nodes[pw.receiverVar]
		if !ok {
			return models.Wire{}, false
		}
		receiverEntry := builders[pw.receiverVar].entry
		w.ReceiverID = receiverNode.ID
		w.ReceiverType = receiverEntry.Type
	}
	known := false
	if entry := reg.Get(senderType); entry != nil {
		for _, sig := range entry.Signals {
			if sig.Name == pw.signalName {
				w.SignalParamType, known = sig.ParamType, true
				break
			}
		}
	}
	if !known && len(pw.signalParamTypes) == 1 {
		// Only the source says what a signal outside the catalog brings; without it a
		// save would write a closure that does not compile.
		w.SignalParamTypes = append([]string(nil), pw.signalParamTypes...)
	}
	return w, true
}

// dialogPageNameFromCtor extracts the dialog page name from a New<Name>
// constructor expression — a bare Ident (`NewTicketDetail`, same-package) or a
// SelectorExpr (`pages.NewTicketDetail`, cross-package). Returns ok=false for
// anything that isn't a New-prefixed constructor.
func dialogPageNameFromCtor(fun ast.Expr) (string, bool) {
	var ctorName string
	switch f := fun.(type) {
	case *ast.Ident:
		ctorName = f.Name
	case *ast.SelectorExpr:
		ctorName = f.Sel.Name
	default:
		return "", false
	}
	if !strings.HasPrefix(ctorName, "New") || ctorName == "New" {
		return "", false
	}
	return strings.TrimPrefix(ctorName, "New"), true
}

// decodeCaseGuard matches the discriminant guard a cased wire opens with —
// `if <param>.<Field> != <literal> { return }` — returning the literal's
// source text. The field and param names are not returned: the catalog's
// SignalCase owns them, and gowrite re-derives both on emit, so a hand-edited
// guard normalizes to the canonical shape on the next round trip.
func decodeCaseGuard(stmt ast.Stmt) (string, bool) {
	ifStmt, ok := stmt.(*ast.IfStmt)
	if !ok || ifStmt.Init != nil || ifStmt.Else != nil {
		return "", false
	}
	if ifStmt.Body == nil || len(ifStmt.Body.List) != 1 {
		return "", false
	}
	if ret, ok := ifStmt.Body.List[0].(*ast.ReturnStmt); !ok || len(ret.Results) != 0 {
		return "", false
	}
	cond, ok := ifStmt.Cond.(*ast.BinaryExpr)
	if !ok || cond.Op != token.NEQ {
		return "", false
	}
	sel, ok := cond.X.(*ast.SelectorExpr)
	if !ok {
		return "", false
	}
	if _, ok := sel.X.(*ast.Ident); !ok {
		return "", false
	}
	lit, ok := cond.Y.(*ast.BasicLit)
	if !ok {
		return "", false
	}
	return lit.Value, true
}

// isDrawerDismissStmt matches the trailing chrome statement of a drawer-shell
// nav closure — `<drawer>.Open = false` — where drawer is a known builder
// var. The Select call before it is the wire; the dismiss is chrome behavior
// dropped by design (single-statement Select is the canonical wire shape).
// Anything else (any other assignment, call, or target) is not a dismiss
// and the closure stays undecodable.
func isDrawerDismissStmt(stmt ast.Stmt, builders map[string]*nodeBuilder) bool {
	assign, ok := stmt.(*ast.AssignStmt)
	if !ok || len(assign.Lhs) != 1 || len(assign.Rhs) != 1 {
		return false
	}
	sel, ok := assign.Lhs[0].(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Open" {
		return false
	}
	root, ok := sel.X.(*ast.Ident)
	if !ok {
		return false
	}
	if _, ok := builders[root.Name]; !ok {
		return false
	}
	val, ok := assign.Rhs[0].(*ast.Ident)
	return ok && val.Name == "false"
}

// selectorRootPath unwinds a selector chain (v.Node.Record) to its root
// identifier and field path, outermost field last. ok is false when the chain
// contains anything but plain selectors over a plain identifier.
func selectorRootPath(e ast.Expr) (root string, path []string, ok bool) {
	switch x := e.(type) {
	case *ast.Ident:
		return x.Name, nil, true
	case *ast.SelectorExpr:
		r, p, ok := selectorRootPath(x.X)
		if !ok {
			return "", nil, false
		}
		return r, append(p, x.Sel.Name), true
	}
	return "", nil, false
}

// decodeMemberWireCall reads a `<group>.Button(i).Subscribe<Signal>(closure)`
// call — a wire from a ButtonGroup member — into a pendingWire addressed at
// the group builder with the member index attached. Members are not document
// nodes, so resolveWire maps the pair onto the member child id. False when
// the shape doesn't match (not a Button accessor on a ButtonGroup builder,
// non-literal index, or anything but a single closure arg).
func decodeMemberWireCall(funX ast.Expr, subscribeMethod string, args []ast.Expr, builders map[string]*nodeBuilder, pos token.Position) (pendingWire, bool) {
	access, ok := funX.(*ast.CallExpr)
	if !ok || len(args) != 1 {
		return pendingWire{}, false
	}
	sel, ok := access.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Button" {
		return pendingWire{}, false
	}
	groupIdent, ok := sel.X.(*ast.Ident)
	if !ok {
		return pendingWire{}, false
	}
	group, ok := builders[groupIdent.Name]
	if !ok || group.entry == nil || group.entry.Type != "ButtonGroup" {
		return pendingWire{}, false
	}
	if len(access.Args) != 1 {
		return pendingWire{}, false
	}
	idxLit, ok := access.Args[0].(*ast.BasicLit)
	if !ok || idxLit.Kind != token.INT {
		return pendingWire{}, false
	}
	idx, err := strconv.Atoi(idxLit.Value)
	if err != nil || idx < 0 {
		return pendingWire{}, false
	}
	fnLit, ok := args[0].(*ast.FuncLit)
	if !ok {
		return pendingWire{}, false
	}
	pw, ok := decodeWireCall(groupIdent.Name, subscribeMethod, fnLit, builders, pos)
	if !ok {
		return pendingWire{}, false
	}
	pw.senderIsMember = true
	pw.senderMemberIdx = idx
	return pw, true
}

// decodeWireCall reads a `<sender>.Subscribe<Signal>(func(...) { recv.Method(args) })`
// call into a pendingWire. The closure body must be exactly one ExprStmt of
// a method call on a known local var (sender, receiver, or the root), with an
// optional trailing drawer-dismiss (`drawer.Open = false`, dropped — see
// isDrawerDismissStmt) or a leading case guard. Args
// must be literals (int/float/string/bool) per wireDecodeLitArg. Returns
// false when the shape doesn't match — caller should fall through.
func decodeWireCall(senderVar, subscribeMethod string, fnLit *ast.FuncLit, builders map[string]*nodeBuilder, pos token.Position) (pendingWire, bool) {
	signal := strings.TrimPrefix(subscribeMethod, "Subscribe")
	if signal == "" || signal == subscribeMethod {
		return pendingWire{}, false
	}
	if _, ok := builders[senderVar]; !ok {
		return pendingWire{}, false
	}
	if fnLit.Body == nil {
		return pendingWire{}, false
	}
	// A cased wire opens with a discriminant guard before its one call:
	//   func(v inputs.RowActionEvent) { if v.Col != 3 { return }; recv.M(v.Row) }
	// Peel the guard off (stashing its literal) and decode the rest as usual.
	stmts := fnLit.Body.List
	caseValue := ""
	if len(stmts) == 2 {
		if v, ok := decodeCaseGuard(stmts[0]); ok {
			caseValue = v
			stmts = stmts[1:]
		} else if isDrawerDismissStmt(stmts[1], builders) {
			// A drawer-shell nav closure dismisses its temporary drawer
			// after navigating:
			//   func() { stack.Select(0); drawer.Open = false }
			// The Select call is the wire; the dismiss is chrome behavior
			// dropped by design (reskin synthesis and wire emit both
			// produce single-statement Select wires). Without this the
			// drawer template's nav wires never decode and title recovery
			// falls back to nav-container order.
			stmts = stmts[:1]
		}
	}
	if len(stmts) != 1 {
		return pendingWire{}, false
	}
	es, ok := stmts[0].(*ast.ExprStmt)
	if !ok {
		return pendingWire{}, false
	}
	call, ok := es.X.(*ast.CallExpr)
	if !ok {
		return pendingWire{}, false
	}
	// Collect the closure's parameter list. signalParamNames[i] is the
	// name of the i-th payload parameter (or "" for "_"), and
	// signalParamTypes[i] is its Go type. Used to (a) detect FromSignal
	// slots in the method call's args, and (b) reconstruct the wire's
	// SignalParamTypes for multi-payload signals.
	var signalParamNames []string
	var signalParamTypes []string
	if p := fnLit.Type.Params; p != nil {
		for _, field := range p.List {
			t := typeExprString(field.Type)
			if len(field.Names) == 0 {
				signalParamNames = append(signalParamNames, "")
				signalParamTypes = append(signalParamTypes, t)
				continue
			}
			for _, n := range field.Names {
				name := n.Name
				if name == "_" {
					name = ""
				}
				signalParamNames = append(signalParamNames, name)
				signalParamTypes = append(signalParamTypes, t)
			}
		}
	}
	// idxByName maps "v", "v0", "v1", ... back to their payload index.
	// Single-payload signals emit "v" so map that to index 0.
	idxByName := map[string]int{}
	for i, n := range signalParamNames {
		if n == "" {
			continue
		}
		idxByName[n] = i
	}
	// decodeFieldRef reads a payload-rooted selector chain as a FromSignal
	// slot. In a cased wire the first selector level is the case projection
	// (v.Row — the whole case payload the guard scoped this handler to), so
	// one level means the whole payload and two levels a field of it; in an
	// uncased wire one level is already a field projection (v.Key). Deeper
	// chains are rejected — the catalog can't re-derive them on emit.
	decodeFieldRef := func(e ast.Expr) (models.Arg, bool) {
		root, path, ok := selectorRootPath(e)
		if !ok {
			return models.Arg{}, false
		}
		idx, found := idxByName[root]
		if !found {
			return models.Arg{}, false
		}
		depth := len(path)
		if caseValue != "" {
			depth--
		}
		switch depth {
		case 0:
			return models.Arg{FromSignal: true, FromSignalIdx: idx}, true
		case 1:
			return models.Arg{FromSignal: true, FromSignalIdx: idx, FromSignalField: path[len(path)-1]}, true
		}
		return models.Arg{}, false
	}
	// decodeArgs walks call.Args, treating an Ident whose name maps to
	// idxByName as a FromSignal slot reading that payload index, a
	// payload-rooted selector (optionally inside a conversion) as a field
	// projection, and a payload-rooted record-map index + type assert as a
	// column projection. Everything else must be a literal. Returns
	// (nil, true) on no args, (args, false) on an undecodable expression.
	decodeArgs := func(callArgs []ast.Expr) ([]models.Arg, bool) {
		if len(callArgs) == 0 {
			return nil, true
		}
		out := make([]models.Arg, 0, len(callArgs))
		for _, a := range callArgs {
			if id, ok := a.(*ast.Ident); ok {
				if idx, found := idxByName[id.Name]; found {
					out = append(out, models.Arg{FromSignal: true, FromSignalIdx: idx})
					continue
				}
			}
			// Whole-payload / field projection: v.Row, v.Key, v.Row.Key.
			if sel, ok := a.(*ast.SelectorExpr); ok {
				if arg, ok := decodeFieldRef(sel); ok {
					out = append(out, arg)
					continue
				}
			}
			// Cast field projection: string(v.Key). The conversion name isn't
			// kept — the catalog's SignalField declaration owns the cast, and
			// gowrite re-derives it on emit, so a hand-edited cast normalizes.
			if conv, ok := a.(*ast.CallExpr); ok && len(conv.Args) == 1 {
				if _, isIdent := conv.Fun.(*ast.Ident); isIdent {
					if sel, ok := conv.Args[0].(*ast.SelectorExpr); ok {
						if arg, ok := decodeFieldRef(sel); ok && arg.FromSignalField != "" {
							out = append(out, arg)
							continue
						}
					}
				}
			}
			// Column projection: v.Node.Record["state"].(string). Only the
			// column name and asserted type are kept — the record path is the
			// catalog's (SignalEntry.Record), re-derived on emit.
			if ta, ok := a.(*ast.TypeAssertExpr); ok && ta.Type != nil {
				if ix, ok := ta.X.(*ast.IndexExpr); ok {
					if lit, ok := ix.Index.(*ast.BasicLit); ok && lit.Kind == token.STRING {
						if root, _, ok := selectorRootPath(ix.X); ok {
							if idx, found := idxByName[root]; found {
								if col, err := strconv.Unquote(lit.Value); err == nil {
									out = append(out, models.Arg{
										Type: typeExprString(ta.Type), FromSignal: true,
										FromSignalIdx: idx, FromSignalColumn: col,
									})
									continue
								}
							}
						}
					}
				}
			}
			arg, ok := wireDecodeLitArg(a)
			if !ok {
				return nil, false
			}
			out = append(out, arg)
		}
		return out, true
	}
	// PassSignalParam (legacy compact form) is true only for the
	// single-arg pass-through shape `func(v T) { method(v) }`. Anything
	// else uses per-slot FromSignal flags.
	legacyPassParam := len(signalParamNames) == 1 && signalParamNames[0] != "" && len(call.Args) == 1
	if legacyPassParam {
		if id, ok := call.Args[0].(*ast.Ident); !ok || id.Name != signalParamNames[0] {
			legacyPassParam = false
		}
	}
	// Open-dialog action: func(...) { <ctor>().OpenIn(host) }. The OpenIn
	// receiver is a constructor call (NewX() / pages.NewX()), not a known
	// local var, so this is matched before the widget-method / package-func
	// shapes below. The host arg and closure payload are discarded here — the
	// wire is reconstructed as OpenDialog=<name>; gowrite re-emits both.
	if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "OpenIn" {
		if ctorCall, ok := sel.X.(*ast.CallExpr); ok {
			if name, ok := dialogPageNameFromCtor(ctorCall.Fun); ok {
				return pendingWire{
					senderVar:        senderVar,
					signalName:       signal,
					openDialog:       name,
					signalParamTypes: signalParamTypes,
					caseValue:        caseValue,
					pos:              pos,
				}, true
			}
		}
	}
	// Record-scope drive: func(v RowActivated) {
	// databinding.SetRecordID(widget, string(v.Key)) }. The first arg
	// names a widget local; the rest decode as usual. Rebuilt as a
	// widget-method wire (ReceiverID + SetRecordID) so the connector
	// shows it; gowrite re-emits whichever form the receiver's type
	// calls for.
	if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "SetRecordID" {
		if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "databinding" && len(call.Args) == 2 {
			if wid, ok := call.Args[0].(*ast.Ident); ok {
				if _, ok := builders[wid.Name]; ok {
					if a, ok := decodeArgs(call.Args[1:]); ok {
						return pendingWire{
							senderVar:        senderVar,
							receiverVar:      wid.Name,
							signalName:       signal,
							method:           "SetRecordID",
							args:             a,
							signalParamTypes: signalParamTypes,
							caseValue:        caseValue,
							pos:              pos,
						}, true
					}
				}
			}
		}
	}
	// Package-level function call: func() { funcName(args) }
	if pkgFn, ok := call.Fun.(*ast.Ident); ok {
		var args []models.Arg
		if !legacyPassParam {
			a, ok := decodeArgs(call.Args)
			if !ok {
				return pendingWire{}, false
			}
			args = a
		}
		return pendingWire{
			senderVar:        senderVar,
			receiverVar:      "", // sentinel: bare function, not a widget receiver
			signalName:       signal,
			method:           pkgFn.Name,
			args:             args,
			passSignalParam:  legacyPassParam,
			signalParamTypes: signalParamTypes,
			caseValue:        caseValue,
			pos:              pos,
		}, true
	}
	// Widget method call: func() { receiver.Method(args) }
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return pendingWire{}, false
	}
	recvIdent, ok := sel.X.(*ast.Ident)
	if !ok {
		return pendingWire{}, false
	}
	if _, ok := builders[recvIdent.Name]; !ok {
		return pendingWire{}, false
	}
	var args []models.Arg
	if !legacyPassParam {
		a, ok := decodeArgs(call.Args)
		if !ok {
			return pendingWire{}, false
		}
		args = a
	}
	return pendingWire{
		senderVar:        senderVar,
		receiverVar:      recvIdent.Name,
		signalName:       signal,
		method:           sel.Sel.Name,
		args:             args,
		passSignalParam:  legacyPassParam,
		signalParamTypes: signalParamTypes,
		caseValue:        caseValue,
		pos:              pos,
	}, true
}

// materializeNode returns a fully-populated NodeJSON for varName, recursing
// into edges[varName] so every descendant's Children slice is wired before
// the parent captures it by value.
func materializeNode(varName string, nodes map[string]*models.NodeJSON, edges map[string][]string) models.NodeJSON {
	out := *nodes[varName]
	out.Children = nil
	for _, c := range edges[varName] {
		out.Children = append(out.Children, materializeNode(c, nodes, edges))
	}
	return out
}

// parseRootNode materialises the root nodeBuilder. The root has no
// constructor call in the file — its id is derived from the receiver type
// (models.ReceiverVarName) so it round-trips without an explicit literal.
// Its setters (recv.SetLayout(...), etc.) are run through the generic
// *core.BaseWidget parse path, the same one used for plain page-root
// BaseWidgets.
func parseRootNode(b *nodeBuilder) (string, map[string]interface{}, []sourcetrip.Drop, error) {
	id := models.ReceiverVarName(b.entry.Type)
	synthCall := &ast.CallExpr{
		Fun:  &ast.SelectorExpr{X: &ast.Ident{Name: "core"}, Sel: &ast.Ident{Name: "NewBaseWidget"}},
		Args: []ast.Expr{&ast.BasicLit{Kind: token.STRING, Value: strconv.Quote(id)}},
	}
	// Parse the root's own props against its round-trip slot: the Container
	// superset for a BaseWidget root (round-trips Variant/OverflowY), or the
	// embedded base's own slot (e.g. *dialogs.Dialog) for a rootable-base root.
	_, props, drops, err := sourcetrip.ParseWithDrops(catalog.RootRoundTripSlot(b.entry), synthCall, b.setters)
	if err != nil {
		return "", nil, nil, err
	}
	return id, props, drops, nil
}

// appendParse runs one builder through ParseWithDrops, appending what it
// skipped to drops (source order is preserved: builders materialise in
// declaration order).
func appendParse(typeName string, call *ast.CallExpr, setters []sourcetrip.SetterCall, drops []sourcetrip.Drop) (string, map[string]interface{}, []sourcetrip.Drop, error) {
	id, props, d, err := sourcetrip.ParseWithDrops(typeName, call, setters)
	if err != nil {
		return "", nil, drops, err
	}
	return id, props, append(drops, d...), nil
}

// detectRootBaseKey inspects the sibling <stem>.go for the receiver struct's
// embedded base type and returns its registry key when it is a rootable base
// garnish supports as a document root (e.g. "*dialogs.Dialog"). Returns "" for
// the default *core.BaseWidget root, when the sibling is absent/unparseable,
// or when the embedded base isn't rootable. Best-effort: a missing sibling
// (e.g. an in-memory ParseSource in tests) is not an error.
func detectRootBaseKey(glimmerPath, typeName string) string {
	siblingPath := strings.TrimSuffix(glimmerPath, ".glimmer.go") + ".go"
	if siblingPath == glimmerPath {
		return ""
	}
	src, err := os.ReadFile(siblingPath)
	if err != nil {
		return ""
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, siblingPath, src, parser.SkipObjectResolution)
	if err != nil {
		return ""
	}
	for _, d := range file.Decls {
		gd, ok := d.(*ast.GenDecl)
		if !ok || gd.Tok != token.TYPE {
			continue
		}
		for _, spec := range gd.Specs {
			ts, ok := spec.(*ast.TypeSpec)
			if !ok || ts.Name == nil || ts.Name.Name != typeName {
				continue
			}
			st, ok := ts.Type.(*ast.StructType)
			if !ok || st.Fields == nil {
				continue
			}
			for _, f := range st.Fields.List {
				if len(f.Names) != 0 {
					continue // not an embedded field
				}
				if key := embeddedFieldKey(f.Type); key != "" && catalog.IsRootableBase(key) {
					return key
				}
			}
		}
	}
	return ""
}

// embeddedFieldKey converts an embedded struct field type expression of the
// form *pkg.Type into the registry key "*pkg.Type". Returns "" for any other
// shape (e.g. *core.BaseWidget yields "*core.BaseWidget", a non-rootable base
// the caller filters out).
func embeddedFieldKey(e ast.Expr) string {
	star, ok := e.(*ast.StarExpr)
	if !ok {
		return ""
	}
	sel, ok := star.X.(*ast.SelectorExpr)
	if !ok || sel.X == nil || sel.Sel == nil {
		return ""
	}
	pkg, ok := sel.X.(*ast.Ident)
	if !ok {
		return ""
	}
	return "*" + pkg.Name + "." + sel.Sel.Name
}

// handleAssign processes a top-level assignment statement inside Build().
// Two flavours land here:
//   - DEFINE (`v := <qualifier>.NewX(...)`) — registers a new builder.
//   - ASSIGN (`v.Field = expr` or the deeper `v.Base().Hints.X.Y = N`) —
//     appends a SetterCall (or updates the hints sub-map) on an existing
//     builder.
func handleAssign(fset *token.FileSet, s *ast.AssignStmt, reg *catalog.Registry, builders map[string]*nodeBuilder, order *[]string, skip map[string]bool, samePkg func(string) bool, rn recvRename) error {
	if s.Tok == token.DEFINE {
		return handleDefine(fset, s, reg, builders, order, skip, samePkg, rn)
	}
	if s.Tok != token.ASSIGN {
		return fmt.Errorf("unsupported assignment operator %s", s.Tok)
	}
	if len(s.Lhs) != 1 || len(s.Rhs) != 1 {
		return fmt.Errorf("expected single-target assignment")
	}
	sel, ok := s.Lhs[0].(*ast.SelectorExpr)
	if !ok {
		return fmt.Errorf("expected v.Field = ..., got LHS %T", s.Lhs[0])
	}
	// Plain v.Field = expr — record as a setter on v. (Sizing hints are
	// emitted as SetFixedSize/SetStretch method calls, handled by the
	// expr-statement path, not assignments.)
	id, ok := sel.X.(*ast.Ident)
	if !ok {
		return fmt.Errorf("expected v.Field = ..., got chained LHS")
	}
	b, ok := builders[id.Name]
	if !ok {
		return fmt.Errorf("assignment to unknown widget %q", id.Name)
	}
	if b.opaque {
		text, err := rn.render(fset, s.Rhs[0], false)
		if err != nil {
			return fmt.Errorf("%s: cannot render value: %v", sel.Sel.Name, err)
		}
		b.opaqueCalls = append(b.opaqueCalls, sel.Sel.Name+" = "+text)
		return nil
	}
	// Per-state style assignment (Button.NormalStyle = &render.Style{…}, etc.).
	// Decode it the same way SetStyle is, into a per-state sub-map keyed by the
	// prop name, so it round-trips losslessly rather than being dropped as an
	// unknown field by the generic setter path.
	if isStateStyleField(sel.Sel.Name) {
		if sm, err := decodeStyleArg(s.Rhs[0]); err == nil {
			if b.stateStyles == nil {
				b.stateStyles = map[string]map[string]interface{}{}
			}
			b.stateStyles[lowerFirst(sel.Sel.Name)] = sm
			return nil
		}
		// Fall through to the generic setter if the RHS isn't a Style literal.
	}
	b.setters = append(b.setters, sourcetrip.SetterCall{
		Name:     sel.Sel.Name,
		Args:     []ast.Expr{s.Rhs[0]},
		IsAssign: true,
		Pos:      fset.Position(s.Pos()),
	})
	return nil
}

// isStateStyleField reports whether name is one of Button's per-state
// *render.Style fields, which round-trip as their own style sub-map.
func isStateStyleField(name string) bool {
	switch name {
	case "NormalStyle", "HoverStyle", "PressStyle", "CheckedHoverStyle", "CheckedPressStyle":
		return true
	}
	return false
}

// countAddButton returns how many ButtonGroup members b has accumulated so
// far (the bare-statement "addButton" setters), i.e. the index the next one
// will get.
func countAddButton(b *nodeBuilder) int {
	n := 0
	for _, s := range b.setters {
		if s.Name == "addButton" {
			n++
		}
	}
	return n
}

// handleDefine registers a new nodeBuilder for `v := <qualifier>.NewX(...)`,
// or — for `v := <bg>.AddButton("id", "Label")` — an alias builder pointing
// at the ButtonGroup member that line creates (so a following v.SetStartIcon
// / v.SubscribeClicked folds into that member).
func handleDefine(fset *token.FileSet, s *ast.AssignStmt, reg *catalog.Registry, builders map[string]*nodeBuilder, order *[]string, skip map[string]bool, samePkg func(string) bool, rn recvRename) error {
	if len(s.Lhs) != 1 || len(s.Rhs) != 1 {
		return fmt.Errorf("expected `v := glimmer.NewX(...)`")
	}
	id, ok := s.Lhs[0].(*ast.Ident)
	if !ok {
		return fmt.Errorf("LHS must be a bare identifier")
	}
	call, ok := s.Rhs[0].(*ast.CallExpr)
	if !ok {
		return fmt.Errorf("RHS must be a glimmer constructor call")
	}
	if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "AddButton" {
		if parentIdent, ok := sel.X.(*ast.Ident); ok {
			if parent, ok := builders[parentIdent.Name]; ok {
				idx := countAddButton(parent)
				parent.setters = append(parent.setters, sourcetrip.SetterCall{
					Name: "addButton", Args: call.Args, Pos: fset.Position(s.Pos()),
				})
				if _, dup := builders[id.Name]; dup {
					return fmt.Errorf("duplicate variable name %q", id.Name)
				}
				builders[id.Name] = &nodeBuilder{
					varName: id.Name, aliasParent: parentIdent.Name, aliasIdx: idx,
					pos: fset.Position(s.Pos()),
				}
				return nil
			}
		}
	}
	name, err := glimmerCallName(call)
	if err != nil {
		return err
	}
	if name == "NewFilterBar" {
		// Generated scaffolding: gowrite emits a FilterBar above each bound
		// table (emitFilterBarBefore) and re-synthesises it from the dataset on
		// every save. It is not a user-authored widget node and has no catalog
		// entry, so skip it on read; its AddChild edge is pruned by the same
		// skip set before the materialise pass.
		skip[id.Name] = true
		return nil
	}
	// A shape constructor builds its base type with one field set:
	// NewCircularProgress is a ProgressBar with Form = ProgressCircular,
	// NewTable / NewList a Tree with the TreeTable / TreeList variant. Read it
	// through the base type's parse (both take a single id arg) and flag the
	// builder, which sets the field and records the constructor.
	shapeCtor, isShape := sourcetrip.LookupShapeCtor(name)
	if isShape {
		name = shapeCtor.Canonical
	}
	// Alert, AlertGroup and Snackbar retired in favour of NotificationList
	// (see notice_legacy.go): documents saved before the removal call one
	// of the three retired constructors. Map it to NewNotificationList and
	// flag the builder so the materialise pass runs migrateLegacyNotice
	// instead of the generic catalog-schema parse — the retired types have
	// no catalog entry (and so no widgetschema) any more to parse against.
	var legacyKind legacyNoticeKind
	switch name {
	case "NewAlert":
		legacyKind = legacyAlert
		name = "NewNotificationList"
	case "NewAlertGroup":
		legacyKind = legacyAlertGroup
		name = "NewNotificationList"
	case "NewSnackbar":
		legacyKind = legacySnackbar
		name = "NewNotificationList"
	}
	// NewSwitchGroup(id, labels...) is the code-built form of the Switch
	// variant (first option selected, no none state): map it to
	// NewButtonGroup, apply the Switch variant and add one synthetic member
	// per label (a one-way normalisation on save, like NewSplitButton). The
	// labels ride synthetic addButtons (member ids re-derive on emit); the
	// variant rides an ordinary setter, so the rail stays editable and
	// round-trips through the ButtonGroup parse.
	var switchLabels []string
	isSwitchPreset := name == "NewSwitchGroup"
	if isSwitchPreset {
		name = "NewButtonGroup"
		for _, a := range call.Args[1:] {
			lit, ok := a.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return fmt.Errorf("NewSwitchGroup: labels must be string literals")
			}
			s, err := strconv.Unquote(lit.Value)
			if err != nil {
				return fmt.Errorf("NewSwitchGroup: bad label literal %s", lit.Value)
			}
			switchLabels = append(switchLabels, s)
		}
	}
	// NewSplitButton(id, label, items...) is the code-built form of the Split
	// variant: map it to NewButtonGroup, apply the Split variant and add one
	// synthetic member per label (a one-way normalisation on save).
	isSplitPreset := name == "NewSplitButton"
	if isSplitPreset {
		name = "NewButtonGroup"
		if len(call.Args) < 2 {
			return fmt.Errorf("NewSplitButton: needs an id and a label")
		}
		for _, a := range call.Args[1:] {
			lit, ok := a.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return fmt.Errorf("NewSplitButton: labels must be string literals")
			}
			s, err := strconv.Unquote(lit.Value)
			if err != nil {
				return fmt.Errorf("NewSplitButton: bad label literal %s", lit.Value)
			}
			switchLabels = append(switchLabels, s)
		}
	}
	// NewToggleButtonGroup retired in favour of a Segmented ButtonGroup
	// (see migrateLegacySegmented): a saved design still calls the old
	// constructor with its Options / Mode / Orientation / Size /
	// SelectedIndex. Map the constructor to NewButtonGroup and flag the
	// builder so the materialise pass rewrites those setters into members
	// plus the Segmented variant and the active index instead of the
	// generic ButtonGroup parse — which knows none of the old names.
	isLegacyToggle := name == "NewToggleButtonGroup"
	if isLegacyToggle {
		name = "NewButtonGroup"
	}
	entry := reg.LookupByConstructor(name)
	if entry == nil {
		if _, bare := call.Fun.(*ast.Ident); bare && samePkg(name) {
			return defineOpaque(fset, s, id.Name, name, call, builders, order, rn)
		}
		return fmt.Errorf("no catalog entry registered for constructor %q", name)
	}
	if _, dup := builders[id.Name]; dup {
		return fmt.Errorf("duplicate variable name %q", id.Name)
	}
	builders[id.Name] = &nodeBuilder{
		varName:       id.Name,
		entry:         entry,
		call:          call,
		pos:           fset.Position(s.Pos()),
		shapeCtor:     shapeCtor,
		legacyKind:    legacyKind,
		legacySegment: isLegacyToggle,
	}
	*order = append(*order, id.Name)
	if isSplitPreset {
		b := builders[id.Name]
		for i, l := range switchLabels {
			b.setters = append(b.setters, sourcetrip.SetterCall{
				Name: "addButton",
				Args: []ast.Expr{
					&ast.BasicLit{Kind: token.STRING, Value: strconv.Quote(fmt.Sprintf("%s-%d", id.Name, i))},
					&ast.BasicLit{Kind: token.STRING, Value: strconv.Quote(l)},
				},
				Pos: fset.Position(s.Pos()),
			})
		}
		b.setters = append(b.setters, sourcetrip.SetterCall{
			Name:     "VariantName",
			Args:     []ast.Expr{&ast.BasicLit{Kind: token.STRING, Value: strconv.Quote("Split")}},
			IsAssign: true,
			Pos:      fset.Position(s.Pos()),
		})
	}
	if isSwitchPreset {
		b := builders[id.Name]
		for i, l := range switchLabels {
			b.setters = append(b.setters, sourcetrip.SetterCall{
				Name: "addButton",
				Args: []ast.Expr{
					&ast.BasicLit{Kind: token.STRING, Value: strconv.Quote(fmt.Sprintf("%s-opt-%d", id.Name, i))},
					&ast.BasicLit{Kind: token.STRING, Value: strconv.Quote(l)},
				},
				Pos: fset.Position(s.Pos()),
			})
		}
		b.setters = append(b.setters, sourcetrip.SetterCall{
			Name:     "VariantName",
			Args:     []ast.Expr{&ast.BasicLit{Kind: token.STRING, Value: strconv.Quote("Switch")}},
			IsAssign: true,
			Pos:      fset.Position(s.Pos()),
		})
	}
	return nil
}

// isLegacyRadioSegmented reports whether a RadioButton builder wears the
// retired Segmented variant — NewRadioButton(...) followed by
// ApplyVariant(x, "RadioButton", "Segmented") — so the materialise pass
// rewrites it into a Segmented ButtonGroup like a NewToggleButtonGroup
// (see migrateLegacySegmented). A Ring (or variant-less) RadioButton still
// reads as RadioButton.
func isLegacyRadioSegmented(b *nodeBuilder) bool {
	if b == nil || b.entry == nil || b.entry.Type != "RadioButton" {
		return false
	}
	for _, s := range b.setters {
		if s.Name == "VariantName" && len(s.Args) == 1 {
			if v, ok := legacyBasicStringLit(s.Args[0]); ok && v == "Segmented" {
				return true
			}
		}
		// The typed-enum spelling of the same marker
		// (r.Variant = inputs.RadioSegmented).
		if s.IsAssign && s.Name == "Variant" && len(s.Args) == 1 {
			if legacySelName(s.Args[0]) == "RadioSegmented" {
				return true
			}
		}
	}
	return false
}

// appendParseLegacySegment materialises a retired segmented builder
// (NewToggleButtonGroup, or a Segmented RadioButton) as a ButtonGroup node:
// the old setters are rewritten into members plus the Segmented variant and
// the active index (see migrateLegacySegmented) and parsed against the
// ButtonGroup entry. Anything the mapping does not model (Color, TextColor,
// Descriptions, ...) is a reported drop — never silently lost, and never
// carried verbatim, since the old field lines would not compile against
// ButtonGroup.
func appendParseLegacySegment(b *nodeBuilder, reg *catalog.Registry, drops []sourcetrip.Drop) (string, map[string]interface{}, []sourcetrip.Drop, error) {
	entry := b.entry
	if entry == nil || entry.Type != "ButtonGroup" {
		entry = reg.LookupByConstructor("NewButtonGroup")
		if entry == nil {
			return "", nil, drops, fmt.Errorf("no catalog entry registered for constructor %q", "NewButtonGroup")
		}
	}
	// The ButtonGroup parse models no positional options: a nil (or
	// otherwise non-literal) second arg would otherwise land in
	// props["Variant"] — selName reads the bare "nil" ident. Drop it; a
	// composite options literal stays for migrateLegacySegmented.
	if b.call != nil && len(b.call.Args) > 1 {
		if _, ok := b.call.Args[1].(*ast.CompositeLit); !ok {
			b.call.Args = b.call.Args[:1]
		}
	}
	setters, extra := migrateLegacySegmented(b)
	b.setters = setters
	drops = append(drops, extra...)
	return appendParse(entry.ConstructKey(), b.call, setters, drops)
}

// legacyStringSlice decodes a []string composite literal into its elements.
func legacyStringSlice(lit *ast.CompositeLit) ([]string, bool) {
	var out []string
	for _, el := range lit.Elts {
		s, err := wireStringLit(el)
		if err != nil {
			return nil, false
		}
		out = append(out, s)
	}
	return out, true
}

// legacySegmentedSize maps a retired SelectableSize const onto the
// ButtonGroup Size const the writer emits.
var legacySegmentedSize = map[string]string{
	"SelectableSizeSmall":  "ButtonSizeSmall",
	"SelectableSizeMedium": "ButtonSizeMedium",
	"SelectableSizeLarge":  "ButtonSizeLarge",
}

// migrateLegacySegmented rewrites a retired segmented builder's setters into
// their ButtonGroup equivalents: one synthetic addButton per option (member
// ids re-derive on emit, as with NewSwitchGroup), the Segmented (or, for
// Mode Multi, SegmentedMulti) variant, Vertical for a vertical rail, the
// matching ButtonSize, and SetActive for the selected index. Options may
// ride the constructor positionally (NewToggleButtonGroup(id, opts),
// NewRadioButton(id, opts)) or the Options assign; the last of them is the
// members, as in Go, where the assign replaces what the constructor set.
// Setters the mapping does not model are stripped and reported as drops.
func migrateLegacySegmented(b *nodeBuilder) ([]sourcetrip.SetterCall, []sourcetrip.Drop) {
	var out []sourcetrip.SetterCall
	var drops []sourcetrip.Drop
	report := func(s sourcetrip.SetterCall, reason sourcetrip.DropReason) {
		stmt := s.Name + "(…)"
		if s.IsAssign {
			stmt = s.Name + " = …"
		}
		drops = append(drops, sourcetrip.Drop{Pos: s.Pos, Stmt: stmt, Reason: reason})
	}
	members := 0
	// setOptions makes opts the members: an Options assign replaces the
	// members the constructor (or an earlier assign) gave, so the
	// synthetic addButtons gathered so far are dropped first.
	setOptions := func(opts []string, pos token.Position) {
		kept := out[:0]
		for _, s := range out {
			if s.Name != "addButton" {
				kept = append(kept, s)
			}
		}
		out, members = kept, 0
		for _, o := range opts {
			out = append(out, sourcetrip.SetterCall{
				Name: "addButton",
				Args: []ast.Expr{
					&ast.BasicLit{Kind: token.STRING, Value: strconv.Quote(fmt.Sprintf("%s-opt-%d", b.varName, members))},
					&ast.BasicLit{Kind: token.STRING, Value: strconv.Quote(o)},
				},
				Pos: pos,
			})
			members++
		}
	}
	// Options may ride the constructor positionally. A nil or unreadable
	// second arg is ignored: the ButtonGroup parse models no positional
	// options, and an unreadable one is covered by the Options-assign
	// path (or absent entirely).
	if b.call != nil && len(b.call.Args) > 1 {
		if lit, ok := b.call.Args[1].(*ast.CompositeLit); ok {
			if opts, ok := legacyStringSlice(lit); ok {
				setOptions(opts, b.pos)
			}
		}
	}
	multi, haveVariant := false, false
	for _, s := range b.setters {
		switch {
		case s.IsAssign && s.Name == "Options" && len(s.Args) == 1:
			if lit, ok := s.Args[0].(*ast.CompositeLit); ok {
				if opts, ok := legacyStringSlice(lit); ok {
					setOptions(opts, s.Pos)
					continue
				}
			}
			report(s, sourcetrip.DropBadValue)
		case s.IsAssign && s.Name == "SelectedIndex" && len(s.Args) == 1:
			if n, ok := legacyIntLit(s.Args[0]); ok {
				out = append(out, sourcetrip.SetterCall{
					Name: "SetActive",
					Args: []ast.Expr{&ast.BasicLit{Kind: token.INT, Value: strconv.Itoa(n)}},
					Pos:  s.Pos,
				})
				continue
			}
			report(s, sourcetrip.DropBadValue)
		case s.IsAssign && s.Name == "Mode" && len(s.Args) == 1:
			// selection.Single / selection.None read as Segmented, Multi
			// as SegmentedMulti.
			switch legacySelName(s.Args[0]) {
			case "Multi":
				multi = true
			case "Single", "None":
			default:
				report(s, sourcetrip.DropBadValue)
			}
		case s.IsAssign && s.Name == "Orientation" && len(s.Args) == 1:
			switch legacySelName(s.Args[0]) {
			case "SelectableOrientationVertical":
				out = append(out, sourcetrip.SetterCall{
					Name:     "Vertical",
					Args:     []ast.Expr{&ast.Ident{Name: "true"}},
					IsAssign: true,
					Pos:      s.Pos,
				})
			case "SelectableOrientationHorizontal":
			default:
				report(s, sourcetrip.DropBadValue)
			}
		case s.IsAssign && s.Name == "Size" && len(s.Args) == 1:
			if mapped, ok := legacySegmentedSize[legacySelName(s.Args[0])]; ok {
				out = append(out, sourcetrip.SetterCall{
					Name: "SetSize",
					Args: []ast.Expr{&ast.SelectorExpr{X: ast.NewIdent("theme"), Sel: ast.NewIdent(mapped)}},
					Pos:  s.Pos,
				})
				continue
			}
			report(s, sourcetrip.DropBadValue)
		case s.IsAssign && s.Name == "VariantName" && len(s.Args) == 1:
			// The Segmented marker itself (from ApplyVariant); kept so the
			// node lands on the ButtonGroup Segmented variant.
			if v, ok := legacyBasicStringLit(s.Args[0]); ok && v == "Segmented" {
				out = append(out, s)
				haveVariant = true
				continue
			}
			report(s, sourcetrip.DropBadValue)
		case s.IsAssign && s.Name == "Variant" && len(s.Args) == 1:
			// The typed-enum spelling of the Segmented marker
			// (r.Variant = inputs.RadioSegmented); consumed, never
			// re-emitted in the old form.
			if legacySelName(s.Args[0]) == "RadioSegmented" {
				haveVariant = true
				continue
			}
			report(s, sourcetrip.DropBadValue)
		case !s.IsAssign && strings.HasPrefix(s.Name, "Subscribe"):
			// A bare-ident subscribe is wiring, not a setter: it belongs to
			// the wire model, so an unmodelled one stays a reported drop
			// rather than riding along as opaque text.
			report(s, sourcetrip.DropUnmodelledWire)
		default:
			report(s, sourcetrip.DropUnknownField)
		}
	}
	if !haveVariant {
		variant := "Segmented"
		if multi {
			variant = "SegmentedMulti"
		}
		out = append(out, sourcetrip.SetterCall{
			Name:     "VariantName",
			Args:     []ast.Expr{&ast.BasicLit{Kind: token.STRING, Value: strconv.Quote(variant)}},
			IsAssign: true,
			Pos:      b.pos,
		})
	}
	return out, drops
}

// opaqueEntry is the stand-in catalog entry opaque builders carry so the
// materialise and wire passes can read entry.Type like any other node's. It
// is never registered: no palette, no constructor lookup resolves to it.
var opaqueEntry = &catalog.Entry{Type: sourcetrip.OpaqueType}

// defineOpaque records `v := Callee(args)` as an opaque builder: the call is
// kept as text (the call key) rather than parsed against a catalog schema.
func defineOpaque(fset *token.FileSet, s *ast.AssignStmt, varName, callee string, call *ast.CallExpr, builders map[string]*nodeBuilder, order *[]string, rn recvRename) error {
	if _, dup := builders[varName]; dup {
		return fmt.Errorf("duplicate variable name %q", varName)
	}
	// Two locals that normalise to one id ("_x" and "x") would merge on the
	// next save: refuse them like a duplicate.
	for other, ob := range builders {
		if ob.opaque && catalog.VarName(other) == catalog.VarName(varName) {
			return fmt.Errorf("variable names %q and %q name the same widget id %q", other, varName, catalog.VarName(varName))
		}
	}
	// The call may compute the child's id from the receiver's
	// (newStrip(c.ID() + ".strip")): keep it under the emitter's receiver name.
	callKey, err := rn.render(fset, call, true)
	if err != nil {
		return fmt.Errorf("%s: cannot render call: %v", callee, err)
	}
	builders[varName] = &nodeBuilder{
		varName: varName,
		entry:   opaqueEntry,
		call:    call,
		pos:     fset.Position(s.Pos()),
		opaque:  true,
		callee:  callee,
		callKey: callKey,
	}
	*order = append(*order, varName)
	return nil
}

// isTreeEdgeCall reports whether method adds a child under an opaque node;
// those keep their normal parse (an edge) rather than being carried as text.
func isTreeEdgeCall(method string) bool {
	return method == "AddChild"
}

// isOpaqueSizeCall reports whether a size-setter call must be preserved
// verbatim rather than modelled as ints. SetMinSize/SetMaxSize always
// qualify (no hints path models them); SetFixedSize and SetIconSize qualify
// only when an argument is not an int literal, so literal sizes keep flowing
// into the values the inspector reads.
func isOpaqueSizeCall(name string, args []ast.Expr) bool {
	if name == "SetIconSize" {
		return len(args) == 1 && !isIntLitArg(args[0])
	}
	if len(args) != 2 {
		return false
	}
	switch name {
	case "SetMinSize", "SetMaxSize":
		return true
	case "SetFixedSize":
		return !isIntLitArg(args[0]) || !isIntLitArg(args[1])
	}
	return false
}

// isIntLitArg mirrors sourcetrip.intLit's accepted shapes (an int literal,
// optionally negated) without importing the unexported helper.
func isIntLitArg(e ast.Expr) bool {
	if u, ok := e.(*ast.UnaryExpr); ok && u.Op == token.SUB {
		return isIntLitArg(u.X)
	}
	bl, ok := e.(*ast.BasicLit)
	return ok && bl.Kind == token.INT
}

// isAppShell reports whether b builds an inputs.AppShell.
func isAppShell(b *nodeBuilder) bool {
	return b != nil && b.entry != nil && b.entry.Type == "AppShell"
}

// decodeShellAreaFill records `v.Brand().AddChild(x)` (and Header / Actions)
// on an AppShell v as a parent-child edge, with a synthetic "shellArea" setter
// on the child naming the area so the writer re-emits the same call. done is
// false when the call is not of that shape.
func decodeShellAreaFill(fset *token.FileSet, call *ast.CallExpr, sel *ast.SelectorExpr, builders map[string]*nodeBuilder, edges map[string][]string) (done bool, err error) {
	if sel.Sel.Name != "AddChild" {
		return false, nil
	}
	areaCall, ok := sel.X.(*ast.CallExpr)
	if !ok || len(areaCall.Args) != 0 {
		return false, nil
	}
	areaSel, ok := areaCall.Fun.(*ast.SelectorExpr)
	if !ok {
		return false, nil
	}
	var area string
	switch areaSel.Sel.Name {
	case "Brand":
		area = "brand"
	case "Header":
		area = "header"
	case "Actions":
		area = "actions"
	default:
		return false, nil
	}
	shell, ok := areaSel.X.(*ast.Ident)
	if !ok || !isAppShell(builders[shell.Name]) {
		return false, nil
	}
	if len(call.Args) != 1 {
		return false, fmt.Errorf("%s().AddChild: want 1 arg (widget), got %d", areaSel.Sel.Name, len(call.Args))
	}
	child, ok := call.Args[0].(*ast.Ident)
	if !ok {
		return false, fmt.Errorf("%s().AddChild: argument must be a bare identifier", areaSel.Sel.Name)
	}
	childBuilder, ok := builders[child.Name]
	if !ok {
		return false, fmt.Errorf("%s().AddChild(%s): widget not yet declared", areaSel.Sel.Name, child.Name)
	}
	edges[shell.Name] = append(edges[shell.Name], child.Name)
	childBuilder.setters = append(childBuilder.setters, syntheticAssign(fset, call, "shellArea",
		&ast.BasicLit{Kind: token.STRING, Value: strconv.Quote(area)}))
	return true, nil
}

// syntheticAssign is a setter goread injects on a child builder to carry what
// the parent's edge call said about that child.
func syntheticAssign(fset *token.FileSet, call *ast.CallExpr, name string, arg ast.Expr) sourcetrip.SetterCall {
	return sourcetrip.SetterCall{Name: name, Args: []ast.Expr{arg}, IsAssign: true, Pos: fset.Position(call.Pos())}
}

// attachPageBadge records shell.SetPageBadgeCount(i, n) on page i's child
// builder. It reports false, recording nothing, when shell is not an AppShell,
// either argument is not an int literal, or page i has not been added.
func attachPageBadge(fset *token.FileSet, call *ast.CallExpr, shell *nodeBuilder, shellVar string, builders map[string]*nodeBuilder, edges map[string][]string) bool {
	if !isAppShell(shell) || len(call.Args) != 2 || !isIntLitArg(call.Args[0]) || !isIntLitArg(call.Args[1]) {
		return false
	}
	lit, ok := call.Args[0].(*ast.BasicLit)
	if !ok {
		return false
	}
	index, err := strconv.Atoi(lit.Value)
	if err != nil {
		return false
	}
	page := 0
	for _, childVar := range edges[shellVar] {
		child := builders[childVar]
		if !slices.ContainsFunc(child.setters, func(s sourcetrip.SetterCall) bool { return s.Name == "pageTitle" }) {
			continue
		}
		if page == index {
			child.setters = append(child.setters, syntheticAssign(fset, call, "pageBadge", call.Args[1]))
			return true
		}
		page++
	}
	return false
}

// handleCallStmt processes a method-call statement inside Build():
//   - v.AddChild(c) records a parent-child edge.
//   - v.SetStyle(&glimmer.Style{...}) decodes into the style sub-map.
//   - v.Subscribe<Signal>(func(...) { recv.Method(args) }) is recorded as a
//     pending wire (closure form only; the bare-ident form is a sourcetrip
//     prop handled below in the generic-setter fall-through).
//   - any other v.Method(args...) becomes a SetterCall on v.
func handleCallStmt(fset *token.FileSet, call *ast.CallExpr, builders map[string]*nodeBuilder, edges map[string][]string, pending *[]pendingWire, rn recvRename) error {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return fmt.Errorf("expected v.Method(...) call, got %T", call.Fun)
	}
	// catalog.ApplyVariant(w, "Base", "Name") is the emitted variant application
	// (a package-qualified call, not a v.Method call). Record it as a synthetic
	// `w.VariantName = "Name"` assign so sourcetrip's generic field path routes
	// it to props["VariantName"] (the unified variant selector).
	if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "catalog" && sel.Sel.Name == "ApplyVariant" && len(call.Args) == 3 {
		wIdent, ok := call.Args[0].(*ast.Ident)
		if !ok {
			return fmt.Errorf("catalog.ApplyVariant: first arg must be a widget ident")
		}
		vb, ok := builders[wIdent.Name]
		if !ok {
			return fmt.Errorf("catalog.ApplyVariant on unknown widget %q", wIdent.Name)
		}
		vb.setters = append(vb.setters, sourcetrip.SetterCall{
			Name: "VariantName", Args: []ast.Expr{call.Args[2]}, IsAssign: true, Pos: fset.Position(call.Pos()),
		})
		return nil
	}
	// Area-fill edges on an AppShell: `shell.Brand().AddChild(x)` (and
	// Header/Actions) attach x to that chrome area.
	if done, err := decodeShellAreaFill(fset, call, sel, builders, edges); done || err != nil {
		return err
	}
	recvExpr := sel.X
	// `v.Base().SetVisible(false)`: Base() returns the widget's own base,
	// so the call reads as `v.SetVisible(false)`.
	if bc, isCall := recvExpr.(*ast.CallExpr); isCall && len(bc.Args) == 0 {
		if bs, isSel := bc.Fun.(*ast.SelectorExpr); isSel && bs.Sel.Name == "Base" && sel.Sel.Name == "SetVisible" {
			if _, isId := bs.X.(*ast.Ident); isId {
				recvExpr = bs.X
			}
		}
	}
	id, ok := recvExpr.(*ast.Ident)
	if !ok {
		// `<group>.Button(i).Subscribe<Signal>(closure)` — a wire from a rail
		// member. Members are not document nodes (their runtime buttons are
		// built from the group's member list), so the sender resolves to the
		// member child id on materialise. Falls through to the chained-call
		// error when the shape doesn't match.
		if pw, ok := decodeMemberWireCall(sel.X, sel.Sel.Name, call.Args, builders, fset.Position(call.Pos())); ok {
			*pending = append(*pending, pw)
			return nil
		}
		return fmt.Errorf("expected v.Method(...), got chained call")
	}
	b, ok := builders[id.Name]
	if !ok {
		return fmt.Errorf("call on unknown widget %q", id.Name)
	}
	// A call on a ButtonGroup-member alias (`b := bg.AddButton(...)` then
	// `b.SetStartIcon(...)`) folds into the parent group's member at
	// aliasIdx, prefixed so parseSpecialMethod can route it.
	if b.aliasParent != "" {
		parent, ok := builders[b.aliasParent]
		if !ok {
			return fmt.Errorf("member alias %q has no parent %q", id.Name, b.aliasParent)
		}
		args := append([]ast.Expr{&ast.BasicLit{Kind: token.INT, Value: strconv.Itoa(b.aliasIdx)}}, call.Args...)
		parent.setters = append(parent.setters, sourcetrip.SetterCall{
			Name: "member:" + sel.Sel.Name, Args: args, Pos: fset.Position(call.Pos()),
		})
		return nil
	}
	// An opaque node's setters and methods are not interpreted: keep every
	// call but the tree edges verbatim so a save writes them back unchanged.
	if b.opaque && !isTreeEdgeCall(sel.Sel.Name) {
		rendered := make([]string, 0, len(call.Args))
		for _, arg := range call.Args {
			text, err := rn.render(fset, arg, false)
			if err != nil {
				return fmt.Errorf("%s: cannot render argument: %v", sel.Sel.Name, err)
			}
			rendered = append(rendered, text)
		}
		b.opaqueCalls = append(b.opaqueCalls, sel.Sel.Name+"("+strings.Join(rendered, ", ")+")")
		return nil
	}
	// Closure-form subscribe — record as a pending wire. The bare-ident
	// `btn.SubscribeClicked(funcName)` shape stays a sourcetrip setter
	// (Button's onClick prop accumulates those).
	if strings.HasPrefix(sel.Sel.Name, "Subscribe") && len(call.Args) == 1 {
		if fnLit, ok := call.Args[0].(*ast.FuncLit); ok {
			if pw, ok := decodeWireCall(id.Name, sel.Sel.Name, fnLit, builders, fset.Position(call.Pos())); ok {
				*pending = append(*pending, pw)
				return nil
			}
		}
	}
	// Expression-valued size setters are kept as opaque calls the writer
	// re-emits verbatim: an arg that is not an int literal (a Space(n)
	// call, a named constant, an arithmetic expression) cannot be
	// modelled as a hint int, and silently swallowing it would delete the
	// call on the next save. All-literal SetFixedSize keeps the modelled
	// hints path (the switch below records it as a normal setter);
	// SetMinSize/SetMaxSize have no modelled path at all, so every
	// two-arg shape of those two is opaque.
	if isOpaqueSizeCall(sel.Sel.Name, call.Args) {
		rendered := make([]string, 0, len(call.Args))
		for _, arg := range call.Args {
			text, err := rn.render(fset, arg, false)
			if err != nil {
				return fmt.Errorf("%s: cannot render argument: %v", sel.Sel.Name, err)
			}
			rendered = append(rendered, text)
		}
		b.opaqueCalls = append(b.opaqueCalls, sel.Sel.Name+"("+strings.Join(rendered, ", ")+")")
		return nil
	}
	switch sel.Sel.Name {
	case "AddButton":
		// Bare `bg.AddButton("id", "Label")` statement (no captured result):
		// normalise to an "addButton" setter so parseSpecialMethod's member
		// accumulation handles both this and the alias form uniformly.
		b.setters = append(b.setters, sourcetrip.SetterCall{
			Name: "addButton", Args: call.Args, Pos: fset.Position(call.Pos()),
		})
		return nil
	case "AddChild", "AddAlert", "AddNotice":
		// AddAlert (AlertGroup, retired) and AddNotice (NotificationList)
		// are both plain parent-child edges under the hood — AddAlert is
		// literally AddChild plus bookkeeping (see notice_legacy.go), and
		// AddNotice is NotificationList's authored-item adder. Neither
		// name collides with a live widget's AddChild, so they round-trip
		// the same way.
		if len(call.Args) != 1 {
			return fmt.Errorf("%s: want 1 arg, got %d", sel.Sel.Name, len(call.Args))
		}
		child, ok := call.Args[0].(*ast.Ident)
		if !ok {
			return fmt.Errorf("%s: argument must be a bare identifier", sel.Sel.Name)
		}
		edges[id.Name] = append(edges[id.Name], child.Name)
		return nil
	case "Add":
		// Title-bearing parent-child edge: mb.Add("File", file_menu).
		// Records the edge and injects a synthetic "menuBarTitle" setter on the
		// child so the child's ParseGo can store the title in its props map.
		if len(call.Args) != 2 {
			return fmt.Errorf("Add: want 2 args (title, widget), got %d", len(call.Args))
		}
		titleLit, ok := call.Args[0].(*ast.BasicLit)
		if !ok || titleLit.Kind != token.STRING {
			return fmt.Errorf("Add: first arg must be a string literal")
		}
		childIdent, ok := call.Args[1].(*ast.Ident)
		if !ok {
			return fmt.Errorf("Add: second arg must be a bare identifier")
		}
		edges[id.Name] = append(edges[id.Name], childIdent.Name)
		childBuilder, ok := builders[childIdent.Name]
		if !ok {
			return fmt.Errorf("Add(%s): widget %s not yet declared", titleLit.Value, childIdent.Name)
		}
		childBuilder.setters = append(childBuilder.setters, sourcetrip.SetterCall{
			Name:     "menuBarTitle",
			Args:     []ast.Expr{call.Args[0]},
			IsAssign: true,
			Pos:      fset.Position(call.Pos()),
		})
		return nil
	case "AddTab":
		// Title-bearing parent-child edge: tv.AddTab("Palette", palette_slot).
		// Records the edge and appends a synthetic "addTabLabel" method setter
		// on the PARENT (TabView) builder so its ParseGo can accumulate tab
		// labels in declaration order without requiring the child widget types
		// to know anything about tabs.
		if len(call.Args) != 2 {
			return fmt.Errorf("AddTab: want 2 args (label, widget), got %d", len(call.Args))
		}
		labelLit, ok := call.Args[0].(*ast.BasicLit)
		if !ok || labelLit.Kind != token.STRING {
			return fmt.Errorf("AddTab: first arg must be a string literal")
		}
		childIdent, ok := call.Args[1].(*ast.Ident)
		if !ok {
			return fmt.Errorf("AddTab: second arg must be a bare identifier")
		}
		if _, ok := builders[childIdent.Name]; !ok {
			return fmt.Errorf("AddTab(%s): widget %s not yet declared", labelLit.Value, childIdent.Name)
		}
		edges[id.Name] = append(edges[id.Name], childIdent.Name)
		b.setters = append(b.setters, sourcetrip.SetterCall{
			Name:     "addTabLabel",
			Args:     []ast.Expr{call.Args[0]},
			IsAssign: false,
			Pos:      fset.Position(call.Pos()),
		})
		return nil
	case "AddPage":
		// Title- and icon-bearing parent-child edge on an AppShell:
		// shell.AddPage("Title", "icon", child). Like AddStep, the title and
		// icon travel WITH the child node (Props["pageTitle"] /
		// Props["pageIcon"]) so add / delete / reorder need no parallel
		// arrays on the parent.
		if len(call.Args) != 3 {
			return fmt.Errorf("AddPage: want 3 args (title, icon, widget), got %d", len(call.Args))
		}
		titleLit, ok := call.Args[0].(*ast.BasicLit)
		if !ok || titleLit.Kind != token.STRING {
			return fmt.Errorf("AddPage: first arg must be a string literal")
		}
		iconLit, ok := call.Args[1].(*ast.BasicLit)
		if !ok || iconLit.Kind != token.STRING {
			return fmt.Errorf("AddPage: second arg must be a string literal")
		}
		childIdent, ok := call.Args[2].(*ast.Ident)
		if !ok {
			return fmt.Errorf("AddPage: third arg must be a bare identifier")
		}
		if _, ok := builders[childIdent.Name]; !ok {
			return fmt.Errorf("AddPage(%s): widget %s not yet declared", titleLit.Value, childIdent.Name)
		}
		edges[id.Name] = append(edges[id.Name], childIdent.Name)
		childBuilder := builders[childIdent.Name]
		childBuilder.setters = append(childBuilder.setters,
			syntheticAssign(fset, call, "pageTitle", call.Args[0]),
			syntheticAssign(fset, call, "pageIcon", call.Args[1]))
		return nil
	case "SetPageBadgeCount":
		// shell.SetPageBadgeCount(i, n): the count travels with page i's child
		// node (Props["pageBadge"]). A call this cannot resolve (not an
		// AppShell, a computed argument, a page not added yet) falls through
		// to the generic setter and is carried as written.
		if attachPageBadge(fset, call, b, id.Name, builders, edges) {
			return nil
		}
	case "AddStep":
		// Stepper's labeled-child edge: s.AddStep("Label", child). Like
		// MenuBar's Add, the label travels WITH the child node — goread injects
		// a synthetic "stepLabel" setter on the CHILD builder, so add / delete /
		// reorder in the designer need no parallel array on the parent. Stepper
		// has no spacer/action rail, so this is the only step-shape call.
		if len(call.Args) != 2 {
			return fmt.Errorf("AddStep: want 2 args (label, widget), got %d", len(call.Args))
		}
		labelLit, ok := call.Args[0].(*ast.BasicLit)
		if !ok || labelLit.Kind != token.STRING {
			return fmt.Errorf("AddStep: first arg must be a string literal")
		}
		childIdent, ok := call.Args[1].(*ast.Ident)
		if !ok {
			return fmt.Errorf("AddStep: second arg must be a bare identifier")
		}
		childBuilder, ok := builders[childIdent.Name]
		if !ok {
			return fmt.Errorf("AddStep(%s): widget %s not yet declared", labelLit.Value, childIdent.Name)
		}
		edges[id.Name] = append(edges[id.Name], childIdent.Name)
		childBuilder.setters = append(childBuilder.setters, sourcetrip.SetterCall{
			Name:     "stepLabel",
			Args:     []ast.Expr{call.Args[0]},
			IsAssign: true,
			Pos:      fset.Position(call.Pos()),
		})
		return nil
	case "SetStepKey":
		// Stepper's key pinning: s.SetStepKey(0, "state-id"). The key travels
		// WITH the idx-th child node like the label does — goread injects a
		// synthetic "stepKey" setter on that child's builder, so a bound rail
		// round-trips without a parallel array on the parent.
		if len(call.Args) != 2 {
			return fmt.Errorf("SetStepKey: want 2 args (index, key), got %d", len(call.Args))
		}
		idxLit, ok := call.Args[0].(*ast.BasicLit)
		if !ok || idxLit.Kind != token.INT {
			return fmt.Errorf("SetStepKey: first arg must be an int literal")
		}
		keyLit, ok := call.Args[1].(*ast.BasicLit)
		if !ok || keyLit.Kind != token.STRING {
			return fmt.Errorf("SetStepKey: second arg must be a string literal")
		}
		var idx int
		if _, err := fmt.Sscanf(idxLit.Value, "%d", &idx); err != nil {
			return fmt.Errorf("SetStepKey: bad index %s", idxLit.Value)
		}
		kids := edges[id.Name]
		if idx < 0 || idx >= len(kids) {
			return fmt.Errorf("SetStepKey: index %d out of range (%d children)", idx, len(kids))
		}
		childBuilder, ok := builders[kids[idx]]
		if !ok {
			return fmt.Errorf("SetStepKey: widget %s not yet declared", kids[idx])
		}
		childBuilder.setters = append(childBuilder.setters, sourcetrip.SetterCall{
			Name:     "stepKey",
			Args:     []ast.Expr{call.Args[1]},
			IsAssign: true,
			Pos:      fset.Position(call.Pos()),
		})
		return nil
	case "SetStepCompleted":
		// Stepper completion state: s.SetStepCompleted(i, done). Like the
		// key, completion travels WITH the idx-th child node — goread
		// injects a synthetic "stepCompleted" setter on that child's
		// builder, so a completed rail round-trips without a parallel
		// array on the parent.
		if len(call.Args) != 2 {
			return fmt.Errorf("SetStepCompleted: want 2 args (index, done), got %d", len(call.Args))
		}
		idxLit, ok := call.Args[0].(*ast.BasicLit)
		if !ok || idxLit.Kind != token.INT {
			return fmt.Errorf("SetStepCompleted: first arg must be an int literal")
		}
		var idx int
		if _, err := fmt.Sscanf(idxLit.Value, "%d", &idx); err != nil {
			return fmt.Errorf("SetStepCompleted: bad index %s", idxLit.Value)
		}
		kids := edges[id.Name]
		if idx < 0 || idx >= len(kids) {
			return fmt.Errorf("SetStepCompleted: index %d out of range (%d children)", idx, len(kids))
		}
		childBuilder, ok := builders[kids[idx]]
		if !ok {
			return fmt.Errorf("SetStepCompleted: widget %s not yet declared", kids[idx])
		}
		childBuilder.setters = append(childBuilder.setters, sourcetrip.SetterCall{
			Name:     "stepCompleted",
			Args:     []ast.Expr{call.Args[1]},
			IsAssign: true,
			Pos:      fset.Position(call.Pos()),
		})
		return nil
	case "AddCardChild":
		// RadioButton-Card's labeled-child edge: radio.AddCardChild(i, child).
		// Like AddStep, the option index travels WITH the child node (a
		// synthetic "cardIndex" setter on the CHILD builder), so a sparse set of
		// cards — content on option 2 but not 0/1 — round-trips without a
		// parallel array on the parent. The first arg is an int, not a label.
		if len(call.Args) != 2 {
			return fmt.Errorf("AddCardChild: want 2 args (index, widget), got %d", len(call.Args))
		}
		idxLit, ok := call.Args[0].(*ast.BasicLit)
		if !ok || idxLit.Kind != token.INT {
			return fmt.Errorf("AddCardChild: first arg must be an int literal")
		}
		childIdent, ok := call.Args[1].(*ast.Ident)
		if !ok {
			return fmt.Errorf("AddCardChild: second arg must be a bare identifier")
		}
		childBuilder, ok := builders[childIdent.Name]
		if !ok {
			return fmt.Errorf("AddCardChild(%s): widget %s not yet declared", idxLit.Value, childIdent.Name)
		}
		edges[id.Name] = append(edges[id.Name], childIdent.Name)
		childBuilder.setters = append(childBuilder.setters, sourcetrip.SetterCall{
			Name:     "cardIndex",
			Args:     []ast.Expr{call.Args[0]},
			IsAssign: true,
			Pos:      fset.Position(call.Pos()),
		})
		return nil
	case "SetToggleTitle", "SetDense":
		// PropertyGrid.SetToggleTitle and Tree.SetDense have no backing
		// exported field in widgetschema, so they are kept verbatim as
		// opaque calls (like the SetActions literal below) and re-emitted
		// by gowrite exactly as read.
		rendered := make([]string, 0, len(call.Args))
		for _, arg := range call.Args {
			text, err := rn.render(fset, arg, false)
			if err != nil {
				return fmt.Errorf("%s: cannot render argument: %v", sel.Sel.Name, err)
			}
			rendered = append(rendered, text)
		}
		b.opaqueCalls = append(b.opaqueCalls, sel.Sel.Name+"("+strings.Join(rendered, ", ")+")")
		return nil
	case "SetActions":
		// Card's shared actions row: c.SetActions(a, b, ...). Every arg is
		// a bare identifier naming an already-declared child; edges record
		// in declaration order, exactly like repeated AddChild, so the row
		// round-trips as one call. The children are additionally marked
		// (see actionChildren) so the writer can tell the actions row
		// apart from plain AddChild body content.
		if len(call.Args) == 0 {
			return fmt.Errorf("SetActions: want at least 1 arg (widget, ...), got 0")
		}
		// A PropertyGrid's actions: one non-identifier argument (a
		// []inputs.PropertyAction{...} literal) is kept verbatim as an
		// opaque call, re-emitted on the node exactly as read.
		if len(call.Args) == 1 {
			if _, isIdent := call.Args[0].(*ast.Ident); !isIdent {
				text, err := rn.render(fset, call.Args[0], false)
				if err != nil {
					return fmt.Errorf("SetActions: cannot render argument: %v", err)
				}
				b.opaqueCalls = append(b.opaqueCalls, "SetActions("+text+")")
				return nil
			}
		}
		for _, arg := range call.Args {
			childIdent, ok := arg.(*ast.Ident)
			if !ok {
				return fmt.Errorf("SetActions: arguments must be bare identifiers")
			}
			if _, ok := builders[childIdent.Name]; !ok {
				return fmt.Errorf("SetActions: widget %s not yet declared", childIdent.Name)
			}
			edges[id.Name] = append(edges[id.Name], childIdent.Name)
			b.actionChildren = append(b.actionChildren, childIdent.Name)
		}
		return nil
	case "AddSpacer":
		// Sparse rail slot — no edge, no content widget. Appends a synthetic
		// "addTabSpacer" setter so sourcetrip can grow tabKinds / tabLabels /
		// tabIcons by one "spacer" entry in declaration order.
		if len(call.Args) != 0 {
			return fmt.Errorf("AddSpacer: want 0 args, got %d", len(call.Args))
		}
		b.setters = append(b.setters, sourcetrip.SetterCall{
			Name: "addTabSpacer",
			Args: nil,
			Pos:  fset.Position(call.Pos()),
		})
		return nil
	case "SetSectionPriority":
		// Toolbar fold policy: tb.SetSectionPriority(child, n). The policy
		// travels WITH the child section node (like Stepper's stepLabel) —
		// goread injects a synthetic "sectionPriority" setter on the child
		// builder, so add / delete / reorder need no parallel array on the
		// bar. Negative pins the fixed head; 0 is the foldable default.
		if len(call.Args) != 2 {
			return fmt.Errorf("SetSectionPriority: want 2 args (widget, priority), got %d", len(call.Args))
		}
		childIdent, ok := call.Args[0].(*ast.Ident)
		if !ok {
			return fmt.Errorf("SetSectionPriority: first arg must be a bare identifier")
		}
		childBuilder, ok := builders[childIdent.Name]
		if !ok {
			return fmt.Errorf("SetSectionPriority: widget %s not yet declared", childIdent.Name)
		}
		// The priority is an int literal, possibly negated (negative pins
		// the fixed head — the unary minus parses as a UnaryExpr, not a
		// BasicLit; sourcetrip.intLit unwraps both, so validate the shape
		// here and pass the arg through untouched).
		validInt := false
		if lit, ok := call.Args[1].(*ast.BasicLit); ok && lit.Kind == token.INT {
			validInt = true
		}
		if ue, ok := call.Args[1].(*ast.UnaryExpr); ok && ue.Op == token.SUB {
			if lit, ok := ue.X.(*ast.BasicLit); ok && lit.Kind == token.INT {
				validInt = true
			}
		}
		if !validInt {
			return fmt.Errorf("SetSectionPriority: second arg must be an int literal")
		}
		childBuilder.setters = append(childBuilder.setters, sourcetrip.SetterCall{
			Name:     "sectionPriority",
			Args:     []ast.Expr{call.Args[1]},
			IsAssign: true,
			Pos:      fset.Position(call.Pos()),
		})
		return nil
	case "SetSectionCollapse":
		// Toolbar fold policy: tb.SetSectionCollapse(child,
		// inputs.ToolbarCollapseCompact|ToolbarCollapseSpill; files saved
		// before the type prefix spell them CollapseCompact|CollapseSpill
		// and converge on the same mode). Like priority, the mode
		// travels WITH the child section node — a synthetic
		// "sectionCollapse" setter carrying "compact" or "spill".
		if len(call.Args) != 2 {
			return fmt.Errorf("SetSectionCollapse: want 2 args (widget, mode), got %d", len(call.Args))
		}
		childIdent, ok := call.Args[0].(*ast.Ident)
		if !ok {
			return fmt.Errorf("SetSectionCollapse: first arg must be a bare identifier")
		}
		childBuilder, ok := builders[childIdent.Name]
		if !ok {
			return fmt.Errorf("SetSectionCollapse: widget %s not yet declared", childIdent.Name)
		}
		modeSel, ok := call.Args[1].(*ast.SelectorExpr)
		if !ok {
			return fmt.Errorf("SetSectionCollapse: second arg must be inputs.ToolbarCollapseSpill or inputs.ToolbarCollapseCompact")
		}
		var mode string
		switch modeSel.Sel.Name {
		case "ToolbarCollapseCompact", "CollapseCompact":
			mode = "compact"
		case "ToolbarCollapseSpill", "CollapseSpill":
			mode = "spill"
		default:
			return fmt.Errorf("SetSectionCollapse: unknown mode %q, want ToolbarCollapseSpill or ToolbarCollapseCompact", modeSel.Sel.Name)
		}
		childBuilder.setters = append(childBuilder.setters, sourcetrip.SetterCall{
			Name:     "sectionCollapse",
			Args:     []ast.Expr{&ast.BasicLit{Kind: token.STRING, Value: strconv.Quote(mode)}},
			IsAssign: true,
			Pos:      fset.Position(call.Pos()),
		})
		return nil
	case "AddActionTab":
		// Tab-styled button that fires a handler instead of selecting:
		// tv.AddActionTab("Settings", openSettings). Records a synthetic
		// "addTabAction" setter carrying both the label literal and the
		// handler ident; sourcetrip splits them into tabLabels[idx] and
		// tabActions[idx] with kind="action".
		if len(call.Args) != 2 {
			return fmt.Errorf("AddActionTab: want 2 args (label, handler), got %d", len(call.Args))
		}
		if lit, ok := call.Args[0].(*ast.BasicLit); !ok || lit.Kind != token.STRING {
			return fmt.Errorf("AddActionTab: first arg must be a string literal")
		}
		// The handler may be a bare identifier (`openSettings`), `nil`, or a
		// method value (`p.openSettings`). All three are stored verbatim;
		// sourcetrip's stringification handles the variants.
		b.setters = append(b.setters, sourcetrip.SetterCall{
			Name: "addTabAction",
			Args: call.Args,
			Pos:  fset.Position(call.Pos()),
		})
		return nil
	case "AddMenuAction":
		// Tab-styled action button whose click opens a Menu — items are
		// passed inline as a slice literal:
		//   tv.AddMenuAction("Settings", []menus.MenuItem{
		//       {Label: "Profile",  OnClick: profileClicked},
		//       {Label: "Sign out"},
		//   })
		// goread records:
		//   1. A synthetic "addTabMenuAction" setter (sourcetrip splits
		//      it into tabLabels[idx] + tabKinds[idx]="action").
		//   2. A synthChildren Container with one Button per menu item,
		//      spliced into the parent's Children at materialise time so
		//      Connect's per-node walk sees each Button as a wire-able
		//      source.
		if len(call.Args) != 2 {
			return fmt.Errorf("AddMenuAction: want 2 args (label, items), got %d", len(call.Args))
		}
		labelLit, ok := call.Args[0].(*ast.BasicLit)
		if !ok || labelLit.Kind != token.STRING {
			return fmt.Errorf("AddMenuAction: first arg must be a string literal")
		}
		actionLabel, _ := strconv.Unquote(labelLit.Value)
		container, err := synthesizeMenuContainer(id.Name, actionLabel, call.Args[1])
		if err != nil {
			return fmt.Errorf("AddMenuAction: %w", err)
		}
		// Stash the full subtree on the builder so decodeBuild can
		// register it into nodes + edges before materialise. Also add
		// the parent→container edge now, in source order, so it
		// interleaves correctly with AddTab edges that arrive between
		// AddMenuAction calls.
		b.synthChildren = append(b.synthChildren, container)
		edges[id.Name] = append(edges[id.Name], container.ID)
		b.setters = append(b.setters, sourcetrip.SetterCall{
			Name: "addTabMenuAction",
			Args: call.Args,
			Pos:  fset.Position(call.Pos()),
		})
		return nil
	case "SetStyle":
		if len(call.Args) != 1 {
			return fmt.Errorf("SetStyle: want 1 arg, got %d", len(call.Args))
		}
		sm, err := decodeStyleArg(call.Args[0])
		if err != nil {
			return fmt.Errorf("SetStyle: %w", err)
		}
		b.style = sm
		return nil
	}
	b.setters = append(b.setters, sourcetrip.SetterCall{
		Name: sel.Sel.Name,
		Args: call.Args,
		Pos:  fset.Position(call.Pos()),
	})
	return nil
}

// decodeStyleArg expects `&render.Style{...}` (or legacy `&glimmer.Style{...}`)
// and returns the equivalent style sub-map (matching the keys applyStyleProps
// reads).
func decodeStyleArg(e ast.Expr) (map[string]interface{}, error) {
	un, ok := e.(*ast.UnaryExpr)
	if !ok || un.Op != token.AND {
		return nil, fmt.Errorf("expected &render.Style{...}, got %T", e)
	}
	cl, ok := un.X.(*ast.CompositeLit)
	if !ok {
		return nil, fmt.Errorf("expected composite literal, got %T", un.X)
	}
	if !isQualifiedTypeName(cl.Type, "render", "Style") &&
		!isQualifiedTypeName(cl.Type, "glimmer", "Style") {
		return nil, fmt.Errorf("expected render.Style{} composite literal")
	}
	out := map[string]interface{}{}
	for _, el := range cl.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			return nil, fmt.Errorf("expected keyed field, got %T", el)
		}
		key, ok := kv.Key.(*ast.Ident)
		if !ok {
			return nil, fmt.Errorf("expected field name, got %T", kv.Key)
		}
		switch key.Name {
		case "BackgroundColor":
			hex, err := decodeColorPtr(kv.Value)
			if err != nil {
				return nil, fmt.Errorf("BackgroundColor: %w", err)
			}
			out["background"] = hex
		case "TextColor":
			hex, err := decodeColorPtr(kv.Value)
			if err != nil {
				return nil, fmt.Errorf("TextColor: %w", err)
			}
			out["textColor"] = hex
		case "BorderColor":
			hex, err := decodeColorPtr(kv.Value)
			if err != nil {
				return nil, fmt.Errorf("BorderColor: %w", err)
			}
			out["borderColor"] = hex
		// Token-bound colors: the *Token string fields carry a theme.ColorRef
		// ("token:<palette>/<name>") in the same style sub-map slot the literal
		// would use; only one of the pair is ever emitted (see styleLit). A
		// retired token name is rewritten on read so the next save writes the
		// new one (sourcetrip.MigrateLegacyColorName).
		case "BackgroundColorToken":
			s, err := wireStringLit(kv.Value)
			if err != nil {
				return nil, fmt.Errorf("BackgroundColorToken: %w", err)
			}
			out["background"] = sourcetrip.MigrateLegacyColorName(s)
		case "TextColorToken":
			s, err := wireStringLit(kv.Value)
			if err != nil {
				return nil, fmt.Errorf("TextColorToken: %w", err)
			}
			out["textColor"] = sourcetrip.MigrateLegacyColorName(s)
		case "BorderColorToken":
			s, err := wireStringLit(kv.Value)
			if err != nil {
				return nil, fmt.Errorf("BorderColorToken: %w", err)
			}
			out["borderColor"] = sourcetrip.MigrateLegacyColorName(s)
		case "BorderWidth":
			n, err := readIntExpr(kv.Value)
			if err != nil {
				return nil, fmt.Errorf("BorderWidth: %w", err)
			}
			out["borderWidth"] = n
		case "BorderRadius":
			n, err := readIntExpr(kv.Value)
			if err != nil {
				return nil, fmt.Errorf("BorderRadius: %w", err)
			}
			out["borderRadius"] = n
		case "Padding":
			if err := decodeBoxLit(kv.Value, "pad", out); err != nil {
				return nil, fmt.Errorf("Padding: %w", err)
			}
		case "Margin":
			if err := decodeBoxLit(kv.Value, "mar", out); err != nil {
				return nil, fmt.Errorf("Margin: %w", err)
			}
		case "Elevation":
			n, err := readIntExpr(kv.Value)
			if err != nil {
				return nil, fmt.Errorf("Elevation: %w", err)
			}
			out["elevation"] = n
		case "BorderRadiusTL", "BorderRadiusTR", "BorderRadiusBL", "BorderRadiusBR":
			n, err := readIntExpr(kv.Value)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", key.Name, err)
			}
			// Style sub-map key mirrors the field name lower-cased first letter:
			// BorderRadiusTL -> borderRadiusTL.
			out[lowerFirst(key.Name)] = n
		case "BackgroundGradient":
			start, end, dir, err := decodeGradientPtr(kv.Value)
			if err != nil {
				return nil, fmt.Errorf("BackgroundGradient: %w", err)
			}
			out["gradStart"] = start
			out["gradEnd"] = end
			if dir != "" {
				out["gradDir"] = dir
			}
		default:
			// Field genuinely not part of the designer-editable style vocabulary.
			// Skip silently so files with such styles still parse.
		}
	}
	return out, nil
}

// colorTokenNames is the set of Tokens struct field names that name a theme
// color token. It lets a `&tok.<Role>` style value be recognised as a
// token-bound color rather than a literal — goread has no type information, so
// a selector field matching a known color-token role is the signal.
var colorTokenNames = func() map[string]bool {
	m := make(map[string]bool)
	for _, t := range theme.AllColorTokens() {
		m[string(t)] = true
	}
	return m
}()

// tokenRefFromColorExpr returns the canonical ColorRef when e references a theme
// color token: `&tok.SurfaceDim`, `tok.SurfaceDim`, or any selector
// whose field names a color-token role (a build-time snapshot like
// `bg := tok.SurfaceDim; …&bg` is inlined to this form before goread sees
// it). The base identifier is irrelevant — the field-name match is unambiguous.
// A retired field name (theme.LegacyColorToken) is recognised too and decodes
// to its replacement.
func tokenRefFromColorExpr(e ast.Expr) (string, bool) {
	if un, ok := e.(*ast.UnaryExpr); ok && un.Op == token.AND {
		e = un.X
	}
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return "", false
	}
	if tok, legacy := theme.LegacyColorToken(sel.Sel.Name); legacy {
		// A retired field name reads as its replacement; the next save writes it.
		return theme.RefForToken(tok), true
	}
	if !colorTokenNames[sel.Sel.Name] {
		return "", false
	}
	return theme.EncodeColorRef(theme.ThemePaletteName, sel.Sel.Name), true
}

// decodeColorPtr expects `&color.RGBA{R: 0x..., G: ..., B: ..., A: ...}` and
// returns the equivalent "#RRGGBB" string used by the inspector — or, when the
// value is a theme-token reference (`&tok.SurfaceDim`), the canonical
// "token:Theme/<Role>" ColorRef, which the same style slot already carries for
// the *ColorToken fields (so it re-emits as a live token binding).
func decodeColorPtr(e ast.Expr) (string, error) {
	if ref, ok := tokenRefFromColorExpr(e); ok {
		return ref, nil
	}
	un, ok := e.(*ast.UnaryExpr)
	if !ok || un.Op != token.AND {
		return "", fmt.Errorf("expected &color.RGBA{...} or &<tokens>.<Role>")
	}
	cl, ok := un.X.(*ast.CompositeLit)
	if !ok {
		return "", fmt.Errorf("expected composite literal")
	}
	return decodeColorComposite(cl)
}

// decodeColorComposite reads a `color.RGBA{R:…, G:…, B:…, A:…}` composite
// literal (value form, no leading &) into a "#RRGGBB" string. Shared by
// decodeColorPtr (which strips the &) and the gradient decoder (whose
// Start/End fields are value-typed color.RGBA).
func decodeColorComposite(cl *ast.CompositeLit) (string, error) {
	if !isQualifiedTypeName(cl.Type, "color", "RGBA") {
		return "", fmt.Errorf("expected color.RGBA{} composite literal")
	}
	var r, g, b int
	// Alpha defaults to opaque rather than to Go's zero value: an A-less literal
	// used to decode as "#RRGGBB", which parses back opaque, and treating it as
	// fully transparent instead would make authored colors vanish. An explicit A
	// is now carried through — dropping it is what made a translucent color
	// survive a write and die on the next read.
	a := 0xff
	for _, el := range cl.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			return "", fmt.Errorf("expected keyed field")
		}
		key, ok := kv.Key.(*ast.Ident)
		if !ok {
			return "", fmt.Errorf("expected field name")
		}
		n, err := readIntExpr(kv.Value)
		if err != nil {
			return "", fmt.Errorf("%s: %w", key.Name, err)
		}
		switch key.Name {
		case "R":
			r = n
		case "G":
			g = n
		case "B":
			b = n
		case "A":
			a = n
		default:
			return "", fmt.Errorf("unexpected color field %q", key.Name)
		}
	}
	return theme.FormatHexColor(color.RGBA{R: uint8(r), G: uint8(g), B: uint8(b), A: uint8(a)}), nil
}

// decodeGradientPtr expects `&render.Gradient{Start: color.RGBA{…}, End:
// color.RGBA{…}, Direction: "vertical"}` and returns the start/end colors as
// "#RRGGBB" strings plus the direction. Start/End must be inline color.RGBA
// literals (a package-level var reference can't be evaluated at parse time).
func decodeGradientPtr(e ast.Expr) (start, end, dir string, err error) {
	un, ok := e.(*ast.UnaryExpr)
	if !ok || un.Op != token.AND {
		return "", "", "", fmt.Errorf("expected &render.Gradient{...}")
	}
	cl, ok := un.X.(*ast.CompositeLit)
	if !ok {
		return "", "", "", fmt.Errorf("expected composite literal")
	}
	if !isQualifiedTypeName(cl.Type, "render", "Gradient") &&
		!isQualifiedTypeName(cl.Type, "glimmer", "Gradient") {
		return "", "", "", fmt.Errorf("expected render.Gradient{} composite literal")
	}
	for _, el := range cl.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			return "", "", "", fmt.Errorf("expected keyed field")
		}
		key, ok := kv.Key.(*ast.Ident)
		if !ok {
			return "", "", "", fmt.Errorf("expected field name")
		}
		switch key.Name {
		case "Start", "End":
			cc, ok := kv.Value.(*ast.CompositeLit)
			if !ok {
				return "", "", "", fmt.Errorf("%s must be an inline color.RGBA{} literal", key.Name)
			}
			hex, e := decodeColorComposite(cc)
			if e != nil {
				return "", "", "", fmt.Errorf("%s: %w", key.Name, e)
			}
			if key.Name == "Start" {
				start = hex
			} else {
				end = hex
			}
		case "Direction":
			lit, ok := kv.Value.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return "", "", "", fmt.Errorf("Direction must be a string literal")
			}
			s, e := strconv.Unquote(lit.Value)
			if e != nil {
				return "", "", "", fmt.Errorf("Direction: %w", e)
			}
			dir = s
		default:
			return "", "", "", fmt.Errorf("unexpected Gradient field %q", key.Name)
		}
	}
	return start, end, dir, nil
}

// lowerFirst returns s with its first rune lower-cased (BorderRadiusTL ->
// borderRadiusTL) — used to map a Style struct field name to its style
// sub-map key.
func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

// decodeBoxLit decodes a `render.Box{Left:N, Top:N, ...}` literal (or legacy
// glimmer.Box{}) and stores the populated sides into out under the
// "<prefix>Left/Top/..." keys. Missing fields stay absent from out — that
// matches the writer behaviour of only emitting fields with present keys.
func decodeBoxLit(e ast.Expr, prefix string, out map[string]interface{}) error {
	cl, ok := e.(*ast.CompositeLit)
	if !ok {
		return fmt.Errorf("expected composite literal")
	}
	if !isQualifiedTypeName(cl.Type, "render", "Box") &&
		!isQualifiedTypeName(cl.Type, "glimmer", "Box") {
		return fmt.Errorf("expected render.Box{} composite literal")
	}
	for _, el := range cl.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			return fmt.Errorf("expected keyed field")
		}
		key, ok := kv.Key.(*ast.Ident)
		if !ok {
			return fmt.Errorf("expected field name")
		}
		v, err := readBoxSideExpr(kv.Value)
		if err != nil {
			return fmt.Errorf("%s: %w", key.Name, err)
		}
		switch key.Name {
		case "Left", "Top", "Right", "Bottom":
			out[prefix+key.Name] = v
		default:
			return fmt.Errorf("unexpected Box field %q", key.Name)
		}
	}
	return nil
}

// isQualifiedTypeName reports whether t is a SelectorExpr `pkg.Type`.
// typeExprString renders an AST type expression as a Go source string.
// Handles the shapes the wire-closure parser actually encounters:
// bare identifiers ("int", "bool"), qualified types ("color.RGBA"), and
// arrays ("[]int"). Returns "" for anything else; callers can treat
// that as a non-literal type and bail.
func typeExprString(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.Ident:
		return t.Name
	case *ast.SelectorExpr:
		if id, ok := t.X.(*ast.Ident); ok {
			return id.Name + "." + t.Sel.Name
		}
	case *ast.ArrayType:
		return "[]" + typeExprString(t.Elt)
	}
	return ""
}

func isQualifiedTypeName(t ast.Expr, pkg, typeName string) bool {
	sel, ok := t.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok {
		return false
	}
	return id.Name == pkg && sel.Sel.Name == typeName
}

// readIntExpr decodes a (possibly negative or hex) integer literal, or folds
// a …Tokens.Space(<mult>) call back to its pixel value under the active
// theme — the inverse of the writer's theme-following spacing form, so a
// converged file round-trips to the same resolved pixels.
func readIntExpr(e ast.Expr) (int, error) {
	if u, ok := e.(*ast.UnaryExpr); ok && u.Op == token.SUB {
		v, err := readIntExpr(u.X)
		return -v, err
	}
	if call, ok := e.(*ast.CallExpr); ok {
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Space" && len(call.Args) == 1 {
			if lit, ok := call.Args[0].(*ast.BasicLit); ok && (lit.Kind == token.INT || lit.Kind == token.FLOAT) {
				mult, err := strconv.ParseFloat(lit.Value, 64)
				if err != nil {
					return 0, fmt.Errorf("Space multiple %q: %w", lit.Value, err)
				}
				return theme.Active().Tokens.Space(mult), nil
			}
		}
		return 0, fmt.Errorf("expected int literal or Space(mult) call")
	}
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.INT {
		return 0, fmt.Errorf("expected int literal, got %T", e)
	}
	// Use a permissive int parser so we accept 0x.., 0o.., binary, etc.
	var n int
	if _, err := fmt.Sscanf(lit.Value, "%v", &n); err != nil {
		return 0, fmt.Errorf("parse int %q: %w", lit.Value, err)
	}
	return n, nil
}

// readBoxSideExpr decodes a render.Box side: numeric forms (an int literal or
// a Tokens.Space(<mult>) call) fold to pixels exactly as readIntExpr does, and
// a named Space(theme.<Name>) keeps the authored role as "space:<Name>" so the
// writer emits the name back byte-identically. An unknown name is a parse
// error naming theme.SpaceUnitNames, the table of valid roles. Used only by
// decodeBoxLit — every other readIntExpr caller keeps rejecting non-literals.
func readBoxSideExpr(e ast.Expr) (interface{}, error) {
	if call, ok := e.(*ast.CallExpr); ok {
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Space" && len(call.Args) == 1 {
			if arg, ok := call.Args[0].(*ast.SelectorExpr); ok {
				if id, ok := arg.X.(*ast.Ident); ok && id.Name == "theme" {
					if _, ok := theme.SpaceUnitByName(arg.Sel.Name); ok {
						return "space:" + arg.Sel.Name, nil
					}
					return nil, fmt.Errorf("unknown spacing unit %q, want a name in theme.SpaceUnitNames", arg.Sel.Name)
				}
			}
		}
	}
	n, err := readIntExpr(e)
	if err != nil {
		return nil, err
	}
	return n, nil
}

// glimmerCallName extracts the constructor function name from call.
// Accepts both qualified calls (`pkg.NewFoo()` — most widgets live in
// subpackages of glimmer) and bare-identifier calls (`NewFoo()` — used
// when a .glimmer.go file references a constructor defined in its own
// package, e.g. pages/main_page.glimmer.go calling NewWorkflow()).
//
// Validation of the qualifier is intentionally minimal: the call is only
// accepted if reg.LookupByConstructor (the caller's next step) can resolve
// the returned name to a registered catalog entry. Restricting qualifiers
// here would just duplicate that check less precisely.
func glimmerCallName(call *ast.CallExpr) (string, error) {
	switch fn := call.Fun.(type) {
	case *ast.SelectorExpr:
		// Qualified: pkg.Name(...)
		if _, ok := fn.X.(*ast.Ident); !ok {
			return "", fmt.Errorf("expected qualified constructor call")
		}
		return fn.Sel.Name, nil
	case *ast.Ident:
		// Bare identifier: Name(...) — same-package call. Catalog lookup
		// in the caller decides whether the name is recognised.
		return fn.Name, nil
	default:
		return "", fmt.Errorf("expected constructor call, got %T", call.Fun)
	}
}

// markSyntheticIDs records the ids of a synthesised subtree (a menu-action
// container materialised from an AddMenuAction call, or a legacy Alert folded
// into its AlertGroup) so the orphan rule above does not mistake a registered
// synthetic child for a widget the author constructed and never added.
func markSyntheticIDs(node models.NodeJSON, out map[string]bool) {
	if node.ID != "" {
		out[node.ID] = true
	}
	for _, c := range node.Children {
		markSyntheticIDs(c, out)
	}
}

// attachBuildComments stores every comment group strictly inside the Build
// body on the widget its next statement is about (see commentOwner), so a
// designer save keeps the author's words. The lines ride
// props[models.BuildCommentsKey] and the writer emits them back above that
// widget's constructor (root comments before the root's first line). Because
// the comment is anchored to a widget, not a line, a comment that sat between
// two setters of one widget moves above that widget's constructor; its text
// is kept.
//
// Groups the emitter writes itself (// Wires, // Data) are never stored —
// they are regenerated on every save. Comments inside a function literal (a
// Subscribe* closure) belong to the wire, which has no comment field in
// models.Wire: they attach to whatever statement follows the closure like any
// other group, so their text is kept even though the anchor is approximate.
func attachBuildComments(fset *token.FileSet, build *ast.FuncDecl, comments []*ast.CommentGroup, nodes map[string]*models.NodeJSON, rootVar string) {
	if build.Body == nil {
		return
	}
	bodyStart := fset.Position(build.Body.Lbrace).Offset
	bodyEnd := fset.Position(build.Body.Rbrace).Offset
	for _, g := range comments {
		start := fset.Position(g.Pos()).Offset
		end := fset.Position(g.End()).Offset
		if start <= bodyStart || end >= bodyEnd {
			continue
		}
		if isEmitterComment(g) {
			continue
		}
		owner := commentOwner(fset, build.Body, end, nodes, rootVar)
		n := nodes[owner]
		if n == nil {
			n = nodes[rootVar]
		}
		if n == nil {
			continue
		}
		if n.Props == nil {
			n.Props = map[string]interface{}{}
		}
		n.Props[models.BuildCommentsKey] = appendCommentLines(n.Props[models.BuildCommentsKey], g)
	}
}

// isEmitterComment reports whether g is a comment gowrite writes inside
// Build() itself rather than authored text: the "// Wires" subscription
// section, the "// Data" binding delegation (see EmitBuildFuncInPackage) and
// the "// open-dialog wire skipped: …" placeholder (see emitOpenDialogStmt).
// (grep '// ' app/models/gowrite/gowrite.go lists every comment the emitter
// writes inside Build: these three.) They are regenerated on every save, so
// the reader never stores them.
func isEmitterComment(g *ast.CommentGroup) bool {
	if len(g.List) != 1 {
		return false
	}
	text := strings.TrimSpace(g.List[0].Text)
	return text == "// Wires" || text == "// Data" ||
		strings.HasPrefix(text, "// open-dialog wire skipped:")
}

// commentOwner resolves the Build local a comment group documents: the owner
// of the next body statement starting after the group (see stmtOwnerVar). A
// group with no following statement, or whose owner is not a node (a member
// alias, the root receiver, a synthesised var), resolves to the root.
func commentOwner(fset *token.FileSet, body *ast.BlockStmt, after int, nodes map[string]*models.NodeJSON, rootVar string) string {
	for _, stmt := range body.List {
		if fset.Position(stmt.Pos()).Offset <= after {
			continue
		}
		if v := stmtOwnerVar(stmt); v != "" {
			if _, ok := nodes[v]; ok {
				return v
			}
		}
		return rootVar
	}
	return rootVar
}

// stmtOwnerVar names the Build local a statement is about: the variable a
// define creates, the child an edge call adds (parent.AddChild(child),
// tv.AddTab("label", child)), or otherwise the receiver the call is made on
// (rm.SetVariant(…) -> rm). "" when the statement names no local.
func stmtOwnerVar(stmt ast.Stmt) string {
	switch s := stmt.(type) {
	case *ast.AssignStmt:
		// `x := …` defines x; `x.Field = …` runs on x. Either way the
		// statement is about the chain's root identifier.
		if len(s.Lhs) == 1 {
			return chainRoot(s.Lhs[0])
		}
		return ""
	case *ast.ExprStmt:
		call, ok := s.X.(*ast.CallExpr)
		if !ok {
			return ""
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			// `<group>.Button(i).Subscribe…` — the statement is about the group.
			return chainRoot(call.Fun)
		}
		if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "catalog" && sel.Sel.Name == "ApplyVariant" {
			// catalog.ApplyVariant(w, …) — the statement is about w.
			if len(call.Args) > 0 {
				if id, ok := call.Args[0].(*ast.Ident); ok {
					return id.Name
				}
			}
			return ""
		}
		switch sel.Sel.Name {
		case "AddChild", "AddAlert", "AddNotice":
			if len(call.Args) == 1 {
				if id, ok := call.Args[0].(*ast.Ident); ok {
					return id.Name
				}
			}
		case "Add", "AddTab", "AddStep", "AddCardChild":
			if len(call.Args) == 2 {
				if id, ok := call.Args[1].(*ast.Ident); ok {
					return id.Name
				}
			}
		}
		return chainRoot(sel.X)
	}
	return ""
}

// chainRoot unwinds a selector or call chain to its root identifier
// (rm.SetVariant(…) -> rm, bg.Button(0).Subscribe… -> bg). "" when the chain
// is rooted anywhere else.
func chainRoot(e ast.Expr) string {
	for {
		switch v := e.(type) {
		case *ast.Ident:
			return v.Name
		case *ast.SelectorExpr:
			e = v.X
		case *ast.CallExpr:
			e = v.Fun
		default:
			return ""
		}
	}
}

// appendCommentLines appends a comment group's source lines to a
// buildComments prop value, in source order. Each line is stored trimmed of
// its indentation (the comment token itself carries none) and the writer
// restores one tab on emit.
func appendCommentLines(raw interface{}, g *ast.CommentGroup) []interface{} {
	var out []interface{}
	switch t := raw.(type) {
	case []interface{}:
		out = t
	case []string:
		for _, s := range t {
			out = append(out, s)
		}
	}
	for _, c := range g.List {
		for _, line := range strings.Split(c.Text, "\n") {
			if line = strings.TrimSpace(line); line != "" {
				out = append(out, line)
			}
		}
	}
	return out
}

// registerSyntheticSubtree walks the synth NodeJSON, registering each
// node into the nodes map (keyed by its ID, which doubles as a
// synthetic var name) and translating its Children into edge entries.
// The walked tree's Children are cleared on the registered copy so
// materializeNode doesn't double-populate them — Children are rebuilt
// from edges during materialise.
func registerSyntheticSubtree(node models.NodeJSON, nodes map[string]*models.NodeJSON, edges map[string][]string) {
	if node.ID == "" {
		return
	}
	// Take the Children list off the registered copy; iterate the
	// originals so we can recurse into the full subtree.
	children := node.Children
	node.Children = nil
	nodes[node.ID] = &node
	for _, child := range children {
		edges[node.ID] = append(edges[node.ID], child.ID)
		registerSyntheticSubtree(child, nodes, edges)
	}
}

// synthesizeMenuContainer turns an AddMenuAction's items argument into a
// Container NodeJSON whose Button children mirror the items slice. The
// container's ID matches what AddMenuAction picks at runtime
// (`<parentID>_action_menu_<label>`) so a save→load→save cycle stays
// idempotent. A `nil` items arg yields an empty container.
//
// Each Button gets Props["text"] = item.Label and Props["onClick"] =
// item.OnClick (when the field is a bare identifier or selector). Items
// without an OnClick field stay unwired — the user will bind them in
// Connect.
func synthesizeMenuContainer(parentVar, actionLabel string, itemsExpr ast.Expr) (models.NodeJSON, error) {
	container := models.NodeJSON{
		Type:  "Container",
		ID:    parentVar + "_action_menu_" + actionLabel,
		Props: map[string]interface{}{"layout": "vertical"},
	}
	if itemsExpr == nil {
		return container, nil
	}
	if id, ok := itemsExpr.(*ast.Ident); ok && id.Name == "nil" {
		return container, nil
	}
	composite, ok := itemsExpr.(*ast.CompositeLit)
	if !ok {
		return container, fmt.Errorf("items arg must be a slice literal or nil")
	}
	for i, elt := range composite.Elts {
		item, ok := elt.(*ast.CompositeLit)
		if !ok {
			return container, fmt.Errorf("items[%d]: expected struct literal", i)
		}
		btn := models.NodeJSON{
			Type:  "Button",
			ID:    fmt.Sprintf("%s_item_%d", container.ID, i),
			Props: map[string]interface{}{},
		}
		for _, field := range item.Elts {
			kv, ok := field.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			key, ok := kv.Key.(*ast.Ident)
			if !ok {
				continue
			}
			switch key.Name {
			case "Label":
				if lit, ok := kv.Value.(*ast.BasicLit); ok && lit.Kind == token.STRING {
					if s, err := strconv.Unquote(lit.Value); err == nil {
						btn.Props["text"] = s
					}
				}
			case "OnClick":
				if s := exprIdentName(kv.Value); s != "" && s != "nil" {
					btn.Props["onClick"] = s
				}
			}
		}
		container.Children = append(container.Children, btn)
	}
	return container, nil
}

// exprIdentName renders an *ast.Ident or *ast.SelectorExpr as its
// identifier name (e.g. "profileClicked" or "p.profileClicked"). Returns
// "" for unsupported shapes.
func exprIdentName(e ast.Expr) string {
	switch v := e.(type) {
	case *ast.Ident:
		return v.Name
	case *ast.SelectorExpr:
		if id, ok := v.X.(*ast.Ident); ok {
			return id.Name + "." + v.Sel.Name
		}
	}
	return ""
}

// errAt prefixes err with a "file:line:col: " location, matching what go
// vet / gofmt errors look like so editors can jump to the offending line.
func errAt(pos token.Position, err error) error {
	if err == nil {
		return nil
	}
	if pos.Filename == "" && pos.Line == 0 {
		return err
	}
	return fmt.Errorf("%s: %w", strings.TrimPrefix(pos.String(), ":"), err)
}

// parseWireFunc parses a Wire(root glimmer.Widget) function body and returns
// the list of Wire records it encodes. Statements that don't match the
// canonical pattern (MustFind lookup + single-body SubscribeX closure) are
// silently skipped — they're preserved verbatim by gowrite on save.
func parseWireFunc(fset *token.FileSet, fn *ast.FuncDecl, reg *catalog.Registry) ([]models.Wire, error) {
	if fn.Body == nil {
		return nil, nil
	}

	// Pass 1 — collect MustFind lookup assignments:
	//   varName := core.MustFind[*<qualifier>.Type](root, "widget-id")
	vars := map[string]wireRef{}

	for _, stmt := range fn.Body.List {
		as, ok := stmt.(*ast.AssignStmt)
		if !ok || as.Tok != token.DEFINE || len(as.Lhs) != 1 || len(as.Rhs) != 1 {
			continue
		}
		lhsIdent, ok := as.Lhs[0].(*ast.Ident)
		if !ok {
			continue
		}
		call, ok := as.Rhs[0].(*ast.CallExpr)
		if !ok {
			continue
		}
		// Generic call: Fun is IndexExpr { X: glimmer.MustFind, Index: *T }
		idx, ok := call.Fun.(*ast.IndexExpr)
		if !ok {
			continue
		}
		sel, ok := idx.X.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "MustFind" {
			continue
		}
		pkg, ok := sel.X.(*ast.Ident)
		if !ok || (pkg.Name != "glimmer" && pkg.Name != "core") {
			continue
		}
		typName := wireExtractTypeName(idx.Index)
		if typName == "" || len(call.Args) < 2 {
			continue
		}
		widgetID, err := wireStringLit(call.Args[1])
		if err != nil {
			continue
		}
		vars[lhsIdent.Name] = wireRef{id: widgetID, typName: typName}
	}

	// Pass 2 — collect SubscribeX calls:
	//   senderVar.SubscribeSignal(func(...) { receiverVar.Method(args) })
	var wires []models.Wire
	for _, stmt := range fn.Body.List {
		es, ok := stmt.(*ast.ExprStmt)
		if !ok {
			continue
		}
		call, ok := es.X.(*ast.CallExpr)
		if !ok || len(call.Args) != 1 {
			continue
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			continue
		}
		senderIdent, ok := sel.X.(*ast.Ident)
		if !ok || !strings.HasPrefix(sel.Sel.Name, "Subscribe") {
			continue
		}
		signalName := strings.TrimPrefix(sel.Sel.Name, "Subscribe")
		if signalName == "" {
			continue
		}
		senderRef, ok := vars[senderIdent.Name]
		if !ok {
			continue
		}
		fnLit, ok := call.Args[0].(*ast.FuncLit)
		if !ok {
			continue
		}
		w, ok := wireDecodeClosure(fnLit, vars)
		if !ok {
			continue
		}
		w.SenderID = senderRef.id
		w.SenderType = senderRef.typName
		w.SignalName = signalName
		if entry := reg.Get(senderRef.typName); entry != nil {
			for _, sig := range entry.Signals {
				if sig.Name == signalName {
					w.SignalParamType = sig.ParamType
					break
				}
			}
		}
		// If the closure has a named (non-blank) parameter, the signal value
		// is passed through to the method.
		if p := fnLit.Type.Params; p != nil && len(p.List) > 0 {
			if names := p.List[0].Names; len(names) > 0 && names[0].Name != "_" {
				w.PassSignalParam = true
			}
		}
		wires = append(wires, w)
	}
	return wires, nil
}

// wireDecodeClosure extracts the ReceiverID, ReceiverType, Method, and Args
// from a closure of the form func(...) { receiver.Method(args) }.
func wireDecodeClosure(fn *ast.FuncLit, vars map[string]wireRef) (models.Wire, bool) {
	if fn.Body == nil || len(fn.Body.List) != 1 {
		return models.Wire{}, false
	}
	es, ok := fn.Body.List[0].(*ast.ExprStmt)
	if !ok {
		return models.Wire{}, false
	}
	call, ok := es.X.(*ast.CallExpr)
	if !ok {
		return models.Wire{}, false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return models.Wire{}, false
	}
	recv, ok := sel.X.(*ast.Ident)
	if !ok {
		return models.Wire{}, false
	}
	ref, ok := vars[recv.Name]
	if !ok {
		return models.Wire{}, false
	}
	var args []models.Arg
	for _, a := range call.Args {
		arg, ok := wireDecodeLitArg(a)
		if !ok {
			return models.Wire{}, false
		}
		args = append(args, arg)
	}
	return models.Wire{
		ReceiverID:   ref.id,
		ReceiverType: ref.typName,
		Method:       sel.Sel.Name,
		Args:         args,
	}, true
}

// wireExtractTypeName pulls the catalog type name from a MustFind type
// argument, e.g. *glimmer.Button → "Button", *uml.Diagram → "Diagram".
func wireExtractTypeName(typeArg ast.Expr) string {
	star, ok := typeArg.(*ast.StarExpr)
	if !ok {
		return ""
	}
	sel, ok := star.X.(*ast.SelectorExpr)
	if !ok {
		return ""
	}
	return sel.Sel.Name
}

// wireStringLit unquotes a Go string literal expression.
func wireStringLit(e ast.Expr) (string, error) {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", fmt.Errorf("expected string literal")
	}
	return strconv.Unquote(lit.Value)
}

// wireDecodeLitArg decodes a numeric, string, boolean, or color.RGBA
// literal into an Arg. Bools are `*ast.Ident` (true/false), not
// `*ast.BasicLit`. color.RGBA{R:r,G:g,B:b,A:a} is an *ast.CompositeLit
// — without this case every wire carrying a color arg is silently dropped
// on read-back, which then causes it to disappear on the next save.
func wireDecodeLitArg(e ast.Expr) (models.Arg, bool) {
	if id, ok := e.(*ast.Ident); ok {
		switch id.Name {
		case "true":
			return models.Arg{Value: true}, true
		case "false":
			return models.Arg{Value: false}, true
		}
		return models.Arg{}, false
	}
	// color.RGBA{R:r, G:g, B:b, A:a} — emitted by gowrite.formatArg.
	if comp, ok := e.(*ast.CompositeLit); ok {
		if sel, ok := comp.Type.(*ast.SelectorExpr); ok {
			if pkg, ok2 := sel.X.(*ast.Ident); ok2 && pkg.Name == "color" && sel.Sel.Name == "RGBA" {
				r, g, b, a := 0, 0, 0, 0xff
				for _, elt := range comp.Elts {
					kv, ok := elt.(*ast.KeyValueExpr)
					if !ok {
						continue
					}
					key, ok := kv.Key.(*ast.Ident)
					if !ok {
						continue
					}
					lit, ok := kv.Value.(*ast.BasicLit)
					if !ok || lit.Kind != token.INT {
						continue
					}
					n64, err := strconv.ParseInt(lit.Value, 0, 64)
					if err != nil || n64 < 0 || n64 > 255 {
						continue
					}
					n := int(n64)
					switch key.Name {
					case "R":
						r = n
					case "G":
						g = n
					case "B":
						b = n
					case "A":
						a = n
					}
				}
				hex := fmt.Sprintf("#%02x%02x%02x%02x", r, g, b, a)
				return models.Arg{Type: "color.RGBA", Value: hex}, true
			}
		}
		return models.Arg{}, false
	}
	lit, ok := e.(*ast.BasicLit)
	if !ok {
		return models.Arg{}, false
	}
	switch lit.Kind {
	case token.INT:
		n, err := strconv.Atoi(lit.Value)
		if err != nil {
			return models.Arg{}, false
		}
		return models.Arg{Value: n}, true
	case token.FLOAT:
		f, err := strconv.ParseFloat(lit.Value, 64)
		if err != nil {
			return models.Arg{}, false
		}
		return models.Arg{Value: f}, true
	case token.STRING:
		s, err := strconv.Unquote(lit.Value)
		if err != nil {
			return models.Arg{}, false
		}
		return models.Arg{Value: s}, true
	}
	return models.Arg{}, false
}

// migrateEditableColumns moves a Tree saved with `Editable = true` onto
// per-column Editors, because a declared column is editable only if it has an
// Editor. Every decoded column with no Editor, CellType or CellTemplate gets
// Editor{Kind: "Text"} ("Bool" for a bool ValueKind), then Editable is
// deleted, so the next save writes Editors and no Editable. A tree with no
// decoded Columns prop (none declared, or the SetColumns call carried
// verbatim) keeps Editable.
func migrateEditableColumns(props map[string]interface{}) {
	if on, _ := props["Editable"].(bool); !on {
		return
	}
	cols, _ := props["Columns"].([]interface{})
	if len(cols) == 0 {
		return
	}
	for _, c := range cols {
		m, ok := c.(map[string]interface{})
		if !ok {
			continue
		}
		if _, has := m["Editor"]; has {
			continue
		}
		if s, _ := m["CellType"].(string); s != "" {
			continue
		}
		if _, has := m["CellTemplate"]; has {
			continue
		}
		kind := "Text"
		if vk, _ := m["ValueKind"].(string); vk == "bool" {
			kind = "Bool"
		}
		m["Editor"] = map[string]interface{}{"Kind": kind}
	}
	delete(props, "Editable")
}
