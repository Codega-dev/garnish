package labelfeed

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/garnish/app/server/gql"
)

// The relabel-time envelope must stay byte-compatible with mci's filing
// path (same struct, same field order — content hashes agree across
// writers). This golden pins the bytes; a shape change here must land in
// mci's misfitRow in the same turn.
func TestRowFileGolden(t *testing.T) {
	l := Label{
		Premise: "The widget renders.", Hypothesis: "It renders.",
		Stored: "entailment", Model: "contradiction", Confidence: 0.95,
		Stratum: "paraphrase", Domain: "docs/x.md", Source: "docs/x.md",
		TrainingSet: "s", Scorer: "m", Family: "claim-compare", PairKind: "claim",
	}
	body, err := rowFileBytes(l, "s", "m", "contradiction", true)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatalf("row is not JSON: %v", err)
	}
	for _, k := range []string{"task_id", "family", "stratum", "domain", "teacher", "model", "gate", "kept", "messages", "stored_label", "model_pred", "label", "confidence", "kind", "source", "set"} {
		if _, ok := decoded[k]; !ok {
			t.Errorf("envelope missing %q", k)
		}
	}
	// Field order is the cross-repo contract (hashes agree across writers).
	wantOrder := []string{`"task_id"`, `"family"`, `"stratum"`, `"domain"`, `"teacher"`, `"model"`, `"gate"`, `"kept"`, `"messages"`, `"stored_label"`, `"model_pred"`, `"label"`, `"confidence"`, `"kind"`, `"source"`, `"set"`}
	last := -1
	for _, k := range wantOrder {
		i := strings.Index(string(body), k)
		if i < 0 {
			t.Fatalf("key %s missing from %s", k, body)
		}
		if i < last {
			t.Fatalf("key %s out of order in %s", k, body)
		}
		last = i
	}
	if got := decoded["label"]; got != "contradiction" {
		t.Errorf("label = %v, want the picked class", got)
	}
	if got := decoded["gate"].(map[string]any)["verified"]; got != true {
		t.Errorf("gate.verified = %v, want true for adjudicated rows", got)
	}
	second, err := rowFileBytes(l, "s", "m", "contradiction", true)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != string(second) {
		t.Errorf("same inputs rendered different bytes")
	}
	if rowFilename(body) == rowFilename(append(body, ' ')) {
		t.Errorf("different content shares a filename")
	}
}

// fakeLabelServer answers the Decide(model) document flow: full row fetch,
// empty file lookup, presigned upload, confirm, data write, workflow
// states, transition. PUT bytes and the final data map are captured.
type fakeLabelServer struct {
	t        *testing.T
	putBody  []byte
	putURL   string
	dataSeen map[string]any
	mux      *http.ServeMux
}

func newFakeLabelServer(t *testing.T) (*fakeLabelServer, string) {
	t.Helper()
	f := &fakeLabelServer{t: t}
	mux := http.NewServeMux()
	f.mux = mux
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	f.putURL = srv.URL + "/put"
	row := map[string]any{
		"id": "l1", "title": "misfit", "stateId": "s-detected",
		"premise": "The widget renders.", "hypothesis": "It renders.",
		"storedLabel": "entailment", "modelLabel": "contradiction",
		"confidence": 0.95, "stratum": "paraphrase", "domain": "docs/x.md",
		"source": "docs/x.md", "trainingSet": "s", "scorer": "m",
		"family": "claim-compare", "pairKind": "claim",
		"data": map[string]any{"dedup_key": "k", "pred": float64(2)},
	}
	reply := func(w http.ResponseWriter, v any) {
		raw, err := json.Marshal(map[string]any{"data": v})
		if err != nil {
			t.Fatal(err)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(raw)
	}
	mux.HandleFunc("/query", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatal(err)
		}
		q := req.Query
		switch {
		case strings.Contains(q, "labelsByID"):
			reply(w, map[string]any{"labelsByID": row})
		case strings.Contains(q, "files(filter"):
			reply(w, map[string]any{"files": []any{}})
		case strings.Contains(q, "requestUploadFiles"):
			in, _ := req.Variables["input"].(map[string]any)
			if in["filename"] == "" || in["mimeType"] != "application/json" {
				t.Errorf("upload input = %v, want filename + json mime", in)
			}
			reply(w, map[string]any{"requestUploadFiles": map[string]any{
				"id": "file-1", "presignedURL": f.putURL, "method": "PUT", "headers": []any{},
			}})
		case strings.Contains(q, "confirmUploadFiles"):
			reply(w, map[string]any{"confirmUploadFiles": map[string]any{"id": "file-1"}})
		case strings.Contains(q, "workflowStates"):
			reply(w, map[string]any{"workflowStates": []any{
				map[string]any{"id": "s-detected", "name": "detected"},
				map[string]any{"id": "s-confirmed", "name": "confirmed"},
			}})
		case strings.Contains(q, "updateLabels"):
			if in, ok := req.Variables["in"].(map[string]any); ok {
				if data, ok := in["data"].(map[string]any); ok {
					f.dataSeen = data
				}
			}
			reply(w, map[string]any{"updateLabels": map[string]any{"id": "l1"}})
		default:
			t.Errorf("unexpected query: %.80s", q)
			reply(w, map[string]any{})
		}
	})
	mux.HandleFunc("/put", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		f.putBody = body
		w.WriteHeader(http.StatusOK)
	})
	return f, srv.URL + "/query"
}

// A model verdict freezes the picked row, records its filename, and moves
// to confirmed — one flow, all three writes.
func TestDecideModelWritesRowFile(t *testing.T) {
	f, endpoint := newFakeLabelServer(t)
	feed := Feed{C: gql.New(endpoint, "test-key")}
	if err := feed.Decide(context.Background(), "l1", "model"); err != nil {
		t.Fatalf("Decide: %v", err)
	}
	var uploaded map[string]any
	if err := json.Unmarshal(f.putBody, &uploaded); err != nil {
		t.Fatalf("PUT body is not JSON: %v", err)
	}
	if uploaded["label"] != "contradiction" {
		t.Errorf("uploaded label = %v, want the picked class", uploaded["label"])
	}
	name, _ := f.dataSeen["row_file"].(string)
	if name == "" {
		t.Fatalf("data write has no row_file: %v", f.dataSeen)
	}
	if name != rowFilename(f.putBody) {
		t.Errorf("row_file %q does not name the uploaded bytes", name)
	}
	if f.dataSeen["pred"] != float64(2) {
		t.Errorf("pred = %v, want 2 (model index)", f.dataSeen["pred"])
	}
}
