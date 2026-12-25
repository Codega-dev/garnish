package pages

import (
	"os"
	"path/filepath"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/projectwidgets"
)

func pairTestReg(t *testing.T) *catalog.Registry {
	t.Helper()
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	return reg
}

// A garnish project widget resolves to its declarative source under a
// fixture root; an unknown component and a missing file miss cleanly.
func TestResolveComponentFile(t *testing.T) {
	root := t.TempDir()
	rel := filepath.Join("cards", "create_ticket.glimmer.go")
	if err := os.MkdirAll(filepath.Join(root, "cards"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, rel), []byte("package widgets\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	abs, ok := resolveComponentFileIn(root, t.TempDir(), "CreateTicket")
	if !ok || abs != filepath.Join(root, rel) {
		t.Errorf("resolve = %q, %v, want the fixture source", abs, ok)
	}
	if _, ok := resolveComponentFileIn(root, t.TempDir(), "NoSuchWidgetAnywhere"); ok {
		t.Error("unknown component resolved")
	}
	if _, ok := resolveComponentFileIn(t.TempDir(), t.TempDir(), "CreateTicket"); ok {
		t.Error("missing file resolved")
	}
}

// A clean declarative source parses with no drops; a smuggled custom
// setter parses but drops — the exact gate the pair stages behind.
func TestParseStaged_DropsGate(t *testing.T) {
	reg := pairTestReg(t)
	clean := []byte(`package widgets
import ("github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout")
func (c *Clean) Build() {
	c.SetLayout(layout.NewVerticalLayout(8))
	L := inputs.NewLabel("t")
	c.AddChild(L)
}
`)
	if _, drops, err := parseStaged(reg, "clean.glimmer.go", clean); err != nil || len(drops) != 0 {
		t.Fatalf("clean source: drops = %v, err = %v, want neither", drops, err)
	}
	smuggled := []byte(`package widgets
import ("github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout")
func (c *Smuggled) Build() {
	c.SetLayout(layout.NewVerticalLayout(8))
	L := inputs.NewLabel("t")
	L.SetNoSuchProp(1)
	c.AddChild(L)
}
`)
	if _, drops, err := parseStaged(reg, "smuggled.glimmer.go", smuggled); err != nil {
		t.Fatalf("smuggled source should parse, got err: %v", err)
	} else if len(drops) == 0 {
		t.Fatal("smuggled setter parsed with no drops — the gate would stage it silently")
	}
}
