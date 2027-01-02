package wikifs

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/ricochet2200/glimmer/files"
)

// Data files are the text files kept beside the pages that link to them. The plugin
// lists them when it is asked to (wiki.tree with data) and reads and saves them as it
// does pages; one from before that answers none, and then there are none here.

// ErrNoDataFiles answers DataFile on a plugin from before data files, or for somebody
// whose role is from before them.
var ErrNoDataFiles = errors.New("wiki: the server offers no data files")

// IsDataFile reports whether the path p has the name of a data file: .json, .yaml, .yml,
// .csv or .txt, in any case.
func IsDataFile(p string) bool {
	ext := path.Ext(p)
	if path.Base(p) == ext {
		return false
	}
	switch strings.ToLower(ext) {
	case ".json", ".yaml", ".yml", ".csv", ".txt":
		return true
	}
	return false
}

// IsAttachment reports whether the path p has the name of a file that a page can link to and
// that is no text: a document, a picture, a recording or an archive. The plugin gives it out
// for download (DataFile) and does nothing else with it.
func IsAttachment(p string) bool {
	ext := path.Ext(p)
	if path.Base(p) == ext {
		return false
	}
	switch strings.ToLower(ext) {
	case ".pdf", ".doc", ".docx", ".xls", ".xlsx", ".ppt", ".pptx", ".odt", ".ods", ".odp", ".rtf",
		".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp", ".svg", ".mp3", ".mp4", ".zip":
		return true
	}
	return false
}

// IsAttachmentLink reports whether a link is written to an attachment.
func IsAttachmentLink(href string) bool { return IsAttachment(hrefPath(href)) }

// IsDataLink reports whether a link is written to a data file.
func IsDataLink(href string) bool { return IsDataFile(hrefPath(href)) }

// addData puts the rows of the data files after those of the pages, each in its folder,
// for which a row is made where only data files are in it. Files of another language are
// left out. Where guides make the menu, the folders are those of the pages that no
// guide has.
func (t *wikiTree) addData() {
	top := "/"
	if t.dirs[unlistedRow] != nil || slices.ContainsFunc(t.dirs["/"].entries, func(e files.FileEntry) bool { return IsGuideRow(e.Path) }) {
		top = unlistedRow
	}
	var folder func(dir string) *dirListing
	folder = func(dir string) *dirListing {
		if dir == "/" || dir == t.home() {
			dir = top
		}
		if l := t.dirs[dir]; l != nil {
			return l
		}
		up, name := t.dirs["/"], "Other files"
		if dir != unlistedRow {
			up, name = folder(path.Dir(dir)), path.Base(dir)
		}
		up.entries = append(up.entries, files.FileEntry{Path: dir, Name: name, IsDir: true, Label: name})
		t.dirs[dir] = &dirListing{}
		return t.dirs[dir]
	}
	for _, p := range t.data {
		if l := languageOf(t.langs, p); l != nil && l.Code != t.lang {
			continue
		}
		l := folder(path.Dir(p))
		l.entries = append(l.entries, files.FileEntry{Path: p, Name: path.Base(p)})
	}
}

// DataFile reads the data file or attachment that href leads to in the page at from, as it
// is kept, for somebody who downloads it (wiki.data.read, then the link it answers). name
// is the file's own.
//
// **On a link that leads to no file:** fs.ErrNotExist.
// **On a plugin from before data files:** ErrNoDataFiles.
func (v *View) DataFile(from, href string, done func(name string, data []byte, err error)) {
	w, c := v.w, v.w.current()
	req := map[string]any{"link": hrefPath(href), "from": strings.TrimPrefix(cleanPath(from), "/"), "draft": string(v.ref)}
	go func() {
		name, data, err := w.readData(context.Background(), c, req)
		w.enqueue(func() {
			if !w.bound(c) {
				name, data, err = "", nil, ErrServerSwitched
			}
			done(name, data, err)
		})
	}()
}

// readData reads what wiki.data.read answers req. A link that is over, or that the
// storage refuses, is asked for again once.
func (w *WikiFS) readData(ctx context.Context, c conn, req map[string]any) (string, []byte, error) {
	for again := true; ; again = false {
		var at struct {
			Path    string    `json:"path"`
			Name    string    `json:"name"`
			URL     string    `json:"url"`
			Expires time.Time `json:"expires_at"`
			Missing bool      `json:"missing"`
		}
		err := w.callWith(ctx, c, "data.read", nil, req, &at)
		if unknownHandler(err) {
			return "", nil, fmt.Errorf("%w: %w", ErrNoDataFiles, err)
		}
		if err != nil {
			return "", nil, err
		}
		if at.Missing || at.URL == "" {
			return "", nil, &PluginError{Handler: "wiki.data.read", Code: codeNotFound, Message: "there is no file " + at.Path}
		}
		if again && !at.Expires.IsZero() && time.Until(at.Expires) < linkSlack {
			continue
		}
		b, err := w.readLink(ctx, at.URL, maxFileBytes)
		if err == nil || !again || errors.Is(err, ErrTooLarge) {
			return path.Base(at.Name), b, err
		}
	}
}

// maxFileBytes bounds a file that is downloaded; the plugin gives out no larger one.
const maxFileBytes = 50 << 20

// linkEscaper writes a path as the address of a markdown link.
var linkEscaper = strings.NewReplacer("%", "%25", " ", "%20", "(", "%28", ")", "%29", "#", "%23", "?", "%3F")
