package chatloop

import (
	"strings"
	"testing"
)

func TestFiledIDs(t *testing.T) {
	cases := []struct {
		name, tool, result, want string
	}{
		{"one create", "mutate", `{"data":{"createTasks":{"id":"t1"}}}`, "t1"},
		{"indented, as omni returns it", "mutate", "{\n  \"data\": {\n    \"createBugs\": {\n      \"id\": \"b1\"\n    }\n  }\n}", "b1"},
		{"two creates and a list, in order", "mutate",
			`{"data":{"createTasks":[{"id":"t1"},{"id":"t2"}],"createBugs":{"id":"b1"},"again":{"id":"x"},"createDevs":[{"id":"t2"}]}}`,
			"t1,t2,b1"},
		{"declined", "mutate", "The person declined this tool call.", ""},
		{"error text", "mutate", `tool "mutate" failed: boom`, ""},
		{"graphql errors", "mutate", `{"data":null,"errors":[{"message":"no"}]}`, ""},
		{"truncated", "mutate", "{\n  \"data\": {\n    \"createTasks\": {\n      \"id\": \"t1\"\n[truncated 2048 bytes]", ""},
		{"update", "mutate", `{"data":{"updateTasks":{"id":"t1"}}}`, ""},
		{"create with no id", "mutate", `{"data":{"createTasks":{"title":"x"}}}`, ""},
		{"not mutate", "query", `{"data":{"createTasks":{"id":"t1"}}}`, ""},
	}
	for _, c := range cases {
		if got := strings.Join(filedIDs(c.tool, c.result), ","); got != c.want {
			t.Errorf("%s: filedIDs = %q, want %q", c.name, got, c.want)
		}
	}
}
