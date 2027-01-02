package cards

import (
	"example.com/garnish/app/pagedesign"
	"github.com/ricochet2200/glimmer/inputs"
)

// FileNotes drives one file tab's draw overlay for one design ticket:
// the shared annotator, scoped to the file the link bar computed.
// Exactly one id from a stroke gives a widget scope on the file; any
// other stroke is a whole-file note. Marks stay where they were drawn
// because the overlay holds the document root.
type FileNotes struct {
	annotator
	file    string
	picture string
	overlay *inputs.DrawOverlay
}

// NewFileNotes builds the file-tab annotator for file and the overlay
// it drives. overlay may be nil before the canvas materialises; SetOverlay
// installs it later.
func NewFileNotes(file string, overlay *inputs.DrawOverlay) *FileNotes {
	fn := &FileNotes{file: file, overlay: overlay}
	fn.id = "file-notes"
	fn.annotator.file = true
	fn.picked = file
	fn.wireNote()
	if overlay != nil {
		fn.attachOverlay(overlay)
	}
	return fn
}

// SetFile sets the file this annotator's notes scope to.
func (fn *FileNotes) SetFile(file string) {
	fn.mu.Lock()
	defer fn.mu.Unlock()
	fn.file = file
	fn.picked = file
}

// SetPicture says that the board alt is a picture of this file, so what was drawn on it
// are notes of the file too. They come after the file's own numbers, and sit where they
// were drawn, which is near their widget when the canvas has another size.
func (fn *FileNotes) SetPicture(alt string) {
	fn.mu.Lock()
	defer fn.mu.Unlock()
	fn.picture = alt
}

// adoptPictureLocked makes the picture's notes the file's.
func (fn *FileNotes) adoptPictureLocked() {
	if fn.picture == "" {
		return
	}
	last := 0
	for _, r := range fn.annotations {
		if r.Scope.Alt == fn.file {
			last = max(last, r.Mark)
		}
	}
	for i := range fn.annotations {
		if r := &fn.annotations[i]; r.Scope.Alt == fn.picture {
			r.Scope.Alt = fn.file
			r.Mark += last
		}
	}
}

// SetOverlay installs the overlay to drive, wiring its stroke signals.
func (fn *FileNotes) SetOverlay(overlay *inputs.DrawOverlay) {
	fn.mu.Lock()
	defer fn.mu.Unlock()
	fn.overlay = overlay
	fn.attachOverlay(overlay)
}

// attachOverlay points the annotator at overlay. Caller holds fn.mu.
// Event wiring lives on the host: widgets.Canvas subscribes to its own
// overlay once and forwards events to the FileNotes bound to it (see
// Canvas.SetOnOverlayStroke and friends), so installing the same overlay
// twice is a no-op and each event fires exactly once.
func (fn *FileNotes) attachOverlay(overlay *inputs.DrawOverlay) {
	if overlay == nil || fn.annotator.overlay == overlay {
		return
	}
	fn.annotator.overlay = overlay
}

// HandleStrokeCommitted forwards an overlay stroke event to the annotator.
func (fn *FileNotes) HandleStrokeCommitted(s inputs.Stroke) { fn.onStrokeCommitted(s) }

// HandleMarkSelected forwards an overlay mark-selection event to the annotator.
func (fn *FileNotes) HandleMarkSelected(n int) { fn.onMarkSelected(n) }

// HandleStrokeErased forwards an overlay stroke-erased event to the annotator.
func (fn *FileNotes) HandleStrokeErased(s inputs.Stroke) { fn.onStrokeErased(s) }

// SetOnNotesChanged installs fn to run after every change to the stored
// notes and every ticket change.
func (fn *FileNotes) SetOnNotesChanged(fnChanged func()) {
	fn.mu.Lock()
	defer fn.mu.Unlock()
	fn.onNotesChanged = fnChanged
}

// Overlay returns the overlay FileNotes drives.
func (fn *FileNotes) Overlay() *inputs.DrawOverlay { return fn.overlay }

// SetTicket binds the annotator to ticketID in state and loads the
// bundle's annotations, keeping only the open ones whose scope alt is
// this file. UI thread only.
func (fn *FileNotes) SetTicket(ticketID, state string, anns []pagedesign.Annotation) {
	fn.mu.Lock()
	defer fn.mu.Unlock()
	fn.ticketID = ticketID
	fn.state = state
	fn.has = ticketID != ""
	fn.picked = fn.file
	fn.resetAnnotationsLocked(anns)
	fn.adoptPictureLocked()
	fn.applyOverlayVariantLocked()
	fn.restoreOverlayStrokesLocked()
}

// LoadAnnotations loads anns without changing the design state: the
// state set by the most recent link lookup decides IsReview and the
// overlay variant, so a bundle reply must not overwrite it with the
// bundle's (possibly stale) state. If no ticket is bound yet, ticketID
// binds it. UI thread only.
func (fn *FileNotes) LoadAnnotations(ticketID string, anns []pagedesign.Annotation) {
	fn.mu.Lock()
	defer fn.mu.Unlock()
	if !fn.has {
		fn.ticketID = ticketID
		fn.has = ticketID != ""
	}
	fn.picked = fn.file
	fn.resetAnnotationsLocked(anns)
	fn.adoptPictureLocked()
	fn.applyOverlayVariantLocked()
	fn.restoreOverlayStrokesLocked()
}

// Clear drops the ticket binding and every mark.
func (fn *FileNotes) Clear() {
	fn.mu.Lock()
	defer fn.mu.Unlock()
	fn.clearAnnotatorLocked()
	if fn.overlay != nil {
		fn.overlay.SetVariant(inputs.DrawOverlayReadOnly)
		fn.overlay.SetTool(inputs.ToolSelect)
	}
}

// Update runs the posted results and keeps the note box on its mark.
func (fn *FileNotes) Update() { fn.update() }

// SetPoster installs the ticket-comment path notes write through.
func (fn *FileNotes) SetPoster(p AnnotationPoster) { fn.annotator.SetPoster(p) }

// LiveAnnotationPoster returns the production AnnotationPoster.
func LiveAnnotationPoster() AnnotationPoster { return liveAnnotationPoster{} }

// HasDesign reports whether a design ticket is bound.
func (fn *FileNotes) HasDesign() bool {
	fn.mu.Lock()
	defer fn.mu.Unlock()
	return fn.has
}

// IsReview reports whether the bound design is in review.
func (fn *FileNotes) IsReview() bool {
	fn.mu.Lock()
	defer fn.mu.Unlock()
	return fn.has && isReviewState(fn.state)
}

// SetDesign binds ticketID in state without loading annotations.
func (fn *FileNotes) SetDesign(ticketID, state string) {
	fn.mu.Lock()
	defer fn.mu.Unlock()
	fn.ticketID = ticketID
	fn.state = state
	fn.has = ticketID != ""
	fn.applyOverlayVariantLocked()
}

// SetTool sets the overlay's active pointer tool.
func (fn *FileNotes) SetTool(t inputs.OverlayTool) {
	if fn.overlay != nil {
		fn.overlay.SetTool(t)
	}
}

// Tool reports the overlay's active pointer tool.
func (fn *FileNotes) Tool() inputs.OverlayTool {
	if fn.overlay == nil {
		return inputs.ToolSelect
	}
	return fn.overlay.Tool()
}

// WaitSaves blocks until every note save in flight has landed.
func (fn *FileNotes) WaitSaves() {
	fn.mu.Lock()
	saves := append([]*noteSave(nil), fn.saves...)
	fn.mu.Unlock()
	for _, s := range saves {
		<-s.done
	}
}

// OpenNotes lists the file's open notes, with Where the node id or
// "Whole file". UI thread only.
func (fn *FileNotes) OpenNotes() []NoteRow {
	fn.mu.Lock()
	defer fn.mu.Unlock()
	if !fn.has {
		return nil
	}
	var fileAnns []AnnotationRecord
	for _, r := range fn.annotations {
		if r.Scope.Alt == fn.file {
			fileAnns = append(fileAnns, r)
		}
	}
	return openNoteRows(fileAnns, fn.removing, []string{fn.file}, func(r AnnotationRecord) string {
		if r.Scope.IsWidget() {
			return r.Scope.Target
		}
		return "Whole file"
	})
}

// SubscribeNotesChanged registers fn to run after every change to the
// stored notes and every ticket change. It returns the unsubscribe handle.
func (fn *FileNotes) SubscribeNotesChanged(fnChanged func()) func() {
	if fnChanged == nil {
		return func() {}
	}
	return fn.notesChangedPub.Subscribe(func(struct{}) { fnChanged() })
}

// ShowNote opens mark's note box when an open note has that mark on
// this file. It returns false, changing nothing, otherwise.
func (fn *FileNotes) ShowNote(mark int) bool {
	fn.mu.Lock()
	defer fn.mu.Unlock()
	if !fn.has || !fn.noteEditableLocked() || !hasOpenNoteOn(fn.annotations, fn.removing, fn.file, mark) {
		return false
	}
	if fn.note != nil && fn.note.mark == mark {
		return true
	}
	fn.closeNoteLocked(true)
	return fn.openNoteLocked(mark)
}

// CommitStroke draws a mark with the next number and runs the drawn-mark
// path. It returns the mark, 0 when no mark is taken. UI goroutine only.
func (fn *FileNotes) CommitStroke(tool inputs.OverlayTool, pts []inputs.Point) int {
	return fn.annotator.CommitStroke(tool, pts)
}

// OpenNote opens the note box on mark as a click on it does.
func (fn *FileNotes) OpenNote(mark int) bool { return fn.annotator.OpenNote(mark) }

// NoteOpen reports whether the note box is open and on which mark.
func (fn *FileNotes) NoteOpen() (bool, int) { return fn.annotator.NoteOpen() }

// SetNoteText types text into the open note box.
func (fn *FileNotes) SetNoteText(text string) { fn.annotator.SetNoteText(text) }

// SaveNote is Save and Enter: the close rule with save.
func (fn *FileNotes) SaveNote() { fn.annotator.SaveNote() }

// CloseNote is a click outside the box: the same close rule as Save.
func (fn *FileNotes) CloseNote() { fn.annotator.CloseNote() }

// CloseNoteSave closes the open note box by the close rule and returns a
// channel closed when the resulting save lands, or nil when no save was
// started. Callers that must wait for the save (Send) wait on the channel
// off the UI thread instead of blocking it.
func (fn *FileNotes) CloseNoteSave() <-chan struct{} {
	fn.mu.Lock()
	defer fn.mu.Unlock()
	s := fn.closeNoteLocked(true)
	if s == nil {
		return nil
	}
	return s.done
}

// DiscardNote is Escape: a new mark is discarded, a stored note reverts.
func (fn *FileNotes) DiscardNote() { fn.annotator.DiscardNote() }

// RemoveNote is Remove: the open stored note is settled and its mark taken off.
func (fn *FileNotes) RemoveNote() { fn.annotator.RemoveNote() }

// EraseMark is the Erase tool on mark.
func (fn *FileNotes) EraseMark(mark int) { fn.annotator.EraseMark(mark) }
