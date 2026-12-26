package conformance

import (
	"path/filepath"
	"strings"
	"testing"
)

// dualDemoGlimmer is the shared designer half of the fixtures: three
// widgets, two wires (btn1.Clicked, box1.Changed), and an unwired grid.
// Each test pairs it with a code sibling that varies the ownership.
const dualDemoGlimmer = `package pages

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

type Demo struct {
	*core.BaseWidget
}

func NewDemo() *Demo {
	d := &Demo{BaseWidget: core.NewBaseWidget("demo")}
	d.Build()
	return d
}

func (d *Demo) Build() {
	btn := inputs.NewButton("btn1", "Go")
	d.AddChild(btn)
	box := inputs.NewCheckbox("box1", []string{"On"})
	d.AddChild(box)
	grid := inputs.NewTree("grid")
	d.AddChild(grid)

	// Wires
	btn.SubscribeClicked(func() { d.OnGo() })
	box.SubscribeChanged(func(sel []int) { d.OnToggle(sel) })
}

func (d *Demo) OnGo()            {}
func (d *Demo) OnToggle([]int)   {}
func (d *Demo) OnAssign()        {}
`

// dualFindings runs CheckDualWiring over files (name -> source, honouring
// pages/ subdirectories) and returns the dual-wiring findings.
func dualFindings(t *testing.T, files map[string]string) []Finding {
	t.Helper()
	cfg := fixtureRoot(t, Consumer, files)
	return byRule(CheckDualWiring(cfg), ruleDualWiring)
}

// TestDualWiring_BothOwnersFlagged is the rule's reason to exist: a
// designer wire plus a code subscription on the same (widget, signal)
// fires twice. The local-variable subscription and the struct-field
// subscription (resolved in one method, subscribed in another — the
// wireShell pattern) must each report once, at the code site, naming
// both owners.
func TestDualWiring_BothOwnersFlagged(t *testing.T) {
	t.Parallel()
	got := dualFindings(t, map[string]string{
		"pages/demo.glimmer.go": dualDemoGlimmer,
		"pages/demo.go": `package pages

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

type Demo struct {
	*core.BaseWidget
	box *inputs.Checkbox
}

func (d *Demo) wireLocal() {
	btn, _ := core.FindByID(d, "btn1").(*inputs.Button)
	btn.SubscribeClicked(func() {})
}

func (d *Demo) storeField() {
	d.box, _ = core.FindByID(d, "box1").(*inputs.Checkbox)
}

func (d *Demo) useField() {
	d.box.SubscribeChanged(func(sel []int) {})
}
`,
	})
	if len(got) != 2 {
		t.Fatalf("findings = %+v, want exactly the btn1.Clicked + box1.Changed collisions", got)
	}
	for _, f := range got {
		if f.Severity != Blocking {
			t.Errorf("dual-wiring must be Blocking, got %v", f.Severity)
		}
	}
	msgs := got[0].Message + "\n" + got[1].Message
	for _, want := range []string{"btn1.Clicked", "box1.Changed", "demo.glimmer.go"} {
		if !strings.Contains(msgs, want) {
			t.Errorf("messages %q miss %q", msgs, want)
		}
	}
	for _, f := range got {
		if base := filepath.Base(f.File); base != "demo.go" {
			t.Errorf("finding at %s, want the code site (demo.go)", f.File)
		}
		if f.Line <= 0 {
			t.Errorf("finding %+v has no line", f)
		}
	}
}

// TestDualWiring_DesignerOnlyClean pins the legal ideal: wires with no
// code subscription are exactly what the designer wants.
func TestDualWiring_DesignerOnlyClean(t *testing.T) {
	t.Parallel()
	got := dualFindings(t, map[string]string{
		"pages/demo.glimmer.go": dualDemoGlimmer,
		"pages/demo.go":         "package pages\n\ntype Demo struct{}\n",
	})
	if len(got) != 0 {
		t.Errorf("designer-only page flagged: %+v", got)
	}
}

// TestDualWiring_CodeOnlyClean pins the other legal side: a lone code
// subscription is hand-wiring's advisory territory, never dual ownership.
func TestDualWiring_CodeOnlyClean(t *testing.T) {
	t.Parallel()
	glimmer := `package pages

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

type Solo struct {
	*core.BaseWidget
}

func (s *Solo) Build() {
	btn := inputs.NewButton("btn1", "Go")
	s.AddChild(btn)
}
`
	got := dualFindings(t, map[string]string{
		"pages/solo.glimmer.go": glimmer,
		"pages/solo.go": `package pages

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

type Solo struct {
	*core.BaseWidget
}

func (s *Solo) wire() {
	btn, _ := core.FindByID(s, "btn1").(*inputs.Button)
	btn.SubscribeClicked(func() {})
}
`,
	})
	if len(got) != 0 {
		t.Errorf("code-only subscription flagged as dual ownership: %+v", got)
	}
}

// TestDualWiring_StampedIDsIgnored pins the dynamic-widget escape: a code
// subscription on an ID the doc never declares (stamped roster rows carry
// generated IDs no designer wire can target) cannot collide.
func TestDualWiring_StampedIDsIgnored(t *testing.T) {
	t.Parallel()
	got := dualFindings(t, map[string]string{
		"pages/demo.glimmer.go": dualDemoGlimmer,
		"pages/demo.go": `package pages

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

type Demo struct {
	*core.BaseWidget
}

func (d *Demo) wireRow() {
	pick, _ := core.FindByID(d, "row-7-pick").(*inputs.Button)
	pick.SubscribeClicked(func() {})
}
`,
	})
	if len(got) != 0 {
		t.Errorf("stamped-ID subscription flagged: %+v", got)
	}
}

// TestDualWiring_UnresolvedReceiverIgnored pins the conservative direction:
// a subscription on something the resolver cannot trace to a literal
// widget ID (a parameter, a range variable) is skipped, never guessed.
func TestDualWiring_UnresolvedReceiverIgnored(t *testing.T) {
	t.Parallel()
	got := dualFindings(t, map[string]string{
		"pages/demo.glimmer.go": dualDemoGlimmer,
		"pages/demo.go": `package pages

import (
	"github.com/ricochet2200/glimmer/inputs"
)

type Demo struct{}

func drive(btn *inputs.Button) {
	btn.SubscribeClicked(func() {})
}
`,
	})
	if len(got) != 0 {
		t.Errorf("unresolvable receiver flagged: %+v", got)
	}
}

// TestDualWiring_CasedWireStillFlagged pins the case rule: a code
// subscription cannot scope to one action-column case, so it overlaps
// every case the designer wires — including the cased one.
func TestDualWiring_CasedWireStillFlagged(t *testing.T) {
	t.Parallel()
	glimmer := `package pages

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

type Cased struct {
	*core.BaseWidget
}

func (c *Cased) Build() {
	grid := inputs.NewTree("grid")
	c.AddChild(grid)

	// Wires
	grid.SubscribeRowAction(func(v inputs.RowActionEvent) {
		if v.Col != 1 {
			return
		}
		c.OnAssign()
	})
}

func (c *Cased) OnAssign() {}
`
	got := dualFindings(t, map[string]string{
		"pages/cased.glimmer.go": glimmer,
		"pages/cased.go": `package pages

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

type Cased struct {
	*core.BaseWidget
}

func (c *Cased) wire() {
	grid, _ := core.FindByID(c, "grid").(*inputs.Tree)
	grid.SubscribeRowAction(func(v inputs.RowActionEvent) {})
}
`,
	})
	if len(got) != 1 {
		t.Fatalf("findings = %+v, want the cased grid.RowAction collision", got)
	}
	if !strings.Contains(got[0].Message, "grid.RowAction") {
		t.Errorf("message %q misses grid.RowAction", got[0].Message)
	}
}

// TestDualWiring_CardsAreInScope pins the widened scope: a card whose
// designer wire and code subscription share a (widget, signal) reports,
// exactly like a page.
func TestDualWiring_CardsAreInScope(t *testing.T) {
	t.Parallel()
	glimmer := strings.Replace(dualDemoGlimmer, "package pages", "package cards", 1)
	got := dualFindings(t, map[string]string{
		"cards/demo.glimmer.go": glimmer,
		"cards/demo.go": `package cards

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

type Demo struct {
	*core.BaseWidget
}

func (d *Demo) wireLocal() {
	btn, _ := core.FindByID(d, "btn1").(*inputs.Button)
	btn.SubscribeClicked(func() {})
}
`,
	})
	if len(got) != 1 {
		t.Fatalf("findings = %+v, want exactly the btn1.Clicked collision", got)
	}
	if !strings.Contains(got[0].Message, "btn1.Clicked") {
		t.Errorf("message %q misses btn1.Clicked", got[0].Message)
	}
	if base := filepath.Base(got[0].File); base != "demo.go" {
		t.Errorf("finding at %s, want the code site (demo.go)", got[0].File)
	}
}

// TestDualWiring_PluginsPageClean pins the revert that motivated the
// rule: the plugins page's header chrome is designer-owned now, with no
// code subscription left on ButtonGroup1 or Checkbox1.
func TestDualWiring_PluginsPageClean(t *testing.T) {
	t.Parallel()
	// Reads the real trees and writes nothing; no theme, env or cwd.
	cfg := Config{Roots: []Root{{Dir: "../pages", RepoRoot: "..", Repo: "garnish", Tier: Consumer}}}
	var ours []Finding
	for _, f := range byRule(CheckDualWiring(cfg), ruleDualWiring) {
		if filepath.Base(f.File) == "plugins.go" {
			ours = append(ours, f)
		}
	}
	if len(ours) != 0 {
		t.Errorf("plugins.go dual ownership: %+v", ours)
	}
}
