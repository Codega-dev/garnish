package pages

import (
	"context"
	"errors"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"example.com/garnish/app/designs"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// linkPollEvery bounds how often the link bar re-checks the open design's
// state while it is designing or building.
const linkPollEvery = 3 * time.Second

// linkClient is the subset of the designs client the link bar uses. The
// live client is a *designs.Client over the app settings.
type linkClient interface {
	ForFile(ctx context.Context, repo, file string) ([]designs.FileDesign, error)
	ByID(ctx context.Context, ticketID string) (designs.FileDesign, error)
	File(ctx context.Context, req designs.FileRequest) (string, error)
}

type liveLinkClient struct{}

func (liveLinkClient) ForFile(ctx context.Context, repo, file string) ([]designs.FileDesign, error) {
	return designs.New(gql.ClientFromAppSettings()).WithGraphQL(gql.ClientFromAppSettings()).ForFile(ctx, repo, file)
}
func (liveLinkClient) ByID(ctx context.Context, ticketID string) (designs.FileDesign, error) {
	return designs.New(gql.ClientFromAppSettings()).WithGraphQL(gql.ClientFromAppSettings()).ByID(ctx, ticketID)
}
func (liveLinkClient) File(ctx context.Context, req designs.FileRequest) (string, error) {
	return designs.New(gql.ClientFromAppSettings()).File(ctx, req)
}

func (d *Designer) linkClientOrLive() linkClient {
	if d.linkClient != nil {
		return d.linkClient
	}
	return liveLinkClient{}
}

// linkTarget names the file a canvas tab's path links to: repo is linkRepo
// of the open project, file the forward-slash path relative to it. ok is
// false for an untitled tab, a path outside the project, or no open project.
func (d *Designer) linkTarget(path string) (repo, file string, ok bool) {
	if dt := d.drafts[path]; dt != nil {
		return dt.repo, dt.file, true
	}
	dir := gql.ProjectDir()
	if dir == "" || path == "" {
		return "", "", false
	}
	rel, err := filepath.Rel(dir, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", "", false
	}
	return d.linkRepo(dir), filepath.ToSlash(rel), true
}

// linkRepo is the name under which the designs of the project in dir are
// stored: the lower-cased base name of the folder. In the browser the place
// on the disk says nothing to anybody else, so there it is the project's
// folder in the repository. A project that is the whole repository has no folder: it is
// its name in garnish.json, which is also what its checkout is called, and "." without one.
func (d *Designer) linkRepo(dir string) string {
	if d.tabs == nil {
		return strings.ToLower(filepath.Base(dir))
	}
	folder := strings.ToLower(path.Clean(d.tabs.folder()))
	if folder == "." {
		if name := strings.ToLower(strings.TrimSpace(markedName(dir))); name != "" {
			return name
		}
	}
	return folder
}

// linkKind names the design kind for a project-relative file path: the
// first segment decides.
func linkKind(file string) string {
	switch strings.SplitN(filepath.ToSlash(file), "/", 2)[0] {
	case "pages":
		return designs.KindPage
	case "cards":
		return designs.KindCard
	default:
		return designs.KindWidget
	}
}

// openDesignForFile returns the newest design that is not done or dropped.
func openDesignForFile(rows []designs.FileDesign) (designs.FileDesign, bool) {
	for _, r := range rows {
		if r.State != "done" && r.State != "dropped" {
			return r, true
		}
	}
	return designs.FileDesign{}, false
}

func (d *Designer) linkBar() (*inputs.Container, *inputs.Label, *inputs.Button) {
	row, _ := core.FindByID(d, "designer-link").(*inputs.Container)
	if row == nil {
		return nil, nil, nil
	}
	lbl, _ := core.FindByID(row, "designer-link-text").(*inputs.Label)
	btn, _ := core.FindByID(row, "designer-link-action").(*inputs.Button)
	return row, lbl, btn
}

// hideLinkBar takes the link out of the row, and the row away with it when nothing else is
// in it.
func (d *Designer) hideLinkBar() {
	if row, _, _ := d.linkBar(); row != nil {
		d.showLinkWidget("designer-link-text", false)
		d.showLinkWidget("designer-link-action", false)
	}
	d.linkState = ""
	d.linkShown = false
	d.showLinkRow()
}

func (d *Designer) showLinkWidget(id string, v bool) {
	if w := core.FindByID(d, id); w != nil && w.Base().IsVisible() != v {
		w.Base().SetVisible(v)
	}
}

// showLinkRow shows the row while there is something in it: the link, or the choice of
// what the canvas shows.
func (d *Designer) showLinkRow() {
	d.showLinkWidget("designer-link", d.linkShown || d.partNames != "")
}

// showLinkBar sets the row's label and action and shows it. An empty
// action hides the button.
func (d *Designer) showLinkBar(label, action string, fn func()) {
	row, lbl, btn := d.linkBar()
	if row == nil || lbl == nil || btn == nil {
		return
	}
	lbl.SetText(label)
	if action == "" {
		btn.SetVisible(false)
	} else {
		btn.SetVisible(true)
		btn.SetText(action)
		btn.SetVariant(theme.ButtonText)
	}
	d.linkAction = fn
	lbl.SetVisible(true)
	d.linkShown = true
	d.showLinkRow()
}

// linkActionFn is the button's single handler; linkBarWired installs it
// once the row resolves, so repeated showLinkBar calls do not stack
// subscriptions.
func (d *Designer) linkActionFn() {
	if fn := d.linkAction; fn != nil {
		fn()
	}
}

// refreshLinkBar recomputes the bar for the active tab. A file tab runs the
// lookup off the UI thread; a design tab runs ByID off the UI thread.
func (d *Designer) refreshLinkBar() {
	d.refreshParts()
	d.showLinkWidget("designer-link-undo", false)
	d.showLinkWidget("designer-link-reopen", false)
	if dt := d.draftOf(d.canvas); dt != nil {
		d.refreshDraft(d.canvas, dt)
		return
	}
	if d.canvas != nil {
		repo, file, ok := d.linkTarget(d.canvas.Path)
		if !ok {
			d.hideLinkBar()
			d.clearFileNotes()
			return
		}
		d.lookupFileDesign(repo, file)
		return
	}
	d.hideSendRow()
	if panel := d.ActiveDesign(); panel != nil {
		d.lookupDesignFile(panel)
		return
	}
	d.hideLinkBar()
}

// refreshFileLinkBar is the link lookup Send runs again after a
// successful round, so the bar and send row follow the new state.
func (d *Designer) refreshFileLinkBar() {
	d.refreshLinkBar()
}

// lookupFileDesign looks up the designs for one file and posts the result
// back, dropped when the tab has moved on.
func (d *Designer) lookupFileDesign(repo, file string) {
	path := filepath.Join(gql.ProjectDir(), filepath.FromSlash(file))
	go func() {
		rows, err := d.linkClientOrLive().ForFile(context.Background(), repo, file)
		d.postUI(func() {
			if d.canvas == nil || d.canvas.Path != path {
				return
			}
			if err != nil {
				d.showLinkBar("Could not look up this file's design: "+err.Error(), "", nil)
				return
			}
			if open, ok := openDesignForFile(rows); ok && open.Executor == designs.ExecutorDraft {
				// The design's file is its draft. Sending the page itself would
				// have the next round start over from it.
				d.showLinkBar("Design: "+open.Name+" · "+open.State, "Edit draft", func() { d.openDraft(open.ID) })
				d.linkState = ""
				d.clearFileNotes()
				return
			}
			if open, ok := openDesignForFile(rows); ok {
				d.showLinkBar("Design: "+open.Name+" · "+open.State, "Open design", func() {
					d.OpenDesignTab(open.ID, nil)
				})
				if open.State == "designing" || open.State == "building" {
					d.linkState = open.State
					d.linkPath = path
					d.linkNextPoll = time.Now().Add(linkPollEvery)
				} else {
					d.linkState = ""
				}
				d.setFileNotesDesign(open, file)
				return
			}
			d.showLinkBar("No design for this file", "Start design", func() {
				d.showStartDesignDialog(repo, file)
			})
			d.linkState = ""
			d.clearFileNotes()
		})
	}()
}

// refreshLinkDesignWatch follows the active design tab's notes-changed
// signal so a bundle load re-checks the design's file link.
func (d *Designer) refreshLinkDesignWatch() {
	panel := d.ActiveDesign()
	if panel != nil {
		id := panel.Board().TicketID()
		if id == "" {
			id = panel.Page().TicketID()
		}
		if id == "" && panel.Opened(d.linkDesignID) {
			id = d.linkDesignID
		}
		if id != "" {
			d.linkDesignID = id
		}
	}
	if d.linkDesignUnsub != nil {
		d.linkDesignUnsub()
		d.linkDesignUnsub = nil
	}
	if panel != nil {
		d.linkDesignUnsub = d.watchDesignNotes(panel, func() { d.refreshLinkBar() })
	}
}

// lookupDesignFile looks up one design by id and posts the result back,
// dropped when the design tab has moved on.
func (d *Designer) lookupDesignFile(panel *cards.DesignTicketPanel) {
	id := panel.Board().TicketID()
	if id == "" {
		id = panel.Page().TicketID()
	}
	if id == "" {
		id = d.linkDesignID
	}
	if id == "" {
		d.hideLinkBar()
		return
	}
	d.linkDesignID = id
	go func() {
		des, err := d.linkClientOrLive().ByID(context.Background(), id)
		d.postUI(func() {
			if d.ActiveDesign() != panel || d.linkDesignID != id {
				return
			}
			if err != nil || des.File == "" {
				d.hideLinkBar()
				return
			}
			if des.Executor == designs.ExecutorDraft {
				d.showLinkBar("Draft of "+des.File, "Edit draft", func() { d.openDraft(id) })
				return
			}
			dir := gql.ProjectDir()
			if dir == "" || des.Repo != d.linkRepo(dir) {
				d.hideLinkBar()
				return
			}
			abs := filepath.Join(dir, filepath.FromSlash(des.File))
			if _, err := os.Stat(abs); err != nil {
				d.hideLinkBar()
				return
			}
			d.showLinkBar("File: "+des.File, "Open file", func() {
				d.OpenCanvasTab(abs)
			})
		})
	}()
}

// startDesignParts finds the declared Start design dialog and its inputs.
func (d *Designer) startDesignParts() (*dialogs.Dialog, *inputs.TextInput, *inputs.TextInput, *inputs.Label) {
	dlg, _ := core.FindByID(d, "start-design-dialog").(*dialogs.Dialog)
	if dlg == nil {
		return nil, nil, nil, nil
	}
	nameIn, _ := core.FindByID(dlg, "start-design-name").(*inputs.TextInput)
	briefIn, _ := core.FindByID(dlg, "start-design-brief").(*inputs.TextInput)
	errLbl, _ := core.FindByID(dlg, "start-design-error").(*inputs.Label)
	return dlg, nameIn, briefIn, errLbl
}

// showStartDesignDialog opens the declared Start design dialog for one file.
func (d *Designer) showStartDesignDialog(repo, file string) {
	dlg, nameIn, briefIn, errLbl := d.startDesignParts()
	if dlg == nil {
		return
	}
	base := filepath.Base(filepath.FromSlash(file))
	d.linkStartDialog = dlg
	d.linkStartRepo = repo
	d.linkStartFile = file
	dlg.Title = "Start a design for " + base
	if nameIn != nil {
		nameIn.SetText(strings.TrimSuffix(base, ".glimmer.go"))
	}
	if briefIn != nil {
		briefIn.SetText("")
	}
	if errLbl != nil {
		errLbl.SetText("")
	}
	w, h := pickerBounds(d)
	dlg.Show(w, h)
}

// cancelStartDesign closes the Start design dialog.
func (d *Designer) cancelStartDesign() {
	if d.linkStartDialog != nil {
		d.linkStartDialog.Close()
	}
}

// confirmStartDesign files the design for the dialog's remembered file.
func (d *Designer) confirmStartDesign() {
	dlg, nameIn, briefIn, errLbl := d.startDesignParts()
	if dlg == nil || nameIn == nil || briefIn == nil || errLbl == nil {
		return
	}
	d.startDesign(dlg, d.linkStartRepo, d.linkStartFile, nameIn, briefIn, errLbl)
}

// startDesign files the design for the dialog's file, saving a dirty
// canvas first. A failed save or a refusal shows the error in the dialog,
// which stays open.
func (d *Designer) startDesign(dlg *dialogs.Dialog, repo, file string, nameIn, briefIn *inputs.TextInput, errLbl *inputs.Label) {
	name := strings.TrimSpace(nameIn.Text())
	if name == "" {
		errLbl.SetText("Name is required")
		return
	}
	brief := briefIn.Text()
	path := filepath.Join(gql.ProjectDir(), filepath.FromSlash(file))
	if d.canvas != nil && d.canvas.Path == path && d.tabUnsaved(d.canvas) {
		if err := d.saveCanvasAt(d.canvasIndex(d.canvas)); err != nil {
			errLbl.SetText("Save failed: " + err.Error())
			if clash := new(clashError); errors.As(err, &clash) {
				dlg.Close() // the question is in a dialog of its own
			}
			return
		}
	}
	source, err := os.ReadFile(path)
	if err != nil {
		errLbl.SetText("Could not read the file: " + err.Error())
		return
	}
	project := d.projectRoot
	if d.tabs != nil {
		project = repo
	}
	req := designs.FileRequest{
		Name:    name,
		Kind:    linkKind(file),
		Repo:    repo,
		Brief:   brief,
		Project: project,
		File:    file,
		Source:  string(source),
	}
	go func() {
		_, err := d.linkClientOrLive().File(context.Background(), req)
		d.postUI(func() {
			if err != nil {
				errLbl.SetText(err.Error())
				return
			}
			dlg.Close()
			d.refreshLinkBar()
		})
	}()
}

// pollLinkBar re-checks the file lookup while the named design is
// designing or building.
func (d *Designer) pollLinkBar() {
	if d.linkState != "designing" && d.linkState != "building" {
		return
	}
	if d.canvas == nil || d.canvas.Path != d.linkPath {
		d.linkState = ""
		return
	}
	if time.Now().Before(d.linkNextPoll) {
		return
	}
	if dt := d.draftOf(d.canvas); dt != nil {
		d.linkNextPoll = time.Now().Add(linkPollEvery)
		d.lookupDraft(d.canvas, dt)
		return
	}
	repo, file, ok := d.linkTarget(d.linkPath)
	if !ok {
		d.linkState = ""
		return
	}
	d.linkNextPoll = time.Now().Add(linkPollEvery)
	d.lookupFileDesign(repo, file)
}
