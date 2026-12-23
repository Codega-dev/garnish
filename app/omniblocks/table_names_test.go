package omniblocks

import (
	"context"
	"encoding/json"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/ricochet2200/glimmer/inputs"
)

type countingExec struct {
	calls atomic.Int32
}

func (c *countingExec) Execute(context.Context, string, map[string]any) (json.RawMessage, error) {
	c.calls.Add(1)
	return json.RawMessage(`{"read":true,"write":false}`), nil
}

func TestTableBlockRejectsBadNames(t *testing.T) {
	cases := []struct {
		name      string
		body      string
		wantParam string
		wantName  string
		wantJSON  bool
	}{
		{
			name:      "table",
			body:      "query: table\ntable: users) { id } secrets: users\ncolumns: [email]",
			wantParam: "table",
			wantName:  "users) { id } secrets: users",
		},
		{
			name:      "column",
			body:      "query: table\ntable: users\ncolumns: [email, bad-field]",
			wantParam: "columns",
			wantName:  "bad-field",
		},
		{
			name:      "dotted column",
			body:      "query: table\ntable: users\ncolumns: [email, rel.bad-name]",
			wantParam: "columns",
			wantName:  "bad-name",
		},
		{
			name:      "filter key",
			body:      "query: table\ntable: users\ncolumns: [email]\nfilter: {\"bad-key\": {\"_eq\": \"x\"}}",
			wantParam: "filter",
			wantName:  "bad-key",
		},
		{
			name:      "nested filter key",
			body:      "query: table\ntable: users\ncolumns: [email]\nfilter: {\"_and\": [{\"bad key\": 1}]}",
			wantParam: "filter",
			wantName:  "bad key",
		},
		{
			name:      "hierarchy",
			body:      "query: table\ntable: users\ncolumns: [email]\nhierarchy: parent-id",
			wantParam: "hierarchy",
			wantName:  "parent-id",
		},
		{
			name:      "insertDefaults key",
			body:      "query: table\ntable: users\ncolumns: [email]\ninsertDefaults: {\"bad-key\": \"x\"}",
			wantParam: "insertDefaults",
			wantName:  "bad-key",
		},
		{
			name:      "filter JSON",
			body:      "query: table\ntable: users\ncolumns: [email]\nfilter: not-json",
			wantParam: "filter",
			wantJSON:  true,
		},
		{
			name:      "insertDefaults JSON",
			body:      "query: table\ntable: users\ncolumns: [email]\ninsertDefaults: not-json",
			wantParam: "insertDefaults",
			wantJSON:  true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			exec := &countingExec{}
			fe := build(tc.body, nil, testDeps("http://127.0.0.1:0", exec))
			e, ok := fe.(*tableEmbed)
			if !ok {
				t.Fatalf("build: got %T, want *tableEmbed placeholder", fe)
			}
			if e.configured() {
				t.Fatal("block with an invalid parameter reported itself configured")
			}
			if e.tree != nil {
				t.Fatal("block with an invalid parameter built a table tree")
			}
			lbl, ok := e.root.content.(*inputs.Label)
			if !ok {
				t.Fatalf("placeholder content = %T, want *inputs.Label", e.root.content)
			}
			msg := lbl.Text
			if !strings.Contains(msg, tc.wantParam) {
				t.Errorf("error %q does not name parameter %q", msg, tc.wantParam)
			}
			if tc.wantJSON {
				if !strings.Contains(msg, "JSON") {
					t.Errorf("error %q does not report invalid JSON", msg)
				}
			} else if !strings.Contains(msg, tc.wantName) {
				t.Errorf("error %q does not name offending value %q", msg, tc.wantName)
			}
			if got := exec.calls.Load(); got != 0 {
				t.Fatalf("fake executor received %d request(s), want 0", got)
			}
		})
	}
}
