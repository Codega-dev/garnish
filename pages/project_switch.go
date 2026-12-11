package pages

import (
	"context"

	"example.com/garnish/app/server/gql"
	"github.com/ricochet2200/glimmer/action"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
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
func (s *MainPage) wireProjectSwitch(setStatus func(string)) {
	if s.designer != nil {
		// Save first: a page-less switch fires no doc change, so without
		// this the new project would never persist.
		s.designer.SubscribeProjectChanged(func(dir string) {
			s.saveSession()
			s.applyProjectServer(dir, setStatus)
			s.RefreshWindowTitle()
		})
	}
	s.commands.Declare(action.Action{ID: "project.open", Label: "Open Project…"})
	_, _ = s.commands.Handle(nil, "project.open", action.Handler{Run: func(context.Context, action.Args) (action.Result, error) {
		continueOpen := func() {
			if s.filesPage != nil {
				s.filesPage.CloseAllEditors()
			}
			if s.designer != nil {
				s.designer.PromptOpenProject(setStatus)
			}
		}
		if s.filesPage != nil && s.filesPage.HasUnsavedChanges() {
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
	b := s.Bounds()
	dlg := dialogs.NewDialog("project-switch-editors-confirm")
	dlg.Title = "Switch project without saving?"
	dlg.SetParent(s)
	body := inputs.NewLabel("project-switch-editors-confirm-body",
		"File editors have unsaved changes. Save before switching?")
	dlg.SetContent(body)

	cancel := inputs.NewButton("project-switch-editors-cancel", "Cancel")
	cancel.SetVariant(theme.ButtonText)
	cancel.SubscribeClicked(func() { dlg.Close() })

	discard := inputs.NewButton("project-switch-editors-discard", "Discard & switch")
	discard.SetVariant(theme.ButtonText)
	discard.SubscribeClicked(func() {
		dlg.Close()
		continueOpen()
	})

	save := inputs.NewButton("project-switch-editors-save", "Save all & switch")
	save.SetVariant(theme.ButtonFilled)
	save.SubscribeClicked(func() {
		if s.filesPage == nil {
			dlg.Close()
			continueOpen()
			return
		}
		saved, failures := s.filesPage.SaveAll()
		_ = saved
		if s.filesPage.HasUnsavedChanges() {
			body.SetText("Could not save everything (" + formatSaveAllRollup(saved, nil, failures) + "). Discard & switch anyway, or Cancel and fix it.")
			return
		}
		dlg.Close()
		continueOpen()
	})

	dlg.AddAction(cancel)
	dlg.AddAction(discard)
	dlg.AddAction(save)
	dlg.Show(b.W, b.H)
}

// applyProjectServer retargets server-bound state after a switch
// completes: it binds the process to dir's server, repoints the wiki page,
// and rebinds the file explorer backend (its editor tabs were closed by
// the open flow; when any survive — e.g. a direct OpenProject call — the
// backend stays put and status says so instead of silently writing to the
// wrong server).
func (s *MainPage) applyProjectServer(dir string, status func(string)) {
	gql.SetProjectDir(dir)
	url := gql.CurrentServerURL()
	if wiki, ok := core.FindByID(s, "wiki").(*Wiki); ok && wiki != nil {
		wiki.Retarget(gql.ClientFromAppSettings())
	}
	if s.filesPage != nil {
		if len(s.filesPage.openEditors) == 0 {
			s.filesPage.RetargetServer()
		} else if status != nil {
			status("Editor tabs still show the previous server; reopen them to browse " + url)
		}
	}
	// The voice sink resolves its client per press, so it follows with no
	// rewire; everything constructed per call follows via the binding.
	if status != nil {
		if url == "" {
			status("Project has no server configured.")
		} else {
			status("Project server: " + url)
		}
	}
}
