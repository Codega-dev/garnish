package runsfeed

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/trainingdata"
)

func f64(v float64) *float64 { return &v }
func str(v string) *string   { return &v }
func i64(v int) *int         { return &v }

// LatestFor joins on the train file first (the ticket's dataset IS the
// file), falls back to the use-name, and breaks ties by newest filing.
func TestLatestFor(t *testing.T) {
	old := Run{Dataset: "train_v4.jsonl", Base: "a", CreatedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	new_ := Run{Dataset: "train_v4.jsonl", Base: "b", CreatedAt: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)}
	other := Run{Dataset: "other.jsonl", Base: "c", CreatedAt: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)}
	ds := trainingdata.Dataset{Name: "widget-generator", TrainFile: "train_v4.jsonl"}
	got, ok := LatestFor([]Run{old, other, new_}, ds)
	if !ok || got.Base != "b" {
		t.Fatalf("LatestFor = %+v, %v; want base b", got, ok)
	}
	if _, ok := LatestFor([]Run{other}, ds); ok {
		t.Fatal("LatestFor matched a foreign file")
	}
	// Dynamic datasets join by name.
	named := Run{Dataset: "claimlets", Base: "d"}
	dyn := trainingdata.Dataset{Name: "claimlets", Dynamic: true}
	if got, ok := LatestFor([]Run{named}, dyn); !ok || got.Base != "d" {
		t.Fatalf("LatestFor dynamic = %+v, %v; want base d", got, ok)
	}
}

// Stage reads the null pattern: tuned verdict beats everything, open
// misfits gate the run, then baseline, then split, then merely filed.
func TestStage(t *testing.T) {
	for _, tc := range []struct {
		name string
		run  Run
		want string
	}{
		{"tuned wins", Run{TunedScore: f64(1.0), MisfitsOpen: i64(5)}, "comparing"},
		{"gate", Run{BaselineScore: f64(0.5), MisfitsOpen: i64(3)}, "misfits · gate"},
		{"baseline", Run{BaselineScore: f64(0.5)}, "baseline"},
		{"split", Run{Holdout: str("h.jsonl")}, "holdout"},
		{"filed", Run{}, "filed"},
	} {
		if got := Stage(tc.run); got != tc.want {
			t.Errorf("Stage(%s) = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestInFlight(t *testing.T) {
	runs := []Run{{TunedScore: f64(1.0)}, {}, {Holdout: str("h")}}
	if got := InFlight(runs); got != 2 {
		t.Errorf("InFlight = %d, want 2", got)
	}
}

// The adopt guard mirrors the vocab: worst class >= 0.80 and tuned mean
// >= 0.85, both measured — anything else blocks with the failing class
// named, never a bare refusal.
func TestAdoptBlocked(t *testing.T) {
	worst := "modality-must"
	pass := Run{WorstClass: &worst, WorstClassAccuracy: f64(0.91), TunedScore: f64(0.95)}
	if blocked, reason := AdoptBlocked(pass); blocked {
		t.Errorf("passing run blocked: %q", reason)
	}
	failWorst := Run{WorstClass: &worst, WorstClassAccuracy: f64(0.69), TunedScore: f64(0.95)}
	if blocked, reason := AdoptBlocked(failWorst); !blocked || !strings.Contains(reason, "modality-must") {
		t.Errorf("worst-class failure = %v %q, want blocked naming the class", blocked, reason)
	}
	failMean := Run{WorstClass: &worst, WorstClassAccuracy: f64(0.91), TunedScore: f64(0.80)}
	if blocked, reason := AdoptBlocked(failMean); !blocked || !strings.Contains(reason, "0.85") {
		t.Errorf("mean failure = %v %q, want blocked naming the bar", blocked, reason)
	}
	if blocked, _ := AdoptBlocked(Run{}); !blocked {
		t.Error("unmeasured run reads adoptable")
	}
}

// fakeServer answers GraphQL documents via graphql(query, vars) and records
// every request it receives so a test can assert what did NOT happen — in
// particular that no request reaches /plugin/.
type fakeServer struct {
	*httptest.Server
	mu      sync.Mutex
	queries []string
	vars    []map[string]any
	plugins []string
	graphql func(query string, vars map[string]any) string
}

func newFakeServer(t *testing.T) *fakeServer {
	t.Helper()
	f := &fakeServer{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req map[string]any
		_ = json.Unmarshal(body, &req)
		w.Header().Set("Content-Type", "application/json")
		if strings.HasPrefix(r.URL.Path, "/plugin/") {
			f.mu.Lock()
			f.plugins = append(f.plugins, r.URL.Path)
			f.mu.Unlock()
			w.WriteHeader(http.StatusNotFound)
			io.WriteString(w, `{}`)
			return
		}
		query, _ := req["query"].(string)
		vars, _ := req["variables"].(map[string]any)
		f.mu.Lock()
		f.queries = append(f.queries, query)
		f.vars = append(f.vars, vars)
		f.mu.Unlock()
		out := `{"data":{}}`
		if f.graphql != nil {
			out = f.graphql(query, vars)
		}
		io.WriteString(w, out)
	}))
	t.Cleanup(f.Server.Close)
	return f
}

func (f *fakeServer) feed() Feed {
	return Feed{C: &gql.Client{Endpoint: f.URL, HTTP: f.Client()}}
}

func (f *fakeServer) sawQuery(substr string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, q := range f.queries {
		if strings.Contains(q, substr) {
			return true
		}
	}
	return false
}

const sftStates = `{"id":"s-spec","name":"spec","turn":"human","category":"open"},{"id":"s-planning","name":"planning","turn":"computer","category":"in_progress"},{"id":"s-adopting","name":"adopting","turn":"human","category":"open"},{"id":"s-done","name":"done","turn":"human","category":"done"},{"id":"s-training","name":"training","turn":"computer","category":"in_progress"},{"id":"s-withdrawn","name":"withdrawn","turn":"human","category":"dropped"}`

// Transition writes the target state id with the kind's own update mutation
// as the signed-in user, and never calls the old owner route.
func TestTransition_DirectMutationWritesStateId(t *testing.T) {
	srv := newFakeServer(t)
	srv.graphql = func(q string, _ map[string]any) string {
		switch {
		case strings.Contains(q, "workflowStates"):
			return `{"data":{"workflowStates":[` + sftStates + `]}}`
		case strings.Contains(q, "sftTrainingsByID"):
			return `{"data":{"sftTrainingsByID":{"data":{}}}}`
		case strings.Contains(q, "updateSftTrainings"):
			return `{"data":{"updateSftTrainings":{"id":"r1"}}}`
		}
		return `{"data":{}}`
	}

	if err := srv.feed().Transition(context.Background(), "r1", "done", ""); err != nil {
		t.Fatalf("transition: %v", err)
	}
	if len(srv.plugins) != 0 {
		t.Fatalf("plugin calls = %v, want none: the owner route is gone", srv.plugins)
	}
	if !srv.sawQuery("updateSftTrainings") {
		t.Fatal("no updateSftTrainings mutation was sent")
	}
	// A reasonless move makes one request and reads nothing: the state
	// mutation carries no data and no side-channel read goes out.
	mutations := 0
	srv.mu.Lock()
	for i, q := range srv.queries {
		if strings.Contains(q, "updateSftTrainings") {
			mutations++
			if _, ok := srv.vars[i]["d"]; ok {
				t.Errorf("a reasonless move sent data = %v, want stateId only", srv.vars[i]["d"])
			}
		}
		if strings.Contains(q, "sftTrainingsByID") {
			t.Errorf("a reasonless move read the run's data, want no read: %s", q)
		}
	}
	srv.mu.Unlock()
	if mutations != 1 {
		t.Errorf("updateSftTrainings calls = %d, want exactly one for a reasonless move", mutations)
	}
	var got map[string]any
	srv.mu.Lock()
	for i, q := range srv.queries {
		if strings.Contains(q, "updateSftTrainings") {
			got = srv.vars[i]
		}
	}
	srv.mu.Unlock()
	if got == nil {
		t.Fatal("no updateSftTrainings variables recorded")
	}
	if got["id"] != "r1" || got["s"] != "s-done" {
		t.Errorf("mutation vars = %v, want id r1 and state s-done", got)
	}
	if _, ok := got["d"]; ok {
		t.Errorf("a reasonless move sent data = %v, want stateId only", got["d"])
	}
	for _, q := range srv.queries {
		if strings.Contains(q, "updateSftTrainings") && strings.Contains(q, "data:") && !strings.Contains(q, "$d") {
			t.Errorf("unexpected inline data in %s", q)
		}
	}
}

// The move goes first with stateId alone; only after it succeeds is the
// reason read back and written in a second mutation, merged into
// data.<target>.reason with every other key kept; the withdrawn card reads
// data.withdrawn.reason.
func TestTransition_ReasonWrittenToDataKeepingOtherKeys(t *testing.T) {
	srv := newFakeServer(t)
	srv.graphql = func(q string, _ map[string]any) string {
		switch {
		case strings.Contains(q, "workflowStates"):
			return `{"data":{"workflowStates":[` + sftStates + `]}}`
		case strings.Contains(q, "sftTrainingsByID"):
			return `{"data":{"sftTrainingsByID":{"data":{"keep":1,"withdrawn":{"note":"old"}}}}}`
		case strings.Contains(q, "updateSftTrainings"):
			return `{"data":{"updateSftTrainings":{"id":"r1"}}}`
		}
		return `{"data":{}}`
	}

	if err := srv.feed().Transition(context.Background(), "r1", "withdrawn", "  coverage never reached  "); err != nil {
		t.Fatalf("transition: %v", err)
	}
	// The two writes, in order: the state mutation first, the reason after.
	srv.mu.Lock()
	defer srv.mu.Unlock()
	var states, reasons []map[string]any
	var stateQueries, reasonQueries []string
	for i, q := range srv.queries {
		if !strings.Contains(q, "updateSftTrainings") {
			continue
		}
		if _, ok := srv.vars[i]["d"]; ok {
			reasons = append(reasons, srv.vars[i])
			reasonQueries = append(reasonQueries, q)
		} else {
			states = append(states, srv.vars[i])
			stateQueries = append(stateQueries, q)
		}
	}
	if len(states) != 1 || len(reasons) != 1 {
		t.Fatalf("state writes = %d, reason writes = %d; want one of each, in that order: %v", len(states), len(reasons), srv.queries)
	}
	if states[0]["id"] != "r1" || states[0]["s"] != "s-withdrawn" {
		t.Errorf("state write = %v, want id r1 and state s-withdrawn", states[0])
	}
	if strings.Contains(stateQueries[0], "data") {
		t.Errorf("the state mutation carries data, want stateId alone: %s", stateQueries[0])
	}
	if strings.Contains(reasonQueries[0], "stateId") {
		t.Errorf("the reason mutation carries a state, want data alone: %s", reasonQueries[0])
	}
	d, _ := reasons[0]["d"].(map[string]any)
	if d == nil {
		t.Fatalf("reason write data = %v, want the merged side-channel", reasons[0]["d"])
	}
	if d["keep"] != float64(1) {
		t.Errorf("data.keep = %v, want the untouched key kept", d["keep"])
	}
	sub, _ := d["withdrawn"].(map[string]any)
	if sub == nil {
		t.Fatalf("data.withdrawn = %v, want a reason map", d["withdrawn"])
	}
	if sub["reason"] != "coverage never reached" {
		t.Errorf("data.withdrawn.reason = %v, want the trimmed reason", sub["reason"])
	}
	if sub["note"] != "old" {
		t.Errorf("data.withdrawn.note = %v, want the untouched key kept", sub["note"])
	}
	if len(srv.plugins) != 0 {
		t.Errorf("plugin calls = %v, want none", srv.plugins)
	}
}

// When the reason write fails after the move succeeded, the move stands:
// Transition reports a *ReasonNotSavedError naming the reason failure, and
// the state write already went out.
func TestTransition_ReasonWriteFailureKeepsTheMove(t *testing.T) {
	srv := newFakeServer(t)
	updates := 0
	srv.graphql = func(q string, _ map[string]any) string {
		switch {
		case strings.Contains(q, "workflowStates"):
			return `{"data":{"workflowStates":[` + sftStates + `]}}`
		case strings.Contains(q, "sftTrainingsByID"):
			return `{"data":{"sftTrainingsByID":{"data":{"keep":1}}}}`
		case strings.Contains(q, "updateSftTrainings"):
			updates++
			if updates == 1 {
				return `{"data":{"updateSftTrainings":{"id":"r1"}}}`
			}
			return `{"errors":[{"message":"data write blew up"}]}`
		}
		return `{"data":{}}`
	}
	err := srv.feed().Transition(context.Background(), "r1", "withdrawn", "stale")
	var notSaved *ReasonNotSavedError
	if !errors.As(err, &notSaved) {
		t.Fatalf("err = %v (%T), want a *ReasonNotSavedError", err, err)
	}
	if want := "Withdrawn, but the reason was not saved: data write blew up"; err.Error() != want {
		t.Errorf("err = %q, want %q", err.Error(), want)
	}
	if strings.Contains(err.Error(), "graphql:") {
		t.Errorf("err = %q, want the server message without the graphql: prefix", err.Error())
	}
	if updates != 2 {
		t.Errorf("updateSftTrainings calls = %d, want 2 (the move, then the failed reason write)", updates)
	}
}

// A server refusal is the returned error, and an unknown state or a missing
// client moves nothing.
func TestTransition_ServerRefusalIsError(t *testing.T) {
	srv := newFakeServer(t)
	srv.graphql = func(q string, _ map[string]any) string {
		switch {
		case strings.Contains(q, "workflowStates"):
			return `{"data":{"workflowStates":[` + sftStates + `]}}`
		case strings.Contains(q, "sftTrainingsByID"):
			return `{"data":{"sftTrainingsByID":{"data":{}}}}`
		case strings.Contains(q, "updateSftTrainings"):
			return `{"errors":[{"message":"a class grades below 0.80 - name it before adopting"}]}`
		}
		return `{"data":{}}`
	}
	err := srv.feed().Transition(context.Background(), "r1", "done", "")
	if err == nil || !strings.Contains(err.Error(), "a class grades below 0.80") {
		t.Errorf("denial = %v, want the server's refusal message", err)
	}
	if len(srv.plugins) != 0 {
		t.Errorf("plugin calls = %v, want none", srv.plugins)
	}

	if err := srv.feed().Transition(context.Background(), "r1", "nope", ""); err == nil {
		t.Error("an unknown state claimed to move")
	}
	if err := (Feed{}).Transition(context.Background(), "r1", "done", ""); err == nil {
		t.Error("a Feed with no client claimed to record a transition")
	}
}

// File creates the run in the kind's entry state with the identity columns
// and the floor, titled "SFT <dataset> on <base>", and returns the new id.
func TestFile_CreatesRunInEntryState(t *testing.T) {
	srv := newFakeServer(t)
	var created map[string]any
	srv.graphql = func(q string, vars map[string]any) string {
		switch {
		case strings.Contains(q, "createSftTrainings"):
			created, _ = vars["in"].(map[string]any)
			return `{"data":{"createSftTrainings":{"id":"new-run"}}}`
		case strings.Contains(q, "filter: {title"):
			return `{"data":{"sftTrainings":[]}}`
		case strings.Contains(q, "workflowStates"):
			return `{"data":{"workflowStates":[` + sftStates + `]}}`
		case strings.Contains(q, "groups"):
			return `{"data":{"groups":[{"id":"g1"}]}}`
		case strings.Contains(q, "users"):
			return `{"data":{"users":[{"id":"u-bot","kind":"plugin"},{"id":"u-me","kind":"human"}]}}`
		}
		return `{"data":{}}`
	}
	id, err := srv.feed().File(context.Background(), "train_v4.jsonl", "Qwen3.5-2B", "train/out/sft_v5", 0.85)
	if err != nil || id != "new-run" {
		t.Fatalf("File = %q, %v; want new-run", id, err)
	}
	want := map[string]any{
		"title": "SFT train_v4.jsonl on Qwen3.5-2B", "dataset": "train_v4.jsonl", "base": "Qwen3.5-2B",
		"outDir": "train/out/sft_v5", "minClassAccuracy": 0.85,
		"stateId": "s-spec", "groupId": "g1", "ownerUserId": "u-me",
	}
	for k, w := range want {
		if created[k] != w {
			t.Errorf("created %s = %v, want %v", k, created[k], w)
		}
	}
}

// Filing the same dataset and base twice dedups on the title: the second
// filing names the collision and writes nothing.
func TestFile_DedupsOnTitle(t *testing.T) {
	srv := newFakeServer(t)
	srv.graphql = func(q string, _ map[string]any) string {
		if strings.Contains(q, "filter: {title") {
			return `{"data":{"sftTrainings":[{"id":"existing"}]}}`
		}
		return `{"data":{}}`
	}
	_, err := srv.feed().File(context.Background(), "train_v4.jsonl", "Qwen3.5-2B", "train/out/x", 0)
	if err == nil || !strings.Contains(err.Error(), "SFT train_v4.jsonl on Qwen3.5-2B") || !strings.Contains(err.Error(), "already") {
		t.Errorf("duplicate filing = %v, want an already-on-the-board error naming the title", err)
	}
	if srv.sawQuery("createSftTrainings") {
		t.Error("a duplicate filing still created a ticket")
	}
	if _, err := (Feed{}).File(context.Background(), "d", "b", "o", 0.8); err == nil {
		t.Error("a Feed with no client claimed to file a run")
	}
	if _, err := srv.feed().File(context.Background(), "", "b", "o", 0.8); err == nil {
		t.Error("a run with no dataset was filed")
	}
}

// The rail follows the order the kind seeds its states in, whatever order the
// server lists them; a state the rail does not name follows by name.
func TestRailStates_KindOrder(t *testing.T) {
	states := map[string]State{}
	for _, n := range []string{"withdrawn", "zeta", "spec", "adopting", "comparing", "alpha", "done"} {
		states["id-"+n] = State{ID: "id-" + n, Name: n}
	}
	var got []string
	for _, s := range RailStates(states) {
		got = append(got, s.Name)
	}
	want := []string{"spec", "comparing", "adopting", "done", "withdrawn", "alpha", "zeta"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("RailStates = %v, want %v", got, want)
	}
	if len(RailOrder) != 13 || RailOrder[0] != "spec" || RailOrder[12] != "withdrawn" {
		t.Errorf("RailOrder = %v, want the kind's thirteen states, spec first and withdrawn last", RailOrder)
	}
}

// RunFromRow reads a record row the way the scope holds it: nulls stay nil
// (unreached, never zero), the nested state names the rail position.
func TestRunFromRow(t *testing.T) {
	row := map[string]any{
		"id": "r1", "title": "SFT a on b", "dataset": "a.jsonl", "base": "b", "outDir": "out",
		"minClassAccuracy": 0.8, "holdout": nil, "baselineScore": 0.41, "tunedScore": nil,
		"misfitsOpen": float64(154), "jobKey": "", "data": map[string]any{"mcnemar": map[string]any{"adopt": true}},
		"state": map[string]any{"name": "misfits", "turn": "computer", "category": "in_progress"},
	}
	r := RunFromRow(row)
	if r.ID != "r1" || r.StateName != "misfits" || r.StateTurn != "computer" || r.Done {
		t.Errorf("identity/state = %+v", r)
	}
	if r.Holdout != nil || r.TunedScore != nil {
		t.Errorf("null columns read as values: holdout=%v tuned=%v", r.Holdout, r.TunedScore)
	}
	if r.BaselineScore == nil || *r.BaselineScore != 0.41 || r.MisfitsOpen == nil || *r.MisfitsOpen != 154 {
		t.Errorf("present columns lost: baseline=%v misfits=%v", r.BaselineScore, r.MisfitsOpen)
	}
	if adopt := r.DataBool("mcnemar", "adopt"); adopt == nil || !*adopt {
		t.Error("data.mcnemar.adopt not read from the side-channel")
	}
	if blank := RunFromRow(nil); blank.ID != "" || blank.StateName != "" {
		t.Errorf("a nil row read as %+v, want the zero run", blank)
	}
}

// A run has reached a state by its workflow position, except mining (reached
// only while in it) and withdrawn; a withdrawn run reaches what its recorded
// outputs show.
func TestRun_Reached(t *testing.T) {
	atMisfits := Run{StateName: "misfits"}
	for _, st := range []string{"spec", "generating", "training", "misfits"} {
		if !atMisfits.Reached(st) {
			t.Errorf("a run at misfits has not reached %s", st)
		}
	}
	for _, st := range []string{"comparing", "adopting", "done", "withdrawn", "mining"} {
		if atMisfits.Reached(st) {
			t.Errorf("a run at misfits reached %s", st)
		}
	}
	if !(Run{StateName: "mining"}).Reached("mining") {
		t.Error("a run in mining has not reached mining")
	}
	score := 0.41
	withdrawn := Run{StateName: "withdrawn", BaselineScore: &score}
	if !withdrawn.Reached("baseline") || withdrawn.Reached("training") || !withdrawn.Reached("withdrawn") {
		t.Errorf("a withdrawn run with a baseline: baseline=%v training=%v withdrawn=%v",
			withdrawn.Reached("baseline"), withdrawn.Reached("training"), withdrawn.Reached("withdrawn"))
	}
}
