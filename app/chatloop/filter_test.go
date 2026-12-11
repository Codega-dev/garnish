package chatloop

import (
	"context"
	"strings"
	"testing"
)

func toolNames(tools []Tool) string {
	names := make([]string, 0, len(tools))
	for _, t := range tools {
		names = append(names, t.Name)
	}
	return strings.Join(names, ",")
}

func onlyFixture() *fakeTools {
	return &fakeTools{tools: []Tool{
		{Name: "search_find"}, {Name: "search_read"}, {Name: "query"},
		{Name: "mutate"}, {Name: "mci_code_read"}, {Name: "mci_code_grep"},
		{Name: "mci_go_test"},
	}}
}

// Exact names and trailing-star prefixes both match; nothing else does.
func TestOnlyPatterns(t *testing.T) {
	src := onlyFixture()
	if got := toolNames(Only(src, "query").Tools(context.Background())); got != "query" {
		t.Fatalf("exact = %q", got)
	}
	if got := toolNames(Only(src, "search_*", "mci_code_*").Tools(context.Background())); got != "search_find,search_read,mci_code_read,mci_code_grep" {
		t.Fatalf("prefix = %q", got)
	}
	// A pattern without a star is never a prefix.
	if got := toolNames(Only(src, "search").Tools(context.Background())); got != "" {
		t.Fatalf("bare prefix matched %q", got)
	}
	if got := Only(src).Tools(context.Background()); len(got) != 0 {
		t.Fatalf("no patterns = %v, want no tools", toolNames(got))
	}
}

// A call to a name the patterns hide is an error result and never
// reaches the wrapped source; a visible name passes through.
func TestOnlyCallHidden(t *testing.T) {
	src := onlyFixture()
	only := Only(src, "search_*")
	text, isErr, err := only.Call(context.Background(), "mutate", nil)
	if err != nil || !isErr || !strings.Contains(text, "it is not in this session's tool list") {
		t.Fatalf("hidden call = %q, %v, %v", text, isErr, err)
	}
	if len(src.calls) != 0 {
		t.Fatalf("hidden call reached the source: %v", src.calls)
	}
	if _, isErr, err := only.Call(context.Background(), "search_find", nil); err != nil || isErr {
		t.Fatalf("visible call = %v, %v", isErr, err)
	}
	if len(src.calls) != 1 || src.calls[0] != "search_find" {
		t.Fatalf("source calls = %v", src.calls)
	}
	if _, isErr, _ := Only(src).Call(context.Background(), "search_find", nil); !isErr {
		t.Fatal("no patterns let a call through")
	}
}
