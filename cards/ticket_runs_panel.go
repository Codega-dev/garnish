package cards

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/authstate"
	"example.com/garnish/app/models"
	"example.com/garnish/app/omnifs"
	"example.com/garnish/app/ops"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/server/gqlsource"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// runOutcomeStopped is what a run still marked running reads once its ticket
// is no longer in flight: the executor went away without recording a result.
const runOutcomeStopped = "stopped, no result recorded"

// executorDefault is the model column for a run that named no model.
const executorDefault = "executor default"

// planRunsDataset binds the Runs table to omni's planRuns, newest first. The
// ticket filter is pushed to the source by SetRecordID, never applied locally.
var planRunsDataset = models.Dataset{
	Name:   "plan-runs",
	Target: "ticket-runs-tree",
	Op:     ops.TableQuery{Field: "planRuns"},
	Columns: []models.ColumnBinding{
		{Field: "attempt"}, {Field: "startedAt"}, {Field: "repo"}, {Field: "executor"}, {Field: "model"},
		{Field: "turns"}, {Field: "durationSec"}, {Field: "outcome"}, {Field: "cutOff"},
	},
	OrderBy: []models.OrderClause{{Field: "startedAt", Dir: models.Desc}},
}

// runsColumns lists the visible columns in dataset order; the projection adds
// transcriptPath after them, selected for the Transcript button but shown by
// no column.
var runsColumns = []inputs.TreeColumn{
	{Title: "Attempt", Sizing: inputs.ColumnFixed, Width: 80},
	{Title: "Started", Sizing: inputs.ColumnFixed, Width: 140},
	{Title: "Repo", Sizing: inputs.ColumnFixed, Width: 80},
	{Title: "Executor", Sizing: inputs.ColumnFixed, Width: 80},
	{Title: "Model", Sizing: inputs.ColumnFixed, Width: 120},
	{Title: "Turns", Sizing: inputs.ColumnFixed, Width: 60},
	{Title: "Duration", Sizing: inputs.ColumnFixed, Width: 92},
	{Title: "Outcome", MinWidth: 200},
	{Title: "Cut off", Sizing: inputs.ColumnFixed, Width: 76},
}

const (
	runsColStarted  = 1
	runsColModel    = 4
	runsColDuration = 6
	runsColOutcome  = 7
	runsColCutOff   = 8
)

// transcriptFS is the slice of omni Files the Transcript dialog reads
// through: the listing that resolves a path to a file, the read itself, and
// the per-frame Poll that delivers their callbacks on the UI goroutine.
type transcriptFS interface {
	ReadDir(p string, ref files.Ref, done func([]files.FileEntry, error))
	ReadFile(p string, ref files.Ref, done func([]byte, error))
	Poll()
}

// TicketRunsPanel lists a ticket's plan runs — one row per attempt per repo —
// and opens a run's transcript from omni Files. It paints nothing itself; it
// is a Subtitle, a read-only Tree and a Transcript button.
//
// It shows only when the server has the PlanRuns table and the ticket has at
// least one run, so it stays hidden while loading and for tickets that never
// ran, whatever their kind.
//
// **invariant:** the ticket filter lives in the source's query; no row is
// filtered locally.
// **invariant:** background results (the schema gate, row pages, transcript
// reads) reach widgets only through Update on the UI goroutine.
type TicketRunsPanel struct {
	*core.BaseWidget

	title *inputs.Label
	tree  *inputs.Tree
	btn   *inputs.Button
	src   *runsSource

	endpoint, token string
	fs              transcriptFS
	watch           bool

	// stopWatch cancels the live subscription; unmounted records that the
	// panel left the tree, so a gate answer arriving late starts no watch.
	stopWatch context.CancelFunc
	unmounted bool

	recordID string
	filterID string
	gen      int
	rows     int
	inFlight bool
	gate     gateState
	path     string

	mu      sync.Mutex
	pending []func()
}

type gateState int

const (
	gateUnknown gateState = iota
	gateChecking
	gatePassed
	gateFailed
)

// NewTicketRunsPanel builds the panel against the app's server settings.
func NewTicketRunsPanel(id string) *TicketRunsPanel {
	cfg := appsettings.Load()
	p := newTicketRunsPanel(id, cfg.ServerURL, cfg.DataToken(), omnifs.NewUploadsFS(gql.ClientFromAppSettings()))
	p.src.SetAPIKeyFn(func() string { return appsettings.Load().DataToken() })
	p.src.SetAuthFailFn(authstate.Fail)
	p.watch = true
	return p
}

func newTicketRunsPanel(id, endpoint, token string, fs transcriptFS) *TicketRunsPanel {
	p := &TicketRunsPanel{BaseWidget: core.NewBaseWidget(id), endpoint: endpoint, token: token, fs: fs}
	p.Build()
	p.Hints.StretchH = 1

	p.title = core.FindByID(p, p.ID()+"-title").(*inputs.Label)
	p.tree = core.FindByID(p, p.ID()+"-tree").(*inputs.Tree)
	p.btn = core.FindByID(p, p.ID()+"-transcript").(*inputs.Button)
	p.title.Typography = theme.UITextStyleSubtitle
	catalog.ApplyVariant(p.tree, "Tree", "Tree")
	p.tree.SuppressHierarchy = true
	p.tree.OverflowX = inputs.OverflowAuto
	p.tree.HideRoot = true
	p.tree.Selection = inputs.SelectionSingle
	p.tree.SetStretch(1, 0)

	p.btn.SetVisible(false)
	p.btn.SubscribeClicked(p.openTranscript)

	fields := append(gqlsource.FieldsFromColumns(runsColumns, planRunsDataset.Fields()),
		gqlsource.Field{Name: "transcriptPath"})
	p.src = &runsSource{
		Source: gqlsource.NewFromDataset(endpoint, token, planRunsDataset, fields),
		panel:  p,
	}
	p.tree.SetSource(p.src)
	p.tree.SubscribeRowClicked(func(ev inputs.RowActivated) { p.selectRun(ev.Node) })
	p.tree.SubscribeSelectionCountChanged(func(n int) {
		if n == 0 {
			p.selectRun(nil)
		}
	})

	p.OnUpdate = p.update
	p.OnUnmount = func() {
		p.unmounted = true
		p.cancelWatch()
	}
	p.SetVisible(false)
	return p
}

// runsWatch runs the source's live subscription until ctx ends. A var so
// tests can record the context a watch was given.
var runsWatch = func(ctx context.Context, src *gqlsource.Source) { src.Watch(ctx) }

// startWatch starts the subscription on a context the panel owns, ending a
// previous one first.
func (p *TicketRunsPanel) startWatch() {
	p.cancelWatch()
	ctx, cancel := context.WithCancel(context.Background())
	p.stopWatch = cancel
	go runsWatch(ctx, p.src.Source)
}

func (p *TicketRunsPanel) cancelWatch() {
	if p.stopWatch != nil {
		p.stopWatch()
		p.stopWatch = nil
	}
}

// SetRecordID points the panel at ticketID's runs; "" clears it. The panel
// hides until the gate and the first page say there is something to show.
func (p *TicketRunsPanel) SetRecordID(ticketID string) {
	p.recordID = ticketID
	p.gen++
	p.rows = 0
	p.selectRun(nil)
	if ticketID == "" {
		p.applyVisibility()
		return
	}
	p.applyVisibility()
	switch p.gate {
	case gateUnknown:
		p.checkGate()
	case gatePassed:
		p.pushFilter()
	}
}

// SetTicketInFlight tells the panel whether the ticket's state is in
// progress, which decides how a run still marked running reads.
func (p *TicketRunsPanel) SetTicketInFlight(inFlight bool) {
	if p.inFlight == inFlight {
		return
	}
	p.inFlight = inFlight
	if p.gate == gatePassed && p.recordID != "" {
		p.src.Reload()
	}
}

// pushFilter sends the ticket filter to the source. Re-selecting the ticket
// the filter already names changes nothing for SetFilter, so reload by hand.
func (p *TicketRunsPanel) pushFilter() {
	same := p.filterID == p.recordID
	p.filterID = p.recordID
	p.src.SetFilter(map[string]any{"ticketId": map[string]any{"_eq": p.recordID}})
	if same {
		p.src.Reload()
	}
}

func (p *TicketRunsPanel) checkGate() {
	p.gate = gateChecking
	endpoint, token := p.endpoint, p.token
	go func() {
		ok := gqlsource.PlanRunsAvailable(endpoint, token)
		p.post(func() {
			if !ok {
				p.gate = gateFailed
				p.applyVisibility()
				return
			}
			p.gate = gatePassed
			p.src.Activate()
			if p.recordID != "" {
				p.pushFilter()
			}
			if p.watch && !p.unmounted {
				p.startWatch()
			}
		})
	}()
}

func (p *TicketRunsPanel) post(fn func()) {
	p.mu.Lock()
	p.pending = append(p.pending, fn)
	p.mu.Unlock()
}

func (p *TicketRunsPanel) update() {
	p.mu.Lock()
	fns := p.pending
	p.pending = nil
	p.mu.Unlock()
	for _, fn := range fns {
		fn()
	}
	if p.gate == gatePassed {
		p.src.Poll()
	}
	if p.fs != nil {
		p.fs.Poll()
	}
}

// firstPage records how many runs the ticket has, from the first page of the
// current query. A page requested before the last SetRecordID is stale.
func (p *TicketRunsPanel) firstPage(gen, n int, err error) {
	if gen != p.gen {
		return
	}
	if err != nil {
		n = 0
	}
	p.rows = n
	p.applyVisibility()
}

func (p *TicketRunsPanel) applyVisibility() {
	p.SetVisible(p.gate == gatePassed && p.recordID != "" && p.rows > 0)
}

// selectRun follows the table's selection: the Transcript button shows only
// for a run that recorded a transcript path.
func (p *TicketRunsPanel) selectRun(n *inputs.TreeNode) {
	p.path = ""
	if n != nil && n.Record != nil {
		p.path = gqlsource.FormatRecordValue(n.Record, "transcriptPath")
	}
	p.btn.SetVisible(p.path != "")
}

// openTranscript reads the selected run's transcript from omni Files into a
// read-only plain-text editor. The flavor is plain text because a transcript
// is not authored markdown and must not be linted. A read failure shows its
// error in the dialog body.
func (p *TicketRunsPanel) openTranscript() {
	path := p.path
	if path == "" || p.fs == nil {
		return
	}
	dlg := dialogs.NewDialog(p.ID() + "-transcript-dialog")
	dlg.Title = "Transcript"
	dlg.MaxWidthVariant = dialogs.DialogMaxWidthLG
	dlg.SetParent(p)
	body := NewTranscriptBody(p.ID() + "-transcript-body")
	dlg.SetContent(body)
	closeBtn := inputs.NewButton(p.ID()+"-transcript-close", "Close")
	closeBtn.SetVariant(theme.ButtonText)
	closeBtn.SubscribeClicked(dlg.Close)
	dlg.AddAction(closeBtn)
	dlg.OpenIn(p)

	fail := func(err error) { body.ShowError(fmt.Sprintf("Could not read %s: %v", path, err)) }
	// ReadFile resolves a path through the listing, so list first.
	p.fs.ReadDir("/", "", func(_ []files.FileEntry, err error) {
		if err != nil {
			fail(err)
			return
		}
		p.fs.ReadFile(path, "", func(data []byte, err error) {
			if err != nil {
				fail(err)
				return
			}
			body.ShowText(string(data))
		})
	})
}

// runsSource presents a plan-run page for reading: it turns the raw record
// into the cells the table shows (duration as "12m 3s", a null model as
// "executor default", an unfinished run's outcome by whether the ticket is
// still in flight), exposes only the visible columns, and reports the first
// page's size to the panel. The record keeps the raw values.
type runsSource struct {
	*gqlsource.Source
	panel *TicketRunsPanel
}

func (s *runsSource) Columns() []inputs.TreeColumn { return runsColumns }

func (s *runsSource) Page(parent inputs.RowKey, offset, limit int, done func(inputs.Page, error)) {
	gen := s.panel.gen
	s.Source.Page(parent, offset, limit, func(pg inputs.Page, err error) {
		if err == nil {
			for i := range pg.Items {
				s.present(&pg.Items[i])
			}
		}
		if parent == "" && offset == 0 {
			s.panel.firstPage(gen, len(pg.Items), err)
		}
		done(pg, err)
	})
}

func (s *runsSource) present(row *inputs.Row) {
	rec := row.Record
	if len(row.Texts) < len(runsColumns) {
		return
	}
	raw := append([]string(nil), row.Texts...)
	row.Texts[runsColStarted] = formatRunStart(gqlsource.RecordValue(rec, "startedAt"))
	if v := gqlsource.RecordValue(rec, "model"); v == nil || gqlsource.FormatRecordValue(rec, "model") == "" {
		row.Texts[runsColModel] = executorDefault
	}
	row.Texts[runsColDuration] = formatRunDuration(gqlsource.RecordValue(rec, "durationSec"))
	row.Texts[runsColOutcome] = runOutcomeText(gqlsource.FormatRecordValue(rec, "outcome"), s.panel.inFlight)
	row.Texts[runsColCutOff] = formatRunCutOff(gqlsource.RecordValue(rec, "cutOff"))
	for i := range runsColumns {
		if i < len(row.Cells) && row.Cells[i] != nil {
			text := row.Texts[i]
			// A column present left alone keeps the source's formatted text
			// (a timestamp reads as the Tree shows it, not raw).
			if lbl, ok := row.Cells[i].(*inputs.Label); ok && text == raw[i] {
				text = lbl.Text
			}
			row.Cells[i] = inputs.NewLabel(fmt.Sprintf("run-%s-%d", row.Key, i), text)
		}
	}
	if len(row.Texts) > 0 {
		row.Label = row.Texts[0]
	}
}

// formatRunDuration renders a run's seconds as "12m 3s" ("1h 2m 3s" past an
// hour); a missing duration is empty.
func formatRunDuration(v any) string {
	secs, ok := v.(float64)
	if !ok {
		return ""
	}
	total := int(secs + 0.5)
	h, m, s := total/3600, total%3600/60, total%60
	switch {
	case h > 0:
		return fmt.Sprintf("%dh %dm %ds", h, m, s)
	case m > 0:
		return fmt.Sprintf("%dm %ds", m, s)
	}
	return fmt.Sprintf("%ds", s)
}

// runOutcomeText words a run's outcome. A run recorded as still running is
// only running while its ticket is in flight; otherwise nothing is going to
// finish it.
func runOutcomeText(outcome string, inFlight bool) string {
	if strings.EqualFold(outcome, "running") && !inFlight {
		return runOutcomeStopped
	}
	return outcome
}

func formatRunStart(v any) string {
	s, _ := v.(string)
	if s == "" {
		return ""
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return s
	}
	return t.Local().Format("2006-01-02 15:04")
}

func formatRunCutOff(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case bool:
		if x {
			return "yes"
		}
		return ""
	}
	return gqlsource.FormatRecordValue(map[string]any{"v": v}, "v")
}
