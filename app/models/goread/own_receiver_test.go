package goread

import (
	"os"
	"path/filepath"
	"testing"

	"example.com/garnish/app/catalog"
)

// TestParse_OwnBuildReceiver pins that a .glimmer.go whose Build receiver is
// not the file-name derivation (access_request.glimmer.go → AccessRequestCard)
// still reads, instead of failing with "no func Build() at file scope".
func TestParse_OwnBuildReceiver(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "access_request.glimmer.go")
	src := `package probehost

import "github.com/ricochet2200/glimmer/layout"

func (accessRequestCard *AccessRequestCard) Build() {
	accessRequestCard.SetLayout(layout.NewVerticalLayout(8))
}
`
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, err := Parse(path, catalog.New())
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if doc == nil {
		t.Fatal("nil document")
	}
}
