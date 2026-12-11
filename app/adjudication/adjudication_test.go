package adjudication

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"example.com/garnish/app/appsettings"
)

// reviewStub stands in for the plugin endpoint, recording the request path
// so handler routing can be asserted.
func reviewStub(t *testing.T, replies map[string]string) (appsettings.Settings, *map[string]string) {
	t.Helper()
	captured := map[string]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		captured["path"] = r.URL.Path
		reply, ok := replies[r.URL.Path]
		if !ok {
			http.Error(w, "no handler", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(reply))
	}))
	t.Cleanup(srv.Close)
	return appsettings.Settings{ServerURL: srv.URL + "/query"}, &captured
}

func TestQueueRoutesAndDecodes(t *testing.T) {
	cfg, captured := reviewStub(t, map[string]string{
		"/plugin/review.queue": `{"items":[{"finding_id":"a","widget":"Switch","rule":"focus-missing","verdict":"real","oracle_verdict":"false-positive","agree":false}]}`,
	})
	items, err := Queue(context.Background(), cfg, "default", "disputes", "widget")
	if err != nil {
		t.Fatal(err)
	}
	if (*captured)["path"] != "/plugin/review.queue" {
		t.Errorf("path = %q", (*captured)["path"])
	}
	if len(items) != 1 || items[0].FindingID != "a" || items[0].Agree {
		t.Errorf("items = %+v", items)
	}
}

func TestFetchItemDecodesNestedRow(t *testing.T) {
	cfg, _ := reviewStub(t, map[string]string{
		"/plugin/review.item": `{"item":{"row":{"finding_id":"a","widget":"Switch","verdict":"real","agree":false},"desc":"no ring","rationale":"cite","images_inline":["data:image/png;base64,AAA"]}}`,
	})
	it, err := FetchItem(context.Background(), cfg, "default", "a")
	if err != nil {
		t.Fatal(err)
	}
	if it.Row.Widget != "Switch" || it.Desc != "no ring" || len(it.Images) != 1 {
		t.Errorf("item = %+v", it)
	}
}

func TestSetsListsSets(t *testing.T) {
	cfg, captured := reviewStub(t, map[string]string{
		"/plugin/review.sets": `{"sets":["default","qwen"]}`,
	})
	sets, err := Sets(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if (*captured)["path"] != "/plugin/review.sets" || len(sets) != 2 || sets[1] != "qwen" {
		t.Errorf("sets = %v", sets)
	}
}

func TestDecidePostsAction(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&body)
		w.Write([]byte(`{"decision":{"finding_id":"a","action":"drop"}}`))
	}))
	defer srv.Close()
	cfg := appsettings.Settings{ServerURL: srv.URL + "/query"}
	d, err := Decide(context.Background(), cfg, "default", "a", "drop", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if d.Action != "drop" || body["action"] != "drop" || body["finding_id"] != "a" {
		t.Errorf("decision = %+v body = %v", d, body)
	}
}
