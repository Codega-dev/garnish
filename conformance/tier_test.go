package conformance

import (
	"os"
	"path/filepath"
	"testing"
)

// TestTierForDir_SelectsTierByModule pins the validate-tier default: the
// glimmer module gets Framework (its render primitives are legal paint),
// everything else — including trees with no resolvable module — gets the
// aggressive Consumer tier.
func TestTierForDir_SelectsTierByModule(t *testing.T) {
	t.Parallel()
	writeMod := func(t *testing.T, dir, module string) {
		t.Helper()
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module "+module+"\n\ngo 1.24.0\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	base := t.TempDir()
	glimmer := filepath.Join(base, "glimmer")
	writeMod(t, glimmer, "github.com/ricochet2200/glimmer")
	pkg := filepath.Join(glimmer, "files")
	if err := os.MkdirAll(pkg, 0o755); err != nil {
		t.Fatal(err)
	}
	consumer := filepath.Join(base, "garnish")
	writeMod(t, consumer, "example.com/garnish")

	for _, tc := range []struct {
		dir  string
		want Tier
	}{
		{glimmer, Framework},
		{pkg, Framework},
		{consumer, Consumer},
		{filepath.Join(consumer, "pages"), Consumer},
	} {
		if got := TierForDir(tc.dir); got != tc.want {
			t.Errorf("TierForDir(%q) = %v, want %v", tc.dir, got, tc.want)
		}
	}
}

// TestTierForDir_UnknownTreeIsConsumer pins the safe default: a directory
// with no go.mod anywhere above it is never under-checked.
func TestTierForDir_UnknownTreeIsConsumer(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	// A bare go.mod with no module directive is unresolvable too.
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("// no module here\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := TierForDir(dir); got != Consumer {
		t.Errorf("TierForDir(bare go.mod) = %v, want Consumer", got)
	}
}
