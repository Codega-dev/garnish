package projectsync

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// disk is the folder as it was last looked at. Its paths are the repository's
// (slashes, no leading one).
//
// **invariant:** a version is only known for a file that stood still: its size
// and time were the same for the settle time and before and after it was read.
// So a file somebody is in the middle of writing is neither sent nor replaced.
type disk struct {
	// mu is held while the folder is looked at and while a file in it is
	// replaced, and by Engine.Exclusive.
	mu     sync.Mutex
	at     time.Time // when the running scan began
	root   string
	scope  scope
	settle time.Duration // negative: nothing is remembered, every scan reads all
	swap   func(tmp, path string, old fs.FileInfo) (bool, error)

	files  map[string]*localFile
	odd    map[string]string // what is there but can't be synced, and why
	unread map[string]bool   // those of odd that may be files as others, and can't be read
	ignore ignoreRules
	texts  map[string]ignoreText // the .gitignore files the rules came from
}

type localFile struct {
	info  fs.FileInfo // nil: there is no file
	since time.Time   // when it was first seen like this
	// version is right for info when known; "" for no file.
	version string
	known   bool
	// recheck: the engine wrote it, and a write in the same tick of the clock
	// would not show; it is read once more after the settle time.
	recheck bool
}

type ignoreText struct{ version, text string }

func newDisk(root string, sc scope, settle time.Duration, swap func(string, string, fs.FileInfo) (bool, error)) *disk {
	if swap == nil {
		swap = swapFile
	}
	return &disk{root: root, scope: sc, settle: settle, swap: swap,
		files: map[string]*localFile{}, odd: map[string]string{}, unread: map[string]bool{}, texts: map[string]ignoreText{}}
}

// full is p's path on this disk.
func (d *disk) full(p string) string { return filepath.Join(d.root, filepath.FromSlash(p)) }

// scan looks at the folder. tracked are files that should be there. now true
// takes everything as it is, without waiting for it to settle; for the time
// before anybody can be writing.
//
// **Ensures:** a folder that cannot be read makes the files in it odd, never
// missing.
// **On error:** the folder's top cannot be read (a missing one is no error).
//
// What a scan sees for the first time settles together: files that were written
// as one step (Engine.Exclusive) are known at the same later scan.
func (d *disk) scan(tracked []string, now bool) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.at = time.Now()
	seen := map[string]bool{}
	d.odd, d.unread = map[string]string{}, map[string]bool{}
	if err := d.walk(d.scope.project, seen, now); err != nil {
		return err
	}
	for _, p := range d.scope.abovePaths() {
		info, err := os.Lstat(d.full(p))
		switch {
		case err == nil && info.Mode().IsRegular():
			seen[p] = true
			d.look(p, info, now)
		case err == nil:
			d.odd[p] = "it is not a file"
		case !missing(err):
			d.unreadable(p, err)
		}
	}
	for _, p := range tracked {
		if d.files[p] == nil && !seen[p] {
			d.files[p] = &localFile{since: d.at, known: true}
		}
	}
	for p, f := range d.files {
		if seen[p] {
			continue
		}
		if d.oddity(p) != "" {
			delete(d.files, p)
			continue
		}
		if f.info != nil {
			*f = localFile{since: d.at}
		}
		if now || d.at.Sub(f.since) >= d.settle {
			f.known, f.version = true, ""
		}
	}
	d.readIgnore()
	return nil
}

// missing reports whether err says there is no such file.
func missing(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || err != nil && strings.Contains(err.Error(), "not a directory")
}

func (d *disk) walk(dir string, seen map[string]bool, now bool) error {
	entries, err := os.ReadDir(d.full(dir))
	if err != nil {
		if missing(err) {
			return nil
		}
		if dir == d.scope.project {
			return fmt.Errorf("projectsync: %w", err)
		}
		d.unreadable(dir, err)
		return nil
	}
	for _, e := range entries {
		if neverSynced(e.Name()) {
			continue
		}
		p := path.Join(dir, e.Name())
		if e.IsDir() {
			if err := d.walk(p, seen, now); err != nil {
				return err
			}
			continue
		}
		info, err := os.Lstat(d.full(p))
		switch {
		case missing(err):
			continue
		case err != nil:
			d.unreadable(p, err)
		case !info.Mode().IsRegular():
			d.odd[p] = "it is not a file"
		case unsafePath(p) != "":
			d.odd[p] = unsafePath(p)
		default:
			seen[p] = true
			d.look(p, info, now)
		}
	}
	return nil
}

func (d *disk) unreadable(p string, err error) {
	d.odd[p], d.unread[p] = err.Error(), true
}

// look takes note of the file at p as info describes it, and reads it when it
// has changed and settled.
func (d *disk) look(p string, info fs.FileInfo, now bool) {
	f := d.files[p]
	if f == nil || f.info == nil || !sameFile(f.info, info) {
		f = &localFile{info: info, since: d.at}
		d.files[p] = f
	} else if f.known && !f.recheck && d.settle >= 0 {
		return
	}
	if !now && d.at.Sub(f.since) < d.settle {
		return
	}
	b, err := os.ReadFile(d.full(p))
	if err != nil {
		if !missing(err) {
			d.unreadable(p, err)
		}
		f.known = false
		return
	}
	after, err := os.Lstat(d.full(p))
	if err != nil || !sameFile(info, after) || int64(len(b)) != info.Size() {
		*f = localFile{info: info, since: d.at}
		if err == nil {
			f.info = after
		}
		return
	}
	f.version, f.known, f.recheck = Version(b), true, false
}

// sameFile reports whether a file has not been written between two looks. Another
// file of the same size and time that was renamed to its place is not the same.
func sameFile(a, b fs.FileInfo) bool {
	return os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime()) && a.Mode().Type() == b.Mode().Type()
}

// oddity says why p can't be synced as it is on the disk, "" when it can.
func (d *disk) oddity(p string) string {
	for i := range p {
		if p[i] == '/' {
			if why := d.odd[p[:i]]; why != "" {
				return why
			}
		}
	}
	if why := d.odd[p]; why != "" {
		return why
	}
	return d.odd[d.scope.project]
}

// version is the version of the file at p, "" for no file; known is false
// while it is being written or cannot be read.
func (d *disk) version(p string) (v string, known bool) {
	if d.oddity(p) != "" {
		return "", false
	}
	f := d.files[p]
	if f == nil {
		return "", true
	}
	return f.version, f.known
}

// unsettled reports whether some file will be known only after a while.
func (d *disk) unsettled() bool {
	for _, f := range d.files {
		if !f.known || f.recheck {
			return true
		}
	}
	return false
}

// readIgnore brings the ignore rules up to date with the .gitignore files.
func (d *disk) readIgnore() {
	var paths []string
	for p, f := range d.files {
		if isIgnoreFile(p) && f.info != nil {
			paths = append(paths, p)
		}
	}
	// Outer folders first: a deeper file overrules.
	sort.Slice(paths, func(i, j int) bool {
		a, b := strings.Count(paths[i], "/"), strings.Count(paths[j], "/")
		return a < b || a == b && paths[i] < paths[j]
	})
	d.ignore = nil
	texts := map[string]ignoreText{}
	for _, p := range paths {
		t, ok := d.texts[p]
		if f := d.files[p]; !ok || f.known && t.version != f.version {
			b, err := os.ReadFile(d.full(p))
			if err != nil {
				continue
			}
			t = ignoreText{version: Version(b), text: string(b)}
		}
		texts[p] = t
		d.ignore = append(d.ignore, parseIgnore(folderOf(p), t.text)...)
	}
	d.texts = texts
}

// errInTheWay: something on the disk stands where a file has to go.
var errInTheWay = errors.New("something else is in its place")

// replace makes data the file at p, or removes it, if the file there still has
// version expect ("" = there is no file). The new file is written beside it and
// takes its place in one step.
//
// **Ensures:** false and no change when the file is another one by now.
// **On error:** nothing changed, but for empty folders where a file has to go;
// errInTheWay when a file is where a folder is needed, or the other way round.
func (d *disk) replace(p, expect string, data []byte, remove bool) (bool, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	full := d.full(p)
	if expect == "" && !remove {
		d.clearFolder(full)
	}
	old, same, err := d.standing(p, expect)
	if err != nil || !same {
		return false, err
	}
	tmp := ""
	if remove {
		if expect == "" {
			return true, nil
		}
	} else {
		mode := fs.FileMode(0o644)
		if expect != "" {
			mode = old.Mode().Perm()
		} else if err := d.makeFolders(folderOf(p)); err != nil {
			return false, err
		}
		if tmp, err = writeTemp(filepath.Dir(full), data, mode); err != nil {
			return false, err
		}
		// Writing took its time; look again, right before the last step.
		if old, same, err = d.standing(p, expect); err != nil || !same {
			_ = os.Remove(tmp)
			return false, err
		}
	}
	ok, err := d.swap(tmp, full, old)
	if err != nil || !ok {
		if tmp != "" {
			_ = os.Remove(tmp)
		}
		return false, err
	}
	if remove {
		d.files[p] = &localFile{since: time.Now(), known: true}
		d.dropFolders(folderOf(p))
		return true, nil
	}
	f := &localFile{since: time.Now(), version: Version(data), known: true, recheck: true}
	if f.info, err = os.Lstat(full); err != nil {
		f.info, f.known = nil, false // gone again already; the next scan says
	}
	d.files[p] = f
	return true, nil
}

// standing describes the file at p (nil: there is none) and reports whether it
// has version expect. What counts is what is in it, whatever its time says.
//
// **On error:** errInTheWay when a file is to go where something else is.
func (d *disk) standing(p, expect string) (info fs.FileInfo, same bool, err error) {
	info, err = os.Lstat(d.full(p))
	switch {
	case missing(err):
		return nil, expect == "", nil
	case err != nil:
		return nil, false, err
	case !info.Mode().IsRegular():
		if expect == "" {
			err = errInTheWay
		}
		return nil, false, err
	case expect == "":
		return nil, false, nil
	}
	b, err := os.ReadFile(d.full(p))
	if err != nil && !missing(err) {
		return nil, false, err
	}
	return info, err == nil && Version(b) == expect, nil
}

// swapFile is the last step of replace on a file system without one that
// compares and replaces at once: a write in the instant between the two calls
// would be lost, see Config.Swap.
func swapFile(tmp, path string, old fs.FileInfo) (bool, error) {
	now, err := os.Lstat(path)
	switch {
	case missing(err):
		if old != nil {
			return false, nil
		}
	case err != nil:
		return false, err
	case old == nil || !sameFile(old, now):
		return false, nil
	}
	if tmp == "" {
		return true, os.Remove(path)
	}
	return true, os.Rename(tmp, path)
}

// makeFolders creates the folder dir and those above it.
//
// **On error:** errInTheWay when one of them is no folder. A link counts as
// none: what is behind it may be anywhere.
func (d *disk) makeFolders(dir string) error {
	if dir == "" {
		return os.MkdirAll(d.root, 0o755)
	}
	if err := d.makeFolders(folderOf(dir)); err != nil {
		return err
	}
	info, err := os.Lstat(d.full(dir))
	if missing(err) {
		if err = os.Mkdir(d.full(dir), 0o755); errors.Is(err, fs.ErrExist) {
			info, err = os.Lstat(d.full(dir))
		} else {
			return err
		}
	}
	if err == nil && !info.IsDir() {
		return errInTheWay
	}
	return err
}

// dropFolders removes dir and the folders above it, up to the project's, as far
// as they are empty: git keeps no empty folder either.
func (d *disk) dropFolders(dir string) {
	for dir != "" && strings.HasPrefix(dir, d.scope.project) && dir != d.scope.project {
		if os.Remove(d.full(dir)) != nil {
			return
		}
		dir = folderOf(dir)
	}
}

// clearFolder removes what is at full if it is a folder with no file anywhere in it, as
// is left when somebody moves the files out. git knows no such folder, so nothing is lost.
func (d *disk) clearFolder(full string) {
	var dirs []string
	err := filepath.WalkDir(full, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !e.IsDir() {
			return errInTheWay
		}
		dirs = append(dirs, p)
		return nil
	})
	if err != nil {
		return
	}
	for _, p := range slices.Backward(dirs) {
		_ = os.Remove(p) // refuses a folder that is not empty any more
	}
}

// read returns the bytes of the file at p if it still has version v.
func (d *disk) read(p, v string) ([]byte, bool) {
	b, err := os.ReadFile(d.full(p))
	return b, err == nil && Version(b) == v
}

// removeTemps deletes temporary files this package left behind when it was
// stopped in the middle of a write.
func (d *disk) removeTemps() {
	_ = filepath.WalkDir(d.full(d.scope.project), func(p string, e fs.DirEntry, err error) error {
		if err == nil && !e.IsDir() && strings.HasPrefix(e.Name(), tempPrefix) && e.Name() != markerName {
			_ = os.Remove(p)
		}
		return nil
	})
	for _, dir := range d.scope.above() {
		entries, _ := os.ReadDir(d.full(dir))
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), tempPrefix) && e.Name() != markerName {
				_ = os.Remove(filepath.Join(d.full(dir), e.Name()))
			}
		}
	}
}

// foldsCase reports whether the folder takes README and readme for one name.
func (d *disk) foldsCase() bool {
	if os.MkdirAll(d.root, 0o755) != nil {
		return false
	}
	tmp, err := writeTemp(d.root, nil, 0o600)
	if err != nil {
		return false
	}
	defer os.Remove(tmp)
	_, err = os.Lstat(filepath.Join(d.root, strings.ToUpper(filepath.Base(tmp))))
	return err == nil
}
