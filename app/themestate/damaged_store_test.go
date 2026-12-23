package themestate

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/render"
)

func findDamagedFile(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), ".damaged-") {
			return filepath.Join(dir, e.Name())
		}
	}
	t.Fatalf("no .damaged- file in %s", dir)
	return ""
}

func TestThemeStoreKeepsDamagedFile(t *testing.T) {
	t.Cleanup(func() {
		mu.Lock()
		storePath = ""
		pendingLoadProblem = ""
		mu.Unlock()
		render.SetUIScale(1.0)
		Init()
	})
	render.SetUIScale(1.0)

	// A missing store loads the base with no message.
	missingDir := t.TempDir()
	mu.Lock()
	storePath = filepath.Join(missingDir, "theme.json")
	mu.Unlock()
	Init()
	if msg := PendingLoadProblem(); msg != "" {
		t.Fatalf("missing store reported a problem: %q", msg)
	}
	base := Logical()

	// A truncated store is renamed aside, the base loads, and the problem is
	// reported once.
	dir := t.TempDir()
	path := filepath.Join(dir, "theme.json")
	corrupt := []byte(`{"Tokens": {"Primary": {"R": 1,`)
	if err := os.WriteFile(path, corrupt, 0o644); err != nil {
		t.Fatalf("seed damaged store: %v", err)
	}
	mu.Lock()
	storePath = path
	mu.Unlock()
	Init()

	msg := PendingLoadProblem()
	if msg == "" {
		t.Fatal("damaged store produced no load problem message")
	}
	if !strings.Contains(msg, ".damaged-") {
		t.Errorf("load problem message does not name the damaged copy: %q", msg)
	}
	if again := PendingLoadProblem(); again != "" {
		t.Errorf("load problem returned twice: %q", again)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("damaged store still at original path: %v", err)
	}
	damaged := findDamagedFile(t, dir)
	if got, err := os.ReadFile(damaged); err != nil || !bytes.Equal(got, corrupt) {
		t.Fatalf("damaged copy content changed: %q, %v", got, err)
	}
	if got := Logical(); got.Primary != base.Primary || got.SurfaceDim != base.SurfaceDim {
		t.Fatalf("base theme not loaded after damage: Primary=%v want %v", got.Primary, base.Primary)
	}

	// A following save writes a fresh store and leaves the renamed copy alone.
	if err := Save(); err != nil {
		t.Fatalf("Save after damage: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("fresh store not written: %v", err)
	}
	if damagedAfter := findDamagedFile(t, dir); damagedAfter != damaged {
		t.Fatalf("damaged copy renamed: %q -> %q", damaged, damagedAfter)
	}
	if got, err := os.ReadFile(damaged); err != nil || !bytes.Equal(got, corrupt) {
		t.Fatalf("save destroyed damaged copy: %q, %v", got, err)
	}
}
