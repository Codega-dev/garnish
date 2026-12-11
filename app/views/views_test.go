package views

import (
	"context"
	"encoding/json"
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/action"
	"github.com/ricochet2200/glimmer/core"
)

func scopeChain() (root, leaf core.Widget) {
	root = core.NewBaseWidget("root")
	leaf = core.NewBaseWidget("leaf")
	root.AddChild(leaf)
	return root, leaf
}

func TestScope_UnknownIsNoop(t *testing.T) {
	var s *Scope
	if _, err := s.Fire(nil, "anything", nil); err == nil {
		t.Fatal("nil scope Fire should report unresolved")
	}
	root, leaf := scopeChain()
	s = NewScope(action.New(), root)
	if _, err := s.Fire(leaf, "missing", nil); err == nil {
		t.Fatal("unknown command should report unresolved, not run")
	}
	s.Bind("", func([]any) { t.Error("empty id must not bind") })
	s.Bind("x", nil)
	if _, err := s.Fire(leaf, "x", nil); err == nil {
		t.Fatal("nil handler must not run")
	}
}

func TestScope_BoundCommandRunsWithPositionalArgs(t *testing.T) {
	root, leaf := scopeChain()
	s := NewScope(action.New(), root)
	var got [][]any
	// No declaration needed: Bind declares the bare id itself.
	s.Bind("greet", func(args []any) { got = append(got, args) })
	if _, err := s.Fire(leaf, "greet", []any{"a", "b"}); err != nil {
		t.Fatalf("Fire greet: %v", err)
	}
	if len(got) != 1 || len(got[0]) != 2 || got[0][0] != "a" || got[0][1] != "b" {
		t.Fatalf("calls = %v, want one greet(a b) in order", got)
	}
}

func TestScope_HandlersBeatFallback(t *testing.T) {
	root, leaf := scopeChain()
	s := NewScope(action.New(), root)
	var got []string
	s.Fallback(func(_ context.Context, id string, _ action.Args) (action.Result, bool, error) {
		got = append(got, "fallback:"+id)
		return action.Result{}, true, nil
	})
	s.Bind("save", func([]any) { got = append(got, "exact") })
	if _, err := s.Fire(leaf, "save", nil); err != nil {
		t.Fatalf("Fire save: %v", err)
	}
	if _, err := s.Fire(leaf, "other", nil); err != nil {
		t.Fatalf("Fire other: %v", err)
	}
	if len(got) != 2 || got[0] != "exact" || got[1] != "fallback:other" {
		t.Fatalf("calls = %v, want [exact fallback:other]", got)
	}
}

func TestScope_CloseRemovesHandlers(t *testing.T) {
	reg := action.New()
	root, leaf := scopeChain()
	s := NewScope(reg, root)
	ran := false
	s.Bind("save", func([]any) { ran = true })
	if _, err := s.Fire(leaf, "save", nil); err != nil || !ran {
		t.Fatalf("premise: bound command runs (ran=%v err=%v)", ran, err)
	}
	s.Close()
	s.Close() // idempotent
	if _, ok := reg.Resolve(leaf, "save"); ok {
		t.Fatal("Close left the handler resolving")
	}
	if _, err := s.Fire(leaf, "save", nil); err == nil {
		t.Fatal("Fire after Close should report unresolved")
	}
}

func TestPrefixIDs_IsPure(t *testing.T) {
	doc := &Doc{
		Root: models.NodeJSON{Type: "Container", ID: "root", Children: []models.NodeJSON{
			{Type: "Tree", ID: "Tree1"},
		}},
		Datasets: []DocDataset{{Name: "d", Target: "Tree1", Table: "tickets"}},
		Records:  []DocRecord{{Target: "root", Table: "tickets", Fields: []DocField{{Target: "Tree1", Column: "title"}}}},
		Wires:    []DocWire{{SenderID: "Tree1", Signal: "RowClicked", Command: "selectTicket"}},
	}
	out := PrefixIDs(doc, "mci/")
	if doc.Root.Children[0].ID != "Tree1" {
		t.Fatal("PrefixIDs mutated its input")
	}
	if out.Root.Children[0].ID != "mci/Tree1" || out.Datasets[0].Target != "mci/Tree1" ||
		out.Records[0].Fields[0].Target != "mci/Tree1" || out.Wires[0].SenderID != "mci/Tree1" {
		t.Fatalf("prefixed doc = %+v, want mci/ ids throughout", out)
	}
	if PrefixIDs(nil, "x/") != nil {
		t.Fatal("PrefixIDs(nil) should be nil")
	}
}

func TestDoc_IsJSONSafe(t *testing.T) {
	doc := &Doc{
		Root:     models.NodeJSON{Type: "Container", ID: "r", Props: map[string]any{"x": "y"}},
		Datasets: []DocDataset{{Name: "d", Target: "t", Table: "tickets", Columns: []string{"title"}}},
		Records:  []DocRecord{{Target: "r", Table: "tickets", Fields: []DocField{{Target: "t", Column: "title"}}}},
		Wires:    []DocWire{{SenderID: "b", Signal: "Clicked", Command: "refresh", Args: []DocArg{{Value: "1"}, {FromKey: true}}}},
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("Doc must marshal to JSON: %v", err)
	}
	var back Doc
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatalf("Doc must round-trip JSON: %v", err)
	}
	if back.Datasets[0].Table != "tickets" || back.Wires[0].Args[1].FromKey != true {
		t.Fatalf("round-trip lost data: %+v", back)
	}
}

func TestScope_ExactBeatsFallback(t *testing.T) {
	root, leaf := scopeChain()
	s := NewScope(action.New(), root)
	var got []string
	s.Fallback(func(_ context.Context, id string, _ action.Args) (action.Result, bool, error) {
		got = append(got, "fallback:"+id)
		return action.Result{}, true, nil
	})
	s.Bind("save", func([]any) { got = append(got, "exact") })
	if _, err := s.Fire(leaf, "save", nil); err != nil {
		t.Fatalf("Fire save: %v", err)
	}
	if _, err := s.Fire(leaf, "other", nil); err != nil {
		t.Fatalf("Fire other: %v", err)
	}
	if len(got) != 2 || got[0] != "exact" || got[1] != "fallback:other" {
		t.Fatalf("calls = %v, want [exact fallback:other]", got)
	}
}

func liveTestDoc() *Doc {
	return &Doc{
		Root: models.NodeJSON{Type: "Container", ID: "root", Children: []models.NodeJSON{
			{Type: "Label", ID: "t"},
			{Type: "LiveWidget", ID: "preview", Props: map[string]any{"ComponentFrom": "component"}},
			{Type: "Container", ID: "sub", Children: []models.NodeJSON{
				{Type: "LiveWidget", ID: "other"},
				{Type: "LiveWidget", ID: "again", Props: map[string]any{"ComponentFrom": "component"}},
			}},
		}},
	}
}

// A fetching scope must carry every column its live widgets read: without
// the component column in the projection the host stages nothing with no
// error anywhere — the same silent failure typed columns were added to
// end. The default column applies when the node names none; nodes outside
// the scope never leak in.
func TestLiveWidgetColumns_ScopeProjection(t *testing.T) {
	got := LiveWidgetColumns(liveTestDoc(), "root")
	if len(got) != 1 || got[0] != "component" {
		t.Errorf("root columns = %v, want [component] (default, deduplicated)", got)
	}
	got = LiveWidgetColumns(liveTestDoc(), "sub")
	if len(got) != 1 || got[0] != "component" {
		t.Errorf("sub columns = %v, want [component]", got)
	}
	if got := LiveWidgetColumns(liveTestDoc(), "missing"); len(got) != 0 {
		t.Errorf("missing scope columns = %v, want none", got)
	}
	if got := LiveWidgetColumns(nil, "root"); len(got) != 0 {
		t.Errorf("nil doc columns = %v, want none", got)
	}
	doc := liveTestDoc()
	doc.Root.Children[1].Props = map[string]any{"ComponentFrom": "widgetRef"}
	got = LiveWidgetColumns(doc, "root")
	if len(got) != 2 || got[0] != "widgetRef" || got[1] != "component" {
		t.Errorf("root columns = %v, want [widgetRef component] in document order", got)
	}
}
