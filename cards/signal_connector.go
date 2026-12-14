package cards

import (
	"fmt"
	"image/color"
	"slices"
	"strconv"
	"strings"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/nodeops"
	"example.com/garnish/app/sourcetrip"
	glimcat "github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// init registers SignalConnector so a .glimmer.go file can declare the
// connector with literal arguments (id, nil, nil): the catalog entry lets
// the reader resolve the constructor, and the sourcetrip registration
// writes the call back with its two nil arguments (the generic catalog
// emit would write the id alone, which does not compile). The wiring
// supplies the registry and document through SetRegistry and
// UpdateDocument; the entry carries no fields.
func init() {
	glimcat.Register(glimcat.Widget{
		Name:        "SignalConnector",
		Summary:     "Signal wiring panel for the selected widget; its registry and document arrive through SetRegistry and UpdateDocument.",
		Category:    "",
		Constructor: "NewSignalConnector",
		Qualifier:   "cards",
		ImportPath:  "example.com/garnish/cards",
		New:         func(id string) core.Widget { return NewSignalConnector(id, nil, nil) },
	})
	sourcetrip.RegisterProjectWidget("SignalConnector", sourcetrip.ProjectWidget{
		Qualifier: "cards",
		Build:     func(id string) core.Widget { return NewSignalConnector(id, nil, nil) },
		EmitGoCall: func(varName, id, targetPkg string) string {
			call := "NewSignalConnector(" + strconv.Quote(id) + ", nil, nil)"
			if targetPkg != "cards" {
				call = "cards." + call
			}
			return varName + " := " + call
		},
	})
}

// SignalConnector is a garnish design-time panel that lets the user wire
// signals from the selected widget to handlers elsewhere in the page. The
// panel renders a hierarchical tree: one parent row per signal, one child
// row per wired handler (with arg inputs embedded inside the method-call
// signature), and one "Add handler…" child row per signal for adding new
// connections.
//
// **invariant:** sourceID and sourceType are either both empty (tree is
// empty; panel is idle) or both populated (tree rows reflect the source's
// signals). SetSource and SetPageHandlers always call refresh().
type SignalConnector struct {
	*core.BaseWidget
	reg *catalog.Registry
	doc *models.Document

	sourceID   string
	sourceType string

	// pageHandlers lists methods callable on the page receiver. Set by
	// the shell on canvas-tab change via SetPageHandlers — the catalog
	// only knows widget methods, so page handlers come from a sibling
	// .go-file scan. These are the connector's only offering: widget
	// methods, package functions and dialog actions are deliberately not
	// offered (a page wrapper method calls through to them instead), so
	// the picker stays a short list of the user's own handlers.
	pageHandlers []catalog.MethodEntry

	// OnWireAdded fires after a new Wire is committed to doc.Wires.
	// The shell hooks this to trigger undo-snapshot + save / regen.
	OnWireAdded func(w models.Wire)

	// OnWireRemoved fires after one or more Wires are removed from
	// doc.Wires. pre is a deep copy of the wire list before removal;
	// the shell rebuilds the pre-mutation document from it for undo.
	OnWireRemoved func(pre []models.Wire)

	// OnWireEdited fires after a constant arg value is edited in-line.
	// pre is a deep copy of the wire list before the edit; the shell
	// rebuilds the pre-mutation document from it for undo.
	OnWireEdited func(pre []models.Wire)

	// OnStructureChanged fires after a user edit that rebuilds the tree:
	// adding a handler, removing one, or switching an arg slot between a
	// signal source and a constant (which swaps that row's editors). A host
	// showing the connector in a shown dialog re-measures there — rebuilt
	// cells only gain bounds in a layout pass, so without one the rows
	// paint blank until anything (like reopening) re-lays-out. It does NOT
	// fire on programmatic refreshes (source/filter/handlers/document
	// swaps) nor on keystroke arg edits (which rebuild nothing and must
	// keep focus), so wiring it to a Hide/Show re-measure is safe.
	OnStructureChanged func()

	// wireKeyByNode maps a handler row's TreeNode pointer to the keys
	// needed to identify its wire in doc.Wires. Rebuilt on every refresh
	// so node pointers from a stale refresh are never followed. Used by
	// the Tree.Deletable → OnDelete path to look up which wire to remove.
	wireKeyByNode map[*inputs.TreeNode]wireKey

	// signalFilter, when non-empty, restricts the tree to the named signals.
	// An embedding host (the Configure-data wizard's Behaviour step)
	// scopes the connector to the row-level signals; empty shows everything
	// (the Connect tab).
	signalFilter []string
}

// wireKey identifies a wire by its stable (signal, receiver, method) triple
// relative to the connector's current source.
type wireKey struct {
	senderID   string
	signalName string
	receiverID string
	method     string
	openDialog string // set for "open dialog" action wires (receiver/method empty)
	caseValue  string // set for cased wires (one column's button); "" otherwise
}

// connectorSource is one row of sources the connector enumerates in
// refresh(). The main source (sc.sourceID/sourceType) is always
// present; for a TabView/SidebarTabs source, each menu Button child of
// an action tab is fanned out as an additional source so per-item
// Clicked signals appear here, not as a separate "select the item"
// step in the inspector.
type connectorSource struct {
	ID    string
	Type  string
	Label string // optional human prefix for the signal heading
}

// signalConnectorMinW and signalConnectorMinH are the connector's minimum
// size in pixels: room for a signal heading and one handler row.
const (
	signalConnectorMinW = 240
	signalConnectorMinH = 200
)

// NewSignalConnector creates an empty connector. reg and doc may be
// nil (a card declared in a glimmer file); the connector shows no rows
// until SetRegistry and UpdateDocument supply them. The widget stretches
// to fill its slot.
func NewSignalConnector(id string, reg *catalog.Registry, doc *models.Document) *SignalConnector {
	sc := &SignalConnector{
		BaseWidget:    core.NewBaseWidget(id),
		reg:           reg,
		doc:           doc,
		wireKeyByNode: map[*inputs.TreeNode]wireKey{},
	}
	sc.Build()
	// The rows tree needs room for a heading and a handler row: keep the
	// panel from being crushed below that by a shrinking slot.
	sc.SetMinSize(signalConnectorMinW, signalConnectorMinH)
	if t := sc.tree(); t != nil {
		t.SubscribeRowsChanged(func(ev inputs.RowsChanged) {
			if ev.Kind == inputs.RowsDeleted {
				sc.onTreeNodeDeleted(ev.Node)
			}
		})
	}
	sc.refresh()
	return sc
}

// onTreeNodeDeleted is fired by Tree.Deletable when the user removes a
// handler row via the hover-revealed "✕" or Delete key. The node is
// already detached from the tree at this point; we look up which wire it
// represented and drop the matching entry from doc.Wires, then refresh so
// the Add-handler combo offers the freed slot again.
func (sc *SignalConnector) onTreeNodeDeleted(n *inputs.TreeNode) {
	key, ok := sc.wireKeyByNode[n]
	if !ok {
		return
	}
	sc.removeWire(key.senderID, key.signalName, key.receiverID, key.method, key.openDialog, key.caseValue)
	sc.refresh()
	if sc.OnStructureChanged != nil {
		sc.OnStructureChanged()
	}
}

// body returns the dynamic form container created by Build().
func (sc *SignalConnector) body() *core.BaseWidget {
	if ch := sc.Children(); len(ch) > 0 {
		if bw, ok := ch[0].(*core.BaseWidget); ok {
			return bw
		}
	}
	return nil
}

// tree returns the Tree widget inside the body, created by Build().
func (sc *SignalConnector) tree() *inputs.Tree {
	body := sc.body()
	if body == nil {
		return nil
	}
	ch := body.Children()
	if len(ch) == 0 {
		return nil
	}
	t, _ := ch[0].(*inputs.Tree)
	return t
}

// SetRegistry supplies the widget catalog the connector reads signals
// from; a connector declared in a glimmer file is built without one.
func (sc *SignalConnector) SetRegistry(reg *catalog.Registry) {
	if sc.reg == reg {
		return
	}
	sc.reg = reg
	sc.refresh()
}

// SetSource replaces the source node shown in the connector. Pass
// ("", "") to clear.
func (sc *SignalConnector) SetSource(nodeID, widgetType string) {
	sc.sourceID = nodeID
	sc.sourceType = widgetType
	sc.refresh()
}

// SetPageHandlers replaces the list of methods the page-receiver target
// offers. The shell rescans the active doc's sibling .go files on
// canvas-tab change.
func (sc *SignalConnector) SetPageHandlers(methods []catalog.MethodEntry) {
	sc.pageHandlers = methods
	sc.refresh()
}

// SetSignalFilter restricts the connector to the named signals (nil/empty
// shows all). The wizard's Behaviour step uses it to show only a
// table's row-level signals while the Connect tab shows the full surface.
func (sc *SignalConnector) SetSignalFilter(names []string) {
	sc.signalFilter = names
	sc.refresh()
}

// Refresh rebuilds the tree from the current document state. An embedding
// host calls it after mutating doc.Wires or the dataset outside the connector
// (the wizard adding an action column adds both a column and its seed wire) —
// the connector only refreshes itself for its own edits.
func (sc *SignalConnector) Refresh() { sc.refresh() }

// UpdateDocument replaces the document reference. On a same-pointer call
// (normal FireMutate) it is a no-op; on a new-pointer call (undo/redo doc
// swap) it refreshes the wire list without clearing the source selection.
func (sc *SignalConnector) UpdateDocument(doc *models.Document) {
	if sc.doc == doc {
		return
	}
	sc.doc = doc
	sc.refresh()
}

// --- tree population ---------------------------------------------------

// refresh rebuilds the hierarchical tree from the current source widget's
// signals. Each signal is a parent node (expanded by default); its children
// are one handler row per existing wire plus one "Add handler…" row.
func (sc *SignalConnector) refresh() {
	tree := sc.tree()
	if tree == nil {
		return
	}
	// Clear the node→wire map: stale entries from prior refreshes are no
	// longer addressable through the (rebuilt) tree.
	sc.wireKeyByNode = map[*inputs.TreeNode]wireKey{}
	if sc.sourceID == "" || sc.reg == nil || sc.doc == nil {
		tree.SetRoot(&inputs.TreeNode{})
		return
	}
	root := &inputs.TreeNode{}
	var sigNodes []*inputs.TreeNode
	for _, src := range sc.gatherSources() {
		entry := sc.reg.Get(src.Type)
		if entry == nil {
			continue
		}
		for _, sig := range entry.Signals {
			if len(sc.signalFilter) > 0 && !slices.Contains(sc.signalFilter, sig.Name) {
				continue
			}
			// A cased signal is one publish point multiplexing several logical
			// sources (a Tree's RowAction fires for every action-column
			// button). One heading for the bundle would wire ALL the buttons
			// at once — instead each case fans out as its own heading, scoped
			// by Wire.Case, and the bundle heading disappears. No cases (no
			// action columns) means nothing can fire the signal: no heading.
			if sig.Case != nil {
				for _, col := range sc.actionCasesFor(src.ID) {
					sigNodes = append(sigNodes,
						sc.addSignalSection(root, sig, src, col.label, col.caseValue))
				}
				continue
			}
			label := formatSignalLabel(sig)
			if src.Label != "" {
				label = src.Label + " · " + label
			}
			sigNodes = append(sigNodes, sc.addSignalSection(root, sig, src, label, ""))
		}
	}
	tree.SetRoot(root)
	tree.SetDefaultExpanded(sigNodes...)
}

// addSignalSection appends one signal heading to root — handler rows for the
// wires matching (source, signal, case) plus the trailing "Add handler…" row —
// and returns the heading node for default expansion.
func (sc *SignalConnector) addSignalSection(root *inputs.TreeNode, sig catalog.SignalEntry, src connectorSource, label, caseValue string) *inputs.TreeNode {
	// A cased section matches and hands its handlers the case payload (the
	// row), not the bundle — the effective signature every candidate check
	// and arg slot below sees.
	effSig := sig
	if sig.Case != nil {
		effSig.ParamType = sig.Case.ParamType
		effSig.ParamTypes = nil
	}
	// Self-targeting is meaningless now that targets are page-level: the
	// sender is never its own target, so no exclusion applies.
	cands := sc.pageCandidates(effSig)
	// Signal rows are section headings — never deletable via the
	// tree's hover-revealed ✕ even though Tree.Deletable is on.
	sigNode := &inputs.TreeNode{Label: label, NoDelete: true}
	if sc.doc != nil {
		for i := range sc.doc.Wires {
			w := &sc.doc.Wires[i]
			if w.SenderID != src.ID || w.SignalName != sig.Name || w.Case != caseValue {
				continue
			}
			handlerNode := sc.makeHandlerRow(effSig, cands, w, src.ID)
			sc.wireKeyByNode[handlerNode] = wireKey{
				senderID:   src.ID,
				signalName: sig.Name,
				receiverID: w.ReceiverID,
				method:     w.Method,
				openDialog: w.OpenDialog,
				caseValue:  caseValue,
			}
			sigNode.Children = append(sigNode.Children, handlerNode)
		}
	}
	sigNode.Children = append(sigNode.Children, sc.makeAddRow(effSig, sig, cands, src.ID, src.Type, caseValue))
	root.Children = append(root.Children, sigNode)
	return sigNode
}

// actionCase is one fanned-out heading of a cased signal: the case literal a
// wire carries and the human label of the column whose button it scopes.
type actionCase struct {
	caseValue string
	label     string
}

// actionCasesFor lists the action columns of the dataset bound to nodeID, in
// column order. Empty when the node has no dataset or no action columns.
func (sc *SignalConnector) actionCasesFor(nodeID string) []actionCase {
	if sc.doc == nil {
		return nil
	}
	for di := range sc.doc.Datasets {
		ds := &sc.doc.Datasets[di]
		if ds.Target != nodeID {
			continue
		}
		var out []actionCase
		for i := range ds.Columns {
			a := ds.Columns[i].Action
			if a == nil {
				continue
			}
			label := a.Label
			if label == "" {
				label = "Action"
			}
			out = append(out, actionCase{
				caseValue: strconv.Itoa(i),
				label:     fmt.Sprintf("%s button (column %d)", label, i),
			})
		}
		return out
	}
	return nil
}

// gatherSources returns the list of (id, type, label) sources Connect
// enumerates signals for. The main source (sc.sourceID / sourceType)
// is always first. When the main source is a TabView/SidebarTabs, every
// menu-Button child of every action tab is appended so the user sees
// per-item Clicked signals here directly — no "select the item" step
// in the inspector. The label prefix carries the item's text so a
// dropdown list still tells the user which item they're wiring. When the
// main source is a ButtonGroup, every manual member is appended the same
// way (sender `group_btn_i`, type Button): per-button Clicked wiring lives
// in this one widget, not in a parallel per-button picker. Query-driven
// rails fan out nothing — generated buttons carry no authored members, and
// their clicks wire through the group's ActionPressed instead.
func (sc *SignalConnector) gatherSources() []connectorSource {
	out := []connectorSource{{ID: sc.sourceID, Type: sc.sourceType}}
	if sc.doc == nil {
		return out
	}
	main := sc.doc.FindByID(sc.sourceID)
	if main == nil {
		return out
	}
	if main.Type == "ButtonGroup" {
		return append(out, sc.buttonMemberSources(main)...)
	}
	if main.Type != "TabView" && main.Type != "SidebarTabs" {
		return out
	}
	kinds := stringSliceProp(main.Props["tabKinds"])
	labels := stringSliceProp(main.Props["tabLabels"])
	childIdx := 0
	for railIdx, kind := range kinds {
		if kind == "spacer" {
			continue
		}
		// Both "tab" and "action" own one Children entry; only "action"
		// has a menu Container with Buttons. Either way childIdx
		// advances by one per non-spacer kind.
		if kind == "action" && childIdx < len(main.Children) {
			menu := main.Children[childIdx]
			actionLabel := ""
			if railIdx < len(labels) {
				actionLabel = labels[railIdx]
			}
			for _, btn := range menu.Children {
				if btn.Type != "Button" {
					continue
				}
				itemText, _ := btn.Props["text"].(string)
				out = append(out, connectorSource{
					ID:    btn.ID,
					Type:  btn.Type,
					Label: actionLabel + " → " + itemText,
				})
			}
		}
		childIdx++
	}
	return out
}

// buttonMemberSources fans a manual ButtonGroup rail out into one source per
// member: sender `<group>_btn_<i>` (sourcetrip.ButtonGroupChildID, the runtime
// AddButton id scheme), type Button, labelled by the member's
// text. A query-driven rail fans out nothing: its runtime buttons are
// generated, so there are no authored members to address and clicks wire
// through the group's ActionPressed.
func (sc *SignalConnector) buttonMemberSources(main *models.NodeJSON) []connectorSource {
	if sc.queryBoundTarget(main.ID) {
		return nil
	}
	members := nodeops.ButtonGroupMemberList(main)
	out := make([]connectorSource, 0, len(members))
	for i, m := range members {
		label, _ := m.(map[string]interface{})["Label"].(string)
		if label == "" {
			label = "Button " + strconv.Itoa(i)
		}
		out = append(out, connectorSource{
			ID:    sourcetrip.ButtonGroupChildID(main.ID, i),
			Type:  "Button",
			Label: label,
		})
	}
	return out
}

// queryBoundTarget reports whether nodeID is the target of a live (non-static)
// dataset — a query or function source whose rows drive the widget at
// runtime, replacing its authored content.
func (sc *SignalConnector) queryBoundTarget(nodeID string) bool {
	if sc.doc == nil {
		return false
	}
	for i := range sc.doc.Datasets {
		ds := &sc.doc.Datasets[i]
		if ds.Target == nodeID && !ds.IsStatic() {
			return true
		}
	}
	return false
}

// stringSliceProp normalises a Props value into []string. Mirrors the
// helper in canvas_hooks.go — duplicated here to keep signal_connector
// independent of that file's exports.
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

// rigidLabel builds a Label whose minimum width equals its natural text width,
// so the horizontal layout never shrinks it under overflow. Used for the
// method-call scaffolding ("recv.Method(", ",", ")") in a handler row — the
// call signature must stay fully legible even when the arg editors are too
// wide for the cell; the editors absorb the shrink instead.
func rigidLabel(id, text string) *inputs.Label {
	lbl := inputs.NewLabel(id, text)
	sz := lbl.Measure(render.Constraints{})
	lbl.SetMinSize(sz.W, 0)
	return lbl
}

// makeAddRow builds a child TreeNode with a single-select ComboBox listing
// all compatible handlers not yet wired for this signal. The trigger is
// styled with TextInputBare + Small size so it reads as a quiet inline
// affordance, not a competing form field. Selecting a handler appends a
// new wire and refreshes the tree.
//
// sig is the effective signature (a cased section substitutes the case
// payload); declared is the signal as the catalog declares it — the wire's
// closure signature stays the declared bundle type. wireCase scopes the new
// wire to one case ("" for an ordinary signal).
func (sc *SignalConnector) makeAddRow(sig, declared catalog.SignalEntry, cands []targetCandidate, senderID, senderType, wireCase string) *inputs.TreeNode {
	available := sc.unwiredCandidates(sig, cands, senderID, wireCase)

	rootType := ""
	if sc.doc != nil {
		rootType = sc.doc.Root.Type
	}
	picker := newHandlerPicker(sc.ID()+"-add-"+senderID+"-"+sig.Name+"-"+wireCase,
		available, rootType, func(c targetCandidate) {
			if sc.doc == nil {
				return
			}
			w := sc.buildWireForCandidate(sig, c, senderID, senderType)
			// The closure signature is the declared payload; the case scopes the
			// guard. Arg slots keep the effective (case-payload) types.
			w.SignalParamType = declared.ParamType
			if len(declared.ParamTypes) > 0 {
				w.SignalParamTypes = append([]string(nil), declared.ParamTypes...)
			}
			w.Case = wireCase
			sc.addWire(w)
		})

	node := &inputs.TreeNode{NoDelete: true} // action row — never deletable via Tree's ✕
	node.Cells = []core.Widget{picker}
	return node
}

// addWire appends a handler wire built for a signal→candidate pair, then
// refreshes the tree and reports the structural change (a host showing the
// connector in a dialog re-measures there). The Add-row picker calls it with
// the wire buildWireForCandidate shaped.
func (sc *SignalConnector) addWire(w models.Wire) {
	if sc.doc == nil {
		return
	}
	sc.doc.Wires = append(sc.doc.Wires, w)
	if sc.OnWireAdded != nil {
		sc.OnWireAdded(w)
	}
	sc.refresh()
	if sc.OnStructureChanged != nil {
		sc.OnStructureChanged()
	}
}

// argSelectOther is the trailing ComboBox entry that drops a slot back to a
// typed constant. Selecting it reveals the same inline editor used for slots
// with no signal source (see makeArgInput).
const argSelectOther = "Other…"

// argSource is one signal-fed value an arg slot can bind to — a payload
// index ("arg0"), a projected payload field (".Key"), or a bound record
// column ("[state]") — as the option label the select shows and the Arg it
// writes when picked.
type argSource struct {
	label string
	arg   models.Arg
}

// argSourcesFor enumerates the signal-fed sources one arg slot of type t can
// bind to, in select order: each type-matching payload index, each declared
// payload field yielding t, and — when the signal locates a row record and
// the sender is data-bound — each bound column of the sender's dataset.
// Columns are offered for string slots only: ColumnBinding doesn't record a
// column's Go type, and the emitted projection asserts, so anything wider
// would be a runtime panic the picker invited.
func (sc *SignalConnector) argSourcesFor(sig catalog.SignalEntry, senderID, t string) []argSource {
	var out []argSource
	for si, st := range sig.Params() {
		if st == t {
			out = append(out, argSource{
				label: fmt.Sprintf("arg%d", si),
				arg:   models.Arg{Type: t, FromSignal: true, FromSignalIdx: si},
			})
		}
	}
	for _, f := range sig.Fields {
		if f.Type == t {
			out = append(out, argSource{
				label: "." + f.Name,
				arg:   models.Arg{Type: t, FromSignal: true, FromSignalField: f.Name},
			})
		}
	}
	if sig.Record != "" && t == "string" {
		for _, col := range sc.senderColumns(senderID) {
			out = append(out, argSource{
				label: "[" + col + "]",
				arg:   models.Arg{Type: t, FromSignal: true, FromSignalColumn: col},
			})
		}
	}
	return out
}

// docNodeIDs lists every node id in the document in document order with
// its node type alongside — the completion set for a string arg slot that
// names a widget. Empty (or nil doc) means the slot keeps its plain text
// editor. IDs are offered as constants, never rewritten on rename: prefer
// a receiver-targeted wire (ReceiverID) when the callee drives one widget.
func (sc *SignalConnector) docNodeIDs() (ids, kinds []string) {
	if sc.doc == nil {
		return nil, nil
	}
	visit(&sc.doc.Root, func(n *models.NodeJSON) {
		if n.ID == "" {
			return
		}
		ids = append(ids, n.ID)
		kinds = append(kinds, n.Type)
	})
	return ids, kinds
}

// senderColumns lists the bound (non-action) column fields of the sender's
// dataset, in column order — the record keys a projection can read. Empty
// for a sender no dataset targets.
func (sc *SignalConnector) senderColumns(senderID string) []string {
	if sc.doc == nil {
		return nil
	}
	for i := range sc.doc.Datasets {
		ds := &sc.doc.Datasets[i]
		if ds.Target != senderID {
			continue
		}
		var out []string
		for _, c := range ds.Columns {
			if c.Field != "" {
				out = append(out, c.Field)
			}
		}
		return out
	}
	return nil
}

// argSourceMatches reports whether two FromSignal args name the same source —
// same payload index and same (possibly empty) projection.
func argSourceMatches(a, b models.Arg) bool {
	return a.FromSignal && b.FromSignal && a.FromSignalIdx == b.FromSignalIdx &&
		a.FromSignalField == b.FromSignalField && a.FromSignalColumn == b.FromSignalColumn
}

// switchArgSource rebinds one arg slot to a signal source (or, for an
// out-of-range pick, back to a constant seeded with the slot's zero value —
// the "Other…" path), then rebuilds the row's editors and reports the
// structural change. Keystroke constant edits go through setArg directly and
// rebuild nothing, so they never reach this hook and keep focus.
func (sc *SignalConnector) switchArgSource(senderID, sigName, recvID, method, caseValue string, idx int, slotType string, sources []argSource, pick int) {
	if pick >= 0 && pick < len(sources) {
		sc.setArg(senderID, sigName, recvID, method, caseValue, idx, sources[pick].arg)
	} else {
		sc.setArg(senderID, sigName, recvID, method, caseValue, idx, zeroArg(slotType))
	}
	sc.refresh()
	if sc.OnStructureChanged != nil {
		sc.OnStructureChanged()
	}
}

// zeroArg returns the zero-valued constant Arg for a single slot type. Used
// when "Other…" reverts a signal-bound slot back to an editable constant.
func zeroArg(t string) models.Arg { return zeroArgs([]string{t})[0] }

// makeArgInput builds the typed input widget for one constant arg, wired to
// setArg. Returns nil for unrecognised param types.
func (sc *SignalConnector) makeArgInput(rowID string, i int, t, sigName, recvID, method string, w *models.Wire, senderID string) core.Widget {
	caseVal := w.Case // captured now: w points into doc.Wires, which refresh may reslice
	argIdx := i
	inID := rowID + "-arg-" + strconv.Itoa(i)
	switch t {
	case "int":
		in := inputs.NewNumberInput(inID)
		in.SetSize(theme.TextInputSizeSmall) // shrink to read closer to the inline label/checkbox heights
		in.Digits = 2                        // tight base width; the inner TextInput still displays longer values
		in.Step = 1
		if v, ok := w.Args[i].Value.(int); ok {
			in.SetValue(float64(v))
		}
		in.SubscribeChanged(func(v float64) {
			sc.setArg(senderID, sigName, recvID, method, caseVal, argIdx, models.Arg{Value: int(v)})
		})
		return in
	case "float64":
		in := inputs.NewNumberInput(inID)
		in.SetSize(theme.TextInputSizeSmall)
		in.Digits = 3 // floats need a touch more for the decimal point
		if v, ok := w.Args[i].Value.(float64); ok {
			in.SetValue(v)
		}
		in.SubscribeChanged(func(v float64) {
			sc.setArg(senderID, sigName, recvID, method, caseVal, argIdx, models.Arg{Value: v})
		})
		return in
	case "string":
		// A string slot is often a widget id (mergedCardDocs(cardID,
		// recordID)): offer the page's node ids as completions through a
		// free-solo combo — picking one writes the same constant Arg a
		// typed value would, so emit/parse are unchanged — while free
		// text still commits for genuinely literal strings.
		if ids, kinds := sc.docNodeIDs(); len(ids) > 0 {
			cb := inputs.NewComboBox(inID, ids)
			cb.SetComboVariant(inputs.ComboFreeSolo)
			cb.Trigger().SetVariant(theme.TextInputOutlined)
			cb.Trigger().SetSize(theme.TextInputSizeSmall)
			cb.MinWidth = 0 // hug content like the sibling source select
			cb.OptionDetail = func(idx int, _ string) string {
				if idx >= 0 && idx < len(kinds) {
					return kinds[idx]
				}
				return ""
			}
			if v, ok := w.Args[i].Value.(string); ok && v != "" {
				cb.SetValue(v)
			}
			cb.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
				sc.setArg(senderID, sigName, recvID, method, caseVal, argIdx, models.Arg{Value: ev.Value})
			})
			return cb
		}
		in := inputs.NewTextInput(inID)
		in.SetSize(theme.TextInputSizeSmall) // match the inline number/select editor heights
		if v, ok := w.Args[i].Value.(string); ok {
			in.SetText(v)
		}
		in.SubscribeChanged(func(v string) {
			sc.setArg(senderID, sigName, recvID, method, caseVal, argIdx, models.Arg{Value: v})
		})
		return in
	case "bool":
		cb := inputs.NewCheckbox(inID, []string{""})
		if v, ok := w.Args[i].Value.(bool); ok && v {
			cb.Selected[0] = true
		}
		cb.SubscribeChanged(func(sel []int) {
			sc.setArg(senderID, sigName, recvID, method, caseVal, argIdx, models.Arg{Value: len(sel) > 0})
		})
		return cb
	case "color.RGBA":
		cf := inputs.NewColorField(inID)
		// Only seed when the stored argument parses; otherwise leave the field
		// at the colour its own constructor starts from. Naming a fallback here
		// meant writing a colour literal for a value the widget already has.
		if s, ok := w.Args[i].Value.(string); ok {
			if c, ok := parseHexColor9(s); ok {
				cf.SetColor(c)
			}
		}
		cf.SetSize(theme.TextInputSizeSmall) // dense field to match the inline row height
		cf.ShowAlpha = true
		cf.SubscribeChanged(func(c color.RGBA) {
			sc.setArg(senderID, sigName, recvID, method, caseVal, argIdx,
				models.Arg{Type: "color.RGBA", Value: formatHexColor9(c)})
		})
		return cf
	}
	return nil
}

// cloneWires deep-copies a wire list so a pre-mutation snapshot shares
// no mutable state with the live document: each wire's Args and
// SignalParamTypes slices are duplicated (Document.Clone shares them,
// which would let an in-place arg edit bleed into the snapshot).
func cloneWires(in []models.Wire) []models.Wire {
	if len(in) == 0 {
		return nil
	}
	out := make([]models.Wire, len(in))
	for i, w := range in {
		out[i] = w
		out[i].Args = append([]models.Arg(nil), w.Args...)
		out[i].SignalParamTypes = append([]string(nil), w.SignalParamTypes...)
	}
	return out
}

// setArg finds the wire by stable keys and updates the indexed Arg, then
// fires OnWireEdited.
func (sc *SignalConnector) setArg(senderID, sigName, recvID, method, caseValue string, idx int, arg models.Arg) {
	if sc.doc == nil {
		return
	}
	pre := cloneWires(sc.doc.Wires)
	for i := range sc.doc.Wires {
		w := &sc.doc.Wires[i]
		if w.SenderID == senderID && w.SignalName == sigName &&
			w.ReceiverID == recvID && w.Method == method && w.Case == caseValue {
			if idx < len(w.Args) {
				w.Args[idx] = arg
				if sc.OnWireEdited != nil {
					sc.OnWireEdited(pre)
				}
			}
			return
		}
	}
}

// removeWire removes all wires matching the given keys from doc.Wires and
// fires OnWireRemoved if any were removed.
func (sc *SignalConnector) removeWire(senderID, sigName, recvID, method, openDialog, caseValue string) {
	if sc.doc == nil {
		return
	}
	pre := cloneWires(sc.doc.Wires)
	removed := false
	for i := len(sc.doc.Wires) - 1; i >= 0; i-- {
		w := sc.doc.Wires[i]
		if w.SenderID == senderID && w.SignalName == sigName &&
			w.ReceiverID == recvID && w.Method == method && w.OpenDialog == openDialog &&
			w.Case == caseValue {
			sc.doc.Wires = append(sc.doc.Wires[:i], sc.doc.Wires[i+1:]...)
			removed = true
		}
	}
	if removed && sc.OnWireRemoved != nil {
		sc.OnWireRemoved(pre)
	}
}

// buildWireForCandidate constructs a Wire for a signal→candidate pair.
//
//   - signal(T) → method(T) single-arg pass-through: PassSignalParam=true,
//     Args empty (the legacy compact form).
//   - signal(...) → method(..., T, ...) with other literal slots:
//     Args carries one FromSignal=true per signal payload type at the
//     first matching slot, others zero-filled constants. The user can
//     re-point which payload a slot reads via the per-arg select box
//     (makeArgSelect) in the connector UI.
//   - nullary signal: PassSignalParam=false, all literal slots zero-filled.
func (sc *SignalConnector) buildWireForCandidate(sig catalog.SignalEntry, c targetCandidate, senderID, senderType string) models.Wire {
	sigParams := sig.Params()
	singleArgPassThrough := len(sigParams) == 1 && len(c.method.ParamTypes) == 1 &&
		c.method.ParamTypes[0] == sigParams[0]
	w := models.Wire{
		SenderID:        senderID,
		SenderType:      senderType,
		SignalName:      sig.Name,
		SignalParamType: sig.ParamType,
		ReceiverID:      c.recvID,
		ReceiverType:    c.recvType,
		Method:          c.method.Name,
		PassSignalParam: singleArgPassThrough,
	}
	// Persist multi-payload signal info on the wire so emit/parse can
	// recover the closure signature without consulting the catalog.
	if len(sig.ParamTypes) > 0 {
		w.SignalParamTypes = append([]string(nil), sig.ParamTypes...)
	}
	if singleArgPassThrough || len(c.method.ParamTypes) == 0 {
		return w
	}
	w.Args = zeroArgs(c.method.ParamTypes)
	// Multi-arg case: for each signal payload index, default the first
	// type-matching method slot to FromSignal=<idx>. Slots already bound
	// to an earlier payload index are skipped so a multi-payload signal
	// fans out into distinct slots by default.
	bound := make(map[int]bool)
	for sigIdx, st := range sigParams {
		for i, mt := range c.method.ParamTypes {
			if bound[i] {
				continue
			}
			if mt != st {
				continue
			}
			w.Args[i] = models.Arg{Type: mt, FromSignal: true, FromSignalIdx: sigIdx}
			bound[i] = true
			break
		}
	}
	// Slots no payload fills default to the first declared payload field of
	// their type — ShowBug(id string) on a row signal starts bound to
	// string(v.Key). The per-arg select still re-points the slot at another
	// field, a record column, or a constant.
	for i, mt := range c.method.ParamTypes {
		if bound[i] {
			continue
		}
		for _, f := range sig.Fields {
			if f.Type == mt {
				w.Args[i] = models.Arg{Type: mt, FromSignal: true, FromSignalField: f.Name}
				bound[i] = true
				break
			}
		}
	}
	return w
}

// --- candidate enumeration --------------------------------------------

// candKind classifies a candidate for the picker's grouping: which top-level
// heading it files under, and in what order the headings appear.
type candKind int

const (
	candPage   candKind = iota // methods on the page receiver — the user's own handlers
	candWidget                 // curated methods on a widget instance in the doc
	candFunc                   // package-level functions, grouped by declaring file
	candDialog                 // "Open dialog" actions
)

type targetCandidate struct {
	recvID   string // wire's ReceiverID (nodeID or page-receiver var, "" for pkg func)
	recvType string // wire's ReceiverType
	method   catalog.MethodEntry
	label    string // human-readable text for a flat handler row

	// openDialog, when non-empty, marks this as an "open dialog" action
	// candidate (not a widget-method call): recvID/recvType/method are unused
	// and buildWireForCandidate produces a Wire with OpenDialog set.
	openDialog string

	kind candKind
}

// Legacy OpenDialog wires (authored before dialog actions left the
// offering) still render and delete through makeHandlerRow, unwiredCandidates
// and removeWire — only offering is gone, never the model.

// pageCandidates returns every page-receiver handler compatible with sig.
// The picker offers page methods only — widget methods, package functions
// and dialog actions are reached through a page wrapper instead — so this
// is the connector's whole offering.
func (sc *SignalConnector) pageCandidates(sig catalog.SignalEntry) []targetCandidate {
	if sc.doc == nil {
		return nil
	}
	var out []targetCandidate
	for _, m := range sc.pageHandlers {
		if !sigMethodMatch(sig, m) {
			continue
		}
		out = append(out, targetCandidate{
			recvID:   sc.doc.Root.ID,
			recvType: sc.doc.Root.Type,
			method:   m,
			label:    sc.doc.Root.ID + "." + formatMethodLabel(m),
			kind:     candPage,
		})
	}
	return out
}

// unwiredCandidates filters cands to those with no existing wire for sig
// on senderID.
func (sc *SignalConnector) unwiredCandidates(sig catalog.SignalEntry, cands []targetCandidate, senderID, wireCase string) []targetCandidate {
	var out []targetCandidate
	for _, c := range cands {
		wired := false
		if sc.doc != nil {
			for _, w := range sc.doc.Wires {
				// A handler wired for one case stays available for the others —
				// two buttons may legitimately call the same method.
				if w.SenderID != senderID || w.SignalName != sig.Name || w.Case != wireCase {
					continue
				}
				if c.openDialog != "" {
					// Open-dialog candidate: identity is the dialog name, since
					// receiver/method are both empty for every such wire.
					if w.OpenDialog == c.openDialog {
						wired = true
						break
					}
					continue
				}
				if w.OpenDialog == "" && w.ReceiverID == c.recvID && w.Method == c.method.Name {
					wired = true
					break
				}
			}
		}
		if !wired {
			out = append(out, c)
		}
	}
	return out
}

// --- helpers ----------------------------------------------------------

func visit(n *models.NodeJSON, fn func(*models.NodeJSON)) {
	if n == nil {
		return
	}
	fn(n)
	for i := range n.Children {
		visit(&n.Children[i], fn)
	}
}

// zeroArgs returns one zero-valued Arg per literal param type. Used to
// seed constant-arg wires when a nullary signal drives a literal-param method.
func zeroArgs(paramTypes []string) []models.Arg {
	out := make([]models.Arg, len(paramTypes))
	for i, t := range paramTypes {
		switch t {
		case "float64":
			out[i] = models.Arg{Value: float64(0)}
		case "string":
			out[i] = models.Arg{Value: ""}
		case "bool":
			out[i] = models.Arg{Value: false}
		case "color.RGBA":
			out[i] = models.Arg{Type: "color.RGBA", Value: "#000000ff"}
		default: // int
			out[i] = models.Arg{Value: 0}
		}
	}
	return out
}

func formatMethodLabel(m catalog.MethodEntry) string {
	if len(m.ParamTypes) == 0 {
		return m.Name + "()"
	}
	return m.Name + "(" + strings.Join(m.ParamTypes, ", ") + ")"
}

func formatSignalLabel(s catalog.SignalEntry) string {
	params := s.Params()
	if len(params) == 0 {
		return s.Name
	}
	return s.Name + "(" + strings.Join(params, ", ") + ")"
}

// --- compatibility matcher --------------------------------------------

type sigMethodPair struct {
	sig    catalog.SignalEntry
	method catalog.MethodEntry
}

func compatiblePairs(src, tgt *catalog.Entry) []sigMethodPair {
	var out []sigMethodPair
	for _, sig := range src.Signals {
		for _, m := range tgt.Methods {
			if sigMethodMatch(sig, m) {
				out = append(out, sigMethodPair{sig, m})
			}
		}
	}
	return out
}

// sigMethodMatch implements the connector's wire-compatibility rule: a
// method is offered when the call can be built — every parameter is
// either absent, a literal type the user hardcodes as a constant, or
// matches one of the signal's payload types / declared payload fields
// (then the slot defaults to that payload and the user can re-point it).
// Signal payloads are never required: what no slot binds is silently
// discarded, so any signal can drive any literal-params method as a pure
// side effect (e.g. row Activated → dialog.Open(), where the row identity
// reaches the detail via a data binding, not the call).
//
// Anything else is rejected; the matcher stays conservative only where
// codegen cannot invent a value — a struct/slice/func slot no payload
// fills has no editor and no zero value, so offering it would invite a
// wire that cannot compile. Record-column projections don't gate matching
// — they need the sender's dataset, which this pair-level check doesn't
// see — they only widen the source choices of a slot that already matched.
func sigMethodMatch(sig catalog.SignalEntry, m catalog.MethodEntry) bool {
	sigParams := sig.Params()
	// Nullary signal cases (no payload to thread).
	if len(sigParams) == 0 {
		if len(m.ParamTypes) == 0 {
			return true
		}
		for _, t := range m.ParamTypes {
			if !isLiteralType(t) {
				return false
			}
		}
		return true
	}
	// Single-payload legacy compact form: signal(T) <-> method(T).
	if len(sigParams) == 1 && len(m.ParamTypes) == 1 && sigParams[0] == m.ParamTypes[0] {
		return true
	}
	if len(m.ParamTypes) == 0 {
		// Payloaded signal → nullary method: the payload is discarded and the
		// slot fires as a pure side effect — the row-Activated → dialog.Open()
		// pattern (the activated row's identity reaches the detail through a
		// data binding on activatedRow, not through Open's args). Side-effect
		// subscription is already allowed for a method WITH params (the general
		// case below discards unbound payloads); a nullary slot is the same
		// pattern with nothing to bind, so allow it. The emitter names the
		// payload `_` and calls the method with no args.
		return true
	}
	// General case: each method param either matches one of the signal
	// payload types (then the user can bind it to that payload index),
	// OR a projectable field the payload declares (then the slot reads
	// that field — string(v.Key) — instead of the struct), OR is a
	// literal type (then the user supplies a constant). Payloads no slot
	// binds are silently discarded, so any signal can drive any
	// literal-params method as a pure side effect.
	for _, mt := range m.ParamTypes {
		isPayload := false
		for _, st := range sigParams {
			if mt == st {
				isPayload = true
				break
			}
		}
		if isPayload || fieldTypeMatch(sig.Fields, mt) || isLiteralType(mt) {
			continue
		}
		return false
	}
	return true
}

// fieldTypeMatch reports whether any declared projectable payload field
// yields type t.
func fieldTypeMatch(fields []catalog.SignalField, t string) bool {
	for _, f := range fields {
		if f.Type == t {
			return true
		}
	}
	return false
}

func isLiteralType(t string) bool {
	switch t {
	case "int", "float64", "string", "bool", "color.RGBA":
		return true
	}
	return false
}

// --- color helpers ----------------------------------------------------

// parseHexColor9 / formatHexColor9 delegate to the canonical codec in theme,
// which emits exactly this "#rrggbbaa" form. Wire args were already the one path
// that carried alpha end to end; they now share the single implementation.
func parseHexColor9(s string) (color.RGBA, bool) { return theme.ParseHexColor(s) }

func formatHexColor9(c color.RGBA) string { return theme.FormatHexColor(c) }
