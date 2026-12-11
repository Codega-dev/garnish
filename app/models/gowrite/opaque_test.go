package gowrite

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/goread"
)

const opaqueRoundTripHost = `package opq

import (
	"github.com/ricochet2200/glimmer/layout"
)

func (h *OpaqueHost) Build() {
	h.SetLayout(layout.NewVerticalLayout(8))
	strip := newAttachmentStrip("strip", 3+1)
	strip.SetLabel("files")
	badge := NewZzPill("badge", opts(1, 2))
	strip.AddChild(badge)
	h.AddChild(strip)
}
`

func TestEmit_OpaqueNodesFixedPoint(t *testing.T) {
	dir := t.TempDir()
	sibling := "package opq\n\nfunc newAttachmentStrip(id string, max int) int { return max }\nfunc NewZzPill(id string, o int) int { return o }\nfunc opts(a, b int) int { return a + b }\n"
	if err := os.WriteFile(filepath.Join(dir, "widgets.go"), []byte(sibling), 0o644); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "opaque_host.glimmer.go")
	if err := os.WriteFile(path, []byte(opaqueRoundTripHost), 0o644); err != nil {
		t.Fatal(err)
	}
	reg := catalog.New()
	doc1, err := goread.Parse(path, reg)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	out1, err := EmitFile(reg, doc1, "opq", "OpaqueHost")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	for _, want := range []string{
		`strip := newAttachmentStrip("strip", 3+1)`,
		`strip.SetLabel("files")`,
		`badge := NewZzPill("badge", opts(1, 2))`,
		`strip.AddChild(badge)`,
	} {
		if !strings.Contains(string(out1), want) {
			t.Errorf("emitted source lacks %q:\n%s", want, out1)
		}
	}
	if strings.Contains(string(out1), `"example.com/garnish/opq"`) || strings.Contains(string(out1), "opq.") {
		t.Errorf("emitted source imports or qualifies its own package:\n%s", out1)
	}
	path2 := filepath.Join(dir, "opaque_host.glimmer.go")
	if err := os.WriteFile(path2, out1, 0o644); err != nil {
		t.Fatal(err)
	}
	doc2, err := goread.Parse(path2, reg)
	if err != nil {
		t.Fatalf("re-Parse: %v\n%s", err, out1)
	}
	if !reflect.DeepEqual(doc1.Root, doc2.Root) {
		t.Errorf("parse-emit-parse changed the tree:\n%+v\n%+v", doc1.Root, doc2.Root)
	}
	out2, err := EmitFile(reg, doc2, "opq", "OpaqueHost")
	if err != nil {
		t.Fatal(err)
	}
	if string(out1) != string(out2) {
		t.Errorf("emit is not a fixed point:\n%s\n---\n%s", out1, out2)
	}
}

// TestEmit_OpaqueCallsFollowTheReceiverRename is the regression for opaque
// children whose ids are computed from the receiver's, the form a composite
// uses so several instances can coexist (glimmer's chat.glimmer.go:
// newChatTranscript(c.ID() + ".transcript")). The emitter names the receiver
// after the type (h becomes opaqueHost), so text carried verbatim — the call,
// the calls made on the child, a field assignment — must name the receiver
// the same way, or the saved Build refers to a receiver that no longer exists.
// A selector's field name and a composite-literal key that happen to spell
// the receiver are not references to it and keep their spelling.
func TestEmit_OpaqueCallsFollowTheReceiverRename(t *testing.T) {
	dir := t.TempDir()
	sibling := "package opq\n\nfunc newStrip(id string) int { return 0 }\n"
	if err := os.WriteFile(filepath.Join(dir, "widgets.go"), []byte(sibling), 0o644); err != nil {
		t.Fatal(err)
	}
	const src = `package opq

func (h *OpaqueHost) Build() {
	strip := newStrip(h.ID() + ".strip")
	strip.SetLabel(h.ID())
	strip.Max = h.Max
	strip.SetVisible(false)
	strip.SetOpts(opts{h: 1})
	h.AddChild(strip)
}
`
	path := filepath.Join(dir, "opaque_host.glimmer.go")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	reg := catalog.New()
	doc1, err := goread.Parse(path, reg)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	out1, err := EmitFile(reg, doc1, "opq", "OpaqueHost")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	for _, want := range []string{
		`func (opaqueHost *OpaqueHost) Build()`,
		`newStrip(opaqueHost.ID() + ".strip")`,
		`.SetLabel(opaqueHost.ID())`,
		`.Max = opaqueHost.Max`,
		`.SetVisible(false)`,
		`.SetOpts(opts{h: 1})`,
	} {
		if !strings.Contains(string(out1), want) {
			t.Errorf("emitted source lacks %q:\n%s", want, out1)
		}
	}
	if strings.Contains(string(out1), "h.ID()") || strings.Contains(string(out1), "= h.") {
		t.Errorf("emitted source still names the source's receiver h:\n%s", out1)
	}
	if err := os.WriteFile(path, out1, 0o644); err != nil {
		t.Fatal(err)
	}
	doc2, err := goread.Parse(path, reg)
	if err != nil {
		t.Fatalf("re-Parse: %v\n%s", err, out1)
	}
	if !reflect.DeepEqual(doc1.Root, doc2.Root) {
		t.Errorf("parse-emit-parse changed the tree:\n%+v\n%+v", doc1.Root, doc2.Root)
	}
	out2, err := EmitFile(reg, doc2, "opq", "OpaqueHost")
	if err != nil {
		t.Fatal(err)
	}
	if string(out1) != string(out2) {
		t.Errorf("emit is not a fixed point:\n%s\n---\n%s", out1, out2)
	}
}

// TestEmit_OpaqueArgumentsKeepTheirImports pins that a package named only
// inside an opaque call's arguments keeps its import on save: the callee is
// same-package, but layout.NewVerticalLayout in the argument list is not.
func TestEmit_OpaqueArgumentsKeepTheirImports(t *testing.T) {
	dir := t.TempDir()
	sibling := "package opq\n\nimport \"github.com/ricochet2200/glimmer/core\"\n\nfunc newStrip(id string, l core.Layout) int { return 0 }\n"
	if err := os.WriteFile(filepath.Join(dir, "widgets.go"), []byte(sibling), 0o644); err != nil {
		t.Fatal(err)
	}
	src := "package opq\n\nimport (\n\t\"github.com/ricochet2200/glimmer/layout\"\n)\n\nfunc (h *OpaqueHost) Build() {\n\tstrip := newStrip(\"strip\", layout.NewVerticalLayout(8))\n\th.AddChild(strip)\n}\n"
	path := filepath.Join(dir, "opaque_host.glimmer.go")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	reg := catalog.New()
	doc, err := goread.Parse(path, reg)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	out, err := EmitFile(reg, doc, "opq", "OpaqueHost")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	if !strings.Contains(string(out), `"github.com/ricochet2200/glimmer/layout"`) {
		t.Errorf("layout import lost on save:\n%s", out)
	}
	if !strings.Contains(string(out), `strip := newStrip("strip", layout.NewVerticalLayout(8))`) {
		t.Errorf("opaque call changed:\n%s", out)
	}
}

// TestEmit_OpaqueUnderscoreLocalIsAFixedPoint is the regression for a
// leading-underscore local, the glimmer generator's own style
// (`_density := NewSegmentedGroup(c.ID()+".density", ...)` in
// kanban_card_settings.glimmer.go). An opaque node's id is its local's name and
// the emitter names the local back from the id with catalog.VarName, which
// trims a leading "_": the first read gave id "_density", the re-emit wrote
// `density`, and the second read gave id "density", so a designer save was not
// a fixed point. goread now takes the normalised name as the id on the first
// read.
func TestEmit_OpaqueUnderscoreLocalIsAFixedPoint(t *testing.T) {
	dir := t.TempDir()
	sibling := "package opq\n\nfunc newStrip(id string, labels ...string) int { return 0 }\n"
	if err := os.WriteFile(filepath.Join(dir, "widgets.go"), []byte(sibling), 0o644); err != nil {
		t.Fatal(err)
	}
	const src = `package opq

func (h *OpaqueHost) Build() {
	_density := newStrip(h.ID()+".density", "Comfortable", "Compact")
	_density.SetLabel(h.ID())
	h.AddChild(_density)
}
`
	path := filepath.Join(dir, "opaque_host.glimmer.go")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	reg := catalog.New()
	doc1, err := goread.Parse(path, reg)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(doc1.Root.Children) != 1 || doc1.Root.Children[0].ID != "density" {
		t.Fatalf("children = %+v, want one node with the normalised id %q", doc1.Root.Children, "density")
	}
	out1, err := EmitFile(reg, doc1, "opq", "OpaqueHost")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	if err := os.WriteFile(path, out1, 0o644); err != nil {
		t.Fatal(err)
	}
	doc2, err := goread.Parse(path, reg)
	if err != nil {
		t.Fatalf("re-Parse: %v\n%s", err, out1)
	}
	if !reflect.DeepEqual(doc1.Root, doc2.Root) {
		t.Errorf("parse-emit-parse changed the tree:\n%+v\n%+v\n%s", doc1.Root, doc2.Root, out1)
	}
}
