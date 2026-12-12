package cards

import (
	"fmt"
	"sort"
	"strings"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/models"
	"example.com/garnish/app/server/gqlsource"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/predicate"
)

// FilterOptions is the per-target Filter step configuration: the shared
// clause rows serve every dataset-bound target, and a target with its own
// questions opts into them here.
type FilterOptions struct {
	// Audience shows the Notifications target's audience card (who the
	// notices are for, on top of ordinary conditions): a scope radio plus
	// Hide-dismissed and Unread-only switches.
	Audience bool
}

// The Notifications audience vocabulary: the feed reads one known table, so
// its Filter speaks scope (who the notices are for) on top of ordinary
// conditions. Audience clauses are ordinary ds.Filter entries keyed by
// these fields — the reopened dialog recognises its own clauses and
// re-checks the cards instead of duplicating them.
const (
	// NotificationsScopeField is the clause field the audience radio
	// authors: absent (all notices) or one of server / group / user.
	NotificationsScopeField = "scope"
	// NotificationsDismissedField is the clause field the Hide-dismissed
	// switch authors: dismissed_at is null while hiding.
	NotificationsDismissedField = "dismissed_at"
	// NotificationsReadField is the clause field the Unread-only switch
	// authors: read_at is null while filtering to unread.
	NotificationsReadField = "read_at"
)

// NotificationsNullOp is the null-test operator the audience switches
// author. A FilterOp is a plain string, so this needs no model change — it
// persists as a quoted op and round-trips through the datasetio quoted-op
// form.
func NotificationsNullOp() models.FilterOp { return models.FilterOp("_is_null") }

// NotificationsNullClause is the is-null clause the audience switches
// author (Hide dismissed, Unread only).
func NotificationsNullClause() models.Ref {
	return models.Ref{Kind: models.RefKindConstant, Source: "true", Op: NotificationsNullOp()}
}

// IsNotificationsNullClause reports whether ref is an audience null clause
// (a constant is-null test), the shape the switches recognise on reopen.
func IsNotificationsNullClause(ref models.Ref) bool {
	return ref.Kind == models.RefKindConstant && ref.Op == NotificationsNullOp()
}

// IsNotificationsAudienceField reports whether field is authored through the
// audience card rather than the clause rows.
func IsNotificationsAudienceField(field string) bool {
	switch field {
	case NotificationsScopeField, NotificationsDismissedField, NotificationsReadField:
		return true
	}
	return false
}

// audienceScopeValue maps an audience radio index to its scope clause value
// ("" reads as no clause — all notices).
func audienceScopeValue(idx int) string {
	switch idx {
	case 1:
		return "server"
	case 2:
		return "group"
	case 3:
		return "user"
	}
	return ""
}

// audienceScopeIndex maps a scope clause value back to its radio index.
func audienceScopeIndex(value string) int {
	switch value {
	case "server":
		return 1
	case "group":
		return 2
	case "user":
		return 3
	}
	return 0
}

// audienceScopeOf reads the radio index ds.Filter's scope clause selects:
// absent (or a default-equality constant the radio doesn't name) reads as
// All, and a non-audience clause reads as custom (-1) so the card never
// claims a clause it didn't author.
func audienceScopeOf(filter map[string]models.Ref) int {
	ref, ok := filter[NotificationsScopeField]
	if !ok {
		return 0
	}
	if ref.Kind == models.RefKindConstant && (ref.Op == "" || ref.Op == models.OpEq) {
		return audienceScopeIndex(ref.Source)
	}
	return -1
}

// BindFilterPanel is the Filter step body every dataset-bound target shares:
// the conditions that decide which rows the target shows, the Add condition
// affordance, and the live match count.
//
// The clause rows themselves (field · comparison · operand, with the enum and
// relation value pickers) are the designer's clause editor, which lives with
// the pages; the shell stamps them into ClausesHost and collects them back.
// The panel owns everything around them that is a plain dataset edit: adding
// a clause on the first unfiltered field, and the "N rows match" count.
//
// Compared with the copies it replaces (rows, board, graph, diagram wizards):
// all four authored ds.Filter through the same clause rows; they differed only
// in the prompt text, the clause-id prefix, whether widget/context operands
// were offered (rows only — graph and diagram refresh from a snapshot with no
// channel for dynamic operands, so they offer constants only), and the field
// vocabulary of a function source (the board/graph/diagram copies offered a
// keyless declared column by its name; the rows copy omits it, since a clause
// matches Record[Field] and a keyless field can never match — the union keeps
// the rows rule). Prompt and operand set are per-target settings on the
// shell; the clause-id prefix is dropped — one dialog, one prefix.
//
// A chart's Filter is a slice of a series, not a row filter: SetSlice swaps
// the clause section for a rule editor over the series spec's filter
// predicate, with an empty-selection policy for widget-driven conditions.
// That mode is the chart wizard's Filter step, folded in whole.
//
// **invariant:** the count label is visible only while a fetched count is
// showing; with no server, no query, or a failed fetch it hides (no dead
// affordance); the count applies resolved Derived clauses only and the
// exclusion note hides with the count.
// **invariant:** AddClause authors at most one clause per field — it picks the
// first field the filter does not constrain yet, and does nothing when every
// field is taken or there is no dataset.
// **invariant:** exactly one section shows — the clause rows, or the slice
// editor — and the slice editor's mirror of the stored predicate never reads
// as an edit (the rebuilding guard), so a rebuild or an option arrival
// publishes nothing.
type BindFilterPanel struct {
	*core.BaseWidget

	env BindEnv
	ds  *models.Dataset

	prompt         *inputs.Label
	clausesHost    *inputs.Container
	clausesCaption *inputs.Label
	addBtn         *inputs.Button
	count          *inputs.Label

	// fields is the clause vocabulary the shell set: the source's filterable
	// field names.
	fields []string

	// countSrc is the in-flight match count; Poll drains it.
	countSrc *gqlsource.AggregateSource

	// states is the design-time workflow-state lookup the count resolves
	// Derived clauses through; the same union scope the tickets page uses.
	states StateIDLookup

	// Slice mode (a chart's Filter): the rule editor over the series spec's
	// filter, the empty-selection policy, and the help line.
	slice        bool
	sliceHost    *inputs.Container
	emptyRow     *inputs.Container
	emptyCombo   *inputs.ComboBox
	sliceHelp    *inputs.Label
	sliceEd      *inputs.RuleEditor
	sliceSchema  predicate.Schema
	sliceTable   string
	optSrc       predicate.OptionSource
	valueRefsKey string
	rebuilding   bool

	// Audience mode (a notification feed's Filter): the audience card the
	// target opts into — a scope radio plus Hide-dismissed and Unread-only
	// switches authoring ordinary ds.Filter clauses the reopened dialog
	// recognises. Hidden for every other target.
	audienceOpts  FilterOptions
	audienceCard  *inputs.Container
	audienceRadio *inputs.RadioButton
	hideDismissed *inputs.ButtonGroup
	unreadOnly    *inputs.ButtonGroup
	audienceHelp  *inputs.Label
	// audienceSeeding guards the mirror: rebuilding the card from the
	// dataset never reads as an edit, so a reopen publishes nothing.
	audienceSeeding bool

	changed core.Publisher[BindChange]
}

// NewBindFilterPanel builds the panel over env. Not nullary: a panel needs the
// host's services, so it is mounted by the binding dialog rather than dropped
// from the palette.
func NewBindFilterPanel(env BindEnv) *BindFilterPanel {
	p := &BindFilterPanel{BaseWidget: core.NewBaseWidget("bind-filter-panel"), env: env}
	p.Build()
	p.prompt, _ = core.FindByID(p, "FilterPrompt").(*inputs.Label)
	p.clausesHost, _ = core.FindByID(p, "ClausesHost").(*inputs.Container)
	p.clausesCaption, _ = core.FindByID(p, "ClausesCaption").(*inputs.Label)
	p.addBtn, _ = core.FindByID(p, "AddCond").(*inputs.Button)
	p.count, _ = core.FindByID(p, "FilterCount").(*inputs.Label)
	if p.addBtn != nil {
		p.addBtn.SubscribeClicked(p.AddClause)
	}
	p.sliceHost, _ = core.FindByID(p, "SeriesFilterHost").(*inputs.Container)
	// The slice editor is declared in the designed file (Full density for
	// the group adder, like the code-built one it replaces); the wiring
	// finds it here and subscribes, like every other designed control.
	p.sliceEd, _ = core.FindByID(p, "SeriesFilterEd").(*inputs.RuleEditor)
	if p.sliceEd != nil {
		// Full density for the group adder: nested All/Any/None groups
		// lower and emit recursively, so the step offers what the model
		// supports. Set here rather than in the designed file: the
		// designer reads a RuleEditor density back as its Full variant,
		// whose re-emit styles descendants but leaves Panel density, so
		// the declaration stays Panel and the wiring pins Full.
		p.sliceEd.SetVariant(inputs.RuleFull)
		p.sliceEd.SubscribeChanged(func(n predicate.Node) {
			if !p.rebuilding {
				p.ApplySlice(n)
			}
		})
	}
	p.emptyRow, _ = core.FindByID(p, "SeriesEmptyRow").(*inputs.Container)
	p.emptyCombo, _ = core.FindByID(p, "SeriesEmpty").(*inputs.ComboBox)
	p.sliceHelp, _ = core.FindByID(p, "SeriesFilterHelp").(*inputs.Label)
	if p.emptyCombo != nil {
		p.emptyCombo.SetOptions(choiceLabels(seriesEmptyPolicies()))
		p.emptyCombo.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
			if !p.rebuilding {
				p.ApplyEmptyPolicy(valueAt(seriesEmptyPolicies(), ev.Index))
			}
		})
	}
	p.audienceCard, _ = core.FindByID(p, "AudienceCard").(*inputs.Container)
	p.audienceRadio, _ = core.FindByID(p, "AudienceRadio").(*inputs.RadioButton)
	// The audience switches are declared in the designed file (a Switch
	// ButtonGroup pair under each host caption); the wiring finds them
	// here and subscribes, like every other designed control.
	p.hideDismissed, _ = core.FindByID(p, "HideDismissed").(*inputs.ButtonGroup)
	p.unreadOnly, _ = core.FindByID(p, "UnreadOnly").(*inputs.ButtonGroup)
	p.audienceHelp, _ = core.FindByID(p, "AudienceHelp").(*inputs.Label)
	if p.audienceRadio != nil {
		p.audienceRadio.SubscribeChanged(func(ev inputs.RadioChangeEvent) {
			if !p.audienceSeeding && ev.Index >= 0 {
				p.ApplyAudience(ev.Index)
			}
		})
	}
	if p.hideDismissed != nil {
		p.hideDismissed.SubscribeChanged(func(idx int) {
			if !p.audienceSeeding {
				p.ApplyHideDismissed(idx == 1)
			}
		})
	}
	if p.unreadOnly != nil {
		p.unreadOnly.SubscribeChanged(func(idx int) {
			if !p.audienceSeeding {
				p.ApplyUnreadOnly(idx == 1)
			}
		})
	}
	p.SetOptions(FilterOptions{})
	p.SetSlice(false)
	return p
}

// SubscribeChanged registers fn for every edit; returns an unsubscribe.
func (p *BindFilterPanel) SubscribeChanged(fn func(BindChange)) func() {
	return p.changed.Subscribe(fn)
}

// SetPrompt words the step's question for the target ("Which cards show?").
func (p *BindFilterPanel) SetPrompt(text string) { setLabel(p.prompt, text) }

// ClausesHost is the container the shell stamps clause rows into.
func (p *BindFilterPanel) ClausesHost() *inputs.Container { return p.clausesHost }

// ClausesCaption is the caption shown instead of clause rows when there is nothing to filter.
func (p *BindFilterPanel) ClausesCaption() *inputs.Label { return p.clausesCaption }

// AddButton is the Add condition affordance; the shell hides it while there is
// nothing to filter on.
func (p *BindFilterPanel) AddButton() *inputs.Button { return p.addBtn }

// CountLabel is the "N rows match" caption.
func (p *BindFilterPanel) CountLabel() *inputs.Label { return p.count }

// SetFields sets the clause vocabulary: the source's filterable field names.
func (p *BindFilterPanel) SetFields(fields []string) { p.fields = fields }

// SetStateLookup installs the workflow-state lookup the match count
// resolves Derived clauses through — the test seam.
func (p *BindFilterPanel) SetStateLookup(l StateIDLookup) { p.states = l }

// SetDataset records ds for the panel's own edits; the clause rows are
// restamped by the shell. In slice mode it mirrors the series filter onto the
// slice editor; in audience mode it mirrors the audience clauses onto the
// audience card.
func (p *BindFilterPanel) SetDataset(ds *models.Dataset) {
	p.ds = ds
	if p.slice {
		p.rebuildSlice(ds)
	}
	if p.audienceOpts.Audience {
		p.mirrorAudience(ds)
	}
}

// SetOptions configures the Filter step for the target: the audience card
// shows only for the target that opts into it. Takes effect on the next
// SetDataset (the shell sets both on every rebuild).
func (p *BindFilterPanel) SetOptions(opts FilterOptions) {
	p.audienceOpts = opts
	if p.audienceCard != nil {
		p.audienceCard.SetVisible(opts.Audience)
	}
	if opts.Audience {
		p.mirrorAudience(p.env.dataset(p.ds))
	}
}

// AudienceVisible reports whether the audience card shows — the seam the
// shell and the tests assert.
func (p *BindFilterPanel) AudienceVisible() bool {
	return p.audienceOpts.Audience && p.audienceCard != nil && p.audienceCard.IsVisible()
}

// ApplyAudience authors the scope clause the radio names: All removes it,
// the rest pin scope to their value. An explicit pick — never a mirror.
func (p *BindFilterPanel) ApplyAudience(idx int) {
	ds := p.env.dataset(p.ds)
	if ds == nil || idx < 0 || idx > 3 {
		return
	}
	if ds.Filter == nil {
		ds.Filter = map[string]models.Ref{}
	}
	if value := audienceScopeValue(idx); value == "" {
		delete(ds.Filter, NotificationsScopeField)
	} else {
		ds.Filter[NotificationsScopeField] = models.RefConstant(value)
	}
	p.changed.Publish(BindChange{Structural: true})
}

// ApplyHideDismissed toggles the dismissed_at is-null clause: on hides rows
// the recipient dismissed, off shows everything addressed to them.
func (p *BindFilterPanel) ApplyHideDismissed(on bool) {
	ds := p.env.dataset(p.ds)
	if ds == nil {
		return
	}
	if ds.Filter == nil {
		ds.Filter = map[string]models.Ref{}
	}
	if on {
		ds.Filter[NotificationsDismissedField] = NotificationsNullClause()
	} else {
		delete(ds.Filter, NotificationsDismissedField)
	}
	p.changed.Publish(BindChange{Structural: true})
}

// ApplyUnreadOnly toggles the read_at is-null clause: on keeps unread rows.
func (p *BindFilterPanel) ApplyUnreadOnly(on bool) {
	ds := p.env.dataset(p.ds)
	if ds == nil {
		return
	}
	if ds.Filter == nil {
		ds.Filter = map[string]models.Ref{}
	}
	if on {
		ds.Filter[NotificationsReadField] = NotificationsNullClause()
	} else {
		delete(ds.Filter, NotificationsReadField)
	}
	p.changed.Publish(BindChange{Structural: true})
}

// mirrorAudience reflects the dataset's audience clauses onto the card: a
// reopened dialog re-checks its own clauses instead of duplicating them. A
// custom clause the card didn't author reads as the neutral pick (All /
// off) and is left for the clause rows — the mirror never rewrites it.
func (p *BindFilterPanel) mirrorAudience(ds *models.Dataset) {
	p.audienceSeeding = true
	defer func() { p.audienceSeeding = false }()
	var filter map[string]models.Ref
	if ds != nil {
		filter = ds.Filter
	}
	if idx := audienceScopeOf(filter); idx >= 0 {
		setRadioIndex(p.audienceRadio, idx)
	} else {
		setRadioIndex(p.audienceRadio, 0)
	}
	setSwitchOn(p.hideDismissed, IsNotificationsNullClause(filter[NotificationsDismissedField]))
	setSwitchOn(p.unreadOnly, IsNotificationsNullClause(filter[NotificationsReadField]))
}

// setRadioIndex selects the radio's index without publishing: the mirror,
// not a person.
func setRadioIndex(r *inputs.RadioButton, idx int) {
	if r == nil || idx < 0 || idx >= len(r.Options) {
		return
	}
	r.SelectedIndex = idx
	r.Selected = map[int]bool{idx: true}
	r.Repaint()
}

// setSwitchOn flips a switch-group switch without publishing: the mirror,
// not a person.
func setSwitchOn(sw *inputs.ButtonGroup, on bool) {
	if sw == nil {
		return
	}
	sw.SetSwitchOn(on)
}

// SetSlice switches between the clause section (rows, boards, graphs,
// diagrams) and the slice editor (a chart's series).
func (p *BindFilterPanel) SetSlice(on bool) {
	p.slice = on
	if p.clausesHost != nil {
		p.clausesHost.SetVisible(!on)
	}
	if p.addBtn != nil {
		p.addBtn.SetVisible(!on)
	}
	if on {
		p.SetCount(-1)
	}
	if p.sliceHost != nil {
		p.sliceHost.SetVisible(on)
	}
	if p.emptyRow != nil && !on {
		p.emptyRow.SetVisible(false)
	}
	if p.sliceHelp != nil {
		p.sliceHelp.SetVisible(on)
	}
}

// AddClause appends a constant clause on the first unfiltered field.
func (p *BindFilterPanel) AddClause() {
	ds := p.env.dataset(p.ds)
	if ds == nil {
		return
	}
	field, ok := firstFreeField(p.fields, ds.Filter)
	if !ok {
		return
	}
	if ds.Filter == nil {
		ds.Filter = map[string]models.Ref{}
	}
	ds.Filter[field] = models.RefConstant("")
	p.changed.Publish(BindChange{Structural: true})
}

// RefreshCount fetches the live match count when a server is configured; the
// label hides otherwise (no dead affordance). The count applies the
// dataset's resolved Derived clauses; unresolved page-set clauses are
// excluded and noted in the caption.
func (p *BindFilterPanel) RefreshCount() {
	ds := p.env.dataset(p.ds)
	cfg := appsettings.Load()
	if ds == nil || cfg.ServerURL == "" || cfg.DataToken() == "" {
		p.SetCount(-1)
		return
	}
	lq, ok := ds.Op.(interface{ QueryField() string })
	if !ok {
		p.SetCount(-1)
		return
	}
	if p.states == nil {
		p.states = gqlsource.NewWorkflowStateIDsForKinds(cfg.ServerURL, cfg.DataToken(), nil, nil)
	}
	lit, excluded, skip := DerivedCountFilter(ds.Filter, p.states)
	if skip {
		p.SetCount(-1)
		return
	}
	src := gqlsource.NewAggregateSource(gqlsource.AggregateConfig{
		Endpoint: cfg.ServerURL,
		APIKey:   cfg.DataToken(),
		Query:    lq.QueryField() + "Aggregate",
		Func:     gqlsource.AggCount,
		Filter:   lit,
	})
	p.countSrc = src
	src.Fetch(func(n float64, err error) {
		p.countSrc = nil
		if err != nil {
			p.SetCount(-1)
			return
		}
		p.SetCountWithNote(int(n), excluded)
	})
}

// SetCount shows "n rows match", or hides the caption for n < 0. In slice
// mode it always hides: a series slice has no row count to show.
func (p *BindFilterPanel) SetCount(n int) {
	p.SetCountWithNote(n, 0)
}

// SetCountWithNote shows the match count with the exclusion note for the
// page-set clauses the count could not resolve; n < 0 hides the caption,
// and slice mode always hides it: a series slice has no row count to show.
func (p *BindFilterPanel) SetCountWithNote(n, excluded int) {
	if p.count == nil {
		return
	}
	if n < 0 || p.slice {
		p.count.SetVisible(false)
		return
	}
	p.count.SetVisible(true)
	p.count.SetText(countCaption(n, excluded))
}

// Poll drains the in-flight match count, and arrived slice option lists into
// the slice editor; when the state lookup's background fetch lands it
// refreshes the count so the newly resolved ids apply. A SyncOptions that
// changes nothing is a no-op, and an arrival upgrades the picker, never the
// predicate — Poll publishes nothing.
func (p *BindFilterPanel) Poll() {
	if p.states != nil && p.states.Drain() {
		p.RefreshCount()
	}
	if p.countSrc != nil {
		p.countSrc.Poll()
	}
	if p.optSrc != nil && p.sliceEd != nil && len(p.optSrc.Poll()) > 0 {
		p.sliceEd.SyncOptions()
	}
}

// ---- Slice mode (a chart's Filter) ----------------------------------------

// seriesEmptyPolicies are the empty-selection behaviours a driven condition
// offers, result-phrased: draw the whole series (drop the leaf) or nothing
// (suppress the query).
func seriesEmptyPolicies() []namedChoice {
	return []namedChoice{
		{"Draw whole series", "drop"},
		{"Draw nothing", "skip"},
	}
}

func (p *BindFilterPanel) vocabulary() SliceVocabulary {
	if p.env.Slice == nil {
		return SliceVocabulary{}
	}
	return p.env.Slice()
}

func (p *BindFilterPanel) seriesSpec() *models.SeriesSpec {
	if ds := p.env.dataset(p.ds); ds != nil {
		return ds.Series
	}
	return nil
}

// SliceEditor is the slice rule editor, nil until a series spec exists.
func (p *BindFilterPanel) SliceEditor() *inputs.RuleEditor {
	if p.seriesSpec() == nil {
		return nil
	}
	return p.sliceEd
}

// SetSliceOptionSource points the slice editor at a value-list source — the
// test seam for the background distinct-value fetch.
func (p *BindFilterPanel) SetSliceOptionSource(src predicate.OptionSource) {
	p.optSrc = src
	if p.sliceEd != nil {
		p.sliceEd.SetOptionSource(src)
	}
}

// ApplySlice stores the rule editor's tree as the series filter. A tree
// naming no field clears the filter — a half-written predicate would
// otherwise draw an empty chart that reads as missing data. Driven leaves
// take the step's current empty policy.
func (p *BindFilterPanel) ApplySlice(n predicate.Node) {
	spec := p.seriesSpec()
	if spec == nil {
		return
	}
	n = predicate.Normalize(n)
	if sliceEmpty(n) {
		spec.Filter = ""
	} else {
		spec.Filter = models.InjectSeriesEmptyPolicy(n, models.SeriesEmptyPolicy(spec.Filter)).Canonical()
	}
	p.changed.Publish(BindChange{Structural: true})
}

// ApplyEmptyPolicy rewrites every driven leaf's empty behaviour — what the
// chart draws while a driving widget reads empty. Constant leaves are
// untouched.
func (p *BindFilterPanel) ApplyEmptyPolicy(policy string) {
	spec := p.seriesSpec()
	if spec == nil || strings.TrimSpace(spec.Filter) == "" {
		return
	}
	if next := models.SetSeriesEmptyPolicy(spec.Filter, policy); next != spec.Filter {
		spec.Filter = next
		p.changed.Publish(BindChange{Structural: true})
	}
}

// sliceEmpty reports whether the tree names no field: a blank leaf, or groups
// holding only blank leaves. Fresh editor models always carry at least one
// leaf, so emptiness is about refs, not shape.
func sliceEmpty(n predicate.Node) bool {
	empty := true
	var walk func(e predicate.Node)
	walk = func(e predicate.Node) {
		switch e.Op {
		case predicate.OpAnd, predicate.OpOr:
			for _, a := range e.Args {
				walk(a)
			}
		case predicate.OpNot:
			if inner, ok := predicate.AsNone(e); ok {
				for _, a := range inner {
					walk(a)
				}
				return
			}
			if e.Arg != nil {
				walk(*e.Arg)
			} else {
				empty = false
			}
		default:
			if strings.TrimSpace(e.Ref) != "" {
				empty = false
			}
		}
	}
	walk(n)
	return empty
}

// sliceSeed decodes the stored filter for the editor: blank only when nothing
// decodes. Draft leaves decode leniently — a strict parse would fail on the
// blank leaf "+ condition" just added, and the mirror would then wipe the
// finished conditions to match.
func sliceSeed(filter string) predicate.Node {
	if strings.TrimSpace(filter) == "" {
		return predicate.Node{Op: predicate.OpEq}
	}
	if n, err := models.DecodeSeriesFilter(filter); err == nil {
		return n
	}
	return predicate.Node{Op: predicate.OpEq}
}

// sliceValueRefsKey names an offered value-source set, so the editor only
// relearns its sources when the canvas actually changed around it.
func sliceValueRefsKey(refs []inputs.ValueSource) string {
	parts := make([]string, len(refs))
	for i, r := range refs {
		parts[i] = r.Widget + "." + r.Field
		if strings.TrimSpace(r.Column) != "" {
			parts[i] += "." + r.Column
		}
	}
	sort.Strings(parts)
	return strings.Join(parts, "\x00")
}

// rebuildSlice mirrors the series filter onto the slice section.
func (p *BindFilterPanel) rebuildSlice(ds *models.Dataset) {
	p.rebuilding = true
	defer func() { p.rebuilding = false }()
	var spec *models.SeriesSpec
	if ds != nil {
		spec = ds.Series
	}
	has := spec != nil
	if p.sliceHost != nil {
		p.sliceHost.SetVisible(has)
		if has {
			p.ensureSliceEditor(spec)
		}
	}
	if !has {
		setLabel(p.sliceHelp, UnboundReason(p.env.table(), p.env.schema(p.env.table())))
		if p.emptyRow != nil {
			p.emptyRow.SetVisible(false)
		}
		return
	}
	if strings.TrimSpace(spec.Filter) != "" {
		summary := models.SummarizeSeriesFilter(spec.Filter, p.sliceSchema)
		if summary == "" {
			summary = "a slice"
		}
		setLabel(p.sliceHelp, fmt.Sprintf("Showing only %s. Clear the conditions to draw the whole series.", summary))
	} else {
		setLabel(p.sliceHelp, "The whole series draws. Add a condition to scope it to a slice.")
	}
	// The policy picker shows only while a driven leaf exists: with constants
	// only there is nothing to wait on, so no dead control.
	driven := len(models.SeriesWidgetRefs(spec.Filter)) > 0
	if p.emptyRow != nil {
		p.emptyRow.SetVisible(driven)
	}
	if driven {
		selectChoice(p.emptyCombo, seriesEmptyPolicies(), models.SeriesEmptyPolicy(spec.Filter))
	}
}

// ensureSliceEditor mirrors the stored filter onto the designed slice
// editor. The mirror is canonical-guarded so typing never rebuilds under
// the caret; schema and option source swap in place on a table change, so
// the editor (and its focus) survives everything but a rebind.
func (p *BindFilterPanel) ensureSliceEditor(spec *models.SeriesSpec) {
	if p.sliceEd == nil {
		return
	}
	table := p.env.table()
	vocab := p.vocabulary()
	if p.sliceTable != table {
		p.sliceTable = table
		p.sliceSchema = vocab.Schema
		p.sliceEd.SetSchema(vocab.Schema)
		p.attachSliceOptions(table, vocab.Distinct)
	}
	p.syncSliceValues(vocab.Values)
	if seed := sliceSeed(spec.Filter); p.sliceEd.Node().Canonical() != seed.Canonical() {
		p.sliceEd.SetNode(seed)
	}
}

// syncSliceValues relearns the editor's value sources when the offered set
// changed. SetValueSources rebuilds leaves, so it runs only on an actual set
// change — never under typing.
func (p *BindFilterPanel) syncSliceValues(refs []inputs.ValueSource) {
	if key := sliceValueRefsKey(refs); key != p.valueRefsKey {
		p.valueRefsKey = key
		p.sliceEd.SetValueSources(refs)
	}
}

// attachSliceOptions points the editor at the table's live value lists: the
// distinct values of its text columns, fetched in the background. Until they
// land the editor offers free text; failures, overflow, and an unreachable
// server keep it that way.
func (p *BindFilterPanel) attachSliceOptions(table string, cols []string) {
	cfg := appsettings.Load()
	if len(cols) == 0 || cfg.ServerURL == "" || cfg.DataToken() == "" {
		p.optSrc = nil
		p.sliceEd.SetOptionSource(nil)
		return
	}
	src := gqlsource.NewDistinctOptionSource(cfg.ServerURL, cfg.DataToken(), nil, table, cols)
	p.optSrc = src
	p.sliceEd.SetOptionSource(src)
	src.Start()
}

// firstFreeField returns the first field the filter does not constrain yet.
func firstFreeField(fields []string, filter map[string]models.Ref) (string, bool) {
	for _, f := range fields {
		if _, taken := filter[f]; !taken {
			return f, true
		}
	}
	return "", false
}

// Slicing reports whether the panel shows the series slice editor rather
// than the clause section.
func (p *BindFilterPanel) Slicing() bool { return p.slice }

// namedChoice is one value a slice picker offers: the label the person
// reads paired with the expression persisted for it. Free text would be
// more general and worse: "drop" and "skip" mean one thing each, and a
// picker that accepts anything else has to defend against the typos.
type namedChoice struct{ label, value string }

func choiceLabels(cs []namedChoice) []string {
	out := make([]string, len(cs))
	for i, c := range cs {
		out[i] = c.label
	}
	return out
}

func valueAt(choices []namedChoice, i int) string {
	if i < 0 || i >= len(choices) {
		return ""
	}
	return choices[i].value
}

func selectChoice(c *inputs.ComboBox, choices []namedChoice, value string) {
	if c == nil {
		return
	}
	for i, ch := range choices {
		if ch.value == value {
			c.SetValue(choices[i].label)
			return
		}
	}
	c.SetValue("")
}

// UnboundReason says why the steps after a chart's Source are empty: no
// table picked, no schema to propose from, or no time column to plot over.
func UnboundReason(table string, schema []BindColumn) string {
	if table == "" {
		return "Pick a table in the Source step first."
	}
	if len(schema) == 0 {
		return "This table's columns aren't available — the dialog needs the omni server's schema to propose a binding."
	}
	return "This table has no time column and no numeric column, so there is nothing to plot over time. Pick a table that records measurements against a timestamp."
}
