//go:build js

package projectfs

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"syscall/js"
	"testing"
	"time"
)

// TestPhase is one step of testdata/scenario.mjs, which runs this program several times,
// in one tab or another, and closes and opens tabs in between.
func TestPhase(t *testing.T) {
	phase, found := map[string]func(*testing.T){
		"write":     writePhase,
		"other tab": otherTabPhase,
		"rename":    renamePhase,
		"renamed":   renamedPhase,
		"order":     orderPhase,
		"full":      fullPhase,
		"large":     largePhase,
		"larger":    largerPhase,
		"erase":     erasePhase,
		"erased":    erasedPhase,
		"memory":    memoryPhase,
		"leave":     leavePhase,
		"left":      leftPhase,
		"flush":     flushPhase,
		"flushed":   flushedPhase,
		"half":      halfPhase,
		"unstored":  unstoredPhase,
		"unsaved":   unsavedPhase,
		"edits":     editsPhase,
		"broken":    brokenPhase,
		"apart":     apartPhase,
		"untouched": untouchedPhase,
		"newer":     newerPhase,
		"older":     olderPhase,
	}[os.Getenv("PHASE")]
	if !found {
		t.Skip("run by TestInNode and TestInChromium")
	}
	phase(t)
}

const person = "0190-ann"

func mount(t *testing.T) {
	t.Helper()
	ok(t, Mount(context.Background(), person))
}

// stored waits until IndexedDB has everything.
func stored(t *testing.T) {
	t.Helper()
	until(t, "everything is stored", func() bool { return !Pending() })
	if err := LastError(); err != nil || !Persistent() {
		t.Fatalf("persistent %v, last error %v", Persistent(), err)
	}
}

func until(t *testing.T, what string, reached func() bool) {
	t.Helper()
	for start := time.Now(); !reached(); turn() {
		if time.Since(start) > 40*time.Second {
			t.Fatalf("never: %s (pending %v, last error %v)", what, Pending(), LastError())
		}
	}
}

// turn lets the page do what it has to do now, and comes back a moment later.
func turn() {
	done := make(chan struct{})
	f := js.FuncOf(func(js.Value, []js.Value) any { close(done); return nil })
	defer f.Release()
	js.Global().Call("setTimeout", f, 1)
	<-done
}

// tree is what is below dir: "name/" of a folder, "name=content" of a file.
func tree(t *testing.T, dir string) string {
	t.Helper()
	var all []string
	ok(t, filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == dir {
			return err
		}
		name := strings.TrimPrefix(p, dir+"/")
		if d.IsDir() {
			all = append(all, name+"/")
			return nil
		}
		data, err := os.ReadFile(p)
		all = append(all, name+"="+string(data))
		return err
	}))
	return strings.Join(all, " ")
}

func wantTree(t *testing.T, dir, want string) {
	t.Helper()
	if got := tree(t, dir); got != want {
		t.Errorf("%s holds\n %s\nwant\n %s", dir, got, want)
	}
}

func writePhase(t *testing.T) {
	if !Persistent() || LastError() != nil || Pending() {
		t.Fatalf("at the start: persistent %v, last error %v, pending %v", Persistent(), LastError(), Pending())
	}
	var changed, status atomic.Int32
	defer OnChange(func() { changed.Add(1) })()
	defer OnStatus(func() { status.Add(1) })()

	ok(t, os.MkdirAll("/home/.config/garnish", 0o700))
	write(t, "/home/.config/garnish/session.json", "session")
	if !Pending() {
		t.Error("nothing is pending right after a write")
	}
	stored(t)
	if status.Load() == 0 {
		t.Error("OnStatus was not called")
	}
	if err := Mount(context.Background(), ""); err == nil {
		t.Error("mounted for nobody")
	}
	gone, cancel := context.WithCancel(context.Background())
	cancel()
	is(t, Mount(gone, person), context.Canceled)
	mount(t)
	mount(t)
	if err := Mount(context.Background(), "somebody else"); err == nil || errors.Is(err, ErrOtherTab) {
		t.Errorf("mounted for two: %v", err)
	}
	if n := changed.Load(); n != 0 {
		t.Errorf("OnChange was called %d times for nothing in %s", n, Root)
	}

	ok(t, os.MkdirAll("p/pages/deep", 0o755))
	ok(t, os.Mkdir("p/empty", 0o750))
	write(t, "p/garnish.json", "{}")
	write(t, "p/pages/a.go", "a")
	write(t, "p/pages/deep/b.go", "b")
	write(t, "p/pages/none", "")
	write(t, "p/cut", "cut off")
	ok(t, os.Truncate("p/cut", 3))
	write(t, "p/gone", "gone")
	ok(t, os.Remove("p/gone"))
	ok(t, os.Chmod("p/pages/a.go", 0o755))
	set := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	ok(t, os.Chtimes("p/garnish.json", set, set))
	until(t, "OnChange", func() bool { return changed.Load() > 0 })
	if n := changed.Load(); n > 5 {
		t.Errorf("OnChange was called %d times for changes in a row", n)
	}
	stored(t)
}

const written = "p/ p/cut=cut p/empty/ p/garnish.json={} p/pages/ p/pages/a.go=a p/pages/deep/ p/pages/deep/b.go=b p/pages/none="

func otherTabPhase(t *testing.T) {
	want(t, "/home/.config/garnish/session.json", "session")
	is(t, Mount(context.Background(), person), ErrOtherTab)
	soon, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	is(t, Mount(soon, person), context.DeadlineExceeded)
	is(t, os.WriteFile(Root+"/x", nil, 0o644), syscall.EROFS)

	ok(t, Mount(context.Background(), "0190-bob"))
	wantTree(t, Root, "")
	write(t, "bob", "bob's")
	f, err := os.OpenFile("bob", os.O_RDWR, 0)
	ok(t, err)
	ok(t, Unmount(context.Background())) // stores it first
	ok(t, Unmount(context.Background()))
	wantTree(t, Root, "")
	_, err = f.WriteString("lost")
	is(t, err, syscall.ESTALE)
	ok(t, f.Close())
	ok(t, Mount(context.Background(), "0190-bob"))
	wantTree(t, Root, "bob=bob's")
}

func renamePhase(t *testing.T) {
	mount(t)
	wantTree(t, Root, written)
	info, err := os.Stat("p/garnish.json")
	ok(t, err)
	if info.ModTime().UTC().Year() != 2020 {
		t.Errorf("mtime %v", info.ModTime())
	}
	info, err = os.Stat("p/pages/a.go")
	ok(t, err)
	if info.Mode() != 0o755 {
		t.Errorf("mode %v", info.Mode())
	}
	f, err := os.OpenFile("p/pages/a.go", os.O_WRONLY|os.O_APPEND, 0)
	ok(t, err)
	_, err = f.WriteString("+")
	ok(t, err)
	ok(t, os.Rename("p", "q"))
	_, err = f.WriteString("+") // in the renamed folder
	ok(t, err)
	ok(t, f.Close())
	ok(t, os.RemoveAll("q/pages/deep"))
	ok(t, os.Mkdir("p", 0o755)) // another folder at the old place
	write(t, "p/new", "new")
	write(t, "q/tmp", "[]")
	ok(t, os.Rename("q/tmp", "q/garnish.json"))
	ok(t, os.Remove("/home/.config/garnish/session.json"))
	if !Pending() {
		t.Error("nothing is pending")
	}
	// The tab is closed now, without a wait.
}

const renamed = "p/ p/new=new q/ q/cut=cut q/empty/ q/garnish.json=[] q/pages/ q/pages/a.go=a++ q/pages/none="

func renamedPhase(t *testing.T) {
	wantTree(t, "/home", ".config/ .config/garnish/")
	mount(t)
	wantTree(t, Root, renamed)
}

// orderPhase writes files, and after each one a state that names it. The fake IndexedDB
// of testdata/node.mjs checks after every transaction that the file is there.
func orderPhase(t *testing.T) {
	mount(t)
	for i := range 300 {
		write(t, fmt.Sprintf("n-%d", i), "x")
		write(t, "state", strconv.Itoa(i))
		if i%7 == 0 {
			turn()
		}
	}
	for i := range 300 {
		if i%7 == 0 {
			turn()
		}
		write(t, "state", strconv.Itoa(298-i))
		ok(t, os.Remove(fmt.Sprintf("n-%d", 299-i)))
	}
	ok(t, os.Remove("state"))
	stored(t)
	wantTree(t, Root, renamed)
}

// fullPhase is in a browser with little room, until the page's makeRoom.
func fullPhase(t *testing.T) {
	mount(t)
	big := bytes.Repeat([]byte("0123456789abcdef"), 1<<17) // 2 MB
	ok(t, os.WriteFile("big", big, 0o644))
	until(t, "the write fails", func() bool { return LastError() != nil })
	if got := LastError().Error(); got != "the browser's storage is full" || !Pending() {
		t.Errorf("last error %q, pending %v", got, Pending())
	}
	if err := Unmount(context.Background()); err == nil {
		t.Fatal("unmounted with changes that are not stored")
	}
	write(t, "later", "later")
	if got, err := os.ReadFile("big"); err != nil || !bytes.Equal(got, big) {
		t.Errorf("read %d bytes, %v", len(got), err)
	}
	js.Global().Call("makeRoom")
	stored(t)
}

// largePhase is a repository of more than what one answer of IndexedDB may hold.
func largePhase(t *testing.T) {
	mount(t)
	ok(t, os.Mkdir("large", 0o755))
	for i := range 50 {
		ok(t, os.WriteFile(fmt.Sprintf("large/%d", i), bytes.Repeat([]byte{byte(i)}, 4<<20), 0o644))
	}
	ok(t, os.Mkdir("many", 0o755))
	for i := range 2000 {
		write(t, fmt.Sprintf("many/%d", i), strconv.Itoa(i))
	}
	stored(t)
}

func largerPhase(t *testing.T) {
	start := time.Now()
	mount(t)
	t.Logf("mounted in %v", time.Since(start))
	for i := range 50 {
		got, err := os.ReadFile(fmt.Sprintf("large/%d", i))
		ok(t, err)
		if !bytes.Equal(got, bytes.Repeat([]byte{byte(i)}, 4<<20)) {
			t.Fatalf("large/%d is not what was written", i)
		}
	}
	for i := range 2000 {
		want(t, fmt.Sprintf("many/%d", i), strconv.Itoa(i))
	}
	start = time.Now()
	ok(t, os.RemoveAll("large"))
	ok(t, os.RemoveAll("many"))
	stored(t)
	t.Logf("removed in %v", time.Since(start))
	wantTree(t, Root, renamed)
}

func erasePhase(t *testing.T) {
	mount(t)
	write(t, "last", "last") // is still pending
	ok(t, Erase(context.Background()))
	wantTree(t, Root, "")
	is(t, os.WriteFile("x", nil, 0o644), syscall.EROFS)
	if err := Erase(context.Background()); err == nil {
		t.Error("erased nothing")
	}
}

func erasedPhase(t *testing.T) {
	mount(t)
	wantTree(t, Root, "")
	ok(t, Unmount(context.Background()))
	ok(t, Mount(context.Background(), "0190-bob")) // whose copy is untouched
	wantTree(t, Root, "bob=bob's")
}

// brokenPhase is in a tab whose IndexedDB does not work until the page's heal. What the
// browser has of the repository must outlive whatever this tab does then.
func brokenPhase(t *testing.T) {
	for range 2 {
		is(t, Mount(context.Background(), person), ErrUnreadable)
		wantTree(t, Root, "")
		is(t, os.WriteFile("x", nil, 0o644), syscall.EROFS)
		ok(t, Unmount(context.Background()))
		if err := Erase(context.Background()); err == nil {
			t.Error("erased what was not mounted")
		}
	}
	js.Global().Call("heal")
	mount(t) // trying again is enough
	wantTree(t, Root, renamed)
}

// apartPhase is in a browser that keeps files, on a page without Web Locks: the
// repository is in memory only there, and erasing it is not about the one that is kept.
func apartPhase(t *testing.T) {
	mount(t)
	wantTree(t, Root, "")
	if Persistent() || LastError() == nil {
		t.Errorf("persistent %v, last error %v", Persistent(), LastError())
	}
	write(t, "x", "x")
	ok(t, Erase(context.Background()))
	wantTree(t, Root, "")
}

func untouchedPhase(t *testing.T) {
	mount(t)
	wantTree(t, Root, renamed)
	ok(t, Unmount(context.Background()))
}

// newerPhase has a newer version of the app open the same database in a form of its own.
func newerPhase(t *testing.T) {
	ok(t, Mount(context.Background(), "0190-cat"))
	write(t, "x", "x")
	stored(t)
	opened := false
	f := js.FuncOf(func(this js.Value, _ []js.Value) any {
		opened = true
		this.Get("result").Call("close")
		return nil
	})
	defer f.Release()
	js.Global().Get("indexedDB").Call("open", "projectfs.repo.0190-cat", 2).Set("onsuccess", f)
	until(t, "this tab lets go of the database", func() bool { return opened })
	write(t, "y", "y")
	until(t, "the write fails", func() bool { return LastError() != nil })
	if !Pending() {
		t.Error("nothing is pending")
	}
}

func olderPhase(t *testing.T) {
	is(t, Mount(context.Background(), "0190-cat"), ErrUnreadable)
	if err := Erase(context.Background()); err == nil {
		t.Error("erased a copy that this version cannot read")
	}
}

// memoryPhase is in a browser without IndexedDB and Web Locks.
func memoryPhase(t *testing.T) {
	if Persistent() || LastError() == nil {
		t.Errorf("persistent %v, last error %v", Persistent(), LastError())
	}
	write(t, "/home/x", "x")
	mount(t)
	wantTree(t, Root, "")
	write(t, "x", "x")
	want(t, "x", "x")
	if Persistent() || LastError() == nil || Pending() {
		t.Errorf("persistent %v, last error %v, pending %v", Persistent(), LastError(), Pending())
	}
	SetUnsent(true)
	ok(t, Unmount(context.Background()))
	wantTree(t, Root, "")
	mount(t)
	SetUnsent(os.Getenv("UNSENT") != "")
}

// leavePhase goes to another page while the browser is still storing very many files, so
// what was written after them waits for its turn.
func leavePhase(t *testing.T) {
	mount(t)
	ok(t, os.Mkdir("some", 0o755))
	for i := range 3000 {
		ok(t, os.WriteFile(fmt.Sprintf("some/%d", i), bytes.Repeat([]byte("x"), 10<<10), 0o644))
	}
	turn() // the page begins to store them
	write(t, "after", "after")
	js.Global().Get("location").Set("href", "about:blank")
}

// leftPhase cannot ask for the last file: the browser may have been too busy to take it.
func leftPhase(t *testing.T) {
	mount(t)
	_, err := os.Stat("after")
	t.Logf("the last file: %v", err)
	if some, err := os.ReadDir("some"); err != nil || len(some) != 3000 {
		t.Errorf("%d files, %v", len(some), err)
	}
}

// flushPhase goes away right after Flush, while the browser would still be storing.
func flushPhase(t *testing.T) {
	mount(t)
	ok(t, os.Mkdir("many", 0o755))
	for i := range 1000 {
		ok(t, os.WriteFile(fmt.Sprintf("many/%d", i), bytes.Repeat([]byte("x"), 10<<10), 0o644))
	}
	turn() // the page begins to store them
	write(t, "many/last", "last")
	write(t, "/home/last", "last")
	if !Pending() {
		t.Error("nothing is pending")
	}
	gone, cancel := context.WithCancel(context.Background())
	cancel()
	is(t, Flush(gone), context.Canceled)
	ok(t, Flush(context.Background()))
	if Pending() {
		t.Error("Flush returned with something pending")
	}
	if location := js.Global().Get("location"); location.Truthy() {
		location.Set("href", "about:blank")
	}
}

func flushedPhase(t *testing.T) {
	want(t, "/home/last", "last")
	mount(t)
	want(t, "many/last", "last")
	if many, err := os.ReadDir("many"); err != nil || len(many) != 1001 {
		t.Errorf("%d files, %v", len(many), err)
	}
	ok(t, os.RemoveAll("many"))
	ok(t, os.Remove("/home/last"))
	ok(t, Flush(context.Background()))
	ok(t, Unmount(context.Background()))
	ok(t, Flush(context.Background())) // of /home alone
}

// halfPhase is in a browser that stores nothing of /home. Flush says so, and not before the
// repository is stored.
func halfPhase(t *testing.T) {
	mount(t)
	write(t, "/home/x", "x")
	write(t, "half", "half")
	if err := Flush(context.Background()); err == nil {
		t.Error("Flush says that all is stored")
	}
	if !js.Global().Call("stores", "projectfs.repo."+person, "/half").Bool() {
		t.Error("the repository was not stored by then")
	}
	js.Global().Call("heal")
	ok(t, os.Remove("half"))
	ok(t, os.Remove("/home/x"))
	stored(t)
}

// unstoredPhase is in a browser with little room.
func unstoredPhase(t *testing.T) {
	mount(t)
	ok(t, os.WriteFile("big", bytes.Repeat([]byte("0123456789abcdef"), 1<<17), 0o644))
	if err := Flush(context.Background()); err == nil || LastError() == nil || !Pending() {
		t.Errorf("Flush = %v, last error %v, pending %v", err, LastError(), Pending())
	}
	js.Global().Call("makeRoom")
	stored(t)
}

func unsavedPhase(t *testing.T) {
	mount(t)
	ok(t, os.WriteFile("unsaved", bytes.Repeat([]byte("x"), 1<<20), 0o644))
	until(t, "the write fails", func() bool { return LastError() != nil })
}

// editsPhase leaves with everything stored, and tells whether the app has edits that
// are in no file.
func editsPhase(t *testing.T) {
	stored(t)
	SetUnsaved(true)
	SetUnsaved(os.Getenv("UNSAVED") != "")
}
