package pages

import (
	"encoding/json"
	"image"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/runsfeed"
	"example.com/garnish/conformance/pagecheck"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/mainwindow"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// The Training page is a run table over a vertical Stepper bound to the
// selected run's record; one card per workflow state reads the same ticket.
// These tests run it against a stand-in omni so the whole path — the table's
// dataset source, the record scope, the rail source — is the real one.

// trainingServer is a stand-in omni answering the queries the page makes.
type trainingServer struct {
	*httptest.Server
	mu        sync.Mutex
	seen      []string
	vars      []map[string]any
	rows      []map[string]any // sftTrainings, newest first
	scores    []map[string]any // holdoutScores for any run
	plugins   []string         // plugin routes called; a move must add none
	mutations []map[string]any // updateSftTrainings variables received
	// deny, when non-empty, is the server's refusal for updateSftTrainings.
	deny string
	// denyDataOnly, when true, refuses only the data-only reason write
	// (mutations carrying "d") and lets the state move succeed: the shape
	// of a reason write that fails after the move.
	denyDataOnly bool
}

// railNames are the kind's states in rail order; each is its own state id.
var railNames = []string{"spec", "planning", "generating", "holdout", "baseline", "budget", "training", "mining", "misfits", "comparing", "adopting", "done", "withdrawn"}

func newTrainingServer(t *testing.T, rows ...map[string]any) *trainingServer {
	t.Helper()
	s := &trainingServer{rows: rows}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req map[string]any
		_ = json.Unmarshal(body, &req)
		w.Header().Set("Content-Type", "application/json")
		if strings.HasPrefix(r.URL.Path, "/plugin/") {
			s.mu.Lock()
			s.plugins = append(s.plugins, r.URL.Path)
			s.mu.Unlock()
			http.NotFound(w, r)
			return
		}
		query, _ := req["query"].(string)
		vars, _ := req["variables"].(map[string]any)
		s.mu.Lock()
		s.seen = append(s.seen, query)
		s.vars = append(s.vars, vars)
		if strings.Contains(query, "updateSftTrainings") {
			s.mutations = append(s.mutations, vars)
			deny := s.deny
			if deny != "" && s.denyDataOnly {
				if _, ok := vars["d"]; !ok {
					deny = ""
				}
			}
			s.mu.Unlock()
			if deny != "" {
				_ = json.NewEncoder(w).Encode(map[string]any{"errors": []any{map[string]any{"message": deny}}})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"updateSftTrainings": map[string]any{"id": vars["id"]}}})
			return
		}
		s.mu.Unlock()
		out := func(field string, v any) {
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{field: v}})
		}
		switch {
		case strings.Contains(query, "workflowStates"):
			var states []map[string]any
			for _, n := range railNames {
				turn := "computer"
				if n == "spec" || n == "adopting" || n == "done" || n == "withdrawn" {
					turn = "human"
				}
				states = append(states, map[string]any{"id": n, "name": n, "turn": turn, "category": "open"})
			}
			out("workflowStates", states)
		case strings.Contains(query, "sftTrainingsByID"):
			id, _ := vars["id"].(string)
			for _, row := range s.rows {
				if row["id"] == id {
					out("sftTrainingsByID", row)
					return
				}
			}
			out("sftTrainingsByID", nil)
		case strings.Contains(query, "holdoutScores"):
			out("holdoutScores", s.scores)
		case strings.Contains(query, "labels("):
			out("labels", []any{})
		case strings.Contains(query, "sftTrainings"):
			out("sftTrainings", s.rows)
		default:
			_, _ = w.Write([]byte(`{"data":{}}`))
		}
	}))
	t.Cleanup(s.Server.Close)
	return s
}

func (s *trainingServer) queries() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.seen...)
}

// runRow is one sftTrainings row the way the server returns it.
func runRow(id, title, state string) map[string]any {
	return map[string]any{
		"id": id, "title": title, "dataset": "train_v4.jsonl", "base": "Qwen3.5-2B", "outDir": "train/out/" + id,
		"minClassAccuracy": 0.8, "holdout": nil, "baselineScore": nil, "tunedScore": nil, "worstClass": nil,
		"worstClassAccuracy": nil, "misfitsOpen": nil, "description": "", "createdAt": "2026-10-01T00:00:00Z",
		"state":   map[string]any{"name": state, "turn": "computer", "category": "open"},
		"stateId": state, "data": map[string]any{},
	}
}

// useTrainingServer points the app at srv in an isolated config dir and an
// empty corpus dir, and installs the light theme (a headless render with no
// theme is blank with no error).
func useTrainingServer(t *testing.T, srv *trainingServer) (corpus string) {
	t.Helper()
	theme.SetTheme(themes.Light())
	useFakeOmni(t, &fakeOmni{Server: srv.Server})
	// useFakeOmni points serverURL at <url>/query; this stand-in answers any path.
	// The corpus dir goes into the same redirected settings file, after
	// useFakeOmni, so the server URL and API key it stored are kept.
	corpus = t.TempDir()
	cfg := appsettings.Load()
	cfg.CorpusDir = corpus
	if err := appsettings.Save(cfg); err != nil {
		t.Fatal(err)
	}
	return corpus
}

// pumpTraining runs frames until cond holds or the deadline passes.
func pumpTraining(t *testing.T, mw *mainwindow.MainWindow, w, h int, cond func() bool, what string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		mw.MeasureAndLayout(w, h)
		mw.UpdateRoot()
		if cond() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// openTraining constructs the page, mounts it in a main window and activates
// the run table's source (a mounted widget's OnAppear does this live).
func openTraining(t *testing.T, srv *trainingServer) (*Training, *mainwindow.MainWindow) {
	t.Helper()
	tr := NewTraining()
	mw := newTestWindow(t, tr)
	mw.MeasureAndLayout(1280, 900)
	if tr.runsTable == nil || tr.runsTable.OnAppear == nil {
		t.Fatal("the run table has no data source to activate")
	}
	tr.runsTable.OnAppear()
	return tr, mw
}

// tableRows are the run table's rows as laid out: a source-bound Tree
// keeps no static root, its rows are the visible nodes that carry a source
// key (the trailing empty node is the table's own add row).
func tableRows(tr *Training) []*inputs.TreeNode {
	var rows []*inputs.TreeNode
	for _, n := range tr.runsTable.VisibleNodes() {
		if tr.runsTable.RowKeyOf(n) != "" {
			rows = append(rows, n)
		}
	}
	return rows
}

// The page renders with ink: the designed header, table, rail and strip all
// paint something over the surface colour.
func TestTraining_RendersWithInk(t *testing.T) {
	srv := newTrainingServer(t, runRow("r1", "SFT train_v4.jsonl on Qwen3.5-2B", "holdout"))
	useTrainingServer(t, srv)
	tr, mw := openTraining(t, srv)
	pumpTraining(t, mw, 1280, 900, func() bool { return len(tableRows(tr)) == 1 }, "the run row")

	surf := canvas.NewCPUSurface(1280, 900)
	bg := theme.Active().Tokens.Surface
	surf.FillRect(image.Rect(0, 0, 1280, 900), bg)
	mw.DrawSurface(surf)
	img := surf.Image()
	base := img.RGBAAt(0, 0)
	ink := 0
	for y := 0; y < 900; y += 2 {
		for x := 0; x < 1280; x += 2 {
			if img.RGBAAt(x, y) != base {
				ink++
			}
		}
	}
	if ink < 500 {
		t.Errorf("the page painted %d sampled ink pixels over its background, want a drawn page", ink)
	}

	// Every anatomy id the page's wiring depends on resolves with its type.
	for id, ok := range map[string]bool{
		"runs-table":    core.FindByID(tr, "runs-table") != nil,
		"stage-tabs":    core.FindByID(tr, "stage-tabs") != nil,
		"status-banner": core.FindByID(tr, "status-banner") != nil,
		"chip-state":    core.FindByID(tr, "chip-state") != nil,
		"gpu-strip":     core.FindByID(tr, "gpu-strip") != nil,
		"new-run":       core.FindByID(tr, "new-run") != nil,
	} {
		if !ok {
			t.Errorf("designed widget %q missing", id)
		}
	}
	if got := tr.stepper.Count(); got != 13 {
		t.Errorf("the rail has %d steps, want the kind's thirteen states", got)
	}
}

// Selecting a run points the Stepper's record scope at its ticket: the rail
// syncs to the run's state with every earlier step completed, the later ones
// pending, and each step's caption is the one live fact it names — an em dash
// where the scores are absent, never a zero.
func TestTraining_SelectingARunSyncsTheRail(t *testing.T) {
	srv := newTrainingServer(t,
		runRow("r2", "SFT second on Qwen3.5-2B", "comparing"),
		runRow("r1", "SFT train_v4.jsonl on Qwen3.5-2B", "holdout"),
	)
	useTrainingServer(t, srv)
	tr, mw := openTraining(t, srv)
	pumpTraining(t, mw, 1280, 900, func() bool { return len(tableRows(tr)) == 2 }, "two run rows")

	if tr.hasRun {
		t.Fatal("a run is shown before any row is selected")
	}
	// Select the run in holdout (the second row, "r1").
	var first *inputs.TreeNode
	for _, n := range tableRows(tr) {
		if string(tr.runsTable.RowKeyOf(n)) == "r1" {
			first = n
		}
	}
	if first == nil {
		t.Fatalf("no row keyed r1 among %d rows", len(tableRows(tr)))
	}
	tr.runsTable.Select(first)
	pumpTraining(t, mw, 1280, 900, func() bool { return tr.stepper.ActiveKey() == "holdout" }, "the rail to sync to holdout")

	if tr.run.ID != "r1" || tr.run.StateName != "holdout" {
		t.Errorf("shown run = %s in %s, want r1 in holdout", tr.run.ID, tr.run.StateName)
	}
	for i, st := range railNames {
		done := tr.stepper.IndexOfStepKey(st) < tr.stepper.IndexOfStepKey("holdout")
		// A completed step wears the check disc; the active and the pending
		// ones do not.
		ind, _ := core.FindByID(tr.stepper, "stage-tabs_step_"+strconv.Itoa(i)+"_ind").(*inputs.Avatar)
		if ind == nil {
			t.Fatalf("step %d has no indicator", i)
		}
		if checked := ind.IsVisible() && ind.Icon == theme.IconCheck; checked != done {
			t.Errorf("step %s completed = %v, want %v for a run in holdout", st, checked, done)
		}
		node := core.FindByID(tr.stepper, "stage-tabs_step_"+strconv.Itoa(i)+"_caption")
		caption := ""
		if l, ok := node.(*inputs.Label); ok {
			caption = l.Text
		}
		switch {
		case done && st != "mining":
			if caption == "not reached" {
				t.Errorf("earlier step %s reads %q", st, caption)
			}
		case !done && st != "holdout":
			if caption != "not reached" {
				t.Errorf("later step %s caption = %q, want not reached", st, caption)
			}
		}
	}
	// The baseline has no scores yet: its caption is "not reached", and the
	// holdout caption, with no corpus on disk, is an em dash, never a zero.
	if c := captionOf(tr, "holdout"); c != runsfeed.Absent {
		t.Errorf("holdout caption with no corpus = %q, want %q", c, runsfeed.Absent)
	}
	if !tr.chips.state.IsVisible() {
		t.Error("the state chip is hidden for a shown run")
	}
}

// Clicking an earlier completed step shows that step and transitions nothing:
// no owner route is called and no ticket is written.
func TestTraining_ClickingAStepShowsItAndTransitionsNothing(t *testing.T) {
	srv := newTrainingServer(t, runRow("r1", "SFT train_v4.jsonl on Qwen3.5-2B", "holdout"))
	useTrainingServer(t, srv)
	tr, mw := openTraining(t, srv)
	pumpTraining(t, mw, 1280, 900, func() bool { return len(tableRows(tr)) == 1 }, "the run row")
	tr.SetRunID("r1")
	pumpTraining(t, mw, 1280, 900, func() bool { return tr.stepper.ActiveKey() == "holdout" }, "the rail to sync")
	// Wait for the page's late loads before clicking: loadEvidence applies the
	// shown run's labels and loadRail binds the rail source, and each of these
	// loads re-syncs the rail to the run's state, which would undo the click.
	pumpTraining(t, mw, 1280, 900, func() bool {
		return tr.stepper.Source() != nil && tr.openLabels >= 0
	}, "the rail source to bind and the evidence to apply")

	g := newGestureHarness(t, tr, 1280, 900)
	// Settle layout, then click the third step's node (index 2: generating).
	g.frame()
	kids := tr.stepper.Children()
	if len(kids) < 3 {
		t.Fatalf("stepper exposes %d children", len(kids))
	}
	b := kids[2].Bounds()
	if b.W <= 0 || b.H <= 0 {
		t.Fatalf("third step has no bounds: %+v", b)
	}
	g.click(render.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})

	if got := tr.stepper.ActiveKey(); got != "generating" {
		t.Errorf("active step after the click = %q, want generating", got)
	}
	if tr.run.StateName != "holdout" {
		t.Errorf("the click changed the run's state to %q", tr.run.StateName)
	}
	for _, q := range srv.queries() {
		if strings.Contains(q, "mutation") || strings.Contains(q, "update") {
			t.Errorf("clicking a step wrote to the server: %s", q)
		}
	}
	srv.mu.Lock()
	plugins := append([]string(nil), srv.plugins...)
	srv.mu.Unlock()
	for _, p := range plugins {
		if strings.Contains(p, "workflow.transition") {
			t.Errorf("clicking a step asked the owner to move the run: %s", p)
		}
	}
}

// Opening the page writes nothing to disk: the settings it reads and the
// corpus it counts are both left exactly as found.
func TestTraining_OpeningWritesNothingToDisk(t *testing.T) {
	srv := newTrainingServer(t, runRow("r1", "SFT train_v4.jsonl on Qwen3.5-2B", "holdout"))
	corpus := useTrainingServer(t, srv)
	if err := os.WriteFile(filepath.Join(corpus, "train_v4.jsonl"), []byte("{\"stratum\":\"a\"}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	config, _ := os.UserConfigDir()
	before := diskSnapshot(t, config, corpus)

	tr, mw := openTraining(t, srv)
	pumpTraining(t, mw, 1280, 900, func() bool { return len(tableRows(tr)) == 1 }, "the run row")
	tr.SetRunID("r1")
	pumpTraining(t, mw, 1280, 900, func() bool { return tr.stepper.ActiveKey() == "holdout" }, "the rail to sync")
	pumpTraining(t, mw, 1280, 900, func() bool { return tr.corpusData.TrainOK }, "the corpus counts")

	if after := diskSnapshot(t, config, corpus); !equalSnapshots(before, after) {
		t.Errorf("opening the page changed the disk:\nbefore %v\nafter  %v", before, after)
	}
}

// With no server configured there is one banner and no run is invented.
func TestTraining_NoServerIsOneBanner(t *testing.T) {
	theme.SetTheme(themes.Light())
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	cfg := appsettings.Load()
	cfg.CorpusDir = t.TempDir()
	if err := appsettings.Save(cfg); err != nil {
		t.Fatal(err)
	}
	tr := NewTraining()
	mw := newTestWindow(t, tr)
	mw.MeasureAndLayout(1280, 900)
	mw.UpdateRoot()
	if tr.banner == nil || !tr.banner.Open || !strings.Contains(tr.banner.BodyText(), "No ticket store") {
		t.Errorf("banner = %q open=%v, want the no-store banner", tr.banner.BodyText(), tr.banner.Open)
	}
	if tr.hasRun {
		t.Error("a run is shown with no server")
	}
}

// snapshotTree lists every file under the roots with its size, so a test can
// prove nothing was created, resized or removed.
func diskSnapshot(t *testing.T, roots ...string) []string {
	t.Helper()
	var out []string
	for _, root := range roots {
		_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			info, _ := d.Info()
			out = append(out, p+"|"+strconv.Itoa(int(info.Size())))
			return nil
		})
	}
	sort.Strings(out)
	return out
}

func equalSnapshots(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// captionOf reads a step's caption off the rail.
func captionOf(tr *Training, state string) string {
	i := tr.stepper.IndexOfStepKey(state)
	if l, ok := core.FindByID(tr.stepper, "stage-tabs_step_"+strconv.Itoa(i)+"_caption").(*inputs.Label); ok {
		return l.Text
	}
	return ""
}

// A run in baseline with no scores recorded reads "—" on its caption, never a
// zero; the step it has not reached reads "not reached".
func TestTraining_CaptionsReadDashWhenScoresAreAbsent(t *testing.T) {
	srv := newTrainingServer(t, runRow("r1", "SFT train_v4.jsonl on Qwen3.5-2B", "baseline"))
	useTrainingServer(t, srv)
	tr, mw := openTraining(t, srv)
	pumpTraining(t, mw, 1280, 900, func() bool { return len(tableRows(tr)) == 1 }, "the run row")
	tr.SetRunID("r1")
	pumpTraining(t, mw, 1280, 900, func() bool {
		return tr.stepper.ActiveKey() == "baseline" && tr.corpusData.TrainOK == false && len(tr.pendingUI) == 0
	}, "the run to show")
	pumpTraining(t, mw, 1280, 900, func() bool { return captionOf(tr, "baseline") != "" }, "the baseline caption")

	if got := captionOf(tr, "baseline"); got != runsfeed.Absent {
		t.Errorf("baseline caption with no scores = %q, want %q", got, runsfeed.Absent)
	}
	if got := captionOf(tr, "budget"); got != "not reached" {
		t.Errorf("budget caption = %q, want not reached", got)
	}
	// The table cells of a run with no scores read em dashes too.
	row := tableRows(tr)[0]
	if cell, ok := tr.runsTable.Designer.CellFromType(row, 4, "Label").(*inputs.Label); !ok || cell.Text != "— → —" {
		t.Errorf("Baseline → Tuned cell = %v, want %q", cell, "— → —")
	}
}

// Accept spec writes the planning state id with the kind's own update
// mutation as the signed-in user; a server refusal lands in the status
// banner verbatim and the run stays where it was.
func TestTraining_ADecisionWritesStateIdDirectlyAndADenialShowsInTheBanner(t *testing.T) {
	srv := newTrainingServer(t, runRow("r1", "SFT train_v4.jsonl on Qwen3.5-2B", "spec"))
	srv.deny = "the spec names no stratum yet"
	useTrainingServer(t, srv)
	tr, mw := openTraining(t, srv)
	pumpTraining(t, mw, 1280, 900, func() bool { return len(tableRows(tr)) == 1 }, "the run row")
	tr.SetRunID("r1")
	pumpTraining(t, mw, 1280, 900, func() bool { return tr.hasRun && tr.run.ID == "r1" }, "the run to show (the designed rail already stands on spec)")

	accept, _ := core.FindByID(tr, "accept-spec").(*inputs.Button)
	if accept == nil || !accept.IsVisible() {
		t.Fatal("Accept spec is not offered to a run in spec")
	}
	accept.TriggerClick()
	pumpTraining(t, mw, 1280, 900, func() bool { return tr.banner.Open && tr.banner.BodyText() != "" }, "the denial banner")

	if got := tr.banner.BodyText(); got != "the spec names no stratum yet" {
		t.Errorf("banner = %q, want the server refusal verbatim", got)
	}
	srv.mu.Lock()
	mutations := append([]map[string]any(nil), srv.mutations...)
	plugins := append([]string(nil), srv.plugins...)
	srv.mu.Unlock()
	if len(mutations) != 1 || mutations[0]["id"] != "r1" || mutations[0]["s"] != "planning" {
		t.Errorf("mutations = %v, want one spec -> planning updateSftTrainings of r1", mutations)
	}
	for _, p := range plugins {
		if strings.Contains(p, "workflow.transition") {
			t.Errorf("plugin calls = %v, want none to /plugin/mci.workflow.transition", plugins)
		}
	}
	if tr.run.StateName != "spec" {
		t.Errorf("a denied move changed the shown run to %q", tr.run.StateName)
	}
}

// Withdraw asks why before it moves anything; the move writes the state
// first and the reason follows in a second mutation under
// data.withdrawn.reason for the withdrawn step to show. Cancel moves
// nothing.
func TestTraining_WithdrawAsksForAReasonAndSendsIt(t *testing.T) {
	srv := newTrainingServer(t, runRow("r1", "SFT train_v4.jsonl on Qwen3.5-2B", "spec"))
	useTrainingServer(t, srv)
	tr, mw := openTraining(t, srv)
	pumpTraining(t, mw, 1280, 900, func() bool { return len(tableRows(tr)) == 1 }, "the run row")
	tr.SetRunID("r1")
	pumpTraining(t, mw, 1280, 900, func() bool { return tr.hasRun && tr.run.ID == "r1" }, "the run to show")

	withdraw, _ := core.FindByID(tr, "withdraw-spec").(*inputs.Button)
	if withdraw == nil || !withdraw.IsVisible() {
		t.Fatal("Withdraw is not offered to a run in spec")
	}
	withdraw.TriggerClick()
	d := tr.withdrawDialog()
	if d == nil || !d.IsOpen() {
		t.Fatal("Withdraw moved without asking why")
	}
	cancel, _ := core.FindByID(tr.withdraw, "withdraw-cancel").(*inputs.Button)
	cancel.TriggerClick()
	if d.IsOpen() {
		t.Fatal("Cancel left the dialog open")
	}

	withdraw.TriggerClick()
	in, _ := core.FindByID(tr.withdraw, "withdraw-reason-input").(*inputs.TextInput)
	in.SetText("  coverage never reached ")
	confirm, _ := core.FindByID(tr.withdraw, "withdraw-confirm").(*inputs.Button)
	confirm.TriggerClick()
	pumpTraining(t, mw, 1280, 900, func() bool {
		srv.mu.Lock()
		defer srv.mu.Unlock()
		return len(srv.mutations) >= 2
	}, "the direct mutation and the reason write")

	srv.mu.Lock()
	mutations := append([]map[string]any(nil), srv.mutations...)
	plugins := append([]string(nil), srv.plugins...)
	srv.mu.Unlock()
	if len(mutations) != 2 {
		t.Fatalf("mutations = %v, want the state move and then the reason write", mutations)
	}
	if mutations[0]["s"] != "withdrawn" {
		t.Errorf("first mutation = %v, want the withdraw state move", mutations[0])
	}
	if _, ok := mutations[0]["d"]; ok {
		t.Errorf("the state move carries data = %v, want stateId alone", mutations[0]["d"])
	}
	var reason string
	if d, ok := mutations[1]["d"].(map[string]any); ok {
		if sub, ok := d["withdrawn"].(map[string]any); ok {
			reason, _ = sub["reason"].(string)
		}
	}
	if reason != "coverage never reached" {
		t.Errorf("data.withdrawn.reason = %q in %v, want the trimmed reason", reason, mutations)
	}
	for _, p := range plugins {
		if strings.Contains(p, "workflow.transition") {
			t.Errorf("plugin calls = %v, want none to /plugin/mci.workflow.transition", plugins)
		}
	}
	if d.IsOpen() {
		t.Error("the dialog stayed open after Withdraw")
	}
}

// A reason write that fails after the move succeeded still reloads the run
// and says the reason was not saved, rather than reporting a failed move:
// the state move went out and nothing moves it back.
func TestTraining_WithdrawReasonFailureKeepsTheMove(t *testing.T) {
	srv := newTrainingServer(t, runRow("r1", "SFT train_v4.jsonl on Qwen3.5-2B", "spec"))
	srv.deny = "disk is full"
	srv.denyDataOnly = true
	useTrainingServer(t, srv)
	tr, mw := openTraining(t, srv)
	pumpTraining(t, mw, 1280, 900, func() bool { return len(tableRows(tr)) == 1 }, "the run row")
	tr.SetRunID("r1")
	pumpTraining(t, mw, 1280, 900, func() bool { return tr.hasRun && tr.run.ID == "r1" }, "the run to show")

	tr.move("withdrawn", "stale coverage")
	pumpTraining(t, mw, 1280, 900, func() bool { return tr.banner.Open && tr.banner.BodyText() != "" }, "the not-saved banner")

	if want := "Withdrawn, but the reason was not saved: disk is full"; tr.banner.BodyText() != want {
		t.Errorf("banner = %q, want %q", tr.banner.BodyText(), want)
	}
	srv.mu.Lock()
	mutations := append([]map[string]any(nil), srv.mutations...)
	srv.mu.Unlock()
	if len(mutations) != 2 {
		t.Fatalf("mutations = %v, want the state move and the failed reason write with no move back", mutations)
	}
	if mutations[0]["s"] != "withdrawn" {
		t.Errorf("first mutation = %v, want the withdraw state move", mutations[0])
	}
}

// gridRows are the visible keys of a source-bound grid in the page.
func gridRows(tr *Training, id string) []string {
	tree, _ := core.FindByID(tr, id).(*inputs.Tree)
	if tree == nil {
		return nil
	}
	var out []string
	for _, n := range tree.VisibleNodes() {
		if k := tree.RowKeyOf(n); k != "" {
			out = append(out, string(k))
		}
	}
	return out
}

func expandGrid(tr *Training, id, key string) {
	if tree, _ := core.FindByID(tr, id).(*inputs.Tree); tree != nil {
		tree.ExpandKey(inputs.RowKey(key))
	}
}

// A combined dataset file holds two families whose strata the file name could
// not tell apart. The page counts it by the rows' own family and domain, binds
// the one corpus source to the spec grid, and the grid shows two family rows
// that expand to domains and strata (the regression for deriving a family
// from the file name).
func TestTraining_SpecGridShowsTheFamiliesOfACombinedFile(t *testing.T) {
	srv := newTrainingServer(t, runRow("r1", "SFT combined on Qwen3.5-2B", "spec"))
	corpus := useTrainingServer(t, srv)
	rows := strings.Join([]string{
		`{"family":"triage","domain":"mci","stratum":"widget"}`,
		`{"family":"triage","domain":"mci","stratum":"widget"}`,
		`{"family":"claim-compare","domain":"glimmer","stratum":"verbatim"}`,
		`{"family":"claim-compare","domain":"glimmer","stratum":"verbatim"}`,
		`{"family":"claim-compare","domain":"omni","stratum":"verbatim"}`,
	}, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(corpus, "train_v4.jsonl"), []byte(rows), 0o644); err != nil {
		t.Fatal(err)
	}
	tr, mw := openTraining(t, srv)
	pumpTraining(t, mw, 1280, 900, func() bool { return len(tableRows(tr)) == 1 }, "the run row")
	tr.SetRunID("r1")
	pumpTraining(t, mw, 1280, 900, func() bool { return tr.corpusData.TrainOK }, "the corpus counts")

	if got := gridRows(tr, "spec-grid"); strings.Join(got, ",") != "claim-compare,triage" {
		t.Fatalf("spec grid = %v, want the two families of the combined file", got)
	}
	expandGrid(tr, "spec-grid", "claim-compare")
	expandGrid(tr, "spec-grid", "claim-compare/glimmer")
	want := "claim-compare,claim-compare/glimmer,claim-compare/glimmer/verbatim,claim-compare/omni,triage"
	if got := gridRows(tr, "spec-grid"); strings.Join(got, ",") != want {
		t.Errorf("expanded spec grid = %v, want %s", got, want)
	}
	// The same source feeds the other cards' grids.
	if got := gridRows(tr, "plan-table"); strings.Join(got, ",") != "claim-compare,triage" {
		t.Errorf("plan grid = %v", got)
	}
	// The page's source holds the run's counts: 3 claim-compare rows, 2 triage.
	var root []map[string]any
	tr.grid.Page("", 0, 0, func(p inputs.Page, _ error) {
		for _, r := range p.Items {
			root = append(root, r.Record)
		}
	})
	if len(root) != 2 || root[0]["train"] != 3 || root[1]["train"] != 2 {
		t.Errorf("page source families = %v, want train 3 and 2", root)
	}
}

// After a baseline the Base column fills on the leaves and rolls up on the
// parents: the page sets its source from the run's holdout scores as well as
// its corpus.
func TestTraining_BaselineGridRollsTheScoresUp(t *testing.T) {
	srv := newTrainingServer(t, runRow("r1", "SFT train_v4.jsonl on Qwen3.5-2B", "baseline"))
	srv.scores = []map[string]any{
		{"family": "triage", "domain": "mci", "stratum": "widget", "side": "base", "n": 10, "hits": 9, "accuracy": 0.9},
		{"family": "triage", "domain": "mci", "stratum": "intent", "side": "base", "n": 30, "hits": 12, "accuracy": 0.4},
	}
	useTrainingServer(t, srv)
	tr, mw := openTraining(t, srv)
	pumpTraining(t, mw, 1280, 900, func() bool { return len(tableRows(tr)) == 1 }, "the run row")
	tr.SetRunID("r1")
	pumpTraining(t, mw, 1280, 900, func() bool { return len(tr.scores) == 2 }, "the holdout scores")

	if got := gridRows(tr, "baseline-table"); strings.Join(got, ",") != "triage" {
		t.Fatalf("baseline grid = %v, want the family", got)
	}
	expandGrid(tr, "baseline-table", "triage")
	expandGrid(tr, "baseline-table", "triage/mci")
	tree := core.FindByID(tr, "baseline-table").(*inputs.Tree)
	var texts [][]string
	for _, n := range tree.VisibleNodes() {
		if tree.RowKeyOf(n) != "" {
			texts = append(texts, append([]string{n.Label}, n.Texts[1:]...))
		}
	}
	// Family and domain roll up to the micro 21/40 = 0.525; the leaves keep
	// their own accuracies (intent sorts before widget).
	if len(texts) != 4 || texts[0][3] != "0.525" || texts[1][3] != "0.525" || texts[2][0] != "intent" || texts[2][3] != "0.400" || texts[3][3] != "0.900" {
		t.Errorf("baseline rows = %v", texts)
	}
}

// TestTraining_ComparingPaneHasNoClippingFinding pins bug
// b9259624-3570-4b7e-8956-9ebf5690e256: pagecheck flagged the retired
// TrainingConsoleComparing page (training_console_comparing.glimmer.go) for a
// measure tree clipped at 1000x700. The page was fixed, then deleted with the
// console; its successor is the card cards/training_comparing.glimmer.go,
// mounted as the Comparing step of the Training page. Neither the page nor the
// card may report a clipping finding, nor any finding on the successor ids
// compare-table or stage-comparing. (The card package cannot host this test:
// pagecheck → projectwidgets → cards would cycle.)
func TestTraining_ComparingPaneHasNoClippingFinding(t *testing.T) {
	for _, path := range []string{"training.glimmer.go", "../cards/training_comparing.glimmer.go"} {
		findings, err := pagecheck.CheckGlimmerFile(path, pagecheck.DefaultPageW, pagecheck.DefaultPageH)
		if err != nil {
			t.Fatalf("CheckGlimmerFile %s: %v", path, err)
		}
		for _, f := range findings {
			if f.Rule == "clipping" || strings.Contains(f.Message, "compare-table") || strings.Contains(f.Message, "stage-comparing") {
				t.Errorf("%s: comparing-pane finding: [%s] %s", path, f.Rule, f.Message)
			}
		}
	}
}
