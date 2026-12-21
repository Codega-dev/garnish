package cards

import (
	"strings"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/predicate"
)

// Binding panels are the step bodies of the one binding dialog (the shell is
// pages.ConfigureData). The dialog's rail is one vocabulary — Source · Filter
// · Bind · Actions — and a target changes a step's rows, never its name, so
// each (step, target) pair is one panel: the shared BindSourcePanel and
// BindFilterPanel for every dataset-bound target, and one Bind (or Actions)
// panel per target that needs its own questions.
//
// A panel is pure composition over the target's dataset: it reads the dataset
// through BindEnv, writes edits straight onto it, and publishes a BindChange.
// It never commits — the shell owns persistence, the canvas re-stamp, and the
// dialog re-measure, and runs them off the panel's Changed publisher. Host
// services a card cannot reach (the typed omni schema, the page's methods,
// the designer's BindRow slot picker) arrive as BindEnv closures, so a panel
// works offline in a test with nothing but a dataset.

// BindChange is what a panel publishes after it edited the dataset.
type BindChange struct {
	// Structural is true when the edit changed what the dialog shows — a row
	// added or removed, a source switched, a pick that reshapes a later step.
	// The shell rebuilds every panel, commits, and re-measures the dialog.
	// False is a keystroke-level edit (a lane title, a clause value): the shell
	// commits data-only, so the field being typed in keeps focus.
	Structural bool
}

// BindPanel is one step body of the binding dialog.
//
// **invariant:** a panel never persists anything itself — every edit lands on
// the dataset BindEnv.Dataset resolves and is announced through
// SubscribeChanged; the shell decides what a commit means.
type BindPanel interface {
	core.Widget
	// SetDataset rebuilds the panel from ds (nil when the target is unbound).
	SetDataset(ds *models.Dataset)
	// SubscribeChanged registers fn for every edit; returns an unsubscribe.
	SubscribeChanged(fn func(BindChange)) func()
}

// BindSeeder is a panel that proposes a starting mapping for a freshly bound
// source (a board's title and lane key, a diagram's class name, a chart's
// series query). The shell runs Seed when the dialog opens and after every
// source switch. Seeding is idempotent: an authored mapping is left alone.
type BindSeeder interface {
	Seed(ds *models.Dataset)
}

// BindSnapper is a panel whose slots show provenance (authored picks solid,
// fresh seeds hollow). The shell runs Snap once when the dialog opens, before
// any seeding, so the panel can tell the two apart.
type BindSnapper interface {
	Snap(ds *models.Dataset)
}

// BindColumn is one typed column of an omni table, as the panels need it: the
// host converts its own schema view into these so a card never reaches into
// the designer's schema cache.
type BindColumn struct {
	Name       string
	Base       string // DSL base type: text, int, decimal, bool, enum, timestamptz, uuid, …
	IsFK       bool
	FKTable    string
	Nullable   bool
	EnumValues []string
	// Chip is the short type badge a field row shows ("text", "enum", "rel").
	Chip string
}

// BindValue is one related row a foreign key can take: its stored value and
// its display label.
type BindValue struct {
	Value string
	Label string
}

// BindPoller is a panel with background fetches in flight (a match count, a
// lane derivation). A shown dialog is detached from the per-frame tree, so
// the shell pumps Poll from its host while the dialog is open.
type BindPoller interface {
	Poll()
}

// BindEnv is the host services a binding panel reads through. Every field is
// optional: a nil closure reads as "the host has nothing to offer", and the
// panel degrades to the honest empty state rather than a dead control.
type BindEnv struct {
	// Dataset resolves the target's dataset fresh — nil when unbound. Panels
	// re-resolve on every edit because a source switch can reslice the
	// document's dataset list under a held pointer.
	Dataset func() *models.Dataset
	// Table reports the dataset's current query table; "" for a function or
	// standalone source.
	Table func() string
	// Columns lists a table's bare column names (with the host's offline
	// fallback already applied).
	Columns func(table string) []string
	// Tables lists the omni tables a pick may name (edge and association
	// tables — the main source is the source picker's job).
	Tables func() []string
	// Schema returns a table's typed columns; nil when the table's schema is
	// unreachable. Typed reports whether the host has typed schema discovery
	// at all: a host without it degrades type-driven guesses to name matches,
	// while a host whose schema did not load makes no guess.
	Schema func(table string) []BindColumn
	Typed  func() bool
	// SourceFields lists the fields the bound source offers: a function
	// source's declared fields, else the bound table's columns.
	SourceFields func() []string
	// Methods lists the page methods a move may call, as "Receiver.Method"
	// (a bare "Method" is the page receiver).
	Methods func() []string
	// Node resolves the target's own document node (authored props that seed
	// a binding live there).
	Node func() *models.NodeJSON
	// Slot builds the picker one slot binds through. Nil uses the authored
	// combo as-is (ComboSlot); the designer upgrades it to a BindRow.
	Slot SlotFactory
	// FetchRelated starts a background fetch of a foreign key's related rows
	// and reports whether it started (false: the field carries no value list
	// the host can query). deliver may run on another goroutine; ok=false
	// reports a failed or overflowing fetch.
	FetchRelated func(col BindColumn, deliver func(values []BindValue, ok bool)) bool
	// Slice is a chart's Filter vocabulary: the rule editor's field schema,
	// the text columns whose value lists are queried, and the canvas widgets
	// offered as driven values. Nil for every target that filters rows with
	// clauses.
	Slice func() SliceVocabulary
}

// SliceVocabulary is what a chart's slice editor may name: the fields
// (typed like the condition field list, time excluded — time is the axis,
// never a slice), the text columns whose distinct values close a picker over
// real values, and the widget outputs a condition may be driven by.
type SliceVocabulary struct {
	Schema   predicate.Schema
	Distinct []string
	Values   []inputs.ValueSource
}

// dataset resolves env.Dataset, falling back to the last dataset SetDataset
// saw when the host supplied no resolver (tests, shots).
func (e BindEnv) dataset(last *models.Dataset) *models.Dataset {
	if e.Dataset != nil {
		return e.Dataset()
	}
	return last
}

func (e BindEnv) table() string {
	if e.Table == nil {
		return ""
	}
	return e.Table()
}

func (e BindEnv) columns(table string) []string {
	if e.Columns == nil || table == "" {
		return nil
	}
	return e.Columns(table)
}

func (e BindEnv) tables() []string {
	if e.Tables == nil {
		return nil
	}
	return e.Tables()
}

func (e BindEnv) schema(table string) []BindColumn {
	if e.Schema == nil || table == "" {
		return nil
	}
	return e.Schema(table)
}

func (e BindEnv) typed() bool {
	if e.Typed != nil {
		return e.Typed()
	}
	return e.Schema != nil
}

func (e BindEnv) sourceFields() []string {
	if e.SourceFields != nil {
		return e.SourceFields()
	}
	return e.columns(e.table())
}

func (e BindEnv) methods() []string {
	if e.Methods == nil {
		return nil
	}
	return e.Methods()
}

func (e BindEnv) node() *models.NodeJSON {
	if e.Node == nil {
		return nil
	}
	return e.Node()
}

// chips maps tables' fields to their type badges (first table wins a shared
// name); empty when the schema is unavailable — rows without type
// information still bind.
func (e BindEnv) chips(tables ...string) map[string]string {
	out := map[string]string{}
	for _, t := range tables {
		for _, c := range e.schema(t) {
			if _, ok := out[c.Name]; !ok {
				out[c.Name] = c.Chip
			}
		}
	}
	return out
}

// tableFields lists a table's field names: its bare columns, else its typed
// schema's names.
func (e BindEnv) tableFields(table string) []string {
	if cols := e.columns(table); len(cols) > 0 {
		return cols
	}
	var out []string
	for _, c := range e.schema(table) {
		out = append(out, c.Name)
	}
	return out
}

// SlotPicker is the field picker one slot binds through: one role bound to
// one source field.
//
// **invariant:** Rebuild never reports a pick — only a person choosing a field
// reaches the OnPick handler, so mirroring the dataset onto the picker can't
// rewrite the mapping it mirrors.
type SlotPicker interface {
	// Snap records the pre-seed value, so a fresh seed reads differently
	// from an authored pick.
	Snap(value string)
	// Rebuild offers fields (with their type chips) and selects cur; a cur
	// no longer offered stays visible, marked.
	Rebuild(cur string, fields []string, chips map[string]string)
	SetVisible(visible bool)
	// OnPick installs the handler for a person's pick.
	OnPick(fn func(field string))
}

// SlotFactory builds the SlotPicker for the authored combo comboID inside
// host. Nil when the combo is absent (a renamed or deleted control).
type SlotFactory func(host core.Widget, comboID, role string, required bool) SlotPicker

// slotFor builds one slot through env.Slot, else over the authored combo.
// Nil when the combo is absent, so an absent slot stays absent.
func (e BindEnv) slotFor(host core.Widget, comboID, role string, required bool) SlotPicker {
	if e.Slot != nil {
		if s := e.Slot(host, comboID, role, required); s != nil {
			return s
		}
		return nil
	}
	combo, _ := core.FindByID(host, comboID).(*inputs.ComboBox)
	if combo == nil {
		return nil
	}
	return NewComboSlot(combo, required)
}

// ComboSlot is the plain SlotPicker over an authored ComboBox: an optional
// slot leads with an empty "none" entry, and a stale pick stays offered.
//
// The slot's options are a data.Strings bound to the combo through
// SetSource.
//
// **invariant:** while Rebuild runs, the combo's change events are swallowed,
// so a programmatic selection never reaches the pick handler.
type ComboSlot struct {
	combo    *inputs.ComboBox
	fields   *data.Strings
	required bool
	seeding  bool
	onPick   func(string)
}

// NewComboSlot wraps combo as a slot picker.
func NewComboSlot(combo *inputs.ComboBox, required bool) *ComboSlot {
	s := &ComboSlot{combo: combo, required: required, fields: data.NewStrings()}
	if combo != nil {
		combo.SetSource(s.fields)
		combo.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
			if s.seeding || s.onPick == nil {
				return
			}
			s.onPick(ev.Value)
		})
	}
	return s
}

// Snap is a no-op: a plain combo shows no provenance.
func (s *ComboSlot) Snap(string) {}

// Rebuild offers fields and selects cur.
func (s *ComboSlot) Rebuild(cur string, fields []string, _ map[string]string) {
	if s == nil || s.combo == nil {
		return
	}
	s.seeding = true
	defer func() { s.seeding = false }()
	opts := make([]string, 0, len(fields)+2)
	if !s.required {
		opts = append(opts, "")
	}
	seen := map[string]bool{}
	for _, f := range fields {
		opts = append(opts, f)
		seen[f] = true
	}
	if cur != "" && !seen[cur] {
		opts = append(opts, cur)
	}
	s.fields.SetAll(opts)
	s.combo.SetValue(cur)
}

// SetVisible shows or hides the combo.
func (s *ComboSlot) SetVisible(visible bool) {
	if s != nil && s.combo != nil {
		s.combo.SetVisible(visible)
	}
}

// OnPick installs the pick handler.
func (s *ComboSlot) OnPick(fn func(string)) {
	if s != nil {
		s.onPick = fn
	}
}

// Options reports the fields the slot currently offers ("" is the none
// entry of an optional slot).
func (s *ComboSlot) Options() []string {
	if s == nil || s.combo == nil {
		return nil
	}
	return s.combo.Options()
}

// rebuildSlot, snapSlot, showSlot and onSlotPick are the nil-tolerant slot
// calls every panel uses: an absent slot stays absent.
func rebuildSlot(s SlotPicker, cur string, fields []string, chips map[string]string) {
	if s != nil {
		s.Rebuild(cur, fields, chips)
	}
}

func snapSlot(s SlotPicker, v string) {
	if s != nil {
		s.Snap(v)
	}
}

func showSlot(s SlotPicker, visible bool) {
	if s != nil {
		s.SetVisible(visible)
	}
}

func onSlotPick(s SlotPicker, fn func(string)) {
	if s != nil {
		s.OnPick(fn)
	}
}

// guessSlotField picks a slot field the board and diagram panels share: the
// first name match, else the first field.
func guessSlotField(fields, names []string) string {
	lower := map[string]string{}
	for _, f := range fields {
		lower[strings.ToLower(f)] = f
	}
	for _, n := range names {
		if f, ok := lower[n]; ok {
			return f
		}
	}
	if len(fields) > 0 {
		return fields[0]
	}
	return ""
}

// inclusive returns opts with cur appended when cur is set but missing, so a
// live pick the schema scan missed stays selectable.
func inclusive(opts []string, cur string) []string {
	if cur == "" || indexOf(opts, cur) >= 0 {
		return opts
	}
	return append(append([]string{}, opts...), cur)
}

func setVisible(w interface{ SetVisible(bool) }, visible bool) {
	if w != nil {
		w.SetVisible(visible)
	}
}

func setLabel(l *inputs.Label, text string) {
	if l != nil {
		l.SetText(text)
	}
}

func indexOf(ss []string, want string) int {
	for i, s := range ss {
		if s == want {
			return i
		}
	}
	return -1
}

// BindSourcePanel is the Source step body every dataset-bound target shares.
// The question itself — server table, function call, or standalone list — is
// the designer's source picker, which lives with the pages and is mounted
// into this panel's picker slot by the shell (cards sit below pages, so a
// card cannot construct it). The panel owns what the Source step adds around
// it: the value sink's aggregate ("count of rows", "sum of a column").
//
// Compared with the three wizards it replaces: the rows wizard carried the
// aggregate section; the board and graph wizards had the bare picker and no
// aggregate, and the chart wizard had its own server-table combo. The union
// kept here is picker + aggregate; the chart's combo is dropped for the
// picker with its Function kind removed (a series needs an omni table), whose
// Standalone kind keeps the old combo's "clear to unbind".
//
// **invariant:** the aggregate section shows only for a value sink whose
// dataset has a query, and a shown section always reads a non-nil
// ds.Aggregate (a fresh pick defaults to count, so the dataset is emit-valid
// before anyone touches the function combo).
// **invariant:** mirroring the dataset onto the combos never reads as an edit
// (the seeding guard), so a rebuild publishes nothing.
type BindSourcePanel struct {
	*core.BaseWidget

	env BindEnv
	ds  *models.Dataset

	pickerHost *inputs.Container
	// picker is the host's source picker currently stamped into the picker
	// slot: nil empties the slot. pickerSrc is the stamped slot source behind
	// it — one row for the current picker, none when empty — so SetPicker
	// owns no composition.
	picker      core.Widget
	pickerSrc   *pickerRowsSource
	aggSection  *inputs.Container
	aggFunc     *inputs.ComboBox
	aggColumn   *inputs.ComboBox
	aggFormat   *inputs.ComboBox
	aggDecimals *inputs.ComboBox

	// lockedTable / lockedHint is the Notifications target's locked table
	// card: the feed reads one known table, so the card names it (greyed
	// out — notices are addressed by the server) instead of offering a
	// table picker. Hidden for every other target.
	lockedTable *inputs.Label
	lockedHint  *inputs.Label

	// aggregate turns the value sink's aggregate section on.
	aggregate bool
	seeding   bool

	// newTableBtn is the Source step's "New server table" action, declared in
	// Build inside the picker slot and pinned last through SetTrailing — and
	// hidden otherwise, so the step never offers what the server would
	// refuse.
	newTableBtn *inputs.Button

	changed         core.Publisher[BindChange]
	newTableChanged core.Publisher[struct{}]
}

// NewBindSourcePanel builds the panel over env. Not nullary: a panel needs the
// host's services, so it is mounted by the binding dialog rather than dropped
// from the palette.
func NewBindSourcePanel(env BindEnv) *BindSourcePanel {
	p := &BindSourcePanel{BaseWidget: core.NewBaseWidget("bind-source-panel"), env: env}
	p.Build()
	p.pickerHost, _ = core.FindByID(p, "SourcePickerHost").(*inputs.Container)
	p.newTableBtn, _ = core.FindByID(p, "NewServerTable").(*inputs.Button)
	if p.newTableBtn != nil {
		p.newTableBtn.SetVisible(false)
		p.newTableBtn.SubscribeClicked(func() { p.newTableChanged.Publish(struct{}{}) })
	}
	if p.pickerHost != nil {
		if p.newTableBtn != nil {
			p.pickerHost.SetTrailing(p.newTableBtn)
		}
		if p.pickerSrc == nil {
			p.pickerSrc = &pickerRowsSource{}
			p.pickerHost.SetSource(p.pickerSrc, p.pickerItem)
		}
	}
	p.lockedTable, _ = core.FindByID(p, "LockedTable").(*inputs.Label)
	p.lockedHint, _ = core.FindByID(p, "LockedHint").(*inputs.Label)
	p.aggSection, _ = core.FindByID(p, "AggSection").(*inputs.Container)
	p.aggFunc, _ = core.FindByID(p, "AggFunc").(*inputs.ComboBox)
	p.aggColumn, _ = core.FindByID(p, "AggColumn").(*inputs.ComboBox)
	p.aggFormat, _ = core.FindByID(p, "AggFormat").(*inputs.ComboBox)
	p.aggDecimals, _ = core.FindByID(p, "AggDecimals").(*inputs.ComboBox)
	if p.aggFunc != nil {
		p.aggFunc.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
			if !p.seeding {
				p.ApplyAggFunc(ev.Index)
			}
		})
	}
	if p.aggColumn != nil {
		p.aggColumn.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
			if !p.seeding {
				p.ApplyAggColumn(ev.Value)
			}
		})
	}
	if p.aggSection != nil {
		p.aggSection.SetVisible(false)
	}
	p.SetLockedTable("", "")
	return p
}

// SetNewTableVisible shows the "New server table" action under the picker.
// Hidden by default and for every host with no alterable fragment.
func (p *BindSourcePanel) SetNewTableVisible(visible bool) {
	if p.newTableBtn == nil {
		return
	}
	p.newTableBtn.SetVisible(visible)
}

// SubscribeNewTable registers fn for the "New server table" action;
// returns an unsubscribe.
func (p *BindSourcePanel) SubscribeNewTable(fn func()) func() {
	return p.newTableChanged.Subscribe(func(struct{}) { fn() })
}

// SubscribeChanged registers fn for every edit; returns an unsubscribe.
func (p *BindSourcePanel) SubscribeChanged(fn func(BindChange)) func() {
	return p.changed.Subscribe(fn)
}

// SetLockedTable shows the locked table card for a single-table target
// (the Notifications feed): the card names the table with the explanation
// of why there is no picker. An empty table hides the card again — every
// other target picks its table through the shared picker.
func (p *BindSourcePanel) SetLockedTable(table, explanation string) {
	setVisible(p.lockedTable, table != "")
	setVisible(p.lockedHint, table != "")
	if table != "" {
		setLabel(p.lockedTable, table)
		setLabel(p.lockedHint, explanation)
	}
}

// LockedTableVisible reports whether the locked table card shows — the
// seam the shell and the tests assert.
func (p *BindSourcePanel) LockedTableVisible() bool {
	return p.lockedTable != nil && p.lockedTable.IsVisible()
}

// SetPicker mounts the host's source picker into the picker slot, replacing
// any previous one. Nil empties the slot. The slot is stamped: the source
// holds one row for the current picker (none when empty) and the binding
// stamps it ahead of the trailing "New server table" action, so this owns
// no composition.
func (p *BindSourcePanel) SetPicker(picker core.Widget) {
	if p.pickerHost == nil {
		return
	}
	if p.pickerSrc == nil {
		p.pickerSrc = &pickerRowsSource{}
		p.pickerHost.SetSource(p.pickerSrc, p.pickerItem)
	}
	p.picker = picker
	p.pickerSrc.Reseed(picker != nil)
}

// pickerItem is the picker-slot item template: the single stamped instance
// is the host's current picker widget itself, so stamping mounts it without
// hand composition.
func (p *BindSourcePanel) pickerItem() (core.Widget, func(data.Row)) {
	w := p.picker
	if w == nil {
		return nil, nil
	}
	return w, func(data.Row) {}
}

// pickerRowItem is one stamped picker-slot row: the current host picker,
// tracked by a stable per-reseed key.
type pickerRowItem struct {
	key data.Key
}

// pickerRowsSource is the synchronous in-memory source behind the stamped
// picker slot: empty or the single current picker. Every SetPicker reseeds
// it wholesale and publishes Reload, so the binding stamps exactly the
// current picker with no pump.
type pickerRowsSource struct {
	items   []pickerRowItem
	changes core.Publisher[data.Change[data.Row]]
	seq     int
}

// Changes is the broadcast point the binding subscribes to.
func (s *pickerRowsSource) Changes() *core.Publisher[data.Change[data.Row]] {
	return &s.changes
}

// Page windows the single picker row and invokes done synchronously, so a
// bound slot populates during layout. Total is 0 or 1.
func (s *pickerRowsSource) Page(_ data.Key, offset, limit int, done func(data.Page[data.Row], error)) {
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
		rows = append(rows, data.Row{Key: it.key, Label: "picker"})
	}
	done(data.Page[data.Row]{Items: rows, Total: total}, nil)
}

// Reseed replaces the slot around present (one row) or absent (no rows) and
// reloads the binding.
func (s *pickerRowsSource) Reseed(present bool) {
	s.seq++
	s.items = s.items[:0]
	if present {
		s.items = append(s.items, pickerRowItem{key: data.Key("picker")})
	}
	s.changes.Publish(data.Change[data.Row]{Kind: data.ChangeReload})
}

// AggColumn is the sum/avg column picker, for hosts that assert its
// visibility.
func (p *BindSourcePanel) AggColumn() *inputs.ComboBox { return p.aggColumn }

// SetAggregate turns the value sink's aggregate section on or off; it takes
// effect on the next SetDataset (the shell sets both on every rebuild).
func (p *BindSourcePanel) SetAggregate(on bool) { p.aggregate = on }

// SetDataset rebuilds the panel from ds.
func (p *BindSourcePanel) SetDataset(ds *models.Dataset) {
	p.ds = ds
	p.rebuildAggregate(ds)
}

// ApplyAggFunc maps an aggregate-function pick (Count / Sum / Average, the
// AggFunc option order) onto the dataset. Count reduces rows, not a column,
// so it clears any previous column pick.
func (p *BindSourcePanel) ApplyAggFunc(idx int) {
	ds := p.env.dataset(p.ds)
	if ds == nil || idx < 0 {
		return
	}
	if ds.Aggregate == nil {
		ds.Aggregate = &models.Aggregate{}
	}
	ds.Aggregate.Func = aggFuncAt(idx)
	if ds.Aggregate.Func == models.AggCount {
		ds.Aggregate.Column = ""
	}
	p.changed.Publish(BindChange{Structural: true})
}

// ApplyAggColumn stores the sum/avg reduce column.
func (p *BindSourcePanel) ApplyAggColumn(column string) {
	ds := p.env.dataset(p.ds)
	if ds == nil || ds.Aggregate == nil || column == "" {
		return
	}
	ds.Aggregate.Column = column
	p.changed.Publish(BindChange{Structural: true})
}

// ApplyAggFormat maps the value sink's format pick (None, Number,
// Currency (USD), Percent, Percent of 1 (×100), the AggFormat option order)
// onto the dataset. None — and a cleared combo — clears the format, the
// decimals and the percent source; other formats keep the decimals.
func (p *BindSourcePanel) ApplyAggFormat(idx int) {
	ds := p.env.dataset(p.ds)
	if ds == nil {
		return
	}
	if ds.Aggregate == nil {
		ds.Aggregate = &models.Aggregate{}
	}
	switch idx {
	case 1:
		ds.Aggregate.Format = "number"
		ds.Aggregate.FromFraction = false
	case 2:
		ds.Aggregate.Format = "currency"
		ds.Aggregate.FromFraction = false
	case 3:
		ds.Aggregate.Format = "percent"
		ds.Aggregate.FromFraction = false
	case 4:
		ds.Aggregate.Format = "percent"
		ds.Aggregate.FromFraction = true
	default:
		ds.Aggregate.Format = ""
		ds.Aggregate.Decimals = 0
		ds.Aggregate.FromFraction = false
	}
	if p.aggDecimals != nil {
		p.aggDecimals.SetVisible(ds.Aggregate.Format != "")
	}
	p.changed.Publish(BindChange{Structural: true})
}

// ApplyAggDecimals stores the value sink's number of fraction digits.
func (p *BindSourcePanel) ApplyAggDecimals(idx int) {
	ds := p.env.dataset(p.ds)
	if ds == nil || idx < 0 {
		return
	}
	if ds.Aggregate == nil {
		ds.Aggregate = &models.Aggregate{}
	}
	ds.Aggregate.Decimals = idx
	p.changed.Publish(BindChange{Structural: true})
}

// onAggFormatChanged is the wire handler for the AggFormat combo.
func (p *BindSourcePanel) onAggFormatChanged(ev inputs.ComboChangeEvent) {
	if !p.seeding {
		p.ApplyAggFormat(ev.Index)
	}
}

// onAggDecimalsChanged is the wire handler for the AggDecimals combo.
func (p *BindSourcePanel) onAggDecimalsChanged(ev inputs.ComboChangeEvent) {
	if !p.seeding {
		p.ApplyAggDecimals(ev.Index)
	}
}

// rebuildAggregate fills the aggregate section: hidden for every target but a
// value sink, and until a table is picked.
func (p *BindSourcePanel) rebuildAggregate(ds *models.Dataset) {
	if p.aggSection == nil {
		return
	}
	show := p.aggregate && ds != nil && ds.Op != nil
	p.aggSection.SetVisible(show)
	if !show {
		return
	}
	if ds.Aggregate == nil {
		ds.Aggregate = &models.Aggregate{Func: models.AggCount}
	}
	p.seeding = true
	defer func() { p.seeding = false }()
	if p.aggFunc != nil {
		p.aggFunc.Selected = aggFuncIndexOf(ds.Aggregate)
	}
	if p.aggColumn != nil {
		// Column applies to sum/avg only — count reduces rows, so the picker
		// would be a dead control there.
		isCount := ds.Aggregate.Func == "" || ds.Aggregate.Func == models.AggCount
		p.aggColumn.SetVisible(!isCount)
		opts := p.env.columns(p.env.table())
		if c := ds.Aggregate.Column; c != "" && indexOf(opts, c) < 0 {
			opts = append([]string{c}, opts...) // keep a stale/hand-edited column visible
		}
		p.aggColumn.SetOptions(opts)
		p.aggColumn.Selected = indexOf(opts, ds.Aggregate.Column)
	}
	if p.aggFormat != nil {
		p.aggFormat.Selected = aggFormatIndexOf(ds.Aggregate)
	}
	if p.aggDecimals != nil {
		p.aggDecimals.SetVisible(ds.Aggregate.Format != "")
		dec := ds.Aggregate.Decimals
		if dec < 0 || dec > 4 {
			dec = 0
		}
		p.aggDecimals.Selected = dec
	}
}

// aggFuncIndexOf / aggFuncAt map the AggFunc combo (Count / Sum / Average, as
// authored in bind_source_panel.glimmer.go) to the model's AggregateFunc.
func aggFuncIndexOf(a *models.Aggregate) int {
	if a == nil {
		return 0
	}
	switch a.Func {
	case models.AggSum:
		return 1
	case models.AggAvg:
		return 2
	}
	return 0
}

func aggFuncAt(i int) models.AggregateFunc {
	switch i {
	case 1:
		return models.AggSum
	case 2:
		return models.AggAvg
	}
	return models.AggCount
}

// aggFormatIndexOf maps the model's number format onto the AggFormat combo
// (None / Number / Currency (USD) / Percent / Percent of 1, as authored in
// bind_source_panel.glimmer.go).
func aggFormatIndexOf(a *models.Aggregate) int {
	if a == nil {
		return 0
	}
	switch a.Format {
	case "number":
		return 1
	case "currency":
		return 2
	case "percent":
		if a.FromFraction {
			return 4
		}
		return 3
	}
	return 0
}
