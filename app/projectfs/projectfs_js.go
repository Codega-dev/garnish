//go:build js

package projectfs

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"sync"
	"syscall"
	"syscall/js"
)

// script is what web/projectfs.js defines, undefined in a page without it.
var script = js.Global().Get("projectfs")

// Supported reports whether the page has the browser's file system.
func Supported() bool { return script.Type() == js.TypeObject }

// Mount puts the copy of the repository that this browser keeps for the person with
// that id at [Root]; a new one is empty. It does nothing when it is mounted already.
//
// It waits for the browser, so it must not run on the UI goroutine or in a js.FuncOf
// callback: the page would hang. The same goes for [Unmount] and [Erase].
//
// Where the browser gives no IndexedDB (some private windows) or no Web Locks (a page
// that is not served over https), it succeeds with a repository in memory only:
// [Persistent] is false and [LastError] says why.
//
// **On error:** nothing is mounted. The error is [ErrOtherTab], [ErrUnreadable] (both
// are worth another try), ctx's, or says that another person's repository is mounted,
// which must be unmounted first.
func Mount(ctx context.Context, userID string) error {
	if userID == "" {
		return errors.New("projectfs: mount: no user id")
	}
	return wait(ctx, "mount", userID)
}

// Unmount waits until everything is stored and takes the repository away. Files that
// are still open in it fail with ESTALE. It does nothing when none is mounted.
//
// **On error:** something could not be stored, or ctx ended first. The repository
// stays mounted and loses nothing.
func Unmount(ctx context.Context) error {
	if !Supported() {
		return nil
	}
	return wait(ctx, "unmount")
}

// Flush waits until what was changed so far, in /home too, is stored: from then on it
// outlives the page, whatever happens to that. It waits for the browser, as [Mount]
// does. Files in memory only ([Persistent]) are not waited for.
//
// **On error:** the browser would not store something ([LastError]), or ctx ended first.
// What could be stored is, also when that was only one of the two. Nothing is lost while the
// page is there, and trying goes on.
func Flush(ctx context.Context) error {
	if !Supported() {
		return nil
	}
	return wait(ctx, "flush")
}

// Erase takes the mounted repository away and deletes this browser's copy of it, with
// every change in it that was sent nowhere. Of one in memory only it deletes nothing
// from the browser.
//
// **On error:** the repository stays mounted.
func Erase(ctx context.Context) error { return wait(ctx, "erase") }

// Pending reports whether a change is not in IndexedDB yet. Closing the tab then makes
// the browser ask first.
func Pending() bool { return Supported() && script.Call("pending").Bool() }

// Persistent reports whether files outlive the tab. When it is false, [LastError] says
// why.
func Persistent() bool { return Supported() && script.Call("persistent").Bool() }

// LastError is why the browser does not store changes at present, nil when it does.
// Trying goes on.
func LastError() error {
	if !Supported() {
		return nil
	}
	if msg := script.Call("lastError").String(); msg != "" {
		return errors.New(msg)
	}
	return nil
}

// SetUnsent tells whether the repository has changes that the server lacks. While it
// is in memory only and has some, closing the tab makes the browser ask first.
// [Unmount] and [Erase] reset it.
func SetUnsent(unsent bool) {
	if Supported() {
		script.Call("setUnsent", unsent)
	}
}

// SetUnsaved tells whether the app holds edits that are in no file yet, wherever they
// belong. While it does, closing the tab makes the browser ask first.
func SetUnsaved(unsaved bool) {
	if Supported() {
		script.Call("setUnsaved", unsaved)
	}
}

// Swap puts the file at tmp in the place of the one at path, or removes path when tmp is
// "", if path is still the file that old describes (nil: there is none), and reports
// whether it was. Looking and replacing are one step: no other os call of this program
// comes in between, which os.Lstat and os.Rename cannot promise.
//
// **Requires:** old comes from os.Lstat or os.Stat of this package's file system.
// **On error:** nothing changed.
func Swap(tmp, path string, old fs.FileInfo) (swapped bool, err error) {
	if !Supported() {
		return false, errors.ErrUnsupported
	}
	was := js.Null()
	if old != nil {
		stat, ok := old.Sys().(*syscall.Stat_t)
		if !ok {
			return false, &fs.PathError{Op: "swap", Path: path, Err: errors.ErrUnsupported}
		}
		was = js.ValueOf(map[string]any{
			"ino": float64(stat.Ino), "mtimeMs": float64(old.ModTime().UnixMilli()), "size": float64(old.Size()),
		})
	}
	defer func() {
		if r := recover(); r != nil {
			thrown, ok := r.(js.Error)
			if !ok {
				panic(r)
			}
			err = &fs.PathError{Op: "swap", Path: path, Err: thrown}
		}
	}()
	return script.Call("swap", tmp, path, was).Bool(), nil
}

// OnChange calls fn after something below [Root] changed, once for many changes in a
// row. It runs on a goroutine of its own, never twice at a time; changes that happen
// meanwhile bring another call. One call may still be under way when stop returns.
func OnChange(fn func()) (stop func()) { return changes.add("onchange", fn) }

// OnStatus calls fn after what [Pending], [Persistent] or [LastError] answer may have
// changed, in the way of [OnChange].
func OnStatus(fn func()) (stop func()) { return statuses.add("onstatus", fn) }

// wait calls a method of the script that answers with a promise, and waits for it.
// When ctx ends, it cancels the call and waits for it to give up, so that the answer
// is what happened.
func wait(ctx context.Context, method string, args ...any) error {
	if !Supported() {
		return errors.ErrUnsupported
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	done := make(chan error, 1)
	resolved := js.FuncOf(func(js.Value, []js.Value) any {
		done <- nil
		return nil
	})
	defer resolved.Release()
	rejected := js.FuncOf(func(_ js.Value, args []js.Value) any {
		done <- rejection(method, args[0])
		return nil
	})
	defer rejected.Release()

	canceler := js.Global().Get("AbortController").New()
	script.Call(method, append(args, canceler.Get("signal"))...).Call("then", resolved, rejected)
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		canceler.Call("abort")
		if err := <-done; err != nil {
			return ctx.Err()
		}
		return nil
	}
}

func rejection(method string, reason js.Value) error {
	if code := reason.Get("code"); code.Type() == js.TypeString {
		switch code.String() {
		case "EOTHERTAB":
			return ErrOtherTab
		case "EUNREADABLE":
			return fmt.Errorf("%w: %s", ErrUnreadable, reason.Get("message").String())
		}
	}
	return fmt.Errorf("projectfs: %s: %s", method, reason.Get("message").String())
}

// listeners are the functions to call for one of the script's two events.
type listeners struct {
	mu   sync.Mutex
	next int
	wake map[int]chan struct{}
}

var changes, statuses listeners

func (l *listeners) add(event string, fn func()) (stop func()) {
	if !Supported() {
		return func() {}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.wake == nil {
		l.wake = map[int]chan struct{}{}
		script.Set(event, js.FuncOf(func(js.Value, []js.Value) any {
			l.tell()
			return nil
		}))
	}
	id := l.next
	l.next++
	wake := make(chan struct{}, 1)
	l.wake[id] = wake
	go func() {
		for range wake {
			fn()
		}
	}()
	return func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		if _, ok := l.wake[id]; ok {
			delete(l.wake, id)
			close(wake)
		}
	}
}

func (l *listeners) tell() {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, wake := range l.wake {
		select {
		case wake <- struct{}{}:
		default: // it has a call ahead of it
		}
	}
}
