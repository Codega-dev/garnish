package cards

import (
	"strconv"
	"sync/atomic"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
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

// binderOther is the trailing select entry that drops a slot back to a
// typed constant.
const binderOther = "Other…"

// SignalBinder is a single-signal function-call binder: one outlined
// section naming the signal, with one indented inline method-call row
// per attached handler (arg selects/inputs spliced into the signature)
// plus an "Add handler…" picker. It owns candidate filtering
// (sigMethodMatch), default bindings (first type-matching payload per
// slot), and the arg editors — the reusable core extracted from
// SignalConnector's per-section UI.
//
// The static skeleton (outlined section, signal header, indented rows
// host, add picker) lives in signal_binder.glimmer.go Build(); the rows
// host stamps one row per binding through SetSource, and the add picker
// rides as its trailing widget. Behaviour finds its widgets through
// fields Build assigns or by id.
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
	// rowsSrc is the stamped rows-host source: one item per binding, in
	// attach order. Structural edits reseed it wholesale (a Reload, so
	// rows rebuild exactly like the old clear-and-refill); value edits
	// write through without reseeding, so the editor keeps focus.
	rowsSrc *binderRowsSource
	// binderTemplateSeq mints per-row shell id suffixes; never reused, so
	// a rebuilt row cannot collide with a live one.
	binderTemplateSeq int
}

// binderSeq mints child-ID prefixes, one per SignalBinder instance.
var binderSeq uint64

// NewSignalBinder creates an empty binder for sig. Sources default to the
// signal's own payload indices and declared fields; override with
// SetSourcesFor to add record columns or other projections.
//
// The static skeleton lives in signal_binder.glimmer.go Build(); this
// wires the declared controls and stamps the rows host.
func NewSignalBinder(id string, sig catalog.SignalEntry) *SignalBinder {
	seq := atomic.AddUint64(&binderSeq, 1)
	uid := id + "-b" + strconv.FormatUint(seq, 10)
	b := &SignalBinder{
		BaseWidget: core.NewBaseWidget(uid),
		sig:        sig,
		prefix:     uid,
	}
	b.Build()
	b.wireBinder()
	b.refresh()
	return b
}

// wireBinder binds the Build-declared skeleton and installs the rows-host
// source plus the add-picker subscription (once — refresh only pushes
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
	if b.rowsHost != nil && b.addPicker != nil {
		b.rowsHost.SetTrailing(b.addPicker)
	}
	if b.rowsHost != nil && b.rowsSrc == nil {
		b.rowsSrc = &binderRowsSource{}
		b.rowsHost.SetSource(b.rowsSrc, b.binderRowItem)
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
	if b.header == nil || b.rowsHost == nil || b.addPicker == nil || b.rowsSrc == nil {
		b.wireBinder()
		if b.rowsSrc == nil {
			return
		}
	}
	b.header.SetText(formatSignalLabel(b.sig))
	b.rowsSrc.Reseed(len(b.bindings))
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

// makeArgInput builds the typed constant editor for one slot. Nil for
// unrecognised types.
func (b *SignalBinder) makeArgInput(rowID string, bindIdx, argIdx int, t string) core.Widget {
	inID := rowID + "-arg-" + strconv.Itoa(argIdx)
	cur := b.bindings[bindIdx].args[argIdx]
	switch t {
	case "int":
		in := inputs.NewNumberInput(inID)
		in.SetSize(theme.TextInputSizeSmall)
		in.Digits = 2
		in.Step = 1
		if v, ok := cur.Value.(int); ok {
			in.SetValue(float64(v))
		}
		in.SubscribeChanged(func(v float64) {
			b.bindings[bindIdx].args[argIdx] = models.Arg{Value: int(v)}
			if b.OnChanged != nil {
				b.OnChanged()
			}
		})
		return in
	case "float64":
		in := inputs.NewNumberInput(inID)
		in.SetSize(theme.TextInputSizeSmall)
		in.Digits = 3
		if v, ok := cur.Value.(float64); ok {
			in.SetValue(v)
		}
		in.SubscribeChanged(func(v float64) {
			b.bindings[bindIdx].args[argIdx] = models.Arg{Value: v}
			if b.OnChanged != nil {
				b.OnChanged()
			}
		})
		return in
	case "string":
		in := inputs.NewTextInput(inID)
		in.SetSize(theme.TextInputSizeSmall)
		if v, ok := cur.Value.(string); ok {
			in.SetText(v)
		}
		in.SubscribeChanged(func(v string) {
			b.bindings[bindIdx].args[argIdx] = models.Arg{Value: v}
			if b.OnChanged != nil {
				b.OnChanged()
			}
		})
		return in
	case "bool":
		cb := inputs.NewCheckbox(inID, []string{""})
		if v, ok := cur.Value.(bool); ok && v {
			cb.Selected[0] = true
		}
		cb.SubscribeChanged(func(sel []int) {
			b.bindings[bindIdx].args[argIdx] = models.Arg{Value: len(sel) > 0}
			if b.OnChanged != nil {
				b.OnChanged()
			}
		})
		return cb
	}
	return nil
}

// binderRigid is a non-shrinking label for call scaffolding so the
// signature stays legible when editors overflow.
func binderRigid(id, text string) *inputs.Label {
	return rigidLabel(id, text)
}

// binderRowItem is one stamped rows-host row: a binding index tracked by
// its stable source key.
type binderRowItem struct {
	key data.Key
	idx int
}

// binderRowsSource is the synchronous in-memory source behind a stamped
// binder rows host: every structural edit reseeds it wholesale and it
// publishes Reload, so the binding stamps one row per binding with no
// pump.
type binderRowsSource struct {
	items   []binderRowItem
	changes core.Publisher[data.Change[data.Row]]
	seq     int
}

// Changes is the broadcast point the binding subscribes to.
func (s *binderRowsSource) Changes() *core.Publisher[data.Change[data.Row]] {
	return &s.changes
}

// Page windows the attached handlers and invokes done synchronously, so
// a bound host populates during layout. Total is the full binding count.
func (s *binderRowsSource) Page(_ data.Key, offset, limit int, done func(data.Page[data.Row], error)) {
	if done == nil {
		return
	}
	total := len(s.items)
	if offset < 0 {
		offset = 0
	}
	if offset > total {
		offset = total
	}
	end := total
	if limit > 0 && offset+limit < end {
		end = offset + limit
	}
	rows := make([]data.Row, 0, end-offset)
	for _, it := range s.items[offset:end] {
		rows = append(rows, data.Row{
			Key:    it.key,
			Label:  "binder-row",
			Record: map[string]any{"index": it.idx},
		})
	}
	done(data.Page[data.Row]{Items: rows, Total: total}, nil)
}

// Reseed replaces the items around count bindings and reloads the
// binding: every row rebuilds, exactly like the old clear-and-refill.
func (s *binderRowsSource) Reseed(count int) {
	s.seq++
	s.items = s.items[:0]
	for i := 0; i < count; i++ {
		s.items = append(s.items, binderRowItem{
			key: data.Key("binder-row-" + strconv.Itoa(s.seq) + "-" + strconv.Itoa(i)),
			idx: i,
		})
	}
	s.changes.Publish(data.Change[data.Row]{Kind: data.ChangeReload})
}
