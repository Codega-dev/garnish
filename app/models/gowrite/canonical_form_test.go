package gowrite

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/goread"
)

// spliceTwice reads src as dir/name, splices the re-emit, and checks that a
// second read and splice of the result is byte-identical (the canonical form
// is a fixed point). It returns the first splice.
func spliceTwice(t *testing.T, dir, name, src string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	reg := catalog.New()
	emit := func() []byte {
		doc, err := goread.Parse(path, reg)
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		out, err := Build(path, doc, reg, PackageNameFor(path))
		if err != nil {
			t.Fatalf("Build: %v", err)
		}
		return out
	}
	out1 := emit()
	if err := os.WriteFile(path, out1, 0o644); err != nil {
		t.Fatal(err)
	}
	if out2 := emit(); string(out1) != string(out2) {
		t.Errorf("re-emit is not a fixed point:\n%s\n---\n%s", out1, out2)
	}
	return string(out1)
}

// TestBuild_TrailingReceiverCallsStayLast: a call the source makes on the
// receiver after its children exist (editor_toolbar's `t.wire()`, a
// hand-written `page.bindData()`) resolves those children by id, so the
// re-emit keeps it after them. Moved up with the root's own setters it ran
// against an empty tree.
func TestBuild_TrailingReceiverCallsStayLast(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "trail")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	sibling := "package trail\n\nfunc (h *TrailHost) wire() {}\nfunc (h *TrailHost) prepare() {}\n"
	if err := os.WriteFile(filepath.Join(dir, "trail_host.go"), []byte(sibling), 0o644); err != nil {
		t.Fatal(err)
	}
	out := spliceTwice(t, dir, "trail_host.glimmer.go", `package trail

import (
	"github.com/ricochet2200/glimmer/inputs"
)

func (h *TrailHost) Build() {
	h.prepare()
	bar := inputs.NewToolbar(h.ID() + "_bar")
	h.AddChild(bar)
	h.wire()
}
`)
	prepare, add, wire := strings.Index(out, "trailHost.prepare()"), strings.Index(out, "trailHost.AddChild("), strings.Index(out, "trailHost.wire()")
	if prepare < 0 || add < 0 || wire < 0 {
		t.Fatalf("re-emit lost a statement:\n%s", out)
	}
	if !(prepare < add && add < wire) {
		t.Errorf("want prepare() before the child and wire() after it:\n%s", out)
	}
}

// TestBuild_UnreadableLayoutGapIsKept: a layout gap the props cannot hold (a
// helper call) is carried verbatim instead of being replaced by the default.
func TestBuild_UnreadableLayoutGapIsKept(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "gap")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "gap_host.go"), []byte("package gap\n\nfunc spacing() int { return 3 }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := spliceTwice(t, dir, "gap_host.glimmer.go", `package gap

import (
	"github.com/ricochet2200/glimmer/layout"
)

func (h *GapHost) Build() {
	h.SetLayout(layout.NewVerticalLayout(spacing()))
}
`)
	if !strings.Contains(out, "gapHost.SetLayout(layout.NewVerticalLayout(spacing()))") {
		t.Errorf("re-emit replaced the authored gap:\n%s", out)
	}
}

func TestUnqualifyOwnPackage(t *testing.T) {
	in := "\tl.Indicator = inputs.SelectableIndicatorCard\n\tx := NewLabel(\"inputs.Label\", \"\")\n\ty.inputs.Z = theme.X\n"
	want := "\tl.Indicator = SelectableIndicatorCard\n\tx := NewLabel(\"inputs.Label\", \"\")\n\ty.inputs.Z = theme.X\n"
	if got := unqualifyOwnPackage(in, "inputs"); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// TestEnsureImports_NameAlreadyBound: the author's example.com/garnish/widgets
// already binds `widgets`, so glimmer's widgets package is not added beside it.
func TestEnsureImports_NameAlreadyBound(t *testing.T) {
	src := "package pages\n\nimport (\n\t\"example.com/garnish/widgets\"\n)\n\nvar _ = widgets.NewColorRamp\n"
	out, err := ensureImports("x.go", []byte(src), []string{glimmerModule + "/widgets", glimmerModule + "/theme"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), glimmerModule+"/widgets") {
		t.Errorf("a second package named widgets was imported:\n%s", out)
	}
	if !strings.Contains(string(out), glimmerModule+"/theme") {
		t.Errorf("theme was not imported:\n%s", out)
	}
}

// TestPruneUnusedImports: an import only the old Build used goes; an import
// whose name its path does not show, and a renamed one, stay.
func TestPruneUnusedImports(t *testing.T) {
	src := "package inputs\n\nimport (\n\t\"github.com/ricochet2200/glimmer/catalog\"\n\t\"github.com/ricochet2200/glimmer/theme\"\n\tebiten \"github.com/hajimehoshi/ebiten/v2\"\n\t\"gopkg.in/yaml.v3\"\n)\n\nvar _ = catalog.ApplyVariant\n"
	out, err := pruneUnusedImports("x.go", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	if strings.Contains(s, "glimmer/theme") {
		t.Errorf("unused theme import kept:\n%s", s)
	}
	for _, keep := range []string{"glimmer/catalog", "ebiten/v2", "yaml.v3"} {
		if !strings.Contains(s, keep) {
			t.Errorf("%s was removed:\n%s", keep, s)
		}
	}
}
