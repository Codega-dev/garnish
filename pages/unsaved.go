package pages

import (
	"errors"
	"strconv"
	"strings"

	"example.com/garnish/app/notify"
	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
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
	dlg := dialogs.NewDialog("unsaved-close-confirm")
	dlg.Title = "Unsaved changes?"
	dlg.SetParent(s)
	body := inputs.NewLabel("unsaved-close-confirm-body",
		"You have unsaved changes in "+summarizeUnsaved(s.UnsavedSummary())+". Save before closing?")
	body.Wrap = true
	dlg.SetContent(body)

	cancel := inputs.NewButton("unsaved-close-cancel", "Cancel")
	cancel.SetVariant(theme.ButtonText)
	cancel.SubscribeClicked(func() { dlg.Close() })

	discard := inputs.NewButton("unsaved-close-discard", "Discard changes")
	discard.SetVariant(theme.ButtonText)
	discard.SubscribeClicked(func() {
		dlg.Close()
		onExit()
	})

	var unsubs []func()
	unsubAll := func() {
		for _, unsub := range unsubs {
			unsub()
		}
		unsubs = nil
	}
	waitForClean := func() {
		body.SetText("Saving " + summarizeUnsaved(s.UnsavedSummary()) + "…")
		if s.filesPage == nil {
			return
		}
		for _, path := range s.filesPage.docs.DirtyEditorPaths() {
			ed := s.filesPage.docs.EditorAt(path)
			unsubs = append(unsubs, ed.SubscribeDirtyChanged(func(bool) {
				if !s.unsavedOutsideWiki() {
					unsubAll()
					dlg.Close()
					onExit()
				} else {
					body.SetText("Saving " + summarizeUnsaved(s.UnsavedSummary()) + "…")
				}
			}))
		}
	}

	save := inputs.NewButton("unsaved-close-save", "Save and close")
	save.SetVariant(theme.ButtonFilled)
	save.SubscribeClicked(func() {
		saved, failures, editorFail := s.SaveAllForClose()
		_ = saved
		if !s.unsavedOutsideWiki() {
			unsubAll()
			dlg.Close()
			onExit()
			return
		}
		if len(failures) > 0 || editorFail > 0 {
			body.SetText("Could not save everything: " +
				formatSaveAllRollup(saved, failures, editorFail) +
				". Close anyway with Discard, or Cancel and fix it.")
			return
		}
		waitForClean()
	})

	dlg.AddAction(cancel)
	dlg.AddAction(discard)
	dlg.AddAction(save)
	dlg.Show(pickerBounds(s))
}

// confirmCloseCanvasTab prompts for a dirty canvas tab: Save writes the tab
// then closes it, Discard closes without writing, Cancel keeps the tab.
func (d *Designer) confirmCloseCanvasTab(idx int, label string) {
	dlg := dialogs.NewDialog("canvas-close-confirm")
	dlg.Title = "Close without saving?"
	dlg.SetParent(d)
	body := inputs.NewLabel("canvas-close-confirm-body",
		"\""+label+"\" has unsaved changes. Save before closing?")
	body.Wrap = true
	dlg.SetContent(body)

	cancel := inputs.NewButton("canvas-close-cancel", "Cancel")
	cancel.SetVariant(theme.ButtonText)
	cancel.SubscribeClicked(func() { dlg.Close() })

	discard := inputs.NewButton("canvas-close-discard", "Discard")
	discard.SetVariant(theme.ButtonText)
	discard.SubscribeClicked(func() {
		dlg.Close()
		d.removeCanvasTab(idx)
	})

	save := inputs.NewButton("canvas-close-save", "Save")
	save.SetVariant(theme.ButtonFilled)
	save.SubscribeClicked(func() {
		if err := d.saveCanvasAt(idx); err != nil {
			body.SetText("Save failed: " + err.Error())
			topic := "save"
			if d.canvasTabs != nil {
				if c, ok := d.canvasTabs.Stack().PageAt(idx).(*widgets.Canvas); ok && c.Path != "" {
					topic = "save:" + c.Path
				}
			}
			d.statusChanged.Publish(notify.Note{Topic: topic, Kind: notify.Error, Text: "Save failed: " + err.Error()})
			return
		}
		dlg.Close()
		d.removeCanvasTab(idx)
	})

	dlg.AddAction(cancel)
	dlg.AddAction(discard)
	dlg.AddAction(save)
	dlg.Show(pickerBounds(d))
}
