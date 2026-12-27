package pages

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"math"
	"os"
	"strconv"

	"example.com/garnish/app/designs"
	"example.com/garnish/app/notify"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	xdraw "golang.org/x/image/draw"
)

// sendClient is the subset of the designs client Send uses. The live
// client is a *designs.Client over the app settings.
type sendClient interface {
	Bundle(ctx context.Context, ticketID string) (designs.Bundle, error)
	ReviseFile(ctx context.Context, ticketID, text, source string, picture []byte) (string, error)
}

type liveSendClient struct{}

func (liveSendClient) Bundle(ctx context.Context, ticketID string) (designs.Bundle, error) {
	return designs.New(gql.ClientFromAppSettings()).Bundle(ctx, ticketID)
}
func (liveSendClient) ReviseFile(ctx context.Context, ticketID, text, source string, picture []byte) (string, error) {
	return designs.New(gql.ClientFromAppSettings()).ReviseFile(ctx, ticketID, text, source, picture)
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
	if _, _, ok := linkTarget(d.canvas.Path); !ok {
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
	if n > 0 {
		btn.SetText("Send for a round · " + strconv.Itoa(n) + " notes")
	} else {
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
	if d.canvas == nil || d.canvasTabs == nil {
		return nil
	}
	idx := d.canvasTabs.Active()
	if idx < 0 {
		return nil
	}
	return d.fileNotes[idx]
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
	if d.canvas == nil || d.canvasTabs == nil {
		return nil
	}
	idx := d.canvasTabs.Active()
	if idx < 0 {
		return nil
	}
	if fn, ok := d.fileNotes[idx]; ok && fn != nil {
		return fn
	}
	repo, file, ok := linkTarget(d.canvas.Path)
	_ = repo
	if !ok {
		return nil
	}
	if d.fileNotes == nil {
		d.fileNotes = map[int]*cards.FileNotes{}
	}
	fn := cards.NewFileNotes(file, d.canvas.Overlay())
	fn.SetPoster(cards.LiveAnnotationPoster())
	fn.SubscribeNotesChanged(func() {
		d.postUI(func() {
			d.refreshFileNotes()
			d.showSendRow()
		})
	})
	d.fileNotes[idx] = fn
	return fn
}

// setFileNotesDesign binds the active file tab's notes to the open
// design and loads its bundle off the UI thread.
func (d *Designer) setFileNotesDesign(open designs.FileDesign, file string) {
	if d.canvas == nil {
		return
	}
	fn := d.ensureFileNotes()
	if fn == nil {
		return
	}
	fn.SetFile(file)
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
			fn.SetTicket(ticketID, b.State, b.Annotations)
			d.refreshFileNotes()
			d.showSendRow()
		})
	}()
}

// sendForRound sends the round for the active file tab: the open note
// box saves first, a dirty canvas saves through the Designer's save
// path, then ReviseFile runs off the UI thread with the text, the
// saved file's text and a picture of the canvas with its marks.
func (d *Designer) sendForRound() {
	fn := d.activeFileNotes()
	if fn == nil || d.canvas == nil {
		return
	}
	if _, _, ok := linkTarget(d.canvas.Path); !ok {
		return
	}
	if !fn.IsReview() {
		return
	}
	if open, _ := fn.NoteOpen(); open {
		fn.CloseNote()
		fn.WaitSaves()
	}
	c := d.canvas
	path := c.Path
	if path == "" {
		return
	}
	if c.IsDirty() {
		if err := saveDoc(path, c.Doc(), d.registry); err != nil {
			d.statusChanged.Publish(notify.Note{Topic: "send", Kind: notify.Error, Text: "saving the file failed: " + err.Error()})
			return
		}
		c.MarkSaved()
		d.refreshCanvasDirtyTab(d.canvasTabs.Active())
	}
	_, _, textIn, _ := d.sendRow()
	text := ""
	if textIn != nil {
		text = textIn.Text()
	}
	source, err := os.ReadFile(path)
	if err != nil {
		d.statusChanged.Publish(notify.Note{Topic: "send", Kind: notify.Error, Text: "sending failed: " + err.Error()})
		return
	}
	picture := d.renderSendPicture(fn)
	ticketID := fn.TicketID()
	go func() {
		state, err := d.sendClientOrLive().ReviseFile(context.Background(), ticketID, text, string(source), picture)
		d.postUI(func() {
			if d.canvas != c || d.activeFileNotes() != fn || fn.TicketID() != ticketID {
				return
			}
			if err != nil {
				d.statusChanged.Publish(notify.Note{Topic: "send", Kind: notify.Error, Text: "sending failed: " + err.Error()})
				return
			}
			_ = state
			if textIn != nil {
				textIn.SetText("")
			}
			d.refreshFileLinkBar()
		})
	}()
}

// renderSendPicture renders the document as the canvas shows it, with
// the marks painted over it, on the CPU rasteriser in the active
// theme, scaled so the longer side is at most 1600 px, as a PNG. The
// overlay itself draws content and marks, so the picture is the
// canvas's own rendering of the overlay at the content size.
func (d *Designer) renderSendPicture(fn *cards.FileNotes) []byte {
	if d.canvas == nil || d.canvas.Overlay() == nil {
		return nil
	}
	ov := d.canvas.Overlay()
	cr := ov.ContentRect()
	if cr.W <= 0 || cr.H <= 0 {
		return nil
	}
	scale := 1.0
	if long := math.Max(float64(cr.W), float64(cr.H)); long > 1600 {
		scale = 1600 / long
	}
	pw, ph := int(math.Round(float64(cr.W)*scale)), int(math.Round(float64(cr.H)*scale))
	if pw < 1 {
		pw = 1
	}
	if ph < 1 {
		ph = 1
	}
	// Lay the overlay out at the content size, draw it onto a CPU
	// surface, then scale the image down if needed.
	saved := ov.Bounds()
	ov.Layout(render.Rect{X: 0, Y: 0, W: cr.W, H: cr.H})
	surf := canvas.NewCPUSurface(cr.W, cr.H)
	surf.FillRect(image.Rect(0, 0, cr.W, cr.H), theme.Active().Tokens.SurfaceDim)
	ov.Draw(surf)
	ov.Layout(saved)
	img := image.Image(surf.Image())
	if scale != 1.0 {
		scaled := image.NewRGBA(image.Rect(0, 0, pw, ph))
		xdraw.CatmullRom.Scale(scaled, scaled.Bounds(), img, img.Bounds(), xdraw.Over, nil)
		img = scaled
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil
	}
	return buf.Bytes()
}
