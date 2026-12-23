//go:build !js

package atomicfile

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func tempLeftovers(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	var out []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".atomicfile-") {
			out = append(out, e.Name())
		}
	}
	return out
}

func TestAtomicWrite(t *testing.T) {
	t.Run("success replaces the file", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "target.txt")
		if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
			t.Fatalf("seed: %v", err)
		}
		if err := Write(path, []byte("new"), 0o644); err != nil {
			t.Fatalf("Write: %v", err)
		}
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		if string(got) != "new" {
			t.Fatalf("content = %q, want new", got)
		}
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("stat: %v", err)
		}
		if perm := info.Mode().Perm(); perm != 0o644 {
			t.Errorf("perm = %o, want 644", perm)
		}
		if left := tempLeftovers(t, dir); len(left) != 0 {
			t.Errorf("temporary files left behind: %v", left)
		}
	})

	t.Run("failed rename cleans up the temp file", func(t *testing.T) {
		dir := t.TempDir()
		target := filepath.Join(dir, "blocked")
		if err := os.Mkdir(target, 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		keep := filepath.Join(target, "keep")
		if err := os.WriteFile(keep, []byte("original"), 0o644); err != nil {
			t.Fatalf("seed: %v", err)
		}
		if err := Write(target, []byte("replacement"), 0o644); err == nil {
			t.Fatal("Write over a non-empty directory succeeded, want error")
		}
		if got, err := os.ReadFile(keep); err != nil || !bytes.Equal(got, []byte("original")) {
			t.Fatalf("blocked content changed: %q, %v", got, err)
		}
		if left := tempLeftovers(t, dir); len(left) != 0 {
			t.Errorf("temporary files left behind: %v", left)
		}
	})

	t.Run("failed write leaves the original byte-identical", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "orig.txt")
		original := []byte("original bytes")
		if err := os.WriteFile(path, original, 0o644); err != nil {
			t.Fatalf("seed: %v", err)
		}
		if err := os.Chmod(dir, 0o555); err != nil {
			t.Fatalf("chmod: %v", err)
		}
		t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
		if err := Write(path, []byte("replacement"), 0o644); err == nil {
			t.Fatal("Write in a read-only directory succeeded, want error")
		}
		if err := os.Chmod(dir, 0o755); err != nil {
			t.Fatalf("restore chmod: %v", err)
		}
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		if !bytes.Equal(got, original) {
			t.Fatalf("original changed: %q, want %q", got, original)
		}
		if left := tempLeftovers(t, dir); len(left) != 0 {
			t.Errorf("temporary files left behind: %v", left)
		}
	})
}
