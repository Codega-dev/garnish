package conformance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckHandWiring_flagsPageAndCardSubscribes(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Consumer, map[string]string{
		// Hand file in pages/: a widget-signal subscribe is invisible wiring.
		"pages/tickets_review.go": "package pages\n" +
			"func (t *Tickets) wireReview(tree Tree) {\n" +
			"\ttree.SubscribeActivated(func(ev RowActivated) { b.show(ev) })\n" +
			"\ttree.SubscribeRowClicked(func(ev RowActivated) { b.show(ev) })\n" +
			"}\n",
		// Same in cards/: a card is designer-visible UI like a page, so its
		// hand-wired subscriptions are invisible wiring too.
		"cards/thread.go": "package cards\n" +
			"func (c *Chat) wire(tree Tree) {\n" +
			"\ttree.SubscribeRowClicked(func(ev RowActivated) { c.show(ev) })\n" +
			"}\n",
		// The designer-owned file is the sanctioned home for wires.
		"pages/tickets.glimmer.go": "package pages\n" +
			"func (t *Tickets) Build(tree Tree) {\n" +
			"\ttree.SubscribeRowClicked(func(v RowActivated) { b.showBug(v) })\n" +
			"}\n",
		// The same sanction holds for a card's designer-owned file.
		"cards/thread.glimmer.go": "package cards\n" +
			"func (c *Chat) Build(tree Tree) {\n" +
			"\ttree.SubscribeRowClicked(func(v RowActivated) { c.showBug(v) })\n" +
			"}\n",
		// A garnish widget subscribing to its own composed children is internal
		// composition, not page behaviour.
		"widgets/picker.go": "package widgets\n" +
			"func (p *P) hook(cb Combo) { cb.SubscribeChanged(func(e E) {}) }\n",
		// A bare pub/sub Subscribe is not a widget signal.
		"pages/feed.go": "package pages\n" +
			"func (t *Tickets) watch(pub Pub) { pub.Subscribe(func(e E) {}) }\n",
		// Shot scaffolding stages whichever scene the finding needs — its
		// subscriptions are conditional by construction, so it is out of scope.
		"cards/stage_shot.go": "package cards\n" +
			"func (c *Chat) stage(tree Tree) {\n" +
			"\ttree.SubscribeRowClicked(func(ev RowActivated) { c.show(ev) })\n" +
			"}\n",
	})

	got := CheckHandWiring(cfg)

	if n := len(findingsIn(got, "tickets_review.go")); n != 2 {
		t.Errorf("hand page file: want 2 findings, got %d: %+v", n, findingsIn(got, "tickets_review.go"))
	}
	if n := len(findingsIn(got, "thread.go")); n != 1 {
		t.Errorf("hand card file: want 1 finding, got %d: %+v", n, findingsIn(got, "thread.go"))
	}
	for _, name := range []string{"tickets.glimmer.go", "thread.glimmer.go", "picker.go", "feed.go", "stage_shot.go"} {
		if n := len(findingsIn(got, name)); n != 0 {
			t.Errorf("%s: want 0 findings, got %d: %+v", name, n, findingsIn(got, name))
		}
	}
}

// TestCheckHandWiring_CardsAreInScope pins the widened scope: a card file
// with no backlog entry reports (blocking — new code wires in the
// .glimmer.go), a widget file with the same call stays silent, and a card
// shot file stays silent.
func TestCheckHandWiring_CardsAreInScope(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Consumer, map[string]string{
		"cards/c.go": "package cards\n" +
			"func (c *C) wire(tree Tree) {\n" +
			"\ttree.SubscribeRowClicked(func(ev E) { c.show(ev) })\n" +
			"}\n",
		"widgets/w.go": "package widgets\n" +
			"func (w *W) hook(tree Tree) {\n" +
			"\ttree.SubscribeRowClicked(func(ev E) { w.show(ev) })\n" +
			"}\n",
		"cards/c_shot.go": "package cards\n" +
			"func (c *C) stage(tree Tree) {\n" +
			"\ttree.SubscribeRowClicked(func(ev E) { c.show(ev) })\n" +
			"}\n",
	})

	got := CheckHandWiring(cfg)

	c := findingsIn(got, "c.go")
	if len(c) != 1 {
		t.Fatalf("cards/c.go: want 1 finding, got %d: %+v", len(c), c)
	}
	if c[0].Severity != Blocking {
		t.Errorf("cards/c.go (unlisted): severity = %v, want blocking", c[0].Severity)
	}
	for _, name := range []string{"w.go", "c_shot.go"} {
		if n := len(findingsIn(got, name)); n != 0 {
			t.Errorf("%s: want 0 findings, got %d: %+v", name, n, findingsIn(got, name))
		}
	}
}

// TestCheckHandWiring_BacklogEscalation pins the severity split: findings at
// or under a listed file's count stay advisory (pre-existing debt), the
// first site past its count is blocking (new wiring).
func TestCheckHandWiring_BacklogEscalation(t *testing.T) {
	saved := handWiringBacklog
	t.Cleanup(func() { handWiringBacklog = saved })
	handWiringBacklog = map[string]int{"cards/c.go": 1}

	cfg := fixtureRoot(t, Consumer, map[string]string{
		"cards/c.go": "package cards\n" +
			"func (c *C) wire(tree Tree) {\n" +
			"\ttree.SubscribeRowClicked(func(ev E) { c.show(ev) })\n" +
			"\ttree.SubscribeActivated(func(ev E) { c.show(ev) })\n" +
			"}\n",
	})

	got := CheckHandWiring(cfg)
	fs := findingsIn(got, "c.go")
	if len(fs) != 2 {
		t.Fatalf("cards/c.go: want 2 findings, got %d: %+v", len(fs), fs)
	}
	if fs[0].Severity != Advisory {
		t.Errorf("first site (at the count of 1): severity = %v, want advisory", fs[0].Severity)
	}
	if fs[1].Severity != Blocking {
		t.Errorf("second site (past the count of 1): severity = %v, want blocking", fs[1].Severity)
	}
	if !strings.Contains(fs[1].Message, "above the hand-wiring backlog") {
		t.Errorf("escalated finding must name the backlog, got %q", fs[1].Message)
	}
}

// TestCheckHandWiring_PackageFunction: a function of an imported package is no
// widget signal, whatever the package is called here; a widget with the name of
// a package that is not imported still is one.
func TestCheckHandWiring_PackageFunction(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Consumer, map[string]string{
		"cards/c.go": "package cards\n" +
			"import (\n\t\"x/browser\"\n\tset \"x/appsettings\"\n)\n" +
			"func (c *C) wire(tree Tree) {\n" +
			"\tbrowser.SubscribeHistoryChanged(c.arrived)\n" +
			"\tset.SubscribeKeyChanged(c.key)\n" +
			"\tappsettings.SubscribeRowClicked(c.show)\n" +
			"}\n",
	})
	fs := findingsIn(CheckHandWiring(cfg), "c.go")
	if len(fs) != 1 || !strings.Contains(fs[0].Message, "SubscribeRowClicked") {
		t.Errorf("findings = %+v, want the widget's alone", fs)
	}
}

// TestCheckHandWiring_IgnoreDirective pins the escape hatch: a
// `// conformance:ignore hand-wiring` directive on the line above silences
// exactly that subscription site, for a subscription the wire model cannot
// express.
func TestCheckHandWiring_IgnoreDirective(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Consumer, map[string]string{
		"cards/c.go": "package cards\n" +
			"func (c *C) wire(tree Tree) {\n" +
			"\t// conformance:ignore hand-wiring -- non-widget event source\n" +
			"\ttree.SubscribeRowClicked(func(ev E) { c.show(ev) })\n" +
			"\ttree.SubscribeActivated(func(ev E) { c.show(ev) })\n" +
			"}\n",
	})

	got := CheckHandWiring(cfg)
	fs := findingsIn(got, "c.go")
	if len(fs) != 1 {
		t.Fatalf("cards/c.go: want exactly 1 finding (the unmarked site), got %d: %+v", len(fs), fs)
	}
	if !strings.Contains(fs[0].Message, "SubscribeActivated") {
		t.Errorf("remaining finding should be the unmarked SubscribeActivated site, got %q", fs[0].Message)
	}
}

func TestCheckDeadRecordScope_flagsFieldlessBinding(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Consumer, map[string]string{
		// The hollow scope preserved as a fixture: a scope with no Fields.
		"pages/hollow.glimmer.go": "package pages\n" +
			"var R = models.RecordBinding{Target: \"Container1\", Key: k}\n",
		// A scope that binds fields is live.
		"pages/live.glimmer.go": "package pages\n" +
			"var R = models.RecordBinding{Target: \"card\", Fields: []models.RecordFieldBinding{{Target: \"t\", Column: \"c\"}}}\n",
		// Descriptors only live in .glimmer.go; the model package's own uses
		// (tests, builders) are not scopes.
		"pages/other.go": "package pages\n" +
			"var R = models.RecordBinding{Target: \"x\"}\n",
	})

	got := CheckDeadRecordScope(cfg)

	if n := len(findingsIn(got, "hollow.glimmer.go")); n != 1 {
		t.Errorf("hollow scope: want 1 finding, got %d: %+v", n, findingsIn(got, "hollow.glimmer.go"))
	}
	if fs := findingsIn(got, "hollow.glimmer.go"); len(fs) == 1 && fs[0].Severity != Blocking {
		t.Errorf("dead-record-scope must be Blocking, got %v", fs[0].Severity)
	}
	for _, name := range []string{"live.glimmer.go", "other.go"} {
		if n := len(findingsIn(got, name)); n != 0 {
			t.Errorf("%s: want 0 findings, got %d: %+v", name, n, findingsIn(got, name))
		}
	}
}

// TestHandWiringBacklogShrinkOnly logs entries whose file now wires less so
// they get pruned; a rise is already a blocking finding from CheckHandWiring
// itself, so only the stale direction is checked here — except a listed file
// that no longer exists, which fails: a backlog entry for a deleted file
// excuses nothing and must go.
func TestHandWiringBacklogShrinkOnly(t *testing.T) {
	t.Parallel()
	// Reads the real trees and writes nothing; no theme, env or cwd.
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	garnishRoot := filepath.Dir(cwd)
	cfg := DefaultConfig(filepath.Join(garnishRoot, "..", "glimmer"), garnishRoot)
	counts := map[string]int{}
	for _, f := range byRule(CheckHandWiring(cfg), ruleHandWiring) {
		rel, err := filepath.Rel(garnishRoot, f.File)
		if err != nil {
			t.Fatal(err)
		}
		counts[filepath.ToSlash(rel)]++
	}
	for file, want := range handWiringBacklog {
		if n := counts[file]; n < want {
			if _, err := os.Stat(filepath.Join(garnishRoot, filepath.FromSlash(file))); os.IsNotExist(err) {
				t.Errorf("%s: listed in handWiringBacklog but the file no longer exists — remove the entry", file)
			} else {
				t.Errorf("%s: hand-wiring sites fell %d -> %d — lower the handWiringBacklog entry to %d", file, want, n, n)
			}
		}
	}
}
