package cards

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

const runsJSON = `{"data":{"planRuns":[
 {"id":"r3","attempt":2,"startedAt":"2026-10-27T10:00:00Z","repo":"garnish","executor":"claude","model":null,"turns":41,"durationSec":723,"outcome":"running","cutOff":null,"transcriptPath":"/runs/r3.txt"},
 {"id":"r2","attempt":1,"startedAt":"2026-10-27T09:00:00Z","repo":"mci","executor":"claude","model":"opus","turns":80,"durationSec":3725,"outcome":"cut_off","cutOff":"turn budget","transcriptPath":null},
 {"id":"r1","attempt":1,"startedAt":"2026-10-27T08:00:00Z","repo":"garnish","executor":"codex","model":"gpt","turns":12,"durationSec":45,"outcome":"passed","cutOff":null,"transcriptPath":""}
]}}`

// runsServer answers the PlanRuns introspection (present or not) and the
// planRuns list, recording every list query it sees.
type runsServer struct {
	*httptest.Server
	mu      sync.Mutex
	queries []string
}

func newRunsServer(t *testing.T, hasTable bool, rows string) *runsServer {
	t.Helper()
	rs := &runsServer{}
	rs.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query string `json:"query"`
		}
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &req)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(req.Query, "__type"):
			if hasTable {
				_, _ = w.Write([]byte(`{"data":{"__type":{"name":"PlanRuns"}}}`))
			} else {
				_, _ = w.Write([]byte(`{"data":{"__type":null}}`))
			}
		case strings.Contains(req.Query, "planRuns"):
			rs.mu.Lock()
			rs.queries = append(rs.queries, req.Query)
			rs.mu.Unlock()
			_, _ = w.Write([]byte(rows))
		default:
			_, _ = w.Write([]byte(`{"data":{}}`))
		}
	}))
	t.Cleanup(rs.Close)
	return rs
}

func (rs *runsServer) listQueries() []string {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	return append([]string(nil), rs.queries...)
}

func updateAll(w core.Widget) {
	w.Update()
	for _, c := range w.Children() {
		updateAll(c)
	}
}

func pumpUntil(t *testing.T, p *TicketRunsPanel, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("condition never held")
		}
		updateAll(p)
		time.Sleep(5 * time.Millisecond)
	}
}

func loadedRuns(t *testing.T, inFlight bool) *TicketRunsPanel {
	t.Helper()
	srv := newRunsServer(t, true, runsJSON)
	p := newTicketRunsPanel("runs", srv.URL, "", nil)
	p.SetTicketInFlight(inFlight)
	p.SetRecordID("t-1")
	pumpUntil(t, p, func() bool { return p.IsVisible() && len(runNodes(p)) == 3 })
	return p
}

// runNodes are the run rows; the tree also lists a trailing placeholder.
func runNodes(p *TicketRunsPanel) []*inputs.TreeNode {
	var out []*inputs.TreeNode
	for _, n := range p.tree.VisibleNodes() {
		if n.Record != nil {
			out = append(out, n)
		}
	}
	return out
}

func rowTexts(p *TicketRunsPanel, i int) []string { return runNodes(p)[i].Texts }

func TestTicketRunsPanel_RowsRenderWithFormattedDurationAndOutcome(t *testing.T) {
	p := loadedRuns(t, true)
	// Newest first as served: attempt 2 (null model, running, 12m 3s).
	got := rowTexts(p, 0)
	if got[0] != "2" || got[2] != "garnish" || got[3] != "claude" {
		t.Errorf("row 0 = %v, want attempt 2 of garnish by claude", got)
	}
	if got[4] != "executor default" {
		t.Errorf("model = %q, want \"executor default\" for a null model", got[4])
	}
	if got[6] != "12m 3s" {
		t.Errorf("duration = %q, want \"12m 3s\"", got[6])
	}
	if got[7] != "running" {
		t.Errorf("outcome = %q, want \"running\" while the ticket is in flight", got[7])
	}
	second := rowTexts(p, 1)
	if second[6] != "1h 2m 5s" || second[7] != "cut_off" || second[8] != "turn budget" {
		t.Errorf("row 1 = %v, want 1h 2m 5s, cut_off, turn budget", second)
	}
	if third := rowTexts(p, 2); third[6] != "45s" || third[4] != "gpt" {
		t.Errorf("row 2 = %v, want 45s and model gpt", third)
	}
	if cols := p.tree.Columns(); len(cols) != 9 || cols[8].Title != "Cut off" {
		t.Errorf("columns = %+v, want the nine run columns (the transcript path is not one)", cols)
	}
}

func TestTicketRunsPanel_StoppedWhenRunningButNotInFlight(t *testing.T) {
	p := loadedRuns(t, false)
	if got := rowTexts(p, 0)[7]; got != "stopped, no result recorded" {
		t.Errorf("outcome = %q, want \"stopped, no result recorded\"", got)
	}
	p.SetTicketInFlight(true)
	pumpUntil(t, p, func() bool {
		n := runNodes(p)
		return len(n) == 3 && n[0].Texts[7] == "running"
	})
}

func TestTicketRunsPanel_SetRecordIDPushesTheTicketFilterToTheSource(t *testing.T) {
	srv := newRunsServer(t, true, runsJSON)
	p := newTicketRunsPanel("runs", srv.URL, "", nil)
	p.SetRecordID("ticket-42")
	pumpUntil(t, p, func() bool {
		for _, q := range srv.listQueries() {
			if strings.Contains(q, "ticketId") && strings.Contains(q, "ticket-42") {
				return true
			}
		}
		return false
	})
	last := srv.listQueries()
	q := last[len(last)-1]
	if !strings.Contains(q, "_eq") || !strings.Contains(q, "startedAt") || !strings.Contains(q, "DESC") {
		t.Errorf("query = %s, want the ticket filter and a startedAt DESC order", q)
	}
}

func TestTicketRunsPanel_HiddenWithoutRowsOrWithoutTheTable(t *testing.T) {
	empty := newRunsServer(t, true, `{"data":{"planRuns":[]}}`)
	p := newTicketRunsPanel("runs", empty.URL, "", nil)
	p.SetRecordID("t-1")
	pumpUntil(t, p, func() bool { return len(empty.listQueries()) > 0 })
	// No signal exists for "the empty first page was applied": the rows
	// count stays 0, so the panel's state does not change on arrival.
	settle(t, func() { updateAll(p) })
	if p.IsVisible() {
		t.Error("panel visible for a ticket that never ran")
	}

	missing := newRunsServer(t, false, runsJSON)
	q := newTicketRunsPanel("runs", missing.URL, "", nil)
	q.SetRecordID("t-1")
	// The failed gate is the positive event: nothing is queried after it.
	pumpUntil(t, q, func() bool { return q.gate == gateFailed })
	if q.IsVisible() {
		t.Error("panel visible although the server has no PlanRuns table")
	}
	if n := len(missing.listQueries()); n != 0 {
		t.Errorf("%d planRuns queries sent against a server without the table", n)
	}
}

func TestTicketRunsPanel_TranscriptButtonNeedsAPath(t *testing.T) {
	p := loadedRuns(t, true)
	if p.btn.IsVisible() {
		t.Fatal("Transcript button visible before any run is selected")
	}
	nodes := runNodes(p)
	p.selectRun(nodes[0]) // has /runs/r3.txt
	if !p.btn.IsVisible() || p.path != "/runs/r3.txt" {
		t.Errorf("button visible=%v path=%q, want it shown for a run with a transcript", p.btn.IsVisible(), p.path)
	}
	p.selectRun(nodes[1]) // transcriptPath null
	if p.btn.IsVisible() {
		t.Error("Transcript button visible for a run with a null path")
	}
	p.selectRun(nodes[0])
	p.selectRun(nodes[2]) // transcriptPath ""
	if p.btn.IsVisible() {
		t.Error("Transcript button visible for a run with an empty path")
	}
}

// TestTicketRunsPanel_ChildIDsFollowRowCounts pins the conversion contract:
// the panel's declared children stay put while the stamped Tree rows follow
// the source — several runs show several rows, fewer show fewer, and none
// hides the panel with the chrome unchanged.
func TestTicketRunsPanel_ChildIDsFollowRowCounts(t *testing.T) {
	const oneRunJSON = `{"data":{"planRuns":[
 {"id":"r3","attempt":2,"startedAt":"2026-10-27T10:00:00Z","repo":"garnish","executor":"claude","model":null,"turns":41,"durationSec":723,"outcome":"running","cutOff":null,"transcriptPath":"/runs/r3.txt"}
]}}`
	const noRunsJSON = `{"data":{"planRuns":[]}}`

	var mu sync.Mutex
	rows := runsJSON
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query string `json:"query"`
		}
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &req)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(req.Query, "__type"):
			_, _ = w.Write([]byte(`{"data":{"__type":{"name":"PlanRuns"}}}`))
		case strings.Contains(req.Query, "planRuns"):
			mu.Lock()
			cur := rows
			mu.Unlock()
			_, _ = w.Write([]byte(cur))
		default:
			_, _ = w.Write([]byte(`{"data":{}}`))
		}
	}))
	t.Cleanup(srv.Close)
	childIDs := func(p *TicketRunsPanel) []string {
		var out []string
		for _, ch := range p.Children() {
			out = append(out, ch.ID())
		}
		return out
	}
	checkChrome := func(p *TicketRunsPanel, stage string) {
		t.Helper()
		want := "runs-title runs-tree runs-transcript"
		if got := strings.Join(childIDs(p), " "); got != want {
			t.Errorf("%s: panel children = %q, want %q", stage, got, want)
		}
	}

	p := newTicketRunsPanel("runs", srv.URL, "", nil)
	p.SetTicketInFlight(true)
	p.SetRecordID("t-1")
	pumpUntil(t, p, func() bool { return p.IsVisible() && len(runNodes(p)) == 3 })
	checkChrome(p, "several")

	mu.Lock()
	rows = oneRunJSON
	mu.Unlock()
	p.src.Reload()
	pumpUntil(t, p, func() bool { return p.IsVisible() && len(runNodes(p)) == 1 })
	checkChrome(p, "fewer")

	mu.Lock()
	rows = noRunsJSON
	mu.Unlock()
	p.src.Reload()
	pumpUntil(t, p, func() bool { return !p.IsVisible() && len(runNodes(p)) == 0 })
	checkChrome(p, "none")
}

func TestFormatRunDuration(t *testing.T) {
	for in, want := range map[float64]string{0: "0s", 45: "45s", 723: "12m 3s", 3725: "1h 2m 5s"} {
		if got := formatRunDuration(in); got != want {
			t.Errorf("formatRunDuration(%v) = %q, want %q", in, got, want)
		}
	}
	if got := formatRunDuration(nil); got != "" {
		t.Errorf("formatRunDuration(nil) = %q, want empty", got)
	}
}

// After present, a run's cells read the formatted Started time and the other
// columns' text, never the raw timestamp the source carries in Record.
func TestTicketRunsPanel_StartedCellIsFormattedAfterPresent(t *testing.T) {
	p := loadedRuns(t, false)
	node := runNodes(p)[0]
	const raw = "2026-10-27T10:00:00Z"
	if node.Record["startedAt"] != raw {
		t.Fatalf("record startedAt = %v, want the raw %q", node.Record["startedAt"], raw)
	}
	cell, ok := node.Cells[runsColStarted].(*inputs.Label)
	if !ok {
		t.Fatalf("started cell = %T, want a Label", node.Cells[runsColStarted])
	}
	if cell.Text == raw || cell.Text == "" || cell.Text != node.Texts[runsColStarted] {
		t.Errorf("started cell = %q (Texts %q), want the formatted start", cell.Text, node.Texts[runsColStarted])
	}
	if got := node.Cells[2].(*inputs.Label).Text; got != "garnish" {
		t.Errorf("repo cell = %q, want garnish", got)
	}
}
