//go:build !js

package wikipage

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/files"
)

// saveFile asks where to put a file and writes it there. Nothing is reported
// when the person closes the dialog.
func (p *Page) saveFile(name string, data []byte, done func(error)) {
	d := files.NewOpenFileDialog("wiki-save-file")
	d.Title = "Save as"
	d.DefaultName = name
	d.Filters = []files.FileFilter{{Label: "All files (*)"}}
	ext := filepath.Ext(name)
	if ext != "" {
		d.Filters = append([]files.FileFilter{{Label: strings.ToUpper(ext[1:]) + " (*" + ext + ")", Patterns: []string{"*" + ext}}}, d.Filters...)
	}
	if home, err := os.UserHomeDir(); err == nil {
		d.InitialDir = home
	}
	d.OnCreateDir = func(parent, name string) error { return os.Mkdir(filepath.Join(parent, name), 0o755) }
	d.OnCancel = d.Close
	d.OnAccept = func(entries []files.FileEntry) {
		d.Close()
		if len(entries) == 0 {
			return
		}
		to := entries[0].Path
		if !strings.EqualFold(filepath.Ext(to), ext) {
			to += ext
		}
		done(os.WriteFile(to, data, 0o644)) //nolint:gosec // a document the person saves for others to read
	}
	b := core.RootOf(p).Bounds()
	w, h := b.W, b.H
	d.Show(w, h)
}
