package pages

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/fixset"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/app/sourcetrip"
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

// The fix file naming the widget's source wins; anything else misses.
func TestOverlayFix_MatchesByTail(t *testing.T) {
	fix := fixset.Fix{BugID: "b-1", Files: []fixset.File{
		{Path: "other/thing.go", Content: "wrong"},
		{Path: "garnish/widgets/create_ticket.glimmer.go", Content: "after"},
	}}
	after, ok := overlayFix(filepath.Join("x", "garnish", "widgets", "create_ticket.glimmer.go"), fix)
	if !ok || string(after) != "after" {
		t.Errorf("overlay = %q, %v, want the matching file's content", after, ok)
	}
	if _, ok := overlayFix("/x/widgets/other.glimmer.go", fix); ok {
		t.Error("unrelated source matched")
	}
	if _, ok := overlayFix("/x/garnish/widgets/create_ticket.glimmer.go", fixset.Fix{}); ok {
		t.Error("fix with no files matched")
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

func TestDropReport_NamesShapeAndReason(t *testing.T) {
	got := dropReport([]sourcetrip.Drop{{Stmt: "SetNoSuchProp(…)", Reason: sourcetrip.DropBadValue}})
	if !strings.Contains(got, "SetNoSuchProp") || !strings.Contains(got, string(sourcetrip.DropBadValue)) {
		t.Errorf("report = %q, want shape and reason", got)
	}
	if got := dropReport(nil); got != "" {
		t.Errorf("empty report = %q, want blank", got)
	}
}
