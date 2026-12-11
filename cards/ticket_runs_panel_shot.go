//go:build shots

package cards

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"example.com/garnish/app/server/gqlsource"
	"github.com/ricochet2200/glimmer/core"
)

// shotRunsJSON is three runs of one ticket: one that passed, one cut off by
// its turn budget, and one still marked running that nothing is working on.
const shotRunsJSON = `{"data":{"planRuns":[
 {"id":"r3","attempt":3,"startedAt":"2026-10-27T14:20:00Z","repo":"garnish","executor":"claude","model":null,"turns":9,"durationSec":318,"outcome":"running","cutOff":false,"transcriptPath":"/runs/r3.txt"},
 {"id":"r2","attempt":2,"startedAt":"2026-10-27T11:05:00Z","repo":"garnish","executor":"claude","model":"opus","turns":80,"durationSec":3725,"outcome":"failed","cutOff":true,"transcriptPath":"/runs/r2.txt"},
 {"id":"r1","attempt":1,"startedAt":"2026-10-27T09:40:00Z","repo":"mci","executor":"claude","model":"sonnet","turns":23,"durationSec":723,"outcome":"passed","cutOff":false,"transcriptPath":"/runs/r1.txt"}
]}}`

// shotRunsServer answers the PlanRuns gate and the list with shotRunsJSON.
// It lives for the process: a shot run is short and the panel keeps its
// endpoint.
func shotRunsServer() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(string(body), "__type") {
			_, _ = w.Write([]byte(`{"data":{"__type":{"name":"PlanRuns"}}}`))
			return
		}
		_, _ = w.Write([]byte(shotRunsJSON))
	}))
}

// StageTicketRunsShot points p at a local server serving three runs and pumps
// it until the rows land, through the panel's own setters, so a shot shows
// what the page shows.
func StageTicketRunsShot(p *TicketRunsPanel, ticketID string) {
	srv := shotRunsServer()
	p.endpoint, p.token, p.watch = srv.URL, "", false
	p.gate, p.filterID = gateUnknown, ""
	p.src = &runsSource{Source: gqlsource.NewFromDataset(srv.URL, "", planRunsDataset,
		append(gqlsource.FieldsFromColumns(runsColumns, planRunsDataset.Fields()), gqlsource.Field{Name: "transcriptPath"})), panel: p}
	p.tree.SetSource(p.src)
	p.SetTicketInFlight(false)
	p.SetRecordID(ticketID)
	deadline := time.Now().Add(5 * time.Second)
	for !p.IsVisible() && time.Now().Before(deadline) {
		pumpShot(p)
		time.Sleep(10 * time.Millisecond)
	}
	for i := 0; i < 20; i++ {
		pumpShot(p)
		time.Sleep(5 * time.Millisecond)
	}
}

func pumpShot(w core.Widget) {
	w.Update()
	for _, c := range w.Children() {
		pumpShot(c)
	}
}

// TicketRunsPanelShot is the Runs panel alone, with its three runs.
func TicketRunsPanelShot() core.Widget {
	p := NewTicketRunsPanel("ticket-runs")
	StageTicketRunsShot(p, "t-shot")
	return p
}
