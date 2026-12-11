package gowrite

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/projectwidgets"
)

// commentedBuild exercises every anchor: a group above the root's first line,
// one above a constructor, a multi-line group above a setter, and one above
// an edge call (which anchors to the edge's child).
const commentedBuild = `package main

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

func (thing *Thing) Build() {
	// the layout
	thing.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	// above the constructor
	tv := inputs.NewTabView("tv")
	// first line
	// second line
	t1 := inputs.NewContainer("t1")
	// above the edge
	tv.AddTab("Inbox", t1)
	thing.AddChild(tv)
}
`

// readBuild parses src as thing.glimmer.go and re-emits its Build.
func readBuild(t *testing.T, src string) string {
	t.Helper()
	doc, err := goread.ParseSource("thing.glimmer.go", []byte(src), catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	out, err := EmitFile(catalog.New(), doc, "main", "Thing")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	return string(out)
}

// TestBuildCommentsAreWrittenAboveTheConstructor pins the writer half: each
// stored line is written back with one tab of indent immediately above its
// widget's constructor (the root's lines above the root's first line). The
// edge-anchored group moves above the child's constructor with it — the text
// is kept, the anchor is the widget, not the line.
func TestBuildCommentsAreWrittenAboveTheConstructor(t *testing.T) {
	got := readBuild(t, commentedBuild)
	for _, want := range []string{
		"\t// the layout\n\tthing.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))",
		"\t// above the constructor\n\ttv := inputs.NewTabView(\"tv\")",
		"\t// first line\n\t// second line\n\t// above the edge\n\tt1 := inputs.NewContainer(\"t1\")",
		"\ttv.AddTab(\"Inbox\", t1)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("re-emit missing %q:\n%s", want, got)
		}
	}
}

// TestBuildCommentsRoundTripIsAFixedPoint pins stability: emit, read, emit is
// byte-identical, so a save never moves a comment twice.
func TestBuildCommentsRoundTripIsAFixedPoint(t *testing.T) {
	once := readBuild(t, commentedBuild)
	doc, err := goread.ParseSource("thing.glimmer.go", []byte(once), catalog.New())
	if err != nil {
		t.Fatalf("re-parse of the re-emit: %v\n--- re-emit ---\n%s", err, once)
	}
	twice, err := EmitFile(catalog.New(), doc, "main", "Thing")
	if err != nil {
		t.Fatalf("re-emit: %v", err)
	}
	if string(twice) != once {
		t.Errorf("emit-read-emit is not a fixed point:\n--- once ---\n%s\n--- twice ---\n%s", once, twice)
	}
}

// TestNoCommentsEmitsWhatItEmitsToday pins the no-op: a document with no
// buildComments emits exactly what it emitted before the comment feature —
// pages/tickets.glimmer.go (whose Build carries no authored comments, only
// the regenerated // Wires and // Data markers) reads back to its own bytes.
func TestNoCommentsEmitsWhatItEmitsToday(t *testing.T) {
	path := filepath.Join("..", "..", "..", "pages", "tickets.glimmer.go")
	disk, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc, err := goread.Parse(path, reg)
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	out, err := Build(path, doc, reg, "pages")
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if !bytes.Equal(disk, out) {
		t.Errorf("a comment-free page no longer emits what it emitted before:\n%s",
			firstDiffLines(string(disk), string(out)))
	}
}

// firstDiffLines reports the first diverging line pair, so a drift failure
// points at the line instead of dumping two pages.
func firstDiffLines(a, b string) string {
	al, bl := strings.Split(a, "\n"), strings.Split(b, "\n")
	for i := range al {
		if i >= len(bl) {
			return "re-emit is shorter: first missing line " + al[i]
		}
		if al[i] != bl[i] {
			return "line " + strings.TrimSpace(al[i]) + " vs " + strings.TrimSpace(bl[i])
		}
	}
	if len(bl) > len(al) {
		return "re-emit is longer: first extra line " + bl[len(al)]
	}
	return "identical"
}
