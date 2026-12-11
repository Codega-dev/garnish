package workflowgraph

import (
	"reflect"
	"testing"
)

func TestDisplayKindTerminalStatesReadHuman(t *testing.T) {
	for _, st := range []State{
		{ID: "a", Name: "implemented", Category: "done", Kind: "plugin"},
		{ID: "b", Name: "dismissed", Category: "done", Kind: "plugin"},
		{ID: "c", Name: "withdrawn", Category: "dropped", Kind: "plugin"},
		{ID: "d", Name: "auto_resolved", Category: "Done", Kind: "computer"},
	} {
		if got := DisplayKind(st); got != "human" {
			t.Errorf("DisplayKind(%q/%q) = %q, want human", st.Name, st.Kind, got)
		}
	}
}

func TestDisplayKindInitialReadsHuman(t *testing.T) {
	st := State{ID: "s1", Name: "detected", Category: "open", Kind: "initial"}
	if got := DisplayKind(st); got != "human" {
		t.Errorf("DisplayKind(detected/initial) = %q, want human", got)
	}
}

func TestDisplayKindLeavesFlowsAlone(t *testing.T) {
	for _, st := range []State{
		{ID: "a", Name: "confirmed", Category: "in_progress", Kind: "human"},
		{ID: "b", Name: "fix_proposed", Category: "open", Kind: "plugin"},
	} {
		if got := DisplayKind(st); got != st.Kind {
			t.Errorf("DisplayKind(%q) = %q, want stored %q", st.Name, got, st.Kind)
		}
	}
}

func TestDisplayCategoryProgressPair(t *testing.T) {
	for _, name := range []string{"applied", "fix_proposed"} {
		st := State{ID: "x", Name: name, Category: "open", Kind: "plugin"}
		if got := DisplayCategory(st); got != "in_progress" {
			t.Errorf("DisplayCategory(%q) = %q, want in_progress", name, got)
		}
	}
	st := State{ID: "y", Name: "confirmed", Category: "in_progress", Kind: "human"}
	if got := DisplayCategory(st); got != "in_progress" {
		t.Errorf("DisplayCategory(confirmed) = %q, want stored in_progress", got)
	}
}

func TestIsComputerTurn(t *testing.T) {
	for _, turn := range []string{"computer", "Computer", " computer "} {
		if !IsComputerTurn(turn) {
			t.Errorf("IsComputerTurn(%q) = false, want true", turn)
		}
	}
	for _, turn := range []string{"human", "plugin", "initial", ""} {
		if IsComputerTurn(turn) {
			t.Errorf("IsComputerTurn(%q) = true, want false", turn)
		}
	}
}

func TestLegacyStateKindMirrorsTurn(t *testing.T) {
	for turn, want := range map[string]string{"computer": "plugin", "human": "human", "": ""} {
		if got := legacyStateKind(turn); got != want {
			t.Errorf("legacyStateKind(%q) = %q, want %q", turn, got, want)
		}
	}
}

func TestIsComputerKind(t *testing.T) {
	for _, kind := range []string{"plugin", "computer", "Plugin", "COMPUTER", " plugin "} {
		if !IsComputerKind(kind) {
			t.Errorf("IsComputerKind(%q) = false, want true", kind)
		}
	}
	for _, kind := range []string{"human", "initial", "", "manual"} {
		if IsComputerKind(kind) {
			t.Errorf("IsComputerKind(%q) = true, want false", kind)
		}
	}
}

func TestTrioWordsListsOnlyTheMissing(t *testing.T) {
	if got := TrioWords(nil); !reflect.DeepEqual(got, []string{"success", "failure", "crash"}) {
		t.Errorf("TrioWords(nil) = %v, want the full trio", got)
	}
	if got := TrioWords([]string{"success", "found"}); !reflect.DeepEqual(got, []string{"failure", "crash"}) {
		t.Errorf("TrioWords = %v, want failure/crash", got)
	}
	if got := TrioWords([]string{"Success", "FAILURE", "Crash"}); len(got) != 0 {
		t.Errorf("TrioWords(case variants) = %v, want empty", got)
	}
}

func TestDisplayGraphCopiesWithoutTouchingStorage(t *testing.T) {
	g := Graph{Kind: "bugs", States: map[string]State{
		"s1": {ID: "s1", Name: "detected", Category: "open", Kind: "initial"},
		"s2": {ID: "s2", Name: "implemented", Category: "done", Kind: "plugin", Handler: "mci.bugs.fix",
			Outcomes: map[string]string{"success": "s2"}},
	}, Edges: []Transition{{ID: "t1", From: "detected", To: "implemented"}}}
	got := DisplayGraph(g)
	if got.States["s1"].Kind != "human" || got.States["s2"].Kind != "human" {
		t.Errorf("normalized kinds = %q/%q, want human/human",
			got.States["s1"].Kind, got.States["s2"].Kind)
	}
	if got.States["s1"].Category != "open" || len(got.Edges) != 1 {
		t.Errorf("DisplayGraph must only rewrite kind/category: %+v", got)
	}
	if g.States["s1"].Kind != "initial" || g.States["s2"].Kind != "plugin" {
		t.Errorf("DisplayGraph mutated storage: %+v", g.States)
	}
	if !reflect.DeepEqual(got.States["s2"].Outcomes, map[string]string{"success": "s2"}) {
		t.Errorf("outcomes must pass through: %+v", got.States["s2"].Outcomes)
	}
}
