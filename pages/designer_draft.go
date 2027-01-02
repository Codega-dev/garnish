package pages

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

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
	reopening      bool
	lost           []string // what the last round changed of the person's edits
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
		if c, ok := widgets.CanvasIn(d.canvasTabs.Stack().PageAt(i)); ok {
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
	dt := &draftTab{id: id, repo: b.Repo, file: b.File, state: b.State, stored: b.Draft, want: b.Draft, before: b.DraftBefore, lost: b.DraftLost}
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
			dt.stored, dt.lost = want, nil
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
				dt.before, dt.lost = b.DraftBefore, b.DraftLost
				if err := d.replaceDraft(c, dt, b.Draft); err != nil {
					d.draftFailed("Could not show the new draft", err)
				} else if len(dt.lost) > 0 { // in full here, the bar has little room
					d.statusChanged.Publish(notify.Note{Topic: "draft", Kind: notify.Warning, Text: overrode(dt.lost)})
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

// reopenDraft takes the design back to review, where the draft can be edited. No model
// runs.
func (d *Designer) reopenDraft() {
	c := d.canvas
	dt := d.draftOf(c)
	if dt == nil || dt.reopening || !reopens(dt.state) {
		return
	}
	dt.reopening = true
	d.showDraftBar(c, dt)
	go func() {
		err := d.sendClientOrLive().ReopenDraft(context.Background(), dt.id)
		d.postUI(func() {
			dt.reopening = false
			if err != nil {
				d.draftFailed("The draft is not open for editing", err)
				d.showDraftBar(c, dt)
				return
			}
			d.lookupDraft(c, dt)
		})
	}()
}

// reopens reports whether a draft in state can be taken back to review without a round.
func reopens(state string) bool { return state == "handoff" || state == "needs_human" }

func (d *Designer) showDraftBar(c *widgets.Canvas, dt *draftTab) {
	if d.canvas != c {
		return
	}
	d.showLinkWidget("designer-link-undo", dt.before != "" && dt.state == "review" && !dt.saving)
	d.showLinkWidget("designer-link-reopen", reopens(dt.state) && !dt.reopening)
	text := ""
	switch {
	case dt.stopping:
		text = "Stopping…"
	case dt.reopening:
		text = "Opening it for editing…"
	case dt.state == "designing":
		d.showLinkBar("The model is working on it", "Stop", func() { d.stopRound(c, dt) })
		return
	case dt.state == "needs_human":
		text = "The round failed, its design says why"
	case dt.state == "handoff":
		text = "Approved, to look at only"
	case dt.state != "review":
		text = strings.ToUpper(dt.state[:min(1, len(dt.state))]) + dt.state[min(1, len(dt.state)):] + ", to look at only"
	case dt.saving:
		text = "Saving…"
	case dt.failed != "":
		text = "Not saved"
	case d.tabUnsaved(c):
		text = "Edited, not saved"
	case len(dt.lost) > 0:
		text = overrode(dt.lost)
	default:
		text = "Saved"
	}
	d.showLinkBar(text, "Open design", func() { d.OpenDesignTab(dt.id, nil) })
}

func overrode(lines []string) string { return "The round overrode " + lostNames(lines) }

// lostNames says in words which widgets the lines are about. The design's comments have
// the lines themselves.
func lostNames(lines []string) string {
	var names []string
	for _, l := range lines {
		_, l, _ = strings.Cut(l, ": ") // "gone: " or "back: "
		if _, child, ok := strings.Cut(l, ".AddChild("); ok {
			l = child
		}
		name := l
		if end := strings.IndexFunc(l, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' }); end >= 0 {
			name = l[:end]
		}
		name = strings.TrimSpace(strings.ReplaceAll(name, "_", " "))
		if name != "" && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	switch n := len(names); {
	case n == 0:
		return "the page"
	case n > 3:
		return strings.Join(names[:3], ", ") + " and " + strconv.Itoa(n-3) + " more"
	case n > 1:
		return strings.Join(names[:n-1], ", ") + " and " + names[n-1]
	}
	return names[0]
}

// refreshParts shows the choice of what the canvas shows, for a page with dialogs.
func (d *Designer) refreshParts() {
	choice, _ := core.FindByID(d, "designer-parts-choice").(*inputs.ComboBox)
	if choice == nil {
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
	d.showLinkWidget("designer-parts-choice", len(parts) > 0)
	d.showLinkRow()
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
