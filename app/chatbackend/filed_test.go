package chatbackend

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/llmchat"
)

func TestFiledIDsCreateOnly(t *testing.T) {
	got := FiledIDs(`{"data":{"createTasks":[{"id":"tk-a"},{"id":"tk-b"}],"createPlans":{"id":"tk-a"},"updateTasks":{"id":"tk-no"},"createComments":{"nope":true}}}`)
	if strings.Join(got, ",") != "tk-a,tk-b" {
		t.Errorf("FiledIDs = %q, want tk-a,tk-b", got)
	}
	if got := FiledIDs(`{"data":{"updateTasks":{"id":"tk-no"}}}`); len(got) != 0 {
		t.Errorf("update-only FiledIDs = %q, want empty", got)
	}
	if got := FiledIDs(`not json`); len(got) != 0 {
		t.Errorf("non-JSON FiledIDs = %q, want empty", got)
	}
}

type filedStub struct{ res llmchat.ToolResult }

func (s filedStub) Tools(context.Context) ([]llmchat.Tool, error) { return nil, nil }
func (s filedStub) Call(context.Context, string, json.RawMessage) (llmchat.ToolResult, error) {
	res := s.res
	res.Meta = map[string]string{}
	for k, v := range s.res.Meta {
		res.Meta[k] = v
	}
	return res, nil
}

func TestFiledToolsFiltersMutateOnly(t *testing.T) {
	src := FiledTools(filedStub{res: llmchat.ToolResult{
		Text: `{"data":{"createTasks":{"id":"tk-a"},"updateTasks":{"id":"tk-no"}}}`,
		Meta: map[string]string{"filed": "tk-a,tk-no"},
	}})
	res, err := src.Call(context.Background(), "mutate", nil)
	if err != nil || res.Meta["filed"] != "tk-a" {
		t.Fatalf("mutate Call = %q, %v; want filed tk-a", res.Meta["filed"], err)
	}
	// Non-mutate calls pass through untouched.
	res, _ = src.Call(context.Background(), "search", nil)
	if res.Meta["filed"] != "tk-a,tk-no" {
		t.Fatalf("search Call filed = %q, want untouched tk-a,tk-no", res.Meta["filed"])
	}
}

func TestNormalizeFiledReDerivesMutateRows(t *testing.T) {
	rows := []inputs.ChatMessage{
		{Role: inputs.ChatRoleTool, Text: "mutate", Detail: `{"data":{"createTasks":{"id":"tk-a"},"updateTasks":{"id":"tk-no"}}}`,
			Meta: map[string]string{"status": "done", "filed": "tk-a,tk-no"}},
		{Role: inputs.ChatRoleTool, Text: "search", Detail: "hits",
			Meta: map[string]string{"filed": "keep"}},
	}
	out := NormalizeFiled(rows)
	if out[0].Meta["filed"] != "tk-a" || out[0].Meta["status"] != "done" {
		t.Errorf("mutate row Meta = %v, want filed tk-a, status kept", out[0].Meta)
	}
	if out[1].Meta["filed"] != "keep" {
		t.Errorf("non-mutate row Meta = %v, want untouched", out[1].Meta)
	}
	if rows[0].Meta["filed"] != "tk-a,tk-no" {
		t.Errorf("input row mutated: %v", rows[0].Meta)
	}
}
