package pages

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/notify"
	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
)

// projectMarkerName is the v1 project marker from docs/kb/pages/project.md:
// {version: 1, name, entry}. Legacy folders without it still open via the
// pages/ + .glimmer.go fallback in isProjectDir.
const projectMarkerName = "garnish.json"

// projectMarker is the parsed garnish.json content. Entry is project-
// relative (e.g. pages/main_widget.glimmer.go) and names the page opened
// on project open. EntriesByRole optionally subdivides the project per
// actor role (e.g. {"nurse": "pages/nurse_widget.glimmer.go"}): each GUI
// hardcodes its own page list against the same server, so roles get
// visualizable separate shells with zero new machinery.
type projectMarker struct {
	Version       int               `json:"version"`
	Name          string            `json:"name"`
	Entry         string            `json:"entry"`
	EntriesByRole map[string]string `json:"entriesByRole,omitempty"`
}

// markedName is the name in dir's garnish.json, "" when it has none.
func markedName(dir string) string {
	var m projectMarker
	if raw, err := os.ReadFile(filepath.Join(dir, projectMarkerName)); err != nil || json.Unmarshal(raw, &m) != nil {
		return ""
	}
	return m.Name
}

// isProjectDir reports whether dir looks like a garnish project: it holds
// the v1 marker, or (legacy) a pages/ tree or the dir itself with at least
// one .glimmer.go file.
func isProjectDir(dir string) bool {
	if st, err := os.Stat(filepath.Join(dir, projectMarkerName)); err == nil && !st.IsDir() {
		return true
	}
	for _, root := range []string{filepath.Join(dir, "pages"), dir} {
		ents, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, e := range ents {
			if !e.IsDir() && filepath.Ext(e.Name()) == ".go" && hasGoExt(e.Name()) {
				return true
			}
		}
	}
	return false
}

// resolveProjectEntry picks the page OpenProject opens: the marker entry
// when it names an existing file, else pages/main_widget.glimmer.go, else
// the first pages/*.glimmer.go, else the first dir-level .glimmer.go,
// else legacy project.go. Empty when the dir holds no openable page.
func resolveProjectEntry(dir string) string {
	if raw, err := os.ReadFile(filepath.Join(dir, projectMarkerName)); err == nil {
		var m projectMarker
		if err := json.Unmarshal(raw, &m); err == nil && m.Entry != "" {
			if cand := filepath.Join(dir, filepath.FromSlash(m.Entry)); isFile(cand) {
				return cand
			}
		}
	}
	if cand := filepath.Join(dir, "pages", "main_widget.glimmer.go"); isFile(cand) {
		return cand
	}
	for _, root := range []string{filepath.Join(dir, "pages"), dir} {
		ents, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		var names []string
		for _, e := range ents {
			if !e.IsDir() && hasGoExt(e.Name()) {
				names = append(names, e.Name())
			}
		}
		if len(names) > 0 {
			sort.Strings(names)
			return filepath.Join(root, names[0])
		}
	}
	if cand := filepath.Join(dir, "project.go"); isFile(cand) {
		return cand
	}
	return ""
}

// resolveProjectEntryForRole picks the page a role opens: the marker's
// entriesByRole entry when it names an existing file, else the default
// resolveProjectEntry. Unknown roles, missing maps, and missing files
// all fall back silently — roles subdivide one project, they never gate
// it, and hand-editing the map cannot brick project open.
func resolveProjectEntryForRole(dir, role string) string {
	if role != "" {
		if raw, err := os.ReadFile(filepath.Join(dir, projectMarkerName)); err == nil {
			var m projectMarker
			if err := json.Unmarshal(raw, &m); err == nil {
				if rel, ok := m.EntriesByRole[role]; ok && rel != "" {
					if cand := filepath.Join(dir, filepath.FromSlash(rel)); isFile(cand) {
						return cand
					}
				}
			}
		}
	}
	return resolveProjectEntry(dir)
}

// WriteProjectMarker writes dir's garnish.json marker naming name with
// entry page entryRel (project-relative, slash form). The scaffold calls
// it at creation; OpenProject calls it to adopt legacy folders.
func WriteProjectMarker(dir, name, entryRel string) error {
	raw, err := json.MarshalIndent(projectMarker{Version: 1, Name: name, Entry: filepath.ToSlash(entryRel)}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, projectMarkerName), append(raw, '\n'), 0644)
}

// displayNameForBase renders a directory base as a display-ready project
// name (first rune upper: "codega" → "Codega"). Creation paths store
// this in garnish.json so the name is capitalized at the source —
// display surfaces (window title, startup hints) read it verbatim and
// never title-case. Idempotent for already-capitalized bases.
func displayNameForBase(base string) string {
	if base == "" {
		return base
	}
	r := []rune(base)
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

// ensureProjectMarker adopts a legacy project (no marker) by writing one
// for the resolved entry. True when it wrote. Existing markers are never
// touched, and entries outside dir are refused.
func ensureProjectMarker(dir, entry string) bool {
	if isFile(filepath.Join(dir, projectMarkerName)) {
		return false
	}
	rel, err := filepath.Rel(dir, entry)
	if err != nil || rel == "" || rel == "." || strings.HasPrefix(rel, "..") {
		return false
	}
	if err := WriteProjectMarker(dir, displayNameForBase(filepath.Base(dir)), rel); err != nil {
		return false
	}
	return true
}

// ProjectRoot reports the open project's directory ("" when none is open).
func (d *Designer) ProjectRoot() string {
	return d.projectRoot
}

// projectExplorerRoots returns the explorer roots for an opened project:
// the full workspace (project plus shared plugin views plus the dev
// glimmer checkout) when dir is the launch checkout, exactly the project
// otherwise. The launch checkout is the dev loop — views and glimmer
// sources stay browsable there — while any other project opens clean.
func projectExplorerRoots(dir, homeRoot string, viewDirs map[string]string) []files.Root {
	if homeRoot != "" && filepath.Clean(dir) == filepath.Clean(homeRoot) {
		return explorerRoots(dir, viewDirs)
	}
	return []files.Root{{Path: dir, Label: projectName(dir)}}
}

// SetProjectRoot re-roots the designer's file explorer at dir so the tree
// shows the newly opened project instead of the previous one. The launch
// checkout keeps its workspace roots (plugin views, dev glimmer); any
// other project shows exactly itself. Missing explorer (headless tests)
// is a no-op; the canvas tab still opens.
func (d *Designer) SetProjectRoot(dir string) {
	d.projectRoot = dir
	fe, ok := core.FindByID(d, "file-explorer").(*files.FileExplorer)
	if !ok || fe == nil {
		return
	}
	fe.SetVisible(dir != "")
	fe.SetRoots(projectExplorerRoots(dir, d.homeRoot, appsettings.Load().ViewDirs))
	fe.RefreshDir(dir)
}

// OpenProject switches the designer to the project rooted at dir: stale
// canvas tabs close first (one Save / Discard / Cancel prompt when any is
// dirty), the explorer re-roots there, and the entry page opens in a fresh
// canvas tab. Unknown dirs and page-less dirs surface through toasts,
// never a panic.
func (d *Designer) OpenProject(dir string, notifyFn notify.Func) {
	if dir == "" {
		return
	}
	st, err := os.Stat(dir)
	if err != nil || !st.IsDir() {
		notifyFn.Error("project:"+dir, "Open project failed: not a directory: "+dir)
		return
	}
	if !isProjectDir(dir) {
		notifyFn.Error("project:"+dir, "Open project failed: no garnish project at "+dir)
		return
	}
	doSwitch := func() {
		if d.tabs != nil {
			d.closeSavedCanvases()
		} else {
			d.closeAllCanvases()
		}
		d.SetProjectRoot(dir)
		if d.tabs != nil { // the working directory went along
			d.refreshPalette()
		}
		// The binding and server-bound pages retarget off this; it fires
		// before the entry tab opens so rewired state is in place first.
		d.projectChanged.Publish(dir)
		d.rescopeChat(dir)
		entry := resolveProjectEntry(dir)
		if entry == "" {
			notifyFn.Info("project:"+dir, "Opened project "+projectName(dir)+" (no pages yet).")
			return
		}
		// Looking at a project of the server changes nothing in it.
		migrated := d.tabs == nil && ensureProjectMarker(dir, entry)
		d.OpenCanvasTab(entry)
		if migrated {
			notifyFn.Info("project:"+dir, "Opened project "+projectName(dir)+" (wrote garnish.json).")
		} else {
			// The plain success is dropped; clearing retires any stale note.
			notifyFn.Clear("project:" + dir)
		}
	}
	if d.tabs == nil && d.HasUnsavedChanges() { // else ServerProject.guard has asked
		d.confirmSwitchProject(switchProject, doSwitch)
		return
	}
	doSwitch()
}

// closeAllCanvases drops every canvas tab, restoring the placeholder when
// the last one goes. Callers prompt first when anything is dirty.
func (d *Designer) closeAllCanvases() {
	if d.canvasTabs == nil {
		return
	}
	for d.canvasTabs.Stack().Count() > 0 {
		d.removeCanvasTab(d.canvasTabs.Stack().Count() - 1)
	}
}

// leavingStep is what confirmSwitchProject calls the step that would abandon edits.
type leavingStep struct{ what, before, button string }

var (
	switchProject = leavingStep{"Switch project", "switching", "switch"}
	switchVersion = leavingStep{"Switch version", "switching", "switch"}
	closeProject  = leavingStep{"Close project", "closing", "close"}
	createProject = leavingStep{"Create a project", "creating one", "create one"}
)

// confirmSwitchProject prompts for the dirty canvas tabs a project switch
// would abandon: Save all & switch writes every tab then switches,
// Discard & switch abandons them, Cancel stays on the current project.
// It mirrors confirmCloseCanvasTab's Save / Discard / Cancel shape. step
// words it for the switch, or for what else leaves the project.
func (d *Designer) confirmSwitchProject(step leavingStep, doSwitch func()) {
	d.projectSwitchDoSwitch = doSwitch
	if b, _ := core.FindByID(d, "project-switch-discard").(*inputs.Button); b != nil {
		b.SetText("Discard & " + step.button)
	}
	if b, _ := core.FindByID(d, "project-switch-save").(*inputs.Button); b != nil {
		b.SetText("Save all & " + step.button)
	}
	if body, _ := core.FindByID(d, "project-switch-confirm-body").(*inputs.Label); body != nil {
		body.SetText("\"" + strings.Join(d.DirtyCanvasLabels(), "\", \"") + "\" has unsaved changes. Save before " + step.before + "?")
	}
	if dlg, _ := core.FindByID(d, "project-switch-confirm").(*dialogs.Dialog); dlg != nil {
		dlg.Title = step.what + " without saving?"
		dlg.Show(pickerBounds(d))
	}
}

// projectSwitchCancel closes the declared project-switch confirm, clearing
// the pending switch.
func (d *Designer) projectSwitchCancel() {
	d.projectSwitchDoSwitch = nil
	if dlg, _ := core.FindByID(d, "project-switch-confirm").(*dialogs.Dialog); dlg != nil {
		dlg.Close()
	}
}

// projectSwitchDiscard closes the declared project-switch confirm and
// switches without writing.
func (d *Designer) projectSwitchDiscard() {
	doSwitch := d.projectSwitchDoSwitch
	d.projectSwitchDoSwitch = nil
	if dlg, _ := core.FindByID(d, "project-switch-confirm").(*dialogs.Dialog); dlg != nil {
		dlg.Close()
	}
	if doSwitch != nil {
		doSwitch()
	}
}

// projectSwitchSave writes every dirty canvas tab and switches, or leaves
// the confirm open with the failure spelled out.
func (d *Designer) projectSwitchSave() {
	if d.canvasTabs == nil {
		d.projectSwitchDiscard()
		return
	}
	for i := d.canvasTabs.Stack().Count() - 1; i >= 0; i-- {
		if c, _ := widgets.CanvasIn(d.canvasTabs.Stack().PageAt(i)); c == nil || !d.tabUnsaved(c) {
			continue
		}
		if err := d.saveCanvasAt(i); err != nil {
			if body, _ := core.FindByID(d, "project-switch-confirm-body").(*inputs.Label); body != nil {
				body.SetText("Save failed: " + err.Error())
			}
			topic := "save"
			if c, ok := widgets.CanvasIn(d.canvasTabs.Stack().PageAt(i)); ok && c.Path != "" {
				topic = saveTopic + c.Path
			}
			d.statusChanged.Publish(notify.Note{Topic: topic, Kind: notify.Error, Text: "Save failed: " + err.Error()})
			return
		}
	}
	d.projectSwitchDiscard()
}
