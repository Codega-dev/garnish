package wikifs

import (
	"path"
	"path/filepath"
	"strings"

	"github.com/ricochet2200/glimmer/files"
)

// This file is guide files as files: listed, read with what their lines lead to, and
// chosen from for a print. Their text is read and saved like a page's, with ReadFile and
// WriteBatch.

const guideExt = ".manifest"

// IsGuidePath reports whether p names a guide file.
func IsGuidePath(p string) bool {
	return strings.HasSuffix(p, guideExt) && path.Base(p) != guideExt
}

// isFilePath reports whether p names what a save can write.
func isFilePath(p string) bool { return isPagePath(p) || IsGuidePath(p) || IsDataFile(p) }

// GuideFile is one guide in the list of them. Problems counts its lines that need a look.
type GuideFile struct {
	Path     string `json:"path"`
	Title    string `json:"title"`
	Page     string `json:"page"` // its own page, "" when it has none
	Problems int    `json:"problems"`
}

// GuideLine is a line of a guide that names a page or another guide. Path is as written.
type GuideLine struct {
	Line  int    `json:"line"` // from 1
	Path  string `json:"path"`
	Kind  string `json:"kind"`  // "page" or "guide"
	Intro bool   `json:"intro"` // it is its section's own page
	Title string `json:"title"`
	File  string `json:"file"` // what it leads to, "" for nothing
	// Missing are the languages that do not have the page.
	Missing []string `json:"missing"`
}

// GuideProblem is a line of a guide that means nothing or leads nowhere.
type GuideProblem struct {
	Line    int    `json:"line"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// GuideCheck is what the wiki reads in the text of a guide.
type GuideCheck struct {
	Path  string `json:"path"`
	Title string `json:"title"`
	// Page is the guide's own page, or with PageExists false where it would be.
	Page       string         `json:"page"`
	PageExists bool           `json:"page_exists"`
	Lines      []GuideLine    `json:"lines"`
	Problems   []GuideProblem `json:"problems"`
}

// onLanguage adds the draft and the language the pages are listed in to a request.
func (v *View) onLanguage(req map[string]any) map[string]any {
	req["draft"] = string(v.ref)
	if _, lang := v.w.Languages(); lang != "" {
		req["lang"] = lang
	}
	return req
}

// Guides lists the wiki's guide files by title, and the folder a new one goes in
// (wiki.guides).
func (v *View) Guides(done func(folder string, list []GuideFile, err error)) {
	ask(v.w, "guides", nil, v.onLanguage(map[string]any{}), func(a struct {
		Folder string      `json:"folder"`
		Guides []GuideFile `json:"guides"`
	}, err error) {
		for i := range a.Guides {
			g := &a.Guides[i]
			g.Path, g.Page = cleanPath(g.Path), fsPath(g.Page)
		}
		done(cleanPath(a.Folder), a.Guides, err)
	})
}

// CheckGuide reads source as the text of the guide at p, saved or not (wiki.guide).
func (v *View) CheckGuide(p, source string, done func(GuideCheck, error)) {
	req := v.onLanguage(map[string]any{"path": strings.TrimPrefix(cleanPath(p), "/"), "source": source})
	ask(v.w, "guide", nil, req, func(a GuideCheck, err error) {
		a.Path, a.Page = cleanPath(a.Path), fsPath(a.Page)
		for i := range a.Lines {
			a.Lines[i].File = fsPath(a.Lines[i].File)
		}
		done(a, err)
	})
}

func fsPath(p string) string {
	if p == "" {
		return ""
	}
	return cleanPath(p)
}

// PathInGuide is how a line of the guide at the FS path guide names the page or guide at
// file: a page from the folder of its language, so that one line stands for all its
// translations, and a guide from where the other guide is.
func (w *WikiFS) PathInGuide(guide, file string) string {
	if IsGuidePath(file) {
		if rel, err := filepath.Rel(path.Dir(cleanPath(guide)), cleanPath(file)); err == nil {
			return filepath.ToSlash(rel)
		}
	}
	langs, _ := w.Languages()
	p := cleanPath(file)
	if l := languageOf(langs, p); l != nil {
		p = strings.TrimPrefix(p, dirPrefix(l.Folder))
		if dir, base := path.Split(p); strings.HasSuffix(base, "-"+l.Code+".md") {
			p = dir + strings.TrimSuffix(base, "-"+l.Code+".md") + ".md"
		}
	}
	return strings.TrimPrefix(p, "/")
}

// Printed is a document that a print can leave parts out of: the page at an FS path, all
// of a folder, or a guide. One of them is set.
type Printed struct {
	Path, Folder string
	Guide        Guide
}

// PrintArgs is how a call of the plugin names d.
func (v *View) PrintArgs(d Printed) map[string]any {
	if d.Guide.File != "" {
		return v.onLanguage(map[string]any{"guide": strings.TrimPrefix(d.Guide.File, "/")})
	}
	kind, at := "path", d.Path
	if d.Folder != "" {
		kind, at = "folder", d.Folder
	}
	return map[string]any{kind: strings.TrimPrefix(cleanPath(at), "/"), "draft": string(v.ref)}
}

// PrintEntry is a part of a document, named by Path: a page, a section of a guide, or a
// heading of a page. The entries after it with a higher Level are in it.
type PrintEntry struct {
	Level int    `json:"level"`
	Title string `json:"title"`
	Path  string `json:"path"`
}

// StrandedLink is a link on a page that stays to one that is left out.
type StrandedLink struct {
	Path      string `json:"path"`
	Title     string `json:"title"`
	Text      string `json:"text"`
	LeftOut   string `json:"left_out"`
	LeftTitle string `json:"left_title"`
}

// PrintOutline is what a document has to print. Partial says that its owner lets a print
// leave parts out.
type PrintOutline struct {
	Title    string         `json:"title"`
	Partial  bool           `json:"partial_allowed"`
	Entries  []PrintEntry   `json:"entries"`
	Stranded []StrandedLink `json:"stranded"`
}

// PrintOutline reads the parts of d, and the links that a print without exclude would
// strand (wiki.pdf.outline).
func (v *View) PrintOutline(d Printed, exclude []string, done func(PrintOutline, error)) {
	req := v.PrintArgs(d)
	if len(exclude) > 0 {
		req["exclude"] = exclude
	}
	ask(v.w, "pdf.outline", nil, req, done)
}

// PrintPDF makes the PDF of d without the parts in exclude, named as PrintOutline does.
func (v *View) PrintPDF(d Printed, exclude []string, done func(name string, data []byte, err error)) {
	req := v.PrintArgs(d)
	if len(exclude) > 0 {
		req["exclude"] = exclude
	}
	v.pdf(req, done)
}

// readGuide reads the guide at the repo path p at ref, as readPage reads a page.
func (w *WikiFS) readGuide(c conn, ref files.Ref, p string) (pageAnswer, error) {
	var out pageAnswer
	err := w.call(c, "guide", map[string]any{"path": p, "draft": string(ref)}, &out)
	return out, err
}
