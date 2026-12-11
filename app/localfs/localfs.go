// Package localfs implements glimmer's files.FS over the local on-disk
// filesystem. It is the concrete backend the Files page binds the
// FileExplorer to today; swapping it for a remote files.FS (git working
// copy, B2 bucket) is the only change needed to move the editor's file IO
// off local disk — the explorer, open, and save paths are all expressed
// against the files.FS interface.
//
// Paths are forward-slash absolute OS paths. That is the slash form the
// FileExplorer's FS-mode path helpers (path.Join / path.Dir) expect, and
// Windows os.* calls accept forward slashes too — so no virtual-path
// mapping is needed and os-based consumers (the image loader) keep
// working with the same path strings.
//
// **invariant:** done is invoked exactly once per call; Changes fires
// only after a successful mutation. Calls are synchronous (os ops block
// briefly), so LocalFS implements no data.Poller — done runs inline on
// the caller's goroutine.
package localfs

import (
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/files"
)

// LocalFS is an os-backed files.FS. The zero value is not usable; call New.
type LocalFS struct {
	changes core.Publisher[files.FSChange]
}

// New returns a LocalFS reading and writing the host filesystem directly.
func New() *LocalFS { return &LocalFS{} }

// Changes broadcasts mutations LocalFS performed so a bound FileExplorer
// refreshes. External edits (changes made outside the app) are not
// watched — refresh manually, as with the in-memory reference FS.
func (l *LocalFS) Changes() *core.Publisher[files.FSChange] { return &l.changes }

func (l *LocalFS) ReadDir(p string, _ files.Ref, done func([]files.FileEntry, error)) {
	ents, err := os.ReadDir(p)
	if err != nil {
		done(nil, err)
		return
	}
	out := make([]files.FileEntry, 0, len(ents))
	for _, e := range ents {
		fe := files.FileEntry{
			Path:  filepath.ToSlash(filepath.Join(p, e.Name())),
			Name:  e.Name(),
			IsDir: e.IsDir(),
		}
		if info, ierr := e.Info(); ierr == nil {
			fe.Size = info.Size()
			fe.Modified = info.ModTime()
		}
		out = append(out, fe)
	}
	// Dirs first, then case-insensitive by name — matching the explorer's
	// default ordering.
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].IsDir != out[j].IsDir {
			return out[i].IsDir
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	done(out, nil)
}

func (l *LocalFS) ReadFile(p string, _ files.Ref, done func([]byte, error)) {
	data, err := os.ReadFile(p)
	done(data, err)
}

func (l *LocalFS) WriteFile(p string, data []byte, done func(error)) {
	if dir := filepath.Dir(p); dir != "" {
		_ = os.MkdirAll(dir, 0o755)
	}
	err := os.WriteFile(p, data, 0o644)
	done(err)
	if err == nil {
		l.changes.Publish(files.FSChange{Kind: files.FSChangeWrite, Path: filepath.ToSlash(p)})
	}
}

func (l *LocalFS) Mkdir(p string, done func(error)) {
	err := os.MkdirAll(p, 0o755)
	done(err)
	if err == nil {
		l.changes.Publish(files.FSChange{Kind: files.FSChangeReload, Path: filepath.ToSlash(path.Dir(p))})
	}
}

func (l *LocalFS) Remove(p string, done func(error)) {
	err := os.RemoveAll(p)
	done(err)
	if err == nil {
		l.changes.Publish(files.FSChange{Kind: files.FSChangeRemove, Path: filepath.ToSlash(p)})
	}
}

func (l *LocalFS) Rename(oldPath, newPath string, done func(error)) {
	err := os.Rename(oldPath, newPath)
	done(err)
	if err == nil {
		l.changes.Publish(files.FSChange{Kind: files.FSChangeReload, Path: filepath.ToSlash(path.Dir(newPath))})
	}
}
