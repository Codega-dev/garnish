package tickets

import (
	"bytes"
	"encoding/json"
	"sort"
	"strings"
	"sync"

	"example.com/garnish/app/views"
	"github.com/ricochet2200/glimmer/core"
)

// View is a ticket bottom view: any widget the detail host can point at
// a ticket. Push (SetRow) renders a row the caller already holds with no
// query; fetch (SetRecordID) points the view's own record scope at a row
// id. Either must tolerate nil/"" by clearing, and a pushed row missing
// typed columns by degrading to anchor-only output rather than blanking.
//
// **invariant:** SetRow(nil) and SetRecordID("") both clear — the host
// clears the hidden panel whenever it shows another, so no view keeps a
// stale ticket.
type View interface {
	core.Widget
	SetRow(row map[string]any)
	SetRecordID(id string)
}

// Spec describes one kind's view: which typed view fetches its full row
// (empty = the anchor row is enough), which extra columns that fetch must
// select beyond the form's bound fields, and how to build the widget.
//
// **invariant:** Kind is the lower-cased ticket-block slug, or "*" for the
// base fallback; View is "" or a GraphQL view name.
type Spec struct {
	Kind         string
	View         string
	ExtraColumns []string
	New          func() View
	// Doc, when non-nil, is a plugin-served view: the host renders it
	// through a GlimmerView instead of calling New. A nil New with a Doc
	// is the normal descriptor registration; a nil Doc with nil New
	// resolves to the host's statically built base view.
	Doc *views.Doc
	// StateDocs, when non-empty, holds one served doc per workflow-state
	// name for rows in that state, keyed by normalized state (see
	// NormalizeState). The host mounts the matching variant and falls
	// back to Doc for states with no entry. Only meaningful beside Doc;
	// compiled views (New) never consult it.
	StateDocs map[string]*views.Doc
}

// KindDoc is one folder-served view: the kind slug it renders, the typed
// view to fetch, and the view doc. It is what the folder loader carries
// each <kind>.glimmer.go file's raw bytes into (app/server/gql carries
// the command calls raw to avoid an import cycle). Source holds the
// compilable-Go configuration garnish designs, parsed with
// goread.ParseSource and never executed; the pages layer parses it into
// Doc and derives the view at resolve time.
type KindDoc struct {
	Kind   string
	View   string
	Doc    *views.Doc
	Source string
	States []views.StateDoc
}

var (
	mu sync.RWMutex
	// specs holds compiled views (init-time Register); desc holds
	// served descriptor views (runtime RegisterDescriptors). A kind's
	// view file always overrides: a served doc for a compiled kind
	// renders first, and the compiled view is only the fallback when
	// no file is served for the kind.
	specs = map[string]Spec{}
	desc  = map[string]Spec{}
)

// Register adds (or replaces) a kind's compiled view spec. Called from
// init() for the built-ins; further kinds register their own the same way.
func Register(spec Spec) {
	kind := strings.ToLower(strings.TrimSpace(spec.Kind))
	if kind == "" {
		kind = "*"
	}
	spec.Kind = kind
	mu.Lock()
	defer mu.Unlock()
	specs[kind] = spec
}

// registerDescriptor adds (or replaces) a kind's served descriptor spec.
// Only RegisterDescriptors calls it, after validation. Re-registering an
// identical doc is a no-op, so repeat surveys don't remount live views.
func registerDescriptor(spec Spec) {
	kind := strings.ToLower(strings.TrimSpace(spec.Kind))
	if kind == "" || kind == "*" {
		return
	}
	spec.Kind = kind
	spec.StateDocs = normalizeStateDocs(spec.StateDocs)
	mu.Lock()
	defer mu.Unlock()
	if cur, hit := desc[kind]; hit && cur.View == spec.View && docsEqual(cur.Doc, spec.Doc) && stateDocsEqual(cur.StateDocs, spec.StateDocs) {
		return
	}
	desc[kind] = spec
}

// normalizeStateDocs keys a variant map by normalized state name, dropping
// empty keys (the default doc covers them).
func normalizeStateDocs(in map[string]*views.Doc) map[string]*views.Doc {
	if len(in) == 0 {
		return in
	}
	out := make(map[string]*views.Doc, len(in))
	for state, doc := range in {
		if key := strings.ToLower(strings.TrimSpace(state)); key != "" {
			out[key] = doc
		}
	}
	return out
}

func stateDocsEqual(a, b map[string]*views.Doc) bool {
	if len(a) != len(b) {
		return false
	}
	for state, da := range a {
		db, ok := b[state]
		if !ok || !docsEqual(da, db) {
			return false
		}
	}
	return true
}

func docsEqual(a, b *views.Doc) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	rawA, errA := json.Marshal(a)
	rawB, errB := json.Marshal(b)
	return errA == nil && errB == nil && bytes.Equal(rawA, rawB)
}

// Lookup resolves a kind slug to its view spec: exact served-file
// (descriptor) match first, exact compiled match second, the "*" base
// fallback last — a kind's view file always overrides its compiled view.
// ok is false
// only when the kind had no exact match (the returned spec is then the
// fallback). Lookup never returns a nil New: an unregistered base resolves
// to a synthetic anchor-only spec with a nil constructor, letting the host
// keep its statically built base view.
func Lookup(kind string) (spec Spec, ok bool) {
	key := strings.ToLower(strings.TrimSpace(kind))
	if key == "" {
		key = "ticket"
	}
	mu.RLock()
	defer mu.RUnlock()
	if s, hit := desc[key]; hit {
		return s, true
	}
	if s, hit := specs[key]; hit {
		return s, true
	}
	if s, hit := specs["*"]; hit {
		return s, false
	}
	return Spec{Kind: "*", View: ""}, false
}

// RegisteredKinds lists the registered kind slugs in no particular order,
// suitable for debugging and tests. It always contains "*" once a base
// panel has registered.
func RegisteredKinds() []string {
	mu.RLock()
	defer mu.RUnlock()
	out := make([]string, 0, len(specs)+len(desc))
	for k := range specs {
		out = append(out, k)
	}
	for k := range desc {
		if _, dup := specs[k]; !dup {
			out = append(out, k)
		}
	}
	return out
}

// NormalizeKind reads a ticket row's kind slug: the lower-cased ticket
// block name ("bugs", "templatetickets", ...). A missing, empty, or
// non-string kind reports the bare anchor "ticket" — pushing the anchor
// still shows the ticket, while a typed fetch risks resolving null.
func NormalizeKind(row map[string]any) string {
	if row == nil {
		return "ticket"
	}
	kind, _ := row["kind"].(string)
	kind = strings.ToLower(strings.TrimSpace(kind))
	if kind == "" {
		return "ticket"
	}
	return kind
}

// kindFace is how one ticket kind shows where a row names its kind: the
// singular word and the icon that stands in for it. Icon is a name from the
// active theme's icon set; "" means the kind shows its word.
type kindFace struct {
	Label string
	Icon  string
}

// kindFaces is the kinds this client knows by name, keyed by storage slug.
// It is compiled into the binary: a kind a plugin adds later has no entry,
// reads as its title-cased slug (KindLabel's fallback) and shows no icon
// until it is listed here.
var kindFaces = map[string]kindFace{
	"ticket":          {Label: "Ticket", Icon: "confirmation_number"},
	"templatetickets": {Label: "Ticket", Icon: "confirmation_number"},
	"bugs":            {Label: "Bug", Icon: "bug_report"},
	"requirements":    {Label: "Requirement", Icon: "fact_check"},
	"tests":           {Label: "Test", Icon: "science"},
	"tasks":           {Label: "Task", Icon: "task"},
	"devs":            {Label: "Dev", Icon: "code"},
	"designs":         {Label: "Design", Icon: "design_services"},
	"chats":           {Label: "Chat", Icon: "comment"},
	"conversations":   {Label: "Chat", Icon: "comment"},
	"objectives":      {Label: "Objective", Icon: "flag"},
	"components":      {Label: "Component", Icon: "widgets"},
	"labels":          {Label: "Label", Icon: "label"},
	"plans":           {Label: "Epic", Icon: "account_tree"},
	"epics":           {Label: "Dev epic", Icon: "account_tree"},
	"epictasks":       {Label: "Epic task", Icon: "check_box"},
	"sfttrainings":    {Label: "SFT training", Icon: "model_training"},
	"accessrequests":  {Label: "Access request", Icon: "key"},
}

// KindFace is one known kind as a kind column shows it: the stored slug the
// column's value is, the word a person reads, and the icon drawn in its place.
type KindFace struct {
	Kind  string
	Label string
	Icon  string
}

// KindFaces lists every kind this client knows by name that has an icon,
// sorted by slug — the value-to-icon list a kind column declares.
func KindFaces() []KindFace {
	out := make([]KindFace, 0, len(kindFaces))
	for kind, f := range kindFaces {
		if f.Icon != "" {
			out = append(out, KindFace{Kind: kind, Label: f.Label, Icon: f.Icon})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Kind < out[j].Kind })
	return out
}

// KindLabel renders a ticket kind slug for display: the storage slug
// ("templatetickets", "bugs") never reaches the user. Template tickets
// read as "Ticket"; typed kinds read as their singular title ("Bug",
// "Task", "Dev", "Chat", "Design"). A kind with no kindFaces entry reads as
// its slug in title case with the plural "s" dropped.
func KindLabel(kind string) string {
	if f, ok := kindFaces[NormalizeKind(map[string]any{"kind": kind})]; ok {
		return f.Label
	}
	label := strings.ToLower(strings.TrimSpace(kind))
	label = strings.ReplaceAll(label, "_", " ")
	label = strings.TrimSpace(label)
	if label == "" {
		return "Ticket"
	}
	words := strings.Fields(label)
	for i, w := range words {
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	out := strings.Join(words, " ")
	if strings.HasSuffix(out, "s") && len(out) > 1 {
		out = out[:len(out)-1]
	}
	return out
}

// WorkflowKindOptions lists the kind slugs the workflow page offers:
// "bugs" first (the page default), then every other registered kind
// sorted. The "*" fallback, empties, and duplicates are dropped. Served
// descriptors count alongside compiled views, so a plugin payload that
// registers its kinds appears without a rebuild.
func WorkflowKindOptions() []string {
	seen := map[string]bool{"bugs": true}
	out := []string{"bugs"}
	for _, k := range RegisteredKinds() {
		k = strings.ToLower(strings.TrimSpace(k))
		if k == "" || k == "*" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, k)
	}
	sort.Strings(out[1:])
	return out
}

// NormalizeState reads a ticket row's workflow state name for variant
// selection: the stored name, lower-cased and trimmed ("Proposed" and
// "proposed" select the same doc). It reads the same state.name display
// path every kind binds, so queue anchor rows and typed rows agree. Empty
// selects the kind's default doc.
func NormalizeState(row map[string]any) string {
	if row == nil {
		return ""
	}
	var state string
	if sub, _ := row["state"].(map[string]any); sub != nil {
		state, _ = sub["name"].(string)
	}
	if state == "" {
		state, _ = row["state.name"].(string)
	}
	return strings.ToLower(strings.TrimSpace(state))
}

// SpecDocFor resolves a spec to the served doc for a row state: the
// normalized state variant, else the kind's default doc. It returns nil
// for specs with no served doc at all — compiled views never consult it.
func SpecDocFor(spec Spec, state string) *views.Doc {
	if len(spec.StateDocs) == 0 {
		return spec.Doc
	}
	if d, hit := spec.StateDocs[strings.ToLower(strings.TrimSpace(state))]; hit {
		return d
	}
	return spec.Doc
}

// NeedsFetch reports whether selecting a row of the given kind must fetch
// the typed view rather than pushing the queue's anchor row. The base spec
// (empty View) never fetches; a typed spec fetches exactly when the row's
// kind is its own kind — any other kind has no row in that view (a
// wrong-kind byID resolves null), so the anchor row is pushed instead.
func NeedsFetch(spec Spec, kind string) bool {
	if spec.View == "" {
		return false
	}
	return strings.EqualFold(kind, spec.Kind)
}
