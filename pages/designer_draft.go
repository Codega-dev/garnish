package pages

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"example.com/garnish/app/designs"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/app/models/variantio"
	"example.com/garnish/app/notify"
	"example.com/garnish/app/samplerows"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// A design's draft on the canvas. The person edits it and leaves notes, Save stores it
// with the design, and Send for a round has the model go on from there.
//
// **invariant:** a draft's tab edits a copy in a temporary folder, never the page of the
// project: that one changes when the design is approved and built.

// draftTab is a draft that a tab shows.
type draftTab struct {
	id, repo, file string
	state          string // of the design; only in review can it be edited
	stored         string // the draft as the server has it
	want           string // and as it was last saved here
	before         string // what Undo round brings back, "" for nothing
	saving         bool
	failed         string // why the last save did not reach the server
	sendNext       bool   // a round is to start once the save is through
	sent           string // what the round was asked, which a stop gives back
	stopping       bool
}

func (d *Designer) draftOf(c *widgets.Canvas) *draftTab {
	if c == nil {
		return nil
	}
	return d.drafts[c.Path]
}

func (d *Designer) draftFailed(what string, err error) {
	d.statusChanged.Publish(notify.Note{Topic: "draft", Kind: notify.Error, Text: what + ": " + err.Error()})
}

// openDraft opens the draft of the design with id, or its tab when it has one.
func (d *Designer) openDraft(id string) {
	for i := 0; i < d.canvasTabs.Stack().Count(); i++ {
		if c, ok := d.canvasTabs.Stack().PageAt(i).(*widgets.Canvas); ok {
			if dt := d.draftOf(c); dt != nil && dt.id == id {
				d.canvasTabs.Select(i)
				d.raise()
				return
			}
		}
	}
	go func() {
		b, err := d.sendClientOrLive().Bundle(context.Background(), id)
		d.postUI(func() {
			if err == nil && b.Draft == "" {
				err = errors.New("nothing was drawn yet")
			}
			if err == nil {
				err = d.showDraft(id, b)
			}
			if err != nil {
				d.draftFailed("Could not open the draft", err)
			}
		})
	}()
}

func (d *Designer) showDraft(id string, b designs.Bundle) error {
	path, err := draftCopy(b)
	if err != nil {
		return err
	}
	if d.drafts == nil {
		d.drafts = map[string]*draftTab{}
	}
	dt := &draftTab{id: id, repo: b.Repo, file: b.File, state: b.State, stored: b.Draft, want: b.Draft, before: b.DraftBefore}
	d.drafts[path] = dt
	d.OpenCanvasTab(path)
	if d.canvas == nil || d.canvas.Path != path { // it said why
		delete(d.drafts, path)
		return errors.Join(errors.New("the draft does not open"), os.RemoveAll(draftRoot(path, b.File)))
	}
	d.canvasTabs.SetTabLabel(d.canvasIndex(d.canvas), canvasTabLabel(path)+" (draft)")
	d.canvas.SetSamples(draftSamples(b.DraftSamples))
	return nil
}

func draftSamples(raw json.RawMessage) samplerows.Rows {
	rows, _ := samplerows.Parse(raw) // a page without samples is still the page
	return rows
}

// draftCopy writes the draft into a folder of its own, below the same folders as in its
// project, with the variants that the project's page has.
func draftCopy(b designs.Bundle) (string, error) {
	file := filepath.FromSlash(b.File)
	if !filepath.IsLocal(file) || !hasGoExt(file) {
		return "", errors.New("the design names no glimmer file")
	}
	root, err := os.MkdirTemp("", "garnish-draft-")
	if err != nil {
		return "", err
	}
	path := filepath.Join(root, file)
	err = os.MkdirAll(filepath.Dir(path), 0o755)
	if err == nil {
		err = os.WriteFile(path, []byte(b.Draft), 0o644)
	}
	if dir := gql.ProjectDir(); err == nil && dir != "" {
		if v, none := os.ReadFile(filepath.Join(dir, filepath.Dir(file), variantio.FileName)); none == nil {
			err = os.WriteFile(filepath.Join(filepath.Dir(path), variantio.FileName), v, 0o644)
		}
	}
	if err != nil {
		return "", errors.Join(err, os.RemoveAll(root))
	}
	return path, nil
}

// draftRoot is the folder that draftCopy made for path.
func draftRoot(path, file string) string {
	return strings.TrimSuffix(path, string(filepath.Separator)+filepath.FromSlash(file))
}

// draftClosed ends c's draft when it has one. What was saved goes on to the server.
func (d *Designer) draftClosed(c *widgets.Canvas) {
	if dt := d.draftOf(c); dt != nil {
		delete(d.drafts, c.Path)
		_ = os.RemoveAll(draftRoot(c.Path, dt.file))
	}
}

// saveDraft is Save for a draft: into the copy at once and from there to the server.
func (d *Designer) saveDraft(c *widgets.Canvas, dt *draftTab) error {
	if dt.state != "review" {
		return errors.New("the draft can only be changed while its design is in review")
	}
	if d.variantsUnsaved(c) {
		return errors.New("a draft does not keep changes to variants: make them in the page's own file")
	}
	src, err := gowrite.Build(c.Path, c.Doc(), d.registry, gowrite.PackageNameFor(c.Path))
	if err != nil {
		return err
	}
	if err := os.WriteFile(c.Path, src, 0o644); err != nil {
		return err
	}
	dt.want = string(src)
	d.storeDraft(c, dt)
	return nil
}

// storeDraft sends what was last saved, one save at a time, and then starts the round that
// waits for it.
func (d *Designer) storeDraft(c *widgets.Canvas, dt *draftTab) {
	if dt.saving {
		return
	}
	if dt.want == dt.stored {
		d.showDraftBar(c, dt)
		if dt.sendNext {
			d.startRound(c, dt)
		}
		return
	}
	dt.saving, dt.failed = true, ""
	d.showDraftBar(c, dt)
	from, want := dt.stored, dt.want
	go func() {
		err := d.sendClientOrLive().SaveDraft(context.Background(), dt.id, from, want)
		d.postUI(func() {
			dt.saving = false
			if err != nil {
				dt.failed, dt.sendNext = err.Error(), false
				d.draftFailed("The draft is not saved", err)
				d.showDraftBar(c, dt)
				return
			}
			dt.stored = want
			d.storeDraft(c, dt)
		})
	}()
}

// sendDraft starts a round on the draft as it was just saved.
func (d *Designer) sendDraft(c *widgets.Canvas, dt *draftTab) {
	dt.sendNext = true
	d.storeDraft(c, dt)
}

func (d *Designer) startRound(c *widgets.Canvas, dt *draftTab) {
	dt.sendNext = false
	_, _, textIn, _ := d.sendRow()
	text := ""
	if textIn != nil {
		text = textIn.Text()
	}
	dt.sent = text
	d.setDraftState(c, dt, "designing") // nothing is edited that the round would not see
	go func() {
		_, err := d.sendClientOrLive().Revise(context.Background(), dt.id, text, "")
		d.postUI(func() {
			if err != nil {
				d.draftFailed("The round did not start", err)
				d.setDraftState(c, dt, "review")
				return
			}
			if textIn != nil {
				textIn.SetText("")
			}
		})
	}()
}

// stopRound gives the draft back without the model's answer. The design's state says when
// that is done.
func (d *Designer) stopRound(c *widgets.Canvas, dt *draftTab) {
	if dt.stopping {
		return
	}
	dt.stopping = true
	d.showDraftBar(c, dt)
	go func() {
		err := d.sendClientOrLive().StopDraft(context.Background(), dt.id)
		d.postUI(func() {
			if err != nil {
				dt.stopping = false
				d.draftFailed("The round did not stop", err)
				d.showDraftBar(c, dt)
			}
		})
	}()
}

// setDraftState takes note of the design's state, locks the canvas in all but review and
// shows both.
func (d *Designer) setDraftState(c *widgets.Canvas, dt *draftTab, state string) {
	dt.state = state
	c.SetLocked(state != "review")
	if d.canvas != c {
		return
	}
	d.linkState = ""
	if state == "designing" || state == "building" {
		d.linkState, d.linkPath, d.linkNextPoll = state, c.Path, time.Now().Add(linkPollEvery)
	}
	d.setFileNotesDesign(designs.FileDesign{ID: dt.id, State: state}, dt.file)
	d.showDraftBar(c, dt)
}

// refreshDraft shows the draft of the tab in front and asks for its design's state.
func (d *Designer) refreshDraft(c *widgets.Canvas, dt *draftTab) {
	d.setDraftState(c, dt, dt.state)
	d.lookupDraft(c, dt)
}

// lookupDraft asks for the design's state, and for the draft when a round has ended.
func (d *Designer) lookupDraft(c *widgets.Canvas, dt *draftTab) {
	was := dt.state
	go func() {
		des, err := d.linkClientOrLive().ByID(context.Background(), dt.id)
		var b designs.Bundle
		ended := err == nil && des.State == "review" && was != "review"
		if ended {
			b, err = d.sendClientOrLive().Bundle(context.Background(), dt.id)
		}
		d.postUI(func() {
			if err != nil || d.draftOf(c) != dt || dt.state != was || des.State == was {
				return // the next look will do, or something happened since
			}
			if ended {
				dt.before = b.DraftBefore
				if err := d.replaceDraft(c, dt, b.Draft); err != nil {
					d.draftFailed("Could not show the new draft", err)
				}
				dt.stored = b.Draft
				if _, _, textIn, _ := d.sendRow(); dt.stopping && textIn != nil && textIn.Text() == "" {
					textIn.SetText(dt.sent)
				}
				dt.stopping = false
				c.SetSamples(draftSamples(b.DraftSamples))
			}
			d.setDraftState(c, dt, des.State)
		})
	}()
}

// replaceDraft shows src in c's tab instead of what is there.
func (d *Designer) replaceDraft(c *widgets.Canvas, dt *draftTab, src string) error {
	if err := os.WriteFile(c.Path, []byte(src), 0o644); err != nil {
		return err
	}
	doc, variants, err := d.readPage(c.Path)
	if err != nil {
		return err
	}
	dt.want = src
	c.Reload(doc)
	if d.tabs != nil {
		d.tabs.opened(c, variants)
	}
	d.refreshCanvasDirtyTab(d.canvasIndex(c))
	return nil
}

// undoRound brings back the draft as the last round found it. A second time it brings back
// what the first one took away.
func (d *Designer) undoRound() {
	c := d.canvas
	dt := d.draftOf(c)
	if dt == nil || dt.before == "" || dt.state != "review" || dt.saving {
		return
	}
	if c.IsDirty() {
		if err := d.saveCanvasAt(d.canvasIndex(c)); err != nil {
			d.draftFailed("The draft is not saved", err)
			return
		}
		if dt.saving { // its answer would be about the draft that goes now
			d.draftFailed("Undo round", errors.New("your edits are being saved, try again in a moment"))
			return
		}
	}
	back := dt.want
	if err := d.replaceDraft(c, dt, dt.before); err != nil {
		d.draftFailed("Could not undo the round", err)
		return
	}
	dt.before = back
	d.storeDraft(c, dt)
}

func (d *Designer) showDraftBar(c *widgets.Canvas, dt *draftTab) {
	if d.canvas != c {
		return
	}
	text := "Draft of " + dt.file + " · "
	switch {
	case dt.stopping:
		text += "stopping…"
	case dt.state == "designing":
		d.showLinkBar(text+"the model is working on it", "Stop", func() { d.stopRound(c, dt) })
		d.showUndoRound(false)
		return
	case dt.state == "needs_human":
		text += "the round failed, its design says why"
	case dt.state != "review":
		text += dt.state + ", to look at only"
	case dt.saving:
		text += "saving…"
	case dt.failed != "":
		text += "not saved"
	case d.tabUnsaved(c):
		text += "edited, not saved"
	default:
		text += "saved"
	}
	d.showLinkBar(text, "Open design", func() { d.OpenDesignTab(dt.id, nil) })
	d.showUndoRound(dt.before != "" && dt.state == "review" && !dt.saving)
}

func (d *Designer) showUndoRound(v bool) {
	if btn, ok := core.FindByID(d, "designer-link-undo").(*inputs.Button); ok && btn.IsVisible() != v {
		btn.SetVisible(v)
	}
}

// refreshParts shows the row above the send row: what the canvas shows of a page with
// dialogs, and the tools to draw notes with while the file can be sent.
func (d *Designer) refreshParts() {
	row, _ := core.FindByID(d, "designer-parts").(*inputs.Container)
	choice, _ := core.FindByID(d, "designer-parts-choice").(*inputs.ComboBox)
	if row == nil || choice == nil {
		return
	}
	var parts []widgets.Part
	if d.canvas != nil && d.ActiveDesign() == nil {
		parts = d.canvas.Parts()
	}
	names, shown := make([]string, len(parts)), 0
	for i, p := range parts {
		names[i] = p.Name
		if p.ID == d.canvas.ShownPart() {
			shown = i
		}
	}
	if key := strings.Join(names, "\n"); key != d.partNames {
		d.partNames = key
		choice.SetOptions(names)
	}
	if len(parts) > 0 && choice.Selected != shown {
		choice.Selected = shown
		choice.SetValue(names[shown])
	}
	label := core.FindByID(row, "designer-parts-label")
	_, tools, _, _ := d.sendRow()
	show := func(w core.Widget, v bool) {
		if w != nil && w.Base().IsVisible() != v {
			w.Base().SetVisible(v)
		}
	}
	show(label, len(parts) > 0)
	show(choice, len(parts) > 0)
	if tools != nil {
		show(tools, d.sendShown)
	}
	show(row, len(parts) > 0 || d.sendShown)
}

func (d *Designer) partPicked(i int) {
	if d.canvas == nil {
		return
	}
	if parts := d.canvas.Parts(); i >= 0 && i < len(parts) && parts[i].ID != d.canvas.ShownPart() {
		d.canvas.ShowPart(parts[i].ID)
		d.refreshParts()
	}
}
