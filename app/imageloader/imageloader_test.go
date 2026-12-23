package imageloader

import (
	"example.com/garnish/internal/testwait"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
)

// Resolver must satisfy glimmer's loader/poller seam.
var (
	_ inputs.ImageLoader = New(nil).Load
	_ inputs.ImagePoller = New(nil)
)

func TestLoad_LocalFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "pic.png")
	want := []byte("PNGDATA")
	if err := os.WriteFile(p, want, 0o644); err != nil {
		t.Fatal(err)
	}
	r := New(nil, func() string { return dir })
	var got []byte
	var gotErr error
	r.Load(filepath.ToSlash(p), func(b []byte, e error) { got, gotErr = b, e })
	// Local reads are synchronous — no Poll needed.
	if gotErr != nil || string(got) != string(want) {
		t.Fatalf("local load: got %q err %v", got, gotErr)
	}
	// Relative path resolves against the root.
	r.Load("pic.png", func(b []byte, e error) { got, gotErr = b, e })
	if gotErr != nil || string(got) != string(want) {
		t.Fatalf("relative load: got %q err %v", got, gotErr)
	}
}

func TestLoad_HTTP(t *testing.T) {
	want := []byte("\x89PNG-bytes")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(want)
	}))
	defer srv.Close()

	r := New(nil)
	done := make(chan []byte, 1)
	var loadErr error
	r.Load(srv.URL, func(b []byte, e error) { loadErr = e; done <- b })

	// HTTP delivery is async, drained by Poll on the UI goroutine.
	got := drain(t, r, done)
	if loadErr != nil || string(got) != string(want) {
		t.Fatalf("http load: got %q err %v", got, loadErr)
	}
}

func TestLoad_HTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	r := New(nil)
	done := make(chan []byte, 1)
	var loadErr error
	r.Load(srv.URL, func(b []byte, e error) { loadErr = e; done <- b })
	drain(t, r, done)
	if loadErr == nil {
		t.Fatal("expected error for 404 response")
	}
}

func TestLoad_OmniWarmsThenReads(t *testing.T) {
	fs := &fakeFS{
		fileData: map[string][]byte{"/docs/logo.png": []byte("OMNIBYTES")},
	}
	r := New(fs)
	var got []byte
	var gotErr error
	r.Load("omni://docs/logo.png", func(b []byte, e error) { got, gotErr = b, e })
	if gotErr != nil || string(got) != "OMNIBYTES" {
		t.Fatalf("omni load: got %q err %v", got, gotErr)
	}
	if fs.readDirs != 1 {
		t.Fatalf("first omni read should warm with one ReadDir, got %d", fs.readDirs)
	}
	// A second read reuses the warmed cache — no further ReadDir.
	r.Load("omni://docs/logo.png", func(b []byte, e error) { got, gotErr = b, e })
	if fs.readDirs != 1 {
		t.Fatalf("warmed omni read should not re-list, got %d ReadDirs", fs.readDirs)
	}
}

func TestLoad_OmniNilBackendErrors(t *testing.T) {
	r := New(nil)
	var gotErr error
	r.Load("omni://x.png", func(_ []byte, e error) { gotErr = e })
	if gotErr == nil {
		t.Fatal("omni:// with no backend should error")
	}
}

// drain polls until done delivers (or fails the test). HTTP fetches run on a
// goroutine, so we poll a few times.
func TestLoad_LocalRefused(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	x := filepath.Join(outside, "x.png")
	if err := os.WriteFile(x, []byte("X"), 0o644); err != nil {
		t.Fatal(err)
	}
	inside := filepath.Join(dir, "in.png")
	if err := os.WriteFile(inside, []byte("IN"), 0o644); err != nil {
		t.Fatal(err)
	}

	cases := []string{
		"../x.png",
		filepath.ToSlash(filepath.Join(outside, "x.png")),
	}
	for _, src := range cases {
		r := New(nil, func() string { return dir })
		calls := 0
		var gotErr error
		r.Load(src, func(_ []byte, e error) { calls++; gotErr = e })
		if calls != 1 {
			t.Errorf("%s: done called %d times, want 1", src, calls)
		}
		if gotErr == nil {
			t.Errorf("%s: expected refusal, got nil", src)
			continue
		}
		if !strings.Contains(gotErr.Error(), src) {
			t.Errorf("%s: error %q does not name the path", src, gotErr)
		}
		if !strings.Contains(strings.ToLower(gotErr.Error()), "outside the project") {
			t.Errorf("%s: error %q does not say outside the project", src, gotErr)
		}
	}

	link := filepath.Join(dir, "link.png")
	if err := os.Symlink(filepath.Join(outside, "x.png"), link); err != nil {
		t.Skip("cannot create symlinks on this system")
	}
	r := New(nil, func() string { return dir })
	calls := 0
	var gotErr error
	r.Load("link.png", func(_ []byte, e error) { calls++; gotErr = e })
	if calls != 1 {
		t.Errorf("symlink: done called %d times, want 1", calls)
	}
	if gotErr == nil {
		t.Error("symlink: expected refusal, got nil")
	}
}

func TestLoad_LocalNoRoot(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "pic.png")
	if err := os.WriteFile(p, []byte("PNG"), 0o644); err != nil {
		t.Fatal(err)
	}
	abs := filepath.ToSlash(p)
	for _, r := range []*Resolver{New(nil), New(nil, func() string { return "" })} {
		for _, src := range []string{"pic.png", abs} {
			calls := 0
			var gotErr error
			r.Load(src, func(_ []byte, e error) { calls++; gotErr = e })
			if calls != 1 {
				t.Errorf("src %s: done called %d times, want 1", src, calls)
			}
			if gotErr == nil {
				t.Errorf("src %s: expected refusal with no root", src)
			}
		}
	}
}

func TestLoad_LocalRootChanges(t *testing.T) {
	dir1 := t.TempDir()
	dir2 := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir1, "a.png"), []byte("A"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir2, "b.png"), []byte("B"), 0o644); err != nil {
		t.Fatal(err)
	}
	root := dir1
	r := New(nil, func() string { return root })
	var got []byte
	var gotErr error
	r.Load("a.png", func(b []byte, e error) { got, gotErr = b, e })
	if gotErr != nil || string(got) != "A" {
		t.Fatalf("first root: got %q err %v", got, gotErr)
	}
	root = dir2
	r.Load("b.png", func(b []byte, e error) { got, gotErr = b, e })
	if gotErr != nil || string(got) != "B" {
		t.Fatalf("second root: got %q err %v", got, gotErr)
	}
	r.Load("a.png", func(b []byte, e error) { got, gotErr = b, e })
	if gotErr == nil {
		t.Fatal("expected refusal after root change")
	}
}

func TestLoad_LocalTooLarge(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "big.png")
	data := make([]byte, maxImageBytes+1)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	r := New(nil, func() string { return dir })
	var gotErr error
	r.Load("big.png", func(_ []byte, e error) { gotErr = e })
	if gotErr == nil {
		t.Fatal("expected refusal for oversized file")
	}
}

func drain(t *testing.T, r *Resolver, done <-chan []byte) []byte {
	t.Helper()
	var got []byte
	testwait.UntilDo(t, time.Second, "load to deliver", r.Poll, func() bool {
		select {
		case got = <-done:
			return true
		default:
			return false
		}
	})
	return got
}

// fakeFS is a minimal synchronous files.FS for the omni-routing test.
type fakeFS struct {
	fileData map[string][]byte
	readDirs int
	changes  core.Publisher[files.FSChange]
}

func (f *fakeFS) ReadDir(_ string, _ files.Ref, done func([]files.FileEntry, error)) {
	f.readDirs++
	done(nil, nil)
}
func (f *fakeFS) ReadFile(p string, _ files.Ref, done func([]byte, error)) {
	if b, ok := f.fileData[p]; ok {
		done(b, nil)
		return
	}
	done(nil, os.ErrNotExist)
}
func (f *fakeFS) WriteFile(string, []byte, func(error))    {}
func (f *fakeFS) Mkdir(string, func(error))                {}
func (f *fakeFS) Remove(string, func(error))               {}
func (f *fakeFS) Rename(string, string, func(error))       {}
func (f *fakeFS) Changes() *core.Publisher[files.FSChange] { return &f.changes }
