package pagetemplates

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"testing"
	"time"
)

// liveEmbedder posts to an OpenAI-compatible endpoint — omni's embedserve, or
// anything serving the same weights.
type liveEmbedder struct {
	endpoint string
	model    string
}

func (e *liveEmbedder) Model() string { return e.model }

func (e *liveEmbedder) Embed(texts []string) ([][]float32, error) {
	body, err := json.Marshal(map[string]any{"model": e.model, "input": texts})
	if err != nil {
		return nil, err
	}
	client := &http.Client{Timeout: 2 * time.Minute}
	res, err := client.Post(e.endpoint+"/v1/embeddings", "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		return nil, fmt.Errorf("embed HTTP %d", res.StatusCode)
	}
	var parsed struct {
		Model string `json:"model"`
		Data  []struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	if err := json.NewDecoder(res.Body).Decode(&parsed); err != nil {
		return nil, err
	}
	if parsed.Model != "" {
		e.model = parsed.Model
	}
	out := make([][]float32, len(parsed.Data))
	for _, d := range parsed.Data {
		if d.Index >= 0 && d.Index < len(out) {
			out[d.Index] = d.Embedding
		}
	}
	return out, nil
}

// TestLiveRetrieval measures whether a description actually finds the template
// it describes. It needs a running embedding endpoint, so it is opt-in:
//
//	EMBED_ENDPOINT=http://localhost:8077 go test ./app/pagetemplates/ -run Live -v
//
// The rest of the suite proves the plumbing — that ranking happens, that the
// floor excludes, that every fallback works. None of that says the retrieval is
// any good, and a corpus that ranks confidently and wrongly passes every one of
// those tests. This is the check that fails when a new template's description
// is written in words nobody would search for, which is the realistic way for
// the library to degrade as it grows toward fifty.
func TestLiveRetrieval(t *testing.T) {
	endpoint := os.Getenv("EMBED_ENDPOINT")
	if endpoint == "" {
		t.Skip("set EMBED_ENDPOINT to a /v1/embeddings server to measure retrieval")
	}
	if len(Embeddings()) == 0 {
		t.Skip("no corpus compiled in; run: " + regenEmbedsCmd)
	}

	// Phrased the way someone describes a page they want, not the way the
	// template describes itself — a query that reuses the template's own
	// wording would measure nothing.
	cases := []struct{ query, want string }{
		{"show all our customers in a sortable grid I can search", "data-table"},
		{"pick a row on the left and see everything about it on the right", "list-detail"},
		{"choose an item and change its fields right next to the list", "list-form"},
		{"narrow a long list down by status and keyword", "filtered-list"},
		{"a menu down the side to move between screens", "nav-shell"},
		{"two groups of things separated into tabs at the top", "tabbed"},
		{"a page to fill in the details of one new order and save it", "record-form"},
		{"let users change their account preferences and notification options", "settings"},
		{"key numbers at a glance above the underlying records", "dashboard"},
		{"plot how the value has moved over the last month", "report"},
	}

	emb := &liveEmbedder{endpoint: endpoint, model: EmbedModel()}
	var hits, top3 int
	for _, c := range cases {
		got := SearchWith(c.query, 3, emb)
		if len(got) == 0 {
			t.Errorf("no result for %q", c.query)
			continue
		}
		if got[0].Lexical {
			t.Fatalf("fell back to lexical — the corpus and the endpoint disagree "+
				"(corpus %q, endpoint %q)", EmbedModel(), emb.Model())
		}
		var rank = -1
		for i, m := range got {
			if m.Template.ID == c.want {
				rank = i
			}
		}
		switch {
		case rank == 0:
			hits++
			top3++
		case rank > 0:
			top3++
			t.Logf("rank %d  %-14s for %q (top was %s)", rank+1, c.want, c.query, got[0].Template.ID)
		default:
			t.Logf("MISS     %-14s for %q (got %s @ %.3f)", c.want, c.query, got[0].Template.ID, got[0].Score)
		}
	}

	t.Logf("top-1 %d/%d, top-3 %d/%d", hits, len(cases), top3, len(cases))
	// Deliberately loose. This is a measurement with a floor under it, not an
	// exact-match assertion: retrieval over ten short descriptions is not
	// stable enough to pin, and a test that pins it would be edited away the
	// first time someone rewords a description.
	if top3*2 < len(cases) {
		t.Errorf("only %d/%d descriptions found their template in the top 3; "+
			"the corpus is not doing its job", top3, len(cases))
	}
}
