package pages

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"example.com/garnish/app/notify"
	"example.com/garnish/cards"
	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/menus"
	"github.com/ricochet2200/glimmer/render"
)

// This file owns the two-way binding between the designer explorer's file
// names and the canvas tab strip: explorer renames flow into open tabs via
// the FileExplorer's FileRenamed signal, and tab-header right-click renames
// flow back onto disk through the same os.Rename + renamePairedGoFiles
// commit the explorer uses.

// handleExplorerFileRenamed is the FileRenamed signal handler: after a file
// (or folder) is renamed in the explorer, every open canvas tab pointing at
// the old path is re-pointed and re-labelled. A folder rename rewrites the
// path prefix of every tab beneath it. When the active tab moved, panels
// bound to the active path re-sync through activateCanvasTab.
func (d *Designer) handleExplorerFileRenamed(ev files.FileRenamedEvent) {
	if d.canvasTabs == nil || ev.OldPath == "" || ev.NewPath == "" {
		return
	}
	stack := d.canvasTabs.Stack()
	activeTouched := false
	for i := 0; i < stack.Count(); i++ {
		c, _ := widgets.CanvasIn(stack.PageAt(i))
		if c == nil {
			continue
		}
		newPath, ok := renamedTabPath(c.Path, ev)
		if !ok {
			continue
		}
		c.Path = newPath
		d.canvasTabs.SetTabLabel(i, canvasTabLabel(newPath))
		if i == d.canvasTabs.Active() {
			activeTouched = true
		}
	}
	if activeTouched {
		d.activateCanvasTab(d.canvasTabs.Active())
	}
	if ev.OldPath != ev.NewPath {
		d.statusChanged.Publish(notify.Note{
			Topic: "rename:" + ev.OldPath,
			Kind:  notify.Success,
			Text:  "Renamed " + filepath.Base(ev.OldPath) + " to " + filepath.Base(ev.NewPath),
		})
	}
}

// renamedTabPath maps an open tab path across a rename event: an exact match
// for a file rename, a prefix rewrite for a folder rename. Reports false
// when the tab is untitled or outside the renamed subtree.
func renamedTabPath(tabPath string, ev files.FileRenamedEvent) (string, bool) {
	if tabPath == "" {
		return "", false
	}
	if !ev.IsDir {
		if tabPath != ev.OldPath {
			return "", false
		}
		return ev.NewPath, true
	}
	if tabPath == ev.OldPath {
		return ev.NewPath, true
	}
	prefix := ev.OldPath + string(filepath.Separator)
	if !strings.HasPrefix(tabPath, prefix) {
		return "", false
	}
	return filepath.Join(ev.NewPath, strings.TrimPrefix(tabPath, prefix)), true
}

// showCanvasTabMenu opens the tab-strip context menu for the header at idx.
// Untitled tabs have no file on disk to rename, so they get no menu. A
// design tab offers Close only.
func (d *Designer) showCanvasTabMenu(idx int, pos render.Point) {
	if d.canvasTabs == nil {
		return
	}
	if _, isDesign := d.canvasTabs.Stack().PageAt(idx).(*cards.DesignTicketPanel); isDesign {
		d.canvasTabMenu = inputs.NewMenu("designer-canvas-tab-ctx", []menus.MenuItem{
			{Label: "Close", OnClick: func() { d.closeCanvasTab(idx) }},
		})
		d.canvasTabMenu.SetParent(d)
		d.canvasTabMenu.Show(pos)
		return
	}
	c, _ := widgets.CanvasIn(d.canvasTabs.Stack().PageAt(idx))
	if c == nil || c.Path == "" {
		return
	}
	items := []menus.MenuItem{
		{Label: "Rename", OnClick: func() { d.beginCanvasTabRename(idx) }},
	}
	d.canvasTabMenu = inputs.NewMenu("designer-canvas-tab-ctx", items)
	d.canvasTabMenu.SetParent(d)
	d.canvasTabMenu.Show(pos)
}

// beginCanvasTabRename enters the in-place editor on tab idx's header
// button, reusing the button's embedded Label edit machinery (the same
// pattern as the canvas's own tab rename). The edit commits on Enter or
// blur via renameCanvasFile; the subscription is single-shot so repeated
// rename sessions don't stack handlers.
func (d *Designer) beginCanvasTabRename(idx int) {
	if d.canvasTabs == nil {
		return
	}
	c, _ := widgets.CanvasIn(d.canvasTabs.Stack().PageAt(idx))
	if c == nil || c.Path == "" {
		return
	}
	if idx < 0 || idx >= d.canvasTabs.RailLen() {
		return
	}
	btn := d.canvasTabs.HeaderButton(idx)
	if btn == nil || btn.IsEditing() {
		return
	}
	btn.SetEditable(true)
	var unsub func()
	unsub = btn.SubscribeEdited(func(newText string) {
		if unsub != nil {
			unsub()
		}
		d.renameCanvasFile(idx, newText)
	})
	btn.BeginEdit()
	// The button is live, so a click can't focus its Label the normal way —
	// grab focus explicitly so typing lands in the editor.
	dispatch.SetFocus(btn.Label)
	d.canvasTabs.Repaint()
}

// renameCanvasFile commits a tab-initiated rename: moves the file on disk
// (plus its .glimmer.go companion handling), re-points the tab's Canvas,
// and refreshes the explorer's directory. It mirrors the explorer's OnRename
// commit, so both directions converge on the same on-disk semantics. Invalid
// names and collisions report through a shell toast and leave the tab
// untouched.
func (d *Designer) renameCanvasFile(idx int, newName string) {
	if d.canvasTabs == nil {
		return
	}
	c, _ := widgets.CanvasIn(d.canvasTabs.Stack().PageAt(idx))
	if c == nil || c.Path == "" {
		return
	}
	newName = strings.TrimSpace(newName)
	if newName == "" || newName == filepath.Base(c.Path) {
		return
	}
	if filepath.Base(newName) != newName {
		d.statusChanged.Publish(notify.Note{Topic: "rename:" + c.Path, Kind: notify.Error, Text: "Rename failed: name must not contain a path separator"})
		return
	}
	oldPath := c.Path
	newPath := filepath.Join(filepath.Dir(oldPath), newName)
	if _, err := os.Stat(newPath); err == nil {
		d.statusChanged.Publish(notify.Note{Topic: "rename:" + oldPath, Kind: notify.Error, Text: "Rename failed: " + newName + " already exists"})
		return
	}
	err := errors.Join(d.mayWrite(oldPath), d.mayWrite(newPath))
	if err == nil {
		err = os.Rename(oldPath, newPath)
	}
	if err != nil {
		d.statusChanged.Publish(notify.Note{Topic: "rename:" + oldPath, Kind: notify.Error, Text: "Rename failed: " + err.Error()})
		return
	}
	// The .glimmer.go move already landed; a companion rewrite failure must
	// not roll the tab back, just surface.
	if err := renamePairedGoFiles(oldPath, newPath); err != nil {
		d.statusChanged.Publish(notify.Note{Topic: "rename:" + oldPath, Kind: notify.Error, Text: "Renamed to " + newName + " but the companion update failed: " + err.Error()})
	} else {
		d.statusChanged.Publish(notify.Note{Topic: "rename:" + oldPath, Kind: notify.Success, Text: "Renamed " + filepath.Base(oldPath) + " to " + newName})
	}
	c.Path = newPath
	d.canvasTabs.SetTabLabel(idx, canvasTabLabel(newPath))
	if d.explorer != nil {
		d.explorer.RefreshDir(filepath.Dir(newPath))
	}
	if idx == d.canvasTabs.Active() {
		d.activateCanvasTab(idx)
	}
}
