package goread

import (
	"reflect"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
)

// commentedSource anchors one comment group to each interesting owner: a
// constructor, a setter, and an AddChild edge. The // Wires section the
// source carries is the emitter's own and must never be stored.
const commentedSource = `package probe

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

func (probe *Probe) Build() {
	probe.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	// above the constructor
	tv := inputs.NewTabView("tv")
	t1 := inputs.NewContainer("t1")
	// above the edge
	tv.AddTab("Inbox", t1)
	probe.AddChild(tv)
	btn := inputs.NewButton("my-btn", "x")
	// above the setter
	btn.SetTooltip("tip")
	probe.AddChild(btn)

	// Wires
	btn.SubscribeClicked(func() { probe.Do("x") })
}
`

// findNode returns the node with id in doc, or nil.
func findNode(doc *models.Document, id string) *models.NodeJSON {
	return doc.FindByID(id)
}

// buildCommentsOf returns the stored comment lines of the node with id.
func buildCommentsOf(t *testing.T, doc *models.Document, id string) []string {
	t.Helper()
	n := findNode(doc, id)
	if n == nil {
		t.Fatalf("no node %q in %+v", id, doc.Root)
	}
	raw, ok := n.Props[models.BuildCommentsKey]
	if !ok {
		return nil
	}
	lines, ok := raw.([]interface{})
	if !ok {
		t.Fatalf("node %q buildComments has shape %T, want []interface{}", id, raw)
	}
	var out []string
	for _, l := range lines {
		s, ok := l.(string)
		if !ok {
			t.Fatalf("node %q buildComments entry has shape %T, want string", id, l)
		}
		out = append(out, s)
	}
	return out
}

// TestBuildCommentsAreAnchoredToTheirWidget pins the anchoring rule: a comment
// group is stored on the widget its next statement is about — the constructor
// it precedes, the widget a setter runs on, the child an edge adds.
func TestBuildCommentsAreAnchoredToTheirWidget(t *testing.T) {
	doc, err := ParseSource("probe.glimmer.go", []byte(commentedSource), catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	if got := buildCommentsOf(t, doc, "tv"); !reflect.DeepEqual(got, []string{"// above the constructor"}) {
		t.Errorf("tv comments = %q, want the constructor group", got)
	}
	if got := buildCommentsOf(t, doc, "t1"); !reflect.DeepEqual(got, []string{"// above the edge"}) {
		t.Errorf("t1 comments = %q, want the edge group", got)
	}
	if got := buildCommentsOf(t, doc, "my-btn"); !reflect.DeepEqual(got, []string{"// above the setter"}) {
		t.Errorf("my-btn comments = %q, want the setter group", got)
	}
}

// TestEmitterCommentsAreNeverStored pins the exclusion: the // Wires section
// gowrite regenerates on every save is not authored text, so the reader never
// stores it on any node. (// Data is excluded by the same filter.)
func TestEmitterCommentsAreNeverStored(t *testing.T) {
	doc, err := ParseSource("probe.glimmer.go", []byte(commentedSource), catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	var walk func(n *models.NodeJSON)
	walk = func(n *models.NodeJSON) {
		if raw, ok := n.Props[models.BuildCommentsKey]; ok {
			for _, l := range raw.([]interface{}) {
				if s, _ := l.(string); s == "// Wires" || s == "// Data" {
					t.Errorf("node %q stores the emitter's own %q", n.ID, s)
				}
			}
		}
		for i := range n.Children {
			walk(&n.Children[i])
		}
	}
	walk(&doc.Root)
}

// TestTrailingCommentAttachesToRoot pins the fallback: a comment group with
// no following statement attaches to the root, whose comments the writer
// emits before its first line.
func TestTrailingCommentAttachesToRoot(t *testing.T) {
	src := `package probe

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

func (probe *Probe) Build() {
	probe.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	tv := inputs.NewTabView("tv")
	probe.AddChild(tv)
	// trailing note
}
`
	doc, err := ParseSource("probe.glimmer.go", []byte(src), catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	if got := buildCommentsOf(t, doc, doc.Root.ID); !reflect.DeepEqual(got, []string{"// trailing note"}) {
		t.Errorf("root comments = %q, want the trailing group", got)
	}
	if got := buildCommentsOf(t, doc, "tv"); len(got) != 0 {
		t.Errorf("tv comments = %q, want none", got)
	}
}
