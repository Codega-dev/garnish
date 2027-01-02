//go:build !js

package savefile

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/files"
)

// Save asks over host for the folder to put data in, and writes it there as the file name (see
// Name). done has what the file is called then: "list (2).csv" where there is a "list.csv". It
// runs once, on the UI goroutine, and not when the person closes the dialog.
func Save(host core.Widget, name string, data []byte, done func(as string, err error)) {
	name = Name(name)
	d := files.NewOpenFileDialog("save-file")
	d.Title = "Save “" + name + "” in"
	d.Mode = files.DialogDirsOnly // for files the dialog takes only one that is there already
	if home, err := os.UserHomeDir(); err == nil {
		d.InitialDir = home
	}
	d.OnCreateDir = func(parent, name string) error { return os.Mkdir(filepath.Join(parent, name), 0o755) }
	d.OnCancel = d.Dispose
	d.OnAccept = func(entries []files.FileEntry) {
		d.Close()
		d.Dispose()
		if len(entries) > 0 {
			done(write(entries[0].Path, name, data))
		}
	}
	d.Show(dialogs.ScreenOf(host)) // OpenIn is the plain dialog's, which fills nothing in
}

// write puts data in a new file in dir, called name or, where that is taken, with a number.
//
// **On error:** there is no new file.
func write(dir, name string, data []byte) (as string, err error) {
	ending := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ending)
	for n := 1; n < 1000; n++ {
		if as = name; n > 1 {
			as = fmt.Sprintf("%s (%d)%s", stem, n, ending)
		}
		to := filepath.Join(dir, as)
		f, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644) //nolint:gosec // a document the person saves for others to read
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return name, plain(err)
		}
		_, err = f.Write(data)
		if err = errors.Join(err, f.Close()); err != nil {
			_ = os.Remove(to)
			return name, plain(err)
		}
		return as, nil
	}
	return name, errors.New("there are too many files of this name")
}

// plain is an error of the disk without the path, which the person has just chosen.
func plain(err error) error {
	var at *fs.PathError
	if errors.As(err, &at) {
		return at.Err
	}
	return err
}
