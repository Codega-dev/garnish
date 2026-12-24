package conformance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// wireConfigGlimmer is the designer half of the fixtures: a minimal Build()
// declaring the cb combo box and the d text input. Each test pairs it with
// a code sibling that varies the construction-time behaviour.
const wireConfigGlimmer = `package p

import "github.com/ricochet2200/glimmer/inputs"

type P struct{ initial string }

func (p *P) Build() {
	cb := inputs.NewComboBox("cb", nil)
	_ = cb
	d := inputs.NewTextInput("d")
	_ = d
}
`

// wireConfigFindings runs CheckWireConfig over files (name -> source) and
// returns the wire-config findings.
func wireConfigFindings(t *testing.T, files map[string]string) []Finding {
	t.Helper()
	cfg := fixtureRoot(t, Consumer, files)
	return byRule(CheckWireConfig(cfg), ruleWireConfig)
}

// TestCheckWireConfig_flagsConstantConfigurationInWire pins the rule's
// reason to exist: constant widget configuration applied from
// construction-time code instead of Build() is invisible to the designer.
// Every flagged form reports once, at the code site, naming the handle and
// the member.
func TestCheckWireConfig_flagsConstantConfigurationInWire(t *testing.T) {
	saved := wireConfigBacklog
	t.Cleanup(func() { wireConfigBacklog = saved })
	wireConfigBacklog = map[string]int{}

	got := wireConfigFindings(t, map[string]string{
		"cards/p/p.glimmer.go": wireConfigGlimmer,
		"cards/p/p.go": `package p

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

type P struct{ initial string }

func NewP() *P {
	p := &P{initial: "member"}
	p.Build()
	p.wire()
	return p
}

func (p *P) wire() {
	if cb, ok := core.FindByID(p, "cb").(*inputs.ComboBox); ok {
		cb.SetValue("member")
	}
	d, _ := core.FindByID(p, "d").(*inputs.TextInput)
	d.MaxLength = 200
	cb, _ := core.FindByID(p, "cb").(*inputs.ComboBox)
	cb.SetOptions([]string{"a"})
	cb.SetVisible(false)
	p.setup()
}

func (p *P) setup() {
	cb, _ := core.FindByID(p, "cb").(*inputs.ComboBox)
	cb.SetEnabled(true)
}
`,
	})
	if len(got) != 5 {
		t.Fatalf("findings = %+v, want exactly the 5 constant-configuration sites", got)
	}
	for _, f := range got {
		if base := filepath.Base(f.File); base != "p.go" {
			t.Errorf("finding at %s, want the code site (p.go)", f.File)
		}
		if f.Line <= 0 {
			t.Errorf("finding %+v has no line", f)
		}
		if f.Severity != Blocking {
			t.Errorf("finding %+v: severity = %v, want blocking (no backlog entry)", f, f.Severity)
		}
		if !strings.Contains(f.Message, "invisible to the designer") ||
			!strings.Contains(f.Message, "Build()") {
			t.Errorf("finding message must point at Build(), got %q", f.Message)
		}
	}
	msgs := []string{got[0].Message, got[1].Message, got[2].Message, got[3].Message, got[4].Message}
	joined := strings.Join(msgs, "\n")
	for _, want := range []string{
		"cb.SetValue", "d.MaxLength", "cb.SetOptions", "cb.SetVisible", "cb.SetEnabled",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("messages %q miss %q", joined, want)
		}
	}
}

// TestCheckWireConfig_ignoresBehaviourAndOutOfScope pins the other side:
// behaviour, state and run-time values legitimately live in Go, and files
// outside the rule's scope never flag.
func TestCheckWireConfig_ignoresBehaviourAndOutOfScope(t *testing.T) {
	saved := wireConfigBacklog
	t.Cleanup(func() { wireConfigBacklog = saved })
	wireConfigBacklog = map[string]int{}

	got := wireConfigFindings(t, map[string]string{
		"cards/p/p.glimmer.go": wireConfigGlimmer,
		"cards/p/p.go": `package p

import (
	"fmt"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

type P struct{ initial string }

type memberMutator struct{ p *P }

func NewP() *P {
	p := &P{initial: "member"}
	p.Build()
	p.wire()
	return p
}

func (p *P) wire() {
	cb, _ := core.FindByID(p, "cb").(*inputs.ComboBox)
	cb.SubscribeChanged(func(v []string) {})
	ci, _ := core.FindByID(p, "cb").(*inputs.ComboBox)
	ci.SetValidator(func(s string) error { return nil })
	m, _ := core.FindByID(p, "cb").(*inputs.ComboBox)
	m.Mutator = memberMutator{p}
	cb.SetValue(p.initial)
	lbl, _ := core.FindByID(p, "cb").(*inputs.ComboBox)
	lbl.SetText(fmt.Sprintf("%d", 1))
	cb.SetMinSize(10, 10)
	cb.SetMaxSize(20, 20)
	cb.SetPreferredSize(30, 30)
	cb.SetSource("rows")
	fn := func() { cb.SetValue("x") }
	_ = fn
	// conformance:ignore wire-config -- constant by design
	cb.SetValue("ignored-above")
	cb.SetValue("ignored-trailing") // conformance:ignore wire-config -- constant by design
	ghost, _ := core.FindByID(p, "no-such-id").(*inputs.ComboBox)
	ghost.SetValue("x")
}

func (p *P) onEvent() {
	cb, _ := core.FindByID(p, "cb").(*inputs.ComboBox)
	cb.SetValue("late")
}
`,
		// No .glimmer.go in this directory: wire() has no Build() to move to.
		"cards/q/q.go": `package q

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

type Q struct{}

func NewQ() *Q {
	q := &Q{}
	q.wire()
	return q
}

func (q *Q) wire() {
	cb, _ := core.FindByID(q, "cb").(*inputs.ComboBox)
	cb.SetValue("member")
}
`,
		// _test.go files never flag.
		"cards/p/p_test.go": `package p

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

func drive(p *P) {
	cb, _ := core.FindByID(p, "cb").(*inputs.ComboBox)
	cb.SetValue("member")
}
`,
	})
	if len(got) != 0 {
		t.Fatalf("behaviour, state, run-time and out-of-scope code must not flag: %+v", got)
	}
}

// TestCheckWireConfig_scansRefscreens pins that cards/refscreens/ reference
// screens are scanned like any other tracked tree: the identical constant
// configuration under cards/refscreens/ (its members.go carries an exact
// backlog entry; this fixture path is unlisted) and under cards/p/ both block.
func TestCheckWireConfig_scansRefscreens(t *testing.T) {
	saved := wireConfigBacklog
	t.Cleanup(func() { wireConfigBacklog = saved })
	wireConfigBacklog = map[string]int{}

	code := `package p

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

type P struct{}

func NewP() *P {
	p := &P{}
	p.Build()
	p.wire()
	return p
}

func (p *P) wire() {
	cb, _ := core.FindByID(p, "cb").(*inputs.ComboBox)
	cb.SetValue("member")
}
`
	got := wireConfigFindings(t, map[string]string{
		"cards/refscreens/adminsettings/p.glimmer.go": wireConfigGlimmer,
		"cards/refscreens/adminsettings/p.go":         code,
		"cards/p/p.glimmer.go":                        wireConfigGlimmer,
		"cards/p/p.go":                                code,
	})
	foundRefscreenBlocking := false
	foundCardBlocking := false
	for _, f := range got {
		path := filepath.ToSlash(f.File)
		if strings.Contains(path, "cards/refscreens/") && f.Severity == Blocking {
			foundRefscreenBlocking = true
		}
		if strings.Contains(path, "cards/p/p.go") && f.Severity == Blocking {
			foundCardBlocking = true
		}
	}
	if !foundRefscreenBlocking {
		t.Errorf("cards/refscreens/ site must be reported blocking (reference screens are scanned), got %+v", got)
	}
	if !foundCardBlocking {
		t.Errorf("cards/p/p.go site must still be reported blocking, got %+v", got)
	}
}

// TestCheckWireConfig_severityFollowsBacklog pins the escalation: constant
// configuration blocks in a file absent from wireConfigBacklog (new code
// declares in Build() from the start) and in a listed file whose count rose
// past its entry; at or under its entry it stays advisory — that is
// pre-existing debt being converted.
func TestCheckWireConfig_severityFollowsBacklog(t *testing.T) {
	saved := wireConfigBacklog
	t.Cleanup(func() { wireConfigBacklog = saved })

	files := map[string]string{
		"cards/p/p.glimmer.go": wireConfigGlimmer,
		"cards/p/p.go": `package p

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

type P struct{}

func NewP() *P {
	p := &P{}
	p.Build()
	p.wire()
	return p
}

func (p *P) wire() {
	cb, _ := core.FindByID(p, "cb").(*inputs.ComboBox)
	cb.SetValue("member")
}
`,
	}

	wireConfigBacklog = map[string]int{}
	if got := wireConfigFindings(t, files); len(got) != 1 || got[0].Severity != Blocking {
		t.Errorf("unlisted file: want 1 blocking finding, got %+v", got)
	}

	wireConfigBacklog = map[string]int{"cards/p/p.go": 1}
	got := wireConfigFindings(t, files)
	if len(got) != 1 || got[0].Severity != Advisory {
		t.Fatalf("listed file at its count: want 1 advisory finding, got %+v", got)
	}
	if strings.Contains(got[0].Message, "above the wire-config backlog") {
		t.Errorf("advisory finding must not carry the backlog prefix, got %q", got[0].Message)
	}

	wireConfigBacklog = map[string]int{"cards/p/p.go": 0}
	grew := wireConfigFindings(t, files)
	if len(grew) != 1 || grew[0].Severity != Blocking {
		t.Fatalf("listed file above its count: want 1 blocking finding, got %+v", grew)
	}
	if !strings.Contains(grew[0].Message, "above the wire-config backlog") {
		t.Errorf("blocking finding must carry the backlog prefix, got %q", grew[0].Message)
	}
}

// TestWireConfigBacklogShrinkOnly logs entries whose file now configures
// less (or is gone) so they get pruned; a rise is already a blocking finding
// from CheckWireConfig itself, so only the stale direction is checked here.
// A backlog entry whose file vanished fails: the map must not outlive the
// code it counts.
func TestWireConfigBacklogShrinkOnly(t *testing.T) {
	// Reads the real trees and writes nothing; no theme, env or cwd.
	t.Parallel()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	garnishRoot := filepath.Dir(cwd) // .../garnish/conformance -> .../garnish
	cfg := DefaultConfig(filepath.Join(garnishRoot, "..", "glimmer"), garnishRoot)
	counts := map[string]int{}
	for _, f := range byRule(CheckWireConfig(cfg), ruleWireConfig) {
		rel, err := filepath.Rel(garnishRoot, f.File)
		if err != nil {
			t.Fatal(err)
		}
		counts[filepath.ToSlash(rel)]++
	}
	for file, want := range wireConfigBacklog {
		if _, err := os.Stat(filepath.Join(garnishRoot, filepath.FromSlash(file))); err != nil {
			t.Errorf("%s: backlog entry whose file is gone (was %d) — remove the entry", file, want)
			continue
		}
		if n := counts[file]; n < want {
			t.Errorf("%s: constant configuration fell %d -> %d — lower the wireConfigBacklog entry to %d", file, want, n, n)
		}
	}
}

// TestWireConfigFontCardHasNoFindings pins FontCard as converted: the real tree
// yields no wire-config finding for it, and it holds no backlog entry.
func TestWireConfigFontCardHasNoFindings(t *testing.T) {
	// Reads the real trees and writes nothing; no theme, env or cwd.
	t.Parallel()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	garnishRoot := filepath.Dir(cwd) // .../garnish/conformance -> .../garnish
	cfg := DefaultConfig(filepath.Join(garnishRoot, "..", "glimmer"), garnishRoot)
	const file = "cards/font_card.go"
	for _, f := range byRule(CheckWireConfig(cfg), ruleWireConfig) {
		rel, err := filepath.Rel(garnishRoot, f.File)
		if err != nil {
			t.Fatal(err)
		}
		if filepath.ToSlash(rel) == file {
			t.Errorf("%s:%d: %s", file, f.Line, f.Message)
		}
	}
	if n, listed := wireConfigBacklog[file]; listed {
		t.Errorf("wireConfigBacklog still lists %s (%d)", file, n)
	}
}
