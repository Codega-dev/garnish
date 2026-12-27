package pages

import (
	"context"

	"example.com/garnish/app/notify"
	"github.com/ricochet2200/glimmer/action"
)

// RegisterCommands binds Files' handlers at the Files page's root and
// application-wide (the same editor-first closure in both scopes, so the
// palette and shortcuts list Save All everywhere). The scoped binding wins
// when focus is inside Files; the designer binds its canvas-only handlers
// scoped-only, so focus in the designer resolves there and anywhere else
// falls through to this editor-first application-wide handler (which
// checks FocusedEditor and falls back to the canvas). Nearest scope wins,
// so registration order never matters.
func (f *Files) RegisterCommands(reg *action.Registry, designer *Designer, notifyFn notify.Func) {
	// file.saveAll is Files' own id: declare it once here.
	_ = reg.Declare(action.Action{ID: "file.saveAll", Label: "Save All"})
	// Overlaps (file.save, edit.undo, edit.redo) are declared by the
	// designer; ensure they exist so Files-first construction still binds.
	declareDesignerActions(reg)
	bindBoth := func(id string, run func()) {
		h := action.Handler{Run: func(context.Context, action.Args) (action.Result, error) {
			run()
			return action.Result{}, nil
		}}
		_, _ = reg.Handle(f, id, h)
		_, _ = reg.Handle(nil, id, h)
	}
	bindBoth("file.save", func() {
		if path, ed := f.docs.FocusedEditor(); ed != nil {
			if ed.OnSave != nil {
				ed.OnSave(path, ed.Source())
			}
			return
		}
		designer.Save(notifyFn)
	})
	bindBoth("file.saveAll", func() {
		saved, failures := designer.SaveAllCanvases()
		editorOK, editorFail := f.docs.SaveAll()
		saved += editorOK
		if saved == 0 && len(failures) == 0 && editorFail == 0 && f.docs.HasUnsavedChanges() {
			return // each file tells by itself how its save ends
		}
		msg := formatSaveAllRollup(saved, failures, editorFail)
		if len(failures) > 0 || editorFail > 0 {
			notifyFn.Error(saveAllTopic, msg)
			return
		}
		notifyFn.Success(saveAllTopic, msg)
	})
	// Undo / redo are focus-aware, same precedence as file.save: when a
	// file editor owns focus the keystroke targets ITS history; otherwise
	// it falls through to the canvas.
	bindBoth("edit.undo", func() {
		if _, ed := f.docs.FocusedEditor(); ed != nil {
			ed.Undo()
			return
		}
		designer.Undo(notifyFn)
	})
	bindBoth("edit.redo", func() {
		if _, ed := f.docs.FocusedEditor(); ed != nil {
			ed.Redo()
			return
		}
		designer.Redo(notifyFn)
	})
}
