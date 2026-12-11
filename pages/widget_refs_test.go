package pages

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/files"
)

func writeRefFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

// TestProjectReferenceWarnings exercises the delete-time reference scan: a page
// constructor call, a node-id string literal, the self-skip, and that a
// same-prefixed type (FooChange) is not mistaken for the widget (Foo).
func TestProjectReferenceWarnings(t *testing.T) {
	root := t.TempDir()
	writeRefFile(t, filepath.Join(root, "foo.glimmer.go"),
		"package p\nfunc (foo *Foo) Build() { _ = core.NewBaseWidget(\"foo-tree\") }\n")
	writeRefFile(t, filepath.Join(root, "foo.go"),
		"package p\nfunc NewFoo() *Foo { return &Foo{core.NewBaseWidget(\"foo\")} }\n")

	// References by constructor, by node-id literal, and a decoy that only
	// names a same-prefixed type which must NOT count as a reference.
	writeRefFile(t, filepath.Join(root, "embeds_ctor.glimmer.go"),
		"package p\nfunc (m *M) Build() { f := NewFoo(); _ = f }\n")
	writeRefFile(t, filepath.Join(root, "binds_by_id.go"),
		"package p\nfunc x() { _ = core.FindByID(r, \"foo-tree\") }\n")
	writeRefFile(t, filepath.Join(root, "decoy.go"),
		"package p\ntype FooChange struct{}\nfunc y(c *FooChange) {}\n")

	sel := []files.FileEntry{{Path: filepath.Join(root, "foo.glimmer.go")}}
	got := projectReferenceWarnings(root, sel)

	joined := strings.Join(got, "\n")
	if !strings.Contains(joined, "embeds_ctor.glimmer.go") {
		t.Errorf("expected a warning for the constructor reference; got %v", got)
	}
	if !strings.Contains(joined, "binds_by_id.go") {
		t.Errorf("expected a warning for the node-id reference; got %v", got)
	}
	if strings.Contains(joined, "decoy.go") {
		t.Errorf("FooChange must not be mistaken for Foo; got %v", got)
	}
	// The widget's own files never flag themselves.
	if strings.Contains(joined, "foo.glimmer.go") || strings.Contains(joined, "foo.go") {
		t.Errorf("a deleted widget should not reference itself; got %v", got)
	}
}

// TestProjectReferenceWarnings_None returns nil when nothing references the
// selection, so the confirmation dialog shows no warning lines.
func TestProjectReferenceWarnings_None(t *testing.T) {
	root := t.TempDir()
	writeRefFile(t, filepath.Join(root, "lonely.glimmer.go"),
		"package p\nfunc (l *Lonely) Build() {}\n")
	writeRefFile(t, filepath.Join(root, "unrelated.go"),
		"package p\nfunc z() {}\n")

	sel := []files.FileEntry{{Path: filepath.Join(root, "lonely.glimmer.go")}}
	if got := projectReferenceWarnings(root, sel); got != nil {
		t.Errorf("expected no warnings, got %v", got)
	}
}
