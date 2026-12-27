package cards

import (
	"context"
	"image"
	"strings"
	"time"

	"example.com/garnish/app/designs"
	"github.com/ricochet2200/glimmer/browser"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
)

// DesignClient is the mci.design.* surface the board view needs.
// *designs.Client satisfies it; tests substitute a fake.
type DesignClient interface {
	Bundle(ctx context.Context, ticketID string) (designs.Bundle, error)
	Revise(ctx context.Context, ticketID, text, picked string) (string, error)
	Approve(ctx context.Context, ticketID string) (string, error)
	// SaveBrief writes text as the Designs row's description.
	SaveBrief(ctx context.Context, ticketID, text string) error
}

// The four note cards under the brief editor, in display order.
const (
	noteChange = iota
	noteQuestions
	noteDecisions
	noteGaps
	noteCardCount
)

var noteCardIDs = [noteCardCount]string{"db-change-card", "db-questions", "db-decisions", "db-gaps"}

// DesignBoardView is the design view of a widget or card design: a Designs
// ticket (kind widget | card) whose mci.design.bundle lists boards. It
// shows one tab per board with the open tab's board as an inputs.Image
// inside the shared DrawOverlay, where a note is written in a note box on
// its mark (scope kind board, alt = board id, no widget ids), each board
// tab counting its open notes, the description and the
// round's questions, decisions and gaps as read-only text, and the
// shared Revise / Approve bar plus Open canvas. Actions that cannot apply
// are absent, never greyed: while a round runs the view shows progress
// and the actions disappear.
//
// The static skeleton (titles, the tab strip host, stamped hosts, the
// annotator subtree and the shared revise/approve bar) lives in
// design_board_view.glimmer.go Build; the board tabs fill through the
// source bound here, and the four notes cards are declared in Build,
// hidden until the bundle has lines for them, each card's lines fed
// through its declared Data binding. Behaviour wires by id after Build.
//
// **invariant:** SetBundle with an empty ticket id clears — the host clears
// the hidden view whenever it shows another, so no view keeps a stale
// ticket.
type DesignBoardView struct {
	*core.BaseWidget
	annotator
	actionBar

	bundle designs.Bundle
	client DesignClient
	// OnOpenURL opens the canvas URL in the system browser. Nil means the
	// browser package's OpenURL; tests observe it.
	OnOpenURL func(url string)

	header   *inputs.Label
	subhead  *inputs.Label
	progress *inputs.Label
	tabs     *inputs.TabView
	reason   *inputs.Label
	notes    *inputs.Container
	openBtn  *inputs.Button

	// The brief area: the design's brief (the ticket's description) in
	// an editor, Save brief, and the notes cards beneath.
	briefBox  *inputs.Container
	briefEd   *editors.Editor
	briefSave *inputs.Button
	// briefChanged is the caption under the editor shown while the brief
	// differs from the one the last round ran with (Bundle.BriefChanged).
	briefChanged *inputs.Label
	// briefLoaded is the description the editor was last loaded with: a
	// refresh reloads the editor only when the description changed and
	// the editor holds no unsaved typing.
	briefLoaded string
	// loadingBrief guards the editor's dirty signal while the view itself
	// reloads or marks the editor saved under its mutex: the signal is
	// synchronous and the mutex is not re-entrant.
	loadingBrief bool
	// savingBrief is true while a brief save is in flight.
	savingBrief bool

	// briefOpen is which tab is open when it is not a board: the Brief
	// tab. It is view state, never part of the pick: the picked board
	// stays what Revise sends while the brief is open.
	briefOpen bool

	// selectingTab guards the tab-change signal while the view itself
	// selects the open tab (the picked board's or Brief): the signal is delivered
	// synchronously and PickBoard takes the view's mutex, which is not
	// re-entrant, so a programmatic select must not call back into it.
	selectingTab bool
	// tabSrc is the synchronous in-memory source behind the board tabs:
	// every render reseeds it wholesale and publishes Reload, so the
	// bound TabView converges to one tab per board during layout with
	// no pump. A board with no image still gets its tab; its reason
	// shows in the board area when it is open.
	tabSrc *boardTabSource
	// Each note card's lines live in a data.Strings; noteRows is the
	// source the card's stamped lines host reads. Every render replaces
	// the lines and shows the card only when it has some.
	noteLines [noteCardCount]*data.Strings
	noteRows  [noteCardCount]*data.StringsRows
	noteCards [noteCardCount]*inputs.Card
}

// NewDesignBoardView constructs the empty view.
//
// The static skeleton lives in design_board_view.glimmer.go Build; this
// wires the declared controls and binds the stamped hosts to their
// sources. The four notes cards are declared in Build (hidden until the
// bundle has lines for them); their lines fill through the Data
// bindings declared there. Data is pushed (SetBundle), never bound.
func NewDesignBoardView() *DesignBoardView {
	v := &DesignBoardView{BaseWidget: core.NewBaseWidget("design-board")}
	v.Build()
	v.wire()
	v.clear()
	return v
}

// wire looks up Build's widgets by id, subscribes behaviour and binds the
// stamped hosts to their sources. No child-list mutation happens here.
func (v *DesignBoardView) wire() {
	v.repaint = func() { v.Repaint() }
	v.poster = liveAnnotationPoster{}
	v.board = true // strokes scope to the whole board, never to widgets
	v.id = "design-board"

	v.header, _ = core.FindByID(v, "db-title").(*inputs.Label)
	v.subhead, _ = core.FindByID(v, "db-subhead").(*inputs.Label)
	v.progress, _ = core.FindByID(v, "db-progress").(*inputs.Label)
	v.tabs, _ = core.FindByID(v, "db-tabs").(*inputs.TabView)
	// The TabView is a strip only (its tabs own no content pages), so it
	// keeps the fixed height of the strip and stretches horizontally.
	// SetFixedSize lives here rather than in Build: the height is the
	// tab strip's own runtime height, which Build cannot name.
	v.tabs.SetFixedSize(0, v.tabs.StripHeight)
	v.tabSrc = &boardTabSource{}
	v.tabs.SetSource(v.tabSrc)
	v.tabs.SubscribeTabChanged(func(idx int) { v.onTabChanged(idx) })
	v.reason, _ = core.FindByID(v, "db-live-reason").(*inputs.Label)
	v.reason.Wrap = true
	v.reason.Base().SetVisible(false)
	v.notes, _ = core.FindByID(v, "db-notes").(*inputs.Container)
	for i, id := range noteCardIDs {
		v.noteCards[i], _ = core.FindByID(v, id).(*inputs.Card)
	}
	v.briefBox, _ = core.FindByID(v, "db-brief").(*inputs.Container)
	v.briefEd, _ = core.FindByID(v, "db-brief-editor").(*editors.Editor)
	v.briefSave, _ = core.FindByID(v, "db-brief-save").(*inputs.Button)
	v.briefChanged, _ = core.FindByID(v, "db-brief-changed").(*inputs.Label)
	v.briefChanged.Wrap = true
	v.briefEd.SubscribeDirtyChanged(func(bool) {
		if v.loadingBrief {
			return
		}
		v.mu.Lock()
		v.applyBriefLocked()
		v.mu.Unlock()
		v.Repaint()
	})
	v.briefEd.OnSave = func(string, string) { v.SaveBrief() }
	v.briefSave.SubscribeClicked(func() { v.SaveBrief() })

	v.toolGroup, _ = core.FindByID(v, "db-tools").(*inputs.ButtonGroup)
	v.toolRow, _ = core.FindByID(v, "db-tools-row").(*inputs.Container)
	v.toolGroup.SetActive(0)
	v.toolGroup.SubscribeChanged(func(i int) { v.applyToolGroup(i) })
	v.liveHost, _ = core.FindByID(v, "db-live").(*inputs.Container)
	v.overlay, _ = core.FindByID(v, "db-overlay").(*inputs.DrawOverlay)
	v.overlay.Hints.StretchH, v.overlay.Hints.StretchV = 1, 1
	v.overlay.SubscribeStrokeCommitted(func(s inputs.Stroke) { v.onStrokeCommitted(s) })
	v.overlay.SubscribeMarkSelected(func(n int) { v.onMarkSelected(n) })
	v.overlay.SubscribeStrokeErased(func(s inputs.Stroke) { v.onStrokeErased(s) })
	// The overlay starts on the tool the group shows selected (Pen).
	v.applyToolGroup(v.toolGroup.Active())
	v.liveNote, _ = core.FindByID(v, "db-live-note").(*inputs.Label)
	v.liveNote.Wrap = true
	v.liveNote.Base().SetVisible(false)
	v.wireNote()
	v.onNotesChanged = func() {
		v.renderTabBadgesLocked()
		v.applyReviseLabelLocked()
	}
	v.status, _ = core.FindByID(v, "db-status").(*inputs.NotificationList)
	v.status.Open = false
	v.status.Base().SetVisible(false)

	v.reviseIn, _ = core.FindByID(v, "db-revise-text").(*inputs.TextInput)
	v.actionsRow, _ = core.FindByID(v, "db-actions").(*inputs.Container)
	v.reviseBtn, _ = core.FindByID(v, "db-revise").(*inputs.Button)
	v.reviseBtn.SubscribeClicked(func() { v.Revise() })
	v.approveBtn, _ = core.FindByID(v, "db-approve").(*inputs.Button)
	v.approveBtn.SubscribeClicked(func() { v.Approve() })
	v.openBtn, _ = core.FindByID(v, "db-open-canvas").(*inputs.Button)
	v.openBtn.SubscribeClicked(func() { v.OpenCanvas() })

	v.OnUpdate = v.update
}

// briefTabKey is the Brief tab's key. Board ids are file names without
// the extension, so no board can have a key starting with ':'.
const briefTabKey = ":brief"

// boardTabSource is the synchronous in-memory source behind the board
// tabs: every render reseeds it wholesale with the boards and publishes
// Reload, so the bound TabView converges to the Brief tab then one tab
// per board during layout with no pump. A board tab's key is the board
// id; its label is the board's title, or the id when the title is empty.
// A cleared view (brief false) has no tabs at all.
type boardTabSource struct {
	brief   bool
	items   []designs.Board
	changes core.Publisher[data.Change[data.Row]]
}

// Changes is the broadcast point the binding subscribes to.
func (s *boardTabSource) Changes() *core.Publisher[data.Change[data.Row]] {
	return &s.changes
}

// Page windows the tab list (Brief, then the boards) and invokes done
// synchronously, so the bound strip populates during layout. Total is the
// full tab count.
func (s *boardTabSource) Page(_ data.Key, offset, limit int, done func(data.Page[data.Row], error)) {
	if done == nil {
		return
	}
	all := make([]data.Row, 0, len(s.items)+1)
	if s.brief {
		all = append(all, data.Row{Key: data.Key(briefTabKey), Label: "Brief"})
	}
	for _, it := range s.items {
		label := it.Title
		if label == "" {
			label = it.ID
		}
		all = append(all, data.Row{Key: data.Key(it.ID), Label: label})
	}
	total := len(all)
	if offset < 0 {
		offset = 0
	}
	if offset > total {
		offset = total
	}
	end := total
	if limit > 0 && offset+limit < end {
		end = offset + limit
	}
	done(data.Page[data.Row]{Items: all[offset:end], Total: total}, nil)
}

// Reseed replaces the boards and reloads the binding; brief lists the
// Brief tab first.
func (s *boardTabSource) Reseed(brief bool, boards []designs.Board) {
	s.brief = brief
	s.items = append(s.items[:0], boards...)
	s.changes.Publish(data.Change[data.Row]{Kind: data.ChangeReload})
}

// noteSource returns the row source for note card i, creating its
// lines and rows lazily: Build (and so bindData) runs before wire.
func (v *DesignBoardView) noteSource(i int) data.PagedSource[data.Row] {
	if v.noteLines[i] == nil {
		v.noteLines[i] = data.NewStrings()
		v.noteRows[i] = data.NewStringsRows(v.noteLines[i])
	}
	return v.noteRows[i]
}

// ChangeLinesSource serves the lines of the change-request note card.
func (v *DesignBoardView) ChangeLinesSource() data.PagedSource[data.Row] {
	return v.noteSource(noteChange)
}

// QuestionLinesSource serves the lines of the questions note card.
func (v *DesignBoardView) QuestionLinesSource() data.PagedSource[data.Row] {
	return v.noteSource(noteQuestions)
}

// DecisionLinesSource serves the lines of the decisions note card.
func (v *DesignBoardView) DecisionLinesSource() data.PagedSource[data.Row] {
	return v.noteSource(noteDecisions)
}

// GapLinesSource serves the lines of the gaps note card.
func (v *DesignBoardView) GapLinesSource() data.PagedSource[data.Row] {
	return v.noteSource(noteGaps)
}

// SetClient installs the mci.design.* backend: the live client in the
// host, a fake in tests.
func (v *DesignBoardView) SetClient(c DesignClient) { v.client = c }

// Ticket returns the bundle under view.
func (v *DesignBoardView) Ticket() designs.Bundle {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.bundle
}

// Picked returns the picked board id.
func (v *DesignBoardView) Picked() string {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.picked
}

// Running reports a round or build in flight.
func (v *DesignBoardView) Running() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.has && v.busy
}

// BoardCount reports the board tabs in the strip: every tab but Brief.
func (v *DesignBoardView) BoardCount() int {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.tabs == nil {
		return 0
	}
	n := v.tabs.RailLen()
	if v.tabs.IndexOfTabKey(briefTabKey) >= 0 {
		n--
	}
	return n
}

// BriefOpen reports whether the Brief tab is the open tab.
func (v *DesignBoardView) BriefOpen() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.has && v.briefOpen
}

// revalidatePickedLocked keeps the picked board only when the bundle
// still has it; otherwise the bundle's own Picked wins when that board
// exists, else the first board, else none. Every bundle change (SetBundle,
// Refresh, the reload after Revise or Approve) runs it, so the open tab,
// the overlay and what Revise sends can never disagree.
func (v *DesignBoardView) revalidatePickedLocked() {
	if v.picked != "" && v.bundle.BoardByID(v.picked) != nil {
		return
	}
	v.picked = ""
	if v.bundle.Picked != "" && v.bundle.BoardByID(v.bundle.Picked) != nil {
		v.picked = v.bundle.Picked
	} else if len(v.bundle.Boards) > 0 {
		v.picked = v.bundle.Boards[0].ID
	}
}

// selectPickedTabLocked selects the open tab: Brief while it is open,
// else the picked board's tab. A reseed does not
// announce the tab that ends up active, and removing tabs can leave a
// different tab active with no change signal, so the view always
// reselects explicitly rather than relying on the signal. The guard
// keeps the synchronous tab-change signal from calling back into
// PickBoard while the mutex is held.
func (v *DesignBoardView) selectPickedTabLocked() {
	if v.tabs == nil {
		return
	}
	key := v.picked
	if v.briefOpen {
		key = briefTabKey
	}
	idx := v.tabs.IndexOfTabKey(key)
	if idx < 0 {
		return
	}
	v.selectingTab = true
	v.tabs.Select(idx)
	v.selectingTab = false
}

// onTabChanged picks the board whose tab was selected, the way a click
// does, or opens the brief for the Brief tab. PickBoard stays the one
// place a pick happens. Guarded selects from the view itself return here
// without re-entering PickBoard or OpenBrief.
func (v *DesignBoardView) onTabChanged(idx int) {
	if v.selectingTab {
		return
	}
	key := v.tabs.TabKey(idx)
	if key == "" {
		return
	}
	if key == briefTabKey {
		v.OpenBrief()
		return
	}
	v.PickBoard(key)
}

// OpenBrief opens the Brief tab. The picked board is unchanged: it is
// still what Revise sends, and its tab shows its strokes again on return.
func (v *DesignBoardView) OpenBrief() {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.has {
		return
	}
	v.closeNoteLocked(true)
	v.briefOpen = true
	v.selectPickedTabLocked()
	v.applyBusyLocked()
	v.Repaint()
}

// SetBundle renders one design: header, description, board tabs, the
// picked board in the overlay, questions, decisions, gaps and the actions.
// An empty ticket id clears. Must run on the UI goroutine.
func (v *DesignBoardView) SetBundle(ticketID string, b designs.Bundle) {
	v.mu.Lock()
	defer v.mu.Unlock()
	ticketID = strings.TrimSpace(ticketID)
	if ticketID == "" {
		v.clearLocked()
		return
	}
	same := v.has && v.ticketID == ticketID
	if !same || b.Running != nil {
		// The box saves on the ticket it was opened on before the view
		// moves on; a round starting closes it the same way.
		v.closeNoteLocked(true)
	}
	v.ticketID, v.state, v.bundle, v.has = ticketID, b.State, b, true
	v.busy = b.Running != nil
	if !same {
		v.picked = ""
	}
	v.revalidatePickedLocked()
	if !same {
		// A newly shown ticket opens on its picked board, or on Brief
		// when it has no boards (the first round still running).
		v.briefOpen = v.picked == ""
	}
	if !same {
		// Another ticket replaces the brief, unsaved typing included.
		v.loadBriefLocked(b.Description)
		v.resetAnnotationsLocked(b.Annotations)
	} else {
		v.annotations = ParseAnnotations(b.Annotations)
		v.notesChangedLocked()
	}
	v.renderLocked()
}

// PickBoard makes id the picked board and puts its image in the overlay.
// Unknown ids are ignored.
func (v *DesignBoardView) PickBoard(id string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.has || v.bundle.BoardByID(id) == nil {
		return
	}
	// An open note box closes by the close rule before its board goes;
	// switching boards then shows that board's marks only.
	v.closeNoteLocked(true)
	v.picked = id
	v.briefOpen = false
	v.renderTabsLocked()
	v.renderPickedLocked()
	v.applyBusyLocked()
}

// ReviseText returns the text riding the next Revise.
func (v *DesignBoardView) ReviseText() string { return strings.TrimSpace(v.reviseIn.Text()) }

// nothingToSend is what Revise says when it has nothing to send.
const nothingToSend = "nothing to send yet: write what should change, add a note on a board, or edit the brief"

// Revise sends {text, picked} through mci.design.revise from review only,
// then reloads the bundle: the ticket is back in designing, so the view
// shows progress with the actions gone. The call runs off the UI thread.
//
// It goes ahead when the text field is not empty, when the design has an
// open note on any board (the round receives every open note and mci
// settles them when it lands), or when the brief changed since the last
// round (BriefChanged, or an unsaved edit, which is saved first); the
// text may then be empty. An open note box closes first by the close rule
// and Revise waits for that save, and for any other in flight.
func (v *DesignBoardView) Revise() {
	v.mu.Lock()
	if !v.has || !isReviewState(v.state) || v.busy {
		v.mu.Unlock()
		return
	}
	v.closeNoteLocked(true)
	text, picked, ticket, client := strings.TrimSpace(v.reviseIn.Text()), v.picked, v.ticketID, v.client
	// An unsaved brief is saved first: the round reads the brief from the
	// ticket, and a revise must not run on the old one.
	saveBrief := v.briefEd.IsDirty()
	posting := 0
	for _, p := range v.strokes {
		if p.posting {
			posting++
		}
	}
	notes := v.openNoteCountLocked() + posting
	if text == "" && notes == 0 && !v.bundle.BriefChanged && !saveBrief {
		v.sayLocked(nothingToSend)
		v.mu.Unlock()
		return
	}
	if client == nil {
		v.sayLocked("not connected")
		v.mu.Unlock()
		return
	}
	if v.savingBrief {
		v.sayLocked("the brief is still saving — Revise once it is saved")
		v.mu.Unlock()
		return
	}
	brief := v.briefEd.Source()
	waits := append([]*noteSave(nil), v.saves...)
	v.busy = true
	v.applyBusyLocked()
	v.mu.Unlock()
	go func() {
		for _, s := range waits {
			<-s.done
			if s.err != nil {
				err := s.err
				v.post(func() {
					v.mu.Lock()
					defer v.mu.Unlock()
					v.busy = false
					if v.ticketID != ticket {
						return
					}
					v.sayLocked("saving the note failed: " + err.Error() + " — Revise was not sent")
					v.applyBusyLocked()
				})
				return
			}
		}
		if saveBrief {
			err := saveBriefCall(client, ticket, brief)
			v.post(func() {
				v.mu.Lock()
				defer v.mu.Unlock()
				if err != nil {
					v.busy = false
				}
				if v.briefSavedLocked(ticket, brief, err) || v.ticketID != ticket {
					return
				}
				v.applyBusyLocked()
			})
			if err != nil {
				return
			}
		}
		v.act(ticket, "revise", func(ctx context.Context) error {
			_, err := client.Revise(ctx, ticket, text, picked)
			return err
		}, func() { v.reviseIn.SetText("") })
	}()
}

// SaveBrief writes the brief editor's text as the ticket's description,
// off the UI thread; the result comes back through the view's queue. It
// applies only while the editor is editable and dirty (Save brief and
// Ctrl+S in the editor both land here).
func (v *DesignBoardView) SaveBrief() {
	v.mu.Lock()
	if !v.briefEditableLocked() || !v.briefEd.IsDirty() || v.savingBrief {
		v.mu.Unlock()
		return
	}
	ticket, client, text := v.ticketID, v.client, v.briefEd.Source()
	if client == nil {
		v.sayLocked("not connected")
		v.mu.Unlock()
		return
	}
	v.savingBrief = true
	v.mu.Unlock()
	go func() {
		err := saveBriefCall(client, ticket, text)
		// A saved brief reloads the bundle, so BriefChanged (and the
		// caption under the editor) is current.
		var next designs.Bundle
		rerr := err
		if err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			next, rerr = client.Bundle(ctx, ticket)
			cancel()
		}
		v.post(func() {
			v.mu.Lock()
			defer v.mu.Unlock()
			if v.briefSavedLocked(ticket, text, err) && rerr == nil {
				v.applyBundleLocked(next)
			}
		})
	}()
}

// saveBriefCall runs one SaveBrief with its own timeout.
func saveBriefCall(client DesignClient, ticket, text string) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	return client.SaveBrief(ctx, ticket, text)
}

// briefSavedLocked applies a brief save's result on the UI thread and
// reports whether it saved. A late result for a ticket no longer shown is
// dropped. On success the bundle carries the saved text and the editor is
// marked saved (unless the person typed on while it saved); on failure
// the status says so and the editor stays dirty.
func (v *DesignBoardView) briefSavedLocked(ticket, text string, err error) bool {
	v.savingBrief = false
	if !v.has || v.ticketID != ticket {
		return false
	}
	if err != nil {
		v.sayLocked("saving the brief failed: " + err.Error())
		v.applyBriefLocked()
		return false
	}
	v.bundle.Description = text
	v.briefLoaded = text
	if v.briefEd.Source() == text {
		v.loadingBrief = true
		v.briefEd.MarkSaved()
		v.loadingBrief = false
	}
	v.applyBriefLocked()
	v.Repaint()
	return true
}

// Approve takes the Approve edge through mci.design.approve from review
// only, then reloads the bundle.
func (v *DesignBoardView) Approve() {
	v.mu.Lock()
	if !v.has || !isReviewState(v.state) || v.busy {
		v.mu.Unlock()
		return
	}
	ticket, client := v.ticketID, v.client
	if client == nil {
		v.sayLocked("not connected")
		v.mu.Unlock()
		return
	}
	v.busy = true
	v.applyBusyLocked()
	v.mu.Unlock()
	go v.act(ticket, "approve", func(ctx context.Context) error {
		_, err := client.Approve(ctx, ticket)
		return err
	}, nil)
}

// act runs one state-changing call then reloads the bundle.
func (v *DesignBoardView) act(ticket, verb string, call func(context.Context) error, done func()) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	err := call(ctx)
	var next designs.Bundle
	var rerr error
	if err == nil {
		v.mu.Lock()
		client := v.client
		v.mu.Unlock()
		next, rerr = client.Bundle(ctx, ticket)
	}
	v.post(func() {
		v.mu.Lock()
		defer v.mu.Unlock()
		v.busy = false
		if v.ticketID != ticket {
			return
		}
		if err != nil {
			v.sayLocked(verb + " failed: " + err.Error())
			v.applyBusyLocked()
			return
		}
		if done != nil {
			done()
		}
		if rerr != nil {
			v.sayLocked("reload failed: " + rerr.Error())
			v.applyBusyLocked()
			return
		}
		v.bundle, v.state = next, next.State
		v.busy = next.Running != nil
		v.revalidatePickedLocked()
		v.annotations = ParseAnnotations(next.Annotations)
		v.notesChangedLocked()
		v.renderLocked()
	})
}

// Refresh reloads the bundle of the ticket under view; the host calls it
// while a round runs so the round's landing replaces the progress.
func (v *DesignBoardView) Refresh(done func()) {
	v.mu.Lock()
	ticket, client := v.ticketID, v.client
	v.mu.Unlock()
	if ticket == "" || client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		b, err := client.Bundle(ctx, ticket)
		if err != nil {
			return
		}
		v.post(func() {
			v.mu.Lock()
			defer v.mu.Unlock()
			if v.ticketID != ticket {
				return
			}
			v.applyBundleLocked(b)
			if done != nil {
				done()
			}
		})
	}()
}

// applyBundleLocked shows a reloaded bundle of the ticket under view. A
// round running closes an open note box by the close rule.
func (v *DesignBoardView) applyBundleLocked(b designs.Bundle) {
	if b.Running != nil {
		v.closeNoteLocked(true)
	}
	v.bundle, v.state, v.busy = b, b.State, b.Running != nil
	v.revalidatePickedLocked()
	v.annotations = ParseAnnotations(b.Annotations)
	v.notesChangedLocked()
	v.renderLocked()
}

// OpenCanvas opens the design's canvas URL in the system browser.
func (v *DesignBoardView) OpenCanvas() {
	v.mu.Lock()
	url, hook := strings.TrimSpace(v.bundle.CanvasURL), v.OnOpenURL
	v.mu.Unlock()
	if url == "" {
		return
	}
	if hook == nil {
		hook = func(u string) { _ = browser.OpenURL(u) }
	}
	hook(url)
}

func (v *DesignBoardView) clear() {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.clearLocked()
}

func (v *DesignBoardView) clearLocked() {
	v.clearAnnotatorLocked()
	v.bundle = designs.Bundle{}
	v.header.SetText("Design")
	v.subhead.SetText("")
	// The stamped hosts own their rows through their sources: reseeding
	// empty clears them with no child-list mutation here.
	v.briefOpen = false
	if v.briefEd != nil {
		v.loadBriefLocked("")
	}
	if v.tabSrc != nil {
		v.tabSrc.Reseed(false, nil)
	}
	if v.reason != nil {
		v.reason.SetText("")
		v.reason.Base().SetVisible(false)
	}
	// The bundle is already empty: rendering the notes clears every
	// card's lines and hides the cards and db-notes.
	v.renderNotesLocked()
	v.sayLocked("")
	v.applyBusyLocked()
	v.Repaint()
}

func (v *DesignBoardView) renderLocked() {
	if !v.has {
		v.clearLocked()
		return
	}
	b := v.bundle
	title := strings.TrimSpace(b.Name)
	if title == "" {
		title = v.ticketID
	}
	v.header.SetText(title)
	parts := []string{b.Kind}
	if b.Repo != "" {
		parts = append(parts, b.Repo)
	}
	parts = append(parts, strings.TrimSpace(v.state))
	v.subhead.SetText(strings.Join(parts, " · "))
	v.renderTabsLocked()
	v.renderPickedLocked()
	v.renderBriefLocked()
	v.renderNotesLocked()
	v.applyBusyLocked()
	v.Repaint()
}

// loadBriefLocked replaces the editor's text with text and makes it the
// clean baseline: an untouched brief is never dirty, whatever the flavor
// normalises on parse.
func (v *DesignBoardView) loadBriefLocked(text string) {
	v.loadingBrief = true
	v.briefEd.Reload(text)
	v.loadingBrief = false
	v.briefLoaded = text
}

// renderBriefLocked shows the bundle's description in the brief editor.
// A refresh for the same ticket never destroys typing: while the editor
// is dirty its text is left alone.
func (v *DesignBoardView) renderBriefLocked() {
	if v.briefEd == nil {
		return
	}
	if d := v.bundle.Description; d != v.briefLoaded && !v.briefEd.IsDirty() {
		v.loadBriefLocked(d)
	}
}

// briefEditableLocked reports whether the brief may be edited: only in
// review with no round running.
func (v *DesignBoardView) briefEditableLocked() bool {
	return v.has && !v.busy && isReviewState(v.state)
}

// applyBriefLocked makes the editor editable only in review with no round
// running, and shows Save brief only while the editable editor is dirty:
// absent, never greyed.
func (v *DesignBoardView) applyBriefLocked() {
	if v.briefEd == nil {
		return
	}
	editable := v.briefEditableLocked()
	v.briefEd.SetEditable(editable)
	v.briefSave.Base().SetVisible(editable && v.briefEd.IsDirty())
	if v.briefChanged != nil {
		v.briefChanged.Base().SetVisible(v.has && v.bundle.BriefChanged)
	}
}

// BriefChangedShown reports whether the caption under the brief editor
// (edited since the last round) shows.
func (v *DesignBoardView) BriefChangedShown() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.briefChanged != nil && v.briefChanged.Base().IsVisible()
}

func (v *DesignBoardView) renderNotesLocked() {
	// The four notes cards are declared in Build, hidden until they
	// have lines; this only replaces each card's lines. The description
	// is not a card: the brief editor shows it.
	var lines [noteCardCount][]string
	if cr := strings.TrimSpace(v.bundle.ChangeRequest); cr != "" {
		lines[noteChange] = []string{cr}
	}
	lines[noteQuestions] = v.bundle.Questions
	lines[noteDecisions] = v.bundle.Decisions
	lines[noteGaps] = v.bundle.Gaps
	anyShown := false
	for i := range lines {
		v.noteSource(i)
		v.noteLines[i].SetAll(lines[i])
		show := len(lines[i]) > 0
		anyShown = anyShown || show
		if v.noteCards[i] != nil {
			v.noteCards[i].Base().SetVisible(show)
		}
	}
	if v.notes != nil {
		v.notes.Base().SetVisible(anyShown)
	}
}

func (v *DesignBoardView) renderTabsLocked() {
	if v.tabSrc == nil {
		return
	}
	// The tabs are source-bound: the reseed publishes Reload and the
	// binding converges to one tab per board, so this owns no
	// composition. The open tab is then selected explicitly.
	if v.picked == "" {
		// No board is left to open: the brief is the only tab.
		v.briefOpen = true
	}
	v.tabSrc.Reseed(true, v.bundle.Boards)
	v.selectPickedTabLocked()
	v.renderTabBadgesLocked()
}

// renderPickedLocked puts the picked board's image in the overlay and
// restores that board's stored strokes. A board with no image keeps its
// tab and shows its reason text in the board area instead.
func (v *DesignBoardView) renderPickedLocked() {
	v.mountOverlayLocked()
	bd := v.bundle.BoardByID(v.picked)
	var img image.Image
	if bd != nil {
		img = bd.Image()
	}
	if img == nil {
		v.overlay.SetContent(nil)
		v.overlay.SetStrokes(nil)
		v.overlay.Base().SetVisible(false)
		if v.reason != nil {
			text := ""
			if bd != nil {
				text = bd.Reason
			}
			v.reason.SetText(text)
			v.reason.Base().SetVisible(text != "")
		}
		return
	}
	if v.reason != nil {
		v.reason.SetText("")
		v.reason.Base().SetVisible(false)
	}
	v.overlay.Base().SetVisible(true)
	v.applyOverlayVariantLocked()
	v.overlay.SetContent(inputs.NewImage("db-board-image-"+bd.ID, img))
	v.restoreOverlayStrokesLocked()
}

func (v *DesignBoardView) applyBusyLocked() {
	v.progress.Base().SetVisible(v.has && v.busy)
	if v.has && v.busy && v.bundle.Running != nil && v.bundle.Running.Step != "" {
		v.progress.SetText("Round running… " + v.bundle.Running.Step)
	}
	review := v.has && !v.busy && isReviewState(v.state)
	v.applyActions(review)
	v.reviseIn.Base().SetVisible(review)
	v.openBtn.Base().SetVisible(v.has && !v.busy && strings.TrimSpace(v.bundle.CanvasURL) != "")
	v.actionsRow.Base().SetVisible(v.has && !v.busy)
	v.applyAnnotateEditableLocked()
	v.applyBriefLocked()
	v.applyOpenTabLocked()
}

// applyOpenTabLocked shows the open tab's area: with Brief open the
// tools and the board area are hidden; with a board open they show (the
// tools only where the annotator allows them). Hidden widgets take no
// space.
func (v *DesignBoardView) applyOpenTabLocked() {
	brief := v.has && v.briefOpen
	if brief {
		if v.toolRow != nil {
			v.toolRow.SetVisible(false)
		}
	}
	v.liveHost.Base().SetVisible(!brief)
	v.briefBox.Base().SetVisible(brief)
}

// renderTabBadgesLocked gives each board tab a count badge of that board's
// open notes, and no badge at zero; the Brief tab never has one. A reseed
// does not set badges, so this runs after every tab reseed and every
// change to the notes.
func (v *DesignBoardView) renderTabBadgesLocked() {
	if v.tabs == nil {
		return
	}
	for i := 0; i < v.tabs.RailLen(); i++ {
		key := v.tabs.TabKey(i)
		n := 0
		if key != briefTabKey && key != "" {
			n = v.openNoteCountForLocked(key)
		}
		if n == 0 {
			if v.tabs.TabBadge(i) != nil {
				v.tabs.SetTabBadge(i, nil)
			}
			continue
		}
		b := v.tabs.TabBadge(i)
		if b == nil {
			b = inputs.NewBadge("db-tab-badge-" + key)
			v.tabs.SetTabBadge(i, b)
		}
		b.SetCount(n)
	}
}

// TabBadgeCount reports the count badge on the tab with key, 0 when none.
func (v *DesignBoardView) TabBadgeCount(key string) int {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.tabs == nil {
		return 0
	}
	idx := v.tabs.IndexOfTabKey(key)
	if idx < 0 {
		return 0
	}
	b := v.tabs.TabBadge(idx)
	if b == nil {
		return 0
	}
	return b.Count
}

// reviseLabel is the Revise button's text: "Revise", or "Revise · N
// notes" with open notes ("1 note" for one), every board's counted
// because the round receives all of them.
func reviseLabel(n int) string {
	switch {
	case n <= 0:
		return "Revise"
	case n == 1:
		return "Revise · 1 note"
	default:
		return "Revise · " + itoa(n) + " notes"
	}
}

// applyReviseLabelLocked relabels Revise from the open note count.
func (v *DesignBoardView) applyReviseLabelLocked() {
	if v.reviseBtn != nil {
		v.reviseBtn.SetText(reviseLabel(v.openNoteCountLocked()))
	}
}

// openNotes returns the design's open stored notes across every board,
// ordered by the board tabs' order and then mark; Where is the board's
// title (its id when the title is empty). UI thread only.
func (v *DesignBoardView) openNotes() []NoteRow {
	if v == nil || !v.has {
		return nil
	}
	order := make([]string, 0, len(v.bundle.Boards))
	for _, b := range v.bundle.Boards {
		order = append(order, b.ID)
	}
	return openNoteRows(v.annotations, v.removing, order, func(r AnnotationRecord) string {
		if bd := v.bundle.BoardByID(r.Scope.Alt); bd != nil {
			if title := strings.TrimSpace(bd.Title); title != "" {
				return title
			}
			return bd.ID
		}
		return r.Scope.Alt
	})
}

// showNote selects alt's board tab, then opens mark's note box as a click
// on the mark does. It returns false, changing nothing, when no open note
// has that alt and mark. UI thread only.
func (v *DesignBoardView) showNote(alt string, mark int) bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.has || !v.noteEditableLocked() || !hasOpenNoteOn(v.annotations, v.removing, alt, mark) {
		return false
	}
	if v.bundle.BoardByID(alt) == nil {
		return false
	}
	if v.picked == alt && !v.briefOpen && v.note != nil && v.note.mark == mark {
		return true
	}
	// An open box closes by the close rule before its board goes; the
	// picked board's tab is then selected and its marks restored.
	v.closeNoteLocked(true)
	v.picked = alt
	v.briefOpen = false
	v.renderTabsLocked()
	v.renderPickedLocked()
	v.applyBusyLocked()
	return v.openNoteLocked(mark)
}
