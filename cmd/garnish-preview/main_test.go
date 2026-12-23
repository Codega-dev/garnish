package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
)

func writePreviewFile(t *testing.T, name, src string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadDocGlimmer(t *testing.T) {
	const src = `package widgets

import "github.com/ricochet2200/glimmer/inputs"

func (sample *Sample) Build() {
	title := inputs.NewLabel("title", "Hello preview")
	sample.AddChild(title)
}
`
	path := writePreviewFile(t, "sample.glimmer.go", src)
	doc, err := loadDoc(path, catalog.New())
	if err != nil {
		t.Fatalf("loadDoc(.glimmer.go): %v", err)
	}
	if doc == nil || doc.Root.Type == "" {
		t.Fatalf("loadDoc(.glimmer.go) = %+v, want a document with a root", doc)
	}
}

func TestLoadDocGarnish(t *testing.T) {
	const src = `package models

var Saved = models.Document{Version: 1}
`
	path := writePreviewFile(t, "saved.garnish.go", src)
	doc, err := loadDoc(path, catalog.New())
	if err != nil {
		t.Fatalf("loadDoc(.garnish.go): %v", err)
	}
	if doc == nil || doc.Version != 1 {
		t.Fatalf("loadDoc(.garnish.go) = %+v, want version 1", doc)
	}
}

func TestLoadDocUnsupportedExtensionNamesPath(t *testing.T) {
	path := writePreviewFile(t, "page.txt", "not a document\n")
	doc, err := loadDoc(path, catalog.New())
	if err == nil {
		t.Fatal("loadDoc(.txt) returned nil error")
	}
	if doc != nil {
		t.Fatalf("loadDoc(.txt) doc = %+v, want nil", doc)
	}
	if !strings.Contains(err.Error(), path) {
		t.Fatalf("error %q does not name path %q", err.Error(), path)
	}
}
