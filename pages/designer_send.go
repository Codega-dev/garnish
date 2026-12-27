package pages

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"math"
	"os"
	"strconv"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/designs"
	"example.com/garnish/app/models"
	"example.com/garnish/app/notify"
	"example.com/garnish/app/pagedesign"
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
	if d.fileNotesUnsub == nil {
		d.fileNotesUnsub = map[int]func(){}
	}
	d.fileNotesUnsub[idx] = fn.SubscribeNotesChanged(func() {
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

// sendForRound sends the round for the active file tab. Everything
// runs off the UI thread and lands through postUI, with stale results
// (another tab active, another design) dropped, as the design cards do:
// an open note box closes by the close rule first and the save is waited
// on off the UI thread; a dirty canvas is saved off the UI thread
// through the same saveDoc the Designer's save path uses; the picture is
// rendered off the UI thread from a fresh materialisation; then
// ReviseFile runs with the text, the saved file's text and the picture.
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
	c := d.canvas
	path := c.Path
	if path == "" {
		return
	}
	_, _, textIn, _ := d.sendRow()
	text := ""
	if textIn != nil {
		text = textIn.Text()
	}
	ticketID := fn.TicketID()
	dirty := c.IsDirty()
	doc := c.Doc()
	registry := c.Registry()
	var saveDone <-chan struct{}
	if open, _ := fn.NoteOpen(); open {
		saveDone = fn.CloseNoteSave()
	}
	go func() {
		if saveDone != nil {
			<-saveDone
		}
		if d.canvas != c || d.activeFileNotes() != fn || fn.TicketID() != ticketID {
			return
		}
		if dirty {
			if err := saveDoc(path, doc, registry); err != nil {
				d.postUI(func() {
					if d.canvas != c || d.activeFileNotes() != fn || fn.TicketID() != ticketID {
						return
					}
					d.statusChanged.Publish(notify.Note{Topic: "send", Kind: notify.Error, Text: "saving the file failed: " + err.Error()})
				})
				return
			}
			d.postUI(func() {
				if d.canvas != c {
					return
				}
				c.MarkSaved()
				d.refreshCanvasDirtyTab(d.canvasTabs.Active())
			})
		}
		source, err := os.ReadFile(path)
		if err != nil {
			d.postUI(func() {
				if d.canvas != c || d.activeFileNotes() != fn || fn.TicketID() != ticketID {
					return
				}
				d.statusChanged.Publish(notify.Note{Topic: "send", Kind: notify.Error, Text: "sending failed: " + err.Error()})
			})
			return
		}
		picture := renderSendPicture(doc, registry, fn)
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
			// The round is running: the overlay paints ReadOnly at
			// once, marks still painted, until the lookup reports
			// review again and the bundle is reloaded.
			if fn != nil {
				fn.SetDesign(ticketID, "designing")
			}
			d.hideSendRow()
			d.refreshFileLinkBar()
		})
	}()
}

// renderSendPicture renders the document as the canvas shows it, with
// the marks painted over it, on the CPU rasteriser in the active
// theme, scaled so the longer side is at most 1600 px, as a PNG. It
// runs off the UI thread on a fresh materialisation of the document
// (the thumbnail path: cards.Materialize, PreviewTree, natural-height
// pinning, then a fresh DrawOverlay holding the root and the marks),
// never on the live widget tree and never a subprocess or a screen
// grab. The marks are the overlay's normalised strokes, so they land
// on the same place of the document at the picture's size.
func renderSendPicture(doc *models.Document, registry *catalog.Registry, fn *cards.FileNotes) []byte {
	if doc == nil || registry == nil {
		return nil
	}
	root := cards.Materialize(registry, doc)
	if root == nil {
		return nil
	}
	core.PreviewTree(root)
	const pw = pagedesign.PageViewportW
	pagedesign.PinNaturalHeights(root, pw)
	ph := root.Measure(render.Constraints{MaxW: pw}).H
	if ph > pagedesign.PageMaxH {
		ph = pagedesign.PageMaxH
	}
	if ph < 1 {
		ph = 1
	}
	ov := inputs.NewDrawOverlay("send-picture-overlay")
	ov.SetVariant(inputs.DrawOverlayReadOnly)
	ov.SetContent(root)
	if fn != nil && fn.Overlay() != nil {
		ov.SetStrokes(fn.Overlay().Strokes())
	}
	ov.Layout(render.Rect{X: 0, Y: 0, W: pw, H: ph})
	surf := canvas.NewCPUSurface(pw, ph)
	surf.FillRect(image.Rect(0, 0, pw, ph), theme.Active().Tokens.SurfaceDim)
	ov.Draw(surf)
	img := image.Image(surf.Image())
	if long := math.Max(float64(pw), float64(ph)); long > 1600 {
		scale := 1600 / long
		scaled := image.NewRGBA(image.Rect(0, 0, int(math.Round(float64(pw)*scale)), int(math.Round(float64(ph)*scale))))
		xdraw.CatmullRom.Scale(scaled, scaled.Bounds(), img, img.Bounds(), xdraw.Over, nil)
		img = scaled
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil
	}
	return buf.Bytes()
}
