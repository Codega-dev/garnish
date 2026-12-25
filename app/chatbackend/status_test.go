package chatbackend

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

type fakeStatusExec struct {
	body string
	err  error
}

func (f fakeStatusExec) Execute(_ context.Context, _ string, _ map[string]any) (json.RawMessage, error) {
	if f.err != nil {
		return nil, f.err
	}
	return json.RawMessage(f.body), nil
}

func TestFetchPluginStatus(t *testing.T) {
	const msg = "CHAT_API_KEY is not set; put it in the plugin's secrets file, not the ini"
	cases := []struct {
		name    string
		exec    fakeStatusExec
		want    PluginStatus
		wantErr bool
		ready   bool
	}{
		{"ready", fakeStatusExec{body: `{"plugins":[{"connected":true,"status":"ready","statusMessage":""}]}`},
			PluginStatus{Registered: true, Connected: true, Status: "ready"}, false, true},
		{"needs-schema with message", fakeStatusExec{body: `{"plugins":[{"connected":true,"status":"needs-schema","statusMessage":"` + msg + `"}]}`},
			PluginStatus{Registered: true, Connected: true, Status: "needs-schema", StatusMessage: msg}, false, false},
		{"disconnected ready", fakeStatusExec{body: `{"plugins":[{"connected":false,"status":"","statusMessage":""}]}`},
			PluginStatus{Registered: true}, false, true},
		{"empty list", fakeStatusExec{body: `{"plugins":[]}`}, PluginStatus{}, false, true},
		{"executor error", fakeStatusExec{err: errors.New("boom")}, PluginStatus{}, true, true},
		{"malformed json", fakeStatusExec{body: `{"plugins":`}, PluginStatus{}, true, true},
	}
	for _, c := range cases {
		got, err := FetchPluginStatus(context.Background(), c.exec)
		if (err != nil) != c.wantErr {
			t.Errorf("%s: err = %v, wantErr %v", c.name, err, c.wantErr)
			continue
		}
		if got != c.want {
			t.Errorf("%s: status = %+v, want %+v", c.name, got, c.want)
		}
		if got.Ready() != c.ready {
			t.Errorf("%s: Ready = %v, want %v", c.name, got.Ready(), c.ready)
		}
	}
}
