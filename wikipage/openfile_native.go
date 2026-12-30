//go:build !js

package wikipage

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/ricochet2200/glimmer/files"
)

// openFile asks for a file that ends in one of exts and reads it. Nothing is reported when the
// person chooses none.
func (p *Page) openFile(exts []string, done func(name string, data []byte, err error)) {
	d := files.NewOpenFileDialog("wiki-open-file")
	d.Title = "Open"
	patterns := make([]string, len(exts))
	for i, ext := range exts {
		patterns[i] = "*" + ext
	}
	d.Filters = []files.FileFilter{{Label: strings.Join(patterns, " "), Patterns: patterns}, {Label: "All files (*)"}}
	if home, err := os.UserHomeDir(); err == nil {
		d.InitialDir = home
	}
	d.OnCancel = d.Close
	d.OnAccept = func(entries []files.FileEntry) {
		d.Close()
		if len(entries) > 0 {
			data, err := os.ReadFile(entries[0].Path)
			done(filepath.Base(entries[0].Path), data, err)
		}
	}
	d.OpenIn(p)
}
