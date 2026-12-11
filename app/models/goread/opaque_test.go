package goread

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/sourcetrip"
)

const opaqueSibling = `package opq

func newAttachmentStrip(id string, max int) int { return max }
func NewZzPill(id string) int                    { return 0 }
`

const opaqueHost = `package opq

import "github.com/ricochet2200/glimmer/layout"

func (h *OpaqueHost) Build() {
	h.SetLayout(layout.NewVerticalLayout(8))
	strip := newAttachmentStrip("strip", 3+1)
	strip.SetLabel("files")
	badge := NewZzPill("badge")
	strip.AddChild(badge)
	h.AddChild(strip)
}
`

func writeOpaquePkg(t *testing.T, host string) string {
	t.Helper()
	dir := t.TempDir()
	for name, src := range map[string]string{"widgets.go": opaqueSibling, "opaque_host.glimmer.go": host} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return filepath.Join(dir, "opaque_host.glimmer.go")
}

func TestParse_OpaqueSamePackageChildren(t *testing.T) {
	doc, err := Parse(writeOpaquePkg(t, opaqueHost), catalog.New())
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(doc.Root.Children) != 1 {
		t.Fatalf("root children = %+v", doc.Root.Children)
	}
	strip := doc.Root.Children[0]
	if strip.Type != sourcetrip.OpaqueType || strip.ID != "strip" {
		t.Fatalf("strip = %s/%s", strip.Type, strip.ID)
	}
	if got := strip.Props[sourcetrip.OpaqueCalleeKey]; got != "newAttachmentStrip" {
		t.Errorf("callee = %v", got)
	}
	if got := strip.Props[sourcetrip.OpaqueCallKey]; got != `newAttachmentStrip("strip", 3+1)` {
		t.Errorf("call key = %v", got)
	}
	if got, want := strip.Props["opaqueCalls"], []interface{}{`SetLabel("files")`}; !reflect.DeepEqual(got, want) {
		t.Errorf("opaqueCalls = %#v, want %#v", got, want)
	}
	if len(strip.Children) != 1 {
		t.Fatalf("strip children = %+v", strip.Children)
	}
	badge := strip.Children[0]
	if badge.Type != sourcetrip.OpaqueType || badge.Props[sourcetrip.OpaqueCalleeKey] != "NewZzPill" || badge.Props[sourcetrip.OpaqueCallKey] != `NewZzPill("badge")` {
		t.Errorf("badge = %+v", badge)
	}
}

func TestParse_OpaqueTypoGuards(t *testing.T) {
	for name, repl := range map[string]string{
		"undeclared bare": `strip := newAttachmentStrp("strip", 1)`,
		"qualified":       `strip := opq.NewZzPill("strip")`,
	} {
		host := `package opq

func (h *OpaqueHost) Build() {
	` + repl + `
	h.AddChild(strip)
}
`
		_, err := Parse(writeOpaquePkg(t, host), catalog.New())
		if err == nil {
			t.Errorf("%s: parse unexpectedly succeeded", name)
		}
	}
}

// Two opaque locals that normalise to one id ("_strip" and "strip") would
// merge on the next save, so they are refused like a duplicate variable.
func TestParse_OpaqueLocalsSharingANormalisedIDAreRefused(t *testing.T) {
	host := `package opq

func (h *OpaqueHost) Build() {
	_strip := newAttachmentStrip("a", 1)
	strip := newAttachmentStrip("b", 1)
	h.AddChild(_strip)
	h.AddChild(strip)
}
`
	if _, err := Parse(writeOpaquePkg(t, host), catalog.New()); err == nil {
		t.Error("parse unexpectedly succeeded")
	}
}
