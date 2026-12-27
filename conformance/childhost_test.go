package conformance

import "testing"

// TestCheckChildHostContract covers the three shapes the rule has to tell apart:
// a container that routes every child method to its own slots (clean), one that
// routes only AddChild (the Dialog bug — flagged, once per missing method), and
// one whose empty AddChild refuses children outright (layout.Responsive's shape,
// which must not be pushed into declaring a contract it does not implement).
func TestCheckChildHostContract(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Framework, map[string]string{
		"good/good.go": `package good

type Good struct{}

func (g *Good) AddChild(w int)              { println(w) }
func (g *Good) InsertChild(w int, index int) { println(w, index) }
func (g *Good) RemoveChild(w int)           { println(w) }
func (g *Good) HonorsChildIndex() bool      { return true }
`,
		"bad/bad.go": `package bad

type Bad struct{}

func (b *Bad) AddChild(w int) { println(w) }
`,
		"refuses/refuses.go": `package refuses

type Refuses struct{}

func (r *Refuses) AddChild(w int)    {}
func (r *Refuses) RemoveChild(w int) {}
`,
	})

	found := byRule(CheckChildHostContract(cfg), ruleChildHost)
	if n := len(findingsIn(found, "good.go")); n != 0 {
		t.Errorf("a container routing all four methods produced %d findings, want 0", n)
	}
	if n := len(findingsIn(found, "refuses.go")); n != 0 {
		t.Errorf("an empty AddChild refuses children and is not a ChildHost, but produced %d findings", n)
	}
	bad := findingsIn(found, "bad.go")
	if len(bad) != len(childHostMethods) {
		t.Fatalf("a container overriding only AddChild produced %d findings, want one per missing method (%d)",
			len(bad), len(childHostMethods))
	}
	for _, f := range bad {
		if f.Severity != Blocking {
			t.Errorf("child-host findings must block, got %v", f.Severity)
		}
	}
}
