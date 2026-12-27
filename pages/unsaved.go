package pages

import (
	"errors"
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
// last saved baseline.
func (d *Designer) HasUnsavedChanges() bool {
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

// DirtyCanvasLabels returns the tab labels of every dirty canvas tab, in
// tab order. Empty when everything is saved.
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
	path := c.Path
	if path == "" {
		path = "untitled" + docExt
		c.Path = path
		d.canvasTabs.SetTabLabel(idx, canvasTabLabel(path))
	}
	if err := saveDoc(path, c.Doc(), d.registry); err != nil {
		return err
	}
	c.MarkSaved()
	d.refreshCanvasDirtyTab(idx)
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
// keeps the app open. Async editor saves (remote backends) complete after
// OnSave returns, so when anything is still dirty the dialog waits for the
// dirty bits to clear and exits then; a failed save leaves the dialog open
// with the failure spelled out. The Wiki's question follows, in its own page.
func (s *MainPage) ConfirmUnsavedClose(onExit func()) {
	exit := onExit
	onExit = func() { s.leaveWiki(exit) }
	if !s.unsavedOutsideWiki() {
		onExit()
		return
	}
	s.unsavedCloseUnsubAll()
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

// unsavedCloseUnsubAll drops the dirty-editor subscriptions the save path
// of the unsaved-close confirm installed, and clears them.
func (s *MainPage) unsavedCloseUnsubAll() {
	for _, unsub := range s.unsavedCloseUnsubs {
		unsub()
	}
	s.unsavedCloseUnsubs = nil
}

// unsavedCloseCancel closes the declared unsaved-close confirm, clearing
// the pending exit and dirty subscriptions.
func (s *MainPage) unsavedCloseCancel() {
	s.unsavedCloseOnExit = nil
	s.unsavedCloseUnsubAll()
	if dlg, _ := core.FindByID(s, "unsaved-close-confirm").(*dialogs.Dialog); dlg != nil {
		dlg.Close()
	}
}

// unsavedCloseDiscard closes the declared unsaved-close confirm and exits
// without writing.
func (s *MainPage) unsavedCloseDiscard() {
	onExit := s.unsavedCloseOnExit
	s.unsavedCloseOnExit = nil
	s.unsavedCloseUnsubAll()
	if dlg, _ := core.FindByID(s, "unsaved-close-confirm").(*dialogs.Dialog); dlg != nil {
		dlg.Close()
	}
	if onExit != nil {
		onExit()
	}
}

// unsavedCloseSave runs the save path of the declared unsaved-close confirm.
func (s *MainPage) unsavedCloseSave() {
	body, _ := core.FindByID(s, "unsaved-close-confirm-body").(*inputs.Label)
	saved, failures, editorFail := s.SaveAllForClose()
	_ = saved
	if !s.unsavedOutsideWiki() {
		s.unsavedCloseUnsubAll()
		s.unsavedCloseExit()
		return
	}
	if len(failures) > 0 || editorFail > 0 {
		if body != nil {
			body.SetText("Could not save everything: " +
				formatSaveAllRollup(saved, failures, editorFail) +
				". Close anyway with Discard, or Cancel and fix it.")
		}
		return
	}
	s.unsavedCloseWaitForClean(body)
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

// unsavedCloseWaitForClean waits for async editor saves to finish: when
// anything is still dirty it watches the dirty editors and exits once all
// are clean.
func (s *MainPage) unsavedCloseWaitForClean(body *inputs.Label) {
	if body != nil {
		body.SetText("Saving " + summarizeUnsaved(s.UnsavedSummary()) + "…")
	}
	if s.filesPage == nil {
		return
	}
	for _, path := range s.filesPage.docs.DirtyEditorPaths() {
		ed := s.filesPage.docs.EditorAt(path)
		s.unsavedCloseUnsubs = append(s.unsavedCloseUnsubs, ed.SubscribeDirtyChanged(func(bool) {
			if !s.unsavedOutsideWiki() {
				s.unsavedCloseUnsubAll()
				s.unsavedCloseExit()
			} else if body != nil {
				body.SetText("Saving " + summarizeUnsaved(s.UnsavedSummary()) + "…")
			}
		}))
	}
}

// confirmCloseCanvasTab prompts for a dirty canvas tab: Save writes the tab
// then closes it, Discard closes without writing, Cancel keeps the tab.
func (d *Designer) confirmCloseCanvasTab(idx int, label string) {
	d.canvasCloseIdx, d.canvasCloseValid = idx, true
	if body, _ := core.FindByID(d, "canvas-close-confirm-body").(*inputs.Label); body != nil {
		body.SetText("\"" + label + "\" has unsaved changes. Save before closing?")
	}
	if dlg, _ := core.FindByID(d, "canvas-close-confirm").(*dialogs.Dialog); dlg != nil {
		dlg.Show(pickerBounds(d))
	}
}

// canvasCloseCancel closes the declared canvas-close confirm, clearing the
// pending tab.
func (d *Designer) canvasCloseCancel() {
	d.canvasCloseValid = false
	if dlg, _ := core.FindByID(d, "canvas-close-confirm").(*dialogs.Dialog); dlg != nil {
		dlg.Close()
	}
}

// canvasCloseDiscard closes the declared canvas-close confirm and drops the
// pending tab without writing.
func (d *Designer) canvasCloseDiscard() {
	idx, valid := d.canvasCloseIdx, d.canvasCloseValid
	d.canvasCloseValid = false
	if dlg, _ := core.FindByID(d, "canvas-close-confirm").(*dialogs.Dialog); dlg != nil {
		dlg.Close()
	}
	if valid {
		d.removeCanvasTab(idx)
	}
}

// canvasCloseSave writes the pending tab and closes it, or leaves the
// confirm open with the failure spelled out.
func (d *Designer) canvasCloseSave() {
	idx, valid := d.canvasCloseIdx, d.canvasCloseValid
	if !valid {
		return
	}
	if err := d.saveCanvasAt(idx); err != nil {
		if body, _ := core.FindByID(d, "canvas-close-confirm-body").(*inputs.Label); body != nil {
			body.SetText("Save failed: " + err.Error())
		}
		topic := "save"
		if d.canvasTabs != nil {
			if c, ok := d.canvasTabs.Stack().PageAt(idx).(*widgets.Canvas); ok && c.Path != "" {
				topic = "save:" + c.Path
			}
		}
		d.statusChanged.Publish(notify.Note{Topic: topic, Kind: notify.Error, Text: "Save failed: " + err.Error()})
		return
	}
	d.canvasCloseValid = false
	if dlg, _ := core.FindByID(d, "canvas-close-confirm").(*dialogs.Dialog); dlg != nil {
		dlg.Close()
	}
	d.removeCanvasTab(idx)
}
