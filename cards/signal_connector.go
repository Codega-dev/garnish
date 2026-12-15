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
	"github.com/ricochet2200/glimmer/data"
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
// panel is a PropertyGrid (Connections): a heading per signal, a row per
// wired handler (labelled with the call, with a delete action), rows per
// argument slot under the handler (a source select, a typed constant), and
// an "Add handler…" row per heading that opens the handler picker.
//
// **invariant:** sourceID and sourceType are either both empty (grid is
// empty; panel is idle) or both populated (grid rows reflect the source's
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

	// rows is the grid's top level, one heading per signal; kids maps a
	// heading to its handler and add rows, and a handler to its slot rows.
	// refresh rebuilds both; connSrc serves them to the grid.
	rows []inputs.PropertyRow
	kids map[data.Key][]inputs.PropertyRow

	// wireByKey maps a handler row's key to its wire's identifying keys in
	// doc.Wires — what the delete action removes.
	wireByKey map[data.Key]wireKey

	// slotByKey maps a slot row's key (a source select or a typed value) to
	// the slot it edits.
	slotByKey map[data.Key]argSlot

	// addByKey maps an add row's key to what its picker offers and how a
	// pick is wired.
	addByKey map[data.Key]addTarget

	// connSrc is the Connections grid's row source over rows and kids.
	connSrc *propertyFuncSource

	// expanded records keys expandNew has opened since the last reload;
	// pendingExpand holds handler keys with slots not yet opened (not
	// showing yet).
	expanded      map[data.Key]bool
	pendingExpand []data.Key

	// pickerPop is the open "Add handler…" popover, nil when none is up.
	pickerPop *inputs.Popover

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

// argSlot is one argument slot row of a handler: the wire it belongs to,
// the slot index and type, and the signal sources the slot can bind to.
// value marks the typed constant row; otherwise the row is the source select.
type argSlot struct {
	wire     wireKey
	idx      int
	slotType string
	sources  []argSource
	value    bool
}

// addTarget is what an add row's picker offers and how a pick is wired: the
// effective and declared signal, the unwired candidates, the sender and the
// case the new wire is scoped to.
type addTarget struct {
	sig, declared                  catalog.SignalEntry
	cands                          []targetCandidate
	senderID, senderType, wireCase string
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
		BaseWidget: core.NewBaseWidget(id),
		reg:        reg,
		doc:        doc,
		kids:       map[data.Key][]inputs.PropertyRow{},
		wireByKey:  map[data.Key]wireKey{},
		slotByKey:  map[data.Key]argSlot{},
		addByKey:   map[data.Key]addTarget{},
		expanded:   map[data.Key]bool{},
	}
	sc.connSrc = newPropertyFuncSource(
		func() []inputs.PropertyRow { return sc.rows },
		func(k data.Key) []inputs.PropertyRow { return sc.kids[k] },
	)
	sc.Build()
	// The rows grid needs room for a heading and a handler row: keep the
	// panel from being crushed below that by a shrinking slot.
	sc.SetMinSize(signalConnectorMinW, signalConnectorMinH)
	if g := sc.grid(); g != nil {
		g.SetActions([]inputs.PropertyAction{{Name: "delete", Icon: theme.IconDelete, Tooltip: "Remove handler"}})
	}
	sc.refresh()
	return sc
}

// ConnectionsSource is the Connections grid's row source: the snapshot
// refresh rebuilds, re-paged by one Reload per refresh.
func (sc *SignalConnector) ConnectionsSource() inputs.PropertySource { return sc.connSrc }

// grid returns the Connections PropertyGrid declared in Build().
func (sc *SignalConnector) grid() *inputs.PropertyGrid {
	g, _ := core.FindByID(sc, "Connections").(*inputs.PropertyGrid)
	return g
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

// --- grid rows ---------------------------------------------------------

// refresh rebuilds the grid's row snapshot from the current source widget's
// signals: a heading per signal, a row per wired handler with rows for its
// argument slots, and an add row per heading. One Reload re-pages the grid.
func (sc *SignalConnector) refresh() {
	sc.rows = nil
	sc.kids = map[data.Key][]inputs.PropertyRow{}
	sc.wireByKey = map[data.Key]wireKey{}
	sc.slotByKey = map[data.Key]argSlot{}
	sc.addByKey = map[data.Key]addTarget{}
	sc.pendingExpand = nil
	// A whole-source Reload rebuilds every grid row collapsed, so what was
	// opened before it is open no longer: expansion restarts per reload.
	sc.expanded = map[data.Key]bool{}
	if sc.connSrc == nil {
		return
	}
	if sc.sourceID == "" || sc.reg == nil || sc.doc == nil {
		sc.connSrc.Reload()
		return
	}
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
					sc.addSignalSection(sig, src, col.label, col.caseValue)
				}
				continue
			}
			label := formatSignalLabel(sig)
			if src.Label != "" {
				label = src.Label + " · " + label
			}
			sc.addSignalSection(sig, src, label, "")
		}
	}
	sc.connSrc.Reload()
	sc.expandNew()
}

// addSignalSection appends one signal heading to sc.rows and sets its kids:
// a handler row per wire matching (source, signal, case), then the add row.
func (sc *SignalConnector) addSignalSection(sig catalog.SignalEntry, src connectorSource, label, caseValue string) {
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
	sigKey := data.Key("s:" + src.ID + ":" + sig.Name + ":" + caseValue)
	var kids []inputs.PropertyRow
	if sc.doc != nil {
		for i := range sc.doc.Wires {
			w := &sc.doc.Wires[i]
			if w.SenderID != src.ID || w.SignalName != sig.Name || w.Case != caseValue {
				continue
			}
			kids = append(kids, sc.handlerRow(sigKey, effSig, cands, w, src.ID, caseValue))
		}
	}
	n := len(kids)
	kids = append(kids, sc.addRow(sigKey, effSig, sig, cands, src.ID, src.Type, caseValue))
	sc.rows = append(sc.rows, inputs.PropertyRow{
		Key: sigKey, Kind: inputs.PropertyNote, Label: label, Note: handlerCountText(n), HasKids: true,
	})
	sc.kids[sigKey] = kids
}

// handlerCountText is a signal heading's note: how many handlers it has.
func handlerCountText(n int) string {
	switch n {
	case 0:
		return "no handlers"
	case 1:
		return "1 handler"
	}
	return strconv.Itoa(n) + " handlers"
}

// handlerRow is one wired handler's row under sigKey: a note labelled with
// the call, the delete action, and (when the call takes arguments) a row per
// argument slot under it. It registers the row's wire in sc.wireByKey.
func (sc *SignalConnector) handlerRow(sigKey data.Key, sig catalog.SignalEntry, cands []targetCandidate, w *models.Wire, senderID, caseValue string) inputs.PropertyRow {
	var paramTypes []string
	var labelFromCand string
	for _, c := range cands {
		if w.OpenDialog != "" {
			if c.openDialog == w.OpenDialog {
				labelFromCand = c.label
				break
			}
			continue
		}
		if c.openDialog == "" && c.recvID == w.ReceiverID && c.method.Name == w.Method {
			paramTypes = c.method.ParamTypes
			labelFromCand = c.label
			break
		}
	}
	// A wire whose candidate can't be resolved right now — an untitled page
	// whose handler scan hasn't run, a receiver renamed underneath it — still
	// carries its own arg types. Read the slot types off the wire so the row
	// keeps its editors instead of collapsing to bare parens that hide (and
	// make uneditable) the args the wire will emit.
	if len(paramTypes) == 0 && len(w.Args) > 0 {
		paramTypes = make([]string, len(w.Args))
		for i, a := range w.Args {
			paramTypes[i] = a.Type
		}
	}

	key := sigKey + "/h:" + data.Key(w.ReceiverID+"."+w.Method)
	if w.OpenDialog != "" {
		key = sigKey + "/d:" + data.Key(w.OpenDialog)
	}
	if _, taken := sc.wireByKey[key]; taken {
		for n := 2; ; n++ {
			k := key + data.Key("#"+strconv.Itoa(n))
			if _, taken := sc.wireByKey[k]; !taken {
				key = k
				break
			}
		}
	}
	wk := wireKey{
		senderID:   senderID,
		signalName: sig.Name,
		receiverID: w.ReceiverID,
		method:     w.Method,
		openDialog: w.OpenDialog,
		caseValue:  caseValue,
	}
	sc.wireByKey[key] = wk

	row := inputs.PropertyRow{Key: key, Kind: inputs.PropertyNote, Actions: []string{"delete"}}
	recvID, method := w.ReceiverID, w.Method
	if len(w.Args) == 0 {
		// Nullary→nullary or pass-through: the whole call is one label
		// (labelFromCand already includes the param type for the
		// pass-through case, e.g. "designer.HandleDarkMode(bool)").
		text := labelFromCand
		if text == "" {
			switch {
			case w.OpenDialog != "":
				// Dialog page no longer registered (deleted / renamed) — still
				// show the wire so the user can see and remove it.
				text = "Open dialog: " + w.OpenDialog
			case recvID != "":
				text = recvID + "." + method + "()"
			default:
				text = method + "()"
			}
		}
		row.Label = text
		return row
	}
	prefix := method
	if recvID != "" {
		prefix = recvID + "." + method
	}
	row.Label = prefix + "(" + strings.Join(paramTypes[:min(len(paramTypes), len(w.Args))], ", ") + ")"
	kids := sc.slotRows(key, sig, senderID, w, paramTypes, wk)
	if len(kids) > 0 {
		row.HasKids = true
		sc.kids[key] = kids
		sc.pendingExpand = append(sc.pendingExpand, key)
	}
	return row
}

// slotRows are a handler's argument-slot rows under hk: for a slot the
// signal can feed, a source select (its sources plus Constant) and, while
// the slot holds a constant, a muted typed value row; for a slot it cannot
// feed, the typed value row alone. Each row is registered in sc.slotByKey.
func (sc *SignalConnector) slotRows(hk data.Key, sig catalog.SignalEntry, senderID string, w *models.Wire, paramTypes []string, wk wireKey) []inputs.PropertyRow {
	var out []inputs.PropertyRow
	for i, t := range paramTypes {
		if i >= len(w.Args) {
			break
		}
		if t == "" {
			continue
		}
		sources := sc.argSourcesFor(sig, senderID, t)
		label := fmt.Sprintf("Slot %d: %s", i+1, t)
		srcKey := hk + data.Key("/a"+strconv.Itoa(i))
		valKey := srcKey + "/v"
		if len(sources) > 0 {
			opts := make([]glimcat.FieldOption, 0, len(sources)+1)
			value := argSelectOther
			for _, s := range sources {
				opts = append(opts, glimcat.FieldOption{Value: s.label, Label: s.label})
				if value == argSelectOther && argSourceMatches(s.arg, w.Args[i]) {
					value = s.label
				}
			}
			opts = append(opts, glimcat.FieldOption{Value: argSelectOther, Label: "Constant"})
			out = append(out, inputs.PropertyRow{
				Key: srcKey, Kind: inputs.PropertyValue, Label: label,
				Field: glimcat.FieldSpec{Name: "source", Label: "Source", Type: glimcat.FieldEnum, Options: opts, Default: ""},
				Value: value,
			})
			sc.slotByKey[srcKey] = argSlot{wire: wk, idx: i, slotType: t, sources: sources}
			if w.Args[i].FromSignal {
				continue
			}
			vr := sc.valueRow(valKey, "value", t, w.Args[i])
			vr.Muted = true
			out = append(out, vr)
			sc.slotByKey[valKey] = argSlot{wire: wk, idx: i, slotType: t, sources: sources, value: true}
			continue
		}
		out = append(out, sc.valueRow(valKey, label, t, w.Args[i]))
		sc.slotByKey[valKey] = argSlot{wire: wk, idx: i, slotType: t, value: true}
	}
	return out
}

// valueRow is a slot's typed constant row: an editor typed from t seeded
// with the stored constant, or a note showing it for a type with no editor.
func (sc *SignalConnector) valueRow(key data.Key, label, t string, a models.Arg) inputs.PropertyRow {
	f, ok := sc.slotField(t)
	if !ok {
		return inputs.PropertyRow{Key: key, Kind: inputs.PropertyNote, Label: label, Note: fmt.Sprint(a.Value)}
	}
	return inputs.PropertyRow{Key: key, Kind: inputs.PropertyValue, Label: label, Field: f, Value: slotValue(t, a)}
}

// slotField is the field a constant slot of type t edits through; false
// for a type the grid has no editor for. A string slot is often a widget id
// (mergedCardDocs(cardID, recordID)), so it offers the page's node ids as
// completions while free text still commits.
func (sc *SignalConnector) slotField(t string) (glimcat.FieldSpec, bool) {
	f := glimcat.FieldSpec{Name: "value", Label: "Value"}
	switch t {
	case "int":
		f.Type, f.Default = glimcat.FieldInt, 0
	case "float64":
		f.Type, f.Default = glimcat.FieldFloat, 0.0
	case "bool":
		f.Type, f.Default = glimcat.FieldBool, false
	case "string":
		f.Type, f.Default = glimcat.FieldString, ""
		ids, _ := sc.docNodeIDs()
		for _, id := range ids {
			f.Options = append(f.Options, glimcat.FieldOption{Value: id, Label: id})
		}
	case "color.RGBA":
		f.Type, f.Default = glimcat.FieldColor, theme.ColorValue{}
	default:
		return glimcat.FieldSpec{}, false
	}
	return f, true
}

// slotValue is the stored constant a as the Go type a slot of type t edits:
// int, float64, bool, string, or a colour's ColorValue (the zero value when
// the stored hex does not parse).
func slotValue(t string, a models.Arg) any {
	switch t {
	case "int":
		v, _ := a.Value.(int)
		return v
	case "float64":
		v, _ := a.Value.(float64)
		return v
	case "bool":
		v, _ := a.Value.(bool)
		return v
	case "string":
		v, _ := a.Value.(string)
		return v
	case "color.RGBA":
		if s, ok := a.Value.(string); ok {
			if c, ok := parseHexColor9(s); ok {
				return theme.LiteralColor(c)
			}
		}
		return theme.ColorValue{}
	}
	return a.Value
}

// addRow is a heading's trailing add row: an "Add handler…" command that
// opens the picker over the unwired candidates, or a muted note when none
// fits (no dead control).
//
// sig is the effective signature (a cased section substitutes the case
// payload); declared is the signal as the catalog declares it — the wire's
// closure signature stays the declared bundle type. wireCase scopes the new
// wire to one case ("" for an ordinary signal).
func (sc *SignalConnector) addRow(sigKey data.Key, sig, declared catalog.SignalEntry, cands []targetCandidate, senderID, senderType, wireCase string) inputs.PropertyRow {
	key := sigKey + "/add"
	available := sc.unwiredCandidates(sig, cands, senderID, wireCase)
	if len(available) == 0 {
		return inputs.PropertyRow{Key: key, Kind: inputs.PropertyNote, Muted: true, Label: "Add handler…", Note: "No other handler fits"}
	}
	sc.addByKey[key] = addTarget{sig: sig, declared: declared, cands: available, senderID: senderID, senderType: senderType, wireCase: wireCase}
	return inputs.PropertyRow{Key: key, Kind: inputs.PropertyCommand, Label: "", Note: "Add handler…"}
}

// expandNew expands each signal heading, then each handler with slots, the
// first time it shows after a reload: a key expands once per reload, so a
// heading the user collapses stays collapsed until the rows rebuild (the
// grid's Reload rebuilds every row collapsed). A key whose row is not
// showing yet (the grid has not paged it) stays pending for the next layout.
func (sc *SignalConnector) expandNew() bool {
	g := sc.grid()
	if g == nil {
		return false
	}
	progressed := false
	keys := make([]data.Key, 0, len(sc.rows)+len(sc.pendingExpand))
	for _, r := range sc.rows {
		keys = append(keys, r.Key)
	}
	keys = append(keys, sc.pendingExpand...)
	var still []data.Key
	for _, k := range keys {
		if sc.expanded[k] {
			continue
		}
		if g.ExpandKey(k) {
			sc.expanded[k] = true
			progressed = true
			continue
		}
		if _, isHandler := sc.wireByKey[k]; isHandler {
			still = append(still, k)
		}
	}
	sc.pendingExpand = still
	return progressed
}

// Layout lays the panel out, then expands headings and handlers that became
// visible in that pass and lays out again so their rows show.
func (sc *SignalConnector) Layout(r render.Rect) {
	sc.BaseWidget.Layout(r)
	// A heading's handlers show only once the heading is open, so each pass
	// may reveal the next level; the tree is two levels deep.
	for i := 0; i < 2 && sc.expandNew(); i++ {
		sc.BaseWidget.Layout(r)
	}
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

// --- grid signals --------------------------------------------------------

// OnConnectionsAction handles the Connections grid's Action signal: the
// delete action on a handler row removes its wire, rebuilds the rows so the
// add row offers the freed handler again, and reports the structural change.
func (sc *SignalConnector) OnConnectionsAction(ev inputs.PropertyActionEvent) {
	if ev.Action != "delete" {
		return
	}
	wk, ok := sc.wireByKey[ev.Key]
	if !ok {
		return
	}
	sc.removeWire(wk.senderID, wk.signalName, wk.receiverID, wk.method, wk.openDialog, wk.caseValue)
	sc.refresh()
	if sc.OnStructureChanged != nil {
		sc.OnStructureChanged()
	}
}

// OnConnectionsEdited handles the Connections grid's Edited signal. A slot's
// source select rebinds the slot (a structural change: its value row comes
// or goes); a value row writes the constant through setArg without a
// rebuild, so the editor keeps focus and OnWireEdited fires.
func (sc *SignalConnector) OnConnectionsEdited(ev inputs.PropertyEdited) {
	slot, ok := sc.slotByKey[ev.Key]
	if !ok {
		return
	}
	wk := slot.wire
	if !slot.value {
		s, _ := ev.Value.(string)
		pick := -1
		for i, src := range slot.sources {
			if src.label == s {
				pick = i
				break
			}
		}
		sc.switchArgSource(wk.senderID, wk.signalName, wk.receiverID, wk.method, wk.caseValue, slot.idx, slot.slotType, slot.sources, pick)
		return
	}
	var arg models.Arg
	switch slot.slotType {
	case "int":
		v, ok := ev.Value.(int)
		if !ok {
			return
		}
		arg = models.Arg{Value: v}
	case "float64":
		v, ok := ev.Value.(float64)
		if !ok {
			return
		}
		arg = models.Arg{Value: v}
	case "string":
		v, ok := ev.Value.(string)
		if !ok {
			return
		}
		arg = models.Arg{Value: v}
	case "bool":
		v, ok := ev.Value.(bool)
		if !ok {
			return
		}
		arg = models.Arg{Value: v}
	case "color.RGBA":
		cv, ok := ev.Value.(theme.ColorValue)
		if !ok {
			return
		}
		arg = models.Arg{Type: "color.RGBA", Value: formatHexColor9(cv.Resolve(theme.Active().Tokens))}
	default:
		return
	}
	sc.setArg(wk.senderID, wk.signalName, wk.receiverID, wk.method, wk.caseValue, slot.idx, arg)
}

// OnConnectionsActivated handles the Connections grid's Activated signal:
// an add row's "Add handler…" command opens the handler picker on it.
func (sc *SignalConnector) OnConnectionsActivated(ev inputs.PropertyActivated) {
	if t, ok := sc.addByKey[ev.Key]; ok {
		sc.openHandlerPicker(ev.Anchor, t)
	}
}

// openHandlerPicker shows a HandlerPickerCard over t's unwired candidates in
// a popover anchored on the add command; a pick appends the wire built for
// it. Only one picker is open at a time.
func (sc *SignalConnector) openHandlerPicker(anchor core.Widget, t addTarget) {
	if sc.pickerPop != nil {
		sc.pickerPop.Dismiss()
		sc.pickerPop = nil
	}
	rootType := ""
	if sc.doc != nil {
		rootType = sc.doc.Root.Type
	}
	card := NewHandlerPickerCard(sc.ID() + "-picker")
	card.SetCandidates(t.cands, rootType)
	var pop *inputs.Popover
	card.onPick = func(c targetCandidate) {
		if pop != nil {
			pop.Dismiss()
		}
		if sc.doc == nil {
			return
		}
		w := sc.buildWireForCandidate(t.sig, c, t.senderID, t.senderType)
		// The closure signature is the declared payload; the case scopes the
		// guard. Arg slots keep the effective (case-payload) types.
		w.SignalParamType = t.declared.ParamType
		if len(t.declared.ParamTypes) > 0 {
			w.SignalParamTypes = append([]string(nil), t.declared.ParamTypes...)
		}
		w.Case = t.wireCase
		sc.addWire(w)
	}
	pop = inputs.NewPopover(sc.ID()+"-picker-pop", anchor, card)
	pop.MinWidth = theme.Active().Tokens.Space(80)
	pop.SetOnDismiss(func() { sc.pickerPop = nil })
	sc.pickerPop = pop
	pop.Show()
	pop.Layout(render.Rect{})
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
