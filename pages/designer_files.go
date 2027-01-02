package pages

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"example.com/garnish/app/atomicfile"
	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/variantio"
	"example.com/garnish/app/notify"
	"example.com/garnish/app/projectsync"
	"example.com/garnish/cards"
	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
)

// This file is the Designer on a project whose files change under its tabs, which is so
// in the browser build: app/projectsync writes there what others saved. A save writes a
// page as a whole, so it must not go over a file that is another one than the tab was
// loaded from.

// pageFiles are the files that one save of a page writes: the page, the models beside it
// and the folder's variants. The content is by path; a file that is not there has no entry.
type pageFiles map[string][]byte

func readPageFiles(page string) pageFiles {
	dir := filepath.Dir(page)
	paths, _ := filepath.Glob(filepath.Join(dir, modelsDir, "*.go"))
	return readFiles(append(paths, page, filepath.Join(dir, variantio.FileName)))
}

// readFiles reads those of the files that are there.
func readFiles(paths []string) pageFiles {
	out := pageFiles{}
	for _, p := range paths {
		if b, err := os.ReadFile(p); err == nil {
			out[p] = b
		}
	}
	return out
}

func (f pageFiles) same(other pageFiles, path string) bool {
	a, inA := f[path]
	b, inB := other[path]
	return inA == inB && string(a) == string(b)
}

// paths lists the files of all sets, in order.
func pagePaths(sets ...pageFiles) []string {
	var out []string
	for _, s := range sets {
		for p := range s {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// write makes the files on the disk, which are old, these ones.
func (f pageFiles) write(old pageFiles) error {
	var failed error
	for _, p := range pagePaths(f, old) {
		if f.same(old, p) {
			continue
		}
		var err error
		if b, ok := f[p]; ok {
			if err = os.MkdirAll(filepath.Dir(p), 0o755); err == nil {
				err = atomicfile.Write(p, b, 0o644)
			}
		} else {
			err = os.Remove(p)
		}
		failed = errors.Join(failed, err)
	}
	return failed
}

// saveClash is a file that a save could not merge: the tab was loaded from base, would
// write mine, and the disk has theirs meanwhile. Nil is a file that is not there.
type saveClash struct {
	path, why          string
	base, mine, theirs []byte
}

// clashError refuses a save of page; nothing was written.
type clashError struct {
	page    string
	over    saveOver
	clashes []saveClash
}

// Error implements error, for the note of a failed save.
func (e *clashError) Error() string {
	return fmt.Sprintf("somebody else changed %s meanwhile, and %s. Choose which version stays.",
		filepath.Base(e.clashes[0].path), e.clashes[0].why)
}

// tabFiles knows, for every canvas tab, the files it was loaded from.
//
// **invariant:** a save leaves nothing out that others wrote since the tab was loaded,
// but what the person chose to drop (save with mine).
type tabFiles struct {
	// step runs a function that reads or writes files as one step for whoever else
	// writes there.
	step func(func() error) error
	// clash asks the person about a save that was refused.
	clash func(c *widgets.Canvas, e *clashError)
	// onlyHere reports whether a file is never sent, because a .gitignore excludes it.
	onlyHere func(file string) bool
	// folder is the open project's in the repository, "" for its root.
	folder func() string

	loaded map[*widgets.Canvas]pageFiles
	// variants is, by folder, the file that the catalog's variants of it came from. All
	// tabs of the folder share those.
	variants map[string]pageFiles

	mu   sync.Mutex
	busy map[string]bool // the files that a tab with unsaved edits will write
}

func newTabFiles(step func(func() error) error, clash func(*widgets.Canvas, *clashError)) *tabFiles {
	return &tabFiles{step: step, clash: clash, onlyHere: func(string) bool { return false }, folder: func() string { return "" }, loaded: map[*widgets.Canvas]pageFiles{}, variants: map[string]pageFiles{}}
}

// opened takes note of a tab that has just been loaded or saved. variants says that the
// catalog has the folder's variants from the file as it is, or that they were saved to it.
func (t *tabFiles) opened(c *widgets.Canvas, variants bool) {
	if c.Path == "" {
		return
	}
	now := readPageFiles(c.Path)
	t.loaded[c] = now
	if variants {
		t.fromFile(filepath.Dir(c.Path), now)
	}
}

// fromFile notes that the variants of dir come from the file among files.
func (t *tabFiles) fromFile(dir string, files pageFiles) {
	t.variants[dir] = pageFiles{}
	v := filepath.Join(dir, variantio.FileName)
	if b, ok := files[v]; ok {
		t.variants[dir][v] = b
	}
}

func (t *tabFiles) closed(c *widgets.Canvas) { delete(t.loaded, c) }

// base is what the tab's document comes from, for a save to path. A file it knows nothing
// about counts as it is on the disk.
func (t *tabFiles) base(c *widgets.Canvas, path string, disk pageFiles) pageFiles {
	dir := filepath.Dir(path)
	out := pageFiles{}
	loaded, known := t.loaded[c]
	for _, p := range pagePaths(loaded, disk) {
		from := loaded
		switch v, shared := t.variants[dir]; {
		case filepath.Base(p) == variantio.FileName && shared:
			from = v
		case !known, p == path && loaded[p] == nil, filepath.Dir(p) != dir && filepath.Dir(p) != filepath.Join(dir, modelsDir):
			from = disk
		}
		if b, ok := from[p]; ok {
			out[p] = b
		}
	}
	for p := range out {
		if hasGoExt(p) && p != path {
			delete(out, p) // the page this tab had before it was renamed
		}
	}
	return out
}

// saveOver is what a save may do to a file that is not the one its tab was loaded from.
type saveOver int

const (
	overNothing saveOver = iota // merge what others wrote, and refuse what cannot be merged
	overPicked                  // as well, but the person has picked the page's file
)

// save writes c's document to path with everything a save writes. What others wrote since
// the tab was loaded is merged in; merged says that the disk now has more than the tab. The
// tab's version stays where the two cannot be merged and theirs is one that the person was
// shown before they chose.
//
// **On error:** *clashError, or that of writing. The files are then as they were.
func (t *tabFiles) save(c *widgets.Canvas, path string, reg *catalog.Registry, over saveOver, shown []saveClash) (merged bool, err error) {
	err = t.step(func() error {
		disk, entry := readPageFiles(path), entryFiles(path)
		refuse := func(err error) error {
			return errors.Join(err, disk.write(readPageFiles(path)), entry.write(entryFiles(path)))
		}
		base := t.base(c, path, disk)
		if c.Path == "" && over != overPicked {
			delete(base, path) // the name was free, so whoever has it by now is somebody else
		}
		if err := base.write(disk); err != nil {
			return refuse(err)
		}
		if err := writeDoc(path, c.Doc(), reg); err != nil {
			if v := new(variantsError); errors.As(err, &v) {
				err = fmt.Errorf("the variants of its folder cannot be saved, so the page was not either: %w", v.err)
			}
			return refuse(err)
		}
		ours := readPageFiles(path)
		result, clashes := mergePageFiles(base, ours, disk, shown)
		if len(clashes) > 0 {
			return refuse(&clashError{path, over, clashes})
		}
		for _, p := range pagePaths(result, ours) {
			merged = merged || !result.same(ours, p)
		}
		return result.write(ours)
	})
	return merged, err
}

func mergePageFiles(base, mine, theirs pageFiles, shown []saveClash) (out pageFiles, clashes []saveClash) {
	out = pageFiles{}
	for _, p := range pagePaths(base, mine, theirs) {
		from, why := mine, ""
		var b []byte
		switch {
		case base.same(theirs, p), mine.same(theirs, p):
		case base.same(mine, p):
			from = theirs
		case mine[p] == nil:
			why = "you deleted it"
		case theirs[p] == nil:
			why = "they deleted it"
		default:
			b, why = projectsync.Merge(p, base[p], mine[p], theirs[p])
		}
		switch {
		case why != "" && !slices.ContainsFunc(shown, func(s saveClash) bool {
			return s.path == p && (s.theirs == nil) == (theirs[p] == nil) && bytes.Equal(s.theirs, theirs[p])
		}):
			clashes = append(clashes, saveClash{p, why, base[p], mine[p], theirs[p]})
		case b != nil && why == "":
			out[p] = b
		default:
			if b, ok := from[p]; ok {
				out[p] = b
			}
		}
	}
	return out, clashes
}

// look notes which files the tabs with unsaved edits will write, for Busy.
func (t *tabFiles) look(d *Designer) {
	busy := map[string]bool{}
	d.eachCanvas(func(_ int, c *widgets.Canvas) {
		if c.Path != "" && d.tabUnsaved(c) {
			busy[c.Path] = true
			busy[filepath.Join(filepath.Dir(c.Path), modelsDir)] = true
			busy[filepath.Join(filepath.Dir(c.Path), variantio.FileName)] = true
		}
	})
	t.mu.Lock()
	defer t.mu.Unlock()
	t.busy = busy
}

// Busy reports whether a tab holds edits it will save to file. Any goroutine may ask.
func (t *tabFiles) Busy(file string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.busy[file] || t.busy[filepath.Dir(file)]
}

// eachCanvas calls fn for the open canvas tabs from the last to the first, so fn may
// close its own.
func (d *Designer) eachCanvas(fn func(i int, c *widgets.Canvas)) {
	if d.canvasTabs == nil {
		return
	}
	for i := d.canvasTabs.Stack().Count() - 1; i >= 0; i-- {
		if c, _ := widgets.CanvasIn(d.canvasTabs.Stack().PageAt(i)); c != nil {
			fn(i, c)
		}
	}
}

// errNoServerProject is for a page that would have no folder to go to.
var errNoServerProject = errors.New("open a project or create one first")

// errOutside is for a file that would not be part of the project: nothing sends it, and it
// goes when the person signs out.
var errOutside = errors.New("this place is not in the project, so nothing would send it to the server. Choose a folder of the project")

// mayWrite refuses, in the browser, a file or folder that is not in the open project,
// wherever its links and ".." lead. Everything that lets a person say where something is
// written asks it before it writes.
func (d *Designer) mayWrite(path string) error {
	switch {
	case d.tabs == nil:
		return nil
	case d.projectRoot == "":
		return errNoServerProject
	case !isBelow(d.projectRoot, path):
		return errOutside
	}
	return nil
}

// isBelow reports whether path, which need not be there, is in root when links are
// followed.
func isBelow(root, path string) bool {
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return false
	}
	full, err := filepath.Abs(path)
	if err != nil || slices.Contains(strings.Split(filepath.ToSlash(path), "/"), "..") {
		return false // after a link ".." leads elsewhere than the text says
	}
	rest := ""
	for {
		if _, err := os.Lstat(full); err == nil {
			break
		}
		if full == filepath.Dir(full) {
			return false
		}
		full, rest = filepath.Dir(full), filepath.Join(filepath.Base(full), rest)
	}
	if full, err = filepath.EvalSymlinks(full); err != nil {
		return false // a link to nothing: writing would make the file there
	}
	rel, err := filepath.Rel(root, filepath.Join(full, rest))
	return err == nil && rel != "." && filepath.IsLocal(rel)
}

// desktopOnly says that what starts a program is not to be had here.
func desktopOnly(what string) string {
	return what + " needs the desktop app: a browser cannot start programs."
}

// sentence is an error as a sentence of its own.
func sentence(err error) string {
	s := err.Error()
	return strings.ToUpper(s[:1]) + s[1:] + "."
}

// nameCanvas returns the path to save a tab to: the tab's, or the default name for one
// without a file. In the browser the tab gets that with its first save (writeServerCanvas).
func (d *Designer) nameCanvas(c *widgets.Canvas, tab int) (string, error) {
	if c.Path != "" {
		return c.Path, nil
	}
	path := "untitled" + docExt
	if d.tabs != nil {
		if d.projectRoot == "" {
			return path, errNoServerProject
		}
		dir := filepath.Join(d.projectRoot, "pages")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return path, err
		}
		return freeName(dir), nil
	}
	c.Path = path
	d.canvasTabs.SetTabLabel(tab, canvasTabLabel(path))
	return path, nil
}

// freeName is the default name of a page in dir, with a number if there is such a file.
func freeName(dir string) string {
	path := filepath.Join(dir, "untitled"+docExt)
	for i := 2; exists(path); i++ {
		path = filepath.Join(dir, fmt.Sprintf("untitled_%d%s", i, docExt))
	}
	return path
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// writeCanvas saves c's document to path.
func (d *Designer) writeCanvas(c *widgets.Canvas, path string) error {
	if dt := d.drafts[path]; dt != nil {
		return d.saveDraft(c, dt)
	}
	if d.tabs == nil {
		return saveDoc(path, c.Doc(), d.registry)
	}
	return d.writeServerCanvas(c, path, overNothing, nil)
}

// writeServerCanvas is writeCanvas with a project of the server, see tabFiles.save. path
// becomes c's own only when that succeeds: a tab that failed to become a page is still none.
func (d *Designer) writeServerCanvas(c *widgets.Canvas, path string, over saveOver, shown []saveClash) error {
	if err := d.mayWrite(path); err != nil {
		return err
	}
	merged, err := d.tabs.save(c, path, d.registry, over, shown)
	var clash *clashError
	if errors.As(err, &clash) {
		d.tabs.clash(c, clash)
	}
	if err != nil {
		return err
	}
	variantsSaved(filepath.Dir(path))
	if c.Path != path {
		c.Path = path
		d.canvasTabs.SetTabLabel(d.canvasIndex(c), canvasTabLabel(path))
	}
	if merged {
		return d.reloadCanvas(c)
	}
	d.tabs.opened(c, true)
	return nil
}

// fileStep runs fn, which reads and writes files of the project, as one step.
func (d *Designer) fileStep(fn func() error) error {
	if d.tabs == nil {
		return fn()
	}
	return d.tabs.step(fn)
}

// reloadCanvas shows c's file as it is on the disk now.
func (d *Designer) reloadCanvas(c *widgets.Canvas) error {
	return d.tabs.step(func() error { return d.reloadPage(c) })
}

// reloadPage is reloadCanvas within a step.
func (d *Designer) reloadPage(c *widgets.Canvas) error {
	doc, variants, err := d.readPage(c.Path)
	if err != nil {
		return err
	}
	c.Reload(doc)
	d.tabs.opened(c, variants)
	d.refreshCanvasDirtyTab(d.canvasIndex(c))
	if c == d.canvas {
		d.activateCanvasTab(d.canvasTabs.Active())
	}
	d.frontVariants()
	return nil
}

// readPage loads the page at path. The catalog gets the variants of its folder as the file
// has them. But unsaved ones stay, and variants is false.
func (d *Designer) readPage(path string) (doc *models.Document, variants bool, err error) {
	if d.tabs == nil {
		doc, err = openDoc(path, d.registry)
		return doc, true, err
	}
	dir := filepath.Dir(path)
	was := variantFolders[dir]
	variants = !slices.Contains(unsavedVariants, dir)
	before := append(madeVariants(), variantsOf(dir)...)
	unregisterVariants(dir) // else those stay that are not in the file any more
	doc, err = openDoc(path, d.registry)
	if (!variants || err != nil) && dir == loadedVariantsDir {
		unregisterVariants(dir)
		_ = variantio.RegisterAll(before)
		variantFolders[dir] = folderVariants{file: was.file}
		variantsTouched()
	}
	return doc, variants, err
}

// filesChanged brings the tabs, the explorer and the palette up to date after somebody
// else wrote or removed these files. A tab with edits stays as it is: its save merges.
func (d *Designer) filesChanged(changed []projectsync.FileChange) {
	var custom, code bool
	dirs, touched := map[string]bool{}, map[string]bool{}
	for _, f := range changed {
		dirs[filepath.Dir(f.File)] = true
		touched[f.File] = true
		if filepath.Base(filepath.Dir(f.File)) == modelsDir {
			touched[filepath.Dir(f.File)] = true
		}
		custom = custom || hasGoExt(f.File)
		code = code || strings.HasSuffix(f.File, ".go")
	}
	d.eachCanvas(func(i int, c *widgets.Canvas) {
		dir := filepath.Dir(c.Path)
		if c.Path == "" || c.IsDirty() ||
			!touched[c.Path] && !touched[filepath.Join(dir, modelsDir)] && !touched[filepath.Join(dir, variantio.FileName)] {
			return
		}
		if !exists(c.Path) {
			if d.closeLoses(c) { // the variants
				return
			}
			d.removeCanvasTab(i)
			d.statusChanged.Publish(notify.Note{Topic: openTopic + c.Path, Kind: notify.Info,
				Text: "Closed " + filepath.Base(c.Path) + ": it is not in this version of the project."})
			return
		}
		if err := d.reloadCanvas(c); err != nil {
			d.statusChanged.Publish(notify.Note{Topic: openTopic + c.Path, Kind: notify.Error,
				Text: "Could not show the new version of " + filepath.Base(c.Path) + ": " + err.Error()})
		}
	})
	if fe, ok := core.FindByID(d, "file-explorer").(*files.FileExplorer); ok {
		for dir := range dirs {
			for ; strings.HasPrefix(dir, d.projectRoot) && d.projectRoot != ""; dir = filepath.Dir(dir) {
				fe.RefreshDir(dir) // a new folder shows in the one above it
			}
		}
	}
	if custom {
		d.refreshPalette()
	}
	if code && d.canvas != nil {
		d.refreshClickFuncNames(d.canvas.Path)
		d.refreshPageHandlers(d.canvas.Path, d.canvas.Doc().Root.Type)
	}
}

// refreshPalette reads the project's own widgets anew.
func (d *Designer) refreshPalette() {
	chrome, ok := core.FindByID(d, "palette").(*cards.Palette)
	if !ok || d.palette == nil {
		return
	}
	rows, types := loadPalette(d.registry, d.emitNote)
	d.palette.sections, d.palette.custom, d.palette.hasCustom = rows.sections, rows.custom, rows.hasCustom
	d.paletteTypes = types
	chrome.SetWidgetTypes(types)
	d.palette.changes.Publish(data.Change[inputs.Row]{Kind: data.ChangeReload})
}

// shownPath is path as a person knows it: below the project, when that is the server's.
func (d *Designer) shownPath(path string) string {
	if rel, err := filepath.Rel(d.projectRoot, path); d.tabs != nil && err == nil && filepath.IsLocal(rel) {
		return filepath.ToSlash(rel)
	}
	return path
}

// saySaved tells that the page at path was saved, and that it goes no further when that is
// so.
func (d *Designer) saySaved(path string, status notify.Func) {
	if d.tabs != nil && d.tabs.onlyHere(path) {
		status.Info(saveTopic+path, "Saved "+d.shownPath(path)+" in this browser only: a .gitignore of the repository leaves it out, so it is not sent.")
		return
	}
	status.Success(saveTopic+path, "Saved "+d.shownPath(path))
}

// closeSavedCanvases closes the tabs but those begun before there was a project: they can
// be saved into the one that opens.
func (d *Designer) closeSavedCanvases() {
	d.eachCanvas(func(i int, c *widgets.Canvas) {
		if c.Path != "" || !c.IsDirty() {
			d.removeCanvasTab(i)
		}
	})
}

// closeProject leaves the Designer with no project, no tabs and no variants of theirs.
func (d *Designer) closeProject() {
	d.closeAllCanvases()
	if d.openAlert != nil {
		d.openAlert.Hide()
	}
	forgetVariants()
	d.projectRoot = ""
	if fe, ok := core.FindByID(d, "file-explorer").(*files.FileExplorer); ok {
		fe.SetVisible(false)
	}
	d.refreshPalette()
	d.projectChanged.Publish("")
	d.rescopeChat("")
}
