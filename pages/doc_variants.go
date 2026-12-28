package pages

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/variantio"
)

// This file keeps the variants that people make: every folder of pages has a file of them,
// and the designer has those of one folder at a time in glimmer's catalog.

// projectOwner tags variants owned by a project's own files: the file-level
// variant model records every variant under its file owner, so a project
// switch unregisters only the previous project's set (never another owner's,
// e.g. an mci plugin's).
func projectOwner(projectDir string) string { return "project:" + projectDir }

// folderVariants are the variants of a folder that the designer has read or saved.
type folderVariants struct {
	file []catalog.Variant // as its file had them: what differs now, the person changed
	live []catalog.Variant // as they were when another folder's took their place in the catalog
}

// Single-window designer, so package vars are sufficient session state.
var (
	// loadedVariantsDir is the folder whose variants are registered in the
	// (process-global) catalog.
	loadedVariantsDir string
	variantFolders    = map[string]folderVariants{}
	// unsavedVariants are the folders whose variants are others than in their file, as
	// variantsTouched has found them.
	unsavedVariants []string
)

// variantsTouched has unsavedVariants looked for again. Who changes variants calls it.
func variantsTouched() {
	unsavedVariants = nil
	for _, dir := range slices.Sorted(maps.Keys(variantFolders)) {
		if dir != loadedVariantsDir && !sameVariants(variantFolders[dir].file, variantFolders[dir].live) {
			unsavedVariants = append(unsavedVariants, dir)
		}
	}
	if !sameVariants(variantFolders[loadedVariantsDir].file, variantsNow(loadedVariantsDir)) {
		unsavedVariants = append(unsavedVariants, loadedVariantsDir)
	}
}

// variantsNow are the variants of dir with those that the person made while it is loaded.
func variantsNow(dir string) []catalog.Variant {
	if dir != loadedVariantsDir {
		return variantsOf(dir)
	}
	return append(variantsOf(dir), madeVariants()...)
}

func sameVariants(a, b []catalog.Variant) bool {
	return len(a) == len(b) && !slices.ContainsFunc(a, func(v catalog.Variant) bool {
		other, ok := variantNamed(b, v)
		return !ok || !variantio.Same(v, other)
	})
}

// dropVariants gives up what the person changed in the variants of dir.
func dropVariants(dir string) {
	f := variantFolders[dir]
	f.live = slices.Clone(f.file)
	for i := range f.live {
		f.live[i].Owner = projectOwner(dir)
	}
	if dir == loadedVariantsDir {
		for _, v := range madeVariants() {
			catalog.UnregisterVariant(v.Base, v.Name)
		}
		unregisterVariants(dir)
		_ = variantio.RegisterAll(f.live)
		f.live = nil
	}
	if dir != "" {
		variantFolders[dir] = f
	}
	variantsTouched()
}

// shippedVariants are the app's own variants without an owner. The first designer reads
// them, before anybody can make one.
var shippedVariants = sync.OnceValue(func() []catalog.Variant {
	return slices.DeleteFunc(catalog.CustomVariants(), func(v catalog.Variant) bool { return v.Owner != "" })
})

func variantNamed(list []catalog.Variant, v catalog.Variant) (catalog.Variant, bool) {
	i := slices.IndexFunc(list, func(o catalog.Variant) bool { return o.Base == v.Base && o.Name == v.Name })
	if i < 0 {
		return catalog.Variant{}, false
	}
	return list[i], true
}

// madeVariants are those that the person made, or changed of the app's, and that no file
// has given the catalog.
func madeVariants() []catalog.Variant {
	return slices.DeleteFunc(catalog.CustomVariants(), func(v catalog.Variant) bool {
		own, ok := variantNamed(shippedVariants(), v)
		return v.Owner != "" || ok && variantio.Same(own, v)
	})
}

// variantsOf are the variants of dir as they are now.
func variantsOf(dir string) []catalog.Variant {
	if dir == loadedVariantsDir {
		return catalog.OwnerVariants(projectOwner(dir))
	}
	return slices.Clone(variantFolders[dir].live)
}

// unregisterVariants takes the variants of dir out of the catalog. The app's own that they
// stood in for are back.
func unregisterVariants(dir string) {
	catalog.UnregisterOwner(projectOwner(dir))
	restoreShippedVariants()
}

func restoreShippedVariants() {
	have := catalog.CustomVariants()
	for _, v := range shippedVariants() {
		if _, ok := variantNamed(have, v); !ok {
			catalog.RegisterVariant(v)
		}
	}
}

// forgetVariants leaves the catalog without anything that people made.
func forgetVariants() {
	for _, v := range madeVariants() {
		catalog.UnregisterVariant(v.Base, v.Name)
	}
	unregisterVariants(loadedVariantsDir)
	loadedVariantsDir = ""
	clear(variantFolders)
	unsavedVariants = nil
}

// loadProjectVariants makes the catalog registry reflect projectDir's variants:
// on a project switch it unregisters only the prior project's owner set, then
// reads the project-wide variants file (if present) and registers each under
// this project's owner tag. Malformed or stale entries are skipped (they must
// not break project open). It also mirrors them onto doc.Variants for callers
// that still read it. The live catalog registry — not doc.Variants — is the
// authoritative source the tab edits and the saver persists (so multiple tabs
// of one project stay consistent).
func loadProjectVariants(projectDir string, doc *models.Document) {
	variants := readVariants(projectDir)
	if doc != nil && len(variants) > 0 {
		doc.Variants = variants
	}
	registerVariants(projectDir, variants)
	file := slices.DeleteFunc(variantsOf(projectDir), func(v catalog.Variant) bool {
		_, ok := variantNamed(variants, v)
		return !ok
	})
	variantFolders[projectDir] = folderVariants{file: file}
	variantsTouched()
}

// registerVariants puts variants, which are those of dir, into the catalog in place of the
// folder's that are there. Those stay in variantFolders.
func registerVariants(dir string, variants []catalog.Variant) {
	var mine []catalog.Variant
	if left := loadedVariantsDir; left != dir {
		f := variantFolders[left]
		f.live = variantsOf(left)
		for _, v := range madeVariants() {
			_, saved := variantNamed(f.file, v)
			other, ok := variantNamed(variants, v)
			switch replaced := ok && !variantio.Same(other, v); {
			case left != "" && (saved || replaced || inBrowser()): // it stays with the folder it was made in
				v.Owner = projectOwner(left)
				f.live = append(f.live, v)
				catalog.UnregisterVariant(v.Base, v.Name)
			case replaced:
				mine = append(mine, v)
			}
		}
		if left != "" {
			variantFolders[left] = f
			unregisterVariants(left)
		}
		loadedVariantsDir = dir
	}
	_ = variantio.RegisterAll(append(slices.Clone(variants), mine...))
}

// frontVariants has the catalog show the variants of the folder that the tab in front is
// of, which is what the person sees and changes. On the desktop it has those of the page
// that was opened last.
func (d *Designer) frontVariants() {
	if d.tabs == nil || d.canvas == nil {
		return
	}
	dir := folderOf(d.canvas)
	if f, known := variantFolders[dir]; known && dir != "" && dir != loadedVariantsDir {
		registerVariants(dir, f.live)
		variantFolders[dir] = folderVariants{file: f.file}
		variantsTouched()
	}
}

// readVariants reads the variants file of dir, as far as it can be understood.
func readVariants(dir string) []catalog.Variant {
	src, err := os.ReadFile(filepath.Join(dir, variantio.FileName))
	if err != nil {
		return nil
	}
	variants, _ := variantio.Parse(variantio.FileName, src) // none when it does not parse
	owner := projectOwner(dir)
	for i, v := range variants {
		// The owner that older versions wrote names the folder on somebody's computer.
		if v.Owner == "" || strings.HasPrefix(v.Owner, projectOwner("")) {
			variants[i].Owner = owner
		}
		// Older versions also wrote the app's own, without what a file cannot hold.
		if own, ok := variantNamed(shippedVariants(), v); ok && variantio.Same(own, v) {
			own.Owner = variants[i].Owner
			variants[i] = own
		}
	}
	return variants
}

// changedSince notes that the variants of dir, which have just been read from a file with
// edits, are those of was with the edits.
func changedSince(dir string, was []catalog.Variant) {
	read, live := readVariants(dir), variantsOf(dir)
	was = slices.DeleteFunc(was, func(v catalog.Variant) bool {
		_, inFile := variantNamed(read, v)
		_, known := variantNamed(live, v)
		return inFile && !known // it could not be registered, which is no edit
	})
	variantFolders[dir] = folderVariants{file: was}
	variantsTouched()
}

// variantsToSave are those that the variants file of dir should have: this project's, and
// those that the person made in this session. Other owners' (plugins) and the app's own
// are never claimed.
func variantsToSave(dir string) ([]catalog.Variant, error) {
	out := variantsOf(dir)
	made := madeVariants()
	if inBrowser() && dir != loadedVariantsDir && loadedVariantsDir != "" {
		made = nil // they are of the folder in front, see frontVariants
	}
	for _, v := range made {
		switch other, ok := variantNamed(out, v); {
		case !ok:
			out = append(out, v)
		case !variantio.Same(other, v):
			return nil, fmt.Errorf("there are two variants %s/%s: give one another name", v.Base, v.Name)
		}
	}
	for i := range out {
		out[i].Owner = "" // the file says whose they are by where it is
	}
	return out, nil
}

// writeProjectVariants brings the project-wide variants file up to date with
// the live catalog registry — the authoritative, cross-tab-consistent set
// (not any single tab's stale doc.Variants copy). The file lives in the same
// package as the page files so its init() registers the variants in a built
// app; a file that nothing is left in goes, rather than leaving a dead init().
//
// The returned error is a refused variants file (variantio.WriteFile: it would
// lose something or not compile in its package, so nothing was written); the
// page file itself is already saved by then.
func writeProjectVariants(projectDir, packageName string) error {
	now, err := variantsToSave(projectDir)
	if err != nil {
		return err
	}
	pkg := variantio.Package{Name: packageName, ImportPath: models.PackageImportPath(filepath.Join(projectDir, variantio.FileName))}
	return variantio.WriteFile(projectDir, variantio.FileName, pkg, variantFolders[projectDir].file, now)
}

// variantsSaved takes note that the file of dir now has what writeProjectVariants wrote.
func variantsSaved(dir string) {
	now, err := variantsToSave(dir)
	if err != nil {
		return
	}
	f := folderVariants{file: now}
	if loadedVariantsDir == "" { // the first page of a session, which had no folder yet
		made := madeVariants()
		loadProjectVariants(dir, nil)
		_ = variantio.RegisterAll(made) // as they are, not as a file can hold them
		for _, v := range variantFolders[dir].file {
			if _, ok := variantNamed(now, v); !ok {
				f.file = append(f.file, v)
			}
		}
	}
	if dir != loadedVariantsDir {
		for _, v := range now {
			v.Owner = projectOwner(dir)
			f.live = append(f.live, v)
		}
	}
	variantFolders[dir] = f
	variantsTouched()
}
