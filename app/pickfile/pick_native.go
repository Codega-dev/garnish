//go:build !js

package pickfile

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/files"
)

func pick(host core.Widget, a Ask, done func(chosen, error)) {
	d := files.NewOpenFileDialog("pick-file")
	d.Title = a.Title
	patterns := make([]string, len(a.Endings))
	for i, e := range a.Endings {
		patterns[i] = "*" + e
	}
	d.Filters = []files.FileFilter{{Label: strings.Join(patterns, " "), Patterns: patterns}, {Label: "All files (*)"}}
	if home, err := os.UserHomeDir(); err == nil {
		d.InitialDir = home
	}
	d.OnCancel = d.Dispose
	d.OnAccept = func(entries []files.FileEntry) {
		d.Close()
		d.Dispose()
		if len(entries) > 0 {
			done(open(entries[0].Path))
		}
	}
	d.Show(dialogs.ScreenOf(host)) // OpenIn is the plain dialog's, which fills nothing in
}

// open is the file at a path of the disk.
//
// **On error:** it still has its name.
func open(at string) (chosen, error) {
	c := chosen{name: filepath.Base(at)}
	st, err := os.Stat(at)
	if err != nil {
		return c, err
	}
	if !st.Mode().IsRegular() {
		return c, errors.New("it is not a file")
	}
	c.size = st.Size()
	c.read = func() ([]byte, error) {
		f, err := os.Open(at) //nolint:gosec // the file the person chose
		if err != nil {
			return nil, err
		}
		defer f.Close()
		return io.ReadAll(io.LimitReader(f, c.size)) // it may have grown since
	}
	return c, nil
}
