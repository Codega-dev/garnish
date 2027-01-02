package cards

import (
	"sort"
	"strings"
	"sync"

	"example.com/garnish/app/pagedesign"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// BoardScope names a whole picked board of a widget or card design: the
// board annotation contract {kind: board, alt: <board id>, target: <board id>}.
func BoardScope(board string) AnnotationScope {
	return AnnotationScope{Kind: "board", Alt: board, Target: board}
}

// uiQueue holds functions that goroutines hand to the UI thread: post
// appends, drain runs them. Hosts wire drain through OnUpdate, so every
// widget change a network call causes happens on the UI goroutine.
type uiQueue struct {
	mu      sync.Mutex
	pending []func()
}

func (q *uiQueue) post(fn func()) {
	q.mu.Lock()
	q.pending = append(q.pending, fn)
	q.mu.Unlock()
}

func (q *uiQueue) drain() {
	q.mu.Lock()
	fns := q.pending
	q.pending = nil
	q.mu.Unlock()
	for _, fn := range fns {
		fn()
	}
}

// annotator is the overlay, note box and status list that the page design
// view and the board design view share. It owns the draw overlay with its
// tool group, the stored notes (one ticket comment per mark), the marks
// drawn but not stored yet, the one note box (an AnnotationNote in a
// popover anchored at a mark's badge) and the single status list. The host
// embeds it, so one implementation serves both kinds; the host decides
// what the overlay holds (a live tree for a page design alternative, an
// Image for a board) and how the picked id reads.
//
// **invariant:** picked is the id annotations attach to — an alternative
// id for a page design, a board id for a board design. Every mark on the
// overlay carries a scope whose Alt is picked.
// **invariant:** a drawn mark is posted at once as a note with no text;
// it stays staged (in strokes) only while that post is in flight or after
// it failed. Clicking a mark opens its box to write or change the text.
// **invariant:** at most one note box is open, and only on a mark the
// overlay paints where the box was opened; when the mark moves or goes,
// the box closes by the close rule (closeNoteLocked with save).
type annotator struct {
	mu       sync.Mutex
	q        uiQueue // results of goroutines, drained on the UI thread
	id       string
	repaint  func()
	board    bool // strokes scope to the whole board, never to widgets
	file     bool // a file tab: the base scope is the whole file, not a preview
	ticketID string
	state    string
	has      bool
	picked   string
	busy     bool

	liveHost *inputs.Container
	liveNote *inputs.Label
	overlay  *inputs.DrawOverlay

	toolGroup *inputs.ButtonGroup
	toolRow   *inputs.Container

	annotations []AnnotationRecord
	// strokes are the marks drawn but not stored yet: the one whose box is
	// open, one whose post is in flight, or one whose post failed.
	strokes []pendingStroke
	// drafts keeps typed text by mark after a failed save, so reopening
	// the mark shows it and the person can try again.
	drafts map[int]string
	// removing holds the comment ids whose Remove is in flight: their
	// marks are off the board at once and come back if the call fails.
	removing map[string]bool
	poster   AnnotationPoster

	// The note box: the card, the popover showing it, and what it is open
	// on (nil when closed).
	noteCard *AnnotationNote
	notePop  *inputs.Popover
	note     *openNote
	// saves are the note saves in flight; Revise waits for them.
	saves []*noteSave
	// selecting guards the overlay's mark-selected signal while the
	// annotator itself selects under its mutex: the signal is synchronous
	// and the mutex is not re-entrant.
	selecting bool
	// places tells where the nodes are that notes are about; nil where a picture is
	// drawn on, which does not change.
	places func() []NodePlace
	// onNotesChanged runs (under the mutex) after every change to the
	// stored notes; the board view re-badges its tabs and relabels Revise.
	onNotesChanged func()
	// notesChangedPub tells subscribers (the DesignTicketPanel and through
	// it the Notes tab) after every change to the stored notes and every
	// bundle or ticket change. The host's onNotesChanged hook stays.
	notesChangedPub core.Publisher[struct{}]

	status    *inputs.NotificationList
	statusMsg string
}

// pendingStroke is a drawn mark not stored yet: its stroke, the widget ids
// and scope it resolved to, and whether its post is in flight.
type pendingStroke struct {
	stroke    inputs.Stroke
	widgetIDs []string
	scope     AnnotationScope
	at        attachment
	posting   bool
}

// openNote is what the note box is open on: the mark, whether it is a new
// mark or a stored note (its comment id and stored text), the ticket it
// belongs to and the badge's screen rectangle the box was anchored at.
type openNote struct {
	mark   int
	fresh  bool
	recID  string
	orig   string
	ticket string
	anchor render.Rect
}

// noteSave is one note save in flight; done closes when it lands.
type noteSave struct {
	done chan struct{}
	err  error
}

// noteBoxMinWidthMult floors the popover paper at the note card's width.
const noteBoxMinWidthMult = annotationNoteWidthMult

// wireNote builds the view's own note box and wires its actions. Each view
// calls it once from wire().
func (a *annotator) wireNote() {
	a.noteCard = NewAnnotationNote()
	a.noteCard.SetOnSave(func() { a.SaveNote() })
	a.noteCard.SetOnRemove(func() { a.RemoveNote() })
	a.noteCard.SetOnEscape(func() { a.DiscardNote() })
}

// baseScope is the scope of a mark that hits no single widget: the whole
// preview of the picked alternative, or the whole picked board.
func (a *annotator) baseScope() AnnotationScope {
	if a.board {
		return BoardScope(a.picked)
	}
	if a.file {
		return AnnotationScope{Kind: "preview", Alt: a.picked, Target: a.picked}
	}
	return PreviewScope(a.picked)
}

// strokeWidgets resolves a stroke to widget ids; a board is an image, so
// it never resolves to widgets.
func (a *annotator) strokeWidgets(tool inputs.OverlayTool, pts []inputs.Point) []string {
	if a.board {
		return nil
	}
	return ResolveStrokeWidgets(tool, pts, a.overlay.ContentRect(), a.overlay.Content())
}

func (a *annotator) strokeScope(ids []string) AnnotationScope {
	if a.board {
		return BoardScope(a.picked)
	}
	if a.file {
		if len(ids) == 1 {
			return AnnotationScope{Kind: "widget", Alt: a.picked, Target: ids[0]}
		}
		return a.baseScope()
	}
	return ScopeForStroke(a.picked, ids)
}

// resetAnnotationsLocked loads the annotation comments of a bundle and
// drops the marks of the ticket shown before. An open note box closes by
// the close rule first.
func (a *annotator) resetAnnotationsLocked(anns []pagedesign.Annotation) {
	a.closeNoteLocked(true)
	a.annotations = ParseAnnotations(anns)
	a.strokes = nil
	a.drafts = nil
	a.removing = nil
	a.notesChangedLocked()
}

// clearAnnotatorLocked drops the ticket-bound annotation state.
func (a *annotator) clearAnnotatorLocked() {
	a.closeNoteLocked(true)
	a.ticketID, a.state, a.has, a.picked = "", "", false, ""
	a.annotations, a.strokes, a.drafts, a.removing = nil, nil, nil, nil
	a.busy = false
	if a.overlay != nil {
		if !a.file { // a file's overlay holds the canvas's page, which is not ours to take away
			a.overlay.SetContent(nil)
		}
		a.overlay.SetStrokes(nil)
		a.selectMarkLocked(0)
	}
	a.notesChangedLocked()
}

// applyOverlayVariantLocked paints the overlay with input only while the
// design is in review: Overlay then, ReadOnly in every later state.
func (a *annotator) applyOverlayVariantLocked() {
	if isReviewState(a.state) {
		a.overlay.SetVariant(inputs.DrawOverlayOverlay)
	} else {
		a.overlay.SetVariant(inputs.DrawOverlayReadOnly)
	}
}

// noteEditableLocked reports whether notes may be written: in review with
// no round running.
func (a *annotator) noteEditableLocked() bool {
	return a.has && !a.busy && isReviewState(a.state)
}

// applyAnnotateEditableLocked shows the tools only while notes may be
// written — absent, never greyed — and closes an open note box (by the
// close rule) once they may not.
func (a *annotator) applyAnnotateEditableLocked() {
	editable := a.noteEditableLocked()
	if a.toolRow != nil {
		a.toolRow.SetVisible(editable)
	}
	if !editable {
		a.closeNoteLocked(true)
	}
}

// sayLocked shows msg in the status list, visible and open; an empty msg
// clears the list and removes it — absent while there is nothing to say.
func (a *annotator) sayLocked(msg string) {
	msg = strings.TrimSpace(msg)
	a.statusMsg = msg
	if a.status == nil {
		return
	}
	if msg == "" {
		a.status.Clear()
		a.status.Open = false
		a.status.Base().SetVisible(false)
		return
	}
	a.status.ShowError(msg)
	a.status.Open = true
	a.status.Base().SetVisible(true)
	a.repaint()
}

// Status returns the message the status list shows, "" when absent.
func (a *annotator) Status() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.statusMsg
}

// SetPoster installs the ticket-comment path annotations write through:
// the live poster in the host, a fake in tests.
func (a *annotator) SetPoster(p AnnotationPoster) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if p != nil {
		a.poster = p
	}
}

// post hands fn to the UI thread; the owning view drains it from OnUpdate.
func (a *annotator) post(fn func()) { a.q.post(fn) }

// update runs the posted functions, then keeps the note box on its mark.
// The owning view wires it to OnUpdate, so it runs every frame.
func (a *annotator) update() {
	a.q.drain()
	a.mu.Lock()
	a.followNodesLocked()
	a.trackNoteLocked()
	a.mu.Unlock()
}

// TicketID reports the ticket under view. UI thread only.
func (a *annotator) TicketID() string { return a.ticketID }

// selectMarkLocked selects mark n on the overlay under the mutex, with the
// synchronous selection signal muted so it cannot re-enter.
func (a *annotator) selectMarkLocked(n int) {
	if a.overlay == nil {
		return
	}
	a.selecting = true
	a.overlay.SelectMark(n)
	a.selecting = false
}

// notesChangedLocked tells the host and subscribers the stored notes
// changed. The host's onNotesChanged hook runs first.
func (a *annotator) notesChangedLocked() {
	if a.onNotesChanged != nil {
		a.onNotesChanged()
	}
	a.notesChangedPub.Publish(struct{}{})
}

// openNoteRows builds the NoteRow list of the open stored notes in
// altOrder then mark order, with each row's Where from whereFn. Notes on
// an alt outside altOrder follow, ordered by alt then mark. UI thread only.
func openNoteRows(annotations []AnnotationRecord, removing map[string]bool, altOrder []string, whereFn func(AnnotationRecord) string) []NoteRow {
	rank := make(map[string]int, len(altOrder))
	for i, alt := range altOrder {
		if _, seen := rank[alt]; !seen {
			rank[alt] = i
		}
	}
	rows := make([]NoteRow, 0, len(annotations))
	for _, r := range annotations {
		if r.Resolved || removing[r.ID] {
			continue
		}
		where := ""
		if whereFn != nil {
			where = whereFn(r)
		}
		rows = append(rows, NoteRow{ID: r.ID, Mark: r.Mark, Text: r.Body, Alt: r.Scope.Alt, Where: where})
	}
	if len(rows) == 0 {
		return nil
	}
	sort.SliceStable(rows, func(i, j int) bool {
		ri, oki := rank[rows[i].Alt]
		if !oki {
			ri = len(rank)
		}
		rj, okj := rank[rows[j].Alt]
		if !okj {
			rj = len(rank)
		}
		if ri != rj {
			return ri < rj
		}
		if rows[i].Mark != rows[j].Mark {
			return rows[i].Mark < rows[j].Mark
		}
		if !oki && !okj && rows[i].Alt != rows[j].Alt {
			return rows[i].Alt < rows[j].Alt
		}
		return rows[i].ID < rows[j].ID
	})
	return rows
}

// hasOpenNoteOn reports whether an open stored note sits on alt at mark.
func hasOpenNoteOn(annotations []AnnotationRecord, removing map[string]bool, alt string, mark int) bool {
	if mark <= 0 {
		return false
	}
	for _, r := range annotations {
		if r.Mark == mark && r.Scope.Alt == alt && !r.Resolved && !removing[r.ID] {
			return true
		}
	}
	return false
}

// openNoteCountLocked counts the open notes on every board or alternative:
// stored, not resolved and not being removed.
func (a *annotator) openNoteCountLocked() int {
	n := 0
	for _, r := range a.annotations {
		if !r.Resolved && !a.removing[r.ID] {
			n++
		}
	}
	return n
}

// openNoteCountForLocked counts the open notes on one board or alternative.
func (a *annotator) openNoteCountForLocked(alt string) int {
	n := 0
	for _, r := range a.annotations {
		if r.Scope.Alt == alt && !r.Resolved && !a.removing[r.ID] {
			n++
		}
	}
	return n
}

// OpenNoteCount reports the open notes on every board or alternative.
func (a *annotator) OpenNoteCount() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.openNoteCountLocked()
}

// pendingIndexLocked returns the index of the staged mark on the picked
// board or alternative, or -1.
func (a *annotator) pendingIndexLocked(mark int) int {
	for i, p := range a.strokes {
		if p.stroke.Mark == mark && p.scope.Alt == a.picked {
			return i
		}
	}
	return -1
}

// openRecordLocked returns the open stored note with mark on the picked
// board or alternative, or nil.
func (a *annotator) openRecordLocked(mark int) *AnnotationRecord {
	if mark <= 0 {
		return nil
	}
	for i := range a.annotations {
		r := &a.annotations[i]
		if r.Mark == mark && r.Scope.Alt == a.picked && !r.Resolved && !a.removing[r.ID] {
			return r
		}
	}
	return nil
}

// markScreenRectLocked is mark's badge in screen coordinates, false when
// the overlay does not paint it (no such stroke, or the overlay or one of
// its ancestors is hidden).
func (a *annotator) markScreenRectLocked(mark int) (render.Rect, bool) {
	if a.overlay == nil {
		return render.Rect{}, false
	}
	for w := core.Widget(a.overlay); w != nil; w = w.Parent() {
		if w.Base() != nil && !w.Base().IsVisible() {
			return render.Rect{}, false
		}
	}
	r, ok := a.overlay.MarkRect(mark)
	if !ok {
		return render.Rect{}, false
	}
	return dispatch.WidgetToScreenRect(a.overlay, r).Rect(), true
}

// noteCaptionLocked is the box's caption: "Note N", and on the page view
// the scope the mark resolved to (the widget id or the whole preview).
func (a *annotator) noteCaptionLocked(mark int, scope AnnotationScope, at attachment) string {
	caption := "Note " + itoa(mark)
	if a.board {
		return caption
	}
	if scope.IsWidget() {
		return caption + " · " + scope.Target
	}
	if at.ID != "" {
		return caption + " · " + at.ID
	}
	if a.file {
		return caption + " · whole file"
	}
	return caption + " · whole preview"
}

// openNoteLocked opens the note box on mark: a staged mark (new, with its
// draft text if a save failed) or an open stored note (its text). Any
// other box closes first by the close rule. It reports whether the box is
// open on mark.
func (a *annotator) openNoteLocked(mark int) bool {
	if !a.noteEditableLocked() || mark <= 0 {
		return false
	}
	if a.note != nil && a.note.mark == mark {
		return true
	}
	a.closeNoteLocked(true)
	n := &openNote{mark: mark, ticket: a.ticketID}
	var scope AnnotationScope
	var at attachment
	text := ""
	if i := a.pendingIndexLocked(mark); i >= 0 {
		if a.strokes[i].posting {
			return false
		}
		n.fresh, scope, at = true, a.strokes[i].scope, a.strokes[i].at
	} else if r := a.openRecordLocked(mark); r != nil {
		n.recID, n.orig, scope, at, text = r.ID, r.Body, r.Scope, r.at, r.Body
	} else {
		return false
	}
	if d, ok := a.drafts[mark]; ok {
		text = d
	}
	rect, _ := a.markScreenRectLocked(mark)
	n.anchor = rect
	a.note = n
	if a.noteCard == nil {
		a.wireNote()
	}
	a.noteCard.SetNote(a.noteCaptionLocked(mark, scope, at), text, !n.fresh)
	anchor := core.NewBaseWidget(a.id + "-note-anchor")
	anchor.SetBounds(rect)
	pop := inputs.NewPopover(a.id+"-note", anchor, a.noteCard)
	pop.Fixed = true
	pop.MinWidth = theme.Active().Tokens.Space(noteBoxMinWidthMult)
	pop.SetOnDismiss(func() { a.onNoteDismissed(pop) })
	a.notePop = pop
	pop.Show()
	pop.Layout(render.Rect{})
	dispatch.SetFocus(a.noteCard.Input())
	a.selectMarkLocked(mark)
	if a.repaint != nil {
		a.repaint()
	}
	return true
}

// onNoteDismissed is the popover's close path from outside (a click
// outside the box): the close rule applies.
func (a *annotator) onNoteDismissed(pop *inputs.Popover) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.notePop != pop {
		return
	}
	a.notePop = nil
	a.closeNoteLocked(true)
}

// hideNoteLocked takes the box down without deciding anything about its
// mark, returning what it was open on and the typed text.
func (a *annotator) hideNoteLocked() (*openNote, string) {
	n := a.note
	if n == nil {
		return nil, ""
	}
	a.note = nil
	text := ""
	if a.noteCard != nil {
		text = a.noteCard.Text()
		if in := a.noteCard.Input(); in != nil && dispatch.Focused() == core.Widget(in) {
			dispatch.SetFocus(nil)
		}
	}
	if p := a.notePop; p != nil {
		a.notePop = nil
		p.SetOnDismiss(nil)
		p.Dismiss()
	}
	a.selectMarkLocked(0)
	if a.repaint != nil {
		a.repaint()
	}
	return n, text
}

// closeNoteLocked closes the note box. With save (Save, Enter, a click
// outside, the mark moving or going) the text is stored, empty or not — a
// new mark (one whose first post failed) posted, a changed stored note
// updated — and an unchanged text on a stored note changes nothing. A
// mark needs no text: it is a note on its own. Without save (Escape) a new
// mark is discarded and a stored note's text reverts. It returns the save
// it started, or nil.
func (a *annotator) closeNoteLocked(save bool) *noteSave {
	n, text := a.hideNoteLocked()
	if n == nil {
		return nil
	}
	if n.fresh {
		if !save {
			a.discardPendingLocked(n.mark)
			return nil
		}
		return a.postNoteLocked(n, text)
	}
	if !save || text == n.orig {
		delete(a.drafts, n.mark)
		return nil
	}
	return a.updateNoteLocked(n, text)
}

// discardPendingLocked takes a staged mark off the board.
func (a *annotator) discardPendingLocked(mark int) {
	if i := a.pendingIndexLocked(mark); i >= 0 {
		a.strokes = append(a.strokes[:i], a.strokes[i+1:]...)
	}
	delete(a.drafts, mark)
	a.restoreOverlayStrokesLocked()
}

// setDraftLocked keeps text as mark's draft until its save lands.
func (a *annotator) setDraftLocked(mark int, text string) {
	if a.drafts == nil {
		a.drafts = map[int]string{}
	}
	a.drafts[mark] = text
}

// startSaveLocked registers a save in flight.
func (a *annotator) startSaveLocked() *noteSave {
	s := &noteSave{done: make(chan struct{})}
	a.saves = append(a.saves, s)
	return s
}

// finishSaveLocked lands a save: its waiters wake with err.
func (a *annotator) finishSaveLocked(s *noteSave, err error) {
	s.err = err
	close(s.done)
	for i, q := range a.saves {
		if q == s {
			a.saves = append(a.saves[:i], a.saves[i+1:]...)
			break
		}
	}
}

// postNoteLocked stores a new mark's note: one ticket comment with the
// mark's anchor (AnnotationData: scope, mark, stroke, widget ids), posted
// off the UI thread. On success the mark becomes a stored note; on
// failure the mark and its text stay as they were and the status says so.
func (a *annotator) postNoteLocked(n *openNote, text string) *noteSave {
	i := a.pendingIndexLocked(n.mark)
	if i < 0 {
		return nil
	}
	a.setDraftLocked(n.mark, text)
	poster := a.poster
	if poster == nil {
		a.sayLocked("saving the note failed: not connected")
		return nil
	}
	p := a.strokes[i]
	a.strokes[i].posting = true
	anchor := AnnotationData(p.scope, p.stroke.Mark, p.stroke.Tool, p.stroke.Points, p.widgetIDs)
	if p.at.ID != "" {
		anchor["stroke"].(map[string]any)["at"] = p.at
	}
	ticket := n.ticket
	s := a.startSaveLocked()
	go func() {
		ctx, cancel := annotationCallContext()
		defer cancel()
		id, err := poster.PostAnnotation(ctx, ticket, text, anchor)
		a.post(func() {
			a.mu.Lock()
			defer a.mu.Unlock()
			a.finishSaveLocked(s, err)
			if !a.has || a.ticketID != ticket {
				return
			}
			at := -1
			for j, q := range a.strokes {
				if q.stroke.Mark == p.stroke.Mark && q.scope.Alt == p.scope.Alt {
					at = j
				}
			}
			if err != nil {
				if at >= 0 {
					a.strokes[at].posting = false
				}
				a.sayLocked("saving the note failed: " + err.Error())
				return
			}
			if at >= 0 {
				a.strokes = append(a.strokes[:at], a.strokes[at+1:]...)
			}
			delete(a.drafts, p.stroke.Mark)
			a.annotations = append(a.annotations, AnnotationRecord{
				ID: id, Author: "you", Body: text,
				Scope: p.scope, Mark: p.stroke.Mark, Tool: p.stroke.Tool,
				Points:    append([]inputs.Point(nil), p.stroke.Points...),
				WidgetIDs: append([]string(nil), p.widgetIDs...),
				at:        p.at,
			})
			a.restoreOverlayStrokesLocked()
			a.notesChangedLocked()
		})
	}()
	return s
}

// updateNoteLocked stores a stored note's changed text through
// UpdateAnnotation, off the UI thread. On failure the stored note keeps
// its old text, the typed text stays as the mark's draft and the status
// says so.
func (a *annotator) updateNoteLocked(n *openNote, text string) *noteSave {
	a.setDraftLocked(n.mark, text)
	poster := a.poster
	if poster == nil {
		a.sayLocked("saving the note failed: not connected")
		return nil
	}
	ticket, id, mark := n.ticket, n.recID, n.mark
	s := a.startSaveLocked()
	go func() {
		ctx, cancel := annotationCallContext()
		defer cancel()
		err := poster.UpdateAnnotation(ctx, id, text)
		a.post(func() {
			a.mu.Lock()
			defer a.mu.Unlock()
			a.finishSaveLocked(s, err)
			if !a.has || a.ticketID != ticket {
				return
			}
			if err != nil {
				a.sayLocked("saving the note failed: " + err.Error())
				return
			}
			delete(a.drafts, mark)
			for i := range a.annotations {
				if a.annotations[i].ID == id {
					a.annotations[i].Body = text
				}
			}
			a.notesChangedLocked()
		})
	}()
	return s
}

// removeLocked settles a stored note: its mark comes off the board at
// once and the comment is resolved off the UI thread. If the call fails
// the mark returns and the status says why.
func (a *annotator) removeLocked(id string) {
	poster := a.poster
	if poster == nil {
		a.sayLocked("removing the note failed: not connected")
		a.restoreOverlayStrokesLocked()
		return
	}
	if a.removing == nil {
		a.removing = map[string]bool{}
	}
	a.removing[id] = true
	a.restoreOverlayStrokesLocked()
	a.notesChangedLocked()
	ticket := a.ticketID
	go func() {
		ctx, cancel := annotationCallContext()
		defer cancel()
		err := poster.ResolveAnnotation(ctx, id)
		a.post(func() {
			a.mu.Lock()
			defer a.mu.Unlock()
			if !a.has || a.ticketID != ticket {
				return
			}
			delete(a.removing, id)
			if err != nil {
				a.sayLocked("removing the note failed: " + err.Error())
			} else {
				for i := range a.annotations {
					if a.annotations[i].ID == id {
						a.annotations[i].Resolved = true
					}
				}
			}
			a.restoreOverlayStrokesLocked()
			a.notesChangedLocked()
		})
	}()
}

// trackNoteLocked closes the box by the close rule once its mark no longer
// paints where the box was anchored: the view scrolled or resized, the
// tab, board or ticket changed, or the mark went.
func (a *annotator) trackNoteLocked() {
	if a.note == nil {
		return
	}
	rect, ok := a.markScreenRectLocked(a.note.mark)
	if !ok || rect != a.note.anchor {
		a.closeNoteLocked(true)
	}
}

// ---- seams: the note box without a pointer -------------------------------

// OpenNote opens the note box on mark as a click on it does; it reports
// whether the box is open on mark.
func (a *annotator) OpenNote(mark int) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.openNoteLocked(mark)
}

// NoteOpen reports whether the note box is open and on which mark.
func (a *annotator) NoteOpen() (bool, int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.note == nil {
		return false, 0
	}
	return true, a.note.mark
}

// NoteCard returns the view's note box card.
func (a *annotator) NoteCard() *AnnotationNote { return a.noteCard }

// NotePopover returns the popover showing the note box, nil when closed.
func (a *annotator) NotePopover() *inputs.Popover {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.notePop
}

// SetNoteText types text into the open note box.
func (a *annotator) SetNoteText(text string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.note != nil && a.noteCard != nil {
		a.noteCard.SetText(text)
	}
}

// SaveNote is Save and Enter: the close rule with save.
func (a *annotator) SaveNote() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.closeNoteLocked(true)
}

// CloseNote is a click outside the box: the same close rule as Save.
func (a *annotator) CloseNote() { a.SaveNote() }

// DiscardNote is Escape: a new mark is removed, a stored note reverts.
func (a *annotator) DiscardNote() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.closeNoteLocked(false)
}

// RemoveNote is Remove: the open stored note is settled and its mark taken
// off the board. A new mark has no Remove.
func (a *annotator) RemoveNote() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.note == nil || a.note.fresh {
		return
	}
	n, _ := a.hideNoteLocked()
	delete(a.drafts, n.mark)
	a.removeLocked(n.recID)
}

// actionBar is the Revise / Approve row the page design view and the board
// design view share: the revise text input, the row and the two buttons.
// Hosts add their own extras (Regenerate, Open canvas) to the row.
//
// **invariant:** the bar is absent, never greyed, when it cannot apply —
// hosts call applyActions(false) while a round runs or the design is
// outside the states Revise and Approve take.
type actionBar struct {
	reviseIn   *inputs.TextInput
	reviseBtn  *inputs.Button
	approveBtn *inputs.Button
	actionsRow *inputs.Container
}

// applyActions shows or removes the revise buttons and their row.
func (b *actionBar) applyActions(visible bool) {
	for _, w := range []*inputs.Button{b.reviseBtn, b.approveBtn} {
		w.Base().SetVisible(visible)
	}
	b.actionsRow.Base().SetVisible(visible)
}
