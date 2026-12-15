package cards

import (
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	glimcat "github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// BinderCandidate is one callable the binder can attach to its signal.
// The caller supplies these — the binder never walks a document or
// registry itself. Label is the human text for the add-picker row;
// Method carries the name, param types, and doc synopsis.
type BinderCandidate struct {
	Label  string
	Method catalog.MethodEntry
}

// BinderSource is one signal-fed value a slot can bind to — a payload
// index ("arg0"), a projected payload field (".Key"), or a caller-defined
// projection ("[ticket]"). The Arg is written into the binding when picked.
type BinderSource struct {
	Label string
	Arg   models.Arg
}

// binderBinding is one attached handler: the candidate plus its per-slot
// args. passThrough covers the compact single-arg form (Args empty, the
// payload forwards directly).
type binderBinding struct {
	cand        BinderCandidate
	args        []models.Arg
	passThrough bool
}

// binderSlot is one argument-slot row of a handler: the binding and slot
// indices the row edits, the slot's type, and the signal sources it can
// bind to. value marks the typed constant row; otherwise the row is the
// source select.
type binderSlot struct {
	bind, arg int
	slotType  string
	sources   []BinderSource
	value     bool
}

// binderOther is the trailing select entry that drops a slot back to a
// typed constant.
const binderOther = "Other…"

// SignalBinder is a single-signal function-call binder: one outlined
// section naming the signal, a declared PropertyGrid with one row per
// attached handler (argument-slot rows under each handler), and an "Add
// handler…" picker after the grid. It owns candidate filtering
// (sigMethodMatch) and default bindings (first type-matching payload per
// slot) — the reusable core extracted from SignalConnector's per-section
// UI.
//
// The static skeleton (outlined section, signal header, rows container
// holding the grid and the add picker) lives in signal_binder.glimmer.go
// Build(); refresh rebuilds the grid's row snapshot — a row per handler,
// rows per argument slot — and reloads the source. Behaviour finds its
// widgets through fields Build assigns or by id.
//
// **invariant:** sig, candidates, and bindings are push inputs — the
// binder never reads a Registry, Document, or dataset. SetSignal,
// SetCandidates, and SetSourcesFor always call refresh.
// **invariant:** child widget IDs derive from prefix, unique per binder
// instance, so N binders stamped into one tree (a card per workflow
// state) never share IDs.
type SignalBinder struct {
	*core.BaseWidget
	sig        catalog.SignalEntry
	candidates []BinderCandidate
	bindings   []binderBinding
	sourcesFor func(paramType string) []BinderSource
	// prefix scopes child IDs to this instance. Set once in the
	// constructor; refresh derives every child ID from it.
	prefix string

	// Single constrains the binder to one binding: picking replaces the
	// current handler and the add-picker hides while one is bound (✕
	// clears it). Matches scalar bindings like workflowStates.handler.
	// False keeps the multi-handler signal semantics.
	Single bool

	// OnChanged fires after any add, remove, or arg edit. Prototype is
	// in-memory; the host persists if it wants to.
	OnChanged func()

	// header, rowsHost, and addPicker are the Build-declared skeleton,
	// bound once in the constructor wiring.
	header    *inputs.Label
	rowsHost  *inputs.Container
	addPicker *inputs.ComboBox
	// grid is the rows container's declared PropertyGrid: one row per
	// attached handler, argument-slot rows under each handler. wireBinder
	// declares its remove action and installs rowsSrc.
	grid *inputs.PropertyGrid
	// rows is the grid's top level (one row per binding); kids maps a
	// handler key to its argument-slot rows. refresh rebuilds both;
	// rowsSrc serves them to the grid.
	rows []inputs.PropertyRow
	kids map[data.Key][]inputs.PropertyRow
	// slotByKey maps a slot row's key (a source select or a typed value)
	// to the slot it edits.
	slotByKey map[data.Key]binderSlot
	// expanded records handler keys refresh has opened; a key whose
	// ExpandKey returns false stays out and is retried on the next
	// refresh.
	expanded map[data.Key]bool
	// rowsSrc is the grid's row source over rows and kids: structural
	// edits rebuild the snapshot and Reload it (the grid re-pages every
	// row); value edits write through without a Reload, so the editor
	// keeps focus.
	rowsSrc *propertyFuncSource
}

// binderSeq mints child-ID prefixes, one per SignalBinder instance.
var binderSeq uint64

// NewSignalBinder creates an empty binder for sig. Sources default to the
// signal's own payload indices and declared fields; override with
// SetSourcesFor to add record columns or other projections.
//
// The static skeleton lives in signal_binder.glimmer.go Build(); this
// wires the declared controls and the grid's row source.
func NewSignalBinder(id string, sig catalog.SignalEntry) *SignalBinder {
	seq := atomic.AddUint64(&binderSeq, 1)
	uid := id + "-b" + strconv.FormatUint(seq, 10)
	b := &SignalBinder{
		BaseWidget: core.NewBaseWidget(uid),
		sig:        sig,
		prefix:     uid,
		kids:       map[data.Key][]inputs.PropertyRow{},
		slotByKey:  map[data.Key]binderSlot{},
		expanded:   map[data.Key]bool{},
	}
	b.rowsSrc = newPropertyFuncSource(
		func() []inputs.PropertyRow { return b.rows },
		func(k data.Key) []inputs.PropertyRow { return b.kids[k] },
	)
	b.Build()
	b.wireBinder()
	b.refresh()
	return b
}

// wireBinder binds the Build-declared skeleton and installs the grid's
// row source plus the add-picker subscription (once — refresh only pushes
// options and visibility, never resubscribes).
func (b *SignalBinder) wireBinder() {
	if hdr, ok := core.FindByID(b, b.ID()+"-hdr").(*inputs.Label); ok && hdr != nil {
		b.header = hdr
	}
	if host, ok := core.FindByID(b, b.ID()+"-rows").(*inputs.Container); ok && host != nil {
		b.rowsHost = host
	}
	if add, ok := core.FindByID(b, b.ID()+"-add").(*inputs.ComboBox); ok && add != nil {
		b.addPicker = add
		add.Trigger().SetVariant(theme.TextInputBare)
		add.Trigger().SetSize(theme.TextInputSizeSmall)
		add.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
			avail := b.unwired()
			if ev.Index < 0 || ev.Index >= len(avail) {
				return
			}
			if b.Single {
				b.bindings = []binderBinding{b.buildBinding(avail[ev.Index])}
			} else {
				b.bindings = append(b.bindings, b.buildBinding(avail[ev.Index]))
			}
			b.refresh()
			if b.OnChanged != nil {
				b.OnChanged()
			}
		})
	}
	if g, ok := core.FindByID(b, b.ID()+"-grid").(*inputs.PropertyGrid); ok && g != nil {
		b.grid = g
		g.SetActions([]inputs.PropertyAction{{Name: "remove", Icon: theme.IconClose, Tooltip: "Remove"}})
		g.SetSource(b.rowsSrc)
	}
}

// SetSignal replaces the bound signal, dropping bindings whose candidate
// no longer matches. Prototype keeps it simple: existing bindings are
// kept; compatibility is enforced only for new picks.
func (b *SignalBinder) SetSignal(sig catalog.SignalEntry) {
	b.sig = sig
	b.refresh()
}

// SetCandidates replaces the handler list and refreshes.
func (b *SignalBinder) SetCandidates(cands []BinderCandidate) {
	b.candidates = cands
	b.refresh()
}

// SetSourcesFor overrides how a slot of a param type enumerates its
// signal-fed sources. Nil restores the default (payload indices + fields).
func (b *SignalBinder) SetSourcesFor(fn func(paramType string) []BinderSource) {
	b.sourcesFor = fn
	b.refresh()
}

// BindingCount reports the number of attached handlers.
func (b *SignalBinder) BindingCount() int { return len(b.bindings) }

// TicketEnterSignal is the prototype signal for computer states: a ticket
// arriving carries its id (string) plus a projectable Key field, so slots
// can bind arg0, .Key, or fall back to a constant.
func TicketEnterSignal() catalog.SignalEntry {
	return catalog.SignalEntry{
		Name:       "OnEnter",
		ParamTypes: []string{"string"},
		Fields:     []catalog.SignalField{{Name: "Key", Type: "string"}},
	}
}

// StubHandlerCandidates is the prototype handler list for playing with
// the binder: nullary, single-string, and multi-arg shapes so override,
// drop, reorder, and hardcode are all exercisable.
func StubHandlerCandidates() []BinderCandidate {
	return []BinderCandidate{
		{Label: "RunChecks(string)", Method: catalog.MethodEntry{Name: "RunChecks", ParamTypes: []string{"string"}, Doc: "Runs the state's checks against the ticket."}},
		{Label: "AutoAssign(string, int)", Method: catalog.MethodEntry{Name: "AutoAssign", ParamTypes: []string{"string", "int"}, Doc: "Assigns the ticket at the given priority."}},
		{Label: "Notify(string, string)", Method: catalog.MethodEntry{Name: "Notify", ParamTypes: []string{"string", "string"}, Doc: "Posts a message to a channel."}},
		{Label: "Dismiss()", Method: catalog.MethodEntry{Name: "Dismiss", Doc: "Closes the ticket with no further work."}},
	}
}

// SetBoundHandler seeds the binder from a live scalar binding: empty
// clears, otherwise the named handler attaches (synthesised name-only
// when it matches no candidate, so a stored value always renders).
// No-op when the bound value is unchanged, so re-stamps don't churn rows.
func (b *SignalBinder) SetBoundHandler(name string) {
	if b.BoundHandler() == name {
		return
	}
	b.bindings = nil
	if name != "" {
		cand := BinderCandidate{Label: name, Method: catalog.MethodEntry{Name: name}}
		for _, c := range b.candidates {
			if c.Method.Name == name {
				cand = c
				break
			}
		}
		b.bindings = []binderBinding{b.buildBinding(cand)}
	}
	b.refresh()
}

// BoundHandler reports the single bound handler name, or the count-less
// state of multi mode: the first binding's method, else "".
func (b *SignalBinder) BoundHandler() string {
	if len(b.bindings) == 0 {
		return ""
	}
	return b.bindings[0].cand.Method.Name
}

// refresh pushes the push inputs into the declared tree: the header names
// the signal, the rows host reseeds around the bindings, and the trailing
// add-picker lists the still-unwired candidates (hidden in Single mode
// while one is bound).
//
// The section is deliberately compact — caption text, tight gaps, a
// narrow indent — so it reads as an annotation inside a graph node,
// not a form. Inputs already use the small trigger size.
func (b *SignalBinder) refresh() {
	if b.BaseWidget == nil {
		return
	}
	if b.header == nil || b.rowsHost == nil || b.addPicker == nil || b.grid == nil {
		b.wireBinder()
		if b.grid == nil {
			return
		}
	}
	b.header.SetText(formatSignalLabel(b.sig))
	b.rows = nil
	b.kids = map[data.Key][]inputs.PropertyRow{}
	b.slotByKey = map[data.Key]binderSlot{}
	for i := range b.bindings {
		b.rows = append(b.rows, b.handlerRow(i))
	}
	b.rowsSrc.Reload()
	// A whole-source Reload rebuilds every row collapsed, so what was
	// opened before it is open no longer: every handler with kids expands
	// again. A key whose row is not showing yet (the grid has not paged
	// it) stays out of b.expanded and is retried on the next refresh.
	for _, r := range b.rows {
		if !r.HasKids || b.expanded[r.Key] {
			continue
		}
		if b.grid.ExpandKey(r.Key) {
			b.expanded[r.Key] = true
		}
	}
	avail := b.unwired()
	labels := make([]string, 0, len(avail))
	for _, c := range avail {
		labels = append(labels, c.Label)
	}
	b.addPicker.SetOptions(labels)
	b.addPicker.Selected = -1
	b.addPicker.SetVisible(!(b.Single && len(b.bindings) > 0))
}

// unwired returns candidates with no binding yet that match the signal.
func (b *SignalBinder) unwired() []BinderCandidate {
	var out []BinderCandidate
	for _, c := range b.candidates {
		if !sigMethodMatch(b.sig, c.Method) {
			continue
		}
		wired := false
		for _, ex := range b.bindings {
			if ex.cand.Method.Name == c.Method.Name {
				wired = true
				break
			}
		}
		if !wired {
			out = append(out, c)
		}
	}
	return out
}

// sources enumerates the signal-fed values for one slot type: payload
// indices, then declared fields, then caller overrides.
func (b *SignalBinder) sources(paramType string) []BinderSource {
	var out []BinderSource
	for si, st := range b.sig.Params() {
		if st == paramType {
			out = append(out, BinderSource{
				Label: "arg" + strconv.Itoa(si),
				Arg:   models.Arg{Type: paramType, FromSignal: true, FromSignalIdx: si},
			})
		}
	}
	for _, f := range b.sig.Fields {
		if f.Type == paramType {
			out = append(out, BinderSource{
				Label: "." + f.Name,
				Arg:   models.Arg{Type: paramType, FromSignal: true, FromSignalField: f.Name},
			})
		}
	}
	if b.sourcesFor != nil {
		out = append(out, b.sourcesFor(paramType)...)
	}
	return out
}

// buildBinding constructs the default binding for a pick: single-arg
// pass-through stays compact; otherwise each payload fans out to the
// first type-matching slot and the rest zero-fill.
func (b *SignalBinder) buildBinding(c BinderCandidate) binderBinding {
	sigParams := b.sig.Params()
	if len(sigParams) == 1 && len(c.Method.ParamTypes) == 1 && c.Method.ParamTypes[0] == sigParams[0] {
		return binderBinding{cand: c, passThrough: true}
	}
	if len(c.Method.ParamTypes) == 0 {
		return binderBinding{cand: c}
	}
	args := zeroArgs(c.Method.ParamTypes)
	bound := map[int]bool{}
	for sigIdx, st := range sigParams {
		for i, mt := range c.Method.ParamTypes {
			if bound[i] || mt != st {
				continue
			}
			args[i] = models.Arg{Type: mt, FromSignal: true, FromSignalIdx: sigIdx}
			bound[i] = true
			break
		}
	}
	for i, mt := range c.Method.ParamTypes {
		if bound[i] {
			continue
		}
		for _, f := range b.sig.Fields {
			if f.Type == mt {
				args[i] = models.Arg{Type: mt, FromSignal: true, FromSignalField: f.Name}
				bound[i] = true
				break
			}
		}
	}
	return binderBinding{cand: c, args: args}
}

// makeAddRow builds the trailing "Add handler…" picker over unwired,
// compatible candidates. Nil in Single mode while one is bound — the
// picker returns via ✕. Kept as a pure constructor for tests; the live
// tree uses the Build-declared picker that refresh keeps in step.
func (b *SignalBinder) makeAddRow() core.Widget {
	if b.Single && len(b.bindings) > 0 {
		return nil
	}
	avail := b.unwired()
	labels := make([]string, 0, len(avail))
	for _, c := range avail {
		labels = append(labels, c.Label)
	}
	cb := inputs.NewComboBox(b.prefix+"-add", labels)
	cb.SetComboVariant(inputs.ComboAutocomplete)
	cb.Selected = -1
	cb.SetPlaceholder("Add handler…")
	cb.Trigger().SetVariant(theme.TextInputBare)
	cb.Trigger().SetSize(theme.TextInputSizeSmall)
	cb.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
		if ev.Index < 0 || ev.Index >= len(avail) {
			return
		}
		if b.Single {
			b.bindings = []binderBinding{b.buildBinding(avail[ev.Index])}
		} else {
			b.bindings = append(b.bindings, b.buildBinding(avail[ev.Index]))
		}
		b.refresh()
		if b.OnChanged != nil {
			b.OnChanged()
		}
	})
	return cb
}

// binderMatches reports whether two FromSignal args name the same source.
func binderMatches(a, c models.Arg) bool {
	return a.FromSignal && c.FromSignal && a.FromSignalIdx == c.FromSignalIdx &&
		a.FromSignalField == c.FromSignalField && a.FromSignalColumn == c.FromSignalColumn
}

// handlerRow is one attached handler's grid row: a note labelled with the
// call — the candidate label for a pass-through or nullary binding, else
// the method name with its argument types — carrying the remove action,
// and (when the call has argument slots) a row per slot under it.
func (b *SignalBinder) handlerRow(i int) inputs.PropertyRow {
	bd := &b.bindings[i]
	key := data.Key("row-" + strconv.Itoa(i))
	row := inputs.PropertyRow{Key: key, Kind: inputs.PropertyNote, Actions: []string{"remove"}}
	if bd.passThrough || len(bd.args) == 0 {
		row.Label = bd.cand.Label
		return row
	}
	row.Label = bd.cand.Method.Name + "(" + strings.Join(bd.cand.Method.ParamTypes[:min(len(bd.cand.Method.ParamTypes), len(bd.args))], ", ") + ")"
	kids := b.slotRows(key, i)
	if len(kids) > 0 {
		row.HasKids = true
		b.kids[key] = kids
	}
	return row
}

// slotRows are a handler's argument-slot rows under hk: for a slot the
// signal can feed, a source select (its sources plus Constant) and, while
// the slot holds a constant, a muted typed value row; for a slot it cannot
// feed, the typed value row alone. A type the grid has no editor for gets
// no row (the old makeArgInput returned nil for it). Each row is
// registered in b.slotByKey.
func (b *SignalBinder) slotRows(hk data.Key, i int) []inputs.PropertyRow {
	var out []inputs.PropertyRow
	bd := &b.bindings[i]
	for j, t := range bd.cand.Method.ParamTypes {
		if j >= len(bd.args) {
			break
		}
		srcs := b.sources(t)
		label := fmt.Sprintf("Slot %d: %s", j+1, t)
		srcKey := hk + data.Key("/a"+strconv.Itoa(j))
		valKey := srcKey + "/v"
		if len(srcs) > 0 {
			opts := make([]glimcat.FieldOption, 0, len(srcs)+1)
			value := binderOther
			for _, s := range srcs {
				opts = append(opts, glimcat.FieldOption{Value: s.Label, Label: s.Label})
				if value == binderOther && binderMatches(s.Arg, bd.args[j]) {
					value = s.Label
				}
			}
			opts = append(opts, glimcat.FieldOption{Value: binderOther, Label: "Constant"})
			out = append(out, inputs.PropertyRow{
				Key: srcKey, Kind: inputs.PropertyValue, Label: label,
				Field: glimcat.FieldSpec{Name: "source", Label: "Source", Type: glimcat.FieldEnum, Options: opts, Default: ""},
				Value: value,
			})
			b.slotByKey[srcKey] = binderSlot{bind: i, arg: j, slotType: t, sources: srcs}
			if bd.args[j].FromSignal {
				continue
			}
			if f, ok := binderSlotField(t); ok {
				out = append(out, inputs.PropertyRow{
					Key: valKey, Kind: inputs.PropertyValue, Label: "value",
					Field: f, Value: slotValue(t, bd.args[j]), Muted: true,
				})
				b.slotByKey[valKey] = binderSlot{bind: i, arg: j, slotType: t, sources: srcs, value: true}
			}
			continue
		}
		if f, ok := binderSlotField(t); ok {
			out = append(out, inputs.PropertyRow{
				Key: valKey, Kind: inputs.PropertyValue, Label: label,
				Field: f, Value: slotValue(t, bd.args[j]),
			})
			b.slotByKey[valKey] = binderSlot{bind: i, arg: j, slotType: t, value: true}
		}
	}
	return out
}

// binderSlotField is the field a constant slot of type t edits through;
// false for a type the grid has no editor for.
func binderSlotField(t string) (glimcat.FieldSpec, bool) {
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
	default:
		return glimcat.FieldSpec{}, false
	}
	return f, true
}

// --- grid signals --------------------------------------------------------

// OnRowsAction handles the rows grid's Action signal: the remove action on
// a handler row detaches that binding, rebuilds the rows so the add picker
// offers the freed handler again, and reports the change.
func (b *SignalBinder) OnRowsAction(ev inputs.PropertyActionEvent) {
	if ev.Action != "remove" {
		return
	}
	i, ok := binderHandlerIndex(ev.Key)
	if !ok || i >= len(b.bindings) {
		return
	}
	b.bindings = append(b.bindings[:i], b.bindings[i+1:]...)
	b.refresh()
	if b.OnChanged != nil {
		b.OnChanged()
	}
}

// OnRowsEdited handles the rows grid's Edited signal. A slot's source
// select rebinds the slot (a structural change: its value row comes or
// goes, so the rows rebuild); a value row writes the constant through
// without a rebuild, so the editor keeps focus and OnChanged fires.
func (b *SignalBinder) OnRowsEdited(ev inputs.PropertyEdited) {
	s, ok := b.slotByKey[ev.Key]
	if !ok {
		return
	}
	if !s.value {
		pick, _ := ev.Value.(string)
		arg := zeroArg(s.slotType)
		for _, src := range s.sources {
			if src.Label == pick {
				arg = src.Arg
				break
			}
		}
		b.bindings[s.bind].args[s.arg] = arg
		b.refresh()
		if b.OnChanged != nil {
			b.OnChanged()
		}
		return
	}
	var arg models.Arg
	switch s.slotType {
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
	default:
		return
	}
	b.bindings[s.bind].args[s.arg] = arg
	if b.OnChanged != nil {
		b.OnChanged()
	}
}

// binderHandlerIndex parses a handler row key ("row-<i>") to its binding
// index; false for any other key.
func binderHandlerIndex(key data.Key) (int, bool) {
	s := string(key)
	if !strings.HasPrefix(s, "row-") {
		return 0, false
	}
	i, err := strconv.Atoi(s[len("row-"):])
	if err != nil || i < 0 {
		return 0, false
	}
	return i, true
}
