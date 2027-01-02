package pages

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"context"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/notify"
	"example.com/garnish/app/projectmethods"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/server/schemaadmin"
	"example.com/garnish/cards"
	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/action"
	gcatalog "github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
)

// ActiveDocEvent is the payload broadcast by Designer when the active
// canvas tab changes. Doc is nil when no canvas tab is open.
type ActiveDocEvent struct {
	Doc  *models.Document
	Path string
}

// Designer is the root of pages/designer.glimmer.go: the explorer + canvas
// tabs + side-panel layout for the Designer tab. Owns canvas-tab state,
// inspector body, signal connector, and palette/inspector context lists.
//
// Cross-page concerns (status messages, UML doc sync, save fan-out, raising
// Designer in the host's nav-rail) are exposed as publishers; subscribers
// (typically MainPage) attach during wiring. Designer never imports its
// siblings — see the "no leaky abstractions" rule in CLAUDE.md.
//
// **invariant:** when canvasTabs has zero tabs, canvas is nil and
// canvasPlaceholder (the declared empty-canvas label) is visible. When at
// least one tab is open, canvas points at the active tab's Canvas widget.
// **invariant:** inspectorBaseline is non-nil only between a fresh
// refreshInspector() (which arms it) and the first inspector-driven prop
// edit (which consumes it). undo/redo disarm it before they refresh.
type Designer struct {
	*core.BaseWidget

	registry *catalog.Registry

	canvas     *widgets.Canvas // active canvas — reassigned on tab change
	canvasTabs *inputs.TabView
	// canvasPlaceholder is the declared empty-canvas label: visible only
	// while no tab is open.
	canvasPlaceholder *inputs.Label

	// explorer is the designer page's file browser. Kept so tab-initiated
	// renames can refresh the tree's directory after moving the file.
	explorer *files.FileExplorer
	// canvasTabMenu is the tab-strip context menu, rebuilt per right-click
	// (see showCanvasTabMenu). Retained as a field so the menu stays
	// referenced while it is open.
	canvasTabMenu *inputs.Menu

	// openAlert surfaces canvas-file open failures (parse / read errors) in the
	// designer's banner so the user sees why a file didn't open. Resolved in
	// Wire from the designer.glimmer.go "Alert1"; nil when no alert is present.
	openAlert *inputs.NotificationList

	// pickFile opens the file picker for the Open, Save As and Export Go
	// flows. title names the flow ("Open", "Save As", "Export Go");
	// defaultName and activePath seed the picker; onPick receives the chosen
	// path, or "" on cancel. Nil means openFilePicker; tests override it to
	// avoid opening a modal.
	pickFile func(title, defaultName, activePath string, onPick func(path string))
	// pickDir opens the directory picker for the "Open Project" flow, seeded
	// with activePath. Nil means openDirPicker; tests override it to avoid
	// opening a modal.
	pickDir func(title, activePath string, onPick func(path string))

	inspectorBody     *inputs.Container
	inspectorChrome   *cards.Inspector // the scaffold widget; driven via SetSelection
	inspectorBaseline *models.Document
	// inspectorEditing guards refreshInspector against the canvas's
	// onMutate wiring during an inspector-initiated prop edit. Without it,
	// every keystroke / spinner click → RefreshSelectedWidget() →
	// fireMutate() → refreshInspector() tore down and rebuilt every
	// NumberInput / TextInput in the panel, producing visible flicker on
	// the *other* fields and dropping focus from the field being edited.
	// Set true around the inspector's onChange body and consulted at the
	// top of refreshInspector.
	inspectorEditing bool

	// inspectorChromeUnsub holds the unsubscribe handles from the last bind of
	// the persistent scaffold chrome (type / ID / Variant). The widgets survive
	// across selections, and core.Publisher never compacts, so these MUST be
	// drained before each re-bind or stale closures (each capturing the prior
	// node) pile up and all fire on the next edit. See fillInspectorScaffold.
	inspectorChromeUnsub []func()

	signalConnector *cards.SignalConnector

	// variantsPanel is the Variants tab's content — a per-selection editor for
	// the selected widget's variants, driven off cards.Variants' glimmer file.
	// nil until populateVariants runs during Wire(). Variant edits are project
	// config (persisted on save via the live catalog registry), not canvas
	// content, so they're off the undo stack.
	variantsPanel *cards.Variants

	// paletteTypes is the flat list of palette-eligible widget type names
	// (glimmer built-ins + project widgets), cached at init for the
	// inspector's per-widget pickers.
	paletteTypes []string

	// clickFuncNames is the list of same-package func() names the active
	// document's Buttons can subscribe their OnClick to.
	clickFuncNames []string

	// schemaTablesCache holds the project's queryable DSL table names
	// (camelCase query fields) for the inspector's Data source picker. Loaded
	// lazily (a /schema/describe round-trip) and cached per project dir; a
	// change of canvas directory reloads it. schemaTablesDone guards the
	// one-shot load even when the project has no tables (empty cache).
	schemaTablesCache []string
	schemaTablesDir   string
	schemaTablesDone  bool

	// schemaFieldsCache holds the project's per-table bindable columns (name +
	// base type), for the record field-bind picker. Same lazy/cached-per-dir
	// discipline as schemaTablesCache.
	schemaFieldsCache map[string][]schemaColumn
	schemaFieldsDir   string
	schemaFieldsDone  bool

	// funcColsCache holds the design-time column schema each function row-source
	// declares (receiver → source name → columns), scanned from the page's
	// package. Same lazy/cached-per-dir discipline as schemaFieldsCache; feeds
	// the binding wizard's Columns step for a Function Call source.
	funcColsCache map[string]map[string][]projectmethods.FuncColumn
	funcColsDir   string
	funcColsDone  bool

	// schemaFragCache holds the server's fragment listing (text +
	// per-caller alterability) for the header-to-schema flow. Fragments are
	// server-global rather than per-dir, so the cache has no dir key — it
	// fills on first use and is refilled, off the UI goroutine, after every
	// successful schema apply (installSchemaSnapshot).
	schemaFragCache []schemaadmin.FragmentInfo
	schemaFragDone  bool

	// schemaHookState tracks the canvas hooks the header-to-schema flow
	// installs on alterable Tables (add-column publisher, header rename,
	// header menu items). Kept so a canvas rebuild re-points instead of
	// stacking subscriptions — core.Publisher never compacts.
	schemaHookState *schemaHookState

	// schemaEditsBusy holds the DSL tables with a schema edit in flight
	// (configure_data_schema.go). UI goroutine only.
	schemaEditsBusy map[string]bool

	// sideTabs is the right-hand strip (canvas-page-side-tabs). nil until
	// populateSideTabs runs during Wire.
	sideTabs *inputs.TabView
	// notesList is the Notes tab's cards.NotesList index, resolved in
	// populateSideTabs.
	notesList *cards.NotesList
	// notesPanel is the active design panel the Notes tab follows, and
	// notesUnsub drops its notes-changed subscription when the active
	// design changes. UI goroutine only.
	notesPanel *cards.DesignTicketPanel
	notesUnsub func()
	// designTabs tracks the open design tabs by design id, in tab order;
	// a tab's page is the *cards.DesignTicketPanel for the id.
	designTabs map[string]*cards.DesignTicketPanel
	// lastDesignPoll bounds how often an active running design tab is
	// re-read. UI goroutine only.
	lastDesignPoll time.Time
	// linkClient, when set, serves the file↔design link bar instead of
	// the live client over the app settings. Tests set it to a fake.
	linkClient linkClient
	// fileNotes holds each file tab's own notes. UI goroutine only.
	fileNotes map[*widgets.Canvas]*cards.FileNotes
	// sendClient, when set, serves Send for a round instead of the live
	// client. Tests set it to a fake.
	sendClient sendClient
	// sendShown records the send row's visibility for tests.
	sendShown bool
	// linkState, linkPath and linkNextPoll track the open design the
	// link bar last named, so frame can re-check it while designing or
	// building. linkShown records the row's visibility for tests.
	linkState    string
	linkPath     string
	linkNextPoll time.Time
	// drafts are the drafts of designs that are open, by the path of the
	// copy that their tab edits.
	drafts map[string]*draftTab
	// partNames are what designer-parts-choice offers.
	partNames string
	linkShown bool
	// linkDesignID is the design id the bar last looked up for the
	// active design tab, so a repeated bundle load re-checks it.
	linkDesignID string
	// linkDesignUnsub drops the active design tab's notes-changed
	// subscription when the tab changes.
	linkDesignUnsub func()
	// linkStartDialog is the open Start design dialog, if any.
	linkStartDialog *dialogs.Dialog
	// canvasClosing and projectSwitchDoSwitch hold the pending target of
	// the declared confirm dialogs (canvas-close-confirm,
	// project-switch-confirm) between opening and the button click; cleared
	// when the dialog closes.
	canvasClosing         *widgets.Canvas
	projectSwitchDoSwitch func()
	// linkStartRepo and linkStartFile remember the file the open Start
	// design dialog was opened for.
	linkStartRepo string
	linkStartFile string
	// linkAction is the bar button's current handler.
	linkAction func()

	// uiQueue holds work handed back to the UI goroutine by postUI, run by
	// drainUI from OnUpdate. uiMu guards it: postUI is called from other
	// goroutines.
	uiMu    sync.Mutex
	uiQueue []func()

	// projectRoot is the open project's root directory, set by OpenProject
	// (and defaulting to "" until then). page.new seeds its dialog here
	// so new pages land in the open project instead of the launch cwd.
	projectRoot string

	// homeRoot is the launch checkout, captured when the explorer wires
	// up. Switching back to it restores the full workspace roots; any
	// other project opens with exactly itself. See projectExplorerRoots.
	homeRoot string
	// tabs keeps the canvas tabs level with a project that is on the server, whose files
	// others change too. Nil on the desktop: there a save just writes the files.
	tabs *tabFiles
	// startProject and createProject replace the folder on this machine that project.new
	// asks for and the wizard makes, when projects are on the server; else nil.
	startProject  func()
	createProject func(name string, opts ProjectOptions, done func(why string))
	// quiet keeps OpenCanvasTab from raising the Designer.
	quiet bool
	// palette are the rows of the widget palette, which change with the project.
	palette *paletteRows

	activeDocChanged core.Publisher[ActiveDocEvent]
	statusChanged    core.Publisher[notify.Note]
	raiseRequested   core.Publisher[struct{}]
	// projectChanged fires with the new root after a project switch
	// completes, so the host can retarget server-bound state.
	projectChanged core.Publisher[string]
}

// NewDesigner builds the Designer page layout. Wire() must be called
// after construction to install runtime behaviour (explorer, palette,
// inspector, connector, canvas-tab routing).
func NewDesigner() *Designer {
	shippedVariants()
	d := &Designer{BaseWidget: core.NewBaseWidget("designer")}
	d.Build()
	d.watchDesignsList()
	d.OnUpdate = d.frame
	return d
}

// SubscribeActiveDocChanged registers fn to be called whenever the active
// canvas tab changes. fn receives the new active document (nil if no tab
// is open) and its on-disk path. Returns an unsubscribe handle.
func (d *Designer) SubscribeActiveDocChanged(fn func(*models.Document, string)) func() {
	return d.activeDocChanged.Subscribe(func(e ActiveDocEvent) { fn(e.Doc, e.Path) })
}

// SubscribeNotified registers fn to be called when Designer emits a shell
// note (selection feedback, open success/failure, schema edits). Returns
// an unsubscribe handle.
func (d *Designer) SubscribeNotified(fn func(notify.Note)) func() {
	return d.statusChanged.Subscribe(fn)
}

// SubscribeRaiseRequested registers fn to be called when Designer wants
// its entry raised on the host's nav-rail (after opening a doc into a
// canvas tab). Returns an unsubscribe handle.
func (d *Designer) SubscribeRaiseRequested(fn func()) func() {
	return d.raiseRequested.Subscribe(func(struct{}) { fn() })
}

// SubscribeProjectChanged registers fn to be called whenever a project
// switch completes. fn receives the new project root. Hosts retarget
// server-bound state here (omni binding, wiki, file backends). Returns
// an unsubscribe handle.
func (d *Designer) SubscribeProjectChanged(fn func(string)) func() {
	return d.projectChanged.Subscribe(fn)
}

// declareDesignerActions records every action Designer owns onto reg: file
// I/O on the canvas (file.new, file.open, file.save, file.saveAs,
// file.exportGo), page/project creation, undo/redo, and preview. Each id
// is declared once; re-declaring (Files ensuring overlap first) is a
// no-op so construction order never matters.
func declareDesignerActions(reg *action.Registry) {
	pathParam := func() []action.Param {
		return []action.Param{{
			Name:     "path",
			Type:     gcatalog.FieldString,
			Required: false,
			Doc:      "A non-empty path is used directly and no picker opens.",
		}}
	}
	for _, a := range []action.Action{
		{ID: "file.new", Label: "New"},
		{ID: "page.new", Label: "New Page…"},
		{ID: "project.new", Label: "New Project…"},
		{ID: "file.open", Label: "Open", Params: pathParam()},
		{ID: "file.save", Label: "Save"},
		{ID: "file.saveAs", Label: "Save As…", Params: pathParam()},
		{ID: "file.exportGo", Label: "Export Go", Params: pathParam()},
		{ID: "edit.undo", Label: "Undo"},
		{ID: "edit.redo", Label: "Redo"},
		{ID: "view.preview", Label: "Preview"},
	} {
		_ = reg.Declare(a)
	}
}

// designerChatScope names the chat scope key the open tabs are stored
// under: "designer" before a project is bound, otherwise
// "designer:<project root base name>".
func designerChatScope(projectDir string) string {
	if projectDir == "" {
		return "designer"
	}
	return "designer:" + filepath.Base(projectDir)
}

// rescopeChat keys the Chat tab's open tabs to the project at dir. The
// project switch calls it directly; a missing Chat1 is a no-op.
func (d *Designer) rescopeChat(dir string) {
	if chat, ok := core.FindByID(d, "Chat1").(*cards.ChatTabsPanel); ok && chat != nil {
		chat.SetScope(designerChatScope(dir))
	}
}

// RegisterCommands declares every action Designer owns once and binds its
// handler at the designer page's root widget, plus application-wide for ids
// Files does not override (so shell chrome, shortcuts, palettes and saved
// layouts resolve them from anywhere). Overlaps (file.save, edit.undo,
// edit.redo) bind scoped-only here; Files owns their application-wide
// editor-first handler, so registration order never matters: focus inside
// Files resolves to Files, focus in the designer to the designer, and
// anywhere else to Files' editor-first fallback. status is the status-bar
// feedback hook.
func (d *Designer) RegisterCommands(reg *action.Registry, status notify.Func) {
	declareDesignerActions(reg)
	// The Chat tab is a tabbed panel: every tab is a whole TicketChatPanel,
	// and the person's open tabs are restored per scope. The panel answers
	// through the application's own actions too: the registry reaches every
	// tab's panel so `/` lists them and the built-in loop can run them as
	// tools, and the standard host dialog serves as file picker. The scope
	// keys the open tabs to the project, so a project switch re-scopes the
	// panel (rescopeChat). A missing Chat1 (a layout edit that dropped it) is a no-op,
	// not a panic.
	if chat, ok := core.FindByID(d, "Chat1").(*cards.ChatTabsPanel); ok && chat != nil {
		chat.SetActionRegistry(reg)
		chat.SetFilePicker(func(title string, filters []files.FileFilter, onPick func(path string)) {
			openFilePickerWithFilters(d, title, "", "", filters, onPick)
		})
		chat.SetScope(designerChatScope(gql.ProjectDir()))
		chat.Start()
	}
	bindScoped := func(id string, run func()) {
		h := action.Handler{Run: func(context.Context, action.Args) (action.Result, error) {
			run()
			return action.Result{}, nil
		}}
		_, _ = reg.Handle(d, id, h)
	}
	bindBoth := func(id string, run func()) {
		h := action.Handler{Run: func(context.Context, action.Args) (action.Result, error) {
			run()
			return action.Result{}, nil
		}}
		_, _ = reg.Handle(d, id, h)
		_, _ = reg.Handle(nil, id, h)
	}
	// bindBothArgs is bindBoth for a handler that reads its action.Args.
	bindBothArgs := func(id string, run func(action.Args)) {
		h := action.Handler{Run: func(_ context.Context, args action.Args) (action.Result, error) {
			run(args)
			return action.Result{}, nil
		}}
		_, _ = reg.Handle(d, id, h)
		_, _ = reg.Handle(nil, id, h)
	}
	bindBoth("file.new", func() {
		d.OpenCanvasTab("")
	})
	bindBoth("page.new", func() {
		dir := d.projectRoot
		if dir == "" && d.tabs != nil {
			status.Info("page.new", sentence(errNoServerProject))
			return
		}
		if dir == "" {
			var err error
			dir, err = os.Getwd()
			if err != nil {
				dir = "."
			}
		}
		d.showNewPageDialog(dir, status, nil)
	})
	bindBoth("project.new", func() {
		if d.startProject != nil {
			d.startProject()
			return
		}
		d.showNewProjectDialog(status)
	})
	bindBothArgs("file.open", func(args action.Args) {
		// A non-empty path argument names the file directly (tests,
		// scripts, chat tools). Otherwise pop the file picker; cancel does
		// nothing.
		if path, _ := args.String("path"); path != "" {
			d.OpenCanvasTab(path)
			return
		}
		if d.projectRoot == "" && d.tabs != nil {
			status.Info("open", sentence(errNoServerProject))
			return
		}
		d.openFile("Open", "untitled"+docExt, d.ActivePath(), func(path string) {
			if path == "" {
				return
			}
			d.OpenCanvasTab(path)
		})
	})
	bindScoped("file.save", func() {
		d.Save(status)
	})
	bindBothArgs("file.saveAs", func(args action.Args) {
		if d.ActiveCanvas() == nil {
			status.Info("save", "Nothing to save.")
			return
		}
		if path, _ := args.String("path"); path != "" {
			d.SaveAs(path, status)
			return
		}
		if d.projectRoot == "" && d.tabs != nil {
			status.Info("save", sentence(errNoServerProject))
			return
		}
		d.openFile("Save As", "untitled"+docExt, d.ActivePath(), func(path string) {
			if path == "" {
				return
			}
			d.SaveAs(path, status)
		})
	})
	bindBothArgs("file.exportGo", func(args action.Args) {
		if path, _ := args.String("path"); path != "" {
			d.Export(path, status)
			return
		}
		d.openFile("Export Go", "exported.go", d.ActivePath(), func(path string) {
			if path == "" {
				return
			}
			d.Export(path, status)
		})
	})
	bindScoped("edit.undo", func() {
		d.Undo(status)
	})
	bindScoped("edit.redo", func() {
		d.Redo(status)
	})
	bindBoth("view.preview", func() {
		if inBrowser() {
			status.Info("preview", desktopOnly("Preview"))
			return
		}
		path, done, err := d.previewPath()
		if err == nil {
			err = launchPreview(path, done)
		}
		if err != nil {
			status.Error("preview", "Preview failed: "+err.Error())
			return
		}
		status.Info("preview", "Previewing "+path+" (close the window to return).")
	})
}

// openFile opens the file picker through the pickFile seam, falling back
// to openFilePicker mounted under the designer.
func (d *Designer) openFile(title, defaultName, activePath string, onPick func(path string)) {
	if d.pickFile != nil {
		d.pickFile(title, defaultName, activePath, onPick)
		return
	}
	openFilePicker(d, title, defaultName, activePath, onPick)
}

// openDir opens the directory picker through the pickDir seam, falling
// back to openDirPicker mounted under the designer.
func (d *Designer) openDir(title, activePath string, onPick func(path string)) {
	if d.pickDir != nil {
		d.pickDir(title, activePath, onPick)
		return
	}
	openDirPicker(d, title, activePath, onPick)
}

// PromptOpenProject runs the Open Project flow: the dirs-only picker (the
// pickDir seam) opens seeded at the active document, and a pick opens that
// project. Cancel no-ops. Hosts that gate on sibling state (file editors)
// call OpenProject after their own prompt instead of going through here.
func (d *Designer) PromptOpenProject(status notify.Func) {
	d.openDir("Open Project", d.ActivePath(), func(dir string) {
		if dir == "" {
			return
		}
		d.OpenProject(dir, status)
	})
}

// showNewProjectDialog presents the New Project wizard as a modal. The
// ProjectDialog content (a Stepper with Project, Layout, and Theme
// steps declared in its own pages/project_dialog.glimmer.go) is hosted in a
// dialogs.Dialog so it gets the backdrop, centering, and ESC-to-dismiss for
// free. On Create it scaffolds the project — shell layout, theme snapshot
// — and opens its project.go in a
// canvas tab; Cancel restores the pre-wizard theme and just dismisses.
func (d *Designer) showNewProjectDialog(status notify.Func) {
	content := NewProjectDialog()
	modal := dialogs.NewDialog("new-project-dialog")
	modal.MaxWidthVariant = dialogs.DialogMaxWidthMD
	modal.FullWidth = true
	modal.SetContent(content)
	modal.SetParent(d) // anchor so Layout/hit-testing route through the tree

	if d.createProject != nil {
		content.inRepository()
	}
	content.OnCreate = func(kind int, path string) {
		opts := ProjectOptions{
			Shell:     content.Shell(),
			Kind:      kind,
			ServerURL: content.ServerURL(),
			Theme:     content.ThemeTokens(),
			HasTheme:  true,
		}
		if d.createProject != nil {
			content.setRunning(true)
			d.createProject(path, opts, func(why string) {
				content.setRunning(false)
				if why != "" {
					content.setError(why)
					return
				}
				modal.Close()
			})
			return
		}
		if err := CreateNewProjectWithOptions(path, opts); err != nil {
			content.setError("Couldn't create project: " + err.Error())
			return
		}
		modal.Close()
		d.OpenCanvasTab(filepath.Join(path, "project.go"))
		msg := describeNewProject(path, opts)
		if kind == ProjectKindBootstrap {
			// The scaffold is GUI-only; its server is provisioned now
			// (database, port, binding, workspace registration) so
			// `omni dev --all` picks the project up with no extra step.
			// Best-effort: the message carries the manual one-liner when
			// provisioning fails rather than failing the creation.
			msg += " — " + provisionBootstrapServer(path)
		}
		status.Success("project:"+path, msg)
	}
	content.OnCancel = modal.Close

	w, h := pickerBounds(d)
	modal.Show(w, h)
}

// describeNewProject summarizes what the wizard scaffolded: where and which
// shell.
func describeNewProject(path string, opts ProjectOptions) string {
	msg := "Project created at " + path + " (" + string(opts.Shell) + ")"
	return msg
}

// Save persists the active canvas's document. The canvas without a Path
// is given the default "untitled" name (and tab label) before writing.
// status reports the one-line outcome (success or failure) as a note.
func (d *Designer) Save(status notify.Func) {
	c := d.canvas
	if c == nil {
		status.Info("save", "Nothing to save.")
		return
	}
	path, err := d.nameCanvas(c, d.canvasTabs.Active())
	if err == nil {
		err = d.writeCanvas(c, path)
	}
	if err != nil {
		status.Error(saveTopic+path, "Save failed: "+err.Error())
		return
	}
	c.MarkSaved()
	d.refreshDirtyTabs()
	d.saySaved(path, status)
}

// SaveAs writes the active canvas's document to path and re-labels the
// tab. Caller is responsible for picking the path (typically via file
// picker) — SaveAs is the post-pick commit step.
func (d *Designer) SaveAs(path string, status notify.Func) {
	c := d.canvas
	if c == nil {
		status.Info("save", "Nothing to save.")
		return
	}
	if d.tabs != nil {
		path = filepath.Clean(path)
	}
	if err := d.mayWrite(path); err != nil {
		status.Error(saveTopic+path, "Not saved: "+err.Error()+".")
		return
	}
	var err error
	if d.tabs != nil {
		err = d.writeServerCanvas(c, path, overPicked, nil)
	} else {
		c.Path = path
		if d.canvasTabs != nil {
			d.canvasTabs.SetTabLabel(d.canvasTabs.Active(), canvasTabLabel(path))
		}
		err = d.writeCanvas(c, path)
	}
	if err != nil {
		status.Error(saveTopic+path, "Save failed: "+err.Error())
		return
	}
	c.MarkSaved()
	d.refreshDirtyTabs()
	if d.tabs != nil {
		d.saySaved(path, status)
		return
	}
	status.Success(saveTopic+path, "Saved as "+d.shownPath(path))
}

// SaveAllCanvases writes every open canvas tab to disk. Returns the
// number of successful writes and a list of "path: error" strings for
// failures so MainPage can fold them into a cross-page rollup.
func (d *Designer) SaveAllCanvases() (saved int, failures []string) {
	if d.canvasTabs == nil {
		return 0, nil
	}
	stack := d.canvasTabs.Stack()
	var order, sameFolder []int
	for i := 0; i < stack.Count(); i++ {
		if c, _ := widgets.CanvasIn(stack.PageAt(i)); c == nil {
			continue
		} else if d.tabs == nil || c.IsDirty() {
			order = append(order, i)
		} else {
			sameFolder = append(sameFolder, i)
		}
	}
	for n, i := range append(order, sameFolder...) {
		c, _ := widgets.CanvasIn(stack.PageAt(i))
		if n >= len(order) && !d.variantsUnsaved(c) { // else no save so far wrote its variants
			continue
		}
		path, err := d.nameCanvas(c, i)
		if err == nil {
			err = d.writeCanvas(c, path)
		}
		if err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", d.shownPath(path), err))
			continue
		}
		c.MarkSaved()
		d.refreshDirtyTabs()
		if d.tabs != nil && d.tabs.onlyHere(path) {
			d.saySaved(path, d.emitNote)
		}
		saved++
	}
	return saved, failures
}

// Export writes the active canvas's document as a standalone Go program
// to path. Used by file.exportGo after the file picker resolves.
func (d *Designer) Export(path string, status notify.Func) {
	c := d.canvas
	if c == nil {
		status.Info("export", "Nothing to export.")
		return
	}
	src, err := ExportGo(d.registry, c.Doc(), "main")
	if err != nil {
		status.Error("export:"+path, "Export failed: "+err.Error())
		return
	}
	if err = d.mayWrite(path); err == nil {
		err = os.WriteFile(path, src, 0o644)
	}
	if err != nil {
		status.Error("export:"+path, "Export write failed: "+err.Error())
		return
	}
	status.Success("export:"+path, "Exported Go to "+path)
}

// Undo pops one step off the active canvas's undo stack and refreshes
// the inspector + baseline.
func (d *Designer) Undo(status notify.Func) {
	c := d.canvas
	if c == nil {
		status.Info("undo", "Nothing to undo.")
		return
	}
	if !c.Undo() {
		status.Info("undo", "Nothing to undo.")
		return
	}
	d.refreshInspector()
	d.clearInspectorBaseline()
	// The canvas already shows the undone step, so no note carries the
	// label; Clear retires any earlier note on the topic.
	status.Clear("undo")
}

// Redo pushes one step back onto the active canvas and refreshes the
// inspector + baseline.
func (d *Designer) Redo(status notify.Func) {
	c := d.canvas
	if c == nil {
		status.Info("redo", "Nothing to redo.")
		return
	}
	if !c.Redo() {
		status.Info("redo", "Nothing to redo.")
		return
	}
	d.refreshInspector()
	d.clearInspectorBaseline()
	status.Clear("redo")
}

// previewPath returns a filesystem path the preview binary can read from.
// When the active canvas is saved and clean, its real path is returned.
// Otherwise the doc is serialised to a tempfile so the preview reflects
// exactly what would be saved. The caller calls done when nothing reads the
// path any more.
func (d *Designer) previewPath() (path string, done func(), err error) {
	c := d.canvas
	if c == nil {
		return "", nil, errors.New("no active canvas")
	}
	if c.Path != "" && !c.IsDirty() {
		return c.Path, func() {}, nil
	}
	// A folder of its own, as the variants go beside the page.
	dir, err := os.MkdirTemp("", "garnish-preview-*")
	if err != nil {
		return "", nil, fmt.Errorf("create temporary folder: %w", err)
	}
	done = func() { _ = os.RemoveAll(dir) }
	tmpPath := filepath.Join(dir, "garnish-preview"+docExt)
	if err := writeDoc(tmpPath, c.Doc(), d.registry); err != nil {
		done()
		return "", nil, fmt.Errorf("save tempfile: %w", err)
	}
	return tmpPath, done, nil
}

// ActivePath returns the path of the active canvas's document, or "" if
// no canvas is open. Used by the file picker to seed its initial dir.
func (d *Designer) ActivePath() string {
	if d.canvas == nil {
		return ""
	}
	return d.canvas.Path
}

// ActiveDoc returns the active canvas's document, or nil if no canvas is open.
// Lets a page that wires before the first activeDocChanged publish start from
// the document that is already open rather than a placeholder.
func (d *Designer) ActiveDoc() *models.Document {
	if d.canvas == nil {
		return nil
	}
	return d.canvas.Doc()
}

// formatSaveAllRollup builds the toast text for a cross-page save-all.
// Kept here because the format is shared with file.saveAll's command.
func formatSaveAllRollup(saved int, failures []string, editorFail int) string {
	if len(failures) > 0 || editorFail > 0 {
		msg := fmt.Sprintf("Save All: %d ok, %d failed", saved, len(failures)+editorFail)
		if len(failures) > 0 {
			msg += " (" + strings.Join(failures, "; ") + ")"
		}
		return msg
	}
	return fmt.Sprintf("Saved all (%d files)", saved)
}
