package pages

// TODO(rule-editor): reassess migrating this wizard to RuleEditor. Operands
// can now be references (glimmer ValueSource picks write {"widget","field"}
// leaf values, and SeriesWidgetRefs-style lowering resolves them) — the
// blocker named here is lifted; what remains is the migration itself
// (models.Ref shape vs predicate Val objects, per-clause empty policies).
// Until then it stays on the inline FilterEditor by design.

import (
	"strings"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// refableWidget is one canvas widget offered as a filter value source: its id
// plus the bindable outputs it exposes. Fields names the outputs for storage;
// Types parallels Fields with each output's Go type, so hosts offering only
// string operands can filter without consulting the registry twice;
// Accessors parallels Fields with each output's reader method, for display
// labels that name what the author actually gets ("SelectedRowKey", not the
// row - see the chart filter's value picker).
type refableWidget struct {
	ID        string
	Fields    []string
	Types     []string
	Accessors []string
}

// refableWidgets lists every canvas widget (other than skipID) with a
// bindable Output, offered as a filter value source. Shared by the rows
// wizards' clause rows and the chart wizard's rule editor.
func refableWidgets(doc *models.Document, skipID string, reg *catalog.Registry) []refableWidget {
	if doc == nil || reg == nil {
		return nil
	}
	var out []refableWidget
	walkNodes(&doc.Root, func(n *models.NodeJSON) {
		if n.ID == skipID {
			return
		}
		e := reg.Get(n.Type)
		if e == nil || len(e.Outputs) == 0 {
			return
		}
		rw := refableWidget{ID: n.ID}
		for _, o := range e.Outputs {
			rw.Fields = append(rw.Fields, o.Field)
			rw.Types = append(rw.Types, o.Type)
			rw.Accessors = append(rw.Accessors, o.Accessor)
		}
		out = append(out, rw)
	})
	return out
}

// Clause-editor vocabularies for the parts a clause owns outright — the value
// source and its empty policy. Indices map to the model values via the
// *FromIndex helpers below. The operator vocabulary is NOT here: it is
// glimmer's, shared with the table's own column funnel (see filter_clause_ops.go).
var (
	// sourceKindLabels are the plain-language labels the clause's demoted
	// "value from" picker shows (index = RefKind via refKindIndex), so the
	// jargon stays out of the editor while the model mapping is unchanged.
	// The table's own funnel is deliberately absent: it filters the loaded
	// rows in memory as a post-filter and is never part of this query.
	sourceKindLabels = []string{"a fixed value", "a control's value", "a context value"}
	// emptyOptions describe what the query does when the source widget is empty
	// (blank input / no selection), phrased by result rather than mechanism.
	// "Show all" (drop the clause) is the safe default — an empty search box
	// shouldn't blank the list. "Show none" suspends the query (master-detail:
	// nothing selected → nothing shown). "Match empty" filters for the empty
	// value itself (rarely wanted).
	emptyOptions = []string{"Show all", "Show none", "Match empty"}
)

func emptyPolicyFromIndex(i int) models.EmptyPolicy {
	switch i {
	case 1:
		return models.EmptySkipQuery
	case 2:
		return models.EmptyUseValue
	default:
		return models.EmptyDropClause
	}
}

func emptyPolicyIndex(p models.EmptyPolicy) int {
	switch p {
	case models.EmptySkipQuery:
		return 1
	case models.EmptyUseValue:
		return 2
	default:
		return 0
	}
}

// filterClauseRow is one editable filter clause in the Configure-data
// wizard's Filter step: a field
// key, a value-source kind (Constant / Widget / Context), the operand editor
// for that kind, an empty-policy picker, and a remove button. It produces a
// (key, models.Ref) pair via toRef.
//
// The operator half is not this file's to invent: a clause and the bound
// table's own column funnel compare the same column, so both read their
// operator set from inputs.FilterOpsFor (through clauseOps, which drops the
// operators a Ref cannot carry) and a Constant clause edits operator + value
// with the funnel's own inputs.FilterEditor in its inline shape.
//
// **invariant:** when the value-source kind is Widget the operand host shows
// the widget picker and a "when empty" policy picker; for Context it shows the
// context-key input; for Constant it shows the shared filter editor. Every
// operand editor is declared in Build; switching kind shows the one the kind
// needs and hides the rest.
// **invariant:** exactly one operator control is live — the shared editor's for
// a Constant clause, the row's own opCombo for Widget / Context.
type filterClauseRow struct {
	*core.BaseWidget

	refable  []refableWidget
	onChange func()
	onRemove func(*filterClauseRow)

	// fieldMeta classifies a field for filtering and resolves its value set —
	// the same pair Tree.ColumnFilterKind / ColumnFilterOptions give the funnel
	// for a column, so the operators this clause offers and the values it picks
	// from are the ones the user meets at runtime. The panel supplies it.
	fieldMeta func(field string) (inputs.FilterKind, []inputs.ComboOption)

	// ops are the operators the current field offers (clauseOps of its kind).
	// The Constant operand's editor picks from them; a Widget / Context operand
	// shows them in opCombo. Re-derived whenever the field changes.
	ops []inputs.FilterOp

	// fieldName is the canonical filter column. The editor is a strict
	// ComboBox of the table's DSL columns (the schema is the source of
	// truth — no free-text entry). columns is the real column set; fieldOpts
	// is what the combo shows (columns, plus a stale/prefilled fieldName that
	// isn't in them so existing data stays visible).
	fieldName string
	fieldHost *core.BaseWidget
	columns   []string
	fieldOpts []string
	colCombo  *inputs.ComboBox

	opCombo   *inputs.ComboBox
	kindCombo *inputs.ComboBox
	// kinds restricts the offered value sources (nil = all three, in
	// canonical order). Hosts whose query can only push constants
	// server-side (graph nodes, like graph edges) offer Constant alone —
	// offering a source the emit refuses would author a failing page.
	kinds       []models.RefKind
	operandHost *core.BaseWidget
	// constIn is the Context operand's key box — a context key name, not a field
	// value, so it stays free text however the field is typed. nil for every
	// other kind.
	constIn *inputs.TextInput
	// valueEd is the Constant operand: the column funnel's own operator + value
	// editor in its inline shape, so a fixed filter authored here offers the same
	// operators and the same known values the funnel offers over that column.
	// nil for every other kind.
	valueEd     *inputs.FilterEditor
	widgetCombo *inputs.ComboBox
	// emptyCombo is the "when empty" policy picker. It only exists for a Widget
	// source (whose value can go blank); Constant / Context leave it nil.
	emptyCombo *inputs.ComboBox

	declHint     *inputs.Label        // declared in Build; shown while there is no column to pick
	declField    *inputs.ComboBox     // declared in Build; shown while there are columns to pick
	declWid      *inputs.ComboBox     // declared in Build; shown while the source is a widget
	declEmpty    *inputs.ComboBox     // declared in Build; shown while the source is a widget
	declEmptyCap *inputs.Label        // declared in Build; shown while the source is a widget
	declConst    *inputs.TextInput    // declared in Build; shown while the source is a context key
	declValEd    *inputs.FilterEditor // declared in Build; shown while the source is a constant
}

// newFilterClauseRow builds a clause editor seeded from (key, ref). columns
// are the table's filterable field names — the strict option set for the
// Field dropdown (the DSL schema is the source of truth). A trailing kinds
// argument restricts the offered value sources (nil = Constant, Widget and
// Context, in that order).
func newFilterClauseRow(id, key string, ref models.Ref, columns []string, refable []refableWidget, fieldMeta func(string) (inputs.FilterKind, []inputs.ComboOption), onChange func(), onRemove func(*filterClauseRow), kinds ...models.RefKind) *filterClauseRow {
	// glimmerize: composition removed; control flow preserved - review (e.g. hide, don't skip, when a feature is unavailable).
	r := &filterClauseRow{
		BaseWidget: core.NewBaseWidget(id),
		refable:    refable,
		fieldMeta:  fieldMeta,
		onChange:   onChange,
		onRemove:   onRemove,
		kinds:      append([]models.RefKind(nil), kinds...),
	}
	r.Build()
	r.fieldHost = core.FindByID(r, r.ID()+"-fieldhost").(*core.BaseWidget)
	r.opCombo = core.FindByID(r, r.ID()+"-op").(*inputs.ComboBox)
	r.operandHost = core.FindByID(r, r.ID()+"-operand").(*core.BaseWidget)
	r.kindCombo = core.FindByID(r, r.ID()+"-kind").(*inputs.ComboBox)
	card := core.FindByID(r, r.ID()+"-card").(*inputs.Container)
	remove := core.FindByID(r, r.ID()+"-remove").(*inputs.Button)
	r.declHint = core.FindByID(r, r.ID()+"-fieldhint").(*inputs.Label)
	r.declField = core.FindByID(r, r.ID()+"-field").(*inputs.ComboBox)
	r.declWid = core.FindByID(r, r.ID()+"-wid").(*inputs.ComboBox)
	r.declEmpty = core.FindByID(r, r.ID()+"-empty").(*inputs.ComboBox)
	r.declEmptyCap = core.FindByID(r, r.ID()+"-emptycap").(*inputs.Label)
	r.declConst = core.FindByID(r, r.ID()+"-const").(*inputs.TextInput)
	r.declValEd = core.FindByID(r, r.ID()+"-valedit").(*inputs.FilterEditor)
	r.declWid.SubscribeChanged(func(inputs.ComboChangeEvent) { r.fire() })
	r.declEmpty.SubscribeChanged(func(inputs.ComboChangeEvent) { r.fire() })
	// Seeding in rebuildOperand (SetText, SetOperands) publishes Changed too.
	// constIn / valueEd are still nil then, so only an edit of a shown editor
	// fires: a fire mid-construction would persist a half-built clause list.
	r.declConst.SubscribeChanged(func(string) {
		if r.constIn != nil {
			r.fire()
		}
	})
	r.declValEd.SubscribeChanged(func(inputs.ColumnFilter) {
		if r.valueEd != nil {
			r.fire()
		}
	})
	r.declValEd.SubscribeSubmitted(r.fire)
	r.declField.RenderValue = func(sel []int) string {
		if len(sel) == 0 {
			return "Field"
		}
		return r.fieldOpts[sel[0]]
	}
	r.declField.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
		if ev.Index >= 0 && ev.Index < len(r.fieldOpts) {
			r.fieldName = r.fieldOpts[ev.Index]
		}
		// Both halves of the operand depend on the field: which operators the
		// column offers (a number compares, text searches) and whether its value
		// is picked or typed. Re-derive both, keeping the operator where the new
		// column still offers it but dropping the value, which rarely applies to
		// a different column.
		op := r.currentOp()
		r.refreshOps(op)
		if r.isConstantKind() {
			r.rebuildOperand(models.Ref{Kind: models.RefKindConstant, Op: op})
		}
		r.fire()
	})
	// glimmerize: dynamic constructor args restored via setters (not stateable in a .glimmer.go).
	r.kindCombo.SetOptions(r.kindLabels())
	// glimmerize: these setters don't round-trip through the .glimmer.go — kept here.
	remove.SetFlat(true)
	remove.SetIconName(theme.IconClose)
	r.fieldName = key
	r.columns = columns
	card.SetVariant(theme.ContainerFilled)
	remove.SubscribeClicked(func() {
		if r.onRemove != nil {
			r.onRemove(r)
		}
	})
	r.buildFieldWidget()
	r.refreshOps(ref.Op)
	r.opCombo.SubscribeChanged(func(inputs.ComboChangeEvent) { r.fire() })
	r.kindCombo.Selected = r.kindIndex(ref.Kind)
	r.kindCombo.SubscribeChanged(func(inputs.ComboChangeEvent) { r.onSourceKindChanged() })
	r.rebuildOperand(ref)
	return r
}

// offeredKinds is the row's value-source order: the host restriction, or the
// canonical three.
func (r *filterClauseRow) offeredKinds() []models.RefKind {
	if len(r.kinds) > 0 {
		return r.kinds
	}
	return []models.RefKind{models.RefKindConstant, models.RefKindWidget, models.RefKindContext}
}

// kindLabels renders offeredKinds in the sourceKindLabels language.
func (r *filterClauseRow) kindLabels() []string {
	kinds := r.offeredKinds()
	labels := make([]string, len(kinds))
	for i, k := range kinds {
		labels[i] = sourceKindLabels[refKindIndex(k)]
	}
	return labels
}

// kindAt maps the kind combo's selection to its RefKind.
func (r *filterClauseRow) kindAt(idx int) models.RefKind {
	kinds := r.offeredKinds()
	if idx >= 0 && idx < len(kinds) {
		return kinds[idx]
	}
	return models.RefKindConstant
}

// kindIndex maps a RefKind to its combo position, defaulting to Constant.
func (r *filterClauseRow) kindIndex(k models.RefKind) int {
	for i, c := range r.offeredKinds() {
		if c == k {
			return i
		}
	}
	return 0
}

// isConstantKind reports whether the row currently reads a fixed value — the
// only kind constant-restricted hosts offer.
func (r *filterClauseRow) isConstantKind() bool {
	if r.kindCombo == nil {
		return true
	}
	return r.kindAt(r.kindCombo.Selected) == models.RefKindConstant
}

// onSourceKindChanged swaps the operand editor for the newly picked value
// source. The operator survives the switch — only the operand changes — so it is
// read off the outgoing control (the shared editor for a Constant clause, the
// row's own picker otherwise) and seeded into the incoming one.
func (r *filterClauseRow) onSourceKindChanged() {
	op := r.currentOp()
	r.opCombo.Selected = opSlot(r.ops, widgetOp(op))
	r.rebuildOperand(models.Ref{Op: op})
	r.fire()
}

// refreshOps re-derives the operator set from the current field's kind and
// reflects it in the row's own picker, seeded from seed. A stored operator the
// new set doesn't offer (a "contains" carried onto a number column) falls back
// to the first one, the same fallback the funnel's editor makes.
func (r *filterClauseRow) refreshOps(seed models.FilterOp) {
	kind := inputs.FilterKindText
	if r.fieldMeta != nil && r.fieldName != "" {
		kind, _ = r.fieldMeta(r.fieldName)
	}
	r.ops = clauseOps(kind)
	labels := make([]string, len(r.ops))
	for i, op := range r.ops {
		labels[i] = inputs.FilterOpLabel(op)
	}
	r.opCombo.SetOptions(labels)
	r.opCombo.Selected = opSlot(r.ops, widgetOp(seed))
}

// currentOp is the operator the clause is showing, wherever it lives: inside
// the shared editor for a Constant operand, in the row's own picker otherwise.
func (r *filterClauseRow) currentOp() models.FilterOp {
	op := inputs.FilterEquals
	switch {
	case r.valueEd != nil:
		op = r.valueEd.Filter().Op
	case r.opCombo != nil && r.opCombo.Selected >= 0 && r.opCombo.Selected < len(r.ops):
		op = r.ops[r.opCombo.Selected]
	}
	if q, ok := queryOp(op); ok {
		return q
	}
	return models.OpEq
}

// valueOptions resolves the current field's value set (enum values, or a
// relation's rows once they land), or nil when it is free text.
func (r *filterClauseRow) valueOptions() []inputs.ComboOption {
	if r.fieldMeta == nil || r.fieldName == "" {
		return nil
	}
	_, opts := r.fieldMeta(r.fieldName)
	return opts
}

// rebuildOperand shows the operand editor that matches the current kind, seeded from
// ref when its kind matches — a source switch passes a Ref carrying only the
// operator, so the operand starts fresh but the comparison is kept.
func (r *filterClauseRow) rebuildOperand(ref models.Ref) {
	for _, w := range []core.Widget{r.declWid, r.declEmptyCap, r.declEmpty, r.declConst, r.declValEd} {
		w.Base().SetVisible(false)
	}
	r.constIn, r.valueEd, r.widgetCombo, r.emptyCombo = nil, nil, nil, nil

	// Who shows the operator depends on the operand. A Widget or Context clause
	// keeps it in the row's own picker; a Constant clause hands both halves to
	// the shared editor, which draws its own.
	if r.opCombo != nil {
		r.opCombo.SetVisible(!r.isConstantKind())
	}

	switch r.kindAt(r.kindCombo.Selected) {
	case models.RefKindWidget:
		ids := make([]string, len(r.refable))
		for i, w := range r.refable {
			ids[i] = w.ID
		}
		r.declWid.SetOptions(ids)
		r.declWid.Selected = indexOfString(ids, ref.Source)
		// Every ref-able widget exposes a single output today, so there's no
		// field picker — toRef binds that one output directly. (Add a picker
		// here if a widget ever exposes more than one.)

		// "When empty" policy — only meaningful for a live widget source. A
		// fresh clause defaults to "Show all" (drop the clause) so a blank
		// source doesn't unexpectedly empty the result.
		if ref.Source == "" {
			r.declEmpty.Selected = 0 // Show all
		} else {
			r.declEmpty.Selected = emptyPolicyIndex(ref.OnEmpty)
		}
		r.declWid.SetVisible(true)
		r.declEmptyCap.SetVisible(true)
		r.declEmpty.SetVisible(true)
		r.widgetCombo, r.emptyCombo = r.declWid, r.declEmpty
	case models.RefKindContext: // Context — the operand is a context key name, not a field value
		key := ""
		if ref.Kind == models.RefKindContext {
			key = ref.Source
		}
		r.declConst.SetText(key)
		r.declConst.SetVisible(true)
		r.constIn = r.declConst
	default: // Constant — a fixed field value, edited with the funnel's own editor
		seed := ""
		if ref.Kind == models.RefKindConstant {
			seed = ref.Source
		}
		opts := r.valueOptions()
		// Keep a seeded value visible even if it isn't in the warmed list (an
		// overflowed relation, or a hand-edited id) so it never silently drops.
		if len(opts) > 0 && seed != "" && optionIndexByValue(opts, seed) < 0 {
			opts = append([]inputs.ComboOption{{Value: seed, Label: seed}}, opts...)
		}
		r.declValEd.SetOperands(r.ops, opts, inputs.ColumnFilter{Op: widgetOp(ref.Op), Value: seed})
		r.declValEd.SetVisible(true)
		r.valueEd = r.declValEd
	}
	r.operandHost.Repaint()
}

// buildFieldWidget (re)seeds the Field editor: a strict ComboBox of the
// table's DSL columns. There is no free-text entry — the schema is the source
// of truth. A prefilled fieldName that isn't among the columns (a stale or
// hand-edited value) is kept as a leading option so existing data stays
// visible. When no column is available at all (no query picked yet, or the
// schema scan failed) the field shows a hint instead of an empty dead combo.
func (r *filterClauseRow) buildFieldWidget() {
	opts := r.columns
	if r.fieldName != "" && indexOfString(r.columns, r.fieldName) < 0 {
		opts = append([]string{r.fieldName}, r.columns...)
	}
	r.fieldOpts = opts
	if len(opts) == 0 {
		r.declHint.SetVisible(true)
		r.declField.SetVisible(false)
		r.colCombo = nil
		r.fieldHost.Repaint()
		return
	}
	r.declHint.SetVisible(false)
	r.declField.SetOptions(opts)
	r.declField.Selected = indexOfString(opts, r.fieldName)
	r.declField.SetVisible(true)
	r.colCombo = r.declField
	r.fieldHost.Repaint()
}

// toRef builds the (key, Ref) pair for this clause. ok is false when the field
// key is empty or a Widget clause has no widget chosen. The empty-policy is a
// Widget-only concern (a constant never goes blank under us), so Constant /
// Context refs leave OnEmpty at its zero value.
func (r *filterClauseRow) toRef() (string, models.Ref, bool) {
	key := strings.TrimSpace(r.fieldName)
	if key == "" {
		return "", models.Ref{}, false
	}
	op := r.currentOp()
	switch r.kindAt(r.kindCombo.Selected) {
	case models.RefKindWidget:
		if r.widgetCombo == nil || r.widgetCombo.Selected < 0 || r.widgetCombo.Selected >= len(r.refable) {
			return "", models.Ref{}, false
		}
		w := r.refable[r.widgetCombo.Selected]
		if len(w.Fields) == 0 {
			return "", models.Ref{}, false
		}
		onEmpty := models.EmptyDropClause
		if r.emptyCombo != nil {
			onEmpty = emptyPolicyFromIndex(r.emptyCombo.Selected)
		}
		// Single output today — bind it directly (see rebuildOperand).
		return key, models.Ref{Kind: models.RefKindWidget, Source: w.ID, Field: w.Fields[0], Op: op, OnEmpty: onEmpty}, true
	case models.RefKindContext:
		val := strings.TrimSpace(r.constIn.Text())
		return key, models.Ref{Kind: models.RefKindContext, Source: val, Field: "value", Op: op}, true
	default: // Constant
		return key, models.Ref{Kind: models.RefKindConstant, Source: r.constValue(), Op: op}, true
	}
}

// constValue reads the current Constant operand value from the shared editor —
// the picker's machine value (a relation id / enum string) when the field has a
// value set, else the typed text.
func (r *filterClauseRow) constValue() string {
	if r.valueEd == nil {
		return ""
	}
	return strings.TrimSpace(r.valueEd.Filter().Value)
}

// constRef reconstructs the clause's current Constant Ref (used to reseed the
// operand when the field's value options arrive asynchronously, preserving the
// chosen value).
func (r *filterClauseRow) constRef() models.Ref {
	return models.Ref{Kind: models.RefKindConstant, Source: r.constValue(), Op: r.currentOp()}
}

// optionIndexByValue returns the index of the option whose machine Value equals
// v, or -1. Used to seed a value picker from a stored constant.
func optionIndexByValue(opts []inputs.ComboOption, v string) int {
	for i, o := range opts {
		if o.Value == v {
			return i
		}
	}
	return -1
}

func (r *filterClauseRow) fire() {
	if r.onChange != nil {
		r.onChange()
	}
}

func refKindIndex(k models.RefKind) int {
	switch k {
	case models.RefKindWidget:
		return 1
	case models.RefKindContext:
		return 2
	default:
		return 0
	}
}
