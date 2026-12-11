// Package projectwidgets scans {root}/widgets/, {root}/cards/, and
// {root}/pages/ for project-local definitions (`*.glimmer.go` files)
// and surfaces them as palette sections. Each top-level subfolder
// becomes a sibling section at the same level as glimmer's category
// sections; files directly under widgets/ collect into a synthetic
// "Project widgets" section, files directly under cards/ into
// "Project cards".
//
// Project widgets are parsed (via goread) at load time so the palette
// can hand each one a constructor that instantiates the saved
// Document tree at drag-drop time. No runtime filesystem scanning by
// the canvas — the loader runs once at startup.
//
// Lives in its own package (rather than in project/) because it
// imports project/goread which itself imports project — the indirection
// breaks what would otherwise be an import cycle.
package projectwidgets

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
)

// WidgetsDirName is the folder under the project root where garnish
// looks for `.glimmer.go` domain widget definitions (non-trivial Draw).
const WidgetsDirName = "widgets"

// CardsDirName is the folder under the project root where garnish looks
// for `.glimmer.go` pure-composition card definitions (repeatable units
// and row templates — no Draw beyond delegate).
const CardsDirName = "cards"

// PagesDirName is the folder under the project root that holds page
// definitions. Pages are surfaced in the palette so a project can drop
// one page into another as a composed sub-tree.
const PagesDirName = "pages"

// pagesSectionTitle is the synthetic section name for files that live
// directly under pages/. Subfolders use the subfolder name as their
// section title.
const pagesSectionTitle = "Project pages"

// glimmerExt is the file extension that marks a project-local
// composite widget. Anything else under widgets/ is ignored, so
// developers can park notes / fixtures alongside their widget files
// without polluting the palette.
const glimmerExt = ".glimmer.go"

// projectSectionTitle is the synthetic section name for files that
// live directly under widgets/ (not in any subfolder). Capitalized
// to read consistently with the glimmer-side category titles.
const projectSectionTitle = "Project widgets"

// cardsSectionTitle is the synthetic section name for files that live
// directly under cards/ (not in any subfolder).
const cardsSectionTitle = "Project cards"

// ProjectWidget is one composite widget recovered from disk.
type ProjectWidget struct {
	Name     string           // file basename minus .glimmer.go (e.g. "LoginForm")
	Path     string           // absolute path to the source file
	Document *models.Document // parsed tree, ready to instantiate
}

// ProjectSection is one collapsible group of project widgets. Title
// is the subfolder name (verbatim) or "Project widgets" for files at
// the widgets/ root. Subsections is non-empty only when the section
// contains nested subfolders, which the palette renders as nested
// collapsibles.
type ProjectSection struct {
	Title       string
	Widgets     []ProjectWidget
	Subsections []ProjectSection
}

// LoadProjectWidgets walks root/widgets/ and returns a tree of
// ProjectSections matching the on-disk layout. Returns (nil, nil) when
// widgets/ doesn't exist — that's not an error, it just means the
// project hasn't defined any composite widgets yet.
//
// reg is the catalog registry; goread needs it to resolve constructor
// names back to their Entry definitions when reconstructing each
// .glimmer.go file's Document.
func LoadProjectWidgets(root string, reg *catalog.Registry) ([]ProjectSection, error) {
	dir := filepath.Join(root, WidgetsDirName)
	info, err := os.Stat(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	if !info.IsDir() {
		return nil, nil
	}
	return loadDir(dir, projectSectionTitle, reg)
}

// LoadProjectCards walks root/cards/ and returns a tree of
// ProjectSections matching the on-disk layout. Returns (nil, nil) when
// cards/ doesn't exist — that's not an error, it just means the
// project hasn't defined any pure-composition cards yet.
//
// reg is the catalog registry; goread needs it to resolve constructor
// names back to their Entry definitions when reconstructing each
// .glimmer.go file's Document.
func LoadProjectCards(root string, reg *catalog.Registry) ([]ProjectSection, error) {
	dir := filepath.Join(root, CardsDirName)
	info, err := os.Stat(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	if !info.IsDir() {
		return nil, nil
	}
	return loadDir(dir, cardsSectionTitle, reg)
}

// loadDir reads a single directory and returns the section tree
// rooted at it. The first call uses projectSectionTitle so files
// directly under widgets/ surface as "Project widgets"; recursive
// calls use the subfolder's name.
//
// Subsections are sorted alphabetically by title and project widgets
// alphabetically by name, so palette ordering is deterministic
// regardless of filesystem iteration order.
func loadDir(dir, title string, reg *catalog.Registry) ([]ProjectSection, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var widgets []ProjectWidget
	var subsections []ProjectSection
	for _, e := range entries {
		full := filepath.Join(dir, e.Name())
		if e.IsDir() {
			subs, err := loadDir(full, e.Name(), reg)
			if err != nil {
				return nil, err
			}
			// loadDir always returns at most one section (the one for
			// the directory it was called on); take the first or skip
			// when the subdir was empty.
			if len(subs) > 0 {
				subsections = append(subsections, subs[0])
			}
			continue
		}
		if !strings.HasSuffix(e.Name(), glimmerExt) {
			continue
		}
		w, err := loadWidget(full, reg)
		if err != nil {
			// Skip parse failures so a single malformed file doesn't
			// break the whole palette. The host is expected to
			// surface the error to the user via its own logging or
			// status mechanism.
			continue
		}
		widgets = append(widgets, w)
	}
	if len(widgets) == 0 && len(subsections) == 0 {
		return nil, nil
	}
	sort.Slice(widgets, func(i, j int) bool { return widgets[i].Name < widgets[j].Name })
	sort.Slice(subsections, func(i, j int) bool { return subsections[i].Title < subsections[j].Title })
	return []ProjectSection{{
		Title:       title,
		Widgets:     widgets,
		Subsections: subsections,
	}}, nil
}

// LoadProjectPages walks root/pages/ and returns a flat list of
// ProjectSections matching pages discovery policy (top-level files plus
// one level of subfolders — anything deeper is ignored, matching the
// Workflow graph view). Returns (nil, nil) when pages/ doesn't exist.
//
// reg is the catalog registry; goread needs it to resolve constructor
// names back to their Entry definitions when reconstructing each
// .glimmer.go file's Document.
func LoadProjectPages(root string, reg *catalog.Registry) ([]ProjectSection, error) {
	dir := filepath.Join(root, PagesDirName)
	info, err := os.Stat(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	if !info.IsDir() {
		return nil, nil
	}
	return loadPagesDir(dir, pagesSectionTitle, reg, true)
}

// loadPagesDir reads a single pages directory. When walkSub is true, one
// level of subdirectories is also scanned (each as its own section); when
// false, subdirectories are ignored. Files that fail to parse are skipped
// so a single malformed file doesn't break the whole palette.
func loadPagesDir(dir, title string, reg *catalog.Registry, walkSub bool) ([]ProjectSection, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var widgets []ProjectWidget
	var subsections []ProjectSection
	for _, e := range entries {
		full := filepath.Join(dir, e.Name())
		if e.IsDir() {
			if !walkSub {
				continue
			}
			subs, err := loadPagesDir(full, e.Name(), reg, false)
			if err != nil {
				return nil, err
			}
			if len(subs) > 0 {
				subsections = append(subsections, subs[0])
			}
			continue
		}
		if !strings.HasSuffix(e.Name(), glimmerExt) {
			continue
		}
		w, err := loadWidget(full, reg)
		if err != nil {
			continue
		}
		widgets = append(widgets, w)
	}
	if len(widgets) == 0 && len(subsections) == 0 {
		return nil, nil
	}
	sort.Slice(widgets, func(i, j int) bool { return widgets[i].Name < widgets[j].Name })
	sort.Slice(subsections, func(i, j int) bool { return subsections[i].Title < subsections[j].Title })
	return []ProjectSection{{
		Title:       title,
		Widgets:     widgets,
		Subsections: subsections,
	}}, nil
}

// loadWidget parses one .glimmer.go file into a ProjectWidget. The widget's
// Name is the receiver type of its Build method, derived from the file name
// via models.DeriveReceiverTypeName (e.g. "base_style.glimmer.go" →
// "BaseStyle") — the same key cmd/genprojectwidgets emits into Builders, so
// the canvas can drop a palette entry and look up its constructor by it.
func loadWidget(path string, reg *catalog.Registry) (ProjectWidget, error) {
	doc, err := goread.Parse(path, reg)
	if err != nil {
		return ProjectWidget{}, err
	}
	name := models.DeriveReceiverTypeName(path)
	if name == "" || name == "Root" {
		// Defensive fallback: file name didn't yield a usable identifier.
		name = strings.TrimSuffix(filepath.Base(path), glimmerExt)
	}
	return ProjectWidget{
		Name:     name,
		Path:     path,
		Document: doc,
	}, nil
}
