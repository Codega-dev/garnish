package pages

import (
	"context"
	"os"
	"strconv"

	"example.com/garnish/app/designs"
	"example.com/garnish/app/notify"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/cards"
	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// sendClient is the subset of the designs client Send uses. The live
// client is a *designs.Client over the app settings.
type sendClient interface {
	Bundle(ctx context.Context, ticketID string) (designs.Bundle, error)
	ReviseFile(ctx context.Context, ticketID, text, source string, picture []byte) (string, error)
	Revise(ctx context.Context, ticketID, text, picked string) (string, error)
	SaveDraft(ctx context.Context, ticketID, from, source string) error
	StopDraft(ctx context.Context, ticketID string) error
	ReopenDraft(ctx context.Context, ticketID string) error
}

type liveSendClient struct{}

func (liveSendClient) Bundle(ctx context.Context, ticketID string) (designs.Bundle, error) {
	return designs.New(gql.ClientFromAppSettings()).Bundle(ctx, ticketID)
}
func (liveSendClient) ReviseFile(ctx context.Context, ticketID, text, source string, picture []byte) (string, error) {
	return designs.New(gql.ClientFromAppSettings()).ReviseFile(ctx, ticketID, text, source, picture)
}

func (liveSendClient) Revise(ctx context.Context, ticketID, text, picked string) (string, error) {
	return designs.New(gql.ClientFromAppSettings()).Revise(ctx, ticketID, text, picked)
}
func (liveSendClient) SaveDraft(ctx context.Context, ticketID, from, source string) error {
	return designs.New(gql.ClientFromAppSettings()).SaveDraft(ctx, ticketID, from, source)
}

func (liveSendClient) StopDraft(ctx context.Context, ticketID string) error {
	return designs.New(gql.ClientFromAppSettings()).StopDraft(ctx, ticketID)
}

func (liveSendClient) ReopenDraft(ctx context.Context, ticketID string) error {
	return designs.New(gql.ClientFromAppSettings()).ReopenDraft(ctx, ticketID)
}

func (d *Designer) sendClientOrLive() sendClient {
	if d.sendClient != nil {
		return d.sendClient
	}
	return liveSendClient{}
}

func (d *Designer) sendRow() (*inputs.Container, *inputs.ButtonGroup, *inputs.TextInput, *inputs.Button) {
	row, _ := core.FindByID(d, "designer-send").(*inputs.Container)
	if row == nil {
		return nil, nil, nil, nil
	}
	tools, _ := core.FindByID(row, "designer-tools").(*inputs.ButtonGroup)
	text, _ := core.FindByID(row, "designer-send-text").(*inputs.TextInput)
	btn, _ := core.FindByID(row, "designer-send-btn").(*inputs.Button)
	return row, tools, text, btn
}

func (d *Designer) hideSendRow() {
	if row, _, _, _ := d.sendRow(); row != nil {
		row.SetVisible(false)
	}
	d.sendShown = false
	d.refreshParts()
}

// showSendRow shows the send row for a linkable file whose open design
// is in review. Anything else hides it, taking no space.
func (d *Designer) showSendRow() {
	row, _, _, _ := d.sendRow()
	if row == nil {
		return
	}
	if d.canvas == nil || d.ActiveDesign() != nil {
		d.hideSendRow()
		return
	}
	if _, _, ok := d.linkTarget(d.canvas.Path); !ok {
		d.hideSendRow()
		return
	}
	fn := d.activeFileNotes()
	if fn == nil || !fn.IsReview() {
		d.hideSendRow()
		return
	}
	d.refreshSendButton()
	row.SetVisible(true)
	d.sendShown = true
	d.refreshParts()
}

func (d *Designer) refreshSendButton() {
	_, _, _, btn := d.sendRow()
	if btn == nil {
		return
	}
	n := 0
	if fn := d.activeFileNotes(); fn != nil {
		n = len(fn.OpenNotes())
	}
	switch {
	case n > 1:
		btn.SetText("Send with " + strconv.Itoa(n) + " notes")
	case n == 1:
		btn.SetText("Send with 1 note")
	default:
		btn.SetText("Send for a round")
	}
}

// sendToolChanged maps the tool group onto the overlay tool: Pen,
// Arrow, Box, Erase; no selection (-1) returns to ToolSelect.
func (d *Designer) sendToolChanged(idx int) {
	fn := d.activeFileNotes()
	if fn == nil || d.canvas == nil {
		return
	}
	tool := inputs.ToolSelect
	switch idx {
	case 0:
		tool = inputs.ToolPen
	case 1:
		tool = inputs.ToolArrow
	case 2:
		tool = inputs.ToolBox
	case 3:
		tool = inputs.ToolErase
	}
	fn.SetTool(tool)
}

// activeFileNotes returns the FileNotes of the active canvas tab.
func (d *Designer) activeFileNotes() *cards.FileNotes {
	if d.canvas == nil {
		return nil
	}
	return d.fileNotes[d.canvas]
}

// fileNotesVisible reports whether the active file tab has an open
// design (any state), so the Notes tab shows its file notes.
func (d *Designer) fileNotesVisible() bool {
	fn := d.activeFileNotes()
	return fn != nil && fn.HasDesign()
}

// refreshFileNotes lists the active file tab's open notes in the Notes
// tab and its count badge.
func (d *Designer) refreshFileNotes() {
	fn := d.activeFileNotes()
	var rows []cards.NoteRow
	if fn != nil {
		rows = fn.OpenNotes()
	}
	if d.notesList != nil {
		d.notesList.SetNotes(rows)
	}
	if idx := d.sideNotesIndex(); idx >= 0 {
		d.sideTabs.SetTabBadgeCount(idx, len(rows))
	}
	d.refreshSendButton()
}

// ensureFileNotes returns the active canvas tab's FileNotes, creating
// it around the canvas overlay when the tab first shows a linkable
// file.
func (d *Designer) ensureFileNotes() *cards.FileNotes {
	if d.canvas == nil {
		return nil
	}
	if fn := d.fileNotes[d.canvas]; fn != nil {
		return fn
	}
	_, file, ok := d.linkTarget(d.canvas.Path)
	if !ok {
		return nil
	}
	if d.fileNotes == nil {
		d.fileNotes = map[*widgets.Canvas]*cards.FileNotes{}
	}
	fn := cards.NewFileNotes(file, d.canvas.Overlay())
	fn.SetPoster(cards.LiveAnnotationPoster())
	fn.SetPlaces(d.canvas.Places)
	fn.SetOnNotesChanged(func() {
		d.postUI(func() {
			d.refreshFileNotes()
			d.showSendRow()
		})
	})
	d.bindCanvasOverlayHandlers(fn)
	d.fileNotes[d.canvas] = fn
	return fn
}

// setFileNotesDesign binds the active file tab's notes to the open
// design and loads its bundle off the UI thread.
// bindCanvasOverlayHandlers forwards the canvas overlay's stroke events
// to fn; the Canvas owns the overlay subscriptions.
func (d *Designer) bindCanvasOverlayHandlers(fn *cards.FileNotes) {
	if d.canvas == nil {
		return
	}
	d.canvas.SetOnOverlayStroke(fn.HandleStrokeCommitted)
	d.canvas.SetOnOverlayMark(fn.HandleMarkSelected)
	d.canvas.SetOnOverlayErase(fn.HandleStrokeErased)
}

func (d *Designer) setFileNotesDesign(open designs.FileDesign, file string) {
	if d.canvas == nil {
		return
	}
	fn := d.ensureFileNotes()
	if fn == nil {
		return
	}
	fn.SetFile(file)
	if d.draftOf(d.canvas) != nil {
		fn.SetPicture("draft") // mci's name for the picture of a draft
	}
	fn.SetDesign(open.ID, open.State)
	d.loadFileNotesBundle(open.ID)
	d.showSendRow()
	d.refreshFileNotes()
	d.syncSideTabsForActiveTab()
}

// clearFileNotes drops the active file tab's notes and hides the send row.
func (d *Designer) clearFileNotes() {
	if fn := d.activeFileNotes(); fn != nil {
		fn.Clear()
	}
	d.hideSendRow()
	d.refreshFileNotes()
	d.syncSideTabsForActiveTab()
}

func (d *Designer) loadFileNotesBundle(ticketID string) {
	fn := d.activeFileNotes()
	if fn == nil {
		return
	}
	path := ""
	if d.canvas != nil {
		path = d.canvas.Path
	}
	go func() {
		b, err := d.sendClientOrLive().Bundle(context.Background(), ticketID)
		d.postUI(func() {
			if d.canvas == nil || d.canvas.Path != path || d.activeFileNotes() != fn || fn.TicketID() != ticketID {
				return
			}
			if err != nil {
				return
			}
			fn.LoadAnnotations(ticketID, b.Annotations)
			d.refreshFileNotes()
			d.showSendRow()
		})
	}()
}

// sendForRound sends the round for the active file tab. An open note box closes by the
// close rule first, and its save is waited for off the UI thread. Then sendTab goes on.
func (d *Designer) sendForRound() {
	fn, c := d.activeFileNotes(), d.canvas
	if fn == nil || !fn.IsReview() {
		return
	}
	if _, _, ok := d.linkTarget(c.Path); !ok {
		return
	}
	ticketID := fn.TicketID()
	if open, _ := fn.NoteOpen(); open {
		if saved := fn.CloseNoteSave(); saved != nil {
			go func() {
				<-saved
				d.postUI(func() { d.sendTab(c, fn, ticketID) })
			}()
			return
		}
	}
	d.sendTab(c, fn, ticketID)
}

// sendTab saves c as Save does and sends what is in its file then, with the picture of the
// same page. A save that is refused sends nothing. What comes back for a tab or a design
// that is not in front any more is dropped.
func (d *Designer) sendTab(c *widgets.Canvas, fn *cards.FileNotes, ticketID string) {
	inFront := func() bool {
		return d.canvas == c && d.activeFileNotes() == fn && fn.TicketID() == ticketID
	}
	failed := func(what string, err error) {
		d.statusChanged.Publish(notify.Note{Topic: "send", Kind: notify.Error, Text: what + " failed: " + err.Error()})
	}
	if !inFront() {
		return
	}
	if d.tabUnsaved(c) {
		if err := d.saveCanvasAt(d.canvasIndex(c)); err != nil {
			failed("saving the file", err)
			return
		}
	}
	if dt := d.draftOf(c); dt != nil {
		d.sendDraft(c, dt)
		return
	}
	source, err := os.ReadFile(c.Path)
	if err != nil {
		failed("sending", err)
		return
	}
	_, _, textIn, _ := d.sendRow()
	text := ""
	if textIn != nil {
		text = textIn.Text()
	}
	var strokes []inputs.Stroke
	if fn.Overlay() != nil {
		strokes = fn.Overlay().Strokes()
	}
	doc, registry := c.Doc().Clone(), c.Registry() // the person may go on editing
	go func() {
		picture := widgets.RenderSendPicture(doc, registry, strokes)
		_, err := d.sendClientOrLive().ReviseFile(context.Background(), ticketID, text, string(source), picture)
		d.postUI(func() {
			if !inFront() {
				return
			}
			if err != nil {
				failed("sending", err)
				return
			}
			if textIn != nil {
				textIn.SetText("")
			}
			// The round is running: the overlay paints ReadOnly at
			// once, marks still painted, until the lookup reports
			// review again and the bundle is reloaded.
			fn.SetDesign(ticketID, "designing")
			d.hideSendRow()
			d.refreshFileLinkBar()
		})
	}()
}
