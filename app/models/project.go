// Package project holds the in-memory shape of a garnish document
// (widget tree + UML domain entities) and the structural mutations the
// designer performs on it. Persistence lives in the sibling package
// internal/project/garnishemit, which round-trips Document through Go
// source. JSON used to live here; encoding/json was retired in favour
// of typed Go literals so renames flow through the compiler instead of
// a migration shim.
package models

import (
	"go/ast"
	"os"
	"path/filepath"
	"strings"

	"github.com/ricochet2200/glimmer/catalog"
)

// BuildMethodName is the fixed name of the layout method garnish reads and
// rewrites in every .glimmer.go file. The method has a pointer receiver
// whose type is DeriveReceiverTypeName(path); the receiver IS the document
// root, so the body parents children with <recv>.AddChild(...) and sets
// root-node props via <recv>.SetX(...). There is no return value.
const BuildMethodName = "Build"

// DeriveReceiverTypeName returns the receiver type for a .glimmer.go file's
// Build method. For "main_page.glimmer.go" it returns "MainPage"; for
// "shell_layout.glimmer.go" or "shell-layout.glimmer.go", "ShellLayout".
// Both underscores and hyphens are word separators. When the basename is
// empty or non-derivable (e.g. ".glimmer.go") it falls back to "Root".
// Multiple .glimmer.go files can live in the same Go package as long as
// each uses a distinct receiver type (which the distinct filenames give).
func DeriveReceiverTypeName(path string) string {
	base := filepath.Base(path)
	stem := strings.TrimSuffix(base, ".glimmer.go")
	if stem == "" || stem == base {
		return "Root"
	}
	parts := strings.FieldsFunc(stem, func(r rune) bool { return r == '_' || r == '-' })
	var b strings.Builder
	for _, p := range parts {
		if p == "" {
			continue
		}
		b.WriteString(strings.ToUpper(p[:1]))
		b.WriteString(p[1:])
	}
	if b.Len() == 0 {
		return "Root"
	}
	return b.String()
}

// OwnBuildReceiver returns the receiver type of the single pointer-receiver
// Build method declared in file, or "" when there is none or more than one.
// It names the document of a .glimmer.go whose type is not the file-name
// derivation (access_request.glimmer.go building an AccessRequestCard).
func OwnBuildReceiver(file *ast.File) string {
	found := ""
	for _, d := range file.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Name == nil || fn.Name.Name != BuildMethodName || fn.Recv == nil || len(fn.Recv.List) != 1 {
			continue
		}
		star, ok := fn.Recv.List[0].Type.(*ast.StarExpr)
		if !ok {
			continue
		}
		id, ok := star.X.(*ast.Ident)
		if !ok || found != "" {
			return ""
		}
		found = id.Name
	}
	return found
}

// reservedQualifiers are package import names that may appear inside a
// Build method body; a receiver variable must not shadow one of them.
var reservedQualifiers = map[string]bool{
	"core": true, "containers": true, "dialogs": true, "display": true,
	"dock": true, "editors": true, "files": true, "graphs": true,
	"inputs": true, "layout": true, "menus": true,
	"render": true, "system": true, "uml": true, "theme": true,
	"material": true, "color": true, "widgets": true,
}

// ReceiverVarName returns the conventional receiver variable for a type
// name: the type name with its first letter lowercased ("MainPage" ->
// "mainPage", "Toolbar" -> "toolbar"). If that would shadow a package
// qualifier that can appear in a Build body (e.g. "Uml" -> "uml" shadows
// the uml package), a trailing underscore is appended.
func ReceiverVarName(typeName string) string {
	if typeName == "" {
		return "r"
	}
	v := strings.ToLower(typeName[:1]) + typeName[1:]
	if reservedQualifiers[v] {
		return v + "_"
	}
	return v
}

// ModulePath walks up from startDir looking for a go.mod and returns its
// declared module path. Returns "" if no go.mod is found or it has no
// module line.
func ModulePath(startDir string) string {
	dir := startDir
	for {
		body, err := os.ReadFile(filepath.Join(dir, "go.mod"))
		if err == nil {
			for _, line := range strings.Split(string(body), "\n") {
				line = strings.TrimSpace(line)
				if strings.HasPrefix(line, "module ") {
					return strings.TrimSpace(strings.TrimPrefix(line, "module "))
				}
			}
			return ""
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

// PackageImportPath returns the Go import path of the package containing
// filePath, by joining the nearest go.mod's module path with the directory
// of filePath relative to that go.mod. Returns "" if no go.mod is found.
func PackageImportPath(filePath string) string {
	dir := filepath.Dir(filePath)
	// Find the go.mod directory.
	modDir := dir
	for {
		if _, err := os.Stat(filepath.Join(modDir, "go.mod")); err == nil {
			break
		}
		parent := filepath.Dir(modDir)
		if parent == modDir {
			return ""
		}
		modDir = parent
	}
	mod := ModulePath(modDir)
	if mod == "" {
		return ""
	}
	rel, err := filepath.Rel(modDir, dir)
	if err != nil || rel == "." {
		return mod
	}
	return mod + "/" + filepath.ToSlash(rel)
}

// NodeJSON is the in-memory representation of a single Widget. Type
// names the constructor (e.g. "Button", "VerticalLayout"); ID is the
// stable identifier; Props are constructor + setter arguments;
// Children is the nested subtree. The "JSON" suffix is historic — the
// type predates the move to Go-source persistence.
type NodeJSON struct {
	Type     string
	ID       string
	Props    map[string]interface{}
	Children []NodeJSON
}

// Arg describes one argument supplied to a wired method's parameter slot.
// Each Arg is either a constant literal (FromSignal == false) or a
// pass-through of one of the signal's payload values (FromSignal ==
// true). FromSignalIdx names which signal payload index the slot reads
// — irrelevant when the signal is single-payload (the index defaults
// to 0), important when the signal carries 2+ payloads and the user
// has chosen which one threads into this slot. Type is the slot's Go
// type for FromSignal slots, or the literal value's type for constants.
type Arg struct {
	Type          string
	Value         interface{}
	FromSignal    bool
	FromSignalIdx int

	// FromSignalField, when non-empty on a FromSignal slot, projects one
	// scalar field out of the payload struct instead of passing the whole
	// payload — string(v.Key) rather than v — so a handler can take a plain
	// scalar and stay source-agnostic. The field must be one the sender
	// signal's catalog entry declares (SignalEntry.Fields); the declaration
	// owns the optional cast, which gowrite re-derives on every emit.
	FromSignalField string

	// FromSignalColumn, when non-empty on a FromSignal slot, projects one
	// bound column's value out of the payload's row record — the map the
	// sender signal's catalog entry locates via SignalEntry.Record —
	// asserted to Type (v.Node.Record["state"].(string)). Mutually
	// exclusive with FromSignalField. The assert is unguarded: the
	// connector only offers columns the sender's dataset fetches, so a
	// missing key means the wire outlived its column and should fail
	// loudly.
	FromSignalColumn string
}

// Wire describes a single signal→method connection between two widgets.
// Connections persist as Go code in the Wire(root) function of the
// .glimmer.go file — not in the project save file. Wires is populated
// by goread when parsing an existing Wire() function and consumed by
// gowrite when regenerating it.
type Wire struct {
	SenderID         string
	SenderType       string
	SignalName       string
	SignalParamType  string   // legacy single-payload shorthand
	SignalParamTypes []string // canonical payload list for multi-payload signals
	ReceiverID       string
	ReceiverType     string
	Method           string
	PassSignalParam  bool
	Args             []Arg

	// OpenDialog, when non-empty, makes this an "open dialog" action wire
	// instead of a widget-method call: the sender's signal builds the named
	// dialog page (a project widget whose root is a *dialogs.Dialog) and opens
	// it as an overlay. ReceiverID / Method / Args are unused in that mode; the
	// signal payload is discarded. gowrite emits `<pkg>.New<Name>().OpenIn(root)`
	// and goread parses that shape back into this field.
	OpenDialog string

	// Case, when non-empty, scopes this wire to one case of a multiplexed
	// signal — a signal whose catalog entry declares a SignalCase (a Tree's
	// RowAction fires for every action-column button; Col says which). The
	// value is the discriminant literal, e.g. "3" for column 3. gowrite emits
	// a guard (`if v.Col != 3 { return }`) and threads the case payload
	// (v.Row) to the handler in place of the bundle; goread parses that shape
	// back. Empty on a signal with no declared SignalCase — the two travel
	// together, and a Case on an uncased signal is ignored by the emitter.
	Case string
}

// IsOpenDialog reports whether this wire is an "open dialog" action rather
// than a widget-method call.
func (w Wire) IsOpenDialog() bool { return w.OpenDialog != "" }

// SignalParams returns the wire's canonical signal payload list,
// folding the legacy SignalParamType into a one-element slice when
// SignalParamTypes is empty.
func (w Wire) SignalParams() []string {
	if len(w.SignalParamTypes) > 0 {
		return w.SignalParamTypes
	}
	if w.SignalParamType == "" {
		return nil
	}
	return []string{w.SignalParamType}
}

// Document is what gets written to a .garnish.go project file.
type Document struct {
	// Version lets us future-proof the on-disk format. M8 shipped v1;
	// bump if the Go-source layout changes incompatibly.
	Version int
	Root    NodeJSON
	// Wires is the in-memory list of signal→method connections for this
	// page. Not serialised to the project file — lives in the Wire()
	// function of the .glimmer.go file.
	Wires []Wire

	// Datasets is the in-memory list of named data queries authored in the
	// Configure-data wizard. Like Wires, they are not in the project save file — they
	// persist as package-level `var <Name>Dataset = models.Dataset{…}`
	// declarations in the page's sibling .go file (gowrite/goread).
	Datasets []Dataset

	// RecordBindings is the in-memory list of record-scope bindings — each
	// scopes a container to one row of a table and binds its child fields to
	// columns. Like Datasets, they persist as package-level
	// `var <Target>Record = models.RecordBinding{…}` declarations in the
	// page's sibling .go file (gowrite/goread), not the project save file.
	RecordBindings []RecordBinding

	// Conditions is the in-memory list of instance field conditions authored
	// in the inspector (see FieldConditions). Like Datasets they persist as
	// package-level vars in the page's sibling .go file.
	Conditions []FieldConditions

	// UML domain content. Persisted alongside the widget tree so a
	// freshly-opened project re-renders the diagram exactly as the user
	// left it. The generator (separate package) consumes them at build
	// time to emit Go structs, table migrations, and pub/sub
	// scaffolding.
	Tables     []Table
	Blobs      []BlobNode
	Files      []File
	Series     []Series
	Tenants    []Tenant
	References []Reference

	// ShownGroups lists the UML filter group IDs the user has shown
	// (see pages.tableGroup: "frag:<name>" or "other"). Persisting what
	// is shown — not what is hidden — means a group added later starts
	// hidden. ShownGroups == nil && ShownTables == nil means the filter
	// was never set and the first-open default applies; any user change
	// sets ShownGroups to a non-nil slice, even an empty one.
	ShownGroups []string

	// ShownTables lists table NodeIDs shown individually, whatever
	// their groups (ghost-pill reveals, card-menu actions).
	ShownTables []string

	// HiddenGroups is a LEGACY input only: older project files persisted
	// the hidden group IDs. It is read from those files, converted to
	// ShownGroups on the first import, and never written again.
	HiddenGroups []string

	// Pinned lists UML node IDs the user pinned in place. Persisted so a
	// revisit re-applies them during auto-arrange — pinned cards keep
	// their positions while the free cards arrange around them. IDs with
	// no live node (renamed or removed tables) are ignored, never an
	// error.
	Pinned []string

	// EdgeWaypoints lists hand-placed routing points per semantic edge
	// (see models.EdgeWaypoints). Re-applied to the seeded graph edges
	// after every load; entries whose edge is gone are ignored, and a
	// full auto-arrange clears them — a fresh layout owns its routes.
	EdgeWaypoints []EdgeWaypoints

	// ThemeIconOverrides maps glimmer semantic icon names (e.g. "save",
	// "edit") to the icon name to use instead. Values may be material
	// set names (e.g. "content_save") or project-local names (loaded
	// from the project icons/ directory). Applied at theme-build time
	// so the entire app sees the override — not just individual widget
	// instances.
	ThemeIconOverrides map[string]string

	// Variants holds the project's user-authored widget variants (glimmer
	// catalog.Variant values). Unlike Datasets, they are project-wide, so they
	// persist in a single generated file (app/models/variantio) rather than per
	// page, and are re-registered into glimmer's catalog on project open.
	Variants []catalog.Variant
}

// CurrentVersion is the version stamp written to new documents.
const CurrentVersion = 1

// New returns an empty document with a single root container node.
// The root always has a Vertical layout so dropped widgets are stacked
// in order, matching the canvas's own arrangement.
func New() *Document {
	return &Document{
		Version: CurrentVersion,
		Root: NodeJSON{
			Type: "Container",
			ID:   "root",
			Props: map[string]interface{}{
				"layout":  "Vertical",
				"spacing": 8,
			},
		},
	}
}

// NewDialog returns an empty document whose root is a Dialog surface, for
// authoring a modal/popup in the designer. The body uses a Vertical layout so
// dropped widgets stack like a normal container; the canvas renders the
// Dialog's surface inline (DesignMode) while it is edited.
func NewDialog() *Document {
	return &Document{
		Version: CurrentVersion,
		Root: NodeJSON{
			Type: "Dialog",
			ID:   "root",
			Props: map[string]interface{}{
				"Title":   "Dialog",
				"layout":  "Vertical",
				"spacing": 8,
			},
		},
	}
}

// AddChild appends child under parent, identified by ID. Returns false if
// no node with that ID exists in the tree.
func (d *Document) AddChild(parentID string, child NodeJSON) bool {
	return addChild(&d.Root, parentID, child)
}

func addChild(node *NodeJSON, parentID string, child NodeJSON) bool {
	if node.ID == parentID {
		node.Children = append(node.Children, child)
		return true
	}
	for i := range node.Children {
		if addChild(&node.Children[i], parentID, child) {
			return true
		}
	}
	return false
}

// InsertChild inserts child under parent at the given index. index is
// clamped to [0, len(parent.Children)] so callers can pass -1 / a huge
// number for "append" without an explicit length lookup. Returns false
// if no node with parentID exists.
func (d *Document) InsertChild(parentID string, index int, child NodeJSON) bool {
	return insertChild(&d.Root, parentID, index, child)
}

func insertChild(node *NodeJSON, parentID string, index int, child NodeJSON) bool {
	if node.ID == parentID {
		if index < 0 {
			index = 0
		}
		if index > len(node.Children) {
			index = len(node.Children)
		}
		node.Children = append(node.Children, NodeJSON{})
		copy(node.Children[index+1:], node.Children[index:])
		node.Children[index] = child
		return true
	}
	for i := range node.Children {
		if insertChild(&node.Children[i], parentID, index, child) {
			return true
		}
	}
	return false
}

// FindByID returns a pointer to the matching node (so callers can mutate
// Props in place) or nil if not found.
func (d *Document) FindByID(id string) *NodeJSON {
	return findByID(&d.Root, id)
}

func findByID(node *NodeJSON, id string) *NodeJSON {
	if node.ID == id {
		return node
	}
	for i := range node.Children {
		if found := findByID(&node.Children[i], id); found != nil {
			return found
		}
	}
	return nil
}

// RemoveByID removes the node with the given ID from anywhere in the tree,
// including all of its descendants. Returns true if found and removed.
func (d *Document) RemoveByID(id string) bool {
	return removeByID(&d.Root, id)
}

func removeByID(node *NodeJSON, id string) bool {
	for i := range node.Children {
		if node.Children[i].ID == id {
			node.Children = append(node.Children[:i], node.Children[i+1:]...)
			return true
		}
		if removeByID(&node.Children[i], id) {
			return true
		}
	}
	return false
}

// SubtreeIDs returns the set of node ids in the subtree rooted at node — the
// node itself plus every descendant. Callers snapshot this before a delete so
// they know which widget ids are about to disappear and can prune references.
func SubtreeIDs(node *NodeJSON) map[string]bool {
	out := map[string]bool{}
	collectSubtreeIDs(node, out)
	return out
}

func collectSubtreeIDs(node *NodeJSON, out map[string]bool) {
	out[node.ID] = true
	for i := range node.Children {
		collectSubtreeIDs(&node.Children[i], out)
	}
}

// HasID reports whether any node in the document carries id.
func (d *Document) HasID(id string) bool {
	return d.FindByID(id) != nil
}

// FirstDuplicateID returns the first widget id occurring more than once in
// document order. ok is false when every id is unique.
func (d *Document) FirstDuplicateID() (dup string, ok bool) {
	seen := map[string]bool{}
	var walk func(n *NodeJSON) bool
	walk = func(n *NodeJSON) bool {
		if seen[n.ID] {
			dup, ok = n.ID, true
			return true
		}
		seen[n.ID] = true
		for i := range n.Children {
			if walk(&n.Children[i]) {
				return true
			}
		}
		return false
	}
	walk(&d.Root)
	return dup, ok
}

// RecordScopeOwner maps every node in the document to the record binding that
// owns it: the NEAREST enclosing scope, which is the same rule the inspector
// resolves a field's "Bind field" combo against. Nodes inside no scope are
// absent. A scope container maps to its own binding.
//
// It exists because the field bindings on a scope are a flat list of widget ids
// that nothing re-checks once written: a widget dragged into a nested scope, or
// out of the form entirely, keeps the entry. Reading the list without this is
// how one widget ends up driven by two rows at once.
func (d *Document) RecordScopeOwner() map[string]*RecordBinding {
	if d == nil || len(d.RecordBindings) == 0 {
		return nil
	}
	byTarget := make(map[string]*RecordBinding, len(d.RecordBindings))
	for i := range d.RecordBindings {
		rb := &d.RecordBindings[i]
		// A duplicated Target (a paste, a merged file) resolves to the first,
		// matching the lookup helpers that scan in document order.
		if _, dup := byTarget[rb.Target]; !dup {
			byTarget[rb.Target] = rb
		}
	}
	out := map[string]*RecordBinding{}
	var walk func(n *NodeJSON, scope *RecordBinding)
	walk = func(n *NodeJSON, scope *RecordBinding) {
		if rb, ok := byTarget[n.ID]; ok {
			scope = rb
		}
		if scope != nil {
			out[n.ID] = scope
		}
		for i := range n.Children {
			walk(&n.Children[i], scope)
		}
	}
	walk(&d.Root, nil)
	return out
}

// PruneRefs drops every wire and dataset reference that points at a widget id
// in deleted. Call it after a node (and its descendants) have been removed from
// the tree so the regenerated Wire() / Dataset code never names a widget that
// no longer exists — a dangling reference would otherwise fail to compile.
//
//   - A wire whose sender or receiver was deleted is dropped.
//   - A dataset whose Target was deleted is dropped wholesale (nothing left to
//     drive).
//   - A surviving dataset's Filter / Create operands that named a deleted
//     widget are stripped (e.g. a master-detail filter input that's gone).
//   - A record binding whose scope container was deleted is dropped; a
//     surviving one loses field bindings whose widget is gone, and a key that
//     named the deleted master.
func (d *Document) PruneRefs(deleted map[string]bool) {
	if len(deleted) == 0 {
		return
	}
	if len(d.Wires) > 0 {
		kept := d.Wires[:0]
		for _, w := range d.Wires {
			if deleted[w.SenderID] || deleted[w.ReceiverID] {
				continue
			}
			kept = append(kept, w)
		}
		d.Wires = kept
	}
	if len(d.Datasets) > 0 {
		kept := d.Datasets[:0]
		for _, ds := range d.Datasets {
			if deleted[ds.Target] {
				continue
			}
			pruneDatasetRefs(&ds, deleted)
			kept = append(kept, ds)
		}
		d.Datasets = kept
	}
	if len(d.RecordBindings) > 0 {
		kept := d.RecordBindings[:0]
		for _, rb := range d.RecordBindings {
			if deleted[rb.Target] {
				continue
			}
			pruneRecordRefs(&rb, deleted)
			kept = append(kept, rb)
		}
		d.RecordBindings = kept
	}
	d.pruneConditions(deleted)
}

// pruneRecordRefs strips a record binding's references to deleted widgets: the
// key ref when its master is gone, and any field binding whose widget is gone.
// A field binding naming a deleted widget is the sharp case — the emitted
// bindRecords calls a setter on a variable the regenerated Build() no longer
// declares, so the page stops compiling.
func pruneRecordRefs(rb *RecordBinding, deleted map[string]bool) {
	if rb.Key.Kind == RefKindWidget && deleted[rb.Key.Source] {
		rb.Key = Ref{}
	}
	if len(rb.Fields) == 0 {
		return
	}
	kept := make([]RecordFieldBinding, 0, len(rb.Fields))
	for _, f := range rb.Fields {
		if deleted[f.Target] {
			continue
		}
		kept = append(kept, f)
	}
	rb.Fields = kept
}

// RenameRefs rewrites every widget reference from oldID to newID: wire
// endpoints, dataset targets and operands, and record scopes, keys, and field
// bindings. The designer renames a widget from the inspector's ID field, and
// the regenerated Build() names its variables after the ids — so a reference
// left behind points at a widget that no longer exists.
//
// Only widget-kind refs move. A constant or context ref whose Source happens to
// read like a widget id is a value, not a reference, and stays as authored.
func (d *Document) RenameRefs(oldID, newID string) {
	if oldID == "" || newID == "" || oldID == newID {
		return
	}
	renameWidgetRef := func(r *Ref) {
		if r.Kind == RefKindWidget && r.Source == oldID {
			r.Source = newID
		}
	}
	for i := range d.Wires {
		if d.Wires[i].SenderID == oldID {
			d.Wires[i].SenderID = newID
		}
		if d.Wires[i].ReceiverID == oldID {
			d.Wires[i].ReceiverID = newID
		}
	}
	for i := range d.Datasets {
		ds := &d.Datasets[i]
		if ds.Target == oldID {
			ds.Target = newID
		}
		for j := range ds.Targets {
			if ds.Targets[j] == oldID {
				ds.Targets[j] = newID
			}
		}
		for key, ref := range ds.Filter {
			renameWidgetRef(&ref)
			ds.Filter[key] = ref
		}
		if ds.Create != nil {
			for key, ref := range ds.Create.Fields {
				renameWidgetRef(&ref)
				ds.Create.Fields[key] = ref
			}
		}
		for j := range ds.ItemBindings {
			if ds.ItemBindings[j].Target == oldID {
				ds.ItemBindings[j].Target = newID
			}
		}
		for j := range ds.ItemWires {
			if ds.ItemWires[j].Sender == oldID {
				ds.ItemWires[j].Sender = newID
			}
		}
	}
	for i := range d.RecordBindings {
		rb := &d.RecordBindings[i]
		if rb.Target == oldID {
			rb.Target = newID
		}
		renameWidgetRef(&rb.Key)
		for j := range rb.Fields {
			if rb.Fields[j].Target == oldID {
				rb.Fields[j].Target = newID
			}
		}
	}
	d.renameConditions(oldID, newID)
}

// pruneDatasetRefs strips Filter and Create operands whose widget ref names a
// deleted widget, and ItemBindings whose template widget is gone, leaving the
// rest of the dataset intact.
func pruneDatasetRefs(ds *Dataset, deleted map[string]bool) {
	for key, ref := range ds.Filter {
		if ref.Kind == RefKindWidget && deleted[ref.Source] {
			delete(ds.Filter, key)
		}
	}
	if ds.Series != nil && ds.Series.Filter != "" {
		ds.Series.Filter = StripSeriesWidgetRefs(ds.Series.Filter, deleted)
	}
	if ds.Create != nil {
		for key, ref := range ds.Create.Fields {
			if ref.Kind == RefKindWidget && deleted[ref.Source] {
				delete(ds.Create.Fields, key)
			}
		}
	}
	if len(ds.ItemBindings) > 0 {
		kept := ds.ItemBindings[:0]
		for _, b := range ds.ItemBindings {
			if deleted[b.Target] {
				continue
			}
			kept = append(kept, b)
		}
		ds.ItemBindings = kept
	}
	if len(ds.ItemWires) > 0 {
		kept := ds.ItemWires[:0]
		for _, w := range ds.ItemWires {
			if deleted[w.Sender] {
				continue
			}
			kept = append(kept, w)
		}
		ds.ItemWires = kept
	}
}
