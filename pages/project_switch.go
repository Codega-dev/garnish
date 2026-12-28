package pages

import (
	"context"

	"example.com/garnish/app/notify"
	"example.com/garnish/app/server/gql"
	"github.com/ricochet2200/glimmer/action"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
)

// This file owns the MainPage half of a project switch: the file-editor
// gate on project.open and the server retarget after the Designer half
// completes. Canvas tabs are the Designer's own state (see project_open.go);
// file editors belong to Files, a sibling Designer must not import — so the
// host that owns both pages orchestrates here.
//
// Server model (see docs/kb/pages/project.md): one omni server per project.
// The binding is the open project's configs/server.json, the app-global
// setting is the fallback (gql.CurrentServerURL). Everything constructed
// per call follows automatically; the boot-wired backends retarget below.

// wireProjectSwitch subscribes the server retarget and declares + handles
// project.open (its sole owner) with the editors gate, application-wide so
// shell chrome, shortcuts and palettes all resolve it.
func (s *MainPage) wireProjectSwitch(notifyFn notify.Func) {
	if s.designer != nil {
		// Save first: a page-less switch fires no doc change, so without
		// this the new project would never persist.
		s.designer.SubscribeProjectChanged(func(dir string) {
			s.saveSession()
			s.applyProjectServer(dir, notifyFn)
			s.RefreshWindowTitle()
		})
	}
	s.commands.Declare(action.Action{ID: "project.open", Label: "Open Project…"})
	_, _ = s.commands.Handle(nil, "project.open", action.Handler{Run: func(context.Context, action.Args) (action.Result, error) {
		if s.server != nil { // the file editors are on the same server before and after
			s.server.showOpenDialog()
			return action.Result{}, nil
		}
		continueOpen := func() {
			s.leaveWiki(func() {
				if s.filesPage != nil {
					s.filesPage.docs.CloseAllEditors()
				}
				if s.designer != nil {
					s.designer.PromptOpenProject(notifyFn)
				}
			})
		}
		if s.filesPage != nil && s.filesPage.docs.HasUnsavedChanges() {
			s.confirmSwitchProjectEditors(continueOpen)
			return action.Result{}, nil
		}
		continueOpen()
		return action.Result{}, nil
	}})
}

// confirmSwitchProjectEditors prompts for the dirty file editors a project
// switch would abandon: the saves run first so they still land on the old
// server the content came from. Mirrors confirmSwitchProject's Save /
// Discard / Cancel shape.
func (s *MainPage) confirmSwitchProjectEditors(continueOpen func()) {
	s.projectSwitchEditorsContinue = continueOpen
	if body, _ := core.FindByID(s, "project-switch-editors-confirm-body").(*inputs.Label); body != nil {
		body.SetText("File editors have unsaved changes. Save before switching?")
	}
	if dlg, _ := core.FindByID(s, "project-switch-editors-confirm").(*dialogs.Dialog); dlg != nil {
		dlg.Show(pickerBounds(s))
	}
}

// projectSwitchEditorsCancel closes the declared project-switch-editors
// confirm, clearing the pending continuation.
func (s *MainPage) projectSwitchEditorsCancel() {
	s.projectSwitchEditorsContinue = nil
	if dlg, _ := core.FindByID(s, "project-switch-editors-confirm").(*dialogs.Dialog); dlg != nil {
		dlg.Close()
	}
}

// projectSwitchEditorsDiscard closes the declared project-switch-editors
// confirm and continues the switch without writing.
func (s *MainPage) projectSwitchEditorsDiscard() {
	continueOpen := s.projectSwitchEditorsContinue
	s.projectSwitchEditorsContinue = nil
	if dlg, _ := core.FindByID(s, "project-switch-editors-confirm").(*dialogs.Dialog); dlg != nil {
		dlg.Close()
	}
	if continueOpen != nil {
		continueOpen()
	}
}

// projectSwitchEditorsSave saves the dirty file editors and continues the
// switch, or leaves the confirm open with the failure spelled out.
func (s *MainPage) projectSwitchEditorsSave() {
	if s.filesPage == nil {
		s.projectSwitchEditorsDiscard()
		return
	}
	saved, failures := s.filesPage.docs.SaveAll()
	_ = saved
	if s.filesPage.docs.HasUnsavedChanges() {
		if body, _ := core.FindByID(s, "project-switch-editors-confirm-body").(*inputs.Label); body != nil {
			body.SetText("Could not save everything (" + formatSaveAllRollup(saved, nil, failures) + "). Discard & switch anyway, or Cancel and fix it.")
		}
		return
	}
	s.projectSwitchEditorsDiscard()
}

// applyProjectServer retargets server-bound state after a switch
// completes: it binds the process to dir's server, repoints the Wiki page
// (whose tabs stay when the server is the same; the open flow asked about unsaved
// text), and rebinds the file explorer backend (its editor tabs were closed by
// the open flow; when any survive — e.g. a direct OpenProject call — the
// backend stays put and a toast says so instead of silently writing to the
// wrong server).
func (s *MainPage) applyProjectServer(dir string, notifyFn notify.Func) {
	gql.SetProjectDir(dir)
	url := gql.CurrentServerURL()
	if s.wikiPage != nil {
		s.wikiPage.Retarget(gql.ClientFromAppSettings())
	}
	if s.filesPage != nil && s.server == nil {
		if len(s.filesPage.docs.OpenPaths()) == 0 {
			s.filesPage.RetargetServer()
		} else {
			notifyFn.Warning("editor-tabs", "Editor tabs still show the previous server; reopen them to browse "+url)
		}
	}
	// The voice sink resolves its client per press, so it follows with no
	// rewire; everything constructed per call follows via the binding.
	if url == "" {
		notifyFn.Info("server", "Project has no server configured.")
	} else {
		// The success message is dropped; clearing still retires a stale note.
		notifyFn.Clear(serverTopic + dir)
	}
}
