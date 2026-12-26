//go:build js

package projectfs

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"syscall/js"
	"testing"
	"time"
)

// TestFiles is the os package on the script's file system. No repository is mounted.
func TestFiles(t *testing.T) {
	if !Supported() {
		t.Skip("run by TestInNode and TestInChromium, in a page with web/projectfs.js")
	}
	for name, test := range map[string]func(t *testing.T, dir string){
		"write and read": func(t *testing.T, dir string) {
			p := filepath.Join(dir, "a.txt")
			write(t, p, "one")
			want(t, p, "one")
			write(t, p, "2") // shorter
			want(t, p, "2")
			info, err := os.Stat(p)
			ok(t, err)
			if info.Size() != 1 || info.Mode() != 0o644 || info.IsDir() || info.Name() != "a.txt" {
				t.Errorf("stat: %v %v %v", info.Size(), info.Mode(), info.Name())
			}
			if since := time.Since(info.ModTime()); since < -time.Second || since > time.Minute {
				t.Errorf("mtime is %v ago", since)
			}
		},
		"what is read is a copy": func(t *testing.T, dir string) {
			p := filepath.Join(dir, "a")
			data := []byte("abc")
			ok(t, os.WriteFile(p, data, 0o600))
			data[0] = 'X'
			got, err := os.ReadFile(p)
			ok(t, err)
			got[1] = 'X'
			want(t, p, "abc")
		},
		"append": func(t *testing.T, dir string) {
			p := filepath.Join(dir, "log")
			write(t, p, "a")
			f, err := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0)
			ok(t, err)
			write(t, p, "abc") // somebody else's; the next append goes behind it
			_, err = f.WriteString("d")
			ok(t, err)
			ok(t, f.Close())
			want(t, p, "abcd")
		},
		"many appends": func(t *testing.T, dir string) {
			start := time.Now()
			f, err := os.OpenFile(filepath.Join(dir, "log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
			ok(t, err)
			line := bytes.Repeat([]byte("x"), 100)
			for range 50_000 {
				if _, err := f.Write(line); err != nil {
					t.Fatal(err)
				}
			}
			ok(t, f.Close())
			if took := time.Since(start); took > 20*time.Second {
				t.Errorf("50000 appends took %v", took)
			}
		},
		"exclusive": func(t *testing.T, dir string) {
			p := filepath.Join(dir, "x")
			f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
			ok(t, err)
			ok(t, f.Close())
			_, err = os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
			is(t, err, syscall.EEXIST)
		},
		"temporary files": func(t *testing.T, dir string) {
			a, err := os.CreateTemp(dir, "t-*.json")
			ok(t, err)
			b, err := os.CreateTemp(dir, "t-*.json")
			ok(t, err)
			if a.Name() == b.Name() {
				t.Error("two temporary files of one name")
			}
			ok(t, errors.Join(a.Close(), b.Close()))
			d, err := os.MkdirTemp("", "d-*")
			ok(t, err)
			if !strings.HasPrefix(d, "/tmp/") {
				t.Errorf("temporary folder %s", d)
			}
			ok(t, os.RemoveAll(d))
		},
		"offsets": func(t *testing.T, dir string) {
			p := filepath.Join(dir, "x")
			f, err := os.OpenFile(p, os.O_RDWR|os.O_CREATE, 0o644)
			ok(t, err)
			defer f.Close()
			_, err = f.WriteAt([]byte("end"), 5)
			ok(t, err)
			want(t, p, "\x00\x00\x00\x00\x00end")
			_, err = f.WriteString("start")
			ok(t, err)
			_, err = f.Seek(-2, io.SeekEnd)
			ok(t, err)
			_, err = f.WriteString("ND!")
			ok(t, err)
			want(t, p, "starteND!")
			buf := make([]byte, 3)
			_, err = f.ReadAt(buf, 5)
			ok(t, err)
			if n, err := f.ReadAt(buf, 7); n != 2 || err != io.EOF || string(buf[:2]) != "D!" {
				t.Errorf("read at 7: %d %v %q", n, err, buf)
			}
			if n, err := f.ReadAt(buf, 100); n != 0 || err != io.EOF {
				t.Errorf("read behind the end: %d %v", n, err)
			}
			_, err = f.Seek(0, io.SeekStart)
			ok(t, err)
			all, err := io.ReadAll(f)
			ok(t, err)
			if string(all) != "starteND!" {
				t.Errorf("read all: %q", all)
			}
		},
		"truncate": func(t *testing.T, dir string) {
			p := filepath.Join(dir, "x")
			write(t, p, "abcdef")
			ok(t, os.Truncate(p, 2))
			want(t, p, "ab")
			f, err := os.OpenFile(p, os.O_RDWR, 0)
			ok(t, err)
			ok(t, f.Truncate(4)) // what was cut off does not come back
			want(t, p, "ab\x00\x00")
			ok(t, f.Sync())
			ok(t, f.Close())
			is(t, os.Truncate(p, -1), syscall.EINVAL)
			is(t, os.Truncate(p, 1<<50), syscall.ENOMEM)
			want(t, p, "ab\x00\x00")
			is(t, os.Truncate(dir, 0), syscall.EISDIR)
		},
		"modes of opening": func(t *testing.T, dir string) {
			p := filepath.Join(dir, "x")
			write(t, p, "abc")
			r, err := os.Open(p)
			ok(t, err)
			_, err = r.Write([]byte("x"))
			is(t, err, syscall.EBADF)
			w, err := os.OpenFile(p, os.O_WRONLY, 0)
			ok(t, err)
			_, err = w.Read(make([]byte, 1))
			is(t, err, syscall.EBADF)
			ok(t, errors.Join(r.Close(), w.Close()))
			is(t, syscall.Close(987654), syscall.EBADF)
			want(t, p, "abc")
		},
		"folders": func(t *testing.T, dir string) {
			ok(t, os.MkdirAll(filepath.Join(dir, "a/b/c"), 0o755))
			ok(t, os.MkdirAll(filepath.Join(dir, "a/b/c"), 0o755))
			is(t, os.Mkdir(filepath.Join(dir, "a"), 0o755), syscall.EEXIST)
			is(t, os.Mkdir(filepath.Join(dir, "no/a"), 0o755), syscall.ENOENT)
			write(t, filepath.Join(dir, "a/z"), "")
			write(t, filepath.Join(dir, "a/b/f.go"), "f")
			entries, err := os.ReadDir(filepath.Join(dir, "a"))
			ok(t, err)
			if len(entries) != 2 || entries[0].Name() != "b" || !entries[0].IsDir() || entries[1].IsDir() {
				t.Errorf("entries: %v", entries)
			}
			var walked []string
			ok(t, filepath.WalkDir(dir, func(p string, _ fs.DirEntry, err error) error {
				walked = append(walked, strings.TrimPrefix(p, dir))
				return err
			}))
			if got := strings.Join(walked, " "); got != " /a /a/b /a/b/c /a/b/f.go /a/z" {
				t.Errorf("walked %q", got)
			}
			found, err := filepath.Glob(filepath.Join(dir, "a/*/*.go"))
			ok(t, err)
			if len(found) != 1 || found[0] != filepath.Join(dir, "a/b/f.go") {
				t.Errorf("glob: %v", found)
			}
			real, err := filepath.EvalSymlinks(filepath.Join(dir, "a/b/../z"))
			ok(t, err)
			if real != filepath.Join(dir, "a/z") {
				t.Errorf("real path %s", real)
			}
			_, err = os.ReadDir(filepath.Join(dir, "a/z"))
			is(t, err, syscall.ENOTDIR)
			_, err = os.ReadFile(dir)
			is(t, err, syscall.EISDIR)
			_, err = os.OpenFile(dir, os.O_WRONLY, 0)
			is(t, err, syscall.EISDIR)
		},
		"a folder of many files": func(t *testing.T, dir string) {
			for i := range 3000 { // more than os reads at a time
				write(t, filepath.Join(dir, fmt.Sprintf("file-%04d", i)), "x")
			}
			entries, err := os.ReadDir(dir)
			ok(t, err)
			if len(entries) != 3000 || entries[2999].Name() != "file-2999" {
				t.Errorf("%d entries", len(entries))
			}
			ok(t, os.RemoveAll(dir))
		},
		"missing files and wrong paths": func(t *testing.T, dir string) {
			p := filepath.Join(dir, "x")
			write(t, p, "")
			for path, code := range map[string]syscall.Errno{
				dir + "/no":      syscall.ENOENT,
				dir + "/no/no":   syscall.ENOENT,
				dir + "/no/../x": syscall.ENOENT,
				p + "/y":         syscall.ENOTDIR,
				p + "/":          syscall.ENOTDIR,
				p + "/..":        syscall.ENOTDIR,
			} {
				_, err := os.Stat(path)
				is(t, err, code)
				_, err = os.Lstat(path)
				is(t, err, code)
				_, err = os.Open(path)
				is(t, err, code)
			}
			_, err := os.Create(dir + "/no/x")
			is(t, err, syscall.ENOENT)
			_, err = os.Create(dir + "/new/")
			is(t, err, syscall.EISDIR)
			if _, err := os.Stat(dir + "/./../" + filepath.Base(dir) + "//x"); err != nil {
				t.Error(err)
			}
		},
		"remove": func(t *testing.T, dir string) {
			ok(t, os.MkdirAll(filepath.Join(dir, "a/b"), 0o755))
			write(t, filepath.Join(dir, "a/b/x"), "")
			is(t, os.Remove(filepath.Join(dir, "a")), syscall.ENOTEMPTY)
			ok(t, os.Remove(filepath.Join(dir, "a/b/x")))
			ok(t, os.Remove(filepath.Join(dir, "a/b")))
			is(t, os.Remove(filepath.Join(dir, "a/b")), syscall.ENOENT)
			write(t, filepath.Join(dir, "a/x"), "")
			ok(t, os.RemoveAll(filepath.Join(dir, "a")))
			ok(t, os.RemoveAll(filepath.Join(dir, "a")))
			_, err := os.Stat(filepath.Join(dir, "a"))
			is(t, err, syscall.ENOENT)
			is(t, syscall.Rmdir(dir+"/."), syscall.EINVAL)
		},
		"rename": func(t *testing.T, dir string) {
			at := func(name string) string { return filepath.Join(dir, name) }
			write(t, at("new"), "new")
			write(t, at("old"), "old")
			ok(t, os.Rename(at("new"), at("old")))
			want(t, at("old"), "new")
			_, err := os.Stat(at("new"))
			is(t, err, syscall.ENOENT)
			ok(t, os.Rename(at("old"), at("old")))
			want(t, at("old"), "new")

			ok(t, os.MkdirAll(at("a/b"), 0o755))
			write(t, at("a/b/x"), "x")
			ok(t, os.Rename(at("a"), at("c")))
			want(t, at("c/b/x"), "x")
			_, err = os.Stat(at("a"))
			is(t, err, syscall.ENOENT)

			ok(t, os.Mkdir(at("d"), 0o755))
			is(t, os.Rename(at("no"), at("y")), syscall.ENOENT)
			is(t, os.Rename(at("old"), at("no/y")), syscall.ENOENT)
			is(t, syscall.Rename(at("old"), at("d")), syscall.EISDIR)
			is(t, syscall.Rename(at("d"), at("old")), syscall.ENOTDIR)
			is(t, syscall.Rename(at("d"), at("c")), syscall.ENOTEMPTY)
			is(t, syscall.Rename(at("c"), at("c/b/c")), syscall.EINVAL)
			ok(t, syscall.Rename(at("c"), at("d"))) // over an empty folder
			want(t, at("d/b/x"), "x")
		},
		"swap": func(t *testing.T, dir string) {
			at := func(name string) string { return filepath.Join(dir, name) }
			swap := func(tmp string, old fs.FileInfo) bool {
				t.Helper()
				if tmp != "" {
					write(t, at("tmp"), tmp)
					tmp = at("tmp")
				}
				done, err := Swap(tmp, at("x"), old)
				ok(t, err)
				if _, err := os.Stat(at("tmp")); tmp != "" && (err == nil) == done {
					t.Errorf("swapped %v, and the new file: %v", done, err)
				}
				return done
			}
			look := func() fs.FileInfo {
				t.Helper()
				info, err := os.Lstat(at("x"))
				ok(t, err)
				return info
			}
			if !swap("one", nil) {
				t.Error("a new file was not put where there is none")
			}
			want(t, at("x"), "one")
			if swap("two", nil) {
				t.Error("a file was replaced where there should be none")
			}
			old := look()
			write(t, at("x"), "TWO") // the same size, and perhaps the same millisecond
			if swap("three", old) {
				t.Error("a file was replaced that changed meanwhile")
			}
			old = look()
			ok(t, os.Remove(at("x")))
			if swap("three", old) || swap("", old) {
				t.Error("a file that is gone was replaced")
			}
			write(t, at("x"), "TWO")
			ok(t, os.Chtimes(at("x"), old.ModTime(), old.ModTime()))
			if swap("three", old) {
				t.Error("another file of the same size and time was replaced")
			}
			want(t, at("x"), "TWO")
			if !swap("three", look()) {
				t.Error("the file as it is was not replaced")
			}
			want(t, at("x"), "three")
			if !swap("", look()) {
				t.Error("the file as it is was not removed")
			}
			if !swap("", nil) {
				t.Error("no file is no file")
			}
			ok(t, os.Mkdir(at("x"), 0o755))
			if swap("four", nil) || swap("four", look()) {
				t.Error("a folder was replaced")
			}
			ok(t, os.Remove(at("x")))
			if done, err := Swap(at("no"), at("x"), nil); err == nil || done {
				t.Errorf("swapped in a file that is not there: %v %v", done, err)
			}
			if done, err := Swap("", at("no/x"), nil); err == nil || done {
				t.Errorf("a folder that is not there: %v %v", done, err)
			}
		},
		"a file removed or renamed while open": func(t *testing.T, dir string) {
			p := filepath.Join(dir, "x")
			write(t, p, "abc")
			f, err := os.OpenFile(p, os.O_RDWR, 0)
			ok(t, err)
			defer f.Close()
			ok(t, os.Rename(p, p+"2"))
			_, err = f.WriteAt([]byte("X"), 0)
			ok(t, err)
			want(t, p+"2", "Xbc")
			ok(t, os.Remove(p+"2"))
			_, err = f.WriteAt([]byte("Y"), 1)
			ok(t, err)
			got, err := io.ReadAll(f)
			ok(t, err)
			if string(got) != "XYc" {
				t.Errorf("the open file holds %q", got)
			}
			_, err = os.Stat(p + "2")
			is(t, err, syscall.ENOENT)
		},
		"modification times": func(t *testing.T, dir string) {
			p := filepath.Join(dir, "x")
			var last time.Time
			for range 200 { // many in one millisecond
				write(t, p, "same")
				info, err := os.Stat(p)
				ok(t, err)
				if !info.ModTime().After(last) {
					t.Fatalf("mtime %v after %v", info.ModTime(), last)
				}
				last = info.ModTime()
			}
			set := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
			ok(t, os.Chtimes(p, set, set))
			write(t, p+"2", "SAME")
			ok(t, os.Chtimes(p+"2", set, set))
			ok(t, os.Rename(p+"2", p)) // another file of the same size and time
			info, err := os.Stat(p)
			ok(t, err)
			if info.ModTime().Equal(set) {
				t.Error("a replaced file has the mtime of the one before")
			}
			last = time.Time{}
			for range 200 {
				ok(t, os.Remove(p))
				write(t, p, "same")
				info, err := os.Stat(p)
				ok(t, err)
				if !info.ModTime().After(last) {
					t.Fatalf("mtime %v of a new file after %v", info.ModTime(), last)
				}
				last = info.ModTime()
			}
		},
		"modes": func(t *testing.T, dir string) {
			p := filepath.Join(dir, "x")
			write(t, p, "")
			ok(t, os.Chmod(p, 0o600))
			f, err := os.Open(p)
			ok(t, err)
			info, err := f.Stat()
			ok(t, err)
			if info.Mode() != 0o600 {
				t.Errorf("mode %v", info.Mode())
			}
			ok(t, f.Chmod(0o755))
			ok(t, f.Close())
			info, err = os.Stat(p)
			ok(t, err)
			if info.Mode() != 0o755 {
				t.Errorf("mode %v", info.Mode())
			}
		},
		"working folder": func(t *testing.T, dir string) {
			was, err := os.Getwd()
			ok(t, err)
			defer os.Chdir(was)
			ok(t, os.Mkdir(filepath.Join(dir, "sub"), 0o755))
			ok(t, os.Chdir(filepath.Join(dir, "sub")))
			write(t, "../rel", "rel")
			want(t, filepath.Join(dir, "rel"), "rel")
			ok(t, os.Rename(filepath.Join(dir, "sub"), filepath.Join(dir, "moved")))
			if got, err := os.Getwd(); err != nil || got != filepath.Join(dir, "moved") {
				t.Errorf("getwd: %s %v", got, err)
			}
			ok(t, os.Remove(filepath.Join(dir, "moved")))
			_, err = os.Create("x")
			is(t, err, syscall.ENOENT)
			ok(t, os.Chdir(dir))
			is(t, os.Chdir("rel"), syscall.ENOTDIR)
			is(t, os.Chdir("no"), syscall.ENOENT)
			d, err := os.Open(was)
			ok(t, err)
			ok(t, d.Chdir())
			ok(t, d.Close())
			if got, err := os.Getwd(); err != nil || got != was {
				t.Errorf("getwd: %s %v", got, err)
			}
		},
		"os.Root": func(t *testing.T, dir string) {
			ok(t, os.Mkdir(filepath.Join(dir, "in"), 0o755))
			write(t, filepath.Join(dir, "out"), "out")
			write(t, filepath.Join(dir, "in/x"), "x")
			root, err := os.OpenRoot(filepath.Join(dir, "in"))
			ok(t, err)
			defer root.Close()
			f, err := root.Open("x")
			ok(t, err)
			got, err := io.ReadAll(f)
			ok(t, errors.Join(err, f.Close()))
			if string(got) != "x" {
				t.Errorf("read %q", got)
			}
			if _, err := root.Open("../out"); err == nil {
				t.Error("the root let a path out")
			}
			ok(t, root.WriteFile("y", []byte("y"), 0o644))
			want(t, filepath.Join(dir, "in/y"), "y")
		},
		"links": func(t *testing.T, dir string) {
			p := filepath.Join(dir, "x")
			write(t, p, "")
			for _, err := range []error{os.Symlink(p, p+"2"), os.Link(p, p+"2")} {
				if !errors.Is(err, errors.ErrUnsupported) {
					t.Errorf("link: %v", err)
				}
			}
			_, err := os.Readlink(p)
			is(t, err, syscall.EINVAL)
		},
		"inside a callback": func(t *testing.T, dir string) {
			// The page's event loop stands still in one, so a call that waited for it
			// would never return.
			done := make(chan error, 2)
			f := js.FuncOf(func(js.Value, []js.Value) any {
				p := filepath.Join(dir, "x")
				err := os.WriteFile(p, []byte("x"), 0o644)
				if err == nil {
					err = os.Rename(p, p+"2")
				}
				if err == nil {
					_, err = os.ReadFile(p + "2")
				}
				done <- err
				return nil
			})
			defer f.Release()
			f.Invoke()
			js.Global().Call("setTimeout", f, 0)
			ok(t, <-done)
			ok(t, <-done)
		},
	} {
		t.Run(name, func(t *testing.T) { test(t, t.TempDir()) })
	}
}

// TestWhatIsNotMounted says that nothing can be written where nothing would keep it.
func TestWhatIsNotMounted(t *testing.T) {
	if !Supported() {
		t.Skip("run by TestInNode and TestInChromium, in a page with web/projectfs.js")
	}
	if wd, err := os.Getwd(); err != nil || wd != Root {
		t.Errorf("getwd: %s %v", wd, err)
	}
	if entries, err := os.ReadDir("."); err != nil || len(entries) != 0 {
		t.Errorf("%s: %v %v", Root, entries, err)
	}
	for _, p := range []string{Root + "/x", "x", "/x", "/docs"} {
		is(t, os.WriteFile(p, nil, 0o644), syscall.EROFS)
		is(t, os.Mkdir(p, 0o755), syscall.EROFS)
	}
	write(t, "/tmp/x", "")
	is(t, os.Rename("/tmp/x", Root+"/x"), syscall.EROFS)
	for _, p := range []string{Root, "/home", "/tmp"} {
		is(t, syscall.Rmdir(p), syscall.EBUSY)
		is(t, syscall.Rename(p, "/tmp/y"), syscall.EBUSY)
	}
	for name, folder := range map[string]func() (string, error){
		"/home":         os.UserHomeDir,
		"/home/.config": os.UserConfigDir,
		"/tmp/cache":    os.UserCacheDir,
	} {
		if got, err := folder(); err != nil || got != name {
			t.Errorf("%s: %s %v", name, got, err)
		}
	}
	roots, err := os.ReadDir("/")
	ok(t, err)
	if !slices.EqualFunc(roots, []string{"home", "repo", "tmp"}, func(e os.DirEntry, name string) bool { return e.Name() == name }) {
		t.Errorf("/: %v", roots)
	}
}

func write(t *testing.T, path, text string) {
	t.Helper()
	ok(t, os.WriteFile(path, []byte(text), 0o644))
}

func want(t *testing.T, path, text string) {
	t.Helper()
	got, err := os.ReadFile(path)
	ok(t, err)
	if string(got) != text {
		t.Errorf("%s holds %q, want %q", path, got, text)
	}
}

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func is(t *testing.T, err, code error) {
	t.Helper()
	if !errors.Is(err, code) {
		t.Errorf("error %v, want %v", err, code)
	}
}
