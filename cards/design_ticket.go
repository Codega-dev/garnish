package cards

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"example.com/garnish/app/databinding"
	"example.com/garnish/app/designs"
	"example.com/garnish/app/pagedesign"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/server/gqlsource"
	"example.com/garnish/app/tickets"
	"github.com/ricochet2200/glimmer/core"
)

func init() {
	tickets.Register(tickets.Spec{
		Kind:         "designs",
		View:         "",
		ExtraColumns: []string{"name", "designKind", "repo", "executor", "model", "description", "data"},
		New:          func() tickets.View { return NewDesignTicketPanel() },
	})
}

// DesignTicketPanel is the compiled view for the Designs ticket kind. For
// a page-model design (kind page run by the pagemodel executor) with a
// bundle it shows the page design view; for any other design, a page-kind
// Claude Design one included, whose mci.design.bundle lists
// boards (or reports a round running) it shows the board design view; for
// every other design (or one whose bundle has not landed yet) it shows the
// base fields and the comments pane as the base view does.
//
// It is push-first for rows and fetch-on-id for typed selections: SetRow
// renders a pushed anchor row, SetRecordID loads the bundle for a ticket
// the queue filter hides. Either tolerates absence by clearing.
//
// **invariant:** SetRow(nil) and SetRecordID("") both clear — the host
// clears the hidden view whenever it shows another, so no view keeps a
// stale ticket.
type DesignTicketPanel struct {
	*core.BaseWidget

	page  *PageDesignView
	board *DesignBoardView
	base  *TicketDetails

	row map[string]any
	mu  sync.Mutex
	// BundleForID loads the bundle for a ticket id the queue hides (the
	// host calls SetRecordID there). Nil means the live client over the
	// app settings; tests inject a fake so routing stays offline.
	BundleForID func(ctx context.Context, ticketID string) (pagedesign.Bundle, bool)
	// DesignBundleFor loads the mci.design.bundle of a widget or card
	// design. Nil means the live client; tests inject a fake. ok is false
	// when the ticket is not such a design or has nothing to show yet.
	DesignBundleFor func(ctx context.Context, ticketID string) (designs.Bundle, bool)

	rowID string
	// openedID is the id a SetRecordID with no bundle fell back to showing
	// as a bare base view (a page design whose first round failed). UI
	// thread only.
	openedID string
	q        uiQueue // results of the fetch goroutines, drained on the UI thread
	// notesPub tells subscribers the shown design's notes changed when a
	// ticket change lands on the base view (the design halves publish
	// their own changes through the annotator).
	notesPub core.Publisher[struct{}]
}

// post hands fn to the UI thread; OnUpdate drains it wherever the panel is
// hosted.
func (p *DesignTicketPanel) post(fn func()) { p.q.post(fn) }

// SetBundleForID installs the BundleForID loader. It takes p.mu so an
// in-flight fetch goroutine never reads the field while a setter writes it.
func (p *DesignTicketPanel) SetBundleForID(f func(ctx context.Context, ticketID string) (pagedesign.Bundle, bool)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.BundleForID = f
}

// SetDesignBundleFor installs the DesignBundleFor loader under p.mu.
func (p *DesignTicketPanel) SetDesignBundleFor(f func(ctx context.Context, ticketID string) (designs.Bundle, bool)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.DesignBundleFor = f
}

// bundleForID returns the current BundleForID loader, or the live one.
func (p *DesignTicketPanel) bundleForID() func(ctx context.Context, ticketID string) (pagedesign.Bundle, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.BundleForID != nil {
		return p.BundleForID
	}
	return liveBundleForID
}

// designBundleFor returns the current DesignBundleFor loader, or the live one.
func (p *DesignTicketPanel) designBundleFor() func(ctx context.Context, ticketID string) (designs.Bundle, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.DesignBundleFor != nil {
		return p.DesignBundleFor
	}
	return liveDesignBundleForID
}

// update runs the posted functions, then the halves' own, so a hidden half
// still lands its results.
func (p *DesignTicketPanel) update() {
	p.q.drain()
	if p.page != nil {
		p.page.update()
	}
	if p.board != nil {
		p.board.update()
	}
}

// NewDesignTicketPanel constructs the view: the page design view with the
// base ticket beneath it, the base showing until a page-model bundle
// arrives.
//
// The static skeleton (page, board and base views) lives in
// design_ticket.glimmer.go; this wires the declared controls.
func NewDesignTicketPanel() *DesignTicketPanel {
	p := &DesignTicketPanel{BaseWidget: core.NewBaseWidget("design-ticket")}
	p.Build()
	p.page, _ = core.FindByID(p, "page-design").(*PageDesignView)
	p.board, _ = core.FindByID(p, "design-board").(*DesignBoardView)
	p.base, _ = core.FindByID(p, "ticket-details").(*TicketDetails)
	if p.page != nil {
		p.page.SetClient(pagedesign.New(gqlClientCaller{}))
	}
	if p.board != nil {
		p.board.SetClient(designs.New(gqlClientCaller{}).WithGraphQL(gqlClientCaller{}))
	}
	if p.base != nil {
		p.base.Base().SetVisible(true)
	}
	if p.page != nil {
		p.page.Base().SetVisible(false)
	}
	if p.board != nil {
		p.board.Base().SetVisible(false)
	}
	databinding.AttachRecord(p, databinding.BindRecord(databinding.RecordConfig{
		Apply: func(row map[string]any) { p.applyRow(row) },
	}))
	p.OnUpdate = p.update
	p.applyRow(nil)
	return p
}

// SetRow renders a pushed row with no query. Nil clears. A page design
// with a page-model bundle shows the page design view; every other design
// shows the base view.
func (p *DesignTicketPanel) SetRow(row map[string]any) {
	databinding.SetRecordRow(p, row)
}

// SetRecordID loads the bundle for a ticket the queue hides; "" clears.
// The fetch runs off the UI thread and posts its result back; a selection
// that moved on discards the late result.
func (p *DesignTicketPanel) SetRecordID(id string) {
	if strings.TrimSpace(id) == "" {
		databinding.SetRecordRow(p, nil)
		return
	}
	load := p.bundleForID()
	want := strings.TrimSpace(id)
	p.mu.Lock()
	p.rowID = want
	p.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		b, ok := load(ctx, want)
		if !ok {
			p.fetchBoards(ctx, want)
			return
		}
		p.post(func() {
			if !p.selected(want) {
				return
			}
			p.base.Base().SetVisible(false)
			p.board.Base().SetVisible(false)
			p.page.Base().SetVisible(true)
			p.page.SetTicket(want, "", b)
			p.Repaint()
		})
	}()
}

// selected reports whether id is still the current selection. Every fetch
// sets the selection before it starts, so an empty one means the panel was
// cleared since, and a late result for a cleared panel is dropped too.
func (p *DesignTicketPanel) selected(id string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return id != "" && p.rowID == id
}

// fetchBoards loads the design bundle of a widget or card design and, when
// it has boards or a round running, posts the board view. It runs off the UI
// thread; a selection that moved on discards the late result when the
// posted function runs.
func (p *DesignTicketPanel) fetchBoards(ctx context.Context, id string) {
	b, ok := p.designBundleFor()(ctx, id)
	if !ok {
		p.post(func() { p.showBare(id) })
		return
	}
	p.post(func() {
		if !p.selected(id) {
			return
		}
		p.showBoards(id, b)
	})
}

// showBare shows the base view for a ticket opened by id alone that has no
// bundle to show: a page design whose first round failed still opens, with
// its anchor, rather than leaving the previous ticket on screen. A ticket
// the host already pushed a row for keeps that row.
func (p *DesignTicketPanel) showBare(id string) {
	if !p.selected(id) || p.row != nil && databinding.AsString(gqlsource.RecordValue(p.row, "id")) == id {
		return
	}
	p.openedID = id
	p.showBase(map[string]any{"id": id, "kind": "designs", "title": id})
}

// Opened reports whether the panel has finished loading id: it shows the
// ticket's page or board design, or the bare base view of a ticket with no
// bundle. UI thread only.
func (p *DesignTicketPanel) Opened(id string) bool {
	return id != "" && (p.page.TicketID() == id || p.board.TicketID() == id || p.openedID == id)
}

// showBoards switches to the board view on b.
func (p *DesignTicketPanel) showBoards(id string, b designs.Bundle) {
	p.base.Base().SetVisible(false)
	p.page.Base().SetVisible(false)
	p.board.Base().SetVisible(true)
	p.board.SetBundle(id, b)
	p.Repaint()
}

// ShowPageRound shows the page design view on the stored round b of id.
func (p *DesignTicketPanel) ShowPageRound(id string, b pagedesign.Bundle) {
	p.base.Base().SetVisible(false)
	p.board.Base().SetVisible(false)
	p.page.Base().SetVisible(true)
	p.page.SetTicket(id, "", b)
	p.Repaint()
}

// Board returns the board design half, so tests and the host can drive it.
func (p *DesignTicketPanel) Board() *DesignBoardView { return p.board }

// OpenNotes returns the open notes of the design the panel shows, across
// every board or alternative, ordered by the view's tab or alternative
// order and then by mark. It is empty when the panel shows no design or a
// design through the base view. UI thread only.
func (p *DesignTicketPanel) OpenNotes() []NoteRow {
	if p == nil {
		return nil
	}
	if p.page != nil && p.page.Base().IsVisible() {
		return p.page.openNotes()
	}
	if p.board != nil && p.board.Base().IsVisible() {
		return p.board.openNotes()
	}
	return nil
}

// SubscribeNotesChanged registers fn to run on the UI thread after every
// change to the stored notes (saved, edited, removed, settled) and after
// every bundle load or ticket change. It returns the unsubscribe handle.
func (p *DesignTicketPanel) SubscribeNotesChanged(fn func()) func() {
	if p == nil || fn == nil {
		return func() {}
	}
	var unsubs []func()
	if p.page != nil {
		unsubs = append(unsubs, p.page.notesChangedPub.Subscribe(func(struct{}) { fn() }))
	}
	if p.board != nil {
		unsubs = append(unsubs, p.board.notesChangedPub.Subscribe(func(struct{}) { fn() }))
	}
	unsubs = append(unsubs, p.notesPub.Subscribe(func(struct{}) { fn() }))
	return func() {
		for _, u := range unsubs {
			u()
		}
	}
}

// ShowNote selects the board's tab (or the alternative) alt, then opens
// mark's note box exactly as a click on the mark does. It returns false,
// changing nothing, when no open note has that alt and mark (or the panel
// shows no design). UI thread only.
func (p *DesignTicketPanel) ShowNote(alt string, mark int) bool {
	if p == nil {
		return false
	}
	if p.page != nil && p.page.Base().IsVisible() {
		return p.page.showNote(alt, mark)
	}
	if p.board != nil && p.board.Base().IsVisible() {
		return p.board.showNote(alt, mark)
	}
	return false
}

// RefreshRunning reloads the board view's bundle while a round runs, so
// the round's landing replaces the progress.
func (p *DesignTicketPanel) RefreshRunning() {
	if p.board.Base().IsVisible() && p.board.Running() {
		p.board.Refresh(nil)
	}
}

func (p *DesignTicketPanel) applyRow(row map[string]any) {
	p.row = row
	p.openedID = ""
	id := ""
	if row != nil {
		id = strings.TrimSpace(databinding.AsString(gqlsource.RecordValue(row, "id")))
	}
	p.mu.Lock()
	p.rowID = id
	p.mu.Unlock()
	if row == nil {
		p.showBase(nil)
		return
	}
	if b, ok := PageBundleFromRow(row); ok {
		p.showPage(row, b)
		return
	}
	p.showBase(row)
	if id != "" && !IsPageModelRow(row) && !RouteUndecided(row) {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			p.fetchBoards(ctx, id)
		}()
	}
}

// IsPageModelRow reports whether a Designs row is a page-model design: the
// one the page view and mci.page.* own. A design opens the page view by how
// it is made, not by its kind alone — a page-kind design run by Claude
// Design is a board design, served by mci.design.*.
func IsPageModelRow(row map[string]any) bool {
	return isPageDesignRow(row, rowData(row))
}

// RouteUndecided reports a page-kind row that does not say how it is made:
// it carries no executor and no data (the Designs list selects neither, to
// keep its columns). The panel then asks mci.page.bundle first, which
// refuses a design the page model does not own, and falls back to the boards.
func RouteUndecided(row map[string]any) bool {
	if row == nil || IsPageModelRow(row) {
		return false
	}
	data := rowData(row)
	if k, _ := row["designKind"].(string); !strings.EqualFold(strings.TrimSpace(k), "page") {
		return false
	}
	_, hasExecutor := row["executor"]
	return !hasExecutor && len(data) == 0
}

func (p *DesignTicketPanel) showBase(row map[string]any) {
	p.base.SetRow(row)
	p.base.Base().SetVisible(true)
	p.page.Base().SetVisible(false)
	p.board.Base().SetVisible(false)
	if row == nil && p.board != nil {
		// Clearing the board clears its annotator, which publishes.
		p.board.SetBundle("", designs.Bundle{})
	} else {
		p.notesPub.Publish(struct{}{})
	}
	p.Repaint()
}

func (p *DesignTicketPanel) showPage(row map[string]any, b pagedesign.Bundle) {
	p.base.Base().SetVisible(false)
	p.board.Base().SetVisible(false)
	p.page.Base().SetVisible(true)
	p.page.SetTicket(
		strings.TrimSpace(databinding.AsString(gqlsource.RecordValue(row, "id"))),
		strings.TrimSpace(databinding.AsString(gqlsource.RecordValue(row, "state.name"))),
		b,
	)
	p.Repaint()
}

// Page returns the page design half, so the host can wire its canvas
// hook and tests can drive it.
func (p *DesignTicketPanel) Page() *PageDesignView { return p.page }

func liveBundleForID(ctx context.Context, ticketID string) (pagedesign.Bundle, bool) {
	b, err := pagedesign.New(gqlClientCaller{}).Bundle(ctx, ticketID, 0)
	if err != nil {
		return pagedesign.Bundle{}, false
	}
	if len(b.Alts) == 0 {
		return pagedesign.Bundle{}, false
	}
	return b, true
}

func liveDesignBundleForID(ctx context.Context, ticketID string) (designs.Bundle, bool) {
	b, err := designs.New(gqlClientCaller{}).Bundle(ctx, ticketID)
	if err != nil || (!b.HasBoards() && b.Running == nil) {
		return designs.Bundle{}, false
	}
	return b, true
}

type gqlClientCaller struct{}

func (gqlClientCaller) PluginCall(ctx context.Context, handler string, body any) (json.RawMessage, error) {
	return gql.ClientFromAppSettings().PluginCall(ctx, handler, body)
}

// Execute runs a GraphQL document against the app's server: the brief
// save's updateDesigns.
func (gqlClientCaller) Execute(ctx context.Context, document string, vars map[string]any) (json.RawMessage, error) {
	return gql.ClientFromAppSettings().Execute(ctx, document, vars)
}

// PageBundleFromRow reads the page-model bundle off a Designs queue row:
// data.rounds latest, else data.bundle, else data as the bundle itself.
// ok is false for widget and card designs and for rows with no bundle.
func PageBundleFromRow(row map[string]any) (pagedesign.Bundle, bool) {
	data := rowData(row)
	if len(data) == 0 {
		return pagedesign.Bundle{}, false
	}
	if !isPageDesignRow(row, data) {
		return pagedesign.Bundle{}, false
	}
	if rounds, ok := data["rounds"].([]any); ok && len(rounds) > 0 {
		if last, ok := rounds[len(rounds)-1].(map[string]any); ok {
			if b, ok := decodeBundleMap(last); ok {
				return b, true
			}
		}
	}
	if inner, ok := data["bundle"].(map[string]any); ok {
		if b, ok := decodeBundleMap(inner); ok {
			return b, true
		}
	}
	if b, ok := decodeBundleMap(data); ok && len(b.Alts) > 0 {
		return b, true
	}
	return pagedesign.Bundle{}, false
}

// isPageDesignRow reports a page-model design: designKind page and (executor
// pagemodel, or data.engine pagemodel, or data that carries page-model
// rounds). A page-kind design with none of those is a Claude Design one.
func isPageDesignRow(row map[string]any, data map[string]any) bool {
	pageKind := false
	for _, key := range []string{"designKind", "design_kind"} {
		for _, holder := range []map[string]any{row, data} {
			if k, _ := holder[key].(string); strings.EqualFold(strings.TrimSpace(k), "page") {
				pageKind = true
			}
		}
	}
	// The row's own kind is the ticket kind ("designs"); only the data blob's
	// kind can name the design kind.
	if k, _ := data["kind"].(string); strings.EqualFold(strings.TrimSpace(k), "page") {
		pageKind = true
	}
	if !pageKind {
		return false
	}
	for _, holder := range []map[string]any{row, data} {
		for _, key := range []string{"executor", "engine"} {
			if v, _ := holder[key].(string); strings.EqualFold(strings.TrimSpace(v), "pagemodel") {
				return true
			}
		}
	}
	for _, key := range []string{"rounds", "bundle", "alts", "brief"} {
		if _, ok := data[key]; ok {
			return true
		}
	}
	return false
}

func decodeBundleMap(m map[string]any) (pagedesign.Bundle, bool) {
	raw, err := json.Marshal(m)
	if err != nil {
		return pagedesign.Bundle{}, false
	}
	var b pagedesign.Bundle
	if err := json.Unmarshal(raw, &b); err != nil {
		return pagedesign.Bundle{}, false
	}
	if len(b.Alts) == 0 {
		return pagedesign.Bundle{}, false
	}
	return b, true
}

func rowData(row map[string]any) map[string]any {
	if row == nil {
		return map[string]any{}
	}
	switch v := gqlsource.RecordValue(row, "data").(type) {
	case map[string]any:
		return v
	case string:
		out := map[string]any{}
		if strings.TrimSpace(v) != "" {
			_ = json.Unmarshal([]byte(v), &out)
		}
		return out
	}
	return map[string]any{}
}
