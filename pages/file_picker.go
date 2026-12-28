package pages

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/files"
)

// pickerSize is the OpenFileDialog window size when the host bounds are
// unset (e.g. headless tests). Matches glimmer/cmd/showcase.
const pickerW, pickerH = 900, 700

// glimmerFileFilters is the filter list shared by Open / Save As / Export.
// The first entry wins by default; "All files" lets users escape the filter
// when they need to.
func glimmerFileFilters() []files.FileFilter {
	return []files.FileFilter{
		{Label: "Glimmer pages (*.glimmer.go)", Patterns: []string{"*.glimmer.go"}},
		{Label: "Go files (*.go)", Patterns: []string{"*.go"}},
		{Label: "All files (*)", Patterns: nil},
	}
}

// pickerPlaces returns the home/Documents/Desktop shortcut list, plus the
// current working directory. Best-effort — entries with a missing home
// dir are simply omitted.
func pickerPlaces() []files.Place {
	var out []files.Place
	if cwd, err := os.Getwd(); err == nil {
		out = append(out, files.Place{Label: "Project", Path: cwd})
	}
	if inBrowser() {
		return out // the page has no other folders of the person's
	}
	if home, err := os.UserHomeDir(); err == nil {
		out = append(out,
			files.Place{Label: "Home", Path: home},
			files.Place{Label: "Documents", Path: filepath.Join(home, "Documents")},
			files.Place{Label: "Desktop", Path: filepath.Join(home, "Desktop")},
		)
	}
	return out
}

// pickerInitialDir picks the directory the picker should open in.
// Prefers the active document's directory; falls back to cwd.
func pickerInitialDir(activePath string) string {
	if activePath != "" {
		if dir := filepath.Dir(activePath); dir != "" && dir != "." {
			return dir
		}
	}
	if cwd, err := os.Getwd(); err == nil {
		return cwd
	}
	return ""
}

// pickerBounds returns the size to pass to OpenFileDialog.Show — always a
// SCREEN size, since the scrim covers exactly what Show is given. A smaller
// size paints a partial backdrop with a visible seam (and miscenters the
// dialog), which is what a host measuring its own content-sized bounds
// produces for nested pickers. Resolution order: an open dialog ancestor's
// remembered size first, then the topmost ancestor as Dialog.OpenIn does,
// then the host's own bounds (screen-sized pages), then the default window.
func pickerBounds(host core.Widget) (int, int) {
	if host != nil {
		for p := host; p != nil; p = p.Parent() {
			if sd, ok := p.(screenSourced); ok && sd.IsOpen() {
				if w, h := sd.ScreenSize(); w > 0 && h > 0 {
					return w, h
				}
			}
		}
		top := host
		for p := host.Parent(); p != nil; p = p.Parent() {
			top = p
		}
		if rb := top.Bounds(); rb.W > 0 && rb.H > 0 {
			return rb.W, rb.H
		}
		if rb := host.Bounds(); rb.W > 0 && rb.H > 0 {
			return rb.W, rb.H
		}
	}
	return pickerW, pickerH
}

// screenSourced is the narrow view of a modal ancestor pickerBounds reads:
// whether it is open (a closed dialog's remembered size is stale) and the
// screen it was shown with. *dialogs.Dialog — and OpenFileDialog through
// embedding — satisfies it.
type screenSourced interface {
	IsOpen() bool
	ScreenSize() (w, h int)
}

var _ screenSourced = (*dialogs.Dialog)(nil)

// openFilePicker shows a modal file picker rooted at the directory of
// activePath (the path of the currently-active document, or "" for cwd).
// host is the widget the picker is mounted under (so dialog lifecycle
// matches the host's). onPick receives the selected path, or "" on cancel.
func openFilePicker(host core.Widget, title, defaultName, activePath string, onPick func(path string)) {
	openFilePickerWithFilters(host, title, defaultName, activePath, glimmerFileFilters(), onPick)
}

// openDirPicker shows a modal directory picker for choosing (or creating,
// via New Folder) a directory such as a new project's parent. host is the
// widget the picker bounds are derived from; onPick receives the selected
// directory, or "" on cancel.
func openDirPicker(host core.Widget, title, activePath string, onPick func(path string)) {
	d := files.NewOpenFileDialog("dir-picker")
	d.Title = title
	d.Mode = files.DialogDirsOnly
	d.Places = pickerPlaces()
	d.InitialDir = pickerDirSeed(activePath)
	d.OnCreateDir = pickerMkdir
	// Same screen-rooted overlay contract as openFilePickerWithFilters: the
	// dialog must NOT be added as a structural child of the host.
	d.OnAccept = func(entries []files.FileEntry) {
		d.Close()
		if len(entries) == 0 {
			onPick("")
			return
		}
		onPick(entries[0].Path)
	}
	d.OnCancel = func() {
		d.Close()
		onPick("")
	}
	w, h := pickerBounds(host)
	d.Show(w, h)
}

// pickerMkdir makes a picker's new folder, in the browser only in the open project.
func pickerMkdir(parent, name string) error {
	path := filepath.Join(parent, name)
	if inBrowser() {
		if dir, err := os.Getwd(); err != nil || !isBelow(dir, path) {
			return errOutside
		}
	}
	return os.Mkdir(path, 0o755)
}

// pickerDirSeed picks the directory the dir picker opens in: activePath
// itself when it names an existing directory (re-picking), else the
// nearest existing ancestor (naming a not-yet-created project folder two
// levels deep still opens beside it, not at cwd), else the active
// document's directory / cwd fallback.
func pickerDirSeed(activePath string) string {
	if p := nearestExistingDir(activePath); p != "" {
		return p
	}
	return pickerInitialDir(activePath)
}

// nearestExistingDir walks activePath up to the nearest existing
// directory, or "" when neither it nor any ancestor exists.
func nearestExistingDir(activePath string) string {
	p := strings.TrimSpace(activePath)
	if p == "" {
		return ""
	}
	p = filepath.Clean(p)
	for {
		if info, err := os.Stat(p); err == nil && info.IsDir() {
			return p
		}
		parent := filepath.Dir(p)
		if parent == p || parent == "." {
			return ""
		}
		p = parent
	}
}

// openFilePickerWithFilters is openFilePicker with an explicit filter list,
// so non-designer pages (wiki PDF export) can offer their own file types.
func openFilePickerWithFilters(host core.Widget, title, defaultName, activePath string, filters []files.FileFilter, onPick func(path string)) {
	d := files.NewOpenFileDialog("file-picker")
	d.Title = title
	d.Filters = filters
	d.Places = pickerPlaces()
	d.InitialDir = pickerInitialDir(activePath)
	d.DefaultName = defaultName
	d.OnCreateDir = pickerMkdir
	// A modal Dialog roots itself at the screen via the overlay layer:
	// Show() detaches it from any structural parent and PushOverlays it,
	// accept/cancel call Hide() which PopOverlays it. It must NOT be added
	// as a structural child — doing so leaves it in the host's children
	// slice, so the host's layout re-positions the dialog into a layout
	// slot every frame, overriding Show's screen-space bounds and
	// collapsing the dialog to a sliver under the scrim. (This was the
	// "save dialog flickers then shows only a translucent overlay" bug.)
	d.OnAccept = func(entries []files.FileEntry) {
		d.Close() // stop the fsnotify watcher; Hide() already popped the overlay
		if len(entries) == 0 {
			onPick("")
			return
		}
		onPick(entries[0].Path)
	}
	d.OnCancel = func() {
		d.Close()
		onPick("")
	}
	w, h := pickerBounds(host)
	d.Show(w, h)
}
