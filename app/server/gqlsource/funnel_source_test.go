package gqlsource

import (
	"math"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/ricochet2200/glimmer/data"
)

const funnelTestBody = `{
	"data": {
		"ticketFunnel": {
			"stages": [
				{"stateId": "11111111-1111-1111-1111-111111111111", "name": "Backlog", "category": "open", "stateType": "todo", "turn": "human", "initial": true, "rank": 0, "countNow": 0, "touchedInPeriod": 4, "avgSecs": 302400},
				{"stateId": "22222222-2222-2222-2222-222222222222", "name": "Doing", "category": "in_progress", "stateType": "in_progress", "turn": "human", "initial": false, "rank": 1, "countNow": 2, "touchedInPeriod": 3, "avgSecs": null, "currentAvgSecs": 172800},
				{"stateId": "33333333-3333-3333-3333-333333333333", "name": "Done", "category": "done", "stateType": "done", "turn": "human", "initial": false, "rank": 2, "countNow": 1, "touchedInPeriod": 1, "avgSecs": 2419200}
			],
			"links": [
				{"fromStateId": "11111111-1111-1111-1111-111111111111", "toStateId": "22222222-2222-2222-2222-222222222222", "count": 3, "avgSecs": 86400},
				{"fromStateId": "22222222-2222-2222-2222-222222222222", "toStateId": "33333333-3333-3333-3333-333333333333", "count": 1, "avgSecs": null}
			],
			"unassignedCountNow": 1
		}
	}
}`

// queryFrames runs QueryFrames and drains the async result the way a
// chart's Update tick does.
func queryFrames(t *testing.T, s *FunnelSource) ([]data.Frame, error) {
	t.Helper()
	type result struct {
		frames []data.Frame
		err    error
	}
	ch := make(chan result, 1)
	s.QueryFrames(data.SeriesQuery{}, func(fr []data.Frame, err error) { ch <- result{fr, err} })
	deadline := time.Now().Add(5 * time.Second)
	for {
		s.Poll()
		select {
		case r := <-ch:
			return r.frames, r.err
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("QueryFrames never delivered")
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func TestFunnelSource_QueryRoundTrip(t *testing.T) {
	var capturedDoc string
	var capturedVars map[string]any
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		capturedDoc = req.Query
		capturedVars = req.Variables
		return funnelTestBody, 200
	})
	src := NewFunnelSource(FunnelConfig{Endpoint: srv.URL, Filter: FunnelFilter{TicketKind: "bugs"}})

	frames, err := queryFrames(t, src)
	if err != nil {
		t.Fatalf("QueryFrames err: %v", err)
	}
	if len(frames) != 2 {
		t.Fatalf("frames = %d, want stages plus links", len(frames))
	}
	fr := frames[0]
	if fr.Name != "funnel" {
		t.Errorf("frames[0].Name = %q, want funnel", fr.Name)
	}
	stage, ok := fr.Field("stage")
	if !ok {
		t.Fatalf("frame has no stage column: %+v", fr)
	}
	var names []string
	for i := 0; i < stage.Len(); i++ {
		names = append(names, stage.Str(i))
	}
	if len(names) != 3 || names[0] != "Backlog" || names[2] != "Done" {
		t.Errorf("stage order = %v, want workflow order", names)
	}
	count, ok := fr.Field("count")
	if !ok {
		t.Fatalf("frame has no count column")
	}
	var counts []float64
	for i := 0; i < count.Len(); i++ {
		counts = append(counts, count.Num(i))
	}
	if len(counts) != 3 || counts[0] != 0 || counts[1] != 2 || counts[2] != 1 {
		t.Errorf("count = %v, want [0 2 1]", counts)
	}
	rank, ok := fr.Field("rank")
	if !ok || rank.Kind != data.KindNumber {
		t.Fatalf("frame has no numeric rank column")
	}
	for i, want := range []float64{0, 1, 2} {
		if rank.Num(i) != want {
			t.Errorf("rank[%d] = %v, want %v", i, rank.Num(i), want)
		}
	}
	if age, ok := fr.Field("currentAvgSecs"); !ok || !math.IsNaN(age.Num(0)) || age.Num(1) != 172800 {
		t.Errorf("currentAvgSecs = %v (present %v), want [NaN 172800 NaN]", age, ok)
	}
	avg, ok := fr.Field("avgSecs")
	if !ok {
		t.Fatalf("frame has no avgSecs column")
	}
	var avgs []float64
	for i := 0; i < avg.Len(); i++ {
		avgs = append(avgs, avg.Num(i))
	}
	if len(avgs) != 3 || avgs[0] != 302400 || !math.IsNaN(avgs[1]) || avgs[2] != 2419200 {
		t.Errorf("avgSecs = %v, want [302400 NaN 2419200]", avgs)
	}
	for col, want := range map[string][]string{
		"stateId":   {"11111111-1111-1111-1111-111111111111", "22222222-2222-2222-2222-222222222222", "33333333-3333-3333-3333-333333333333"},
		"category":  {"open", "in_progress", "done"},
		"stateType": {"todo", "in_progress", "done"},
		"turn":      {"human", "human", "human"},
	} {
		f, ok := fr.Field(col)
		if !ok {
			t.Fatalf("frame has no %s column", col)
		}
		for i, w := range want {
			if f.Str(i) != w {
				t.Errorf("%s[%d] = %q, want %q", col, i, f.Str(i), w)
			}
		}
	}
	initial, ok := fr.Field("initial")
	if !ok || initial.Kind != data.KindNumber {
		t.Fatalf("frame has no numeric initial column")
	}
	for i, want := range []float64{1, 0, 0} {
		if initial.Num(i) != want {
			t.Errorf("initial[%d] = %v, want %v (entry state reads 1)", i, initial.Num(i), want)
		}
	}
	if _, ok := fr.Field("kind"); ok {
		t.Error("frame still carries a kind column — stages follow omni's stateType/turn/initial shape")
	}
	lf := frames[1]
	if lf.Name != "funnel-links" {
		t.Fatalf("frames[1].Name = %q, want funnel-links", lf.Name)
	}
	fromF, ok := lf.Field("from")
	toF, ok2 := lf.Field("to")
	countF, ok3 := lf.Field("count")
	if !ok || !ok2 || !ok3 {
		t.Fatalf("links frame is missing from/to/count: %+v", lf)
	}
	if lf.Len() != 2 || fromF.Str(0) != "11111111-1111-1111-1111-111111111111" ||
		toF.Str(1) != "33333333-3333-3333-3333-333333333333" || countF.Num(0) != 3 || countF.Num(1) != 1 {
		t.Errorf("links join keys/counts wrong: from=%q to=%q counts=%v/%v",
			fromF.Str(0), toF.Str(1), countF.Num(0), countF.Num(1))
	}
	if stay, ok := lf.Field("avgSecs"); !ok || stay.Num(0) != 86400 || !math.IsNaN(stay.Num(1)) {
		t.Errorf("links avgSecs = %v (present %v), want [86400 NaN]", stay, ok)
	}
	if capturedDoc == "" || capturedVars["ticketKind"] != "bugs" {
		t.Errorf("query/vars = %q %v, want TicketFunnel doc with ticketKind", capturedDoc, capturedVars)
	}
	if _, ok := capturedVars["stateIds"]; ok {
		t.Errorf("vars = %v, want no stateIds when filter is empty", capturedVars)
	}
}

// TestFunnelQuery_StagesNameNoKind extends the kind-retirement guard to
// the funnel document: its stages selection must name omni's post-kind
// shape (stateType, turn, initial), never the retired kind field.
func TestFunnelQuery_StagesNameNoKind(t *testing.T) {
	if kindSelectionRe.MatchString(funnelQuery) {
		t.Errorf("funnel stages select kind, retired with plan 39: %s", funnelQuery)
	}
	for _, want := range []string{"stateType", "turn", "initial"} {
		if !strings.Contains(funnelQuery, want) {
			t.Errorf("funnel stages are missing %q: %s", want, funnelQuery)
		}
	}
}

func TestFunnelSource_FilterVars(t *testing.T) {
	var capturedVars map[string]any
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		capturedVars = req.Variables
		return funnelTestBody, 200
	})
	src := NewFunnelSource(FunnelConfig{Endpoint: srv.URL, Filter: FunnelFilter{
		TicketKind: "bugs",
		StateIDs:   []string{"22222222-2222-2222-2222-222222222222"},
		From:       "2026-08-01T00:00:00Z",
		To:         "2026-09-01T00:00:00Z",
		GroupID:    "99999999-9999-9999-9999-999999999999",
	}})
	if _, err := queryFrames(t, src); err != nil {
		t.Fatalf("QueryFrames err: %v", err)
	}
	for k, want := range map[string]any{
		"ticketKind": "bugs",
		"from":       "2026-08-01T00:00:00Z",
		"to":         "2026-09-01T00:00:00Z",
		"groupId":    "99999999-9999-9999-9999-999999999999",
	} {
		if capturedVars[k] != want {
			t.Errorf("vars[%q] = %v, want %v", k, capturedVars[k], want)
		}
	}
	ids, ok := capturedVars["stateIds"].([]any)
	if !ok || len(ids) != 1 || ids[0] != "22222222-2222-2222-2222-222222222222" {
		t.Errorf("vars[stateIds] = %v", capturedVars["stateIds"])
	}
}

func TestFunnelSource_ServerError(t *testing.T) {
	srv := gqlServer(t, func(_ *http.Request, _ gqlRequest) (string, int) {
		return `{"errors":[{"message":"forbidden"}]}`, 200
	})
	src := NewFunnelSource(FunnelConfig{Endpoint: srv.URL})
	if _, err := queryFrames(t, src); err == nil {
		t.Error("expected GraphQL error, got nil")
	}
}

func TestFunnelSource_SetFilterReloadsOnce(t *testing.T) {
	calls := 0
	srv := gqlServer(t, func(_ *http.Request, _ gqlRequest) (string, int) {
		calls++
		return funnelTestBody, 200
	})
	src := NewFunnelSource(FunnelConfig{Endpoint: srv.URL})
	reloads := 0
	unsub := src.Changes().Subscribe(func(data.Change[data.Frame]) { reloads++ })
	defer unsub()

	src.SetFilter(FunnelFilter{})
	if reloads != 0 {
		t.Errorf("identical SetFilter published %d reloads, want 0", reloads)
	}
	src.SetFilter(FunnelFilter{TicketKind: "bugs"})
	if reloads != 1 {
		t.Errorf("changed SetFilter published %d reloads, want 1", reloads)
	}
	frames, err := queryFrames(t, src)
	if err != nil {
		t.Fatalf("QueryFrames err: %v", err)
	}
	if len(frames) != 2 || calls != 1 {
		t.Errorf("frames = %d, calls = %d; want refetch under the new filter", len(frames), calls)
	}
}
