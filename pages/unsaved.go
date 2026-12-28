package pages

import (
	"errors"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"example.com/garnish/app/notify"
	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
)

// This file owns the unsaved-changes framework: the dirty aggregate behind
// every close guard (window close, canvas-tab close, editor-tab close) and
// the Save / Discard / Cancel confirm dialogs those guards show. Dirty
// state itself stays where it lives — Canvas.IsDirty for canvases,
// Editor.IsDirty for file editors, whose own tab prompt is package
// docpage's — this only aggregates and prompts.

// maxUnsavedListed caps how many dirty names a confirm dialog spells out
// before rolling the rest into an "and N more" tail.
const maxUnsavedListed = 5

// HasUnsavedChanges reports whether any open canvas tab differs from its
// last saved baseline, or a folder's variants do (variantsUnsaved).
func (d *Designer) HasUnsavedChanges() bool {
	if d.tabs != nil && len(unsavedVariants) > 0 {
		return true
	}
	if d.canvasTabs == nil {
		return false
	}
	stack := d.canvasTabs.Stack()
	for i := 0; i < stack.Count(); i++ {
		if c, _ := stack.PageAt(i).(*widgets.Canvas); c != nil && c.IsDirty() {
			return true
		}
	}
	return false
}

// variantsUnsaved reports whether the variants of c's folder, which its tabs share, are
// others than in their file. On the desktop a change of one marks the tab in front
// instead, and every save writes all.
func (d *Designer) variantsUnsaved(c *widgets.Canvas) bool {
	return d.tabs != nil && slices.Contains(unsavedVariants, folderOf(c))
}

// tabUnsaved reports whether a save of c would write something new.
func (d *Designer) tabUnsaved(c *widgets.Canvas) bool { return c.IsDirty() || d.variantsUnsaved(c) }

// closeLoses reports whether edits go with c's tab: its own, or those of its folder's
// variants when no other tab shows that folder.
func (d *Designer) closeLoses(c *widgets.Canvas) bool {
	last := d.variantsUnsaved(c)
	d.eachCanvas(func(_ int, other *widgets.Canvas) { last = last && (other == c || folderOf(other) != folderOf(c)) })
	return c.IsDirty() || last
}

// folderOf is the folder that c's variants are in, "" for a page without a file.
func folderOf(c *widgets.Canvas) string {
	if c.Path == "" {
		return ""
	}
	return filepath.Dir(c.Path)
}

// DirtyCanvasLabels returns the tab labels of every dirty canvas tab, in
// tab order, and then the folders with unsaved variants. Empty when
// everything is saved.
func (d *Designer) DirtyCanvasLabels() []string {
	var out []string
	if d.canvasTabs == nil {
		return out
	}
	stack := d.canvasTabs.Stack()
	for i := 0; i < stack.Count(); i++ {
		if c, _ := stack.PageAt(i).(*widgets.Canvas); c != nil && c.IsDirty() {
			out = append(out, canvasTabLabel(c.Path))
		}
	}
	if d.tabs != nil {
		for _, dir := range unsavedVariants {
			label := "variants"
			if dir != "" {
				label += " of " + d.shownPath(dir)
			}
			out = append(out, label)
		}
	}
	return out
}

// saveCanvasAt writes the canvas tab at idx to disk (assigning the
// untitled name first when needed) and clears its dirty bit. It is the
// single-tab commit step behind the tab-close Save action.
func (d *Designer) saveCanvasAt(idx int) error {
	if d.canvasTabs == nil {
		return errors.New("no canvas tabs")
	}
	c, _ := d.canvasTabs.Stack().PageAt(idx).(*widgets.Canvas)
	if c == nil {
		return errors.New("no canvas at tab")
	}
	path, err := d.nameCanvas(c, idx)
	if err == nil {
		err = d.writeCanvas(c, path)
	}
	if err != nil {
		return err
	}
	c.MarkSaved()
	d.refreshDirtyTabs()
	return nil
}

// HasUnsavedChanges reports whether the designer, the file editors or the Wiki
// hold edits that closing the window would discard. It is the single predicate
// the window-close intercept consults.
func (s *MainPage) HasUnsavedChanges() bool {
	return s.unsavedOutsideWiki() || s.wikiPage != nil && s.wikiPage.page.HasUnsavedChanges()
}

// unsavedOutsideWiki is HasUnsavedChanges without the Wiki, which asks about its
// own drafts and comments (leaveWiki).
func (s *MainPage) unsavedOutsideWiki() bool {
	if s.designer != nil && s.designer.HasUnsavedChanges() {
		return true
	}
	if s.filesPage != nil && s.filesPage.docs.HasUnsavedChanges() {
		return true
	}
	return false
}

// UnsavedSummary lists, the Wiki's pages aside, what the close prompt would discard: dirty canvas
// tab labels first, then dirty editor paths, capped with an "and N more"
// tail so the dialog stays a readable size.
func (s *MainPage) UnsavedSummary() []string {
	var out []string
	if s.designer != nil {
		out = append(out, s.designer.DirtyCanvasLabels()...)
	}
	if s.filesPage != nil {
		out = append(out, s.filesPage.docs.DirtyEditorPaths()...)
	}
	if len(out) > maxUnsavedListed {
		out = append(out[:maxUnsavedListed], "...")
	}
	return out
}

// summarizeUnsaved renders the dialog body line for names: up to
// maxUnsavedListed entries, comma-separated.
func summarizeUnsaved(names []string) string {
	if len(names) > maxUnsavedListed {
		return strings.Join(names[:maxUnsavedListed], ", ") +
			" and " + strconv.Itoa(len(names)-maxUnsavedListed) + " more"
	}
	return strings.Join(names, ", ")
}

// SaveAllForClose writes every dirty canvas tab and file editor. It is the
// window-close Save action: same fan-out as the file.saveAll command, minus
// the status line (the dialog body carries the outcome instead).
func (s *MainPage) SaveAllForClose() (saved int, failures []string, editorFail int) {
	if s.designer != nil {
		saved, failures = s.designer.SaveAllCanvases()
	}
	if s.filesPage != nil {
		editorOK, editorErr := s.filesPage.docs.SaveAll()
		saved += editorOK
		editorFail = editorErr
	}
	return saved, failures, editorFail
}

// ConfirmUnsavedClose shows the window-close prompt: Save and close writes
// everything then exits via onExit, Discard exits without writing, Cancel
// keeps the app open. Editor saves to a server are answered later, so the
// dialog waits for that and exits then; a failed save leaves the dialog open
// with the failure spelled out, and so does an edit made meanwhile. The Wiki's question follows, in its own page.
func (s *MainPage) ConfirmUnsavedClose(onExit func()) {
	exit := onExit
	onExit = func() { s.leaveWiki(exit) }
	if !s.unsavedOutsideWiki() {
		onExit()
		return
	}
	s.unsavedCloseRound++
	s.unsavedCloseOnExit = onExit
	dlg, _ := core.FindByID(s, "unsaved-close-confirm").(*dialogs.Dialog)
	body, _ := core.FindByID(s, "unsaved-close-confirm-body").(*inputs.Label)
	if body != nil {
		body.SetText("You have unsaved changes in " + summarizeUnsaved(s.UnsavedSummary()) + ". Save before closing?")
	}
	if dlg != nil {
		dlg.Show(pickerBounds(s))
	}
}

// unsavedCloseCancel closes the declared unsaved-close confirm, clearing
// the pending exit.
func (s *MainPage) unsavedCloseCancel() {
	s.unsavedCloseOnExit = nil
	if dlg, _ := core.FindByID(s, "unsaved-close-confirm").(*dialogs.Dialog); dlg != nil {
		dlg.Close()
	}
}

// unsavedCloseDiscard closes the declared unsaved-close confirm and exits
// without writing.
func (s *MainPage) unsavedCloseDiscard() {
	onExit := s.unsavedCloseOnExit
	s.unsavedCloseOnExit = nil
	if dlg, _ := core.FindByID(s, "unsaved-close-confirm").(*dialogs.Dialog); dlg != nil {
		dlg.Close()
	}
	if onExit != nil {
		onExit()
	}
}

// unsavedCloseSave runs the save path of the declared unsaved-close confirm.
// The answers of a server come later. They count only while the question they
// were given for is still open: the dialog is reused, so another may have
// taken its place.
func (s *MainPage) unsavedCloseSave() {
	dlg, _ := core.FindByID(s, "unsaved-close-confirm").(*dialogs.Dialog)
	body, _ := core.FindByID(s, "unsaved-close-confirm-body").(*inputs.Label)
	if dlg == nil || body == nil {
		return
	}
	round := s.unsavedCloseRound
	saved, failures, editorFail := s.SaveAllForClose()
	ended := func() {
		switch {
		case !dlg.IsOpen() || round != s.unsavedCloseRound: // the person chose something else meanwhile
		case !s.unsavedOutsideWiki():
			s.unsavedCloseExit()
		case len(failures) == 0 && editorFail == 0:
			body.SetText("These are still not saved: " + summarizeUnsaved(s.UnsavedSummary()) + ". Save before closing?")
		default:
			body.SetText("Could not save everything: " +
				formatSaveAllRollup(saved, failures, editorFail) +
				". Close anyway with Discard, or Cancel and fix it.")
		}
	}
	if s.filesPage == nil {
		ended()
		return
	}
	body.SetText("Saving " + summarizeUnsaved(s.UnsavedSummary()) + "…")
	s.filesPage.docs.WhenSaved(ended)
}

// unsavedCloseExit closes the declared unsaved-close confirm and runs the
// pending exit.
func (s *MainPage) unsavedCloseExit() {
	onExit := s.unsavedCloseOnExit
	s.unsavedCloseOnExit = nil
	if dlg, _ := core.FindByID(s, "unsaved-close-confirm").(*dialogs.Dialog); dlg != nil {
		dlg.Close()
	}
	if onExit != nil {
		onExit()
	}
}

// confirmCloseCanvasTab prompts for the dirty canvas tab c: Save writes the tab
// then closes it, Discard closes without writing, Cancel keeps the tab. Other tabs
// may close while it asks, so it looks for c's place when the answer comes.
func (d *Designer) confirmCloseCanvasTab(c *widgets.Canvas) {
	d.canvasClosing = c
	if body, _ := core.FindByID(d, "canvas-close-confirm-body").(*inputs.Label); body != nil {
		body.SetText("\"" + canvasTabLabel(c.Path) + "\" has unsaved changes. Save before closing?")
	}
	if dlg, _ := core.FindByID(d, "canvas-close-confirm").(*dialogs.Dialog); dlg != nil {
		dlg.Show(pickerBounds(d))
	}
}

// canvasCloseCancel closes the declared canvas-close confirm, clearing the
// pending tab.
func (d *Designer) canvasCloseCancel() {
	d.canvasClosing = nil
	if dlg, _ := core.FindByID(d, "canvas-close-confirm").(*dialogs.Dialog); dlg != nil {
		dlg.Close()
	}
}

// canvasCloseDiscard closes the declared canvas-close confirm and drops the
// pending tab without writing.
func (d *Designer) canvasCloseDiscard() {
	c := d.canvasClosing
	d.canvasCloseCancel()
	if c == nil {
		return
	}
	if d.variantsUnsaved(c) && d.closeLoses(c) {
		dropVariants(folderOf(c))
	}
	d.removeCanvas(c)
}

// canvasCloseSave writes the pending tab and closes it, or leaves the
// confirm open with the failure spelled out.
func (d *Designer) canvasCloseSave() {
	c := d.canvasClosing
	if c == nil {
		return
	}
	if err := d.saveCanvasAt(d.canvasIndex(c)); err != nil {
		if body, _ := core.FindByID(d, "canvas-close-confirm-body").(*inputs.Label); body != nil {
			body.SetText("Save failed: " + err.Error())
		}
		topic := "save"
		if c.Path != "" {
			topic = "save:" + c.Path
		}
		d.statusChanged.Publish(notify.Note{Topic: topic, Kind: notify.Error, Text: "Save failed: " + err.Error()})
		return
	}
	d.canvasCloseCancel()
	d.removeCanvas(c)
}
