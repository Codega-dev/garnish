// Package gowrite serialises a models.Document to a *.glimmer.go file.
//
// The file's editable surface is a single method:
//
//	func (recv *<TypeName>) Build() {
//	    child := pkg.NewX("id")
//	    recv.AddChild(child)
//	    recv.SetLayout(...)   // optional root-node setters
//	}
//
// <TypeName> is models.DeriveReceiverTypeName(path). gowrite replaces only
// this method body; every other declaration, comment, and import is left
// untouched. For a brand-new .glimmer.go file it also scaffolds a sibling
// <stem>.go containing the receiver struct + a NewT() skeleton (only if that
// file doesn't already exist).
package gowrite

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	pathpkg "path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"example.com/garnish/app/atomicfile"
	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/datasetio"
	"example.com/garnish/app/sourcetrip"
	glimcatalog "github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/theme"
)

// emitDataSection renders the page's whole data block: the `// Data bindings`
// dataset vars followed by the generated bindData method that wires them to
// their widgets. "" when the doc has no datasets. The bindData body comes from
// datasetio.EmitBindData; if that fails (e.g. a dataset targets a missing
// widget) the method is still emitted with an explanatory comment so the
// Build → bindData() call stays valid.
func emitDataSection(doc *models.Document, reg *catalog.Registry, typeName, recvVar, packageName string, authored authoredData) string {
	valid := validDatasets(doc, reg)
	records := validRecordBindings(doc, reg)
	conds := validConditions(doc, reg)
	if len(valid) == 0 && len(records) == 0 && len(conds) == 0 {
		return ""
	}
	section := emitBindingSections(doc, reg, typeName, recvVar, packageName, valid, records, authored)
	if len(conds) == 0 {
		return section
	}
	var b strings.Builder
	b.WriteString(section)
	if section != "" {
		b.WriteString("\n")
	}
	b.WriteString("\n// Field conditions — authored in the designer's inspector. Each lists one\n")
	b.WriteString("// field's condition → value rows (first match wins; the field's own value is\n")
	b.WriteString("// the otherwise); bindConditions evaluates them.\n")
	for i, fc := range conds {
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString(datasetio.EmitConditionVar(fc, typeName))
	}
	b.WriteString("\n// bindConditions evaluates this page's field conditions — generated from the\n")
	b.WriteString("// inspector; re-generated on every save.\n")
	fmt.Fprintf(&b, "func (%s *%s) bindConditions() {\n", recvVar, typeName)
	owners := doc.RecordScopeOwner()
	b.WriteString(datasetio.EmitBindConditions(conds, datasetio.ConditionContext{
		Reg: reg, RecvVar: recvVar, RootID: doc.Root.ID, NodeType: nodeTypeResolver(doc),
		ScopeOf: func(id string) string {
			if rb := owners[id]; rb != nil {
				return rb.Target
			}
			return ""
		},
	}, typeName))
	b.WriteString("}\n")
	return b.String()
}

// validConditions filters doc.Conditions to lists the generated code can
// drive: a target that exists, a field its catalog base declares and that can
// take conditions, and at least one row. Anything else (a field renamed away,
// a widget type changed) is dropped so the page keeps compiling.
func validConditions(doc *models.Document, reg *catalog.Registry) []models.FieldConditions {
	nodeType := nodeTypeResolver(doc)
	var out []models.FieldConditions
	for _, fc := range doc.Conditions {
		if len(fc.Rows) == 0 {
			continue
		}
		typ := nodeType(fc.Target)
		if typ == "" {
			continue
		}
		spec, ok := glimcatalog.FieldSpecFor(datasetio.ConditionBase(reg, typ), fc.Field)
		if !ok || !glimcatalog.Conditionable(spec) {
			continue
		}
		out = append(out, fc)
	}
	return out
}

// emitBindingSections renders the dataset and record halves of the data
// section (vars + bindData / bindRecords), "" when neither has entries.
func emitBindingSections(doc *models.Document, reg *catalog.Registry, typeName, recvVar, packageName string, valid []models.Dataset, records []models.RecordBinding, authored authoredData) string {
	if len(valid) == 0 && len(records) == 0 {
		return ""
	}
	var b strings.Builder
	if len(valid) > 0 {
		b.WriteString(emitDatasetVars(valid, typeName, authored.datasetDocs))
		for _, note := range authored.bindDataNotes {
			b.WriteString("\n\n" + note)
		}
		b.WriteString("\n\n// bindData wires this page's datasets to their widgets — generated from\n")
		b.WriteString("// the Configure data wizard; re-generated on every save.\n")
		fmt.Fprintf(&b, "func (%s *%s) bindData() {\n", recvVar, typeName)
		body, err := datasetio.EmitBindData(valid, datasetio.BindContext{
			Reg: reg, RecvVar: recvVar, PackageName: packageName, NodeType: nodeTypeResolver(doc), Prefix: typeName,
			Deletable:        nodeBoolPropResolver(doc, "Deletable"),
			Insertable:       nodeBoolPropResolver(doc, "Insertable"),
			Editable:         nodeHasColumnEditor(doc),
			EmitItemTemplate: itemTemplateEmitter(doc, reg, packageName, recvVar),
			EmitItemWires:    itemWireEmitter(doc, reg, recvVar),
		})
		if err != nil {
			fmt.Fprintf(&b, "\t// data binding skipped: %s\n", err)
		} else {
			b.WriteString(body)
		}
		b.WriteString("}\n")
	}
	if len(records) > 0 {
		if len(valid) > 0 {
			b.WriteString("\n")
		}
		b.WriteString(emitRecordVars(records))
		b.WriteString("\n\n// bindRecords wires this page's record-scope containers to their rows —\n")
		b.WriteString("// generated from the Configure data wizard; re-generated on every save.\n")
		recordCtx := datasetio.BindContext{
			Reg: reg, RecvVar: recvVar, NodeType: nodeTypeResolver(doc),
			RootID: doc.Root.ID, Prefix: typeName,
		}
		fmt.Fprintf(&b, "func (%s *%s) bindRecords() {\n", recvVar, typeName)
		body, err := datasetio.EmitBindRecords(ownedRecordBindings(doc, records), recordCtx)
		if err != nil {
			fmt.Fprintf(&b, "\t// record binding skipped: %s\n", err)
		} else {
			b.WriteString(body)
		}
		b.WriteString("}\n")
		// The setters ride with the bindings they drive: a scope's id can come
		// from outside the page, and this is the method that accepts it.
		b.WriteString(datasetio.EmitRecordSetters(records, typeName, recordCtx))
	}
	return b.String()
}

// itemTemplateEmitter returns EmitBindData's callback for rendering a bound
// container's item template: it locates the target node's first authored
// child (the template prototype) and emits its whole subtree as construction
// statements via emitNode, returning the statements plus the subtree root's
// local var name. The AddChild edge to the container is intentionally not
// emitted — at runtime Container.SetSource owns the child list and stamps
// the factory per row.
func itemTemplateEmitter(doc *models.Document, reg *catalog.Registry, packageName, recvVar string) func(models.Dataset) (string, string, error) {
	return func(ds models.Dataset) (string, string, error) {
		node := doc.FindByID(ds.Target)
		if node == nil || len(node.Children) == 0 {
			return "", "", fmt.Errorf("container dataset %q: target %q has no template child", ds.Name, ds.Target)
		}
		var body strings.Builder
		// The template subtree is emitted into its own function, so it gets its
		// own scope — but the same allocator over the same document, so a node
		// carries the same identifier here as in Build().
		vn := models.NewVarNamer(doc, recvVar)
		rootVar, err := emitNode(&body, reg, &node.Children[0], "", packageName,
			vn)
		if err != nil {
			return "", "", err
		}
		return body.String(), rootVar, nil
	}
}

// itemWireEmitter returns EmitBindData's callback for a bound container's
// per-row behaviour: one subscription per ItemWire, installed inside the
// item-template closure where the stamped instance (not the prototype)
// exists to subscribe. Sender vars resolve through a fresh VarNamer over
// the same document — the allocator is deterministic, so a node carries
// the same identifier here as in the template emitter and in Build().
//
// Signal payloads are discarded unless PassPayload is set: the closure
// wildcards each catalog-declared payload type, or names them v0, v1, …
// when passed through. Handlers read the instance's captured row —
// string(rowData.Key) plus RecordValue column args and any payload — so
// one wire serves every stamped row.
func itemWireEmitter(doc *models.Document, reg *catalog.Registry, recvVar string) func(models.Dataset) (string, error) {
	return func(ds models.Dataset) (string, error) {
		if len(ds.ItemWires) == 0 {
			return "", nil
		}
		node := doc.FindByID(ds.Target)
		if node == nil || len(node.Children) == 0 {
			return "", fmt.Errorf("container dataset %q: target %q has no template child", ds.Name, ds.Target)
		}
		inTemplate := map[string]bool{}
		var walk func(n *models.NodeJSON)
		walk = func(n *models.NodeJSON) {
			inTemplate[n.ID] = true
			for i := range n.Children {
				walk(&n.Children[i])
			}
		}
		walk(&node.Children[0])
		nodeType := nodeTypeResolver(doc)
		member := func(id string) bool { return inTemplate[id] }
		if err := datasetio.ValidateItemWires(ds, reg, nodeType, member); err != nil {
			return "", err
		}
		vn := models.NewVarNamer(doc, recvVar)
		var b strings.Builder
		for _, w := range ds.ItemWires {
			params := itemSignalParams(reg, nodeType(w.Sender), w.Signal)
			closure := "func()"
			if len(params) > 0 {
				names := make([]string, len(params))
				for i, pt := range params {
					if w.PassPayload {
						names[i] = fmt.Sprintf("v%d %s", i, pt)
					} else {
						names[i] = "_ " + pt
					}
				}
				closure = "func(" + strings.Join(names, ", ") + ")"
			}
			var args []string
			if w.PassKey {
				args = append(args, "string(rowData.Key)")
			}
			for _, col := range w.Args {
				args = append(args, fmt.Sprintf("gqlsource.RecordValue(rowData.Record, %s)", strconv.Quote(col)))
			}
			if w.PassPayload {
				for i := range params {
					args = append(args, fmt.Sprintf("v%d", i))
				}
			}
			fmt.Fprintf(&b, "\t\t%s.Subscribe%s(%s { %s.%s(%s) })\n",
				vn.Name(w.Sender), w.Signal, closure, recvVar, w.Method, strings.Join(args, ", "))
		}
		return b.String(), nil
	}
}

// itemSignalParams resolves a template sender's signal payload types from
// the catalog — the wildcard list the item-wire closure discards. Nil when
// the sender or signal is unknown; validation rejects those earlier, so
// this is the emitter's belt-and-braces for a registry that moved under
// an already-validated dataset.
func itemSignalParams(reg *catalog.Registry, senderType, signal string) []string {
	e := reg.Get(senderType)
	if e == nil {
		return nil
	}
	for _, sig := range e.Signals {
		if sig.Name == signal {
			return sig.Params()
		}
	}
	return nil
}

// validRecordBindings filters doc.RecordBindings to those the page can persist:
// the Target has to resolve to a real widget (any widget can host a record
// scope, so that is the only gate on the scope itself), and one binding per
// scope. A duplicated scope — a paste, a hand-merged file — would otherwise
// declare its source variable and its setter method twice, which is two compile
// errors in a file nobody opened.
//
// Field bindings are left whole here. This list is what emitRecordVars writes
// back to disk, and a binding dropped from it is destroyed.
func validRecordBindings(doc *models.Document, reg *catalog.Registry) []models.RecordBinding {
	nodeType := nodeTypeResolver(doc)
	seen := map[string]bool{}
	var out []models.RecordBinding
	for _, rb := range doc.RecordBindings {
		if reg.Get(nodeType(rb.Target)) == nil || seen[rb.Target] {
			continue
		}
		seen[rb.Target] = true
		out = append(out, rb)
	}
	return out
}

// ownedRecordBindings narrows validRecordBindings to what the page should WIRE:
// each field binding is kept only by the scope that owns that field — its
// nearest enclosing one, the same rule the inspector's "Bind field" combo
// resolves against.
//
// The two disagree when a widget moves. A field bound inside one scope and then
// dragged into a nested one is still listed by both, because the inspector binds
// relative to the nearest scope and never revisits the one it left. Wiring both
// gives one widget two Apply closures writing it from two different rows, and
// which value the user ends up looking at depends on which fetch lands last.
//
// The losing entry is only declined, never deleted: it is still written to the
// record var, so dragging the widget back restores the binding.
func ownedRecordBindings(doc *models.Document, records []models.RecordBinding) []models.RecordBinding {
	owner := doc.RecordScopeOwner()
	out := make([]models.RecordBinding, 0, len(records))
	for _, rb := range records {
		if len(rb.Fields) > 0 {
			kept := make([]models.RecordFieldBinding, 0, len(rb.Fields))
			for _, f := range rb.Fields {
				if o := owner[f.Target]; o == nil || o.Target != rb.Target {
					continue
				}
				kept = append(kept, f)
			}
			rb.Fields = kept
		}
		out = append(out, rb)
	}
	return out
}

// emitRecordVars renders the package-level `var <Target>Record = …` block for
// every record binding, under a header mirroring emitDatasetVars'. Each var
// round-trips through goread's datasetio.ParseRecords.
func emitRecordVars(records []models.RecordBinding) string {
	if len(records) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n// Record bindings — authored in the designer's Configure data wizard. Each binds a\n")
	b.WriteString("// container (its Target) to one row; bindRecords wires its fields.\n")
	for i, rb := range records {
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString(datasetio.EmitRecord(rb))
	}
	return b.String()
}

// validDatasets filters doc.Datasets to those whose Target is a widget the
// binding can actually drive: a rows dataset needs a Tree/Table/List (it calls
// SetSource); a scalar dataset needs a widget with a bindable Input
// (Label/Badge). Datasets targeting anything else — e.g. a TextInput
// mis-bound in the designer — are dropped so the generated code stays valid.
func validDatasets(doc *models.Document, reg *catalog.Registry) []models.Dataset {
	nodeType := nodeTypeResolver(doc)
	var out []models.Dataset
	for _, ds := range doc.Datasets {
		// A shared static list has no single Target; it feeds every widget in
		// Targets that accepts a string source (SetSource). Keep the dataset with
		// only the still-valid targets so a deleted/retyped widget can't emit a
		// SetSource on a var that no longer exists.
		if ds.IsStatic() {
			keep := ds.Targets[:0:0]
			for _, t := range ds.Targets {
				if stringSourceTarget(nodeType(t)) {
					keep = append(keep, t)
				}
			}
			if len(keep) > 0 {
				ds.Targets = keep
				out = append(out, ds)
			}
			continue
		}
		e := reg.Get(nodeType(ds.Target))
		if e == nil {
			continue
		}
		if ds.IsGraph() {
			// A graph dataset stamps one node per row through the item
			// template, from a table query or a function. Kept only on a
			// Graph target with an authored template child to stamp (the
			// container rule); anything else would emit template
			// construction with nothing to build. Checked before the
			// function branch below so function-backed graphs survive it.
			if datasetio.IsGraphTarget(ds, reg, nodeType) {
				if n := doc.FindByID(ds.Target); n != nil && len(n.Children) > 0 {
					out = append(out, ds)
				}
			}
			continue
		}
		if ds.IsSchema() {
			// A field-list dataset hands its target a schema literal. Kept
			// only on a widget that declares it consumes one; anything else
			// would emit a SetSchema the target does not have.
			if datasetio.IsSchemaTarget(ds, reg, nodeType) {
				out = append(out, ds)
			}
			continue
		}
		if ds.IsUML() {
			// A diagram dataset renders class rows through a typed slot
			// mapping. Kept only on a Diagram target; anything else would
			// emit typed adds the target cannot take.
			if datasetio.IsUMLTarget(ds, reg, nodeType) {
				out = append(out, ds)
			}
			continue
		}
		if ds.SourceFunc != nil {
			// A function-backed source drives its target directly (SetSource with
			// the function's result). For a container target that declares
			// ItemBindings or ItemWires it stamps the authored template (first
			// child), so it needs an authored template child like a query rows
			// dataset; otherwise it builds its own rows (Cells) and needs none.
			// Valid for a stamping Container or a Tree/Table/List (which
			// additionally reads the source's Columns()). A PropertyGrid takes
			// its function source directly (SetSource(fn()), a PropertySource),
			// with no template and no columns.
			switch nt := nodeType(ds.Target); {
			case datasetio.IsContainerRowsTarget(ds, reg, nodeType):
				if len(ds.ItemBindings) > 0 || len(ds.ItemWires) > 0 {
					if n := doc.FindByID(ds.Target); n != nil && len(n.Children) > 0 {
						out = append(out, ds)
					}
				} else {
					out = append(out, ds)
				}
			case nt == "Tree" || nt == "Table" || nt == "List" || nt == "PropertyGrid":
				out = append(out, ds)
			}
			continue
		}
		if ds.IsSeries() {
			// A series dataset feeds a chart columnar frames through a
			// FrameSource — the chart counterpart of a rows dataset. Kept
			// only when the target is a chart; anything else would emit a
			// SetSource the target cannot take.
			if nodeType(ds.Target) == "Chart" {
				out = append(out, ds)
			}
			continue
		}
		if ds.IsBoard() {
			// A board dataset projects rows onto cards through a
			// KanbanAdapter. Kept only when the target is a Kanban;
			// anything else would emit a SetSource the target cannot take.
			if datasetio.IsBoardTarget(ds, reg, nodeType) {
				out = append(out, ds)
			}
			continue
		}
		if ds.IsTimeline() {
			// A timeline dataset projects rows onto TimelineEvents through
			// a TimelineAdapter. Kept only when the target is a Timeline;
			// anything else would emit a SetSource the target cannot take.
			if datasetio.IsTimelineTarget(ds, reg, nodeType) {
				out = append(out, ds)
			}
			continue
		}
		if ds.Aggregate != nil {
			if len(e.Inputs) > 0 {
				out = append(out, ds)
			}
			continue
		}
		switch nodeType(ds.Target) {
		case "Tree", "Table", "List":
			out = append(out, ds)
		default:
			switch {
			case datasetio.IsContainerRowsTarget(ds, reg, nodeType):
				// A container target stamps one template instance per row; it
				// needs an authored template child to stamp, or there's nothing
				// to generate.
				if n := doc.FindByID(ds.Target); n != nil && len(n.Children) > 0 {
					out = append(out, ds)
				}
			case datasetio.IsOptionsTarget(ds, reg, nodeType):
				// An options target populates its option list from the query.
				out = append(out, ds)
			}
		}
	}
	return out
}

// stringSourceTarget reports whether a widget type consumes a
// data.PagedSource[string] via SetSource — the widgets a shared static label
// list can drive. The SelectableList family (radio / checkbox), ComboBox,
// and ButtonGroup all expose SetSource(data.PagedSource[string]).
func stringSourceTarget(nodeType string) bool {
	switch nodeType {
	case "RadioButton", "Checkbox", "ComboBox", "ButtonGroup":
		return true
	}
	return false
}

// nodeTypeResolver returns a widget-id → Type lookup over doc's node tree, for
// EmitBindData's FindByID assertions and bindable-I/O lookups.
func nodeTypeResolver(doc *models.Document) func(string) string {
	types := map[string]string{}
	var walk func(n *models.NodeJSON)
	walk = func(n *models.NodeJSON) {
		types[n.ID] = n.Type
		for i := range n.Children {
			walk(&n.Children[i])
		}
	}
	walk(&doc.Root)
	return func(id string) string { return types[id] }
}

// nodeBoolPropResolver returns a widget-id → "has prop==true" lookup over doc's
// node tree, so EmitBindData emits an auto-plumbed affordance (delete, insert)
// only for the widgets the user enabled it on.
func nodeBoolPropResolver(doc *models.Document, prop string) func(string) bool {
	on := map[string]bool{}
	var walk func(n *models.NodeJSON)
	walk = func(n *models.NodeJSON) {
		if v, ok := n.Props[prop].(bool); ok && v {
			on[n.ID] = true
		}
		for i := range n.Children {
			walk(&n.Children[i])
		}
	}
	walk(&doc.Root)
	return func(id string) bool { return on[id] }
}

// nodeHasColumnEditor returns a widget-id → "can edit cells" lookup: true when
// the node's Columns prop has at least one column with an Editor (a declared
// column is editable if and only if it has one), or, for a tree with no
// declared columns, when its Editable prop is set (the row-label case the
// column rule cannot cover).
func nodeHasColumnEditor(doc *models.Document) func(string) bool {
	on := map[string]bool{}
	var walk func(n *models.NodeJSON)
	walk = func(n *models.NodeJSON) {
		cols, _ := n.Props["Columns"].([]interface{})
		for _, c := range cols {
			if m, ok := c.(map[string]interface{}); ok {
				if _, has := m["Editor"].(map[string]interface{}); has {
					on[n.ID] = true
				}
			}
		}
		if len(cols) == 0 {
			if v, ok := n.Props["Editable"].(bool); ok && v {
				on[n.ID] = true
			}
		}
		for i := range n.Children {
			walk(&n.Children[i])
		}
	}
	walk(&doc.Root)
	return func(id string) bool { return on[id] }
}

// The two-line generated header above the dataset vars. authoredDataComments
// drops these lines from a var's doc comment so only the author's own text
// rides along on a re-emit.
const (
	dataBindingsHeader1 = "// Data bindings — authored in the designer's Configure data wizard. Each Dataset binds a"
	dataBindingsHeader2 = "// widget (its Target) to a query; the binding runtime reads these to wire it."
)

// emitDatasetVars renders the package-level `var <Name>Dataset = …` block for
// every dataset on doc, or "" when there are none. The block is introduced by
// a "// Data bindings" header (the data-tab analogue of Build's "// Wires"
// section) attached to the first var as its doc comment, so stripDatasetVars
// removes it cleanly on the next save. Each var round-trips back through
// goread's datasetio.Parse.
//
// A models.Dataset is a named value referenced by the binding runtime, so it
// must be a package-level var — Go can't place it inside Build()'s body. The
// header marks it as a generated section so it reads as one unit right after
// Build, mirroring how "// Wires" delimits the subscription block.
func emitDatasetVars(datasets []models.Dataset, prefix string, docs map[string][]string) string {
	if len(datasets) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n" + dataBindingsHeader1 + "\n" + dataBindingsHeader2 + "\n")
	for i, ds := range datasets {
		if i > 0 {
			b.WriteString("\n")
		}
		name := datasetio.DatasetVarName(ds, prefix)
		if lines := docs[name]; len(lines) > 0 {
			if i == 0 {
				b.WriteString("//\n")
			}
			for _, line := range lines {
				b.WriteString(line + "\n")
			}
		}
		b.WriteString(datasetio.EmitVar(ds, prefix))
	}
	return b.String()
}

// Save writes doc to path. If path doesn't exist the full template is
// written and a sibling <stem>.go is scaffolded (only if absent);
// otherwise only the Build method body is replaced.
// checkCrossModuleDatasets refuses to persist data bindings into a file
// inside the glimmer module: Dataset and RecordBinding declarations import
// example.com/garnish/app/models, which itself imports glimmer packages, so
// the import would be a cycle (and a leaky abstraction). Data for such
// files stays code-owned — a bindData function calling a row-source
// function, which is also what the configure-data wizard offers for them.
// Files whose module cannot be determined, and modules without the cycle
// (plugin views keep working exactly as before), pass through.
func checkCrossModuleDatasets(path string, doc *models.Document) error {
	if len(doc.Datasets) == 0 && len(doc.RecordBindings) == 0 {
		return nil
	}
	mod, err := modulePathForFile(path)
	if err != nil || mod != "github.com/ricochet2200/glimmer" {
		return nil
	}
	return fmt.Errorf("gowrite: refusing to write data bindings into %s: the glimmer module cannot import garnish models (import cycle) — bind its tables in code (bindData) instead", path)
}

// modulePathForFile resolves the Go module path of the tree containing path
// by walking up for go.mod. It reports an error when none resolves.
func modulePathForFile(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	cur := filepath.Dir(abs)
	for {
		data, err := os.ReadFile(filepath.Join(cur, "go.mod"))
		if err == nil {
			for _, line := range strings.Split(string(data), "\n") {
				fields := strings.Fields(line)
				if len(fields) >= 2 && fields[0] == "module" {
					return fields[1], nil
				}
			}
			return "", fmt.Errorf("gowrite: %s has no module directive", filepath.Join(cur, "go.mod"))
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", fmt.Errorf("gowrite: no go.mod above %s", path)
		}
		cur = parent
	}
}

func Save(path string, doc *models.Document, reg *catalog.Registry) error {
	if err := checkCrossModuleDatasets(path, doc); err != nil {
		return err
	}
	out, err := Build(path, doc, reg, packageNameFor(path))
	if err != nil {
		return err
	}
	if err := atomicfile.Write(path, out, 0o644); err != nil {
		return err
	}
	// The receiver struct embeds the root's base: the default *core.BaseWidget,
	// or a rootable base like *dialogs.Dialog when the doc root is one (a
	// dialog-authoring page). RootBaseKey resolves both a fresh page (root type
	// "Dialog") and a reopened one (a stand-in carrying the base).
	return scaffoldSibling(path, catalog.RootBaseKey(reg.Get(doc.Root.Type)))
}

// packageNameFor returns the Go package name to use for path's directory:
// the directory's base name (e.g. ".../pages/main_page.glimmer.go" -> "pages"),
// with hyphens stripped. Falls back to "main" when the base name isn't a
// valid Go identifier (e.g. a temp dir starting with a digit).
// PackageNameFor exposes packageNameFor so sibling emitters (e.g. the
// project-wide variants file) place their generated file in the same package as
// the page files in path's directory.
func PackageNameFor(path string) string { return packageNameFor(path) }

func packageNameFor(path string) string {
	dir := filepath.Base(filepath.Dir(path))
	dir = strings.ReplaceAll(dir, "-", "")
	dir = strings.ReplaceAll(dir, ".", "")
	if dir == "" || dir == string(filepath.Separator) || !isGoIdent(dir) {
		return "main"
	}
	return dir
}

func isGoIdent(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		ok := r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (i > 0 && r >= '0' && r <= '9')
		if !ok {
			return false
		}
	}
	return true
}

// Build returns the bytes that Save would write, without touching the
// filesystem. It's exposed so callers (tests, alternative IO surfaces) can
// preview the splice result. The receiver type is models.DeriveReceiverTypeName(path).
func Build(path string, doc *models.Document, reg *catalog.Registry, packageName string) ([]byte, error) {
	typeName := resolveReceiverCase(path, models.DeriveReceiverTypeName(path))
	existing, readErr := os.ReadFile(path)
	if readErr != nil {
		if errors.Is(readErr, fs.ErrNotExist) {
			return EmitFile(reg, doc, packageName, typeName)
		}
		return nil, readErr
	}
	return splice(path, existing, doc, reg, packageName, typeName)
}

// resolveReceiverCase settles the receiver type's spelling: the filename
// derives the exported form (filter_clause_row → FilterClauseRow), but a
// package-internal per-use composite declares the unexported one. When the
// package's sibling sources declare only the lowercase spelling, use it —
// otherwise every emit would target a type that doesn't exist. Mirrors the
// read-side fallback in goread's Parse.
func resolveReceiverCase(path, typeName string) string {
	if src, err := os.ReadFile(path); err == nil {
		if f, perr := parser.ParseFile(token.NewFileSet(), path, src, parser.SkipObjectResolution); perr == nil {
			if own := models.OwnBuildReceiver(f); own != "" {
				return own
			}
		}
	}
	lower := strings.ToLower(typeName[:1]) + typeName[1:]
	if lower == typeName {
		return typeName
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		return typeName
	}
	haveUpper, haveLower := false, false
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		src, err := os.ReadFile(filepath.Join(filepath.Dir(path), e.Name()))
		if err != nil {
			continue
		}
		if bytes.Contains(src, []byte("type "+typeName+" struct")) {
			haveUpper = true
			break
		}
		if bytes.Contains(src, []byte("type "+lower+" struct")) {
			haveLower = true
		}
	}
	if !haveUpper && haveLower {
		return lower
	}
	return typeName
}

// EmitFile produces a complete, self-contained *.glimmer.go file containing
// the Build method. The output is gofmt'd. typeName is the receiver type
// name. Signal subscriptions live inside Build() (see emitWiresInto), so
// there's no separate Wire() function.
func EmitFile(reg *catalog.Registry, doc *models.Document, packageName, typeName string) ([]byte, error) {
	if packageName == "" {
		packageName = "main"
	}
	if typeName == "" {
		typeName = "Root"
	}
	if err := checkInvalidValues(reg, doc); err != nil {
		return nil, err
	}
	body, err := EmitBuildFuncInPackage(reg, doc, typeName, packageName)
	if err != nil {
		return nil, err
	}
	dataSection := emitDataSection(doc, reg, typeName, models.ReceiverVarName(typeName), packageName, authoredData{})
	var src bytes.Buffer
	fmt.Fprintf(&src, "package %s\n\n", packageName)
	src.WriteString("import (\n")
	src.WriteString(importBlock(importsFor(reg, packageName, body, dataSection)))
	src.WriteString(")\n\n")
	src.WriteString(body)
	src.WriteString(dataSection)
	out, err := format.Source(src.Bytes())
	if err != nil {
		return src.Bytes(), fmt.Errorf("gofmt: %w", err)
	}
	return out, nil
}

// buildDocBoilerplate is the doc comment a freshly emitted Build carries. A
// splice into an existing file never writes it: see stripBuildDoc.
const buildDocBoilerplate = "// Build lays out this widget's initial child tree. Garnish reads and\n" +
	"// rewrites this method in place — anything else in the file (the struct\n" +
	"// definition, helpers, comments, imports you've added) is preserved.\n"

// stripBuildDoc removes the boilerplate doc comment from an emitted Build.
func stripBuildDoc(build string) string {
	return strings.TrimPrefix(build, buildDocBoilerplate)
}

// EmitBuildFuncInPackage emits the Build function aware of the file's target Go
// package. Sub-pages and project widgets defined in `packageName` emit
// unqualified constructor calls (Go forbids self-imports).
func EmitBuildFuncInPackage(reg *catalog.Registry, doc *models.Document, typeName, packageName string) (string, error) {
	if typeName == "" {
		typeName = "Root"
	}
	if dup, ok := doc.FirstDuplicateID(); ok {
		return "", fmt.Errorf("gowrite: duplicate widget id %q — rename one before saving", dup)
	}
	if err := checkInvalidValues(reg, doc); err != nil {
		return "", err
	}
	recvVar := models.ReceiverVarName(typeName)
	// A per-use composite's children carry IDPrefix ids ("{ID}-label"); scope
	// their emission to this receiver so they come out as recvVar.ID()+"-label".
	defer sourcetrip.SetEmitReceiver(recvVar)()
	var body strings.Builder
	vn := models.NewVarNamer(doc, recvVar)
	// The document root maps onto the receiver: emit its own setters bound to
	// recvVar (skipping the synthetic ctor line), then each child, then a
	// recvVar.AddChild(child) edge.
	if err := emitRootInto(&body, reg, &doc.Root, recvVar, packageName, vn); err != nil {
		return "", err
	}
	// Subscribes follow construction so every sender/receiver local is in
	// scope. Wires whose endpoint is the page itself reference recvVar.
	emitWiresInto(&body, doc, reg, doc.Wires, recvVar, packageName, vn)
	// Calls the source made on the receiver once its children existed
	// (`t.wire()`, a hand-written `page.bindData()`) resolve those children,
	// so they follow construction and wiring rather than sitting with the
	// root's own setters (sourcetrip.TrailingCallsKey).
	if trailing := callLines(recvVar, doc.Root.Props, sourcetrip.TrailingCallsKey); len(trailing) > 0 {
		body.WriteString("\n")
		for _, line := range trailing {
			body.WriteString("\t" + line + "\n")
		}
	}
	// Data — the last line of Build delegates to the generated bindData
	// method (constructed alongside the dataset vars). Gated on the presence
	// of bindable datasets so dataset-free pages stay byte-identical and a
	// page whose only datasets have invalid targets emits neither.
	hasData := len(validDatasets(doc, reg)) > 0
	hasRecords := len(validRecordBindings(doc, reg)) > 0
	hasConditions := len(validConditions(doc, reg)) > 0
	if hasData || hasRecords || hasConditions {
		body.WriteString("\n\t// Data\n")
		// No unconditional core import here: the imports derived from the
		// emitted text (importsFor) include core only when it is actually referenced
		// (bindData's FindByID lookups). Record-only shapes resolve
		// through databinding/gqlsource and must not import core they
		// never reference — an unused import fails compilation.
	}
	// Records BEFORE data, because the dependency runs that way: a dataset may
	// carry a RefKindRecord operand — a comment list filtered on the bug its
	// scope is showing — and that operand subscribes through the binding
	// AttachRecord installs. Bound the other way round the subscribe finds no
	// binding yet, silently gets a no-op handle, and the dependent query never
	// reloads when the scope moves. Record bindings have no reverse dependency:
	// their sources are their own, and a Key subscribes to a widget's output
	// publisher, which exists as soon as Build has run.
	if hasRecords {
		fmt.Fprintf(&body, "\t%s.bindRecords()\n", recvVar)
	}
	if hasData {
		fmt.Fprintf(&body, "\t%s.bindData()\n", recvVar)
	}
	// Conditions last: a "record.x" condition subscribes through the binding
	// bindRecords attaches, and every field's otherwise is the value it holds
	// once the rest of Build has run.
	if hasConditions {
		fmt.Fprintf(&body, "\t%s.bindConditions()\n", recvVar)
	}
	var out strings.Builder
	out.WriteString(buildDocBoilerplate)
	fmt.Fprintf(&out, "func (%s *%s) %s() {\n", recvVar, typeName, models.BuildMethodName)
	bodyText := body.String()
	if !vn.Taken(packageName) {
		// A local spelled like the package (a widget with id "inputs") would
		// make `inputs.X` a field access; no node may shadow the qualifier.
		bodyText = unqualifyOwnPackage(bodyText, packageName)
	}
	out.WriteString(bodyText)
	out.WriteString("}\n")
	return out.String(), nil
}

// InvalidValues reports every value in doc the emitter cannot write — an
// unknown colour token, an enum spelling no option names, an unresolvable
// colour ref (sourcetrip.InvalidValues) — in document order. It walks the
// nodes the way emitRootInto / emitNode emit them: the root against its
// round-trip slot, each child against its construction key after the
// legacy-segmented migration. Opaque nodes carry verbatim calls and report
// nothing; their children are still walked.
func InvalidValues(reg *catalog.Registry, doc *models.Document) []sourcetrip.InvalidValue {
	root := &doc.Root
	all := sourcetrip.InvalidValues(catalog.RootRoundTripSlot(reg.Get(root.Type)), root.ID, root.Props)
	var walk func(n *models.NodeJSON)
	walk = func(n *models.NodeJSON) {
		if n.Type != sourcetrip.OpaqueType {
			nodeType, nodeProps := n.Type, n.Props
			if mapped, mprops, ok := catalog.MigrateLegacySegmentedProps(n.Type, n.Props); ok {
				nodeType, nodeProps = mapped, mprops
			}
			if entry := reg.GetForConstruction(nodeType); entry != nil {
				all = append(all, sourcetrip.InvalidValues(entry.ConstructKey(), n.ID, nodeProps)...)
			}
		}
		for i := range n.Children {
			walk(&n.Children[i])
		}
	}
	for i := range root.Children {
		walk(&root.Children[i])
	}
	return all
}

// DescribeInvalidValue renders one report the way a save refusal names it:
// `widget "x" field TextColor: unknown colour token "token:Theme/Tertiary"`.
func DescribeInvalidValue(iv sourcetrip.InvalidValue) string {
	return fmt.Sprintf("widget %q field %s: unknown %s %q", iv.WidgetID, iv.Field, iv.Kind, iv.Value)
}

// checkInvalidValues refuses a document holding a value the emitter cannot
// write (InvalidValues), naming the first invalid value, the names that
// would have been valid, and the count of the rest.
//
// **invariant:** a save never silently drops a statement: this runs before
// anything is emitted, so Save returns before the file is touched.
func checkInvalidValues(reg *catalog.Registry, doc *models.Document) error {
	all := InvalidValues(reg, doc)
	if len(all) == 0 {
		return nil
	}
	first := all[0]
	rest := ""
	if n := len(all) - 1; n > 0 {
		rest = fmt.Sprintf(" (and %d more invalid value(s))", n)
	}
	return fmt.Errorf("gowrite: %s (valid: %s)%s — fix it before saving",
		DescribeInvalidValue(first), first.Want, rest)
}

// commentLines returns the Build() comment lines goread anchored to a node
// (props[models.BuildCommentsKey]): source lines in source order, each
// written back with one tab of indent above the node's constructor. Nil when
// the node carries none — a comment-free node emits exactly what it emitted
// before.
func commentLines(props map[string]interface{}) []string {
	raw, ok := props[models.BuildCommentsKey]
	if !ok {
		return nil
	}
	var out []string
	switch t := raw.(type) {
	case []interface{}:
		for _, r := range t {
			if s, ok := r.(string); ok && s != "" {
				out = append(out, s)
			}
		}
	case []string:
		for _, s := range t {
			if s != "" {
				out = append(out, s)
			}
		}
	}
	return out
}

// writeCommentLines writes a node's comment lines to body, one tab-indented
// line each, immediately before the node's constructor line.
func writeCommentLines(body *strings.Builder, props map[string]interface{}) {
	for _, line := range commentLines(props) {
		body.WriteString("\t" + line + "\n")
	}
}

// emitWiresInto appends the signal subscriptions for doc to body. Each wire
// becomes one `<sender>.Subscribe<Signal>(func(...) { <receiver>.<Method>(...) })`
// line inside Build(), referencing the construction locals already in scope.
// A wire from a ButtonGroup member addresses its button through the group's
// Button accessor (`rail.Button(0).SubscribeClicked(...)`) — members are not
// document nodes, so they have no construction local of their own. The block
// is preceded by a `// Wires` comment that doubles as the parser anchor in
// goread. No output when wires is empty.
func emitWiresInto(body *strings.Builder, doc *models.Document, reg *catalog.Registry, wires []models.Wire, recvVar, packageName string, vn *models.VarNamer) {
	if len(wires) == 0 {
		return
	}
	body.WriteString("\n\t// Wires\n")
	for _, w := range wires {
		senderVar := vn.Name(w.SenderID)
		if !vn.Has(w.SenderID) {
			if expr, ok := memberSenderExpr(doc, vn, w.SenderID); ok {
				senderVar = expr
			}
		}
		body.WriteString("\t")
		switch {
		case w.IsOpenDialog():
			body.WriteString(emitOpenDialogStmt(w, reg, senderVar, recvVar, packageName))
		case needsDatabindingRecordEmit(reg, w):
			body.WriteString(emitDatabindingRecordStmt(w, reg, senderVar, vn.Name(w.ReceiverID)))
		default:
			// ReceiverID == "" means a package-level function; pass "" so
			// emitSubscribeStmt emits a bare call with no receiver prefix.
			receiverVar := ""
			if w.ReceiverID != "" {
				receiverVar = vn.Name(w.ReceiverID)
			}
			body.WriteString(emitSubscribeStmt(w, reg, senderVar, receiverVar))
		}
		body.WriteString("\n")
	}
}

// memberSenderExpr resolves a ButtonGroup member sender (`<group>_btn_<i>`,
// the connector's wire identity for rail members) to the runtime accessor
// expression `<groupVar>.Button(i)`. Members are not document nodes, so the
// VarNamer carries no local for them; the Button accessor reaches the same
// live button AddButton built. A group id that is itself a node wins in the
// caller (real nodes resolve first), and an index past the authored members
// reports false — the stale wire emits as-is and the next round-trip drops
// it, exactly like a wire from a deleted node.
func memberSenderExpr(doc *models.Document, vn *models.VarNamer, senderID string) (string, bool) {
	groupID, idx, ok := splitMemberSender(senderID)
	if !ok || doc == nil {
		return "", false
	}
	node := doc.FindByID(groupID)
	if node == nil || node.Type != "ButtonGroup" {
		return "", false
	}
	if idx < 0 || idx >= len(memberProps(node)) {
		return "", false
	}
	return vn.Name(groupID) + ".Button(" + strconv.Itoa(idx) + ")", true
}

// splitMemberSender splits a `<group>_btn_<i>` member identity into its group
// id and member index. False when the id carries no such suffix.
func splitMemberSender(senderID string) (string, int, bool) {
	const marker = "_btn_"
	at := strings.LastIndex(senderID, marker)
	if at < 0 {
		return "", 0, false
	}
	idx, err := strconv.Atoi(senderID[at+len(marker):])
	if err != nil || idx < 0 {
		return "", 0, false
	}
	return senderID[:at], idx, true
}

// memberProps reads a ButtonGroup node's manual members: the Props["members"]
// list, tolerating the shapes a round-trip produces.
func memberProps(node *models.NodeJSON) []interface{} {
	if node == nil {
		return nil
	}
	if ms, ok := node.Props["members"].([]interface{}); ok {
		return ms
	}
	return nil
}

// emitOpenDialogStmt renders an "open dialog" action wire: the sender's signal
// builds the named dialog page and opens it as an overlay anchored to the page
// root (recvVar), which OpenIn walks to the screen for sizing. The signal
// payload is discarded — the closure names it `_`. When the dialog page isn't a
// registered project widget, a comment is emitted instead so the file still
// compiles and the wire survives as data for the next round-trip.
func emitOpenDialogStmt(w models.Wire, reg *catalog.Registry, senderVar, recvVar, packageName string) string {
	ctorExpr, ok := sourcetrip.ProjectWidgetCtorExpr(w.OpenDialog, packageName)
	if !ok {
		return fmt.Sprintf("// open-dialog wire skipped: unknown dialog page %q", w.OpenDialog)
	}
	sigParams := qualifySignalParams(reg, w.SenderType, wireSignalParams(reg, w))
	if sc := wireSignalCase(reg, w); sc != nil {
		// The guard reads the payload, so it can't be discarded here.
		closureSig := emitClosureSig(sigParams, true)
		return fmt.Sprintf("%s.Subscribe%s(%s {\n\t\t%s\n\t\t%s.OpenIn(%s)\n\t})",
			senderVar, w.SignalName, closureSig, caseGuardStmt(sc, w.Case), ctorExpr, recvVar)
	}
	closureSig := emitClosureSig(sigParams, false) // payload discarded
	return fmt.Sprintf("%s.Subscribe%s(%s { %s.OpenIn(%s) })",
		senderVar, w.SignalName, closureSig, ctorExpr, recvVar)
}

// needsDatabindingRecordEmit reports whether a SetRecordID wire must go
// through databinding rather than a direct method call: the receiver's
// type declares no such method (a plain Container backing a page record
// scope, not a project widget with a generated setter). Only when the
// entry positively lacks the method — an unknown type keeps the direct
// call, preserving today's behavior for hand-built wires.
func needsDatabindingRecordEmit(reg *catalog.Registry, w models.Wire) bool {
	if w.IsOpenDialog() || w.Method != "SetRecordID" || w.ReceiverID == "" {
		return false
	}
	e := reg.Get(w.ReceiverType)
	if e == nil {
		return false
	}
	for _, m := range e.Methods {
		if m.Name == "SetRecordID" {
			return false
		}
	}
	return true
}

// emitDatabindingRecordStmt renders a SetRecordID wire whose receiver
// declares no such method: `databinding.SetRecordID(widget, id)`, driving
// whatever record scope is attached to the widget (a no-op with none).
// Arg rendering mirrors emitSubscribeStmt — one slot, the row id — so a
// later save re-parses it into the same wire.
func emitDatabindingRecordStmt(w models.Wire, reg *catalog.Registry, senderVar, receiverVar string) string {
	sigParams := qualifySignalParams(reg, w.SenderType, wireSignalParams(reg, w))
	sigEntry := wireSignalEntry(reg, w)
	var sc *catalog.SignalCase
	if w.Case != "" && sigEntry != nil {
		sc = sigEntry.Case
	}
	payloadRef := func(idx int) string {
		if sc != nil {
			return "v." + sc.Param
		}
		return signalParamName(len(sigParams), idx)
	}
	var call strings.Builder
	call.WriteString("databinding.SetRecordID(" + receiverVar + ", ")
	switch {
	case w.PassSignalParam && len(w.Args) == 0:
		call.WriteString(payloadRef(0))
	default:
		for i, arg := range w.Args {
			if i > 0 {
				call.WriteString(", ")
			}
			if arg.FromSignal {
				call.WriteString(fromSignalArgExpr(arg, payloadRef(arg.FromSignalIdx), sigEntry))
			} else {
				call.WriteString(formatArg(arg))
			}
		}
	}
	call.WriteString(")")
	hasFromSignal := false
	for _, a := range w.Args {
		if a.FromSignal {
			hasFromSignal = true
			break
		}
	}
	closureSig := emitClosureSig(sigParams, hasFromSignal || w.PassSignalParam || sc != nil)
	if sc != nil {
		return fmt.Sprintf("%s.Subscribe%s(%s {\n\t\t%s\n\t\t%s\n\t})",
			senderVar, w.SignalName, closureSig, caseGuardStmt(sc, w.Case), call.String())
	}
	return fmt.Sprintf("%s.Subscribe%s(%s { %s })",
		senderVar, w.SignalName, closureSig, call.String())
}

// wireSignalParams is the wire's signal payload list, falling back to the
// sender's catalog signal when the wire doesn't carry it (a hand-built or
// migrated wire) — the closure signature must match Subscribe<Signal> or the
// emitted file doesn't compile.
func wireSignalParams(reg *catalog.Registry, w models.Wire) []string {
	if params := w.SignalParams(); len(params) > 0 {
		return params
	}
	if e := reg.Get(w.SenderType); e != nil {
		for _, sig := range e.Signals {
			if sig.Name == w.SignalName {
				return sig.Params()
			}
		}
	}
	return nil
}

// wireSignalEntry resolves the sender signal's catalog declaration — the
// authority on the payload's case split, projectable fields, and record path.
// Nil when the sender type or signal is unknown to the registry.
func wireSignalEntry(reg *catalog.Registry, w models.Wire) *catalog.SignalEntry {
	e := reg.Get(w.SenderType)
	if e == nil {
		return nil
	}
	for i := range e.Signals {
		if e.Signals[i].Name == w.SignalName {
			return &e.Signals[i]
		}
	}
	return nil
}

// wireSignalCase resolves the SignalCase a wire's Case value guards on: the
// sender signal's declared Case, or nil when the wire carries no Case or the
// signal declares none. The two travel together — a Case on an uncased signal
// is ignored rather than emitting a guard against a payload field the catalog
// never promised exists.
func wireSignalCase(reg *catalog.Registry, w models.Wire) *catalog.SignalCase {
	if w.Case == "" {
		return nil
	}
	if sig := wireSignalEntry(reg, w); sig != nil {
		return sig.Case
	}
	return nil
}

// fromSignalArgExpr renders the payload reference one FromSignal slot passes:
// the whole payload (base), a projected field with its catalog-declared cast
// (string(v.Key)), or a record column asserted to the slot's type
// (v.Node.Record["state"].(string)). The catalog owns the cast and the record
// path — the wire stores only the field or column name — so a hand-edited
// projection normalizes to the declared shape on the next round trip. A
// projection the catalog can't back (unknown sender, no Record path, missing
// slot type) falls back to the whole payload: the emitted file then fails to
// compile at the call, which is louder than silently guessing an access path.
func fromSignalArgExpr(arg models.Arg, base string, sig *catalog.SignalEntry) string {
	switch {
	case arg.FromSignalField != "":
		expr := base + "." + arg.FromSignalField
		if sig != nil {
			for _, f := range sig.Fields {
				if f.Name == arg.FromSignalField && f.Cast != "" {
					return f.Cast + "(" + expr + ")"
				}
			}
		}
		return expr
	case arg.FromSignalColumn != "":
		if sig == nil || sig.Record == "" || arg.Type == "" {
			return base
		}
		return base + "." + sig.Record + "[" + strconv.Quote(arg.FromSignalColumn) + "].(" + arg.Type + ")"
	}
	return base
}

// caseGuardStmt renders the discriminant guard a cased wire's closure opens
// with: `if v.Col != 3 { return }`, formatted for a body at two tabs. The
// Case value is emitted verbatim — the author formats it as Go source.
func caseGuardStmt(sc *catalog.SignalCase, caseValue string) string {
	return fmt.Sprintf("if v.%s != %s {\n\t\t\treturn\n\t\t}", sc.Field, caseValue)
}

// signalTypeNeedsQualifier reports whether a signal payload type is a bare
// same-package name needing the sender's package qualifier — i.e. not a
// primitive and not already qualified. Slice and pointer structure is
// transparent: only the element name decides, so `[]int` needs nothing
// while `[]TreeNode` still qualifies its element.
func signalTypeNeedsQualifier(t string) bool {
	if elem, ok := strings.CutPrefix(t, "[]"); ok {
		return signalTypeNeedsQualifier(elem)
	}
	switch strings.TrimLeft(t, "*") {
	case "string", "int", "int64", "bool", "float64", "float32", "rune", "byte", "any":
		return false
	}
	return !strings.Contains(t, ".")
}

// qualifyGoType prepends qualifier to t, preserving slice and pointer
// structure so a slice qualifies as "[]pkg.T", not "pkg.[]T".
func qualifyGoType(t, qualifier string) string {
	if elem, ok := strings.CutPrefix(t, "[]"); ok {
		return "[]" + qualifyGoType(elem, qualifier)
	}
	stars := len(t) - len(strings.TrimLeft(t, "*"))
	return strings.Repeat("*", stars) + qualifier + "." + t[stars:]
}

// qualifySignalParams qualifies each signal payload type with the sender
// widget's package so the emitted closure signature compiles (e.g. a Tree's
// "*TreeNode" → "*inputs.TreeNode", a ComboBox's "ComboChangeEvent" →
// "inputs.ComboChangeEvent"). Primitives and already-qualified types are left
// as-is.
func qualifySignalParams(reg *catalog.Registry, senderType string, params []string) []string {
	e := reg.Get(senderType)
	if e == nil || e.Qualifier == "" {
		return params
	}
	out := make([]string, len(params))
	for i, p := range params {
		if signalTypeNeedsQualifier(p) {
			out[i] = qualifyGoType(p, e.Qualifier)
		} else {
			out[i] = p
		}
	}
	return out
}

// emitSubscribeStmt renders one wire as the Go source line that wires its
// sender's signal to its receiver's method. Closure param naming:
//
//   - nullary signal: `func()`.
//   - single-payload signal, single-arg method pass-through (legacy
//     PassSignalParam=true): `func(v T)` with `method(v)`.
//   - single-payload signal, mixed args: `func(v T)` if any
//     Args[i].FromSignal, else `func(_ T)`.
//   - multi-payload signal: `func(v0 T0, v1 T1, ...)`; each FromSignal
//     slot emits `v<FromSignalIdx>`. Unused payloads stay as `_` only
//     when the closure has no other use for them; for simplicity we
//     always name them v0..vN-1 and rely on Go's "_ = vN" / actual
//     usage to keep the compiler happy. The connector only emits
//     wires where at least one slot references each payload OR Go's
//     `_` blank rules don't kick in (i.e. payloads are named even
//     when unused, mirroring how an event-bus subscriber typically
//     ignores fields rather than parameters).
//   - a FromSignal slot carrying a projection (FromSignalField /
//     FromSignalColumn) narrows its payload reference through
//     fromSignalArgExpr — string(v.Key), v.Node.Record["state"].(string) —
//     instead of passing the whole value.
func emitSubscribeStmt(w models.Wire, reg *catalog.Registry, senderVar, receiverVar string) string {
	sigParams := qualifySignalParams(reg, w.SenderType, wireSignalParams(reg, w))
	sigEntry := wireSignalEntry(reg, w)
	// A cased wire guards on the discriminant and hands the handler the inner
	// case payload (v.Row), not the bundle — so a per-column button handler
	// shares its signature with the other row-level signals.
	var sc *catalog.SignalCase
	if w.Case != "" && sigEntry != nil {
		sc = sigEntry.Case
	}
	payloadRef := func(idx int) string {
		if sc != nil {
			return "v." + sc.Param
		}
		return signalParamName(len(sigParams), idx)
	}
	var call strings.Builder
	if receiverVar == "" {
		call.WriteString(w.Method + "(")
	} else {
		call.WriteString(receiverVar + "." + w.Method + "(")
	}
	hasFromSignal := false
	for _, a := range w.Args {
		if a.FromSignal {
			hasFromSignal = true
			break
		}
	}
	switch {
	case w.PassSignalParam && len(w.Args) == 0:
		// Legacy single-arg pass-through: `method(v)`.
		call.WriteString(payloadRef(0))
	default:
		for i, arg := range w.Args {
			if i > 0 {
				call.WriteString(", ")
			}
			if arg.FromSignal {
				call.WriteString(fromSignalArgExpr(arg, payloadRef(arg.FromSignalIdx), sigEntry))
			} else {
				call.WriteString(formatArg(arg))
			}
		}
	}
	call.WriteString(")")
	closureSig := emitClosureSig(sigParams, hasFromSignal || w.PassSignalParam || sc != nil)
	if sc != nil {
		return fmt.Sprintf("%s.Subscribe%s(%s {\n\t\t%s\n\t\t%s\n\t})",
			senderVar, w.SignalName, closureSig, caseGuardStmt(sc, w.Case), call.String())
	}
	return fmt.Sprintf("%s.Subscribe%s(%s { %s })",
		senderVar, w.SignalName, closureSig, call.String())
}

// signalParamName picks the closure parameter name for a FromSignal slot
// reading payload index idx. Single-payload signals use the unindexed
// "v" so the legacy compact emit shape is preserved; multi-payload
// signals use "v0", "v1", ... so the slot picks its index explicitly.
func signalParamName(payloadCount, idx int) string {
	if payloadCount <= 1 {
		return "v"
	}
	return fmt.Sprintf("v%d", idx)
}

// emitClosureSig builds the `func(...)` part of a Subscribe closure.
// When the signal has no payload it emits `func()`. When the signal has
// one payload and any slot binds to it, the param is named `v` (for
// compact code); otherwise `_`. Multi-payload signals always name their
// params v0..vN-1 regardless of binding so individual slots stay
// addressable.
func emitClosureSig(sigParams []string, anyBound bool) string {
	switch len(sigParams) {
	case 0:
		return "func()"
	case 1:
		name := "_"
		if anyBound {
			name = "v"
		}
		return "func(" + name + " " + sigParams[0] + ")"
	default:
		var b strings.Builder
		b.WriteString("func(")
		for i, t := range sigParams {
			if i > 0 {
				b.WriteString(", ")
			}
			fmt.Fprintf(&b, "v%d %s", i, t)
		}
		b.WriteString(")")
		return b.String()
	}
}

// emitRootInto emits the body of the Build method: root-node setters bound
// to recvVar, then each child subtree, then recvVar.AddChild(child) edges.
// packageName is the Go package of the file being written; project widgets
// in that same package emit unqualified constructor calls.
func emitRootInto(body *strings.Builder, reg *catalog.Registry, root *models.NodeJSON, recvVar, packageName string, vn *models.VarNamer) error {
	// The document root is the receiver — a hand-written struct embedding
	// *core.BaseWidget. Its setters/layout/hints/style emit through the
	// generic *core.BaseWidget path; the synthetic ctor line (index 0) is
	// dropped because recvVar is the receiver, not a freshly-constructed var.
	// The root's own comments come before its first emitted line (before the
	// first child when the root has no setters of its own).
	writeCommentLines(body, root.Props)
	// Emit the root's own props against its round-trip slot: the Container
	// superset for a BaseWidget root (round-trips Variant/OverflowY), or the
	// embedded base's own slot (e.g. *dialogs.Dialog) for a rootable-base root.
	// The synthetic ctor line (index 0) is dropped below regardless of slot.
	rootLines, _, _ := sourcetrip.EmitInPackage(catalog.RootRoundTripSlot(reg.Get(root.Type)), recvVar, root.ID, packageName, root.Props)
	for i, line := range rootLines {
		if i == 0 {
			continue // skip "recvVar := core.NewBaseWidget(...)"
		}
		body.WriteString("\t")
		body.WriteString(line)
		body.WriteString("\n")
	}
	for _, line := range opaqueCallLines(recvVar, root.Props) {
		body.WriteString("\t")
		body.WriteString(line)
		body.WriteString("\n")
	}
	// Children.
	for _, child := range root.Children {
		childVar, err := emitNode(body, reg, &child, recvVar, packageName, vn)
		if err != nil {
			return err
		}
		fmt.Fprintf(body, "\t%s.AddChild(%s)\n", recvVar, childVar)
	}
	return nil
}

// opaqueCallLines renders a node's verbatim-preserved setter calls
// (props["opaqueCalls"], stored by goread as "Method(arg, …)" suffixes)
// against the node's emitted variable. They land after the node's own
// emitted lines — the same canonical slot literal sizes occupy via the
// hints emit — so a re-parse sees the same calls in the same order.
func opaqueCallLines(varName string, props map[string]interface{}) []string {
	return callLines(varName, props, "opaqueCalls")
}

// callLines renders the verbatim "Method(arg, …)" suffixes stored under
// props[key] against varName.
func callLines(varName string, props map[string]interface{}, key string) []string {
	raw, ok := props[key]
	if !ok {
		return nil
	}
	var calls []string
	switch t := raw.(type) {
	case []interface{}:
		for _, r := range t {
			if s, ok := r.(string); ok && s != "" {
				calls = append(calls, s)
			}
		}
	case []string:
		for _, s := range t {
			if s != "" {
				calls = append(calls, s)
			}
		}
	default:
		return nil
	}
	lines := make([]string, 0, len(calls))
	for _, c := range calls {
		lines = append(lines, varName+"."+c)
	}
	return lines
}

// splice locates the existing Build method (on receiver type typeName) in
// oldSrc and replaces it with a freshly-emitted one, while ensuring required
// imports are present. Any pre-existing top-level Wire() function is also
// removed — that's the legacy emission shape; subscriptions now live inside
// Build(). goread reads either shape so wires loaded from a legacy file
// survive into the rewritten Build().
func splice(filename string, oldSrc []byte, doc *models.Document, reg *catalog.Registry, packageName, typeName string) ([]byte, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filename, oldSrc, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("parse existing %s: %w", filename, err)
	}
	decl := findBuildDecl(file, typeName)
	// A bindData/bindRecords/bindConditions the author wrote by hand (no
	// generated marker in its doc comment) is not the designer's to
	// regenerate: it stays as authored, with the dataset vars it reads, and
	// the document's datasets of that kind are left out of the emit so a
	// generated twin is not written beside it. goread carries the Build()
	// call into it verbatim.
	_, handOwned := models.BindMethodOwnership(file)
	if len(handOwned) > 0 {
		cp := *doc
		if handOwned["bindData"] {
			cp.Datasets = nil
		}
		if handOwned["bindRecords"] {
			cp.RecordBindings = nil
		}
		if handOwned["bindConditions"] {
			cp.Conditions = nil
		}
		doc = &cp
	}
	// Data the designer did not touch is kept as it stands: when the document's
	// datasets, record bindings and conditions equal what the file's own
	// declarations parse to, regenerating them could only rewrite hand edits
	// made beneath the generated marker (or the output of an older generator)
	// for nothing.
	keep := map[string]bool{}
	for k := range handOwned {
		keep[k] = true
	}
	if dataUnchanged(filename, oldSrc, doc) {
		for _, k := range models.BindMethodNames {
			keep[k] = true
		}
	}
	newBuild, err := EmitBuildFuncInPackage(reg, doc, typeName, packageName)
	if err != nil {
		return nil, err
	}

	// Splice Build().
	var spliced []byte
	if decl == nil {
		spliced = append(append([]byte(nil), oldSrc...), '\n')
		spliced = append(spliced, []byte(newBuild)...)
	} else {
		// The doc comment above an existing Build is authored text: the splice
		// starts at the func keyword, so the comment stays exactly as written
		// (or absent). The generic boilerplate belongs to a new Build only.
		startOff := fset.Position(decl.Pos()).Offset
		endOff := fset.Position(decl.End()).Offset
		var buf bytes.Buffer
		buf.Write(oldSrc[:startOff])
		buf.WriteString(stripBuildDoc(newBuild))
		buf.Write(oldSrc[endOff:])
		spliced = buf.Bytes()
	}

	// Re-parse and strip any legacy top-level Wire() function. We never
	// emit a new one; if doc.Wires is populated it's because goread loaded
	// them from the same legacy Wire(), and EmitBuildFuncInPackage just
	// placed them inside Build().
	fset2 := token.NewFileSet()
	file2, err := parser.ParseFile(fset2, filename, spliced, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("re-parse after build splice: %w", err)
	}
	if wireDecl := findFuncDecl(file2, "Wire"); wireDecl != nil {
		startPos := wireDecl.Pos()
		if wireDecl.Doc != nil {
			startPos = wireDecl.Doc.Pos()
		}
		startOff := fset2.Position(startPos).Offset
		endOff := fset2.Position(wireDecl.End()).Offset
		var buf bytes.Buffer
		buf.Write(spliced[:startOff])
		buf.Write(spliced[endOff:])
		spliced = buf.Bytes()
	}

	authored, err := authoredDataComments(filename, spliced)
	if err != nil {
		return nil, err
	}
	// Strip any prior data section (dataset vars + bindData method) and append
	// the freshly-emitted one, so the designer's authored datasets round-trip.
	// Gated on the dataset presence, keeping dataset-free files untouched.
	beforeStrip := spliced
	spliced, err = stripDataSection(filename, spliced, keep)
	if err != nil {
		return nil, err
	}
	// **invariant:** the data section's receiver is the file's own bindData
	// receiver when the file has one. keep-regen re-inserts marked statements
	// verbatim, and they name the receiver the file's bindData carries; a
	// derived receiver would leave every such statement undefined.
	dataRecvVar := models.ReceiverVarName(typeName)
	if bd := findMethodDecl(file, "bindData"); bd != nil && len(bd.Recv.List) == 1 && len(bd.Recv.List[0].Names) == 1 {
		if name := bd.Recv.List[0].Names[0].Name; name != "_" {
			dataRecvVar = name
		}
	}
	dataSection := emitDataSection(doc, reg, typeName, dataRecvVar, packageName, authored)
	if keep["bindData"] && keep["bindRecords"] && keep["bindConditions"] {
		dataSection = ""
	}
	if dataSection != "" {
		spliced = append(append(append([]byte(nil), spliced...), '\n'), dataSection...)
	}
	if dataSection != "" && !keep["bindData"] {
		spliced, err = keepRegenStatements(filename, beforeStrip, spliced)
		if err != nil {
			return nil, err
		}
	}

	withImports, err := ensureImports(filename, spliced, importsFor(reg, packageName, newBuild, dataSection))
	if err != nil {
		return nil, err
	}
	withImports, err = pruneUnusedImports(filename, withImports)
	if err != nil {
		return nil, err
	}
	out, err := format.Source(withImports)
	if err != nil {
		return withImports, fmt.Errorf("gofmt spliced output: %w", err)
	}
	return out, nil
}

// stripDataSection removes the prior generated data block from src — every
// top-level `var … = models.Dataset{…}` declaration and the generated
// `bindData` method — so splice can re-append the current set without
// duplicating. A var GenDecl is removed only when all its specs are Dataset
// literals (a mixed var block — unusual for generated files — is left alone to
// avoid dropping unrelated declarations). keep names the hand-owned bind
// methods (bindData, …): those methods and the dataset-like vars feeding them
// stay in src untouched.
func stripDataSection(filename string, src []byte, keep map[string]bool) ([]byte, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filename, src, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("parse for data-section strip: %w", err)
	}
	type span struct{ start, end int }
	var spans []span
	declSpan := func(d ast.Decl, doc *ast.CommentGroup) {
		startPos := d.Pos()
		if doc != nil {
			startPos = doc.Pos()
		}
		spans = append(spans, span{
			start: fset.Position(startPos).Offset,
			end:   fset.Position(d.End()).Offset,
		})
	}
	for _, d := range file.Decls {
		switch decl := d.(type) {
		case *ast.GenDecl:
			switch {
			case decl.Tok != token.VAR:
			case allDatasetSpecs(decl) && !keep["bindData"],
				allRecordSpecs(decl) && !keep["bindRecords"],
				allModelsSpecs(decl, "FieldConditions") && !keep["bindConditions"]:
				declSpan(decl, decl.Doc)
			}
		case *ast.FuncDecl:
			if decl.Recv != nil && decl.Name != nil && (models.IsBindMethod(decl.Name.Name) && !keep[decl.Name.Name]) {
				declSpan(decl, decl.Doc)
				continue
			}
			// A record-scope setter is named after the scope it drives, so it
			// can't be matched by a fixed name the way the two methods above
			// are; it carries a marker in its doc comment instead. Missing it
			// meant every save appended another copy of the method.
			if decl.Recv != nil && decl.Doc != nil && !keep["bindRecords"] && strings.Contains(decl.Doc.Text(), datasetio.RecordSetterMarker) {
				declSpan(decl, decl.Doc)
			}
		}
	}
	if !keep["bindData"] {
		for _, cg := range bindDataNoteGroups(file) {
			spans = append(spans, span{
				start: fset.Position(cg.Pos()).Offset,
				end:   fset.Position(cg.End()).Offset,
			})
		}
	}
	sort.Slice(spans, func(i, j int) bool { return spans[i].start < spans[j].start })
	if len(spans) == 0 {
		return src, nil
	}
	// file.Decls is in source order, so spans already are — remove back-to-
	// front so earlier offsets stay valid.
	// Remove from the back so earlier offsets stay valid.
	out := src
	for i := len(spans) - 1; i >= 0; i-- {
		s := spans[i]
		end := s.end
		// Swallow a trailing newline so we don't leave a blank gap.
		if end < len(out) && out[end] == '\n' {
			end++
		}
		out = append(append([]byte(nil), out[:s.start]...), out[end:]...)
	}
	return out, nil
}

// allDatasetSpecs reports whether every ValueSpec in gd assigns a
// models.Dataset composite literal.
func allDatasetSpecs(gd *ast.GenDecl) bool {
	saw := false
	for _, spec := range gd.Specs {
		vs, ok := spec.(*ast.ValueSpec)
		if !ok || len(vs.Values) == 0 {
			return false
		}
		for _, v := range vs.Values {
			cl, ok := v.(*ast.CompositeLit)
			if !ok || !isModelsDataset(cl.Type) {
				return false
			}
			saw = true
		}
	}
	return saw
}

// isModelsDataset reports whether t is the type expression `models.Dataset`.
func isModelsDataset(t ast.Expr) bool {
	sel, ok := t.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && id.Name == "models" && sel.Sel.Name == "Dataset"
}

// allRecordSpecs reports whether gd is a var block whose every spec is a
// models.RecordBinding literal — the record-scope twin of allDatasetSpecs.
// allModelsSpecs reports whether every spec in gd is a `models.<typ>{…}`
// literal — the generated var shape for a data-section entry.
func allModelsSpecs(gd *ast.GenDecl, typ string) bool {
	saw := false
	for _, spec := range gd.Specs {
		vs, ok := spec.(*ast.ValueSpec)
		if !ok || len(vs.Values) == 0 {
			return false
		}
		for _, v := range vs.Values {
			cl, ok := v.(*ast.CompositeLit)
			if !ok {
				return false
			}
			sel, ok := cl.Type.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != typ {
				return false
			}
			if x, ok := sel.X.(*ast.Ident); !ok || x.Name != "models" {
				return false
			}
			saw = true
		}
	}
	return saw
}

func allRecordSpecs(gd *ast.GenDecl) bool {
	saw := false
	for _, spec := range gd.Specs {
		vs, ok := spec.(*ast.ValueSpec)
		if !ok || len(vs.Values) == 0 {
			return false
		}
		for _, v := range vs.Values {
			cl, ok := v.(*ast.CompositeLit)
			if !ok || !isModelsRecordBinding(cl.Type) {
				return false
			}
			saw = true
		}
	}
	return saw
}

func isModelsRecordBinding(t ast.Expr) bool {
	sel, ok := t.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && id.Name == "models" && sel.Sel.Name == "RecordBinding"
}

// findFuncDecl returns the top-level FuncDecl with the given exact name,
// or nil if not found.
func findFuncDecl(file *ast.File, name string) *ast.FuncDecl {
	for _, d := range file.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || fn.Name == nil {
			continue
		}
		if fn.Name.Name == name {
			return fn
		}
	}
	return nil
}

// findMethodDecl returns the first top-level method declaration (a FuncDecl
// with a receiver) named name, or nil if not found.
func findMethodDecl(file *ast.File, name string) *ast.FuncDecl {
	for _, d := range file.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Recv == nil || fn.Name == nil {
			continue
		}
		if fn.Name.Name == name {
			return fn
		}
	}
	return nil
}

// bindDataNoteGroups returns the free-standing notes about the data section:
// the comment groups sitting between the last dataset var and the bindData
// method (bindData's own doc comment excluded), in source order. nil when
// there is no bindData method or no dataset var before it.
func bindDataNoteGroups(file *ast.File) []*ast.CommentGroup {
	bd := findMethodDecl(file, "bindData")
	if bd == nil {
		return nil
	}
	start := bd.Pos()
	if bd.Doc != nil {
		start = bd.Doc.Pos()
	}
	var lastVar *ast.GenDecl
	for _, d := range file.Decls {
		decl, ok := d.(*ast.GenDecl)
		if !ok || decl.Tok != token.VAR || !allDatasetSpecs(decl) {
			continue
		}
		if decl.End() < start {
			lastVar = decl
		}
	}
	if lastVar == nil {
		return nil
	}
	var out []*ast.CommentGroup
	for _, cg := range file.Comments {
		if cg.Pos() > lastVar.End() && cg.End() < start && cg != bd.Doc {
			out = append(out, cg)
		}
	}
	return out
}

// authoredData holds the authored text a data-section re-emit must carry: per
// dataset var name, the doc lines beyond the generated header, and each
// free-standing note before bindData.
type authoredData struct {
	datasetDocs   map[string][]string
	bindDataNotes []string
}

// authoredDataComments parses src and extracts the authored comment text the
// data-section re-emit must keep: every dataset var's doc-comment lines
// beyond the generated two-line header, keyed by var name, and the
// free-standing notes between the last dataset var and bindData.
func authoredDataComments(filename string, src []byte) (authoredData, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filename, src, parser.ParseComments)
	if err != nil {
		return authoredData{}, err
	}
	out := authoredData{}
	for _, d := range file.Decls {
		decl, ok := d.(*ast.GenDecl)
		if !ok || decl.Tok != token.VAR || !allDatasetSpecs(decl) || len(decl.Specs) != 1 || decl.Doc == nil {
			continue
		}
		vs, ok := decl.Specs[0].(*ast.ValueSpec)
		if !ok || len(vs.Names) != 1 {
			continue
		}
		var lines []string
		for _, c := range decl.Doc.List {
			if c.Text == dataBindingsHeader1 || c.Text == dataBindingsHeader2 {
				continue
			}
			lines = append(lines, c.Text)
		}
		for len(lines) > 0 && lines[0] == "//" {
			lines = lines[1:]
		}
		for len(lines) > 0 && lines[len(lines)-1] == "//" {
			lines = lines[:len(lines)-1]
		}
		if len(lines) > 0 {
			if out.datasetDocs == nil {
				out.datasetDocs = map[string][]string{}
			}
			out.datasetDocs[vs.Names[0].Name] = lines
		}
	}
	for _, cg := range bindDataNoteGroups(file) {
		parts := make([]string, 0, len(cg.List))
		for _, c := range cg.List {
			parts = append(parts, c.Text)
		}
		out.bindDataNotes = append(out.bindDataNotes, strings.Join(parts, "\n"))
	}
	return out, nil
}

// findBuildDecl returns the `func (recv *typeName) Build()` declaration, or
// nil if not found. Mirrors goread.findBuildMethod. Lives here so the writer
// doesn't depend on the reader package.
func findBuildDecl(file *ast.File, typeName string) *ast.FuncDecl {
	for _, d := range file.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Name == nil || fn.Name.Name != models.BuildMethodName || fn.Recv == nil || len(fn.Recv.List) != 1 {
			continue
		}
		star, ok := fn.Recv.List[0].Type.(*ast.StarExpr)
		if !ok {
			continue
		}
		id, ok := star.X.(*ast.Ident)
		if !ok || id.Name != typeName {
			continue
		}
		return fn
	}
	return nil
}

// ensureImports adds the import paths in want that the spliced source doesn't
// already import. want comes from importsFor over the emitted Build and data
// section — the qualifiers that code actually references, resolved through
// importPathFor — so an import is added exactly when the new code needs it.
// Existing imports are left untouched: goread ignores extras, and the author's
// own imports are theirs to manage.
func ensureImports(filename string, src []byte, want []string) ([]byte, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filename, src, parser.ParseComments|parser.ImportsOnly)
	if err != nil {
		return nil, fmt.Errorf("parse for imports: %w", err)
	}
	have := map[string]bool{}
	// bound is every package name the file's imports already bind. The author's
	// `example.com/garnish/widgets` makes `widgets.NewColorRamp` resolve; adding
	// glimmer's widgets package beside it would bind the name twice and the
	// file would not compile.
	bound := map[string]bool{}
	for _, imp := range file.Imports {
		path, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		have[path] = true
		name := pathpkg.Base(path)
		if imp.Name != nil {
			name = imp.Name.Name
		}
		bound[name] = true
	}
	var missing []string
	for _, p := range want {
		if !have[p] && !bound[pathpkg.Base(p)] {
			missing = append(missing, p)
		}
	}
	if len(missing) == 0 {
		return src, nil
	}
	// Find an insertion point: end of last existing import block, or
	// after the package clause if there is none.
	if block := findImportBlock(file); block != nil {
		// Insert before the closing ')' of the existing import block.
		insertOff := fset.Position(block.End()).Offset - 1 // before ')'
		var buf bytes.Buffer
		buf.Write(src[:insertOff])
		for _, p := range missing {
			fmt.Fprintf(&buf, "\t%q\n", p)
		}
		buf.Write(src[insertOff:])
		return buf.Bytes(), nil
	}
	// No import block — add a fresh one right after the package clause.
	pkgEnd := fset.Position(file.Name.End()).Offset
	// Skip to end of the package line.
	rest := src[pkgEnd:]
	nl := bytes.IndexByte(rest, '\n')
	if nl < 0 {
		nl = len(rest) - 1
	}
	insertOff := pkgEnd + nl + 1
	var buf bytes.Buffer
	buf.Write(src[:insertOff])
	buf.WriteString("\nimport (\n")
	for _, p := range missing {
		fmt.Fprintf(&buf, "\t%q\n", p)
	}
	buf.WriteString(")\n")
	buf.Write(src[insertOff:])
	return buf.Bytes(), nil
}

// findImportBlock returns the parenthesised `import (...)` GenDecl, or nil
// if the file has only line-form imports (or no imports).
func findImportBlock(file *ast.File) *ast.GenDecl {
	for _, d := range file.Decls {
		gd, ok := d.(*ast.GenDecl)
		if !ok || gd.Tok != token.IMPORT {
			continue
		}
		if gd.Lparen != token.NoPos {
			return gd
		}
	}
	return nil
}

// --- node emission ---------------------------------------------------------
//
// emitNode is a verbatim port of the helper that used to live in
// internal/app/export.go. Keeping it here lets gowrite be the single
// owner of widget→source rendering; ExportGo in internal/app now
// delegates to gowrite.

// emitOpaqueNode writes `<var> := <call>` exactly as goread read it, then the
// node's preserved calls, then its children as AddChild edges. The callee is a
// same-package function and needs no import, but its arguments may name other
// packages (newStrip(layout.NewVerticalLayout(8))); the imports are derived
// from the emitted text (importsFor), which sees an argument's qualifier and
// never sees the bare callee, and the file's own package is never imported.
func emitOpaqueNode(body *strings.Builder, reg *catalog.Registry, node *models.NodeJSON, packageName string, vn *models.VarNamer) (string, error) {
	call, _ := node.Props[sourcetrip.OpaqueCallKey].(string)
	if call == "" {
		return "", fmt.Errorf("opaque node %q has no call text", node.ID)
	}
	thisVar := vn.Name(node.ID)
	writeCommentLines(body, node.Props)
	fmt.Fprintf(body, "\t%s := %s\n", thisVar, call)
	for _, line := range opaqueCallLines(thisVar, node.Props) {
		body.WriteString("\t")
		body.WriteString(line)
		body.WriteString("\n")
	}
	for i := range node.Children {
		childVar, err := emitNode(body, reg, &node.Children[i], thisVar, packageName, vn)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(body, "\t%s.AddChild(%s)\n", thisVar, childVar)
	}
	return thisVar, nil
}

// shellAreaMethods maps an AppShell child's "shellArea" prop to the area
// accessor the child is added through.
var shellAreaMethods = map[string]string{"brand": "Brand", "header": "Header", "actions": "Actions"}

func emitNode(body *strings.Builder, reg *catalog.Registry, node *models.NodeJSON, parentVar, packageName string, vn *models.VarNamer) (string, error) {
	if node.Type == sourcetrip.OpaqueType {
		return emitOpaqueNode(body, reg, node, packageName, vn)
	}
	// A saved node using a retired segmented form (ToggleButtonGroup, or a
	// RadioButton wearing the Segmented variant) canonicalizes on save:
	// the writer never emits the old forms. The migration rebuilds the
	// props, so the loaded document is left untouched.
	nodeType, nodeProps := node.Type, node.Props
	if mapped, mprops, ok := catalog.MigrateLegacySegmentedProps(node.Type, node.Props); ok {
		nodeType, nodeProps = mapped, mprops
	}
	// Construction lookup, not receiver lookup: a page named Card that
	// contains a Card must emit inputs.Card, never the document-root
	// stand-in Get would return for the receiver type.
	entry := reg.GetForConstruction(nodeType)
	if entry == nil {
		return "", fmt.Errorf("unknown widget type %q (id=%q)", nodeType, node.ID)
	}
	thisVar := vn.Name(node.ID)
	writeCommentLines(body, nodeProps)
	lines, _, _ := sourcetrip.EmitInPackage(entry.ConstructKey(), thisVar, node.ID, packageName, nodeProps)
	if len(lines) == 0 {
		return "", fmt.Errorf("sourcetrip.Emit produced no Go output for %q (id=%q)", nodeType, node.ID)
	}
	for _, line := range lines {
		body.WriteString("\t")
		body.WriteString(line)
		body.WriteString("\n")
	}
	for _, line := range opaqueCallLines(thisVar, nodeProps) {
		body.WriteString("\t")
		body.WriteString(line)
		body.WriteString("\n")
	}
	// Collect tab labels / icons / kinds / actions once so we can look them
	// up by rail index below. TabView uses AddTab, AddSpacer, and
	// AddActionTab in declaration order, optionally with SetTabIconByName(i,
	// "name") after.
	isTabHost := nodeType == "TabView"
	var tabLabels, tabIcons, tabKinds, tabActions []string
	var tabBadges []int
	if isTabHost {
		tabLabels = stringSliceProp(nodeProps["tabLabels"])
		tabIcons = stringSliceProp(nodeProps["tabIcons"])
		tabKinds = stringSliceProp(nodeProps["tabKinds"])
		tabActions = stringSliceProp(nodeProps["tabActions"])
		tabBadges = intSliceProp(nodeProps["tabBadges"])
	}
	// Stepper is a labeled-child host like TabView, but the step label travels
	// with each child node (Props["stepLabel"]) the way MenuBar carries
	// menuBarTitle — so add / delete / reorder need no parallel array on the
	// parent, and each child is emitted as AddStep("Label", child).
	isStepHost := nodeType == "Stepper"
	// RadioButton-Card is a labeled-child host like Stepper, but the "label" is
	// the target option index, carried on each child (Props["cardIndex"]) and
	// emitted as radio.AddCardChild(i, child). Unlike Tab/Step hosts — which are
	// detected purely by type — Card-ness is per-instance, so gate on the variant:
	// the unified VariantName ("Card") once the enum has converged, or the legacy
	// Props["Variant"] ("RadioCard") before it. A Ring radio emits no children.
	isRadioCardHost := nodeType == "RadioButton" &&
		(nodeProps["VariantName"] == "Card" || isRadioCardVariant(nodeProps["Variant"]))
	isCardHost := nodeType == "Card"
	if isTabHost && len(tabKinds) > 0 {
		// Sparse rail: walk every rail slot in order, pulling content
		// children only when the slot's kind is "tab".
		childIdx := 0
		for railIdx, kind := range tabKinds {
			label := ""
			if railIdx < len(tabLabels) {
				label = tabLabels[railIdx]
			}
			switch kind {
			case "spacer":
				fmt.Fprintf(body, "\t%s.AddSpacer()\n", thisVar)
			case "action":
				// New shape: action owns a menu Container at childIdx
				// whose Button children become menu items. Emit one
				// AddMenuAction call carrying the items inline. The
				// Container itself is NOT emitted as a separate node —
				// at runtime it has no widget of its own; AddMenuAction
				// builds the Menu from the items slice.
				//
				// The child at childIdx is this slot's menu only when it
				// carries the id goread gives that slot's menu
				// (`<rail>_action_menu_<label>`, synthesizeMenuContainer).
				// A plain action ahead of a menu action owns no child, so
				// the next slot's menu must stay where it is.
				if childIdx < len(node.Children) {
					menuChild := node.Children[childIdx]
					if menuChild.Type == "Container" && strings.HasSuffix(menuChild.ID, "_action_menu_"+label) {
						emitMenuActionItems(body, thisVar, label, menuChild)
						childIdx++
						// Icon (if any) still belongs to the rail entry.
						if railIdx < len(tabIcons) && tabIcons[railIdx] != "" {
							fmt.Fprintf(body, "\t%s.SetTabIconByName(%d, %s)\n", thisVar, railIdx, strconv.Quote(tabIcons[railIdx]))
						}
						continue
					}
				}
				// Legacy shape: no menu Container child — fall back to
				// AddActionTab + optional handler name from tabActions.
				handler := "nil"
				if railIdx < len(tabActions) && tabActions[railIdx] != "" {
					handler = tabActions[railIdx]
				}
				fmt.Fprintf(body, "\t%s.AddActionTab(%s, %s)\n", thisVar, strconv.Quote(label), handler)
			default: // "tab"
				if childIdx >= len(node.Children) {
					continue
				}
				child := node.Children[childIdx]
				childVar, err := emitNode(body, reg, &child, thisVar, packageName, vn)
				if err != nil {
					return "", err
				}
				fmt.Fprintf(body, "\t%s.AddTab(%s, %s)\n", thisVar, strconv.Quote(label), childVar)
				childIdx++
			}
			if railIdx < len(tabIcons) && tabIcons[railIdx] != "" {
				fmt.Fprintf(body, "\t%s.SetTabIconByName(%d, %s)\n", thisVar, railIdx, strconv.Quote(tabIcons[railIdx]))
			}
			if kind != "spacer" && kind != "action" && railIdx < len(tabBadges) && tabBadges[railIdx] > 0 {
				fmt.Fprintf(body, "\t%s.SetTabBadgeCount(%d, %d)\n", thisVar, railIdx, tabBadges[railIdx])
			}
		}
		// Any trailing children (no kinds slot reserved for them) fall
		// through to plain AddTab calls so the doc round-trips even when
		// tabKinds is shorter than Children (legacy save + a fresh
		// canvas-added tab).
		for ; childIdx < len(node.Children); childIdx++ {
			child := node.Children[childIdx]
			childVar, err := emitNode(body, reg, &child, thisVar, packageName, vn)
			if err != nil {
				return "", err
			}
			railIdx := len(tabKinds) + (childIdx - tailDestinationCount(tabKinds, childIdx))
			label := ""
			if railIdx < len(tabLabels) {
				label = tabLabels[railIdx]
			}
			fmt.Fprintf(body, "\t%s.AddTab(%s, %s)\n", thisVar, strconv.Quote(label), childVar)
			if railIdx < len(tabIcons) && tabIcons[railIdx] != "" {
				fmt.Fprintf(body, "\t%s.SetTabIconByName(%d, %s)\n", thisVar, railIdx, strconv.Quote(tabIcons[railIdx]))
			}
			if railIdx < len(tabBadges) && tabBadges[railIdx] > 0 {
				fmt.Fprintf(body, "\t%s.SetTabBadgeCount(%d, %d)\n", thisVar, railIdx, tabBadges[railIdx])
			}
		}
		_ = parentVar
		return thisVar, nil
	}
	var cardActionVars []string
	shellPageCount := 0
	// A Card's two slots (body content vs the actions row) render
	// independently of call order, but the re-parse derives child order
	// from edge-statement order: interleaved AddChild/SetActions would
	// re-parse into a different order and the file would never settle.
	// Partition body content first, actions-row children last, so the
	// single trailing SetActions reproduces the same order it read.
	children := node.Children
	if isCardHost {
		children = partitionCardChildren(node.Children)
	}
	for i, child := range children {
		childVar, err := emitNode(body, reg, &child, thisVar, packageName, vn)
		if err != nil {
			return "", err
		}
		switch {
		case node.Type == "MenuBar":
			if title, ok := child.Props["menuBarTitle"].(string); ok && title != "" {
				fmt.Fprintf(body, "\t%s.Add(%s, %s)\n", thisVar, strconv.Quote(title), childVar)
				continue
			}
		case node.Type == "Toolbar":
			// Each section child mounts in order; its fold policy rides
			// on the child node (Props["toolbarPriority"] /
			// Props["toolbarCollapse"]) and emits as explicit calls so a
			// hand-tuned bar round-trips byte-for-byte. Absent policy is
			// the model default (priority 0, model-derived collapse) and
			// emits nothing.
			fmt.Fprintf(body, "\t%s.AddChild(%s)\n", thisVar, childVar)
			if prio, ok := toolbarPriorityOf(child); ok {
				fmt.Fprintf(body, "\t%s.SetSectionPriority(%s, %d)\n", thisVar, childVar, prio)
			}
			if mode, ok := child.Props["toolbarCollapse"].(string); ok && (mode == "spill" || mode == "compact") {
				fmt.Fprintf(body, "\t%s.SetSectionCollapse(%s, inputs.ToolbarCollapse%s)\n", thisVar, childVar, capitalizeCollapse(mode))
			}
			continue
		case isTabHost && i < len(tabLabels):
			fmt.Fprintf(body, "\t%s.AddTab(%s, %s)\n", thisVar, strconv.Quote(tabLabels[i]), childVar)
			if i < len(tabIcons) && tabIcons[i] != "" {
				fmt.Fprintf(body, "\t%s.SetTabIconByName(%d, %s)\n", thisVar, i, strconv.Quote(tabIcons[i]))
			}
			if i < len(tabBadges) && tabBadges[i] > 0 {
				fmt.Fprintf(body, "\t%s.SetTabBadgeCount(%d, %d)\n", thisVar, i, tabBadges[i])
			}
			continue
		case isStepHost:
			// Each child is a step; its label rides on the child node
			// (Props["stepLabel"]). Empty when unauthored — glimmer's AddStep
			// still creates the step. A workflow-bound step also carries its
			// state id (Props["stepKey"]), pinned after the add so the rail
			// can navigate and sync by key.
			label, _ := child.Props["stepLabel"].(string)
			fmt.Fprintf(body, "\t%s.AddStep(%s, %s)\n", thisVar, strconv.Quote(label), childVar)
			if key, _ := child.Props["stepKey"].(string); key != "" {
				fmt.Fprintf(body, "\t%s.SetStepKey(%d, %s)\n", thisVar, i, strconv.Quote(key))
			}
			if done, _ := child.Props["stepCompleted"].(bool); done {
				fmt.Fprintf(body, "\t%s.SetStepCompleted(%d, true)\n", thisVar, i)
			}
			continue
		case isRadioCardHost:
			// Each child is a card's embedded content; its target option index
			// rides on the child node (Props["cardIndex"], default 0). glimmer's
			// AddCardChild routes it into that option's content container.
			fmt.Fprintf(body, "\t%s.AddCardChild(%d, %s)\n", thisVar, cardIndexOf(child), childVar)
			continue
		case isCardHost:
			// Only children declared as actions ride the shared actions
			// row: collect them, then emit a single SetActions in
			// declaration order below. (Collected after the loop so
			// children construct first.) A plain AddChild falls through
			// to the AddChild emit below — body content is not actions.
			if isCardAction(child) {
				cardActionVars = append(cardActionVars, childVar)
				continue
			}
		case node.Type == "NotificationList":
			// Every child of a NotificationList is an authored Notice —
			// AddNotice owns membership (the Concat source list), not the
			// plain BaseWidget child list AddChild appends to.
			fmt.Fprintf(body, "\t%s.AddNotice(%s)\n", thisVar, childVar)
			continue
		case nodeType == "AppShell":
			if area, _ := child.Props["shellArea"].(string); shellAreaMethods[area] != "" {
				fmt.Fprintf(body, "\t%s.%s().AddChild(%s)\n", thisVar, shellAreaMethods[area], childVar)
				continue
			}
			title, _ := child.Props["pageTitle"].(string)
			icon, _ := child.Props["pageIcon"].(string)
			fmt.Fprintf(body, "\t%s.AddPage(%s, %s, %s)\n", thisVar, strconv.Quote(title), strconv.Quote(icon), childVar)
			// SetPageBadgeCount is indexed by page, not by child: the area
			// children beside the pages do not count.
			if badge := intSliceProp([]interface{}{child.Props["pageBadge"]}); badge[0] > 0 {
				fmt.Fprintf(body, "\t%s.SetPageBadgeCount(%d, %d)\n", thisVar, shellPageCount, badge[0])
			}
			shellPageCount++
			continue
		}
		fmt.Fprintf(body, "\t%s.AddChild(%s)\n", thisVar, childVar)
	}
	if isCardHost && len(cardActionVars) > 0 {
		fmt.Fprintf(body, "\t%s.SetActions(%s)\n", thisVar, strings.Join(cardActionVars, ", "))
	}
	_ = parentVar
	return thisVar, nil
}

// isRadioCardVariant reports whether a RadioButton's Variant prop selects the
// Card variant (the only one with droppable per-option content). The enum prop
// is normally stored as its const name ("RadioCard") by the parser, but a live
// edit may leave a numeric ordinal (RadioCard == 1); accept both.
func isRadioCardVariant(v any) bool {
	switch t := v.(type) {
	case string:
		return t == "RadioCard"
	case int:
		return t == 1
	case int64:
		return t == 1
	case float64:
		return t == 1
	}
	return false
}

// isCardAction reports whether a Card child was declared as actions-row
// content (Props["cardAction"], set by goread for SetActions children and
// by pagegen for Button children). Only those ride SetActions; every
// other child is body content and emits as AddChild.
func isCardAction(child models.NodeJSON) bool {
	v, _ := child.Props["cardAction"].(bool)
	return v
}

// partitionCardChildren orders a Card's children for emission: body
// content first, actions-row children last, each in declaration order.
// See the emit loop above for why the partition is load-bearing.
func partitionCardChildren(children []models.NodeJSON) []models.NodeJSON {
	ordered := make([]models.NodeJSON, 0, len(children))
	for _, c := range children {
		if !isCardAction(c) {
			ordered = append(ordered, c)
		}
	}
	for _, c := range children {
		if isCardAction(c) {
			ordered = append(ordered, c)
		}
	}
	return ordered
}

// cardIndexOf returns the target option index a Card child is bound to
// (Props["cardIndex"]), defaulting to 0 when unset. JSON round-trips ints as
// float64, so coerce the common numeric shapes.
func cardIndexOf(child models.NodeJSON) int {
	switch n := child.Props["cardIndex"].(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	}
	return 0
}

// toolbarPriorityOf returns a Toolbar section child's fold priority
// (Props["toolbarPriority"]) and whether one is authored. Absent means
// the model default (0, foldable); negative pins the fixed head. JSON
// round-trips ints as float64, so coerce the common numeric shapes.
func toolbarPriorityOf(child models.NodeJSON) (int, bool) {
	switch n := child.Props["toolbarPriority"].(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		return int(n), true
	}
	return 0, false
}

// capitalizeCollapse maps a stored collapse word to its inputs enum
// suffix ("spill" → "Spill" for inputs.ToolbarCollapseSpill).
func capitalizeCollapse(mode string) string {
	if mode == "compact" {
		return "Compact"
	}
	return "Spill"
}

// emitMenuActionItems writes the AddMenuAction call for an action tab
// whose menu host Container is menuChild. Each Button child becomes one
// menus.MenuItem with its Label and an OnClick set to the
// Button.Props["onClick"] handler when Connect wired one, or omitted
// when not. Non-Button children are skipped so the file stays parseable
// — if the user dropped a non-Button into the menu Container by
// accident, we just leave it out of the menu rather than fail.
//
// The emitted shape matches what goread expects:
//
//	tv.AddMenuAction("Settings", []menus.MenuItem{
//	    {Label: "Profile", OnClick: profileClicked},
//	    {Label: "Sign out"},
//	})
//
// Reports whether it emitted a menus.MenuItem literal, so the caller only
// claims the "menus" import when the body actually references the package —
// an empty menu emits `AddMenuAction(label, nil)` and needs no import.
func emitMenuActionItems(body *strings.Builder, thisVar, label string, menuChild models.NodeJSON) (usedMenus bool) {
	items := make([]models.NodeJSON, 0, len(menuChild.Children))
	for i := range menuChild.Children {
		if menuChild.Children[i].Type == "Button" {
			items = append(items, menuChild.Children[i])
		}
	}
	if len(items) == 0 {
		fmt.Fprintf(body, "\t%s.AddMenuAction(%s, nil)\n", thisVar, strconv.Quote(label))
		return false
	}
	fmt.Fprintf(body, "\t%s.AddMenuAction(%s, []menus.MenuItem{\n", thisVar, strconv.Quote(label))
	for _, btn := range items {
		text, _ := btn.Props["text"].(string)
		handler := buttonOnClickHandler(btn)
		if handler == "" {
			fmt.Fprintf(body, "\t\t{Label: %s},\n", strconv.Quote(text))
		} else {
			fmt.Fprintf(body, "\t\t{Label: %s, OnClick: %s},\n", strconv.Quote(text), handler)
		}
	}
	fmt.Fprint(body, "\t})\n")
	return true
}

// buttonOnClickHandler pulls the Connect-wired click handler name off a
// Button NodeJSON, mirroring the key sourcetrip uses for the standalone
// SubscribeClicked record. Returns "" when no handler is wired so emit
// omits the field rather than writing OnClick: "".
func buttonOnClickHandler(btn models.NodeJSON) string {
	if v, ok := btn.Props["onClick"].(string); ok {
		return v
	}
	return ""
}

// tailDestinationCount returns the number of "tab" entries among the first
// childIdx slots of kinds — used to map a trailing-child index past the
// kinds slice back to a rail index when the doc has more children than
// kinds entries reserved.
func tailDestinationCount(kinds []string, childIdx int) int {
	n := 0
	for i := 0; i < len(kinds) && i < childIdx; i++ {
		if kinds[i] == "tab" || kinds[i] == "" {
			n++
		}
	}
	return n
}

// stringSliceProp normalises a prop value into a []string, accepting
// either a []string or the []interface{} shape a JSON / goread round-trip
// produces. Non-string entries are dropped; a missing/other value yields
// nil.
// intSliceProp reads an int-slice prop (tabBadges), tolerating the
// []interface{} shape a JSON/source round-trip produces — entries arrive
// as ints from the parser and float64s from JSON.
func intSliceProp(v interface{}) []int {
	switch s := v.(type) {
	case []int:
		return s
	case []interface{}:
		out := make([]int, 0, len(s))
		for _, x := range s {
			switch n := x.(type) {
			case int:
				out = append(out, n)
			case int64:
				out = append(out, int(n))
			case float64:
				out = append(out, int(n))
			case float32:
				out = append(out, int(n))
			default:
				out = append(out, 0)
			}
		}
		return out
	case []float64:
		out := make([]int, 0, len(s))
		for _, x := range s {
			out = append(out, int(x))
		}
		return out
	}
	return nil
}

func stringSliceProp(v interface{}) []string {
	switch s := v.(type) {
	case []string:
		return s
	case []interface{}:
		out := make([]string, 0, len(s))
		for _, x := range s {
			if str, ok := x.(string); ok {
				out = append(out, str)
			}
		}
		return out
	}
	return nil
}

func formatArg(a models.Arg) string {
	if a.Type == "color.RGBA" {
		if s, ok := a.Value.(string); ok {
			if r, g, b, al, ok := parseHexRGBA(s); ok {
				return fmt.Sprintf("color.RGBA{R:%d,G:%d,B:%d,A:%d}", r, g, b, al)
			}
		}
		return "color.RGBA{A:0xff}"
	}
	switch v := a.Value.(type) {
	case int:
		return strconv.Itoa(v)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case string:
		return strconv.Quote(v)
	case bool:
		if v {
			return "true"
		}
		return "false"
	default:
		return fmt.Sprintf("%v", v)
	}
}

// parseHexRGBA decodes a "#rrggbbaa" hex string into its component bytes,
// delegating to the canonical codec in theme so wire args and every other color
// slot agree on the string form.
func parseHexRGBA(s string) (r, g, b, a uint8, ok bool) {
	c, ok := theme.ParseHexColor(s)
	if !ok {
		return
	}
	return c.R, c.G, c.B, c.A, true
}

// compositeImportPath and remapImportPath are the packages emitted by
const (
	compositeImportPath = "example.com/garnish/pkg/icons/composite"
	projectIconImport   = "example.com/garnish/pkg/icons/project"
)

// scaffoldSibling writes a stub <stem>.go next to <stem>.glimmer.go when
// that file doesn't already exist, containing the receiver struct and a
// New<T>() constructor that calls Build(). Existing files are never touched
// — the user (or a prior scaffold) owns them. Errors are returned but
// callers may choose to treat them as soft.
//
// baseKey is the embedded base's registry key (e.g. "*dialogs.Dialog"); "" or
// "*core.BaseWidget" both yield the default BaseWidget root. goread reads this
// embed back to reconstruct the root's base on reopen, so the embedded type
// here and detectRootBaseKey there must agree.
func scaffoldSibling(glimmerPath, baseKey string) error {
	dir := filepath.Dir(glimmerPath)
	stem := strings.TrimSuffix(filepath.Base(glimmerPath), ".glimmer.go")
	if stem == "" {
		return nil
	}
	siblingPath := filepath.Join(dir, stem+".go")
	if _, err := os.Stat(siblingPath); err == nil {
		return nil // already exists — don't clobber
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	base := rootBaseSpecFromKey(baseKey)
	typeName := models.DeriveReceiverTypeName(glimmerPath)
	recvVar := models.ReceiverVarName(typeName)
	rootID := recvVar
	pkg := packageNameFor(glimmerPath)
	var b bytes.Buffer
	fmt.Fprintf(&b, "package %s\n\n", pkg)
	fmt.Fprintf(&b, "import %q\n\n", base.importPath)
	fmt.Fprintf(&b, "// %s is the root widget defined by %s.glimmer.go. Build() (in that\n", typeName, stem)
	b.WriteString("// file) lays out the initial child tree; add any extra setup below.\n")
	fmt.Fprintf(&b, "type %s struct {\n\t*%s.%s\n}\n\n", typeName, base.pkg, base.typeName)
	fmt.Fprintf(&b, "// New%s constructs a %s: seeds the base widget, runs Build() to install\n", typeName, typeName)
	b.WriteString("// the designer-defined layout, then performs any further wiring.\n")
	fmt.Fprintf(&b, "func New%s() *%s {\n", typeName, typeName)
	fmt.Fprintf(&b, "\t%s := &%s{%s: %s.%s(%q)}\n", recvVar, typeName, base.typeName, base.pkg, base.ctor, rootID)
	fmt.Fprintf(&b, "\t%s.Build()\n", recvVar)
	b.WriteString("\t// ...further setup (window manager, behaviour wiring) goes here.\n")
	fmt.Fprintf(&b, "\treturn %s\n}\n", recvVar)
	out, err := format.Source(b.Bytes())
	if err != nil {
		out = b.Bytes()
	}
	return atomicfile.Write(siblingPath, out, 0o644)
}

// rootBaseSpec describes the embedded base type a scaffolded receiver struct
// uses: its package qualifier, type name, constructor, embed-field name (the
// type name), and import path.
type rootBaseSpec struct {
	pkg, typeName, ctor, importPath string
}

// rootBaseSpecFromKey derives a rootBaseSpec from a registry key "*pkg.Type".
// An empty or unrecognised key yields the default *core.BaseWidget root.
func rootBaseSpecFromKey(baseKey string) rootBaseSpec {
	def := rootBaseSpecVal("core", "BaseWidget")
	if baseKey == "" || baseKey == catalog.RootRegistryKey || !catalog.IsRootableBase(baseKey) {
		return def
	}
	trimmed := strings.TrimPrefix(baseKey, "*")
	dot := strings.LastIndex(trimmed, ".")
	if dot <= 0 {
		return def
	}
	return rootBaseSpecVal(trimmed[:dot], trimmed[dot+1:])
}

func rootBaseSpecVal(pkg, typeName string) rootBaseSpec {
	return rootBaseSpec{
		pkg:        pkg,
		typeName:   typeName,
		ctor:       "New" + typeName,
		importPath: "github.com/ricochet2200/glimmer/" + pkg,
	}
}

// dataUnchanged reports whether doc's datasets, record bindings and field
// conditions equal the ones src's own declarations parse to. An unreadable
// declaration counts as changed, so the regenerate path stays the default.
func dataUnchanged(filename string, src []byte, doc *models.Document) bool {
	ds, err := datasetio.Parse(filename, src)
	if err != nil {
		return false
	}
	rs, err := datasetio.ParseRecords(filename, src)
	if err != nil {
		return false
	}
	cs, err := datasetio.ParseConditions(filename, src)
	if err != nil {
		return false
	}
	return sameJSON(ds, doc.Datasets) && sameJSON(rs, doc.RecordBindings) && sameJSON(cs, doc.Conditions)
}

func sameJSON[T any](a, b []T) bool {
	if len(a) == 0 && len(b) == 0 {
		return true
	}
	x, err1 := json.Marshal(a)
	y, err2 := json.Marshal(b)
	return err1 == nil && err2 == nil && bytes.Equal(x, y)
}
