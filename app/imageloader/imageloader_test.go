package imageloader

import (
	"example.com/garnish/internal/testwait"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
	r := New(nil)
	var got []byte
	var gotErr error
	r.Load(filepath.ToSlash(p), func(b []byte, e error) { got, gotErr = b, e })
	// Local reads are synchronous — no Poll needed.
	if gotErr != nil || string(got) != string(want) {
		t.Fatalf("local load: got %q err %v", got, gotErr)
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
