package gqlsource

import (
	"context"
	"log"
	"net/http"
	"sort"
	"strings"
	"sync"
)

// ColumnOptionKind classifies how a filterable column's option values are
// sourced. The generator picks the kind per column from the dataset binding +
// schema; the runtime ColumnOptions turns it into a cached option list.
type ColumnOptionKind int

const (
	// OptionsNone is a free-text column — no option list (the filter popup keeps
	// its plain text field). The zero value, so an absent spec means free text.
	OptionsNone ColumnOptionKind = iota
	// OptionsEnum lists a column's fixed schema values (value == label, no fetch).
	OptionsEnum
	// OptionsRelation lists a related table's rows for a foreign-key column:
	// Option.Value is the related id, Option.Label is its Field (e.g. "name").
	OptionsRelation
	// OptionsDistinct lists a plain column's distinct values (value == label),
	// fetched server-side via the capped GroupedBy query.
	OptionsDistinct
)

// ColumnOptionSpec describes where one column's filter options come from. The
// generator emits one per filterable column.
type ColumnOptionSpec struct {
	Kind       ColumnOptionKind
	EnumValues []string // OptionsEnum: the values verbatim
	Table      string   // OptionsRelation: the related table; OptionsDistinct: this table
	Field      string   // OptionsRelation: the label field; OptionsDistinct: the column
	// Fallback is a second label field for OptionsRelation, used per row when
	// Field is null or empty. A conventional display column is often nullable, so
	// without it a picker can come back as a list of blank rows.
	Fallback string
	// FilterField/FilterValue narrow an OptionsRelation list to the related rows
	// whose enum column equals a value — the people in a Users table that also
	// holds service accounts. Both empty offers every row. See ValueQuery.
	FilterField string
	FilterValue string
	// FKTable/FKField name the foreign-key column that references the related
	// rows (tickets.stateId) and switch an OptionsRelation column's filter to
	// label semantics: FilterOptions offers each distinct label once, drawn
	// only from the rows FKTable actually references, and a filter value is
	// a label standing for every related row carrying it (RelationIDs) — one
	// "done" covers each ticket kind's own done state. Both empty keeps the
	// id-valued options, so For (the in-cell editors' list) is unaffected.
	FKTable string
	FKField string
}

// byLabel reports whether the spec's filter values are labels (see FKTable).
func (s ColumnOptionSpec) byLabel() bool {
	return s.Kind == OptionsRelation && s.FKTable != "" && s.FKField != ""
}

// optionListCap is the most options a column lists before it's treated as "too
// many to enumerate". Fetches request Cap+1 so a full result of Cap+1 flags the
// overflow (then a future build switches that column to search-as-you-type).
const optionListCap = 200

// ColumnOptions warms and caches per-column filter values so a synchronous UI
// hook (Tree.Designer.ColumnFilterOptionsFor) can serve them. Enum options need
// no fetch; relation/distinct options are fetched once (capped) by Prefetch and
// cached. For never blocks. Safe for concurrent use.
//
// The generator constructs one per filterable Tree from the dataset's columns,
// installs For behind the column-filter hook, and runs PrefetchWhen in the
// background so the fetch starts when the table activates.
type ColumnOptions struct {
	endpoint string
	apiKey   string
	httpc    *http.Client
	cap      int
	specs    map[int]ColumnOptionSpec

	mu       sync.Mutex
	cache    map[int][]Option
	overflow map[int]bool
	// labelled holds, per label-keyed column (ColumnOptionSpec.byLabel), the
	// filter options (one per distinct referenced label) and the ids each
	// folded label stands for. Absent until Prefetch loads the column.
	labelled map[int]labelledOptions
}

// labelledOptions is one label-keyed column's filter view.
type labelledOptions struct {
	options []Option            // value == label, sorted, referenced labels only
	ids     map[string][]string // strings.ToLower(label) → every related id carrying it
}

// NewColumnOptions builds an option cache for the given per-column specs. httpc
// may be nil (a default client is used by the underlying fetches).
func NewColumnOptions(endpoint, apiKey string, httpc *http.Client, specs map[int]ColumnOptionSpec) *ColumnOptions {
	return &ColumnOptions{
		endpoint: endpoint,
		apiKey:   apiKey,
		httpc:    httpc,
		cap:      optionListCap,
		specs:    specs,
		cache:    map[int][]Option{},
		overflow: map[int]bool{},
		labelled: map[int]labelledOptions{},
	}
}

// FilterOptions returns col's options for the column-filter value picker:
// For's list, except on a label-keyed relation column (FKTable/FKField set),
// whose picker offers each referenced label once, value == label. nil until
// Prefetch has loaded such a column. Never blocks.
func (o *ColumnOptions) FilterOptions(col int) []Option {
	if spec, ok := o.specs[col]; ok && spec.byLabel() {
		o.mu.Lock()
		defer o.mu.Unlock()
		return o.labelled[col].options
	}
	return o.For(col)
}

// KeysByLabel reports whether filter values on foreign key fk are labels —
// fixed by the specs, so it answers the same before and after Prefetch.
func (o *ColumnOptions) KeysByLabel(fk string) bool {
	_, ok := o.labelColumn(fk)
	return ok
}

// RelationIDs returns the id of every related row labelled label on foreign
// key fk, compared case-insensitively like the in-memory matcher. ok is false
// while the column is unloaded, when its related rows overflowed the cap (the
// ids would be incomplete), or when no related row carries label.
func (o *ColumnOptions) RelationIDs(fk, label string) (ids []string, ok bool) {
	col, keyed := o.labelColumn(fk)
	if !keyed {
		return nil, false
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	lo, loaded := o.labelled[col]
	if !loaded || o.overflow[col] {
		return nil, false
	}
	ids = lo.ids[strings.ToLower(strings.TrimSpace(label))]
	return append([]string(nil), ids...), len(ids) > 0
}

// labelColumn finds the label-keyed column filtering on fk.
func (o *ColumnOptions) labelColumn(fk string) (int, bool) {
	for col, spec := range o.specs {
		if spec.byLabel() && spec.FKField == fk {
			return col, true
		}
	}
	return 0, false
}

// For returns col's cached filter options, or nil when the column has no option
// list (free text) or its options aren't warmed yet. Never blocks or fetches —
// call Prefetch first. Enum columns are filled on the first For without a fetch.
func (o *ColumnOptions) For(col int) []Option {
	o.mu.Lock()
	defer o.mu.Unlock()
	if opts, ok := o.cache[col]; ok {
		return opts
	}
	// Enum needs no network, so serve it even if Prefetch hasn't run.
	if spec, ok := o.specs[col]; ok && spec.Kind == OptionsEnum {
		opts := enumOptions(spec.EnumValues)
		o.cache[col] = opts
		return opts
	}
	return nil
}

// Overflow reports whether col had more than the cap distinct values (so its
// list is truncated and a search affordance is the better UX). False until
// Prefetch has loaded the column.
func (o *ColumnOptions) Overflow(col int) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.overflow[col]
}

// PrefetchWhen waits until ready closes, then runs Prefetch; it returns
// without fetching when ctx ends first. Run it in the background with the
// bound Source's Activated channel, so a table's options are fetched when its
// page first shows rather than when garnish starts: every page is built at
// startup, and warming every table's options then drains omni's query budget.
//
// **invariant:** while it waits, PrefetchWhen does not keep o alive (see
// untilCollected). Generated pages pass context.Background(), and a page that
// is built but never shown never closes ready: a wait that held o would hold
// the page's tree, through o's callers, for the life of the process. Once
// nothing else references o, the wait ends without fetching.
func (o *ColumnOptions) PrefetchWhen(ctx context.Context, ready <-chan struct{}) {
	ctx, stop, ref := untilCollected(ctx, o)
	defer stop()
	o = nil
	select {
	case <-ready:
	case <-ctx.Done():
		return
	}
	if opts := ref.Value(); opts != nil {
		opts.Prefetch(ctx)
	}
}

// Prefetch warms every column's option cache: enum specs from their values,
// relation specs via FetchValues, distinct specs via FetchDistinct (both
// capped, through optionFetch: bounded concurrency, 429s waited out). A
// column whose fetch still errors is left empty (it falls back to free text).
// Intended to run once, in the background, when the bound table activates
// (PrefetchWhen).
func (o *ColumnOptions) Prefetch(ctx context.Context) {
	for col, spec := range o.specs {
		opts, overflow := o.load(ctx, spec)
		var lo labelledOptions
		if spec.byLabel() && opts != nil {
			lo = o.loadLabelled(ctx, spec, opts)
		}
		o.mu.Lock()
		o.cache[col] = opts
		o.overflow[col] = overflow
		if spec.byLabel() && opts != nil {
			o.labelled[col] = lo
		}
		o.mu.Unlock()
	}
}

// loadLabelled folds a label-keyed column's related rows by label. The ids
// map keeps every related row, referenced or not, so a filter on a label
// also catches rows that start referencing a sibling id later; the options
// keep only labels the FK column references today. When the referenced
// ids cannot be listed (error or more than the cap) every label is offered.
func (o *ColumnOptions) loadLabelled(ctx context.Context, spec ColumnOptionSpec, rel []Option) labelledOptions {
	var used map[string]bool
	vals, err := optionFetch(ctx, func(ctx context.Context) ([]string, error) {
		return FetchDistinct(ctx, o.httpc, o.endpoint, o.apiKey, spec.FKTable, spec.FKField, o.cap+1)
	})
	if err != nil {
		log.Printf("gqlsource: referenced %s.%s: %v", spec.FKTable, spec.FKField, err)
	} else if len(vals) <= o.cap {
		used = make(map[string]bool, len(vals))
		for _, v := range vals {
			used[v] = true
		}
	}
	lo := labelledOptions{ids: map[string][]string{}}
	offered := map[string]bool{}
	for _, r := range rel {
		key := strings.ToLower(strings.TrimSpace(r.Label))
		if key == "" {
			continue
		}
		if !offered[key] && (used == nil || used[r.Value]) {
			offered[key] = true
			lo.options = append(lo.options, Option{Value: r.Label, Label: r.Label})
		}
		lo.ids[key] = append(lo.ids[key], r.Value)
	}
	sort.Slice(lo.options, func(i, j int) bool {
		return strings.ToLower(lo.options[i].Label) < strings.ToLower(lo.options[j].Label)
	})
	return lo
}

// load resolves one column's options (and whether it overflowed the cap).
func (o *ColumnOptions) load(ctx context.Context, spec ColumnOptionSpec) ([]Option, bool) {
	switch spec.Kind {
	case OptionsEnum:
		return enumOptions(spec.EnumValues), false
	case OptionsRelation:
		opts, err := optionFetch(ctx, func(ctx context.Context) ([]Option, error) {
			return FetchValues(ctx, o.httpc, o.endpoint, o.apiKey, ValueQuery{
				Table:       spec.Table,
				LabelField:  spec.Field,
				Fallback:    spec.Fallback,
				FilterField: spec.FilterField,
				FilterValue: spec.FilterValue,
				Limit:       o.cap + 1,
			})
		})
		if err != nil {
			// Logged because an empty option list is otherwise indistinguishable
			// from a table with no rows, and the usual cause is a label field the
			// related type doesn't have — invisible without this.
			log.Printf("gqlsource: relation options for %s.%s: %v", spec.Table, spec.Field, err)
			return nil, false
		}
		return capOptions(opts, o.cap)
	case OptionsDistinct:
		vals, err := optionFetch(ctx, func(ctx context.Context) ([]string, error) {
			return FetchDistinct(ctx, o.httpc, o.endpoint, o.apiKey, spec.Table, spec.Field, o.cap+1)
		})
		if err != nil {
			log.Printf("gqlsource: distinct options for %s.%s: %v", spec.Table, spec.Field, err)
			return nil, false
		}
		opts := make([]Option, len(vals))
		for i, v := range vals {
			opts[i] = Option{Value: v, Label: v}
		}
		return capOptions(opts, o.cap)
	}
	return nil, false
}

// enumOptions turns schema enum values into value==label options.
func enumOptions(values []string) []Option {
	out := make([]Option, len(values))
	for i, v := range values {
		out[i] = Option{Value: v, Label: v}
	}
	return out
}

// capOptions truncates opts to cap and reports whether it overflowed (a fetch of
// cap+1 that came back full means there are more than cap distinct values).
func capOptions(opts []Option, cap int) ([]Option, bool) {
	if len(opts) > cap {
		return opts[:cap], true
	}
	return opts, false
}
