package databinding

import (
	"context"
	"encoding/json"
	"example.com/garnish/internal/testwait"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"example.com/garnish/app/server/gqlsource"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// The generated bindRecords method is the only place the record feature is
// assembled for real, and it is generated — so no test compiles it. These tests
// assemble the SAME pieces by hand, in the same order and with the same call
// shapes the emitter writes, against real widgets and a real HTTP server:
//
//	scopeRec := gqlsource.NewRecord(…)
//	scope.OnUpdate = scopeRec.Poll
//	databinding.AttachRecord(scope, databinding.BindRecord(databinding.RecordConfig{
//	    Source: scopeRec,
//	    Key:    func() string { … },
//	    Apply:  func(row map[string]any) { lbl.SetText(AsString(gqlsource.RecordValue(row, "title"))) },
//	}))
//
// What each layer does alone is covered elsewhere. What this covers is that the
// layers agree — the failure mode where every unit test passes and the form is
// blank.

// recordServer answers the by-id query with rows keyed by id, and records how
// many requests it saw.
type recordServer struct {
	*httptest.Server
	rows     map[string]string // id → JSON object (or "null")
	requests atomic.Int32
}

func newRecordServer(t *testing.T, queryField string, rows map[string]string) *recordServer {
	t.Helper()
	rs := &recordServer{rows: rows}
	rs.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Variables map[string]any `json:"variables"`
		}
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &req)
		rs.requests.Add(1)
		id, _ := req.Variables["id"].(string)
		row, ok := rs.rows[id]
		if !ok {
			row = "null"
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"data":{"%sByID":%s}}`, queryField, row)
	}))
	t.Cleanup(rs.Close)
	return rs
}

// detailForm is the widget shape a record scope drives: a container that pumps
// the source, holding the field widgets the Apply closure writes.
type detailForm struct {
	scope    *core.BaseWidget
	title    *inputs.Label
	owner    *inputs.Label
	archived *inputs.ButtonGroup
}

func newDetailForm() *detailForm {
	f := &detailForm{
		scope:    core.NewBaseWidget("detail-card"),
		title:    inputs.NewLabel("title", "Label1"), // the designer's placeholder
		owner:    inputs.NewLabel("owner-name", "Label2"),
		archived: inputs.NewSwitchGroup("archived", "Off", "On"),
	}
	f.scope.AddChild(f.title)
	f.scope.AddChild(f.owner)
	f.scope.AddChild(f.archived)
	return f
}

// pump runs the per-frame Update the app loop would, until cond holds. The
// source lands its fetches on Poll, which the scope container calls from
// OnUpdate — so nothing arrives without frames.
func (f *detailForm) pump(t *testing.T, cond func() bool) {
	t.Helper()
	testwait.UntilDo(t, 2*time.Second, "condition to hold", f.scope.Update, cond)
}

// bindForm wires the form the way the emitter does. key may be nil for a scope
// whose id arrives from its host.
func bindForm(t *testing.T, f *detailForm, endpoint string, key func() string) *gqlsource.RecordSource {
	t.Helper()
	src := gqlsource.NewRecord(gqlsource.RecordConfig{
		Endpoint: endpoint,
		Query:    "tickets",
		Fields:   []string{"title", "owner.name", "archived"},
	})
	f.scope.OnUpdate = src.Poll
	AttachRecord(f.scope, BindRecord(RecordConfig{
		Source: src,
		Key:    key,
		Apply: func(row map[string]any) {
			f.title.SetText(AsString(gqlsource.RecordValue(row, "title")))
			f.owner.SetText(AsString(gqlsource.RecordValue(row, "owner.name")))
			f.archived.SetSwitchOn(AsBool(gqlsource.RecordValue(row, "archived")))
		},
	}))
	t.Cleanup(func() { DetachRecord(f.scope) })
	return src
}

// The whole feature, end to end: a host points the scope at a row and the
// widgets show it — including a joined field, which crosses the projection, the
// server's nested response, and the dotted read.
func TestRecordE2E_HostDrivesTheFormAndTheWidgetsShowTheRow(t *testing.T) {
	srv := newRecordServer(t, "tickets", map[string]string{
		"t-1": `{"id":"t-1","title":"Dropdown hangs","archived":true,"owner":{"name":"Ada"}}`,
		"t-2": `{"id":"t-2","title":"Slow paint","archived":false,"owner":{"name":"Grace"}}`,
	})
	f := newDetailForm()
	bindForm(t, f, srv.URL, nil)

	SetRecordID(f.scope, "t-1")
	f.pump(t, func() bool { return f.title.Text == "Dropdown hangs" })

	if got := f.owner.Text; got != "Ada" {
		t.Errorf("owner = %q, want Ada — the joined field did not survive the round trip", got)
	}
	if !f.archived.SwitchOn() {
		t.Error("archived switch is off, want on")
	}

	// Moving to another row replaces every field, including the joined one.
	SetRecordID(f.scope, "t-2")
	f.pump(t, func() bool { return f.title.Text == "Slow paint" })
	if got := f.owner.Text; got != "Grace" {
		t.Errorf("owner = %q after moving rows, want Grace", got)
	}
	if f.archived.SwitchOn() {
		t.Error("archived switch stayed on from the previous row")
	}
}

// A form with no record yet must not show the placeholder text the designer
// typed into it. That text sits exactly where a value belongs and looks like
// one — a reusable detail widget is in this state on every single page load,
// until its host calls SetRecordID.
func TestRecordE2E_AFormWithNoRecordShowsNothing(t *testing.T) {
	srv := newRecordServer(t, "tickets", nil)
	f := newDetailForm()
	if f.title.Text != "Label1" {
		t.Fatalf("precondition: the placeholder is %q", f.title.Text)
	}

	bindForm(t, f, srv.URL, nil)

	if got := f.title.Text; got != "" {
		t.Errorf("title = %q on a form with no record — the designer's placeholder reads as data", got)
	}
	if n := srv.requests.Load(); n != 0 {
		t.Errorf("%d requests from a scope with no id, want 0", n)
	}
}

// Clearing the record blanks the form. Leaving the last row's values on screen
// is worse than showing nothing: there is no visual difference between "this
// row" and "the row you were last looking at".
func TestRecordE2E_ClearingBlanksTheForm(t *testing.T) {
	srv := newRecordServer(t, "tickets", map[string]string{
		"t-1": `{"id":"t-1","title":"Dropdown hangs","archived":true,"owner":{"name":"Ada"}}`,
	})
	f := newDetailForm()
	bindForm(t, f, srv.URL, nil)

	SetRecordID(f.scope, "t-1")
	f.pump(t, func() bool { return f.title.Text == "Dropdown hangs" })

	SetRecordID(f.scope, "")
	f.pump(t, func() bool { return f.title.Text == "" })
	if got := f.owner.Text; got != "" {
		t.Errorf("owner = %q after clearing, want empty", got)
	}
	if f.archived.SwitchOn() {
		t.Error("archived switch survived the clear")
	}
}

// An id with no row behind it — a deleted record, a stale link — blanks the form
// rather than leaving the previous row up. It is not an error, so nothing else
// will report it.
func TestRecordE2E_AMissingRowBlanksTheForm(t *testing.T) {
	srv := newRecordServer(t, "tickets", map[string]string{
		"t-1": `{"id":"t-1","title":"Dropdown hangs","archived":false,"owner":{"name":"Ada"}}`,
	})
	f := newDetailForm()
	bindForm(t, f, srv.URL, nil)

	SetRecordID(f.scope, "t-1")
	f.pump(t, func() bool { return f.title.Text == "Dropdown hangs" })

	SetRecordID(f.scope, "deleted-row")
	f.pump(t, func() bool { return f.title.Text == "" })
	if got := f.owner.Text; got != "" {
		t.Errorf("owner = %q for a row that does not exist, want empty", got)
	}
}

// A nullable foreign key comes back as a null relation object, not a missing
// one. Most schemas have one (an unassigned ticket), so a form that shows a
// joined field meets this on ordinary rows — and the dotted read has to walk
// into nothing and come back with nothing, rather than rendering "<nil>" or
// panicking on the type assertion.
func TestRecordE2E_ANullRelationReadsAsEmpty(t *testing.T) {
	srv := newRecordServer(t, "tickets", map[string]string{
		"t-1": `{"id":"t-1","title":"Unassigned","archived":false,"owner":null}`,
		"t-2": `{"id":"t-2","title":"Assigned","archived":false,"owner":{"name":"Ada"}}`,
	})
	f := newDetailForm()
	bindForm(t, f, srv.URL, nil)

	SetRecordID(f.scope, "t-2")
	f.pump(t, func() bool { return f.owner.Text == "Ada" })

	SetRecordID(f.scope, "t-1")
	f.pump(t, func() bool { return f.title.Text == "Unassigned" })
	if got := f.owner.Text; got != "" {
		t.Errorf("owner = %q for a row with no owner, want empty", got)
	}
}

// A foreign-key field holds an id and needs a list to resolve it against. The
// ORDER is the whole problem: the row lands first almost every time, so the
// combo's SetValue runs against an empty option list and settles on "nothing
// selected". The list arriving later has to put the value back, or the field
// stays blank on a row that plainly has an assignee.
func TestRecordE2E_AForeignKeyFieldShowsTheNameOnceItsOptionsLand(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &req)
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(req.Query, "usersByID") || strings.Contains(req.Query, "query Values") {
			// The option list, deliberately slower than the row.
			time.Sleep(30 * time.Millisecond)
			fmt.Fprint(w, `{"data":{"users":[{"id":"u-1","name":"Ada"},{"id":"u-2","name":"Grace"}]}}`)
			return
		}
		fmt.Fprint(w, `{"data":{"bugsByID":{"id":"b-1","assigneeId":"u-2"}}}`)
	}))
	t.Cleanup(srv.Close)

	scope := core.NewBaseWidget("bug")
	assignee := inputs.NewComboBox("assignee", nil)
	scope.AddChild(assignee)

	src := gqlsource.NewRecord(gqlsource.RecordConfig{
		Endpoint: srv.URL, Query: "bugs", Fields: []string{"assigneeId"},
	})
	scope.OnUpdate = src.Poll
	src.LoadOptions(gqlsource.ValueQuery{Table: "users", LabelField: "name"},
		func(o []gqlsource.Option) { assignee.SetOptionPairs(gqlsource.ComboOptions(o)) })
	AttachRecord(scope, BindRecord(RecordConfig{
		Source: src,
		Apply: func(row map[string]any) {
			assignee.SetValue(AsString(gqlsource.RecordValue(row, "assigneeId")))
		},
	}))
	t.Cleanup(func() { DetachRecord(scope) })

	SetRecordID(scope, "b-1")

	testwait.UntilDo(t, 3*time.Second, "the assignee option list to resolve Grace", scope.Update, func() bool {
		return assignee.Selected >= 0 && assignee.Options()[assignee.Selected] == "Grace"
	})
}

// The symptom when the option source is missing, pinned so it is diagnosable
// rather than mysterious: a ComboBox handed a uuid it cannot find in its (empty)
// option list resolves to "nothing selected", and its trigger paints the empty
// string. The control looks broken and the row looks empty, when in fact the
// value arrived correctly and there was simply nothing to render it as.
//
// This is the ComboBox behaving as designed. It is here so the next person who
// sees three blank combos on a populated row looks at the binding's Options,
// not at the widget.
func TestRecordE2E_AForeignKeyFieldWithNoOptionsRendersBlank(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"data":{"bugsByID":{"id":"b-1","assigneeId":"u-2"}}}`)
	}))
	t.Cleanup(srv.Close)

	scope := core.NewBaseWidget("bug")
	assignee := inputs.NewComboBox("assignee", nil) // no options: the pre-fix state
	scope.AddChild(assignee)

	src := gqlsource.NewRecord(gqlsource.RecordConfig{
		Endpoint: srv.URL, Query: "bugs", Fields: []string{"assigneeId"},
	})
	scope.OnUpdate = src.Poll
	applied := 0
	AttachRecord(scope, BindRecord(RecordConfig{
		Source: src,
		Apply: func(row map[string]any) {
			applied++
			assignee.SetValue(AsString(gqlsource.RecordValue(row, "assigneeId")))
		},
	}))
	t.Cleanup(func() { DetachRecord(scope) })

	SetRecordID(scope, "b-1")
	testwait.UntilDo(t, 2*time.Second, "the row to reach Apply", scope.Update, func() bool {
		return applied >= 2
	})

	// The value DID arrive — the binding is working.
	if applied < 2 {
		t.Fatalf("the row never reached Apply (%d calls)", applied)
	}
	// And the control still shows nothing, because it has no list to show it in.
	if assignee.Selected != -1 {
		t.Errorf("Selected = %d, want -1: an id absent from the option list is not a selection", assignee.Selected)
	}
}

// A workflow-state field offers the legal moves out of the state the row is IN,
// and paints itself with that state's name. Both halves are timing-sensitive:
// TransitionOptions.For is non-blocking, so the FIRST Apply for a row always
// sees an empty list and the field has to be re-applied once the fetch lands.
//
// Assembled the way the emitter writes it, against a real server.
func TestRecordE2E_AWorkflowFieldOffersTransitionsAndShowsItsState(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query string `json:"query"`
		}
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &req)
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(req.Query, "workflowTransitions") {
			time.Sleep(20 * time.Millisecond) // always lands after the row
			fmt.Fprint(w, `{"data":{"workflowTransitions":[
				{"fromStateId":"s-confirmed","toStateId":"s-resolved","name":"Resolve","roles":["kind:human"]},
				{"fromStateId":"s-confirmed","toStateId":"s-rejected","name":"Reject","roles":["kind:human"]},
				{"fromStateId":"s-confirmed","toStateId":"s-archived","name":"Archive","roles":["kind:plugin"]}]}}`)
			return
		}
		fmt.Fprint(w, `{"data":{"bugsByID":{"id":"b-1","stateId":"s-confirmed","state":{"name":"Confirmed"}}}}`)
	}))
	t.Cleanup(srv.Close)

	scope := core.NewBaseWidget("bug")
	state := inputs.NewComboBox("state", nil)
	scope.AddChild(state)

	src := gqlsource.NewRecord(gqlsource.RecordConfig{
		Endpoint: srv.URL, Query: "bugs", Fields: []string{"stateId", "state.name"},
	})
	trans := gqlsource.NewTransitionOptions(srv.URL, "", nil)
	scope.OnUpdate = src.Poll
	src.WatchTransitions(trans)
	AttachRecord(scope, BindRecord(RecordConfig{
		Source: src,
		Apply: func(row map[string]any) {
			cur := AsString(gqlsource.RecordValue(row, "stateId"))
			state.SetOptionPairs(gqlsource.ComboOptions(trans.For(cur)))
			state.RenderValue = gqlsource.ConstLabel(gqlsource.FormatRecordValue(row, "state.name"))
			state.SetValue(cur)
		},
	}))
	t.Cleanup(func() { DetachRecord(scope) })

	SetRecordID(scope, "b-1")
	testwait.UntilDo(t, 3*time.Second, "the workflow transition options to load", scope.Update, func() bool {
		return len(state.Options()) > 0
	})

	opts := state.Options()
	if len(opts) != 2 {
		t.Fatalf("options = %v, want the two HUMAN transitions (a machine-only move must not be offered)", opts)
	}
	if opts[0] != "Resolve" || opts[1] != "Reject" {
		t.Errorf("options = %v, want the transition verbs", opts)
	}
	// The current state is not one of its own transitions, so nothing is
	// selected — and the field still has to read as the state the row is in.
	if state.Selected != -1 {
		t.Errorf("Selected = %d: the current state should not be in its own transition list", state.Selected)
	}
	if state.RenderValue == nil || state.RenderValue(nil) != "Confirmed" {
		t.Errorf("the field does not read as its current state; it would paint blank")
	}
}

// The master-detail shape: the scope reads its id from a Key and re-fetches
// when the key reports a change — the wiring a page gets from picking a
// "Record from" widget.
func TestRecordE2E_KeyDrivenScopeFollowsItsMaster(t *testing.T) {
	srv := newRecordServer(t, "tickets", map[string]string{
		"t-1": `{"id":"t-1","title":"Dropdown hangs","archived":false,"owner":{"name":"Ada"}}`,
		"t-2": `{"id":"t-2","title":"Slow paint","archived":false,"owner":{"name":"Grace"}}`,
	})
	f := newDetailForm()
	selected := "t-1"
	var notify func()
	src := gqlsource.NewRecord(gqlsource.RecordConfig{
		Endpoint: srv.URL, Query: "tickets", Fields: []string{"title"},
	})
	f.scope.OnUpdate = src.Poll
	AttachRecord(f.scope, BindRecord(RecordConfig{
		Source:       src,
		Key:          func() string { return selected },
		SubscribeKey: func(n func()) func() { notify = n; return func() {} },
		Apply: func(row map[string]any) {
			f.title.SetText(AsString(gqlsource.RecordValue(row, "title")))
		},
	}))
	t.Cleanup(func() { DetachRecord(f.scope) })

	f.pump(t, func() bool { return f.title.Text == "Dropdown hangs" })

	selected = "t-2"
	notify()
	f.pump(t, func() bool { return f.title.Text == "Slow paint" })

	// A deselection clears the form rather than leaving the last row up.
	selected = ""
	notify()
	f.pump(t, func() bool { return f.title.Text == "" })
}

// Two forms of the same shape on one page each show their own row. The
// attachment is per widget for exactly this reason — a page listing bugs beside
// a comparison pane has two of them.
func TestRecordE2E_TwoFormsOnOnePageDoNotShareARow(t *testing.T) {
	srv := newRecordServer(t, "tickets", map[string]string{
		"t-1": `{"id":"t-1","title":"Dropdown hangs","archived":false,"owner":{"name":"Ada"}}`,
		"t-2": `{"id":"t-2","title":"Slow paint","archived":false,"owner":{"name":"Grace"}}`,
	})
	left, right := newDetailForm(), newDetailForm()
	bindForm(t, left, srv.URL, nil)
	bindForm(t, right, srv.URL, nil)

	SetRecordID(left.scope, "t-1")
	SetRecordID(right.scope, "t-2")
	left.pump(t, func() bool { return left.title.Text == "Dropdown hangs" })
	right.pump(t, func() bool { return right.title.Text == "Slow paint" })

	if left.title.Text == right.title.Text {
		t.Errorf("both forms show %q — they share a row", left.title.Text)
	}
}

// Moving through rows faster than the server answers must leave the form on the
// row it is pointed at. Responses come back in whatever order they finish, so
// without a guard the form settles on whichever fetch happened to land last —
// which reads to the user as the selection being one row behind.
func TestRecordE2E_RapidRowChangesSettleOnTheCurrentRow(t *testing.T) {
	rows := map[string]string{}
	for _, id := range []string{"t-1", "t-2", "t-3", "t-4"} {
		rows[id] = fmt.Sprintf(`{"id":%q,"title":%q,"archived":false,"owner":{"name":"Ada"}}`, id, "row "+id)
	}
	srv := newRecordServer(t, "tickets", rows)
	f := newDetailForm()
	bindForm(t, f, srv.URL, nil)

	for _, id := range []string{"t-1", "t-2", "t-3", "t-4"} {
		SetRecordID(f.scope, id)
	}
	f.pump(t, func() bool { return f.title.Text == "row t-4" })

	// Keep pumping: any straggler for an abandoned id must not take over.
	testwait.StaysDo(t, 300*time.Millisecond, "an abandoned row not to replace the current one", f.scope.Update, func() bool {
		return f.title.Text == "row t-4"
	})
}

// Removing the form from the tree releases its binding, so a page that has been
// navigated away from stops holding its widgets and its subscriptions.
func TestRecordE2E_UnmountingTheFormReleasesItsBinding(t *testing.T) {
	srv := newRecordServer(t, "tickets", map[string]string{
		"t-1": `{"id":"t-1","title":"Dropdown hangs","archived":false,"owner":{"name":"Ada"}}`,
	})
	page := core.NewBaseWidget("page")
	f := newDetailForm()
	page.AddChild(f.scope)
	bindForm(t, f, srv.URL, nil)

	SetRecordID(f.scope, "t-1")
	f.pump(t, func() bool { return f.title.Text == "Dropdown hangs" })

	page.RemoveChild(f.scope)
	if RecordFor(f.scope) != nil {
		t.Error("the binding outlived the form's removal from the tree")
	}
	// Driving what is left is a no-op rather than a crash.
	SetRecordID(f.scope, "t-1")
}

// A change made while the row is still loading stays: the answer that was on
// its way carries the value from before it, so it is asked for again.
func TestRecordE2E_AChangeDuringTheFetchIsNotUndone(t *testing.T) {
	var mu sync.Mutex
	owner := "u-1"
	asked, answer := make(chan struct{}, 8), make(chan struct{}, 8)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), "__type") {
			fmt.Fprint(w, `{"data":{"__type":{"fields":[{"name":"id"}]}}}`)
			return
		}
		mu.Lock()
		row := fmt.Sprintf(`{"data":{"ticketsByID":{"id":"t-1","ownerId":%q}}}`, owner)
		mu.Unlock()
		asked <- struct{}{}
		<-answer
		fmt.Fprint(w, row)
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(answer) })

	combo := inputs.NewComboBox("owner", nil)
	combo.SetOptionPairs([]inputs.ComboOption{{Value: "u-1", Label: "Ada"}, {Value: "u-2", Label: "Grace"}})
	src := gqlsource.NewRecord(gqlsource.RecordConfig{Endpoint: srv.URL, Query: "tickets", Fields: []string{"ownerId"}})
	stored := make(chan struct{})
	var notify func()
	b := BindRecord(RecordConfig{
		Source: src,
		Apply:  func(row map[string]any) { combo.SetValue(AsString(row["ownerId"])) },
		Write: func(_ context.Context, _ string, fields map[string]any) error {
			<-stored
			mu.Lock()
			defer mu.Unlock()
			owner = AsString(fields["ownerId"])
			return nil
		},
		Fields: []RecordFieldWrite{{
			WriteField: "ownerId",
			Read:       func() any { return combo.Value() },
			Subscribe:  func(n func()) func() { notify = n; return func() {} },
		}},
	})
	t.Cleanup(b.Close)
	b.SetID("t-1")
	b.ApplyRow(map[string]any{"id": "t-1", "ownerId": "u-1"})
	<-asked // the fetch has read the old owner

	combo.SetValue("u-2")
	notify() // SetValue alone tells nobody, a person's pick does
	answer <- struct{}{}
	testwait.Stays(t, 100*time.Millisecond, "the change shown while it is being stored", func() bool {
		src.Poll()
		return combo.Value() == "u-2"
	})
	close(stored)
	testwait.UntilDo(t, 2*time.Second, "the row to be asked for again", src.Poll, func() bool { return len(asked) > 0 })
	answer <- struct{}{}
	testwait.UntilDo(t, 2*time.Second, "the new answer", src.Poll, func() bool { return src.Row() != nil })
	if got := combo.Value(); got != "u-2" {
		t.Errorf("after the new answer the owner shows %q", got)
	}
	if got := AsString(b.Row()["ownerId"]); got != "u-2" {
		t.Errorf("the row holds %q", got)
	}
}
