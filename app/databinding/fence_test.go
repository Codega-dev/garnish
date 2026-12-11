package databinding

import (
	"strings"
	"testing"
)

// The case that motivates AsFence: a structured column coerced with AsString
// reaches the widget as Go's map syntax, which is neither a document nor the
// data. The fence body has to be the value, in a form something can parse.
func TestAsFence_StructuredValueBecomesJSONNotGoMapSyntax(t *testing.T) {
	got := AsFence("bug-shot", map[string]any{"rule": "clipping", "path": "pages/wiki.glimmer.go"})
	if strings.Contains(got, "map[") {
		t.Fatalf("the fence body is Go's %%v rendering, not data:\n%s", got)
	}
	for _, want := range []string{"```bug-shot", `"rule": "clipping"`, "```"} {
		if !strings.Contains(got, want) {
			t.Errorf("fence is missing %q:\n%s", want, got)
		}
	}
}

// Text that is already a document passes through — a fence is a wrapper, not a
// re-encoding, so a markdown or source column stays readable.
func TestAsFence_StringPassesThroughUnquoted(t *testing.T) {
	got := AsFence("sql", "select 1\n")
	if got != "```sql\nselect 1\n```\n" {
		t.Errorf("got %q", got)
	}
}

// A body containing a fence delimiter would close the block early and spill its
// remainder into the document as prose.
func TestAsFence_LongerDelimiterWhenTheBodyContainsOne(t *testing.T) {
	got := AsFence("md", "before\n```\ninner\n```\nafter")
	if !strings.HasPrefix(got, "````md\n") || !strings.HasSuffix(got, "\n````\n") {
		t.Errorf("the delimiter was not lengthened past the body's own:\n%s", got)
	}
}

// No value means no fence: a row with nothing to show must render no embed
// rather than an empty panel.
func TestAsFence_EmptyValueYieldsNoFence(t *testing.T) {
	for name, v := range map[string]any{
		"nil":          nil,
		"empty string": "",
		"empty object": map[string]any{},
		"empty list":   []any{},
	} {
		if got := AsFence("bug-shot", v); got != "" {
			t.Errorf("%s produced a fence: %q", name, got)
		}
	}
	if got := AsFence("", map[string]any{"a": 1}); got != "" {
		t.Errorf("an unnamed fence kind produced %q", got)
	}
}
