package pages

import (
	"errors"
	"os"
	"path/filepath"
	"slices"

	"example.com/garnish/app/models"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/app/models/modelemit"
	"example.com/garnish/app/models/variantio"
	"example.com/garnish/app/serverproject"
	"example.com/garnish/widgets"
)

// This file takes edits that are in no file out of their tabs, and brings them back later:
// what ServerProject does with them when the project has to go from the screen.

// tabEdits are the edits of one tab.
type tabEdits struct {
	serverproject.Edits
	doc *models.Document
	why error // why Mine is without the page, which then is in doc only; nil when it has it
}

// onlyVariants reports whether the page itself is as it is saved.
func (e *tabEdits) onlyVariants() bool {
	return e.why == nil && !slices.ContainsFunc(pagePaths(e.Base, e.Mine), func(p string) bool {
		return filepath.Base(p) != variantio.FileName && !pageFiles(e.Base).same(e.Mine, p)
	})
}

// takeEdits returns the edits of all tabs; closing those is up to the caller. No file is
// another one afterwards. project is the open project's folder, nil for none.
func (d *Designer) takeEdits(project *string) []tabEdits {
	var out []tabEdits
	variantsTouched()
	left := slices.Clone(unsavedVariants)
	take := func(c *widgets.Canvas) {
		out = append(out, d.editsOf(c, project))
		left = slices.DeleteFunc(left, func(dir string) bool { return dir == folderOf(c) })
	}
	d.eachCanvas(func(_ int, c *widgets.Canvas) {
		if c.IsDirty() && d.draftOf(c) == nil { // a draft is no file of the project
			take(c)
		}
	})
	slices.Reverse(out)
	d.eachCanvas(func(_ int, c *widgets.Canvas) {
		if slices.Contains(left, folderOf(c)) { // variants go with a page of their folder
			take(c)
		}
	})
	if slices.Contains(left, "") { // nor a page yet: they get one
		quiet := d.quiet
		d.quiet = true
		d.OpenCanvasTab("")
		d.quiet = quiet
		take(d.canvas)
	}
	return out
}

func (d *Designer) editsOf(c *widgets.Canvas, project *string) tabEdits {
	e := tabEdits{Edits: serverproject.Edits{Project: project, New: c.Path == "" || project == nil}, doc: c.Doc()}
	root, path := d.projectRoot, c.Path
	if project == nil {
		if root, e.why = os.MkdirTemp("", "edits"); e.why != nil {
			return e
		}
		defer func() { _ = os.RemoveAll(root) }()
	}
	if e.New {
		path = freeName(filepath.Join(root, "pages"))
	}
	dir, pkg := filepath.Dir(path), gowrite.PackageNameFor(path)
	e.why = d.tabs.step(func() (err error) {
		disk := readPageFiles(path)
		defer func() { err = errors.Join(err, disk.write(readPageFiles(path))) }()
		base := d.tabs.base(c, path, disk)
		if e.New {
			variants := filepath.Join(dir, variantio.FileName)
			base = pageFiles{variants: base[variants]}
			if base[variants] == nil {
				base = pageFiles{}
			}
		}
		e.New = e.New || base[path] == nil // no save of it has succeeded yet
		if err := errors.Join(os.MkdirAll(dir, 0o755), base.write(disk)); err != nil {
			return err
		}
		// As saveDoc, without what that does to other files.
		if e.New || c.IsDirty() {
			var page []byte
			if page, err = gowrite.Build(path, e.doc, d.registry, pkg); err == nil {
				err = os.WriteFile(path, page, 0o644)
			}
		}
		_, noModels := modelemit.SaveAll(filepath.Join(dir, modelsDir), e.doc)
		err = errors.Join(err, noModels, writeProjectVariants(dir, pkg))
		e.Page, _ = filepath.Rel(root, path)
		e.Base, e.Mine = base.below(root), readPageFiles(path).below(root)
		return err
	})
	return e
}

// below are the files with paths relative to root.
func (f pageFiles) below(root string) pageFiles {
	out := pageFiles{}
	for p, b := range f {
		if rel, err := filepath.Rel(root, p); err == nil {
			out[rel] = b
		}
	}
	return out
}

func (f pageFiles) in(root string) pageFiles {
	out := pageFiles{}
	for p, b := range f {
		out[filepath.Join(root, p)] = b
	}
	return out
}

// restoreEdits opens the tab c with e, not saved, as it was: Undo leads to the page without
// the edits, and a save merges what others have written since. The project that e is of
// must be open.
//
// **On error:** there is no such tab.
func (d *Designer) restoreEdits(e tabEdits) (c *widgets.Canvas, err error) {
	quiet := d.quiet
	d.quiet = true
	defer func() { d.quiet = quiet }()
	root := d.projectRoot
	if e.Project == nil {
		if root, err = os.MkdirTemp("", "edits"); err != nil {
			return nil, err
		}
		defer func() { _ = os.RemoveAll(root) }()
	}
	path := filepath.Join(root, e.Page)
	if c := d.canvasOf(path); c != nil && d.tabUnsaved(c) {
		return nil, errors.New("its tab has other edits")
	}
	err = d.tabs.step(func() (err error) {
		disk, base := readPageFiles(path), pageFiles(e.Base).in(root)
		defer func() { err = errors.Join(err, disk.write(readPageFiles(path))) }()
		if err := base.write(disk); err != nil {
			return err
		}
		if e.New {
			d.OpenCanvasTab("")
			c = d.canvas
		} else {
			d.OpenCanvasTab(path)
			if c = d.canvasOf(path); c == nil {
				return errors.New("the page cannot be opened")
			}
			if err := d.reloadPage(c); err != nil {
				return err
			}
		}
		was := readVariants(filepath.Dir(path))
		if err := pageFiles(e.Mine).in(root).write(base); err != nil {
			return err
		}
		doc := e.doc
		if e.Project == nil {
			doc, err = d.readLoose(path, doc)
		} else {
			read, variants, no := d.readPage(path)
			if e.why == nil {
				doc, err = read, no
			}
			if variants && no == nil {
				d.tabs.fromFile(filepath.Dir(path), base)
				changedSince(filepath.Dir(path), was)
			}
		}
		if err != nil {
			d.removeCanvas(c)
			return err
		}
		if before := c.Doc().Clone(); !e.onlyVariants() {
			c.Reset(doc)
			c.RecordSnapshot(before, "Edits from before")
			c.FireMutate()
		}
		d.refreshDirtyTabs()
		if c == d.canvas {
			d.activateCanvasTab(d.canvasTabs.Active())
		}
		d.frontVariants()
		return nil
	})
	return c, err
}

// readLoose loads a page that belongs to no project, but for doc when that is there. Its
// variants join those that no file has yet; the open project's stay.
func (d *Designer) readLoose(path string, doc *models.Document) (*models.Document, error) {
	open, dir := loadedVariantsDir, filepath.Dir(path)
	read, err := openDoc(path, d.registry)
	if loadedVariantsDir == dir {
		made := variantsOf(dir)
		unregisterVariants(dir)
		for i := range made {
			made[i].Owner = ""
		}
		_ = variantio.RegisterAll(append(slices.Clone(variantFolders[open].live), made...))
		loadedVariantsDir = open
		variantFolders[open] = folderVariants{file: variantFolders[open].file}
		delete(variantFolders, dir)
		variantsTouched()
	}
	if doc != nil {
		return doc, nil
	}
	return read, err
}

// dropEdits gives the edits of all tabs up, because the person said so. A tab that has no
// file closes.
func (d *Designer) dropEdits() {
	for _, dir := range slices.Clone(unsavedVariants) {
		dropVariants(dir)
	}
	d.eachCanvas(func(i int, c *widgets.Canvas) {
		switch {
		case !c.IsDirty():
		case exists(c.Path):
			_ = d.reloadCanvas(c)
		default:
			d.removeCanvasTab(i)
		}
	})
	d.refreshDirtyTabs()
	d.tabs.look(d)
}

// canvasOf is the tab of the page at path, nil when there is none.
func (d *Designer) canvasOf(path string) *widgets.Canvas {
	var found *widgets.Canvas
	d.eachCanvas(func(_ int, c *widgets.Canvas) {
		if c.Path == path {
			found = c
		}
	})
	return found
}
