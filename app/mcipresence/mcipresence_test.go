package mcipresence

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

type fakeExec struct {
	body string
	err  error
}

func (f fakeExec) Execute(_ context.Context, _ string, _ map[string]any) (json.RawMessage, error) {
	if f.err != nil {
		return nil, f.err
	}
	return json.RawMessage(f.body), nil
}

func TestAvailable(t *testing.T) {
	fresh := time.Now().UTC().Format(time.RFC3339Nano)
	stale := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339Nano)
	cases := []struct {
		name string
		exec fakeExec
		want bool
	}{
		{"connected and ready", fakeExec{body: `{"plugins":[{"connected":true,"status":"ready","lastSeenAt":"` + fresh + `"}]}`}, true},
		{"connected, empty status is ready on the wire", fakeExec{body: `{"plugins":[{"connected":true,"status":"","lastSeenAt":"` + fresh + `"}]}`}, true},
		{"disconnected but heartbeat fresh counts live", fakeExec{body: `{"plugins":[{"connected":false,"status":"ready","lastSeenAt":"` + fresh + `"}]}`}, true},
		{"disconnected and heartbeat stale", fakeExec{body: `{"plugins":[{"connected":false,"status":"ready","lastSeenAt":"` + stale + `"}]}`}, false},
		{"disconnected and no heartbeat", fakeExec{body: `{"plugins":[{"connected":false,"status":"ready","lastSeenAt":""}]}`}, false},
		{"connected but needs configuration", fakeExec{body: `{"plugins":[{"connected":true,"status":"needs-configuration","lastSeenAt":"` + fresh + `"}]}`}, false},
		{"fresh heartbeat but needs configuration", fakeExec{body: `{"plugins":[{"connected":false,"status":"needs-configuration","lastSeenAt":"` + fresh + `"}]}`}, false},
		{"never registered", fakeExec{body: `{"plugins":[]}`}, false},
	}
	for _, c := range cases {
		if got := Available(context.Background(), c.exec); got != c.want {
			t.Errorf("%s: Available = %v, want %v", c.name, got, c.want)
		}
	}
}
