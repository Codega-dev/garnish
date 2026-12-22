package gowrite

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
)

func atomicTempLeftovers(t *testing.T, dir string) []string {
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

func TestSaveIsAtomic(t *testing.T) {
	const original = `package main

import (
	"fmt"

	"github.com/ricochet2200/glimmer/core"
)

type Atomic struct{ *core.BaseWidget }

func helper() { fmt.Println("hi") }
`

	t.Run("successful write replaces the file", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "atomic.glimmer.go")
		if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
			t.Fatalf("seed: %v", err)
		}
		if err := Save(path, sampleDoc(), catalog.New()); err != nil {
			t.Fatalf("Save: %v", err)
		}
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		if bytes.Equal(got, []byte(original)) {
			t.Fatal("Save did not replace the file content")
		}
		if !strings.Contains(string(got), "func (atomic *Atomic) Build()") {
			t.Fatalf("replacement missing Build method:\n%s", got)
		}
		if left := atomicTempLeftovers(t, dir); len(left) != 0 {
			t.Errorf("temporary files left behind: %v", left)
		}
	})

	t.Run("failed write leaves the original byte-identical", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "atomic.glimmer.go")
		if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
			t.Fatalf("seed: %v", err)
		}
		if err := os.Chmod(dir, 0o555); err != nil {
			t.Fatalf("chmod: %v", err)
		}
		t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
		if err := Save(path, sampleDoc(), catalog.New()); err == nil {
			t.Fatal("Save in a read-only directory succeeded, want error")
		}
		if err := os.Chmod(dir, 0o755); err != nil {
			t.Fatalf("restore chmod: %v", err)
		}
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		if !bytes.Equal(got, []byte(original)) {
			t.Fatalf("original changed:\ngot:\n%s\nwant:\n%s", got, original)
		}
		if left := atomicTempLeftovers(t, dir); len(left) != 0 {
			t.Errorf("temporary files left behind: %v", left)
		}
		if _, err := os.Stat(filepath.Join(dir, "atomic.go")); !os.IsNotExist(err) {
			t.Errorf("failed Save scaffolded a sibling: %v", err)
		}
	})
}
