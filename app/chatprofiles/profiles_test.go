package chatprofiles

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/llmchat"
)

// listSource is a fixed tool list; it records nothing.
type listSource []string

func (s listSource) Tools(context.Context) ([]llmchat.Tool, error) {
	out := make([]llmchat.Tool, 0, len(s))
	for _, n := range s {
		out = append(out, llmchat.Tool{Name: n})
	}
	return out, nil
}

func (s listSource) Call(context.Context, string, json.RawMessage) (llmchat.ToolResult, error) {
	return llmchat.ToolResult{Text: "ok"}, nil
}

// omniFixture stands in for omni's /mcp: tools a profile keeps and
// tools it must drop.
var omniFixture = listSource{
	"search_find", "search_read", "schema_get", "schema_guide", "schema_apply",
	"query", "mutate", "mci_code_read", "mci_code_grep", "mci_go_test",
	"mci_apply_fix", "mci_program_file", "mci_design_file_ticket", "mci_context_get",
}

// actionFixture stands in for the application's actions.
var actionFixture = listSource{"view_open", "file_save"}

func names(src llmchat.ToolSource) map[string]bool {
	out := map[string]bool{}
	tools, err := src.Tools(context.Background())
	if err != nil {
		return out
	}
	for _, t := range tools {
		out[t.Name] = true
	}
	return out
}

func TestGetEmptyIsAssistant(t *testing.T) {
	empty, ok1 := Get("")
	named, ok2 := Get("assistant")
	if !ok1 || !ok2 || !reflect.DeepEqual(empty, named) {
		t.Fatalf("Get(\"\") = %+v %v, Get(assistant) = %+v %v", empty, ok1, named, ok2)
	}
	if named.Tier != "" || named.System != "" || named.ToolPatterns != nil || !named.Actions || named.MaxSteps != 0 || named.Label != "Assistant" {
		t.Fatalf("assistant = %+v, want today's behaviour", named)
	}
	if _, ok := Get("nope"); ok {
		t.Fatal("unknown name reported true")
	}
}

func TestAllInOrder(t *testing.T) {
	var got []string
	for _, p := range All() {
		got = append(got, p.Name+"="+p.Label+"/"+p.Tier)
	}
	want := "assistant=Assistant/,planning=Planning/strong,design-intake=Design intake/strong,wiki=Wiki/"
	if strings.Join(got, ",") != want {
		t.Fatalf("All = %v, want %s", got, want)
	}
	planning, _ := Get("planning")
	intake, _ := Get("design-intake")
	if !planning.Actions || planning.MaxSteps != 40 || !strings.HasPrefix(planning.System, "You are helping the person design a change") {
		t.Fatalf("planning = %+v", planning)
	}
	if intake.Actions || intake.MaxSteps != 20 || !strings.HasPrefix(intake.System, "You are helping the person describe a new UI design") {
		t.Fatalf("design-intake = %+v", intake)
	}
}

// Get and All hand out copies: editing one never reaches the table.
func TestCopies(t *testing.T) {
	p, _ := Get("planning")
	want := append([]string(nil), p.ToolPatterns...)
	p.ToolPatterns[0] = "mutate"
	p.ToolPatterns = append(p.ToolPatterns, "schema_apply")
	all := All()
	all[1].ToolPatterns[1] = "mci_go_test"
	all[1].Tier = ""
	again, _ := Get("planning")
	if !reflect.DeepEqual(again.ToolPatterns, want) || again.Tier != "strong" {
		t.Fatalf("table changed: %+v", again)
	}
}

func TestPlanningTools(t *testing.T) {
	p, _ := Get("planning")
	got := names(p.Tools(omniFixture, actionFixture))
	for _, keep := range []string{"mci_code_read", "mci_program_file", "search_find", "query", "view_open", "file_save"} {
		if !got[keep] {
			t.Errorf("planning dropped %s", keep)
		}
	}
	for _, drop := range []string{"mutate", "schema_apply", "mci_apply_fix", "mci_go_test"} {
		if got[drop] {
			t.Errorf("planning kept %s", drop)
		}
	}
}

func TestDesignIntakeTools(t *testing.T) {
	p, _ := Get("design-intake")
	got := names(p.Tools(omniFixture, actionFixture))
	for _, keep := range []string{"mutate", "mci_design_file_ticket", "search_read"} {
		if !got[keep] {
			t.Errorf("design-intake dropped %s", keep)
		}
	}
	for _, drop := range []string{"view_open", "file_save", "mci_code_read", "schema_apply"} {
		if got[drop] {
			t.Errorf("design-intake kept %s", drop)
		}
	}
}

func TestAssistantTools(t *testing.T) {
	p, _ := Get("")
	got := names(p.Tools(omniFixture, actionFixture))
	if len(got) != len(omniFixture)+len(actionFixture) {
		t.Fatalf("assistant tools = %d, want %d", len(got), len(omniFixture)+len(actionFixture))
	}
	for _, n := range append(append([]string{}, omniFixture...), actionFixture...) {
		if !got[n] {
			t.Errorf("assistant dropped %s", n)
		}
	}
}

func TestWikiProfileTools(t *testing.T) {
	wikiOmni := listSource{"wiki_search", "wiki_find_pages", "wiki_get_page", "search_find", "mutate", "query"}
	p, ok := Get(Wiki)
	if !ok {
		t.Fatal("wiki profile missing")
	}
	got := names(p.Tools(wikiOmni, actionFixture))
	want := map[string]bool{"wiki_search": true, "wiki_find_pages": true, "wiki_get_page": true}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("wiki tools = %v, want exactly %v", got, want)
	}
	if !strings.HasPrefix(p.System, "You answer questions about this organisation's wiki.") {
		t.Fatalf("wiki system = %q", p.System)
	}
}
