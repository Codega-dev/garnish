package cards

import (
	"encoding/json"
	"example.com/garnish/internal/testwait"
	"fmt"
	"image"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/tickets"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/timefmt"
)

// The default spec registers TicketDetails for every kind.
func TestTicketDetails_Registered(t *testing.T) {
	spec, ok := tickets.Lookup("templatetickets")
	if ok {
		t.Fatalf("templatetickets has its own spec (%q) — the default should serve it", spec.Kind)
	}
	if spec.New == nil {
		t.Fatal("no default view registered")
	}
	if _, is := spec.New().(*TicketDetails); !is {
		t.Fatalf("default view = %T, want *TicketDetails", spec.New())
	}
}

// detailFake is a GraphQL server shaped like omni's schema: root query
// fields, per-type field lists, one row per kind query, and a template's
// name and field definitions. It answers the introspection the view runs,
// so the tests drive the real query path offline.
type detailFake struct {
	t              *testing.T
	url            string
	kinds          []detailFakeKind
	types          map[string][]detailFieldInfo
	rows           map[string]map[string]any
	templateName   string
	templateFields []map[string]any
	ticketKind     string
	failMsg        string        // when set, every query answers with this error
	tmplFailMsg    string        // when set, the template lookups answer with this error
	gate           chan struct{} // when set, row queries wait for it to close
	dsl            string        // schema text served at GET /schema/dsl
	dslFail        bool          // when set, GET /schema/dsl answers 500
}

type detailFakeKind struct {
	root string // "epics"
	typ  string // "Epics"
}

// forgetDetailCaches drops every introspection entry cached for endpoint, so
// a fake starting on a reused 127.0.0.1 port never inherits an earlier test's
// field lists.
func forgetDetailCaches(endpoint string) {
	detailRootCache.Delete(endpoint)
	detailOrderCache.Delete(endpoint)
	prefix := endpoint + "\x00"
	detailFieldCache.Range(func(k, _ any) bool {
		if key, ok := k.(string); ok && strings.HasPrefix(key, prefix) {
			detailFieldCache.Delete(key)
		}
		return true
	})
}

func newDetailFake(t *testing.T) *detailFake {
	t.Helper()
	f := &detailFake{
		t:            t,
		types:        map[string][]detailFieldInfo{},
		rows:         map[string]map[string]any{},
		ticketKind:   "epics",
		templateName: "SFT Training",
	}
	f.addKind("epics", "Epics")
	f.addKind("templateTickets", "TemplateTickets")
	f.addKind("tickets", "Tickets")
	f.types["TicketTemplates"] = []detailFieldInfo{
		{Name: "id", Type: "UUID", Kind: "SCALAR"},
		{Name: "name", Type: "String", Kind: "SCALAR"},
	}
	srv := httptest.NewServer(http.HandlerFunc(f.serve))
	// Registered before srv.Close, so cleanups run LIFO: the server closes
	// first, then the endpoint's cache entries are forgotten.
	t.Cleanup(func() { forgetDetailCaches(srv.URL) })
	t.Cleanup(srv.Close)
	f.url = srv.URL
	forgetDetailCaches(srv.URL)
	return f
}

func (f *detailFake) addKind(root, typ string) {
	f.kinds = append(f.kinds, detailFakeKind{root: root, typ: typ})
}

func (f *detailFake) client() *gql.Client { return gql.New(f.url, "test-key") }

func (f *detailFake) serve(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/schema/dsl" {
		if f.dslFail {
			w.WriteHeader(http.StatusInternalServerError)
			fmt.Fprint(w, `{"error":"schema unavailable"}`)
			return
		}
		w.Header().Set("Content-Type", "text/plain")
		fmt.Fprint(w, f.dsl)
		return
	}
	body, _ := io.ReadAll(r.Body)
	var req struct {
		Query     string         `json:"query"`
		Variables map[string]any `json:"variables"`
	}
	_ = json.Unmarshal(body, &req)
	w.Header().Set("Content-Type", "application/json")
	if f.failMsg != "" {
		fmt.Fprintf(w, `{"errors":[{"message":%q}]}`, f.failMsg)
		return
	}
	q := req.Query
	switch {
	case strings.Contains(q, "__schema"):
		depth := strings.Count(q, "ofType")
		var fields []string
		for _, k := range f.kinds {
			fields = append(fields, fmt.Sprintf(`{"name":%q,"type":%s}`, k.root, detailListTypeJSON(k.typ, depth)))
			fields = append(fields, fmt.Sprintf(`{"name":%q,"type":{"name":%q,"kind":"OBJECT","ofType":null}}`, k.root+"ByID", k.typ))
		}
		fmt.Fprintf(w, `{"data":{"__schema":{"queryType":{"fields":[%s]}}}}`, strings.Join(fields, ","))
	case strings.Contains(q, "__type"):
		name, _ := req.Variables["t"].(string)
		fmt.Fprintf(w, `{"data":{"__type":%s}}`, f.typeJSON(name))
	case strings.Contains(q, "ticketTemplatesByID"), strings.Contains(q, "ticketTemplateFields"):
		if f.tmplFailMsg != "" {
			fmt.Fprintf(w, `{"errors":[{"message":%q}]}`, f.tmplFailMsg)
			return
		}
		if strings.Contains(q, "ticketTemplatesByID") {
			fmt.Fprintf(w, `{"data":{"ticketTemplatesByID":{"name":%q}}}`, f.templateName)
		} else {
			raw, _ := json.Marshal(f.templateFields)
			fmt.Fprintf(w, `{"data":{"ticketTemplateFields":%s}}`, raw)
		}
	case strings.Contains(q, "ticketsByID"):
		fmt.Fprintf(w, `{"data":{"ticketsByID":{"id":"x","kind":%q}}}`, f.ticketKind)
	default:
		for key, row := range f.rows {
			if !strings.Contains(q, key) {
				continue
			}
			if f.gate != nil {
				<-f.gate
			}
			payload, _ := json.Marshal(row)
			if strings.HasSuffix(key, "ByID") {
				fmt.Fprintf(w, `{"data":{%q:%s}}`, key, payload)
			} else {
				fmt.Fprintf(w, `{"data":{%q:[%s]}}`, key, payload)
			}
			return
		}
		fmt.Fprint(w, `{"data":{}}`)
	}
}

// detailListTypeJSON renders a list root field's type the way the live
// server wraps it — NON_NULL > LIST > NON_NULL > OBJECT — cut to the nesting
// depth the introspection query asked for, so a shallow query sees exactly
// what the live server sends it (an unnamed innermost level, and so no type
// name at all).
func detailListTypeJSON(typeName string, depth int) string {
	levels := []struct{ kind, name string }{
		{"NON_NULL", ""},
		{"LIST", ""},
		{"NON_NULL", ""},
		{"OBJECT", typeName},
	}
	if depth > len(levels) {
		depth = len(levels)
	}
	if depth <= 0 {
		return fmt.Sprintf(`{"name":%q,"kind":"OBJECT","ofType":null}`, typeName)
	}
	name := "null"
	if levels[depth-1].name != "" {
		name = fmt.Sprintf("%q", levels[depth-1].name)
	}
	out := fmt.Sprintf(`{"name":%s,"kind":%q,"ofType":null}`, name, levels[depth-1].kind)
	for i := depth - 2; i >= 0; i-- {
		inner := "null"
		if levels[i].name != "" {
			inner = fmt.Sprintf("%q", levels[i].name)
		}
		out = fmt.Sprintf(`{"name":%s,"kind":%q,"ofType":%s}`, inner, levels[i].kind, out)
	}
	return out
}

// typeJSON renders one type's introspection answer, in declaration order.
func (f *detailFake) typeJSON(name string) string {
	fields, ok := f.types[name]
	if !ok {
		return "null"
	}
	parts := make([]string, 0, len(fields))
	for _, fd := range fields {
		args := "[]"
		if fd.Args > 0 {
			args = `[{"name":"id"}]`
		}
		typ := fmt.Sprintf(`{"name":%q,"kind":%q,"ofType":null}`, fd.Type, fd.Kind)
		if fd.Kind == "LIST" {
			typ = fmt.Sprintf(`{"name":null,"kind":"LIST","ofType":{"name":%q,"kind":"OBJECT"}}`, fd.Type)
		}
		parts = append(parts, fmt.Sprintf(`{"name":%q,"args":%s,"type":%s}`, fd.Name, args, typ))
	}
	return fmt.Sprintf(`{"name":%q,"fields":[%s]}`, name, strings.Join(parts, ","))
}

// detailAnchorFieldList is the anchor's field set as omni's schema declares
// it: the columns every kind type lists first.
func detailAnchorFieldList() []detailFieldInfo {
	return []detailFieldInfo{
		{Name: "id", Type: "UUID", Kind: "SCALAR"},
		{Name: "groupId", Type: "UUID", Kind: "SCALAR"},
		{Name: "group", Type: "Groups", Kind: "OBJECT"},
		{Name: "path", Type: "Ltree", Kind: "SCALAR"},
		{Name: "kind", Type: "String", Kind: "SCALAR"},
		{Name: "parentId", Type: "UUID", Kind: "SCALAR"},
		{Name: "parent", Type: "Tickets", Kind: "OBJECT"},
		{Name: "title", Type: "String", Kind: "SCALAR"},
		{Name: "stateId", Type: "UUID", Kind: "SCALAR"},
		{Name: "state", Type: "WorkflowStates", Kind: "OBJECT"},
		{Name: "ownerUserId", Type: "UUID", Kind: "SCALAR"},
		{Name: "ownerUser", Type: "Users", Kind: "OBJECT"},
		{Name: "assigneeId", Type: "UUID", Kind: "SCALAR"},
		{Name: "assignee", Type: "Users", Kind: "OBJECT"},
		{Name: "createdAt", Type: "DateTime", Kind: "SCALAR"},
		{Name: "updatedAt", Type: "DateTime", Kind: "SCALAR"},
	}
}

// newDetailView builds the view against the fake and pumps until its first
// fetch lands (or the condition holds).
func (f *detailFake) newView() *TicketDetails {
	f.t.Helper()
	d := NewTicketDetails()
	d.Client = func() *gql.Client { return f.client() }
	return d
}

// pump drives the view's UI-thread queue until cond holds.
func pumpDetail(t *testing.T, d *TicketDetails, cond func() bool) {
	t.Helper()
	testwait.UntilDo(t, 5*time.Second, "view state", d.Update, cond)
}

// labels lists the grid rows' labels in order.
func detailLabels(rows []detailRow) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.Label
	}
	return out
}

// valueOf finds one grid row's value.
func detailValueOf(rows []detailRow, label string) (string, bool) {
	for _, r := range rows {
		if r.Label == label {
			return r.Value, true
		}
	}
	return "", false
}

func detailStringsEqual(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

// SetHeadShown(false) hides the card's own title row and leaves Assignee
// and Owner out of its meta rows; a card that never had it called shows
// both.
func TestTicketDetails_SetHeadShownHidesTitleAndPeople(t *testing.T) {
	fake := newDetailFake(t)
	fake.types["Epics"] = detailAnchorFieldList()
	fake.rows["epicsByID"] = map[string]any{"id": "d-1", "title": "Add retry"}
	row := map[string]any{
		"id": "d-1", "kind": "epics", "title": "Add retry",
		"assignee":  map[string]any{"name": "Rick"},
		"ownerUser": map[string]any{"name": "Sam"},
	}
	d := fake.newView()
	d.SetHeadShown(false)
	d.SetRow(row)
	if d.title.Base().IsVisible() {
		t.Error("title row visible with SetHeadShown(false), want hidden")
	}
	if _, ok := detailValueOf(d.shownMeta, "Assignee"); ok {
		t.Error("Assignee row shown with SetHeadShown(false), want it left out")
	}
	if _, ok := detailValueOf(d.shownMeta, "Owner"); ok {
		t.Error("Owner row shown with SetHeadShown(false), want it left out")
	}
	d.SetHeadShown(true)
	if !d.title.Base().IsVisible() {
		t.Error("title row hidden after SetHeadShown(true), want shown")
	}
	if got, _ := detailValueOf(d.shownMeta, "Assignee"); got != "Rick" {
		t.Errorf("Assignee after SetHeadShown(true) = %q, want Rick", got)
	}
	if got, _ := detailValueOf(d.shownMeta, "Owner"); got != "Sam" {
		t.Errorf("Owner after SetHeadShown(true) = %q, want Sam", got)
	}
	d2 := fake.newView()
	d2.SetRow(row)
	if !d2.title.Base().IsVisible() {
		t.Error("title row hidden on a card that never had SetHeadShown called")
	}
	if got, _ := detailValueOf(d2.shownMeta, "Assignee"); got != "Rick" {
		t.Errorf("Assignee on a card that never had SetHeadShown called = %q, want Rick", got)
	}
	if got, _ := detailValueOf(d2.shownMeta, "Owner"); got != "Sam" {
		t.Errorf("Owner on a card that never had SetHeadShown called = %q, want Sam", got)
	}
}

// The anchor part renders at once from the pushed row: title, assignee,
// owner and the created time, no query needed.
func TestTicketDetails_AnchorFieldsFromPushedRow(t *testing.T) {
	fake := newDetailFake(t)
	fake.types["Epics"] = detailAnchorFieldList()
	created := "2026-10-27T10:00:00Z"
	fake.rows["epicsByID"] = map[string]any{"id": "d-1", "title": "Add retry", "createdAt": created}
	d := fake.newView()

	d.SetRow(map[string]any{
		"id": "d-1", "kind": "epics", "title": "Add retry",
		"assignee":  map[string]any{"name": "Rick"},
		"ownerUser": map[string]any{"name": "Sam"},
		"createdAt": created,
	})
	if d.title == nil || d.title.Text != "Add retry" {
		t.Fatalf("title = %v, want the pushed title at once", d.title)
	}
	if got, _ := detailValueOf(d.shownMeta, "Assignee"); got != "Rick" {
		t.Errorf("Assignee = %q, want Rick", got)
	}
	if got, _ := detailValueOf(d.shownMeta, "Owner"); got != "Sam" {
		t.Errorf("Owner = %q, want Sam", got)
	}
	tv, _ := timefmt.Detect(created)
	if got, _ := detailValueOf(d.shownMeta, "Created"); got != timefmt.Auto(tv, time.Now()) {
		t.Errorf("Created = %q, want the queue's Created At formatting", got)
	}
}

// TestTicketDetails_LiveIntrospectionShape drives the whole fetch against a
// fake that answers list root fields with the live server's nesting (NON_NULL
// > LIST > NON_NULL > OBJECT): the kind's type still resolves, and an
// Epic-like ticket shows its owner, Epic number, objective, acceptance and
// description.
func TestTicketDetails_LiveIntrospectionShape(t *testing.T) {
	fake := newDetailFake(t)
	fake.types["Epics"] = append(detailAnchorFieldList(),
		field("epicNumber", "Int", "SCALAR"),
		field("objective", "String", "SCALAR"),
		field("acceptance", "String", "SCALAR"),
	)
	objective := strings.Repeat("objective ", 12) // 120 characters: a long text section
	acceptance := "1. the diff builds\n2. the tests pass"
	fake.rows["epicsByID"] = map[string]any{
		"id": "d-1", "title": "Backups send only what changed",
		"epicNumber":  1030,
		"objective":   objective,
		"acceptance":  acceptance,
		"description": "# Plan 1030\n\nThe description body.",
		"ownerUser":   map[string]any{"name": "Rick Smith"},
	}
	d := fake.newView()
	d.SetRow(map[string]any{"id": "d-1", "kind": "epics", "title": "Backups send only what changed"})
	pumpDetail(t, d, func() bool { return d.loaded })

	if got, _ := detailValueOf(d.shownMeta, "Owner"); got != "Rick Smith" {
		t.Errorf("Owner = %q, want Rick Smith", got)
	}
	if got, _ := detailValueOf(d.shownFields, "Epic number"); got != "1030" {
		t.Errorf("Epic number = %q, want 1030", got)
	}
	sections := map[string]string{}
	for _, s := range d.longSections {
		sections[s.Label] = s.Text
	}
	if sections["Objective"] != objective {
		t.Errorf("Objective section = %q, want the full text", sections["Objective"])
	}
	if sections["Acceptance"] != acceptance {
		t.Errorf("Acceptance section = %q, want the full text", sections["Acceptance"])
	}
	if got := d.BodyText(); !strings.Contains(got, "The description body.") {
		t.Errorf("description = %q, want the fetched body", got)
	}
}

// TestTicketDetails_FetchFailureShowsError keeps what the pushed row showed
// when the server answers an error: the title stays, one line says the rest
// of the ticket could not be loaded with the reason, and Retry re-runs the
// fetch — once the server recovers, the view fills and the error hides. A
// fetch in flight shows the loading indicator.
func TestTicketDetails_FetchFailureShowsError(t *testing.T) {
	fake := newDetailFake(t)
	fake.types["Epics"] = append(detailAnchorFieldList(), field("execTier", "String", "SCALAR"))
	fake.rows["epicsByID"] = map[string]any{"id": "d-1", "title": "Add retry", "execTier": "tier-1"}
	d := fake.newView()

	// A fetch in flight shows the loading indicator.
	gate := make(chan struct{})
	fake.gate = gate
	d.SetRow(map[string]any{"id": "d-1", "kind": "epics", "title": "Add retry"})
	pumpDetail(t, d, func() bool { return d.loading != nil && d.loading.Base().IsVisible() })
	close(gate)
	pumpDetail(t, d, func() bool { return d.loaded })
	if d.loading.Base().IsVisible() {
		t.Error("loading indicator still visible after the fetch landed")
	}

	// The server answers an error: the pushed row stays, the error line shows.
	fake.gate = nil
	fake.failMsg = "the schema is unreachable"
	d.SetRow(map[string]any{"id": "d-2", "kind": "epics", "title": "Keep me"})
	pumpDetail(t, d, func() bool { return d.errBox != nil && d.errBox.Base().IsVisible() })
	if d.title.Text != "Keep me" {
		t.Errorf("title = %q, want the pushed title to stay", d.title.Text)
	}
	if got := d.errText.Text; !strings.Contains(got, "the schema is unreachable") {
		t.Errorf("error line = %q, want the server's reason in it", got)
	}
	retry, _ := core.FindByID(d, "td-error-retry").(*inputs.Button)
	if retry == nil || !retry.Base().IsVisible() {
		t.Fatalf("Retry button = %v, want it visible beside the error line", retry)
	}
	if d.loading.Base().IsVisible() {
		t.Error("loading indicator still visible after the failure")
	}

	// The server recovers: Retry fills the view and hides the error.
	fake.failMsg = ""
	retry.TriggerClick()
	pumpDetail(t, d, func() bool {
		got, _ := detailValueOf(d.shownFields, "Exec tier")
		return got == "tier-1"
	})
	if d.errBox.Base().IsVisible() {
		t.Error("error line still visible after a successful retry")
	}
	if got, _ := detailValueOf(d.shownFields, "Exec tier"); got != "tier-1" {
		t.Errorf("Exec tier = %q, want the fetched field after the retry", got)
	}
}

// TestTicketDetails_FieldsFollowSchemaText orders the kind's fields by the
// ticket block's declaration: schema text declaring the columns in
// non-alphabetical order shows them in that order. When /schema/dsl fails,
// the server's order stays and no error line appears.
func TestTicketDetails_FieldsFollowSchemaText(t *testing.T) {
	const dsl = `table Tickets {
  id     uuid  pk default(gen_random_uuid())
  kind   text  filter
  title  text  filter sort
}
ticket Epics {
  zeta    text
  mid_val text
  alpha   text
}
`
	// The server answers the type's fields in alphabetical order; the DSL
	// block declares them zeta, mid_val, alpha.
	serverFields := append(detailAnchorFieldList(),
		field("alpha", "String", "SCALAR"),
		field("midVal", "String", "SCALAR"),
		field("zeta", "String", "SCALAR"),
	)
	row := map[string]any{"id": "d-1", "title": "Order me", "alpha": "a", "midVal": "m", "zeta": "z"}
	pushed := map[string]any{"id": "d-1", "kind": "epics", "title": "Order me"}

	fake := newDetailFake(t)
	fake.dsl = dsl
	fake.types["Epics"] = serverFields
	fake.rows["epicsByID"] = row
	d := fake.newView()
	d.SetRow(pushed)
	pumpDetail(t, d, func() bool { return d.loaded })
	want := []string{"Zeta", "Mid val", "Alpha"}
	if got := detailLabels(d.shownFields); !detailStringsEqual(got, want) {
		t.Errorf("field order = %v, want %v", got, want)
	}

	// With /schema/dsl failing the server's order stays and no error line appears.
	failed := newDetailFake(t)
	failed.dslFail = true
	failed.types["Epics"] = serverFields
	failed.rows["epicsByID"] = row
	d2 := failed.newView()
	d2.SetRow(pushed)
	pumpDetail(t, d2, func() bool { return d2.loaded })
	if got := detailLabels(d2.shownFields); !detailStringsEqual(got, []string{"Alpha", "Mid val", "Zeta"}) {
		t.Errorf("field order with /schema/dsl failing = %v, want the server's order", got)
	}
	if d2.errBox.Base().IsVisible() {
		t.Error("error line visible although only the schema text failed to load")
	}
}

// The kind's own fields render in the type's declaration order with
// humanized labels, not the row's key order or alphabetical.
func TestTicketDetails_KindFieldsInDeclarationOrder(t *testing.T) {
	fake := newDetailFake(t)
	fake.types["Epics"] = append(detailAnchorFieldList(),
		detailFieldInfo{Name: "execTier", Type: "String", Kind: "SCALAR"},
		detailFieldInfo{Name: "priority", Type: "tickets_priorityEnum", Kind: "ENUM"},
		detailFieldInfo{Name: "points", Type: "Int", Kind: "SCALAR"},
	)
	fake.rows["epicsByID"] = map[string]any{"id": "d-1", "execTier": "tier-2", "priority": "high", "points": 3}
	d := fake.newView()
	d.SetRow(map[string]any{"id": "d-1", "kind": "epics", "title": "T"})
	pumpDetail(t, d, func() bool { return d.loaded })

	if want := []string{"Exec tier", "Priority", "Points"}; !detailStringsEqual(detailLabels(d.shownFields), want) {
		t.Fatalf("field order = %v, want %v", detailLabels(d.shownFields), want)
	}
	if got, _ := detailValueOf(d.shownFields, "Exec tier"); got != "tier-2" {
		t.Errorf("Exec tier = %q", got)
	}
}

// Anchor columns, JSON payloads, audit bookkeeping and unresolvable foreign
// keys never show as fields; a foreign key with a relation shows the
// related object's name.
func TestTicketDetails_HiddenFields(t *testing.T) {
	fake := newDetailFake(t)
	fake.types["Epics"] = append(detailAnchorFieldList(),
		detailFieldInfo{Name: "templateId", Type: "UUID", Kind: "SCALAR"},
		detailFieldInfo{Name: "template", Type: "TicketTemplates", Kind: "OBJECT"},
		detailFieldInfo{Name: "mysteryId", Type: "UUID", Kind: "SCALAR"},
		detailFieldInfo{Name: "evidence", Type: "JSON", Kind: "SCALAR"},
		detailFieldInfo{Name: "createdBy", Type: "String", Kind: "SCALAR"},
		detailFieldInfo{Name: "updatedBy", Type: "String", Kind: "SCALAR"},
		detailFieldInfo{Name: "deletedAt", Type: "Time", Kind: "SCALAR"},
		detailFieldInfo{Name: "deletedBy", Type: "String", Kind: "SCALAR"},
		detailFieldInfo{Name: "nearby", Type: "String", Kind: "SCALAR"},
		detailFieldInfo{Name: "tags", Type: "String", Kind: "LIST"},
	)
	fake.templateName = "SFT Training"
	fake.rows["epicsByID"] = map[string]any{
		"id": "d-1", "title": "T", "templateId": "tmpl-1",
		"template":  map[string]any{"name": "SFT Training"},
		"mysteryId": "m-1", "evidence": map[string]any{"a": 1}, "createdBy": "admin",
		"updatedBy": "admin", "deletedAt": "2026-01-02T03:04:05Z", "deletedBy": "admin",
		"nearby": "Lab 4",
	}
	d := fake.newView()
	d.SetRow(map[string]any{"id": "d-1", "kind": "epics", "title": "T"})
	pumpDetail(t, d, func() bool { return d.loaded })

	labels := map[string]bool{}
	for _, l := range detailLabels(d.shownFields) {
		labels[l] = true
	}
	for _, hidden := range []string{"Id", "Group id", "Path", "Kind", "State id", "Assignee id", "Owner user id", "Parent id", "Data", "Evidence", "Created by", "Updated by", "Deleted at", "Deleted by", "Mystery id", "Tags"} {
		if labels[hidden] {
			t.Errorf("%q shows as a field but is hidden by the field rules", hidden)
		}
	}
	// An ordinary field that merely ends in "by" is not an audit column.
	if got, ok := detailValueOf(d.shownFields, "Nearby"); !ok || got != "Lab 4" {
		t.Errorf("Nearby = %q,%v, want the field shown (audit columns match by name, not a by suffix)", got, ok)
	}
	if got, ok := detailValueOf(d.shownFields, "Template"); !ok || got != "SFT Training" {
		t.Errorf("Template = %q,%v, want the related template's name", got, ok)
	}
}

// Values read for people: bools as Yes/No, timestamps like the queue's
// Created At column, enums as stored.
func TestTicketDetails_ValueFormats(t *testing.T) {
	fake := newDetailFake(t)
	fake.types["Epics"] = append(detailAnchorFieldList(),
		detailFieldInfo{Name: "blocked", Type: "Boolean", Kind: "SCALAR"},
		field("doneFlag", "Boolean", "SCALAR"),
		field("dueAt", "DateTime", "SCALAR"),
		field("stage", "Epics_stageEnum", "ENUM"),
		field("points", "Int", "SCALAR"),
	)
	due := "2026-10-27T10:00:00Z"
	fake.rows["epicsByID"] = map[string]any{
		"id": "d-1", "blocked": true, "doneFlag": false, "dueAt": due, "stage": "high", "points": 4,
	}
	d := fake.newView()
	d.SetRow(map[string]any{"id": "d-1", "kind": "epics", "title": "T"})
	pumpDetail(t, d, func() bool { return d.loaded })

	checks := map[string]string{"Blocked": "Yes", "Done flag": "No", "Stage": "high", "Points": "4"}
	tv, _ := timefmt.Detect(due)
	checks["Due at"] = timefmt.Auto(tv, time.Now())
	for label, want := range checks {
		if got, _ := detailValueOf(d.shownFields, label); got != want {
			t.Errorf("%s = %q, want %q", label, got, want)
		}
	}
}

// field is a shorthand introspection entry.
func field(name, typ, kind string) detailFieldInfo {
	return detailFieldInfo{Name: name, Type: typ, Kind: kind}
}

// A text value that is multi-line or longer than 80 characters becomes a
// titled, wrapped, selectable section below the grid, never a grid cell.
func TestTicketDetails_LongTextAsSection(t *testing.T) {
	fake := newDetailFake(t)
	long := strings.Repeat("word ", 20) // 100 characters
	fake.types["Epics"] = append(detailAnchorFieldList(),
		field("notes", "String", "SCALAR"),
		field("brief", "String", "SCALAR"),
		field("status", "String", "SCALAR"),
	)
	fake.rows["epicsByID"] = map[string]any{
		"id": "d-1", "notes": "line one\nline two", "brief": long, "status": "ok",
	}
	d := fake.newView()
	d.SetRow(map[string]any{"id": "d-1", "kind": "epics", "title": "T"})
	pumpDetail(t, d, func() bool { return d.loaded })

	if want := []string{"Status"}; !detailStringsEqual(detailLabels(d.shownFields), want) {
		t.Fatalf("grid = %v, want only the short field", detailLabels(d.shownFields))
	}
	if len(d.longSections) != 2 || d.longSections[0].Label != "Notes" || d.longSections[1].Label != "Brief" {
		t.Fatalf("sections = %+v, want Notes and Brief", d.longSections)
	}
	if d.longSections[1].Text != long {
		t.Errorf("brief section text truncated: %q", d.longSections[1].Text)
	}
	if got := len(d.long.Children()); got != 2 {
		t.Errorf("long-text host holds %d sections, want 2 stamped", got)
	}
	title, _ := core.FindByID(d, "td-section-title").(*inputs.Label)
	if title == nil || title.Text != "Notes" {
		t.Errorf("first section title = %v, want Notes", title)
	}
	text, _ := core.FindByID(d, "td-section-text").(*editors.Editor)
	if text == nil {
		t.Fatalf("section text = %T, want a read-only markdown editor", text)
	}
	if text.Variant() != theme.EditorPage {
		t.Errorf("section text variant = %v, want EditorPage (no editor frame)", text.Variant())
	}
	if !strings.Contains(text.Source(), "line one") {
		t.Errorf("section text source = %q, want the field's markdown", text.Source())
	}
}

// Empty fields are not grid rows: one line counts them and opening it lists
// their labels.
func TestTicketDetails_EmptyFieldsFold(t *testing.T) {
	fake := newDetailFake(t)
	fake.types["Epics"] = append(detailAnchorFieldList(),
		field("notes", "String", "SCALAR"),
		field("points", "Int", "SCALAR"),
		field("summary", "String", "SCALAR"),
	)
	fake.rows["epicsByID"] = map[string]any{"id": "d-1", "notes": "", "summary": "shown"}
	d := fake.newView()
	d.SetRow(map[string]any{"id": "d-1", "kind": "epics", "title": "T"})
	pumpDetail(t, d, func() bool { return d.loaded })

	if want := []string{"Summary"}; !detailStringsEqual(detailLabels(d.shownFields), want) {
		t.Fatalf("grid = %v, want only the filled field", detailLabels(d.shownFields))
	}
	if d.empty == nil || !d.empty.Base().IsVisible() {
		t.Fatal("empty fold hidden with two empty fields")
	}
	if d.empty.Title != "2 empty fields" {
		t.Errorf("fold title = %q, want 2 empty fields", d.empty.Title)
	}
	d.empty.SetExpanded(true)
	for _, label := range []string{"Notes", "Points"} {
		if !strings.Contains(d.emptyList.Text, label) {
			t.Errorf("opened fold %q does not list %q", d.emptyList.Text, label)
		}
	}
}

// The description renders as read-only markdown after the grid and hides
// when empty; a fetched description replaces the pushed one.
func TestTicketDetails_DescriptionMarkdown(t *testing.T) {
	fake := newDetailFake(t)
	fake.types["Epics"] = detailAnchorFieldList()
	fake.rows["epicsByID"] = map[string]any{"id": "d-1", "title": "T", "description": "Fetched **markdown** body"}
	d := fake.newView()

	d.SetRow(map[string]any{"id": "d-1", "kind": "epics", "title": "T", "description": "Pushed body"})
	if got := d.BodyText(); !strings.Contains(got, "Pushed body") {
		t.Fatalf("pushed description = %q", got)
	}
	if !d.description.Base().IsVisible() {
		t.Fatal("description hidden while non-empty")
	}
	if _, isMarkdown := d.description.Flavor.(interface{ Name() string }); !isMarkdown {
		t.Fatal("description editor has no markdown flavor")
	}

	pumpDetail(t, d, func() bool { return d.loaded })
	if got := d.BodyText(); !strings.Contains(got, "Fetched") {
		t.Errorf("fetched description = %q, want the full row's", got)
	}

	d.SetRow(map[string]any{"id": "d-2", "kind": "epics", "title": "T2"})
	if d.description.Base().IsVisible() {
		t.Error("description visible for a row without one")
	}
}

// Template tickets show the template name beside the title and render data
// keys named and ordered by the template's field rows, unknown keys after.
func TestTicketDetails_TemplateDataFields(t *testing.T) {
	fake := newDetailFake(t)
	fake.types["TemplateTickets"] = append(detailAnchorFieldList(),
		field("templateId", "UUID", "SCALAR"),
		field("template", "TicketTemplates", "OBJECT"),
		field("priority", "tickets_priorityEnum", "ENUM"),
	)
	fake.rows["templateTicketsByID"] = map[string]any{
		"id": "t-1", "title": "SFT run", "templateId": "tmpl-1", "priority": "high",
		"data": map[string]any{"zeta": "z", "second": "b", "first": "a", "aaa": "unknown"},
	}
	fake.templateName = "SFT Training"
	fake.templateFields = []map[string]any{
		{"fieldName": "first", "displayOrder": 2},
		{"fieldName": "second", "displayOrder": 1},
		{"fieldName": "zeta", "displayOrder": 0},
	}
	d := fake.newView()
	d.SetRow(map[string]any{"id": "t-1", "kind": "templatetickets", "title": "SFT run"})
	pumpDetail(t, d, func() bool { return d.loaded })

	if d.templateName != "SFT Training" {
		t.Errorf("template name = %q, want SFT Training", d.templateName)
	}
	if d.template == nil || !d.template.Base().IsVisible() || d.template.Text != "SFT Training" {
		t.Errorf("template label = %v, want SFT Training beside the title", d.template)
	}
	labels := detailLabels(d.shownFields)
	// Priority is the kind's own field; the data keys follow in the
	// template's display order, then the unknown key.
	strategy := []string{"Priority", "Zeta", "Second", "First", "Aaa"}
	pos := 0
	for _, l := range labels {
		if pos < len(strategy) && l == strategy[pos] {
			pos++
		}
	}
	if pos != len(strategy) {
		t.Fatalf("field order = %v, want %v in order", labels, strategy)
	}
}

// TestTicketDetails_TemplateLookupFailureShowsError keeps the pushed row and
// shows the error line with its Retry when a template ticket's template
// lookup fails.
func TestTicketDetails_TemplateLookupFailureShowsError(t *testing.T) {
	fake := newDetailFake(t)
	fake.types["TemplateTickets"] = append(detailAnchorFieldList(),
		field("templateId", "UUID", "SCALAR"),
	)
	fake.rows["templateTicketsByID"] = map[string]any{
		"id": "t-1", "title": "SFT run", "templateId": "tmpl-1",
	}
	fake.tmplFailMsg = "the template service is unreachable"
	d := fake.newView()
	d.SetRow(map[string]any{"id": "t-1", "kind": "templatetickets", "title": "SFT run"})
	pumpDetail(t, d, func() bool { return d.errBox != nil && d.errBox.Base().IsVisible() })
	if d.title.Text != "SFT run" {
		t.Errorf("title = %q, want the pushed title to stay", d.title.Text)
	}
	if got := d.errText.Text; !strings.Contains(got, "the template service is unreachable") {
		t.Errorf("error line = %q, want the lookup's reason in it", got)
	}
	retry, _ := core.FindByID(d, "td-error-retry").(*inputs.Button)
	if retry == nil || !retry.Base().IsVisible() {
		t.Fatalf("Retry button = %v, want it visible beside the error line", retry)
	}
	if d.loading.Base().IsVisible() {
		t.Error("loading indicator still visible after the failure")
	}
}

// Nil rows and empty ids clear every face; a late fetch for the cleared
// ticket is dropped.
func TestTicketDetails_ClearsOnNil(t *testing.T) {
	fake := newDetailFake(t)
	fake.types["Epics"] = detailAnchorFieldList()
	fake.rows["epicsByID"] = map[string]any{"id": "d-1", "title": "T", "description": "Body", "execTier": "x"}
	gate := make(chan struct{})
	fake.gate = gate
	d := fake.newView()

	d.SetRow(map[string]any{"id": "d-1", "kind": "epics", "title": "T", "description": "Body"})
	if d.title.Text != "T" {
		t.Fatalf("title = %q", d.title.Text)
	}
	d.SetRow(nil)
	if d.title.Text == "" {
		t.Error("cleared view lost its placeholder")
	}
	if len(d.shownFields) != 0 || len(d.shownMeta) != 0 || d.description.Base().IsVisible() {
		t.Error("cleared view kept fields, meta or description")
	}
	close(gate)
	testwait.StaysDo(t, 50*time.Millisecond, "a fetch for the cleared ticket not to land", d.Update, func() bool {
		return !d.loaded && len(d.shownFields) == 0
	})
	if d.loaded || len(d.shownFields) != 0 {
		t.Fatal("a fetch for the cleared ticket landed anyway")
	}

	d.SetRow(map[string]any{"id": "d-1", "kind": "epics", "title": "T"})
	d.SetRecordID("")
	if d.title.Text == "" {
		t.Error("SetRecordID(\"\") did not clear to the placeholder")
	}
	if len(d.shownFields) != 0 {
		t.Error("SetRecordID(\"\") kept fields")
	}
}

// SetRecordID(id) fetches the ticket's kind first, then renders it like a
// pushed row.
func TestTicketDetails_SetRecordIDFetchesKind(t *testing.T) {
	fake := newDetailFake(t)
	fake.types["Epics"] = append(detailAnchorFieldList(), field("execTier", "String", "SCALAR"))
	fake.rows["epicsByID"] = map[string]any{"id": "d-9", "title": "By id", "execTier": "tier-3"}
	d := fake.newView()
	d.SetRecordID("d-9")
	pumpDetail(t, d, func() bool { return d.loaded })

	if d.title.Text != "By id" {
		t.Errorf("title = %q, want the fetched title", d.title.Text)
	}
	if got, _ := detailValueOf(d.shownFields, "Exec tier"); got != "tier-3" {
		t.Errorf("Exec tier = %q", got)
	}
}

// TestTicketDetails_PeopleAlwaysShown keeps both people rows visible: a
// ticket with no assignee reads Unassigned, and an owner with no display
// name shows the login email.
func TestTicketDetails_PeopleAlwaysShown(t *testing.T) {
	fake := newDetailFake(t)
	fake.types["Epics"] = detailAnchorFieldList()
	fake.rows["epicsByID"] = map[string]any{
		"id":        "d-1",
		"title":     "People",
		"ownerUser": map[string]any{"name": "", "email": "owner@example.com"},
	}
	d := fake.newView()
	d.SetRow(map[string]any{"id": "d-1", "kind": "epics", "title": "People"})
	pumpDetail(t, d, func() bool { return d.loaded })
	if got, ok := detailValueOf(d.shownMeta, "Assignee"); !ok || got != "Unassigned" {
		t.Errorf("Assignee = %q (found %v), want Unassigned with no assignee", got, ok)
	}
	if got, ok := detailValueOf(d.shownMeta, "Owner"); !ok || got != "owner@example.com" {
		t.Errorf("Owner = %q (found %v), want the login email with no display name", got, ok)
	}
}

// TestTicketDetails_NoPeopleClaimBeforeLoad keeps both people rows hidden
// while the fetch is held and the pushed row carries no person for a seat,
// then reads Unassigned for the empty seats once the full row has landed.
func TestTicketDetails_NoPeopleClaimBeforeLoad(t *testing.T) {
	fake := newDetailFake(t)
	fake.types["Epics"] = detailAnchorFieldList()
	fake.rows["epicsByID"] = map[string]any{
		"id":    "d-1",
		"title": "People",
	}
	d := fake.newView()
	d.SetRow(map[string]any{"id": "d-1", "kind": "epics", "title": "People"})
	if _, ok := detailValueOf(d.shownMeta, "Owner"); ok {
		t.Error("Owner row shown while the fetch is held and the pushed row carries no owner, want it hidden")
	}
	if _, ok := detailValueOf(d.shownMeta, "Assignee"); ok {
		t.Error("Assignee row shown while the fetch is held and the pushed row carries no assignee, want it hidden")
	}
	pumpDetail(t, d, func() bool { return d.loaded })
	if got, ok := detailValueOf(d.shownMeta, "Assignee"); !ok || got != "Unassigned" {
		t.Errorf("Assignee = %q (found %v), want Unassigned after the fetch lands with no assignee", got, ok)
	}
	if got, ok := detailValueOf(d.shownMeta, "Owner"); !ok || got != "Unassigned" {
		t.Errorf("Owner = %q (found %v), want Unassigned after the fetch lands with no owner", got, ok)
	}
}

// TestTicketDetails_LayoutFitsContent checks the view fits its content: a
// 120-character title wraps onto more than one line inside the view at
// 600 px wide, the field section has zero height with no kind fields, and
// no descendant of the view scrolls on its own.
func TestTicketDetails_LayoutFitsContent(t *testing.T) {
	fake := newDetailFake(t)
	fake.types["Epics"] = detailAnchorFieldList()
	title := strings.Repeat("Word ", 24) // 120 characters
	fake.rows["epicsByID"] = map[string]any{"id": "d-1", "title": title}
	d := fake.newView()
	d.SetRow(map[string]any{"id": "d-1", "kind": "epics", "title": title})
	pumpDetail(t, d, func() bool { return d.loaded })

	nat := d.Measure(render.Constraints{MaxW: 600, MaxH: 1 << 20})
	d.Layout(render.Rect{W: 600, H: nat.H})

	titleLabel, _ := core.FindByID(d, "td-title").(*inputs.Label)
	if titleLabel == nil {
		t.Fatal("td-title missing")
	}
	probe := inputs.NewLabel("probe", title)
	probe.Typography = theme.UITextStyleTitle
	oneLine := probe.Measure(render.Constraints{MaxW: 1 << 20, MaxH: 1 << 20})
	tb := titleLabel.Bounds()
	if tb.H <= oneLine.H {
		t.Errorf("title height %d, want more than one line (%d) for a 120-character title", tb.H, oneLine.H)
	}
	if tb.Bottom() > nat.H {
		t.Errorf("title bottom %d beyond the view's height %d", tb.Bottom(), nat.H)
	}

	grid, _ := core.FindByID(d, "td-fields").(*inputs.Container)
	if grid == nil {
		t.Fatal("td-fields missing")
	}
	if grid.Bounds().H != 0 {
		t.Errorf("field section height %d, want 0 with no kind fields", grid.Bounds().H)
	}

	var walk func(w core.Widget, path string)
	walk = func(w core.Widget, path string) {
		for _, kid := range w.Children() {
			if kid == nil {
				continue
			}
			switch k := kid.(type) {
			case *inputs.Container:
				if k.ScrollsX() || k.ScrollsY() {
					t.Errorf("container %s scrolls on its own", path)
				}
			case *editors.Editor:
				if k.MaxRows > 0 {
					t.Errorf("editor %s caps its rows and scrolls internally", path)
				}
			}
			walk(kid, path+"/"+widgetID(kid))
		}
	}
	walk(d, "ticket-details")
}

// edgeFixture builds the view the left-edge and heading-gap tests measure:
// a title, two short fields, two long-text sections and a description. Text
// starts with low-bearing letters so first-glyph ink reflects the layout,
// not the letterform.
func edgeFixture(t *testing.T) *TicketDetails {
	t.Helper()
	fake := newDetailFake(t)
	fake.types["Epics"] = []detailFieldInfo{
		{Name: "id", Type: "UUID", Kind: "SCALAR"},
		{Name: "title", Type: "String", Kind: "SCALAR"},
		{Name: "execTier", Type: "String", Kind: "SCALAR"},
		{Name: "repo", Type: "String", Kind: "SCALAR"},
		{Name: "notes", Type: "String", Kind: "SCALAR"},
		{Name: "review", Type: "String", Kind: "SCALAR"},
	}
	title := "Build the detail column for the tickets page"
	fake.rows["epicsByID"] = map[string]any{
		"id":          "d-1",
		"title":       title,
		"execTier":    "tier-1",
		"repo":        "garnish",
		"notes":       strings.Repeat("New sections stack below the fields. ", 4),
		"review":      strings.Repeat("Reviewers read the diff before merge. ", 4),
		"description": "Lay the page out so one selection drives both panes.",
	}
	d := fake.newView()
	d.SetRow(map[string]any{"id": "d-1", "kind": "epics", "title": title})
	pumpDetail(t, d, func() bool { return d.loaded })
	nat := d.Measure(render.Constraints{MaxW: 600, MaxH: 1 << 20})
	d.Layout(render.Rect{W: 600, H: nat.H})
	return d
}

// edgeSections lists the laid-out long-text sections in order: one heading
// label and one text editor per section.
func edgeSections(t *testing.T, d *TicketDetails) ([]*inputs.Label, []*editors.Editor) {
	t.Helper()
	long, _ := core.FindByID(d, "td-long").(*inputs.Container)
	if long == nil {
		t.Fatal("td-long missing")
	}
	var titles []*inputs.Label
	var texts []*editors.Editor
	for _, kid := range long.Children() {
		sec, _ := kid.(*inputs.Container)
		if sec == nil || !sec.Base().IsVisible() {
			continue
		}
		for _, gk := range sec.Children() {
			switch g := gk.(type) {
			case *inputs.Label:
				titles = append(titles, g)
			case *editors.Editor:
				texts = append(texts, g)
			}
		}
	}
	if len(titles) != len(texts) {
		t.Fatalf("sections: %d headings, %d texts", len(titles), len(texts))
	}
	return titles, texts
}

// edgeLime is the backdrop the left-edge test paints under the view so every
// text pixel stands out.
type edgeLime struct{}

func (edgeLime) RGBA() (r, g, b, a uint32) { return 0, 0xFFFF, 0, 0xFFFF }

// inkX scans a widget's laid-out band top to bottom and returns the x of the
// first pixel that is neither the lime backdrop nor the near-white page
// fill: the left edge of the widget's first text glyph.
func inkX(img *image.RGBA, r render.Rect) int {
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			c := img.RGBAAt(x, y)
			rr, gg, bb := int(c.R), int(c.G), int(c.B)
			if !((gg > 200 && rr < 60 && bb < 60) || (rr > 220 && gg > 215 && bb > 225)) {
				return x
			}
		}
	}
	return -1
}

// TestTicketDetails_OneLeftEdge checks the view has one left edge: at 600 px
// wide, the title, the first field label, each section heading, each
// section's first text glyph and the description's first text glyph start at
// the same x within 1 px.
func TestTicketDetails_OneLeftEdge(t *testing.T) {
	withTheme(t)
	d := edgeFixture(t)
	surf := canvas.NewCPUSurface(600, d.Bounds().H+8)
	surf.FillRect(image.Rect(0, 0, 600, d.Bounds().H+8), edgeLime{})
	d.Draw(surf)
	img := surf.Image()

	title, _ := core.FindByID(d, "td-title").(*inputs.Label)
	fieldLabel, _ := core.FindByID(d, "td-field-label").(*inputs.Label)
	description, _ := core.FindByID(d, "td-description").(*editors.Editor)
	secTitles, secTexts := edgeSections(t, d)
	if title == nil || fieldLabel == nil || description == nil {
		t.Fatal("fixture missing the title, a field label or the description")
	}
	if len(secTitles) != 2 || len(secTexts) != 2 {
		t.Fatalf("fixture has %d sections, want 2", len(secTitles))
	}

	type edge struct {
		name string
		x    int
	}
	edges := []edge{
		{"title", inkX(img, title.Bounds())},
		{"first field label", inkX(img, fieldLabel.Bounds())},
	}
	for i, s := range secTitles {
		edges = append(edges, edge{fmt.Sprintf("section %d heading", i), inkX(img, s.Bounds())})
	}
	for i, s := range secTexts {
		edges = append(edges, edge{fmt.Sprintf("section %d text", i), inkX(img, s.Bounds())})
	}
	edges = append(edges, edge{"description text", inkX(img, description.Bounds())})

	lo, hi := edges[0].x, edges[0].x
	for _, e := range edges {
		if e.x < 0 {
			t.Errorf("%s: no ink in its band", e.name)
			continue
		}
		lo, hi = min(lo, e.x), max(hi, e.x)
	}
	if hi-lo > 1 {
		var names []string
		for _, e := range edges {
			names = append(names, fmt.Sprintf("%s x=%d", e.name, e.x))
		}
		t.Errorf("left edges spread %d px (%s), want within 1 px", hi-lo, strings.Join(names, ", "))
	}
}

// TestTicketDetails_TextSitsUnderHeading checks text sits tight under its
// heading: the gap from a section heading's bottom to its text's first line
// is at most 2 Space units, for the long sections and the description.
func TestTicketDetails_TextSitsUnderHeading(t *testing.T) {
	withTheme(t)
	d := edgeFixture(t)
	unit := theme.Active().Tokens.Space(theme.GapUnitTight)
	secTitles, secTexts := edgeSections(t, d)
	if len(secTitles) != 2 {
		t.Fatalf("fixture has %d sections, want 2", len(secTitles))
	}
	for i := range secTitles {
		gap := secTexts[i].Bounds().Y - secTitles[i].Bounds().Bottom()
		if gap < 0 || gap > 2*unit {
			t.Errorf("section %d: heading bottom to text top is %d px, want 0 to %d px (2 Space units)", i, gap, 2*unit)
		}
	}
	head, _ := core.FindByID(d, "td-description-heading").(*inputs.Label)
	desc, _ := core.FindByID(d, "td-description").(*editors.Editor)
	if head == nil || desc == nil {
		t.Fatal("fixture missing the description heading or editor")
	}
	if gap := desc.Bounds().Y - head.Bounds().Bottom(); gap < 0 || gap > 2*unit {
		t.Errorf("description: heading bottom to text top is %d px, want 0 to %d px (2 Space units)", gap, 2*unit)
	}
}

// TestTicketDetails_FakeStartsWithEmptyCaches proves forgetDetailCaches
// removes every entry cached for an endpoint — the root fields, the field
// order and each type's field list — while keeping another endpoint's
// entries. A stale Epics field list with no notes/review is exactly what a
// reused 127.0.0.1 port handed a later test before the fakes cleared the
// caches.
func TestTicketDetails_FakeStartsWithEmptyCaches(t *testing.T) {
	fake := newDetailFake(t)
	endpoint := fake.url
	detailRootCache.Store(endpoint, map[string]detailRootField{})
	detailOrderCache.Store(endpoint, map[string][]string{})
	detailFieldCache.Store(endpoint+"\x00"+"Epics", []detailFieldInfo{
		field("id", "UUID", "SCALAR"),
		field("status", "String", "SCALAR"),
	})
	other := endpoint + "-other"
	detailFieldCache.Store(other+"\x00"+"Epics", []detailFieldInfo{
		field("notes", "String", "SCALAR"),
		field("review", "String", "SCALAR"),
	})

	forgetDetailCaches(endpoint)

	if _, ok := detailRootCache.Load(endpoint); ok {
		t.Error("detailRootCache still holds an entry for the endpoint")
	}
	if _, ok := detailOrderCache.Load(endpoint); ok {
		t.Error("detailOrderCache still holds an entry for the endpoint")
	}
	if _, ok := detailFieldCache.Load(endpoint + "\x00" + "Epics"); ok {
		t.Error("detailFieldCache still holds an Epics entry for the endpoint")
	}
	if _, ok := detailFieldCache.Load(other + "\x00" + "Epics"); !ok {
		t.Error("forgetDetailCaches dropped an entry for a different endpoint")
	}
}

// widgetID names a widget for failure messages.
func widgetID(w core.Widget) string {
	if b, ok := w.(interface{ ID() string }); ok {
		return b.ID()
	}
	return fmt.Sprintf("%T", w)
}

// The number a ticket's title already says is not a field too; Created and
// Updated leave with the head, because the host's history has them.
func TestTicketDetails_LeavesOutWhatTheHostShows(t *testing.T) {
	for _, c := range []struct {
		field string
		value any
		title string
		want  bool
	}{
		{"epicNumber", 1269.0, "Epic 1269 — Backups", true},
		{"taskNumber", 4.0, "Epic 1190.4 — Tasks", true},
		{"epicNumber", 126.0, "Epic 1269 — Backups", false},
		{"level", 1269.0, "Epic 1269 — Backups", false},
		{"epicNumber", nil, "Epic 1269 — Backups", false},
	} {
		if got := detailNumberInTitle(c.field, c.value, c.title); got != c.want {
			t.Errorf("detailNumberInTitle(%s, %v, %q) = %v, want %v", c.field, c.value, c.title, got, c.want)
		}
	}
	fake := newDetailFake(t)
	fake.types["Epics"] = detailAnchorFieldList()
	fake.rows["epicsByID"] = map[string]any{"id": "d-1", "title": "T", "createdAt": "2026-10-27T09:40:00Z", "updatedAt": "2026-10-28T09:40:00Z"}
	d := fake.newView()
	d.SetHeadShown(false)
	d.SetRow(map[string]any{"id": "d-1", "kind": "epics", "title": "T", "createdAt": "2026-10-27T09:40:00Z"})
	pumpDetail(t, d, func() bool { return d.loaded })
	for _, label := range []string{"Created", "Updated"} {
		if _, ok := detailValueOf(d.shownMeta, label); ok {
			t.Errorf("%s shown with SetHeadShown(false), want it in the history only", label)
		}
	}
}
