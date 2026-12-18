package pages

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/garnish/app/models"
	"example.com/garnish/app/notify"
	"example.com/garnish/app/ops"
	"example.com/garnish/app/server/schemaadmin"
	"example.com/garnish/cards"
	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// schemaTestServer is a fake omni schema backend: a fragment listing plus
// canned plan/apply results, recording every plan/apply body for assertion.
type schemaTestServer struct {
	*httptest.Server
	mu          sync.Mutex
	frags       []schemaadmin.FragmentInfo
	plan        schemaadmin.Result
	apply       schemaadmin.Result
	planCalls   int
	applyCalls  int
	planBodies  []string
	applyBodies []string
	fragCalls   int
	// arrivals counts every request; gate, while set, holds each one in its
	// handler (holdRequests / releaseRequests).
	arrivals int
	gate     chan struct{}
}

func newSchemaTestServer(t *testing.T, frags []schemaadmin.FragmentInfo, plan, apply schemaadmin.Result) *schemaTestServer {
	t.Helper()
	s := &schemaTestServer{frags: frags, plan: plan, apply: apply}
	mux := http.NewServeMux()
	mux.HandleFunc("/schema/fragments", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.fragCalls++
		s.mu.Unlock()
		_ = json.NewEncoder(w).Encode(s.frags)
	})
	mux.HandleFunc("/schema/plan", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			DSL      string `json:"dsl"`
			Fragment string `json:"fragment"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		s.mu.Lock()
		s.planCalls++
		s.planBodies = append(s.planBodies, body.DSL)
		s.mu.Unlock()
		_ = json.NewEncoder(w).Encode(s.plan)
	})
	mux.HandleFunc("/schema/apply", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			DSL      string `json:"dsl"`
			Fragment string `json:"fragment"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		s.mu.Lock()
		s.applyCalls++
		s.applyBodies = append(s.applyBodies, body.DSL)
		s.mu.Unlock()
		_ = json.NewEncoder(w).Encode(s.apply)
	})
	mux.HandleFunc("/schema/dsl", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("table Orders { id uuid pk }\n"))
	})
	mux.HandleFunc("/schema/describe", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(schemaadmin.DescribeResponse{
			Tables: []schemaadmin.TableDesc{
				{Name: "Orders", Fields: []schemaadmin.FieldDesc{
					{Name: "id", Type: "uuid", PK: true},
					{Name: "title", Type: "text"},
				}},
			},
		})
	})
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.arrivals++
		gate := s.gate
		s.mu.Unlock()
		if gate != nil {
			<-gate // a slow server: answer only once the test lets it
		}
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(s.Server.Close)
	// Cleanups run last-first: release any held request before Close waits
	// for the handlers.
	t.Cleanup(s.releaseRequests)
	return s
}

// holdRequests makes the server slow: every request from now on waits in
// its handler until releaseRequests.
func (s *schemaTestServer) holdRequests() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.gate == nil {
		s.gate = make(chan struct{})
	}
}

// releaseRequests answers every held request and stops holding new ones.
func (s *schemaTestServer) releaseRequests() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.gate != nil {
		close(s.gate)
		s.gate = nil
	}
}

// requestCount is how many requests have reached the server, held or not.
func (s *schemaTestServer) requestCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.arrivals
}

// waitDesigner pumps the designer's frames until cond holds, failing after
// ten seconds.
func waitDesigner(t *testing.T, d *Designer, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		d.Update()
		if cond() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// waitSchemaEdits pumps frames until no schema edit is in flight.
func waitSchemaEdits(t *testing.T, d *Designer) {
	t.Helper()
	waitDesigner(t, d, "the schema edits to finish", func() bool { return len(d.schemaEditsBusy) == 0 })
}

// queuedUI is how many closures wait for the designer's next frame.
func queuedUI(d *Designer) int {
	d.uiMu.Lock()
	defer d.uiMu.Unlock()
	return len(d.uiQueue)
}

// heldFrame runs one designer frame while the server holds every request,
// and fails when the frame does not finish promptly: a frame that sent a
// request would wait on the server.
func heldFrame(t *testing.T, s *schemaTestServer, d *Designer) {
	t.Helper()
	s.holdRequests()
	done := make(chan struct{})
	go func() {
		defer close(done)
		d.Update()
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("a designer frame waited on the server: a schema request ran on the UI goroutine")
	}
}

// lastNote is the last note on topic, and whether there was one.
func lastNote(notes []notify.Note, topic string) (notify.Note, bool) {
	for i := len(notes) - 1; i >= 0; i-- {
		if notes[i].Topic == topic {
			return notes[i], true
		}
	}
	return notify.Note{}, false
}

// useSchemaTestServer points app settings at s for the duration of the test,
// in an isolated config directory.
func useSchemaTestServer(t *testing.T, s *schemaTestServer) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	settings := map[string]string{
		"serverURL": s.URL + "/query",
		"apiKey":    "test-token",
	}
	body, err := json.Marshal(settings)
	if err != nil {
		t.Fatal(err)
	}
	cfgDir := filepath.Join(dir, "garnish")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "settings.json"), body, 0o644); err != nil {
		t.Fatal(err)
	}
}

const schemaTestOrdersDSL = `table Orders {
  id  uuid  pk  default(gen_random_uuid())
  title  text
  @timestamps
}
`

func schemaTestFrags() []schemaadmin.FragmentInfo {
	return []schemaadmin.FragmentInfo{
		{Name: "core", Kind: "core", DSL: "table Groups {\n  id uuid pk\n}\n", CanAlter: false},
		{Name: "group:G", Kind: "group", DSL: schemaTestOrdersDSL, CanAlter: true},
	}
}

// schemaTestDoc builds a canvas document with one server-bound Tree.
func schemaTestDoc() *models.Document {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Tree", ID: "grid", Props: map[string]interface{}{
		"Columns": []interface{}{
			map[string]interface{}{"Title": "Title", "CellType": "Label"},
		},
	}})
	doc.Datasets = []models.Dataset{{
		Name:    "grid",
		Target:  "grid",
		Op:      ops.TableQuery{Field: "orders"},
		Columns: []models.ColumnBinding{{Field: "title"}},
	}}
	return doc
}

func schemaTestDesigner(t *testing.T, doc *models.Document) *Designer {
	t.Helper()
	prev := dispatch.SetActiveDispatcher(dispatch.NewDispatcher())
	t.Cleanup(func() { dispatch.SetActiveDispatcher(prev) })
	d := newTestDesigner(t)
	d.Layout(render.Rect{X: 0, Y: 0, W: 1400, H: 900})
	d.canvas = widgets.NewCanvas(d.registry, doc, func(string) {}, func() {})
	return d
}

// Only a fragment the listing marks canAlter gates the actions: core tables
// never qualify, unknown tables map nowhere.
func TestAlterableFragmentGating(t *testing.T) {
	s := newSchemaTestServer(t, schemaTestFrags(),
		schemaadmin.Result{NoOp: true}, schemaadmin.Result{Reloaded: true})
	useSchemaTestServer(t, s)
	d := newTestDesigner(t)

	ft, ok := d.alterableFragment("orders")
	if !ok {
		t.Fatal("orders in an alterable fragment did not qualify")
	}
	if ft.fragment != "group:G" || ft.dslName != "Orders" {
		t.Errorf("fragment = %+v, want group:G/Orders", ft)
	}
	if _, ok := d.alterableFragment("groups"); ok {
		t.Error("core table groups qualified as alterable")
	}
	if _, ok := d.alterableFragment("nope"); ok {
		t.Error("unknown table qualified as alterable")
	}
	if !d.anyAlterableFragment() {
		t.Error("anyAlterableFragment = false with an alterable fragment")
	}
	opts := d.referenceTableOptions("group:G")
	if len(opts) == 0 || opts[0] != "groups" {
		t.Errorf("reference options = %v, want core tables first", opts)
	}
	found := false
	for _, o := range opts {
		if o == "orders" {
			found = true
		}
	}
	if !found {
		t.Errorf("reference options = %v, want the same-fragment table", opts)
	}
}

// Without a data token there is no listing and no action — never a dead
// control.
func TestSchemaFragmentsNoToken(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	d := newTestDesigner(t)
	if frags := d.schemaFragments(); len(frags) != 0 {
		t.Fatalf("fragments = %v, want none without a token", frags)
	}
	if d.anyAlterableFragment() {
		t.Error("anyAlterableFragment = true without a token")
	}
}

// Adding a column patches the fragment and appends the binding plus the
// authored map in one commit.
func TestApplySchemaPatchAddColumn(t *testing.T) {
	plan := schemaadmin.Result{Steps: []schemaadmin.Step{{Description: "add column priority"}}}
	s := newSchemaTestServer(t, schemaTestFrags(), plan, schemaadmin.Result{Reloaded: true})
	useSchemaTestServer(t, s)
	doc := schemaTestDoc()
	d := schemaTestDesigner(t, doc)

	form := cards.NewColumnSchemaForm()
	form.SetValues(cards.ColumnSchemaValues{Name: "Priority", Type: "int", Default: "3", Required: true})
	d.addSchemaColumn("grid", form)
	waitSchemaEdits(t, d)

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.applyCalls != 1 {
		t.Fatalf("apply calls = %d, want 1", s.applyCalls)
	}
	if !strings.Contains(s.applyBodies[0], "priority  int  default(3)") {
		t.Errorf("applied DSL lacks the new line:\n%s", s.applyBodies[0])
	}
	ds := datasetForTarget(doc, "grid")
	if len(ds.Columns) != 2 || ds.Columns[1].Field != "priority" {
		t.Fatalf("bindings = %+v, want title + priority", ds.Columns)
	}
	maps := colMaps(doc.FindByID("grid"))
	if len(maps) != 2 {
		t.Fatalf("authored maps = %v, want 2", maps)
	}
	// The apply invalidated the fragment cache (the post-apply hook pass
	// refetched it): the initial resolution plus the refill is two hits.
	if s.fragCalls < 2 {
		t.Errorf("fragment listing hits = %d, want at least 2 (resolve + post-apply refetch)", s.fragCalls)
	}
}

// A clean no-op plan still wires the widget side: the server already serves
// the shape, so the Table catches up without an apply.
func TestApplySchemaPatchNoOpWiresWidget(t *testing.T) {
	s := newSchemaTestServer(t, schemaTestFrags(),
		schemaadmin.Result{NoOp: true}, schemaadmin.Result{Reloaded: true})
	useSchemaTestServer(t, s)
	doc := schemaTestDoc()
	d := schemaTestDesigner(t, doc)

	form := cards.NewColumnSchemaForm()
	form.SetValues(cards.ColumnSchemaValues{Name: "Priority", Type: "int"})
	d.addSchemaColumn("grid", form)
	waitSchemaEdits(t, d)

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.applyCalls != 0 {
		t.Fatalf("apply calls = %d, want 0 on a no-op plan", s.applyCalls)
	}
	if ds := datasetForTarget(doc, "grid"); len(ds.Columns) != 2 {
		t.Fatalf("bindings = %+v, want the widget half wired on no-op", ds.Columns)
	}
}

// Renaming from the header rewrites the binding and the title and records
// the column-rename directive — a pure rename, no drop.
func TestRenameSchemaColumnFromHeader(t *testing.T) {
	plan := schemaadmin.Result{Steps: []schemaadmin.Step{{Description: "rename column title to subject"}}}
	s := newSchemaTestServer(t, schemaTestFrags(), plan, schemaadmin.Result{Reloaded: true})
	useSchemaTestServer(t, s)
	doc := schemaTestDoc()
	d := schemaTestDesigner(t, doc)

	d.renameSchemaColumnFromHeader("grid", 0, "Subject")
	waitSchemaEdits(t, d)

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.applyCalls != 1 {
		t.Fatalf("apply calls = %d, want 1", s.applyCalls)
	}
	body := s.applyBodies[0]
	if !strings.Contains(body, "column title subject") {
		t.Errorf("applied DSL lacks the rename directive:\n%s", body)
	}
	if strings.Contains(body, "drop column") || strings.Contains(strings.ToLower(body), "drop") {
		t.Errorf("rename planned a drop:\n%s", body)
	}
	if ds := datasetForTarget(doc, "grid"); ds.Columns[0].Field != "subject" {
		t.Errorf("binding = %q, want subject", ds.Columns[0].Field)
	}
}

// A title that normalises onto the current identifier only relabels the
// header — no plan per keystroke or per case tweak.
func TestRenameSchemaColumnTitleOnly(t *testing.T) {
	s := newSchemaTestServer(t, schemaTestFrags(),
		schemaadmin.Result{NoOp: true}, schemaadmin.Result{Reloaded: true})
	useSchemaTestServer(t, s)
	doc := schemaTestDoc()
	d := schemaTestDesigner(t, doc)

	d.renameSchemaColumnFromHeader("grid", 0, "Title!")

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.planCalls != 0 || s.applyCalls != 0 {
		t.Fatalf("plan/apply calls = %d/%d, want 0/0 for a relabel", s.planCalls, s.applyCalls)
	}
	maps := colMaps(doc.FindByID("grid"))
	if got := entryString(maps, 0, "Title"); got != "Title!" {
		t.Errorf("header title = %q, want Title!", got)
	}
}

// "Delete from server…" always confirms with the plan steps; confirming
// drops the field line server-side and the binding plus column locally.
func TestRemoveSchemaColumnConfirmsAndDrops(t *testing.T) {
	plan := schemaadmin.Result{
		Steps:       []schemaadmin.Step{{Description: "drop column title", SQL: "alter table …", Destructive: true}},
		Destructive: true,
	}
	s := newSchemaTestServer(t, schemaTestFrags(), plan, schemaadmin.Result{Reloaded: true})
	useSchemaTestServer(t, s)
	doc := schemaTestDoc()
	d := schemaTestDesigner(t, doc)

	d.removeSchemaColumn("grid", 0)

	// The confirm is modal, not blocking: drive the OK button like a click
	// once the plan has come back.
	waitDesigner(t, d, "the delete confirm", func() bool { return d.schemaHooks().confirmDlg != nil })
	dlg := d.schemaHooks().confirmDlg
	if !dlg.IsOpen() {
		t.Fatal("no confirm dialog for a destructive delete")
	}
	ok, _ := core.FindByID(dlg, "schema-confirm-ok").(*inputs.Button)
	if ok == nil {
		t.Fatal("no confirm button in the delete dialog")
	}
	ok.TriggerClick()
	waitSchemaEdits(t, d)

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.applyCalls != 1 {
		t.Fatalf("apply calls = %d, want 1 after confirm", s.applyCalls)
	}
	if strings.Contains(s.applyBodies[0], "title  text") {
		t.Errorf("applied DSL still declares title:\n%s", s.applyBodies[0])
	}
	if ds := datasetForTarget(doc, "grid"); len(ds.Columns) != 0 {
		t.Errorf("bindings = %+v, want none after delete", ds.Columns)
	}
	if maps := colMaps(doc.FindByID("grid")); len(maps) != 0 {
		t.Errorf("authored maps = %v, want none after delete", maps)
	}
}

// Hiding a column touches binding and widget only — the server never hears
// about it.
func TestHideSchemaColumnLeavesServerAlone(t *testing.T) {
	s := newSchemaTestServer(t, schemaTestFrags(),
		schemaadmin.Result{NoOp: true}, schemaadmin.Result{Reloaded: true})
	useSchemaTestServer(t, s)
	doc := schemaTestDoc()
	d := schemaTestDesigner(t, doc)

	d.hideSchemaColumn("grid", 0)

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.planCalls != 0 || s.applyCalls != 0 {
		t.Fatalf("plan/apply calls = %d/%d, want 0/0 for a hide", s.planCalls, s.applyCalls)
	}
	if ds := datasetForTarget(doc, "grid"); len(ds.Columns) != 0 {
		t.Errorf("bindings = %+v, want none after hide", ds.Columns)
	}
}

// The load-time check marks a used field the live schema no longer carries,
// and stays silent while the schema is unreachable.
func TestColumnBadgeMissing(t *testing.T) {
	doc := schemaTestDoc()
	ct := NewConfigureBinding()
	ct.nodeID = "grid"
	ct.cx = bindingContext{
		doc: func() *models.Document { return doc },
		columnsMeta: func(table string) []schemaColumn {
			if table != "orders" {
				return nil
			}
			return []schemaColumn{{Name: "title", Base: "text"}}
		},
	}
	if got := ct.columnBadge("title"); got != "text" {
		t.Errorf("badge(title) = %q, want text", got)
	}
	if got := ct.columnBadge("gone"); got != "missing" {
		t.Errorf("badge(gone) = %q, want missing", got)
	}
	ct.cx.columnsMeta = nil
	if got := ct.columnBadge("gone"); got != "" {
		t.Errorf("badge(gone) offline = %q, want no mark without a schema", got)
	}
}

// Opening a page whose bindings drifted from the server names the count and
// points at the wizard; a page that opens clean says nothing.
func TestWarnStaleBindings(t *testing.T) {
	s := newSchemaTestServer(t, schemaTestFrags(),
		schemaadmin.Result{NoOp: true}, schemaadmin.Result{Reloaded: true})
	useSchemaTestServer(t, s)

	doc := schemaTestDoc()
	doc.Datasets[0].Columns = []models.ColumnBinding{{Field: "title"}, {Field: "gone"}}
	d := schemaTestDesigner(t, doc)
	var notes []notify.Note
	d.SubscribeNotified(func(n notify.Note) { notes = append(notes, n) })

	d.warnStaleBindings()
	if len(notes) != 1 || notes[0].Kind != notify.Warning || notes[0].Topic != "schema-drift" ||
		!strings.Contains(notes[0].Text, "1 bound column") {
		t.Fatalf("notes = %v, want the stale-column warning", notes)
	}

	doc.Datasets[0].Columns = []models.ColumnBinding{{Field: "title"}}
	d2 := schemaTestDesigner(t, doc)
	var clean []notify.Note
	d2.SubscribeNotified(func(n notify.Note) { clean = append(clean, n) })
	d2.warnStaleBindings()
	if len(clean) != 0 {
		t.Fatalf("notes = %v, want silence for a clean page", clean)
	}
}

// The Source step's "New server table" action shows only with an alterable
// fragment, and fires its subscriber on click.
func TestBindSourcePanelNewTableAction(t *testing.T) {
	p := cards.NewBindSourcePanel(cards.BindEnv{})
	if p == nil {
		t.Fatal("no panel")
	}
	fired := 0
	p.SubscribeNewTable(func() { fired++ })
	p.SetNewTableVisible(true)
	btn, _ := core.FindByID(p, "NewServerTable").(*inputs.Button)
	if btn == nil {
		t.Fatal("new-table button absent from the panel")
	}
	if !btn.IsVisible() {
		t.Fatal("new-table button hidden after SetNewTableVisible(true)")
	}
	btn.TriggerClick()
	if fired != 1 {
		t.Fatalf("clicks fired = %d, want 1", fired)
	}
	p.SetNewTableVisible(false)
	if btn.IsVisible() {
		t.Error("new-table button visible after SetNewTableVisible(false)")
	}
}

// A schema edit against a slow server leaves the UI goroutine free: the call
// returns at once, every frame finishes while the server holds its answers
// (heldFrame fails a frame that waits on a request), a second edit of the
// same table is refused without a request, and the outcome replaces the
// progress toast on the table's topic once the server answers. The widget
// commit and the header-hook pass after the apply read caches the apply
// round refilled, so the frame that commits sends no request either.
func TestSchemaEditLeavesUIGoroutineFree(t *testing.T) {
	plan := schemaadmin.Result{Steps: []schemaadmin.Step{{Description: "add column priority"}}}
	s := newSchemaTestServer(t, schemaTestFrags(), plan, schemaadmin.Result{Reloaded: true})
	useSchemaTestServer(t, s)
	doc := schemaTestDoc()
	d := schemaTestDesigner(t, doc)
	d.ensureSchemaColumnHooks() // the canvas load fills the fragment cache the header actions read
	var notes []notify.Note
	d.SubscribeNotified(func(n notify.Note) { notes = append(notes, n) })

	s.holdRequests()
	form := cards.NewColumnSchemaForm()
	form.SetValues(cards.ColumnSchemaValues{Name: "Priority", Type: "int"})
	sent := s.requestCount()
	start := time.Now()
	d.addSchemaColumn("grid", form)
	if took := time.Since(start); took > time.Second {
		t.Fatalf("addSchemaColumn took %v against a held server: it waited on a request", took)
	}
	// The edit's first request (the fragment text) is held in the server.
	for deadline := time.Now().Add(10 * time.Second); s.requestCount() == sent; time.Sleep(2 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the edit sent no request")
		}
	}
	for i := 0; i < 5; i++ {
		heldFrame(t, s, d)
	}
	if n, ok := lastNote(notes, "schema:Orders"); !ok || n.Kind != notify.Progress {
		t.Fatalf("schema:Orders note = %+v (found %v), want a Progress toast while the server is held", n, ok)
	}
	if ds := datasetForTarget(doc, "grid"); len(ds.Columns) != 1 {
		t.Fatalf("bindings = %+v, want nothing committed before the server answers", ds.Columns)
	}

	before := s.requestCount()
	other := cards.NewColumnSchemaForm()
	other.SetValues(cards.ColumnSchemaValues{Name: "Due", Type: "text"})
	d.addSchemaColumn("grid", other)
	d.openAddSchemaColumnDialog("grid")
	if got := s.requestCount(); got != before {
		t.Fatalf("requests = %d after a second edit of a busy table, want %d", got, before)
	}
	if n, ok := lastNote(notes, "schema-busy:Orders"); !ok || n.Kind != notify.Info {
		t.Fatalf("busy note = %+v (found %v), want an Info note saying the table is busy", n, ok)
	}
	if n, _ := lastNote(notes, "schema:Orders"); n.Kind != notify.Progress {
		t.Fatalf("schema:Orders note = %+v, want the busy refusal to leave the progress toast alone", n)
	}

	// Let each server round finish, then run the frame that takes its
	// outcome with the server held again.
	for rounds := 0; len(d.schemaEditsBusy) > 0; rounds++ {
		if rounds == 5 {
			t.Fatal("the edit did not finish in five rounds")
		}
		s.releaseRequests()
		deadline := time.Now().Add(10 * time.Second)
		for queuedUI(d) == 0 {
			if time.Now().After(deadline) {
				t.Fatal("no outcome came back from the server round")
			}
			time.Sleep(2 * time.Millisecond)
		}
		heldFrame(t, s, d)
	}
	s.releaseRequests()

	s.mu.Lock()
	applies := s.applyCalls
	s.mu.Unlock()
	if applies != 1 {
		t.Fatalf("apply calls = %d, want 1", applies)
	}
	ds := datasetForTarget(doc, "grid")
	if len(ds.Columns) != 2 || ds.Columns[1].Field != "priority" {
		t.Fatalf("bindings = %+v, want title + priority", ds.Columns)
	}
	if n, _ := lastNote(notes, "schema:Orders"); n.Kind != notify.Success {
		t.Fatalf("schema:Orders note = %+v, want the Success outcome to replace the progress toast", n)
	}
	if _, ok := d.schemaHooks().hooks["grid"]; !ok {
		t.Error("the header hooks are gone after the commit")
	}
}

// Cancelling the delete confirm ends the edit: nothing is applied, the
// progress toast is gone, and the table takes a new edit. The Cancel button
// ends it at once; Escape (the dialog closing itself) on the next frame.
func TestRemoveSchemaColumnCancelFreesTable(t *testing.T) {
	plan := schemaadmin.Result{
		Steps:       []schemaadmin.Step{{Description: "drop column title", Destructive: true}},
		Destructive: true,
	}
	s := newSchemaTestServer(t, schemaTestFrags(), plan, schemaadmin.Result{Reloaded: true})
	useSchemaTestServer(t, s)
	doc := schemaTestDoc()
	d := schemaTestDesigner(t, doc)
	var notes []notify.Note
	d.SubscribeNotified(func(n notify.Note) { notes = append(notes, n) })

	for attempt := 0; attempt < 2; attempt++ {
		d.removeSchemaColumn("grid", 0)
		waitDesigner(t, d, "the delete confirm", func() bool { return d.schemaHooks().confirmDlg != nil })
		dlg := d.schemaHooks().confirmDlg
		if attempt == 0 {
			cancel, _ := core.FindByID(dlg, "schema-confirm-cancel").(*inputs.Button)
			if cancel == nil {
				t.Fatal("no cancel button in the delete dialog")
			}
			cancel.TriggerClick()
		} else {
			dlg.Close() // what Escape and a backdrop click do
			d.Update()
		}
		if len(d.schemaEditsBusy) != 0 {
			t.Fatalf("attempt %d: busy tables = %v after cancel, want none", attempt, d.schemaEditsBusy)
		}
		if n, ok := lastNote(notes, "schema:Orders"); !ok || n.Text != "" {
			t.Fatalf("attempt %d: schema:Orders note = %+v, want the toast taken away", attempt, n)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.planCalls != 2 || s.applyCalls != 0 {
		t.Fatalf("plan/apply calls = %d/%d, want 2/0", s.planCalls, s.applyCalls)
	}
	if ds := datasetForTarget(doc, "grid"); len(ds.Columns) != 1 {
		t.Fatalf("bindings = %+v, want the column kept after cancel", ds.Columns)
	}
}

// When the person switches to another page while the server answers, the
// schema change stands but the widget half is not written into whichever
// page is open now; the outcome says so.
func TestSchemaEditOutcomeAfterPageSwitch(t *testing.T) {
	plan := schemaadmin.Result{Steps: []schemaadmin.Step{{Description: "add column priority"}}}
	s := newSchemaTestServer(t, schemaTestFrags(), plan, schemaadmin.Result{Reloaded: true})
	useSchemaTestServer(t, s)
	doc := schemaTestDoc()
	d := schemaTestDesigner(t, doc)
	d.ensureSchemaColumnHooks() // the canvas load fills the fragment cache the header actions read
	var notes []notify.Note
	d.SubscribeNotified(func(n notify.Note) { notes = append(notes, n) })

	s.holdRequests()
	form := cards.NewColumnSchemaForm()
	form.SetValues(cards.ColumnSchemaValues{Name: "Priority", Type: "int"})
	d.addSchemaColumn("grid", form)
	if len(d.schemaEditsBusy) != 1 {
		t.Fatalf("busy tables = %v, want the edit started", d.schemaEditsBusy)
	}
	other := schemaTestDoc()
	d.canvas = widgets.NewCanvas(d.registry, other, func(string) {}, func() {})
	s.releaseRequests()
	waitSchemaEdits(t, d)

	for _, dd := range []*models.Document{doc, other} {
		if ds := datasetForTarget(dd, "grid"); len(ds.Columns) != 1 {
			t.Fatalf("bindings = %+v, want no page changed", ds.Columns)
		}
	}
	if n, _ := lastNote(notes, "schema:Orders"); n.Kind != notify.Warning || !strings.Contains(n.Text, "not updated") {
		t.Fatalf("schema:Orders note = %+v, want a Warning that the Table was not updated", n)
	}
}

// An outcome finds its column again when the columns moved while the server
// answered.
func TestCurrentSchemaColumn(t *testing.T) {
	doc := schemaTestDoc()
	doc.Datasets[0].Columns = []models.ColumnBinding{{Field: "due"}, {Field: "title"}, {Field: ""}}
	cases := []struct {
		col   int
		field string
		want  int
	}{
		{1, "title", 1}, // unmoved
		{0, "title", 1}, // moved
		{5, "title", 1}, // index gone, field still there
		{0, "gone", -1}, // field gone
		{2, "", 2},      // unbound, unmoved
		{0, "", -1},     // unbound, moved: not trusted
	}
	for _, c := range cases {
		if got := currentSchemaColumn(doc, "grid", c.col, c.field); got != c.want {
			t.Errorf("currentSchemaColumn(%d, %q) = %d, want %d", c.col, c.field, got, c.want)
		}
	}
}
