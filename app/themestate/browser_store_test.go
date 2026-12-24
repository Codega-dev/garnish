package themestate

import (
	"errors"
	"image/color"
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// mapStore is a map-backed localStorage; full refuses every new value.
type mapStore struct {
	m    map[string]string
	full bool
}

func (s *mapStore) Get(key string) string { return s.m[key] }

func (s *mapStore) Set(key, value string) error {
	if value == "" {
		delete(s.m, key)
		return nil
	}
	if s.full {
		return errors.New("quota exceeded")
	}
	s.m[key] = value
	return nil
}

// useBrowserStore runs the test against a browser store holding saved (""
// for nothing saved) and restores the in-memory default theme afterwards.
func useBrowserStore(t *testing.T, saved string) *mapStore {
	t.Helper()
	st := &mapStore{m: map[string]string{}}
	_ = st.Set(browserKey, saved)
	set := func(s *mapStore) {
		mu.Lock()
		defer mu.Unlock()
		storePath, pendingLoadProblem, browser = "", "", nil
		if s != nil {
			browser = s
		}
	}
	t.Cleanup(func() {
		set(nil)
		render.SetUIScale(1.0)
		Init()
	})
	render.SetUIScale(1.0)
	set(st)
	Init()
	return st
}

// TestThemePersistsInTheBrowser: with nothing stored the built-in theme loads
// without a message, and an edit is stored under garnish_theme and read back
// by the next Init.
func TestThemePersistsInTheBrowser(t *testing.T) {
	st := useBrowserStore(t, "")
	if msg := PendingLoadProblem(); msg != "" {
		t.Fatalf("empty browser store reported a problem: %q", msg)
	}
	base := Logical()
	want := color.RGBA{R: 1, G: 2, B: 3, A: 255}
	if err := EditTokens(func(tk *theme.Tokens) { tk.Primary = want }); err != nil {
		t.Fatalf("EditTokens: %v", err)
	}
	if st.m["garnish_theme"] == "" {
		t.Fatalf("edit not stored under garnish_theme: %v", st.m)
	}
	mu.Lock()
	logical = base
	mu.Unlock()
	Init()
	if got := Logical().Primary; got != want {
		t.Errorf("reloaded Primary = %v, want %v", got, want)
	}
	if msg := PendingLoadProblem(); msg != "" {
		t.Errorf("clean reload reported a problem: %q", msg)
	}
}

// TestBrowserThemeIsMigrated: the browser's value goes through the same
// migrations as the file; the retired ground key is the witness.
func TestBrowserThemeIsMigrated(t *testing.T) {
	useBrowserStore(t, `{"`+LegacyGroundKey+`":{"R":9,"G":8,"B":7,"A":255}}`)
	if got, want := Logical().SurfaceDim, (color.RGBA{R: 9, G: 8, B: 7, A: 255}); got != want {
		t.Errorf("SurfaceDim = %v, want the legacy key's %v", got, want)
	}
}

// TestDamagedBrowserThemeIsKept: a value that does not parse loads the base
// theme, tells the user without naming a file, and moves to a key of its own
// that the next save leaves alone.
func TestDamagedBrowserThemeIsKept(t *testing.T) {
	const corrupt = `{"Primary": {"R": 1,`
	st := useBrowserStore(t, corrupt)
	msg := PendingLoadProblem()
	if msg == "" {
		t.Fatal("damaged browser theme produced no load problem message")
	}
	if strings.Contains(msg, ".json") || strings.Contains(msg, ".damaged-") {
		t.Errorf("browser message names a file: %q", msg)
	}
	if v := st.m[browserKey]; v != "" {
		t.Errorf("damaged value still under %s: %q", browserKey, v)
	}
	if err := Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}
	kept := 0
	for k, v := range st.m {
		if strings.HasPrefix(k, browserKey+".damaged-") && v == corrupt {
			kept++
		}
	}
	if kept != 1 || st.m[browserKey] == "" {
		t.Errorf("want one damaged copy beside the fresh theme, got %v", st.m)
	}
}

// TestFullBrowserStoreIsReported: a refused save reaches the caller, which
// shows it, instead of being lost.
func TestFullBrowserStoreIsReported(t *testing.T) {
	st := useBrowserStore(t, "")
	st.full = true
	if err := EditTokens(func(tk *theme.Tokens) { tk.Primary.R++ }); err == nil {
		t.Error("EditTokens on a full store returned no error")
	}
}
